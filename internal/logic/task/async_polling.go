package task

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/shopspring/decimal"

	"github.com/qianfree/team-api/internal/logic/billing"
	"github.com/qianfree/team-api/internal/logic/monitor"
	"github.com/qianfree/team-api/internal/logic/relay"
	"github.com/qianfree/team-api/internal/logic/task/artifact"
	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/helper"
	"github.com/qianfree/team-api/relay/taskchannel"
	"github.com/qianfree/team-api/relay/taskchannel/jsbridge"
)

const (
	pollInterval     = 15 * time.Second
	taskTimeout      = 30 * time.Minute
	pollBatchSize    = 500
	timeoutBatchSize = 100
)

var (
	pollingWg sync.WaitGroup
	pollStop  chan struct{}
)

// isSyncImageTask 判断任务是否为 sync_image 类型（通过 private_data.task_type 标识）
func isSyncImageTask(t *common.AsyncTask) bool {
	if t.PrivateData == nil {
		return false
	}
	var privateData map[string]any
	if err := json.Unmarshal(t.PrivateData, &privateData); err != nil {
		return false
	}
	taskType, ok := privateData["task_type"].(string)
	if !ok {
		return false
	}
	return taskType == string(constant.TaskPlatformSyncImage)
}

// StartAsyncPolling 启动异步任务轮询 goroutine
func StartAsyncPolling(ctx context.Context) {
	g.Log().Info(ctx, "Starting async task polling...")
	pollStop = make(chan struct{})
	pollingWg.Add(1)
	go func() {
		defer pollingWg.Done()
		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-pollStop:
				g.Log().Info(ctx, "Async task polling stopped")
				return
			case <-ticker.C:
				pollOnce(ctx)
			}
		}
	}()
}

// StopAsyncPolling 通知轮询 goroutine 停止并等待其退出，在服务停机时调用。
func StopAsyncPolling() {
	close(pollStop)
	pollingWg.Wait()
}

// pollOnce 执行一次轮询
func pollOnce(ctx context.Context) {
	if !HasActiveTasks() {
		return
	}

	// 1. 处理超时任务
	handleTimedOutTasks(ctx)

	// 2. 重试未结算的终态任务
	handleUnsettledTasks(ctx)

	// 3. 轮询非终态任务
	tasks, err := DefaultAsyncProvider.GetNonTerminalTasks(ctx, pollBatchSize)
	if err != nil {
		g.Log().Warningf(ctx, "poll: get non-terminal tasks: %v", err)
		return
	}

	if len(tasks) == 0 {
		return
	}

	g.Log().Debugf(ctx, "poll: processing %d active tasks", len(tasks))

	// 3. 按 platform 分组处理
	platformGroups := make(map[string][]*common.AsyncTask)
	for _, t := range tasks {
		// sync_image 任务通过 private_data.task_type 标识，由 worker 池自行推进；此处跳过，
		// 避免 processPlatformTasks → taskchannel.GetAdaptor 报错刷日志。
		// 其超时/未结算仍由 handleTimedOutTasks / handleUnsettledTasks 兜底。
		if isSyncImageTask(t) {
			g.Log().Debugf(ctx, "poll: skipping sync_image task %s (channel_id=%d, platform=%s)",
				t.PublicTaskID, t.ChannelID, t.Platform)
			continue
		}
		// 记录 channel_id=0 的非 sync_image 任务（这些任务配置有误）
		if t.ChannelID == 0 {
			g.Log().Warningf(ctx, "poll: found task with channel_id=0 but not sync_image: public_id=%s, platform=%s, status=%s",
				t.PublicTaskID, t.Platform, t.Status)
		}
		platformGroups[t.Platform] = append(platformGroups[t.Platform], t)
	}

	for platform, platformTasks := range platformGroups {
		processPlatformTasks(ctx, platform, platformTasks)
	}
}

// buildTimeoutFailure 把超时任务标记为失败，并返回**覆盖前**的真实状态供 CAS 谓词使用。
//
// 独立成纯函数以便回归测试。历史 bug：调用方先 `t.Status = "FAILURE"` 再把 `t.Status`
// 当作 UpdateTaskCAS 的 oldStatus 传入，使 CAS 变成 `WHERE status='FAILURE' SET status='FAILURE'`，
// 对任何非终态行匹配 0 行 → 超时兜底网从未生效（超时任务不退款、active 计数不减）。
func buildTimeoutFailure(t *common.AsyncTask, now time.Time) (oldStatus string) {
	oldStatus = t.Status
	t.Status = "FAILURE"
	t.FailReason = "task timed out"
	t.FinishTime = &now
	return oldStatus
}

// handleTimedOutTasks 处理超时任务
func handleTimedOutTasks(ctx context.Context) {
	cutoff := time.Now().Add(-taskTimeout).Unix()
	tasks, err := DefaultAsyncProvider.GetTimedOutTasks(ctx, cutoff, timeoutBatchSize)
	if err != nil {
		g.Log().Warningf(ctx, "poll: get timed-out tasks: %v", err)
		return
	}

	for _, t := range tasks {
		now := time.Now()
		// 必须用覆盖前的真实状态（IN_PROGRESS/QUEUED/SUBMITTED…）作为 CAS 谓词。
		oldStatus := buildTimeoutFailure(t, now)

		if err := DefaultAsyncProvider.UpdateTaskCAS(ctx, t, oldStatus); err != nil {
			g.Log().Warningf(ctx, "poll: mark timeout task %s: %v", t.PublicTaskID, err)
			continue
		}
		DecrActiveTask()
		monitor.UnregisterRequestByTaskID(t.PublicTaskID)

		// 退还预扣费用。失败行用量日志与成功行同一原则：退款成功且认领「已结算」标记后写
		// （此前不落 billing_settled，重试网会再入同一任务）——退款/认领失败延后到
		// handleUnsettledTasks 补写，每请求至多一条；零预扣任务不进重试网，直接写
		usageLogDeferred := false
		if t.PreDeductAmount.GreaterThan(billing.Zero) {
			taskBilling := billing.NewTaskBillingProvider()
			refundOK := true
			if err := taskBilling.SettleTaskFailed(ctx, t.TenantID, t.RequestID, t.PreDeductAmount); err != nil {
				g.Log().Warningf(ctx, "poll: refund timed-out task %s: %v (usage log deferred to retry net)", t.PublicTaskID, err)
				refundOK = false
			}
			if refundOK {
				if claimed, mErr := DefaultAsyncProvider.MarkTaskSettled(ctx, t); mErr != nil {
					g.Log().Warningf(ctx, "poll: mark refunded timed-out task %s failed, defer usage log: %v", t.PublicTaskID, mErr)
					usageLogDeferred = true
				} else {
					usageLogDeferred = !claimed
				}
			} else {
				usageLogDeferred = true
			}
			billing.CleanupPreDeduct(ctx, t.TenantID, t.RequestID+"_adjust")
		}
		g.Log().Infof(ctx, "poll: task %s timed out", t.PublicTaskID)

		// 查询渠道信息并记录用量日志（延后的由重试网补写）
		if !usageLogDeferred {
			var ch *common.ChannelBasicInfo
			if t.ChannelID > 0 {
				ch, _ = DefaultAsyncProvider.GetChannelByID(ctx, t.ChannelID)
			}
			recordTaskUsage(t, ch, false, "task timed out", nil)
		}

		// 更新审计记录
		recordTaskCompletionAudit(t, "TIMEOUT", "", nil)
	}
}

