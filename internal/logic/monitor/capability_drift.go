package monitor

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"

	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/logic/common"
	do "github.com/qianfree/team-api/internal/model/do"
)

// 能力漂移检测（P2 运营闭环，设计方案 §10.3）：
// 渠道实际能力与 chn_abilities.capabilities 声明漂移（上游下调档位/运营漏配）时，
// 调度硬过滤放行的请求会在上游撞 400 参数错误。本检测扫描渠道错误事件中的疑似
// 能力缺失信号，聚合达标后 in-app 提醒管理员补配声明。
// 只提醒不自动改写：声明是唯一真相源，运行时发现仅作提示（评审既定决策）。
// 疑似判定函数 LooksLikeCapabilityMismatch 在 logic/common（admin 列表打标共用，
// admin 反向 import monitor 会成环）。

// capabilityDriftParams 检测参数（cron 间隔 30m，窗口/阈值/冷却为经验值）。
var capabilityDriftParams = struct {
	window         time.Duration // 扫描窗口
	threshold      int           // 窗口内疑似错误数达标线（按 渠道×模型 聚合）
	cooldown       time.Duration // 同 渠道×模型 的提醒冷却（Redis TTL 去重防刷）
	redisKeyPrefix string
}{
	window:         24 * time.Hour,
	threshold:      3,
	cooldown:       24 * time.Hour,
	redisKeyPrefix: "ops:capdrift",
}

type driftKey struct {
	channelID int64
	model     string
}

type driftAgg struct {
	channelName string
	count       int
	sample      string
	sampleAt    string
}

// DetectCapabilityDrift 能力漂移检测入口（cron 每 30m 调用）。
func DetectCapabilityDrift(ctx context.Context) error {
	since := time.Now().Add(-capabilityDriftParams.window)
	var rows []struct {
		ChannelID    int64  `json:"channel_id"`
		ChannelName  string `json:"channel_name"`
		ModelName    string `json:"model_name"`
		StatusCode   int    `json:"status_code"`
		ErrorMessage string `json:"error_message"`
		CreatedAt    string `json:"created_at"`
	}
	// 状态码与分类先在 SQL 收窄（400 类 + 上游/未知分类），关键词过滤在 Go 侧做
	err := dao.ChnErrorEvents.Ctx(ctx).
		Fields("channel_id, channel_name, model_name, status_code, error_message, created_at").
		Where("created_at >= ?", since).
		Where("status_code >= 400 AND status_code < 500").
		WhereIn("error_category", []string{"upstream_error", "unknown"}).
		OrderAsc("created_at").
		Scan(&rows)
	if err != nil {
		return fmt.Errorf("扫描渠道错误事件失败: %w", err)
	}

	aggs := make(map[driftKey]*driftAgg)
	for _, r := range rows {
		if !common.LooksLikeCapabilityMismatch(r.StatusCode, r.ErrorMessage) {
			continue
		}
		k := driftKey{channelID: r.ChannelID, model: r.ModelName}
		agg, ok := aggs[k]
		if !ok {
			agg = &driftAgg{channelName: r.ChannelName}
			aggs[k] = agg
		}
		agg.count++
		if agg.sample == "" {
			agg.sample = r.ErrorMessage
			agg.sampleAt = r.CreatedAt
		}
	}

	notified := 0
	for k, agg := range aggs {
		if agg.count < capabilityDriftParams.threshold {
			continue
		}
		// 冷却去重：同 渠道×模型 24h 内只提醒一次（TTL 自愈，无清理负担）。
		// 用 Do+SET NX EX 原子完成（gredis 的 SetNX 不带 TTL 参数）
		redisKey := fmt.Sprintf("%s:%d:%s", capabilityDriftParams.redisKeyPrefix, k.channelID, k.model)
		if g.Redis() != nil {
			set, err := g.Redis().Do(ctx, "SET", redisKey, 1, "NX", "EX", int(capabilityDriftParams.cooldown.Seconds()))
			if err != nil {
				g.Log().Warningf(ctx, "[CapabilityDrift] 冷却键写入失败（跳过本次提醒）: %v", err)
				continue
			}
			if set == nil || set.IsNil() || set.String() != "OK" {
				continue // 冷却期内
			}
		}
		notifyCapabilityDrift(ctx, k, agg)
		notified++
	}
	if notified > 0 {
		g.Log().Warningf(ctx, "[CapabilityDrift] 检测到 %d 个 渠道×模型 疑似能力缺失，已通知管理员", notified)
	}
	return nil
}

// notifyCapabilityDrift in-app 通知全部启用的超级管理员（复用告警通知的插表模式）。
func notifyCapabilityDrift(ctx context.Context, k driftKey, agg *driftAgg) {
	var adminIDs []int64
	type adminRow struct {
		ID int64 `json:"id"`
	}
	var admins []adminRow
	if err := dao.SysAdminUsers.Ctx(ctx).
		Fields("id").
		Where("role", "super_admin").
		Where("status", "active").
		Scan(&admins); err != nil {
		g.Log().Warningf(ctx, "[CapabilityDrift] 查询管理员失败，跳过通知: %v", err)
		return
	}
	for _, a := range admins {
		adminIDs = append(adminIDs, a.ID)
	}
	if len(adminIDs) == 0 {
		return
	}

	sample := agg.sample
	if len(sample) > 160 {
		sample = sample[:160] + "..."
	}
	title := "疑似渠道能力缺失，请补配规格声明"
	content := fmt.Sprintf(
		"渠道「%s」（ID=%d）× 模型「%s」近 24 小时出现 %d 次疑似参数不支持的 400 错误。\n"+
			"示例：%s\n"+
			"建议：在管理后台该渠道的「模型能力 → 规格限制」中核对并补配 capabilities 声明，"+
			"避免请求被调度到不支持的渠道后失败。",
		agg.channelName, k.channelID, k.model, agg.count, sample)
	for _, adminID := range adminIDs {
		if _, err := dao.NtfMessages.Ctx(ctx).Insert(do.NtfMessages{
			TenantId: 0,
			UserId:   adminID,
			Type:     "alert",
			Title:    title,
			Content:  content,
			IsRead:   0,
		}); err != nil {
			g.Log().Warningf(gctx.New(), "[CapabilityDrift] 创建管理员 %d 通知失败: %v", adminID, err)
		}
	}
}
