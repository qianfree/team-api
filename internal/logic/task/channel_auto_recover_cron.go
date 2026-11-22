package task

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/dispatchadapter"
	"github.com/qianfree/team-api/internal/logic/admin"
	lcommon "github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/utility/safego"
)

const (
	// autoRecoverMaxAttempts 恢复尝试上限：达到后停止自动恢复转人工（防无限循环
	// 给线上注入失败请求）。恢复成功不清零（防「探测通过→放量失败→再禁用」抖动
	// 死循环），稳定 24h 后由 resetStableRecoveredChannels 清零。
	autoRecoverMaxAttempts = 5
	// autoRecoverCalmDown 自动禁用后的冷静期：上游欠费/限流类故障需要人工处理，
	// 10 分钟内反复探测没有意义；瞬时故障（上游 5xx 抖动）10 分钟也足够恢复。
	autoRecoverCalmDown = 10 * time.Minute
	// autoRecoverStableWindow 恢复成功后的稳定观察期，期间未再触发自动禁用才清零 attempts。
	autoRecoverStableWindow = 24 * time.Hour
)

// AutoRecoverChannels 自动禁用渠道的自动恢复 cron（A 稿 §4.6.4，S4c）。
// 每分钟一轮（与 5 分钟探测 cron 分开，避免互相拖慢），流程：
//
//	扫描 auto_disabled=1 且到探测时间的渠道 → 用主 Key + test_model 发一次最小请求
//	（TestChannel 对 disabled 渠道不写熔断/健康——探测失败不产生副作用）→
//	成功：恢复 active + 复位渠道级熔断 + 开爬坡窗口（默认 120s 小流量验证）
//	失败：指数退避（5/15/30/60/120 分钟），累计 5 次停止转人工
//
// 注意人工停用互斥：管理后台手动停用会清 auto_disabled 标志（UpdateChannel），
// 不会被本 cron 拉起；只有 autoDisableChannel 写入的自动禁用才会被自动恢复。
func AutoRecoverChannels(ctx context.Context) {
	// 先做「稳定 24h 清零」（便宜的一次 UPDATE，无候选时零成本）
	resetStableRecoveredChannels(ctx)

	type chRow struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	now := gtime.Now()
	var channels []chRow
	err := dao.ChnChannels.Ctx(ctx).
		Where("auto_disabled", 1).
		Where("status", "disabled").
		Where("auto_recover_attempts < ?", autoRecoverMaxAttempts).
		Where("(auto_recover_next_at IS NULL OR auto_recover_next_at <= ?)", now).
		Where("(auto_disabled_at IS NULL OR auto_disabled_at <= ?)", gtime.New(now.Add(-autoRecoverCalmDown))).
		Fields("id, name").
		Scan(&channels)
	if err != nil {
		g.Log().Warningf(ctx, "[ChannelRecover] 查询待恢复渠道失败: %v", err)
		return
	}
	if len(channels) == 0 {
		return
	}

	for _, ch := range channels {
		recoverOneChannel(ctx, ch.ID, ch.Name)
	}
	g.Log().Debugf(ctx, "[ChannelRecover] 自动恢复轮次完成: 待恢复渠道 %d 个", len(channels))
}