// handleUnsettledTasks 重试终态但未结算的任务
func handleUnsettledTasks(ctx context.Context) {
	tasks, err := DefaultAsyncProvider.GetUnsettledTasks(ctx, timeoutBatchSize)
	if err != nil {
		g.Log().Warningf(ctx, "poll: get unsettled tasks: %v", err)
		return
	}

	for _, t := range tasks {
		// sync_image 无 upstream_task_id，不能落入下面「UpstreamTaskID=="" → 退款」的分支，
		// 否则崩溃窗口内的成功任务会被误退款（用户出图却全额退回，资损）。单独处理。
		if isSyncImageTask(t) {
			handleUnsettledSyncImage(ctx, t)
			continue
		}

		var pd privateData
		if err := json.Unmarshal(t.PrivateData, &pd); err != nil || pd.UpstreamTaskID == "" {
			// 无法恢复，直接退还预扣。用量日志同样补写（此前该分支只退款，行永久缺失）；
			// 审计终态已由各首写者（超时网/轮询/worker）无条件落，此处不重复。
			// 认领「已结算」标记后写，与成功行同一原则，每请求至多一条
			g.Log().Warningf(ctx, "poll: unsettled task %s has invalid private_data, refunding", t.PublicTaskID)
			taskBilling := billing.NewTaskBillingProvider()
			if err := taskBilling.SettleTaskFailed(ctx, t.TenantID, t.RequestID, t.PreDeductAmount); err != nil {
				g.Log().Errorf(ctx, "poll: refund unsettled task %s: %v", t.PublicTaskID, err)
			} else {
				t.BillingSettled = true
				if claimed, mErr := DefaultAsyncProvider.MarkTaskSettled(ctx, t); mErr != nil {
					g.Log().Warningf(ctx, "poll: mark refunded task %s failed: %v", t.PublicTaskID, mErr)
				} else if claimed {
					var ch *common.ChannelBasicInfo
					if t.ChannelID > 0 {
						ch, _ = DefaultAsyncProvider.GetChannelByID(ctx, t.ChannelID)
					}
					success := t.Status == "SUCCESS"
					errMsg := ""
					if !success {
						errMsg = t.FailReason
					}
					recordTaskUsage(t, ch, success, errMsg, nil)
				}
			}
			billing.CleanupPreDeduct(ctx, t.TenantID, t.RequestID+"_adjust")
			continue
		}

		if t.Status == "SUCCESS" {
			// 成功任务：用 ActualCost（结算失败与「已结算标记落库失败」窗口均已随 pollSingleTask
			// 结算前持久化）结算
			actualCost := t.ActualCost
			if actualCost.LessThanOrEqual(billing.Zero) {
				actualCost = t.PreDeductAmount
			}
			// 渠道信息复用：重解析 token/素材计量需要渠道类型，补写用量日志需要渠道名/类型
			var ch *common.ChannelBasicInfo
			if t.ChannelID > 0 {
				ch, _ = DefaultAsyncProvider.GetChannelByID(ctx, t.ChannelID)
			}
			// token 用量与素材计量从已持久化的终态上游响应体（t.Data，与首次轮询解析同一份
			// 原始 body）重解析回收——任务行无 token 列，重放进程拿不到首次轮询的解析结果；
			// 回收值驱动 bil_records token 列与快照明细（token 行/按秒命中档位）。解析失败
			// 回退零值，仅损失展示保真度，结算金额不受影响（金额来自上面已持久化的 ActualCost）
			promptTokens, completionTokens, totalTokens, materialUsage := recoverTerminalFacts(ch, t.Data)
			t.PromptTokens, t.CompletionTokens, t.TotalTokens = promptTokens, completionTokens, totalTokens
			taskBilling := billing.NewTaskBillingProvider()
			settleResult, err := taskBilling.SettleTaskSuccess(ctx, t.TenantID, t.UserID, t.ApiKeyID, t.ChannelID,
				t.ModelName, t.RequestID, actualCost, t.PreDeductAmount,
				totalTokens, completionTokens, materialUsage, pd.BillingContext.Ratios, t.PublicTaskID, t.CreatedAt)
			if err != nil {
				g.Log().Warningf(ctx, "poll: retry settle task %s: %v", t.PublicTaskID, err)
			} else {
				t.BillingSettled = true
				t.ActualCost = actualCost
				// 幂等重复结算（DuplicateSkip）不得重复累加 Key 额度
				if settleResult == nil || !settleResult.DuplicateSkip {
					taskBilling.IncrApiKeyQuotaUsed(ctx, t.ApiKeyID, actualCost)
				}
				// CAS 抢占「已结算」标记：赢家补写用量日志（结算失败窗口 pollSingleTask 延后、
				// 崩溃窗口均在此落请求侧真相），输家说明首次结算方已标记并将写——每请求至多一条
				if claimed, mErr := DefaultAsyncProvider.MarkTaskSettled(ctx, t); mErr != nil {
					g.Log().Warningf(ctx, "poll: mark retried settlement for task %s failed: %v", t.PublicTaskID, mErr)
				} else if claimed {
					recordTaskUsage(t, ch, true, "", settleResult)
				}
				g.Log().Infof(ctx, "poll: retried settlement for task %s", t.PublicTaskID)
			}
		} else {
			// 失败任务：退还预扣（预扣认领即删，重放安全）。认领「已结算」标记后补写
			// 失败行用量日志——首写在退款/认领失败窗口延后的，在此闭环，每请求至多一条
			taskBilling := billing.NewTaskBillingProvider()
			if err := taskBilling.SettleTaskFailed(ctx, t.TenantID, t.RequestID, t.PreDeductAmount); err != nil {
				g.Log().Warningf(ctx, "poll: retry refund task %s: %v", t.PublicTaskID, err)
			} else {
				t.BillingSettled = true
				if claimed, mErr := DefaultAsyncProvider.MarkTaskSettled(ctx, t); mErr != nil {
					g.Log().Warningf(ctx, "poll: mark refunded task %s failed: %v", t.PublicTaskID, mErr)
				} else if claimed {
					var ch *common.ChannelBasicInfo
					if t.ChannelID > 0 {
						ch, _ = DefaultAsyncProvider.GetChannelByID(ctx, t.ChannelID)
					}
					recordTaskUsage(t, ch, false, t.FailReason, nil)
				}
				g.Log().Infof(ctx, "poll: retried refund for task %s", t.PublicTaskID)
			}
			billing.CleanupPreDeduct(ctx, t.TenantID, t.RequestID+"_adjust")
		}
	}
}

// handleUnsettledSyncImage 结算重试网中 sync_image 任务的专用处理。
//
// sync_image 无 upstream_task_id，通用分支会把它当「不可恢复」直接退款——但对 worker 已判
// SUCCESS、仅 billing_settled 未落库的崩溃窗口任务而言，退款即资损（用户出图却被全额退回）。
// 因此这里按终态区分：SUCCESS 用 private_data 的 billing_context 重放结算，FAILURE 才退款。
func handleUnsettledSyncImage(ctx context.Context, t *common.AsyncTask) {
	taskBilling := billing.NewTaskBillingProvider()

	if t.Status == "SUCCESS" {
		var pd privateData
		_ = json.Unmarshal(t.PrivateData, &pd)
		actualCost := t.ActualCost
		if actualCost.LessThanOrEqual(billing.Zero) {
			actualCost = t.PreDeductAmount
		}
		// token 用量从已持久化的归一化响应体重解析回收（buildImageResult 归一化时保留 usage）——
		// 任务行无 token 列，重放进程拿不到首次结算的解析结果。解析不出回退零值，仅损失展示
		// 保真度，结算金额不受影响（金额来自已持久化的 ActualCost）
		promptTokens, completionTokens, totalTokens := extractImageUsage(t.Data)
		t.PromptTokens, t.CompletionTokens, t.TotalTokens = promptTokens, completionTokens, totalTokens
		settleResult, err := taskBilling.SettleTaskSuccess(ctx, t.TenantID, t.UserID, t.ApiKeyID, t.ChannelID,
			t.ModelName, t.RequestID, actualCost, t.PreDeductAmount,
			totalTokens, completionTokens, nil, pd.BillingContext.Ratios, t.PublicTaskID, t.CreatedAt)
		if err != nil {
			g.Log().Warningf(ctx, "poll: retry settle sync_image task %s: %v", t.PublicTaskID, err)
			return
		}
		t.BillingSettled = true
		t.ActualCost = actualCost
		// 幂等重复结算（DuplicateSkip）不得重复累加 Key 额度
		if settleResult == nil || !settleResult.DuplicateSkip {
			taskBilling.IncrApiKeyQuotaUsed(ctx, t.ApiKeyID, actualCost)
		}
		// CAS 抢占「已结算」标记：赢家补写用量日志（与 handleUnsettledTasks 一致，每请求至多一条）
		if claimed, mErr := DefaultAsyncProvider.MarkTaskSettled(ctx, t); mErr != nil {
			g.Log().Warningf(ctx, "poll: mark retried settlement for sync_image task %s failed: %v", t.PublicTaskID, mErr)
		} else if claimed {
			var ch *common.ChannelBasicInfo
			if t.ChannelID > 0 {
				ch, _ = DefaultAsyncProvider.GetChannelByID(ctx, t.ChannelID)
			}
			recordTaskUsage(t, ch, true, "", settleResult)
		}
		g.Log().Infof(ctx, "poll: retried settlement for sync_image task %s", t.PublicTaskID)
		return
	}

	// FAILURE：退还预扣（预扣认领即删，重放安全）。认领「已结算」标记后补写失败行
	// 用量日志——首写在退款/认领失败窗口延后的（sync_image worker 三处失败路径），
	// 在此闭环，每请求至多一条
	if err := taskBilling.SettleTaskFailed(ctx, t.TenantID, t.RequestID, t.PreDeductAmount); err != nil {
		g.Log().Warningf(ctx, "poll: retry refund sync_image task %s: %v", t.PublicTaskID, err)
		return
	}
	t.BillingSettled = true
	if claimed, mErr := DefaultAsyncProvider.MarkTaskSettled(ctx, t); mErr != nil {
		g.Log().Warningf(ctx, "poll: mark refunded sync_image task %s failed: %v", t.PublicTaskID, mErr)
	} else if claimed {
		var ch *common.ChannelBasicInfo
		if t.ChannelID > 0 {
			ch, _ = DefaultAsyncProvider.GetChannelByID(ctx, t.ChannelID)
		}
		recordTaskUsage(t, ch, false, t.FailReason, nil)
	}
	billing.CleanupPreDeduct(ctx, t.TenantID, t.RequestID+"_adjust")
}

// recoverTerminalFacts 从已持久化的终态上游响应体重解析 token 用量与素材计量，供重试结算复用。
// 任务行无 token 列、素材计量不落库，重放进程拿不到首次轮询的解析结果；t.Data 即首次轮询
// 解析用的同一份原始 body，重解析结果与首次一致。渠道缺失或解析失败返回零值——仅损失
// 补写用量日志的展示保真度，不影响结算金额（金额来自已持久化的 ActualCost）
func recoverTerminalFacts(ch *common.ChannelBasicInfo, data json.RawMessage) (promptTokens, completionTokens, totalTokens int, usage *common.TaskMaterialUsage) {
	if ch == nil || len(data) == 0 {
		return 0, 0, 0, nil
	}
	adaptor, err := taskchannel.GetAdaptor(constant.ProviderType(ch.Type))
	if err != nil {
		return 0, 0, 0, nil
	}
	info, err := adaptor.ParseTaskResult([]byte(data))
	if err != nil {
		return 0, 0, 0, nil
	}
	if info.TotalTokens > 0 {
		promptTokens = info.PromptTokens
		completionTokens = info.CompletionTokens
		totalTokens = info.TotalTokens
	}
	return promptTokens, completionTokens, totalTokens, info.MaterialUsage
}

// processPlatformTasks 处理同一平台的任务
func processPlatformTasks(ctx context.Context, platform string, tasks []*common.AsyncTask) {
	// 按 channel_id 分组
	channelGroups := make(map[int64][]*common.AsyncTask)
	for _, t := range tasks {
		channelGroups[t.ChannelID] = append(channelGroups[t.ChannelID], t)
	}

	for channelID, channelTasks := range channelGroups {
		processChannelTasks(ctx, channelID, channelTasks)
	}
}

// processChannelTasks 处理同一渠道的任务
func processChannelTasks(ctx context.Context, channelID int64, tasks []*common.AsyncTask) {
	// 获取渠道信息
	channel, err := DefaultAsyncProvider.GetChannelByID(ctx, channelID)
	if err != nil || channel == nil {
		g.Log().Warningf(ctx, "poll: get channel %d: %v", channelID, err)
		return
	}

	providerType := constant.ProviderType(channel.Type)
	adaptor, err := taskchannel.GetAdaptor(providerType)
	if err != nil {
		g.Log().Warningf(ctx, "poll: get adaptor for channel %d: %v", channelID, err)
		return
	}

	// 批量轮询通道（fetchMode=batch 的适配器，如 JS 任务插件）：按任务平台判定——
	// 同渠道可挂多个插件且 fetchMode 可异，批量/逐任务分区处理而不是全有全无
	if batcher, ok := adaptor.(common.BatchTaskPoller); ok {
		var batchTasks, singleTasks []*common.AsyncTask
		for _, t := range tasks {
			if batcher.FetchModeFor(t.Platform) == "batch" {
				batchTasks = append(batchTasks, t)
			} else {
				singleTasks = append(singleTasks, t)
			}
		}
		if len(batchTasks) > 0 {
			pollBatchTasks(ctx, batcher, channel, batchTasks)
		}
		for _, t := range singleTasks {
			pollSingleTask(ctx, adaptor, channel, t)
		}
		return
	}

	for _, t := range tasks {
		pollSingleTask(ctx, adaptor, channel, t)
	}
}

// privateData PrivateData 反序列化结构
type privateData struct {
	UpstreamTaskID    string `json:"upstream_task_id"`
	UpstreamRequestID string `json:"upstream_request_id"` // 上游提交调用追踪 ID（部分上游返回，可空）
	TaskType          string `json:"task_type"`
	BillingContext    struct {
		Ratios    map[string]any `json:"ratios"`
		ModelName string         `json:"model_name"`
		PreDeduct float64        `json:"pre_deduct"`
	} `json:"billing_context"`
	// PluginState JS 任务插件状态（跨轮透传容器，提交/轮询钩子返回 state 时写入）
	PluginState json.RawMessage `json:"plugin_state,omitempty"`
}

// jsPollContext 逐任务轮询随 taskData 携带给 JS 任务插件桥的任务上下文：最新上游
// 快照与插件状态（回带给钩子的 tasks[]）。非 JS 平台不携带（其余适配器用不到）；
// 快照非法 JSON 时省略，避免整个 taskData 序列化失败。
func jsPollContext(task *common.AsyncTask, pd privateData) (snapshot, state json.RawMessage) {
	if !strings.HasPrefix(task.Platform, "js:") {
		return nil, nil
	}
	if len(task.Data) > 0 && json.Valid(task.Data) {
		snapshot = json.RawMessage(task.Data)
	}
	if len(pd.PluginState) > 0 && json.Valid(pd.PluginState) {
		state = pd.PluginState
	}
	return snapshot, state
}