// recoverOneChannel 探测并恢复单个自动禁用渠道。
// 独立超时 + panic 兜底（同 probeOneChannel）：单个渠道异常不影响本轮后续渠道。
func recoverOneChannel(ctx context.Context, channelID int64, channelName string) {
	defer func() {
		if r := recover(); r != nil {
			g.Log().Errorf(ctx, "[ChannelRecover] 渠道 %s (%d) 恢复探测 panic，跳过: %v", channelName, channelID, r)
		}
	}()

	testCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	result, err := admin.New().TestChannel(testCtx, &v1.ChannelTestReq{ID: channelID})
	success := err == nil && result != nil && result.Success
	if success {
		// 恢复成功：CAS 抢占（status 仍是 disabled 才生效，防与人工操作竞态）。
		// attempts 自增不清零（见 autoRecoverMaxAttempts 注释）；last_recovered_at
		// 是「稳定 24h 清零」的计时锚点（updated_at 会被任意编辑刷新、不能用）。
		affected, uerr := dao.ChnChannels.Ctx(ctx).
			Where("id", channelID).
			Where("status", "disabled").
			Where("auto_disabled", 1).
			Data(g.Map{
				"status":                "active",
				"auto_disabled":         0,
				"auto_disabled_at":      nil,
				"auto_recover_attempts": gdb.Raw("auto_recover_attempts + 1"),
				"auto_recover_next_at":  nil,
				"last_recovered_at":     gtime.Now(),
			}).
			UpdateAndGetAffected()
		if uerr != nil {
			g.Log().Warningf(ctx, "[ChannelRecover] 渠道 %s (%d) 恢复落库失败: %v", channelName, channelID, uerr)
			return
		}
		if affected == 0 {
			return // 已被人工处理或删除
		}
		// 复位渠道级熔断 + 开启爬坡窗口（默认 120 秒，恢复初期按比例放量，
		// 「探测通过但部分模型仍不可用」的损失可控）；重建调度目录
		dispatchadapter.MarkChannelRecovered(ctx, channelID)
		dispatchadapter.InvalidateChannel(ctx, channelID)
		g.Log().Warningf(ctx, "[ChannelRecover] 渠道 %s (%d) 探测通过，已自动恢复（爬坡放量中）", channelName, channelID)
		notifyRecovered(ctx, channelName, channelID)
		return
	}

	// 恢复失败：attempts++ + 指数退避；达上限停止自动恢复转人工
	var row struct {
		Attempts int `json:"auto_recover_attempts"`
	}
	if aerr := dao.ChnChannels.Ctx(ctx).
		Where("id", channelID).
		Fields("auto_recover_attempts").
		Scan(&row); aerr != nil {
		g.Log().Warningf(ctx, "[ChannelRecover] 渠道 %s (%d) 查询恢复次数失败: %v", channelName, channelID, aerr)
		return
	}
	newAttempts := row.Attempts + 1
	_, uerr := dao.ChnChannels.Ctx(ctx).
		Where("id", channelID).
		Where("auto_disabled", 1).
		Data(g.Map{
			"auto_recover_attempts": newAttempts,
			"auto_recover_next_at":  gtime.New(time.Now().Add(time.Duration(recoverBackoffMinutes(newAttempts)) * time.Minute)),
		}).
		Update()
	if uerr != nil {
		g.Log().Warningf(ctx, "[ChannelRecover] 渠道 %s (%d) 记录恢复失败状态出错: %v", channelName, channelID, uerr)
		return
	}
	if newAttempts >= autoRecoverMaxAttempts {
		g.Log().Warningf(ctx, "[ChannelRecover] 渠道 %s (%d) 自动恢复已达 %d 次上限，停止自动恢复，等待人工介入",
			channelName, channelID, autoRecoverMaxAttempts)
		return
	}
	g.Log().Infof(ctx, "[ChannelRecover] 渠道 %s (%d) 恢复探测失败（第 %d/%d 次），%d 分钟后重试",
		channelName, channelID, newAttempts, autoRecoverMaxAttempts, recoverBackoffMinutes(newAttempts))
}

// recoverBackoffMinutes 恢复退避序列：5 / 15 / 30 / 60 / 120 分钟
func recoverBackoffMinutes(attempts int) int {
	switch {
	case attempts <= 1:
		return 5
	case attempts == 2:
		return 15
	case attempts == 3:
		return 30
	case attempts == 4:
		return 60
	default:
		return 120
	}
}

// resetStableRecoveredChannels 恢复成功的渠道稳定运行 24h（期间未再触发自动禁用）
// 后清零 attempts。再触发自动禁用时 autoDisableChannel 会清 last_recovered_at
// 重新计时，因此「last_recovered_at 距今 ≥ 24h」即等价于「稳定 24h」。
func resetStableRecoveredChannels(ctx context.Context) {
	_, err := dao.ChnChannels.Ctx(ctx).
		Where("auto_disabled", 0).
		Where("auto_recover_attempts > 0").
		Where("last_recovered_at IS NOT NULL AND last_recovered_at <= ?", gtime.New(time.Now().Add(-autoRecoverStableWindow))).
		Data(g.Map{"auto_recover_attempts": 0, "last_recovered_at": nil}).
		Update()
	if err != nil {
		g.Log().Debugf(ctx, "[ChannelRecover] 稳定渠道 attempts 清零失败（下轮重试）: %v", err)
	}
}

// notifyRecovered 恢复成功通知（异步，失败仅记日志）。
// 通知模板 channel_auto_recovered 需在 ntf_templates 中配置（未配置时仅记日志）。
func notifyRecovered(ctx context.Context, channelName string, channelID int64) {
	safego.Run(ctx, "task:channel_auto_recovered_notify", func(context.Context) {
		bgCtx := context.Background()
		engine := lcommon.NewNotificationEngine()
		if err := engine.SendToAllTenants(bgCtx, "channel_auto_recovered", g.Map{
			"channel_name": channelName,
			"channel_id":   channelID,
		}, ""); err != nil {
			g.Log().Warningf(bgCtx, "[ChannelRecover] 自动恢复通知发送失败（可在通知模板中添加 channel_auto_recovered）: %v", err)
		}
	})
}