// persistPluginState 把插件本轮返回的状态写回任务私有数据（仅 plugin_state 键，
// 其余键原样保留）。私有数据创建后只有轮询链写入，读改写无并发竞争。
// 失败仅告警：状态丢一轮不影响终态判定，下一轮插件拿到的是上一次持久化值。
func persistPluginState(ctx context.Context, task *common.AsyncTask, state []byte) {
	var pdMap map[string]json.RawMessage
	if err := json.Unmarshal(task.PrivateData, &pdMap); err != nil {
		g.Log().Warningf(ctx, "poll: persist plugin state for task %s: invalid private data: %v", task.PublicTaskID, err)
		return
	}
	if bytes.Equal(pdMap["plugin_state"], state) {
		return
	}
	pdMap["plugin_state"] = json.RawMessage(state)
	merged, err := json.Marshal(pdMap)
	if err != nil {
		g.Log().Warningf(ctx, "poll: persist plugin state for task %s: %v", task.PublicTaskID, err)
		return
	}
	if err := DefaultAsyncProvider.UpdateTaskPrivateData(ctx, task.ID, merged); err != nil {
		g.Log().Warningf(ctx, "poll: persist plugin state for task %s: %v", task.PublicTaskID, err)
		return
	}
	task.PrivateData = merged
}

// pollSingleTask 轮询单个任务
func pollSingleTask(ctx context.Context, adaptor common.TaskAdaptor, channel *common.ChannelBasicInfo, task *common.AsyncTask) {
	// 从 PrivateData 提取上游任务 ID 和计费上下文
	var pd privateData
	if err := json.Unmarshal(task.PrivateData, &pd); err != nil || pd.UpstreamTaskID == "" {
		g.Log().Warningf(ctx, "poll: invalid private data for task %s", task.PublicTaskID)
		return
	}

	// 查询上游状态（model 供供应商适配器按模型分派协议端点，如 MiniMax v1/v2；
	// 其余适配器按结构体解析 taskData，自动忽略未知键）
	upstreamModel := task.UpstreamModel
	if upstreamModel == "" {
		upstreamModel = task.ModelName
	}
	taskDataMap := map[string]any{
		"task_id":   pd.UpstreamTaskID,
		"use_proxy": parseChannelUseProxy(channel.Settings),
		"model":     upstreamModel,
		// platform 供 JS 任务插件桥（taskchannel/jsbridge）从 taskData 路由到具体插件池
		//（FetchTask 签名不携带渠道信息；其余适配器按结构体解析自动忽略未知键）
		"platform": task.Platform,
	}
	// JS 任务插件：上游快照与插件状态随行，桥回带给钩子的 tasks[].taskData / state
	if snapshot, state := jsPollContext(task, pd); snapshot != nil || state != nil {
		if snapshot != nil {
			taskDataMap["snapshot"] = snapshot
		}
		if state != nil {
			taskDataMap["plugin_state"] = state
		}
	}
	taskData, _ := json.Marshal(taskDataMap)

	// 渠道调试日志（轮询记录，仅段2/段3——后台轮询无客户端交互）：
	// 节流规则 = 只在「状态/进度相对上一次轮询发生变化」时落库（任务行 CAS 前的值即上一次
	// 持久化状态，无需额外存储），防止 15s 轮询周期灌爆 chn_debug_logs；
	// fetch/parse 错误无「上一次」可对比且是轮询排查的主要目标，必记。
	// request_id 复用提交请求原 ID，管理后台按 request_id 筛选可看到提交 + 全部状态转移。
	var dbgSess *common.DebugSession
	var dbgAttempt *common.DebugAttempt
	if pollDebugLogEnabled(channel.Settings, task) {
		dbgSess = common.NewDebugSession(task.RequestID, task.TenantID, task.UserID, task.ApiKeyID, "task_poll:"+task.PublicTaskID)
		dbgAttempt = dbgSess.BeginTaskAttempt(&common.ChannelMeta{
			ChannelID:         channel.ID,
			ChannelName:       channel.Name,
			ChannelType:       channel.Type,
			UpstreamModelName: upstreamModel,
		}, task.ModelName, task.Platform, 0)
	}
	pollCtx := ctx
	if dbgAttempt != nil {
		pollCtx = common.WithDebugAttempt(ctx, dbgAttempt.Capture)
	}

	resp, err := adaptor.FetchTask(pollCtx, channel.BaseURL, channel.ApiKey, taskData)
	if err != nil {
		// 插件缺席（更新窗口/禁用/删除）：本轮跳过，任务保持非终态等插件回归——上游
		// 可能仍在执行且已真实扣费，立即判死退款会造成平台资损。永久缺席由
		// 30 分钟超时网（handleTimedOutTasks → 失败 + 退款）兜底
		if errors.Is(err, jsbridge.ErrPluginNotActive) {
			g.Log().Warningf(ctx, "poll: js plugin for task %s not active, skip this round (waiting plugin return): %v", task.PublicTaskID, err)
			dbgAttempt.MarkFinal(err)
			dbgSess.FinalizeAndSubmit(0, 0)
			return
		}
		g.Log().Warningf(ctx, "poll: fetch task %s: %v", task.PublicTaskID, err)
		dbgAttempt.MarkFinal(err)
		dbgSess.FinalizeAndSubmit(0, 0)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		g.Log().Warningf(ctx, "poll: read response for task %s: %v", task.PublicTaskID, err)
		dbgAttempt.MarkFinal(err)
		dbgSess.FinalizeAndSubmit(0, 0)
		return
	}

	// 解析结果
	taskInfo, err := adaptor.ParseTaskResult(body)
	if err != nil {
		g.Log().Warningf(ctx, "poll: parse result for task %s: %v", task.PublicTaskID, err)
		dbgAttempt.MarkFinal(err)
		dbgSess.FinalizeAndSubmit(0, 0)
		return
	}

	applyTaskPollResult(ctx, task, channel, taskInfo, body, upstreamRespHeaders(resp), pd, dbgSess, dbgAttempt)
}

// applyTaskPollResult 应用单次轮询解析结果：状态 CAS → 终态结算/退款 → 用量日志/审计
// → 产物转存。逐任务路径（pollSingleTask）与批量路径（pollBatchTasks）共用本函数，
// 保证结算口径不因轮询模式分叉。body 为审计用原始响应（批量模式为整批共享响应体；
// task.Data 优先取 taskInfo.Data 的任务级数据，批量插件由桥填充分项快照）。
func applyTaskPollResult(
	ctx context.Context,
	task *common.AsyncTask,
	channel *common.ChannelBasicInfo,
	taskInfo *common.TaskInfo,
	body []byte,
	respHeaders map[string]string,
	pd privateData,
	dbgSess *common.DebugSession,
	dbgAttempt *common.DebugAttempt,
) {
	// 非终态且本轮未上报进度：保持上一轮落库值（详见 backfillPollProgress）
	backfillPollProgress(taskInfo, task)
	// 状态变化判定 + 调试记录提交（CAS 更新 task.Status 之前，task 行内即上一次轮询值）
	if pollStateChanged(taskInfo, task) {
		dbgAttempt.MarkFinal(nil)
		dbgSess.FinalizeAndSubmit(0, 0)
	}

	// CAS 更新状态
	oldStatus := task.Status
	task.Status = string(taskInfo.Status)
	task.Progress = taskInfo.Progress
	// 批量模式 body 是整批响应：task.Data 必须是任务自身快照（taskInfo.Data，
	// 由桥/适配器填充分项数据），缺失时回落原始 body（逐任务路径行为不变）
	if len(taskInfo.Data) > 0 {
		task.Data = taskInfo.Data
	} else {
		task.Data = body
	}

	if taskInfo.FailReason != "" {
		task.FailReason = taskInfo.FailReason
	}

	now := time.Now()
	switch {
	case taskInfo.Status == common.TaskStatusInProgress:
		task.StartTime = &now
	case taskInfo.Status.IsTerminal():
		task.FinishTime = &now
		if task.StartTime == nil {
			task.StartTime = &now
		}
		// 保留上游返回的 token 用量
		if taskInfo.TotalTokens > 0 {
			task.CompletionTokens = taskInfo.CompletionTokens
			task.PromptTokens = taskInfo.PromptTokens
			task.TotalTokens = taskInfo.TotalTokens
		}
	}

	if err := DefaultAsyncProvider.UpdateTaskCAS(ctx, task, oldStatus); err != nil {
		g.Log().Debugf(ctx, "poll: CAS conflict for task %s (status changed by another process): %v", task.PublicTaskID, err)
		return
	}

	// JS 任务插件状态：本轮返回即覆盖（省略 = 保持原值），下一轮回带给插件
	if len(taskInfo.PluginState) > 0 {
		persistPluginState(ctx, task, taskInfo.PluginState)
	}

	if taskInfo.Status.IsTerminal() {
		DecrActiveTask()
		monitor.UnregisterRequestByTaskID(task.PublicTaskID)
	}

	// 处理终态
	if taskInfo.Status == common.TaskStatusSuccess {
		// 终态若上游返回了更准确的实际规格（分辨率/时长/参考素材），合并回任务 request_meta
		if merged, changed := common.MergeRequestMetaMaterialUsage(task.RequestMeta, taskInfo.MaterialUsage); changed {
			task.RequestMeta = merged
		}
		task.ResultURL = taskInfo.ResultURL
		DefaultAsyncProvider.UpdateTask(ctx, task) // 更新 result_url（及合并后的 request_meta）

		// 结算计费。用量日志写入原则：结算成功且 billing_settled 已落库才写——
		// 结算失败/落库失败时延后到 handleUnsettledTasks 重试结算成功后补写，
		// 防止「日志记重算额、钱包按预扣兜底扣」的金额漂移，或同请求出现两条用量记录
		var settleResult *common.SettlementResult
		usageLogDeferred := false
		if task.PreDeductAmount.GreaterThan(billing.Zero) && !task.BillingSettled {
			taskBilling := billing.NewTaskBillingProvider()
			actualCost := resolveSuccessCost(ctx, taskBilling, task, pd.BillingContext.Ratios, taskInfo)

			task.ActualCost = actualCost
			// 结算前先持久化重算出的实际费用：结算失败、「结算成功但已结算标记落库失败」两个
			// 窗口里重试网都按已落库的同金额重放——ActualCost 缺席时重试回落预扣额，补写的
			// 用量日志/任务行会与钱包实际扣款漂移。失败分支仅在此次也未落库时补试一次
			costPersisted := DefaultAsyncProvider.UpdateTask(ctx, task) == nil
			if !costPersisted {
				g.Log().Warningf(ctx, "poll: persist actual cost for task %s failed", task.PublicTaskID)
			}
			var settleErr error
			settleResult, settleErr = taskBilling.SettleTaskSuccess(ctx, task.TenantID, task.UserID, task.ApiKeyID, task.ChannelID, task.ModelName, task.RequestID, actualCost, task.PreDeductAmount, taskInfo.TotalTokens, taskInfo.CompletionTokens, taskInfo.MaterialUsage, pd.BillingContext.Ratios, task.PublicTaskID, task.CreatedAt)
			if settleErr != nil {
				// 结算失败（Redis/DB 抖动等）：重试网按上面已持久化的实际费用重放结算，
				// 避免「预扣兜底扣款 ≠ 重算金额」；用量日志延后补写
				g.Log().Warningf(ctx, "poll: settle task %s: %v (usage log deferred to settle retry)", task.PublicTaskID, settleErr)
				usageLogDeferred = true
				if !costPersisted {
					if uErr := DefaultAsyncProvider.UpdateTask(ctx, task); uErr != nil {
						g.Log().Warningf(ctx, "poll: persist actual cost for task %s retry failed: %v", task.PublicTaskID, uErr)
					}
				}
			} else {
				task.BillingSettled = true
				// 幂等重复结算（DuplicateSkip）不得重复累加 Key 额度。
				// 额度随扣款累计（与落库结果解耦）：settled 落库失败时重试按 DuplicateSkip 跳过，恰好一次
				if settleResult == nil || !settleResult.DuplicateSkip {
					taskBilling.IncrApiKeyQuotaUsed(ctx, task.ApiKeyID, actualCost)
				}
				// CAS 抢占「已结算」标记：赢家负责写用量日志，输家说明重试网已抢先标记并补写，
				// 双方据此保证每请求至多一条。标记失败（DB 抖动）时本方不写，由重试网赢家补写
				claimed, mErr := DefaultAsyncProvider.MarkTaskSettled(ctx, task)
				if mErr != nil {
					g.Log().Warningf(ctx, "poll: mark settled task %s failed, defer usage log: %v", task.PublicTaskID, mErr)
					usageLogDeferred = true
				} else if !claimed {
					g.Log().Debugf(ctx, "poll: task %s already marked settled by retry net, skip usage log", task.PublicTaskID)
					usageLogDeferred = true
				}
			}
			billing.CleanupPreDeduct(ctx, task.TenantID, task.RequestID+"_adjust")
		}
		g.Log().Infof(ctx, "poll: task %s completed", task.PublicTaskID)

		// 记录用量日志（结算已确认或本就无需结算时；延后的由重试网补写）
		if !usageLogDeferred {
			recordTaskUsage(task, channel, true, "", settleResult)
		}

		// 更新审计记录（任务终态与计费解耦，始终立即落）
		recordTaskCompletionAudit(task, "SUCCESS", string(body), respHeaders)

		// JS 插件产物转存（声明式：插件只指路，字节由宿主流水线搬运到对象存储，
		// 完成后改写 task.Data 中的 URL——renderTask 因此自动呈现本地 OSS 链接）。
		// 异步执行不阻塞轮询循环；失败回落原上游 URL，由 sweep 周期重试
		if len(taskInfo.Artifacts) > 0 {
			artifact.EnqueueTransfer(ctx, task, taskInfo.Artifacts)
		}
	} else if taskInfo.Status == common.TaskStatusFailure {
		// 退还预扣费用。失败行用量日志与成功行同一原则：退款成功且认领「已结算」标记后写
		// ——退款/认领失败延后到 handleUnsettledTasks 补写，每请求至多一条；
		// 零预扣任务不进重试网，跳过结算块直接写
		usageLogDeferred := false
		if task.PreDeductAmount.GreaterThan(billing.Zero) && !task.BillingSettled {
			taskBilling := billing.NewTaskBillingProvider()
			if err := taskBilling.SettleTaskFailed(ctx, task.TenantID, task.RequestID, task.PreDeductAmount); err != nil {
				g.Log().Warningf(ctx, "poll: refund failed task %s: %v (usage log deferred to retry net)", task.PublicTaskID, err)
				usageLogDeferred = true
			} else {
				task.BillingSettled = true
				if claimed, mErr := DefaultAsyncProvider.MarkTaskSettled(ctx, task); mErr != nil {
					g.Log().Warningf(ctx, "poll: mark refunded task %s failed, defer usage log: %v", task.PublicTaskID, mErr)
					usageLogDeferred = true
				} else {
					usageLogDeferred = !claimed
				}
			}
			billing.CleanupPreDeduct(ctx, task.TenantID, task.RequestID+"_adjust")
		}
		g.Log().Infof(ctx, "poll: task %s failed: %s", task.PublicTaskID, task.FailReason)

		// 记录用量日志（退款已确认或本就无需结算时；延后的由重试网补写）
		if !usageLogDeferred {
			recordTaskUsage(task, channel, false, task.FailReason, nil)
		}

		// 更新审计记录（任务终态与计费解耦，始终立即落）
		recordTaskCompletionAudit(task, "FAILURE", string(body), respHeaders)
	}
}

// taskCostRecalculator resolveSuccessCost 依赖的重算能力（common.TaskBillingProvider 的子集，
// 便于单测注入桩）。
type taskCostRecalculator interface {
	RecalculateByMaterials(ctx context.Context, tenantID int64, modelName string, ratios map[string]any, usage *common.TaskMaterialUsage, billAt time.Time) (decimal.Decimal, bool, error)
	RecalculateByTokens(ctx context.Context, tenantID int64, modelName string, totalTokens int, ratios map[string]any, billAt time.Time) (decimal.Decimal, error)
}

// resolveSuccessCost 成功终态的实际费用，按可信度依次取用，都未命中保持预扣额：
//  1. 上游直接报价（taskInfo.ActualCost；当前适配器均不填）；
//  2. 素材计量重算——按官方 usage 计量（输入视频时长/图片张数/输出秒数）重算，链接素材的
//     时长提交时不可知，此为最终计费依据。仅模型配置了计费方案 / 按秒 / 公式时适用（ok=true）；
//  3. token 重算——用上游 total_tokens + 保存的 ratios 重算（count 不参与重算乘法，快照侧由
//     collectTaskBillingFacts 按计费模式统一剔除，见其注释）。
//
// 第 2、3 步不互斥：素材重算不适用或失败时继续尝试 token 重算。JS 任务插件只要上报了用量
// 就带 MaterialUsage（哪怕只报 token 计量），此前「有 MaterialUsage 即短路」让 token 计价
// 模型的 token 重算从未执行，按预扣额成交。
func resolveSuccessCost(ctx context.Context, recalculator taskCostRecalculator, task *common.AsyncTask, ratios map[string]any, taskInfo *common.TaskInfo) decimal.Decimal {
	if taskInfo.ActualCost > 0 {
		return billing.NewFromFloat(taskInfo.ActualCost)
	}
	if taskInfo.MaterialUsage != nil {
		materialCost, ok, err := recalculator.RecalculateByMaterials(ctx, task.TenantID, task.ModelName, ratios, taskInfo.MaterialUsage, task.CreatedAt)
		switch {
		case err != nil:
			g.Log().Warningf(ctx, "poll: recalculate by materials task %s: %v", task.PublicTaskID, err)
		case ok:
			return materialCost
		}
	}
	if taskInfo.TotalTokens > 0 && ratios != nil {
		if tokenCost, err := recalculator.RecalculateByTokens(ctx, task.TenantID, task.ModelName, taskInfo.TotalTokens, ratios, task.CreatedAt); err == nil && tokenCost.GreaterThan(billing.Zero) {
			return tokenCost
		}
	}
	return task.PreDeductAmount
}

// FinalizeTaskImmediate 同步即完成任务的立即终态化（jsbridge parseSubmitResponse
// 返回 immediate 的路径）：复用轮询终态管线 applyTaskPollResult——结算/退款、用量
// 日志、审计、产物转存与轮询到达终态完全同口径。返回终态化后的任务（失败返回 nil）。
func FinalizeTaskImmediate(ctx context.Context, task *common.AsyncTask, channel *common.ChannelBasicInfo, info *common.TaskInfo) *common.AsyncTask {
	if task == nil || info == nil || !info.Status.IsTerminal() {
		return nil
	}
	var pd privateData
	if err := json.Unmarshal(task.PrivateData, &pd); err != nil {
		g.Log().Warningf(ctx, "finalize immediate %s: invalid private data: %v", task.PublicTaskID, err)
		return nil
	}
	auditBody := info.Data
	if len(auditBody) == 0 {
		auditBody = task.Data
	}
	applyTaskPollResult(ctx, task, channel, info, auditBody, nil, pd, nil, nil)
	return task
}

// batchPolledTask 批量轮询的任务包装（任务 + 其计费上下文）。
type batchPolledTask struct {
	task *common.AsyncTask
	pd   privateData
}

// pollBatchTasks 批量轮询：按（渠道 × 平台）分组一次上游往返，逐任务复用
// applyTaskPollResult。上游未回报的任务本轮保持现状（部分返回是批量上游常态）。
// 调试日志：批量路径不做逐任务四段报文捕获（一次往返对应多任务，逐任务捕获语义
// 不成立），排查依赖任务日志与插件 utils.log。
func pollBatchTasks(ctx context.Context, batcher common.BatchTaskPoller, channel *common.ChannelBasicInfo, tasks []*common.AsyncTask) {
	// 按 Platform 分组（同渠道可能混多个 JS 插件——渠道按模型路由的场景）
	groups := make(map[string][]batchPolledTask)
	order := make([]string, 0)
	for _, task := range tasks {
		var pd privateData
		if err := json.Unmarshal(task.PrivateData, &pd); err != nil || pd.UpstreamTaskID == "" {
			g.Log().Warningf(ctx, "poll: invalid private data for task %s", task.PublicTaskID)
			continue
		}
		if _, ok := groups[task.Platform]; !ok {
			order = append(order, task.Platform)
		}
		groups[task.Platform] = append(groups[task.Platform], batchPolledTask{task: task, pd: pd})
	}

	for _, platform := range order {
		wrapped := groups[platform]
		refs := make([]common.BatchTaskRef, 0, len(wrapped))
		for _, w := range wrapped {
			refs = append(refs, common.BatchTaskRef{
				Platform: platform,
				TaskID:   w.pd.UpstreamTaskID,
				TaskData: w.task.Data,
				State:    w.pd.PluginState,
			})
		}

		resp, err := batcher.FetchBatchTasks(ctx, channel.BaseURL, channel.ApiKey, refs)
		if err != nil {
			// 插件缺席（更新窗口/禁用/删除）：整批任务本轮跳过，保持非终态等插件回归——
			// 上游可能仍在执行且已真实扣费，立即判死退款会造成平台资损。永久缺席由
			// 30 分钟超时网兜底（handleTimedOutTasks → 失败 + 退款）
			if errors.Is(err, jsbridge.ErrPluginNotActive) {
				g.Log().Warningf(ctx, "poll: js plugin for channel %d platform %s not active, skip %d tasks this round (waiting plugin return): %v",
					channel.ID, platform, len(refs), err)
				continue
			}
			g.Log().Warningf(ctx, "poll: batch fetch channel %d platform %s (%d tasks): %v", channel.ID, platform, len(refs), err)
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			g.Log().Warningf(ctx, "poll: batch read channel %d: %v", channel.ID, readErr)
			continue
		}
		infos, parseErr := batcher.ParseBatchTasks(body)
		if parseErr != nil {
			g.Log().Warningf(ctx, "poll: batch parse channel %d platform %s: %v", channel.ID, platform, parseErr)
			continue
		}
		respHeaders := upstreamRespHeaders(resp)

		for _, w := range wrapped {
			info := infos[w.pd.UpstreamTaskID]
			if info == nil {
				// 上游本轮未回报该任务：保持现状，等下一轮
				g.Log().Debugf(ctx, "poll: batch task %s not reported upstream this round", w.task.PublicTaskID)
				continue
			}
			// 审计只落本任务快照：整批 body 含同渠道其他租户的任务数据，
			// 原样写进每个任务的审计行会构成跨租户泄漏（与 FinalizeTaskImmediate 同口径）
			auditBody := info.Data
			if len(auditBody) == 0 {
				auditBody = w.task.Data
			}
			applyTaskPollResult(ctx, w.task, channel, info, auditBody, respHeaders, w.pd, nil, nil)
		}
	}
}

// recordTaskUsage 异步记录视频/音乐等异步任务的用量日志。
// usage doc 的素材计量与重试网同源：统一走 recoverTerminalFacts 从持久化的终态
// 响应体重解析（任务行不存素材计量），保证首写与补写的 doc/列一致
func recordTaskUsage(task *common.AsyncTask, channel *common.ChannelBasicInfo, success bool, errMsg string, settleResult *common.SettlementResult) {
	relay.NewDataProvider().RecordUsage(context.Background(),
		buildTaskUsageRecord(task, channel, success, errMsg, settleResult, nil))
}

// buildTaskUsageRecord 构造异步任务的用量记录（纯函数，便于单测）。
// 费用列口径与同步链路（relay_handler）严格一致：
//   - total_cost  = BaseCost，不含租户/时段折扣的基础费用（任务路径仍含请求级
//     附加乘数——video_input 折扣等属请求定价结构，见 billing.preMultiplierCost）；
//   - actual_cost = ActualCost，折扣后的实际扣款。
//
// 此前任务路径把 actual 同时写进两列，与同步路径的 BaseCost 语义分叉，
// 折扣租户下 SUM(total_cost) 类趋势统计（同步行折前、任务行折后）口径混杂。
//
// buildTaskUsageRecord 构造异步任务的用量记录（纯函数，便于单测）。
// 费用列口径与同步链路（relay_handler）严格一致：
//   - total_cost  = BaseCost，不含租户/时段折扣的基础费用（任务路径仍含请求级
//     附加乘数——video_input 折扣等属请求定价结构，见 billing.preMultiplierCost）；
//   - actual_cost = ActualCost，折扣后的实际扣款。
//
// 此前任务路径把 actual 同时写进两列，与同步路径的 BaseCost 语义分叉，
// 折扣租户下 SUM(total_cost) 类趋势统计（同步行折前、任务行折后）口径混杂。
//
// material 为已解析的素材计量：生产路径统一传 nil 由内部 recoverTerminalFacts
// 重解析兜底（与重试结算同一函数同一输入，幂等），仅供单测注入预设值
func buildTaskUsageRecord(task *common.AsyncTask, channel *common.ChannelBasicInfo, success bool, errMsg string, settleResult *common.SettlementResult, material *common.TaskMaterialUsage) *common.UsageRecord {
	// token 列兜底：任务行已持久化 token 三元组（轮询终态回收/重试网重解析均会写回），
	// 但存在解析失败为零值的窗口；成功任务从终态响应体重解析补齐，与结算口径一致。
	// 素材计量任务行不落库，成功任务同步重解析一次供 usage doc 使用（channel 缺失
	// 或解析失败返回零值，仅损失 doc 保真度，费用列不受影响——金额来自 ActualCost）
	promptTokens, completionTokens := task.PromptTokens, task.CompletionTokens
	if success {
		p, c, total, mu := recoverTerminalFacts(channel, task.Data)
		if material == nil && mu != nil {
			material = mu
		}
		if task.TotalTokens <= 0 && total > 0 {
			promptTokens, completionTokens = p, c
		}
	}
	latencyMs := 0
	if task.SubmitTime != nil && task.FinishTime != nil {
		latencyMs = int(task.FinishTime.Sub(*task.SubmitTime).Milliseconds())
	}

	// 提取渠道名称和类型
	var channelName string
	var channelType int
	if channel != nil {
		channelName = channel.Name
		channelType = channel.Type
	}

	status := "success"
	if !success {
		status = "error"
	}

	// 按秒计费任务的视频时长：取提交时计费上下文里的 spec.duration（真实秒数）。
	// 只认 spec.* 事实键——旧 duration 键在部分 adaptor 是乘数语义（如 gemini 1.3），不可作为时长
	// 提取上游请求 ID 落用量日志（排障时凭它在上游定位任务）：
	// 优先 upstream_request_id（上游调用追踪 ID，如 DashScope 顶层 request_id），
	// 未记录时回退 upstream_task_id（任务句柄，轮询同款标识）
	// relay_mode 取提交时随任务持久化的入站模式（/v1/videos、/suno/submit、图片异步化各不相同），
	// 存量任务未持久化时按任务类型回退——sync_image 是图片请求（此前硬编码视频模式属误记），
	// 其余回退视频模式保持既有行为
	durationSeconds := 0
	upstreamRequestID := ""
	relayMode := int(constant.RelayModeVideoGenerations)
	if len(task.PrivateData) > 0 {
		var pdDur struct {
			UpstreamTaskID    string  `json:"upstream_task_id"`
			UpstreamRequestID string  `json:"upstream_request_id"`
			TaskType          string  `json:"task_type"`
			RelayMode         float64 `json:"relay_mode"`
			BillingContext    struct {
				Ratios map[string]any `json:"ratios"`
			} `json:"billing_context"`
		}
		if json.Unmarshal(task.PrivateData, &pdDur) == nil {
			upstreamRequestID = pdDur.UpstreamRequestID
			if upstreamRequestID == "" {
				upstreamRequestID = pdDur.UpstreamTaskID
			}
			if v, ok := pdDur.BillingContext.Ratios["spec.duration"].(float64); ok && v > 0 {
				durationSeconds = int(v)
			}
			if pdDur.TaskType == string(constant.TaskPlatformSyncImage) {
				relayMode = int(constant.RelayModeImagesGenerations)
			}
			if pdDur.RelayMode > 0 {
				relayMode = int(pdDur.RelayMode)
			}
		}
	}

	record := &common.UsageRecord{
		TenantID:    task.TenantID,
		UserID:      task.UserID,
		ApiKeyID:    task.ApiKeyID,
		ChannelID:   task.ChannelID,
		ChannelName: channelName,
		ChannelType: channelType,
		ModelName:   task.ModelName,
		RelayMode:   relayMode,
		RequestType: 3, // async
		LatencyMs:   float64(latencyMs),
		IsStream:    false,
		Success:     success,
		RequestID:   task.RequestID,
		Status:      status,
		// 模型列与同步链路对齐：requested_model 为用户请求模型（任务行即请求模型），
		// upstream_model 为渠道映射后的上游模型（提交时持久化于任务行）。
		// 此前两列全空，租户端按回显模型筛选时任务行不可见
		RequestedModel: task.ModelName,
		UpstreamModel:  task.UpstreamModel,
		// errMsg 可能来自上游 FailReason 原文，租户端用量日志可见，抹除其中的 URL/IP
		ErrorMessage:     helper.RedactMessage(errMsg),
		PromptTokens:     promptTokens,
		CompletionTokens: completionTokens,
		TotalTokens:      task.TotalTokens,
		TotalCost:        billing.InexactFloat64(task.ActualCost),
		ActualCost:       billing.InexactFloat64(task.ActualCost),
		PreDeductAmount:  billing.InexactFloat64(task.PreDeductAmount),
		TaskID:           task.PublicTaskID,

		DurationSeconds: durationSeconds,

		// 任务的上游请求 ID = 调用追踪 ID（上游返回时），否则为任务句柄（轮询同款标识）
		UpstreamRequestID: upstreamRequestID,

		RequestMeta: task.RequestMeta,
	}
	if task.RequestMeta != nil {
		if record.DurationSeconds == 0 && task.RequestMeta.Duration > 0 {
			record.DurationSeconds = int(task.RequestMeta.Duration)
		}
		if relayMode == int(constant.RelayModeImagesGenerations) || relayMode == int(constant.RelayModeImagesEdits) {
			if task.RequestMeta.Count > 0 {
				record.ImageCount = task.RequestMeta.Count
			}
			if task.RequestMeta.Size != "" {
				record.ImageSize = task.RequestMeta.Size
			} else if task.RequestMeta.Resolution != "" {
				record.ImageSize = task.RequestMeta.Resolution
			}
		}
	}

	// 统一精简用量明细文档（与对话族同构）：token 三元组落 input/output，素材计量
	// 落 facts。素材统一来自 recoverTerminalFacts（与重试结算同源），首写与补写的
	// doc 恒一致。失败/超时任务无素材事实不组 facts；token 全零时
	// BuildTaskUsageDetailDoc 返回 nil → usage 列 NULL（不落空文档）
	if !success {
		material = nil
	}
	record.UsageDetail = common.BuildTaskUsageDetailDoc(promptTokens, completionTokens, material, nil)

	// 从结算结果填充计费快照
	if settleResult != nil {
		record.BillingSnapshot = settleResult.BillingSnapshot
		record.BillingSummary = settleResult.BillingSummary
		record.BillingMode = settleResult.BillingMode
		record.BillingSource = settleResult.BillingSource
		record.RateMultiplier = settleResult.RateMultiplier
		record.InputCost = settleResult.InputCost
		record.OutputCost = settleResult.OutputCost
		record.RefundAmount = settleResult.RefundAmount
		record.SupplementAmount = settleResult.SupplementAmount
		record.Currency = billing.Currency(context.Background())
		// total_cost 与同步链路对齐写折扣前基础费用（此前误写 actual，
		// 与 relay_handler 的 BaseCost 口径分叉，见函数头注释）
		record.TotalCost = settleResult.BaseCost
	} else {
		// 失败/超时任务：从定价中获取计费模式与定价来源（仅展示用，取价失败回退默认值）。
		// billing_source 统一为定价来源语义——此前失败行写 "task"、成功行写定价来源，
		// 同一端点成败两态在前端「定价来源」列显示不同维度的值
		record.BillingMode, record.BillingSource = failedTaskBillingMeta(context.Background(), task.TenantID, task.ModelName)
	}

	return record
}

// failedTaskBillingMeta 失败/超时任务的计费模式与定价来源（仅用于用量日志展示）。
// 配置基础设施不可用（如单测环境无 DB 驱动，g.DB() 直接 panic）时回退默认值
// （per_request / 空来源），与 billing.Currency 的单测兜底惯例一致，
// 保证 buildTaskUsageRecord 纯函数可测
func failedTaskBillingMeta(ctx context.Context, tenantID int64, modelName string) (mode, source string) {
	mode, source = "per_request", ""
	defer func() {
		if r := recover(); r != nil {
			// 保持默认值（per_request / 空来源）
		}
	}()
	if pricing, err := billing.GetModelPrice(ctx, tenantID, modelName); err == nil {
		if pricing.BillingMode != "" {
			mode = pricing.BillingMode
		}
		source = pricing.BillingSource
	}
	return mode, source
}

// recordTaskCompletionAudit 更新提交阶段写入的审计记录，补充异步任务最终结果
func recordTaskCompletionAudit(task *common.AsyncTask, status string, resultBody string, upstreamHeaders map[string]string) {
	now := time.Now()

	// 计算从任务提交到完成的端到端延迟
	latencyMs := 0
	if task.SubmitTime != nil {
		latencyMs = int(now.Sub(*task.SubmitTime).Milliseconds())
	}

	relay.NewDataProvider().UpdateTaskAudit(context.Background(), &common.AuditRecord{
		TenantID:            task.TenantID,
		TaskID:              task.PublicTaskID,
		TaskStatus:          status,
		TaskResult:          resultBody,
		TaskUpstreamHeaders: upstreamHeaders,
		TaskCompletedAt:     &now,
		LatencyMs:           latencyMs,
		RequestMeta:         task.RequestMeta,
	})
}

// upstreamRespHeaders 从上游 HTTP 响应中提取响应头
func upstreamRespHeaders(resp *http.Response) map[string]string {
	if resp == nil || resp.Header == nil {
		return nil
	}
	headers := make(map[string]string)
	for k, vals := range resp.Header {
		if len(vals) > 0 {
			headers[k] = vals[0]
		}
	}
	return headers
}

// parseChannelUseProxy 从渠道 Settings JSONB 中提取 use_proxy 字段
func parseChannelUseProxy(settings json.RawMessage) bool {
	var s struct {
		UseProxy bool `json:"use_proxy"`
	}
	if len(settings) > 0 {
		json.Unmarshal(settings, &s)
	}
	return s.UseProxy
}

// pollDebugLogEnabled 判定轮询渠道是否开启调试日志且匹配任务的租户/成员/密钥过滤
// （ChannelBasicInfo.Settings 为 JSONB 原文，按需解析；解析失败视为未开启）
func pollDebugLogEnabled(settings json.RawMessage, task *common.AsyncTask) bool {
	var s common.ChannelSettings
	if len(settings) == 0 || json.Unmarshal(settings, &s) != nil {
		return false
	}
	return s.DebugLogEnabled && s.DebugTargetMatch(task.TenantID, task.UserID, task.ApiKeyID)
}

// pollStateChanged 判定本次轮询结果相对任务行当前持久化状态是否发生变化（状态或进度任一变化）。
// 独立成纯函数以便回归测试；在 CAS 更新 task 之前调用，task 内即上一次轮询持久化的值
func pollStateChanged(taskInfo *common.TaskInfo, task *common.AsyncTask) bool {
	return string(taskInfo.Status) != task.Status || taskInfo.Progress != task.Progress
}

// noReportInProgressProgress 从未上报进度的任务进入 IN_PROGRESS 后的兜底展示进度：
// 恒 0% 直到终态会被用户误读为任务卡死
const noReportInProgressProgress = "30%"

// backfillPollProgress 非终态且本轮未上报进度（旧插件/上游无进度信息）时的回填：
// 上一轮已有非零进度则保持（插件曾上报后停报，不让进度回跳）；从未上报（提交落库
// 的 "0%" 或历史空值行）在 IN_PROGRESS 期给非零兜底（见常量注释），早期状态保持
// 0%。空值直落会让查询端点的 progress 字段随轮询消失（提交 0% → 处理中无字段 →
// 终态 100%）；终态不回填，失败任务保持空进度的既有语义。独立成纯函数以便回归测试
func backfillPollProgress(taskInfo *common.TaskInfo, task *common.AsyncTask) {
	if taskInfo.Status.IsTerminal() || taskInfo.Progress != "" {
		return
	}
	if task.Progress != "" && task.Progress != "0%" {
		taskInfo.Progress = task.Progress
		return
	}
	if taskInfo.Status == common.TaskStatusInProgress {
		taskInfo.Progress = noReportInProgressProgress
		return
	}
	if task.Progress != "" {
		taskInfo.Progress = task.Progress
	} else {
		taskInfo.Progress = "0%"
	}
}
