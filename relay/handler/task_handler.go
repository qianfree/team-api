package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/qianfree/team-api/internal/jsplugin"
	"github.com/qianfree/team-api/internal/jsplugin/contract"
	"github.com/qianfree/team-api/internal/logic/billing"
	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/dto"
	"github.com/qianfree/team-api/relay/helper"
	"github.com/qianfree/team-api/relay/taskchannel"
	_ "github.com/qianfree/team-api/relay/taskchannel/ali"
	_ "github.com/qianfree/team-api/relay/taskchannel/gemini"
	_ "github.com/qianfree/team-api/relay/taskchannel/jsbridge"
	_ "github.com/qianfree/team-api/relay/taskchannel/kling"
	"github.com/qianfree/team-api/relay/taskchannel/midjourney"
	_ "github.com/qianfree/team-api/relay/taskchannel/minimax"
	_ "github.com/qianfree/team-api/relay/taskchannel/sora"
	_ "github.com/qianfree/team-api/relay/taskchannel/suno"
	_ "github.com/qianfree/team-api/relay/taskchannel/volcengine"
)

// TaskRelayContext 异步任务 relay 上下文
type TaskRelayContext struct {
	TenantID        int64
	UserID          int64
	ApiKeyID        int64
	ProjectID       int64
	TaskID          string // 由 HandleTaskSubmit 在创建任务后设置
	RequestID       string
	Writer          http.ResponseWriter
	Request         *http.Request // 可选：用于 Range 内容请求（/v1/videos/{id}/content）
	Scope           string
	ClientIP        string
	KeyRateLimitQps int
	KeyConcurrency  int
	KeyIpWhitelist  string
	KeyTotalQuota   float64
	KeyUsedQuota    float64
	ForwardingTrace *common.ForwardingTrace

	// Protocol 入站协议标识："" 默认（legacy 任务响应格式，task_ 前缀 ID）；
	// videosProtocolOpenAI 切换为 OpenAI Videos 协议（官方 Video 对象响应，video_ 前缀 ID）。
	Protocol string
	// RelayMode 任务 relay 模式：0 = 默认 RelayModeVideoGenerations（现有端点），
	// OpenAI Videos 入站传 RelayModeVideos 以区分审计与监控统计。
	RelayMode int
	// RequestEcho 协议层请求回显（OpenAI Videos 的 prompt/seconds/size），
	// 提交时随 PrivateData 落库，retrieve 时回显给客户端；nil = 无回显。
	RequestEcho any

	// Debug 渠道调试日志会话；nil = 渠道未开启调试（所有方法 nil-safe）。
	// 由 HandleTaskSubmit 在提交前创建，响应写完后经 FinalizeAndSubmit 补段4并提交
	Debug *common.DebugSession

	// RequestMeta 任务请求规格元数据（提交阶段提取，供任务表与提交审计共用）
	RequestMeta *common.RequestMeta
}

func checkTaskIPWhitelist(whitelist string, clientIP string) bool {
	if whitelist == "" {
		return true
	}

	host, _, err := net.SplitHostPort(clientIP)
	if err != nil {
		host = clientIP
	}
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")

	parsedIP := net.ParseIP(host)
	if parsedIP == nil {
		return false
	}

	for _, item := range strings.Split(whitelist, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if item == host {
			return true
		}
		if strings.Contains(item, "/") {
			_, cidr, err := net.ParseCIDR(item)
			if err == nil && cidr.Contains(parsedIP) {
				return true
			}
		}
	}

	return false
}

// HandleTaskSubmit 异步任务提交管线
func HandleTaskSubmit(
	ctx context.Context,
	body []byte,
	path string,
	headers http.Header,
	rc *TaskRelayContext,
	dataProvider common.TaskDataProvider,
	billingProvider common.TaskBillingProvider,
	channelMeta *common.ChannelMeta,
) {
	start := time.Now()
	// 各出口的响应同步写完后走到 defer：补段4并提交调试记录（幂等、nil-safe）。
	// 必须用闭包——直接 defer 方法调用会在注册时求值 latency 与 rc.Debug（恒为 0/nil）
	defer func() {
		rc.Debug.FinalizeAndSubmit(time.Since(start).Milliseconds(), 0)
	}()

	// 0. QPS 限流检查（前置：只依赖认证上下文，超限请求在解析请求体之前被拒绝）
	allowed, limitLevel, _, _, _ := billingProvider.CheckRateLimit(ctx, rc.TenantID, rc.UserID, rc.ApiKeyID, rc.KeyRateLimitQps)
	if !allowed {
		writeTaskError(rc.Writer, http.StatusTooManyRequests, fmt.Sprintf("rate limit exceeded at %s level", limitLevel), "")
		return
	}

	// 1. 解析模型名
	var req map[string]json.RawMessage
	if err := json.Unmarshal(body, &req); err != nil {
		g.Log().Debugf(ctx, "HandleTaskSubmit: invalid request body, err=%v", err)
		writeTaskError(rc.Writer, http.StatusBadRequest, "invalid request body", "")
		return
	}

	modelName := ""
	if v, ok := req["model"]; ok {
		if err := json.Unmarshal(v, &modelName); err != nil {
			g.Log().Debugf(ctx, "HandleTaskSubmit: invalid model field, err=%v", err)
			writeTaskError(rc.Writer, http.StatusBadRequest, "invalid model field", "")
			return
		}
	}
	if modelName == "" {
		writeTaskError(rc.Writer, http.StatusBadRequest, "model is required", "")
		return
	}

	// 任务管线的 relay 模式提前到 scope 闸门之前确定：scope 校验需要按模式判定
	relayMode := rc.RelayMode
	if relayMode == 0 {
		// 入口未显式指定时按请求路径推导（/v1/video/generations、/suno/submit/* 等共用本管线），
		// 推导不出回退视频模式保持既有行为。relay_mode 随任务持久化，终态结算写用量日志时还原
		if m := constant.Path2RelayMode(path); m != constant.RelayModeUnknown {
			relayMode = int(m)
		} else {
			relayMode = int(constant.RelayModeVideoGenerations)
		}
	}
	rc.RequestMeta = common.ExtractTaskRequestMeta(constant.RelayMode(relayMode), body, nil)

	// scope 闸门与同步管线（validateRelayRequest → billing.CheckScope）同口径：此前这里只拦
	// read_only，chat_only/rerank_only 等类型化 scope 的密钥可越权提交按次计费的视频/音乐/异步图片任务
	if !billing.CheckScope(rc.Scope, relayModeString(constant.RelayMode(relayMode))) {
		writeTaskError(rc.Writer, http.StatusForbidden, "API key scope denied", "")
		return
	}
	if rc.KeyIpWhitelist != "" && !checkTaskIPWhitelist(rc.KeyIpWhitelist, rc.ClientIP) {
		writeTaskError(rc.Writer, http.StatusForbidden, "IP address is not allowed", "")
		return
	}
	if !billingProvider.AcquireApiKeyConcurrent(ctx, rc.ApiKeyID, rc.KeyConcurrency) {
		writeTaskError(rc.Writer, http.StatusTooManyRequests, "API key concurrent request limit exceeded", "")
		return
	}
	defer billingProvider.ReleaseApiKeyConcurrent(ctx, rc.ApiKeyID)

	// 2. 确定任务平台
	providerType := constant.ProviderType(channelMeta.ChannelType)
	var platform constant.TaskPlatform
	if providerType == constant.ProviderJSTask {
		// JS 任务插件：平台标识 = js:{plugin_key}，轮询侧据此路由到具体插件池。
		// 渠道必须绑定插件（settings.plugin_key）：模型跨插件可重名，归属只由渠道决定
		pluginKey := channelMeta.Settings.PluginKey
		if pluginKey != "" {
			// JS 插件模型双入口：/pjs 原生路由（分发器已注入解码计划）或标准任务端点
			// （/v1/videos、/v1/video/generations——插件声明 standardVideos 时在此合成
			// 解码计划，等价分发器的 decodeRequest 环节，jsbridge 全链无感复用）。
			// 未声明或非支持端点保持明确拒绝（预扣尚未发生，无资金副作用）。
			if jsplugin.SubmitPlanFromContext(ctx) == nil {
				surface := StandardEntrySurface(path)
				if surface == "" {
					writeTaskError(rc.Writer, http.StatusBadRequest,
						fmt.Sprintf("model %q is served by JS plugin %q; submit via its native routes /pjs/%s/... (this endpoint is not supported for plugin models)", modelName, pluginKey, pluginKey), "")
					return
				}
				plan, err := jsplugin.SynthesizeStandardPlan(ctx, pluginKey, surface, path, body, modelName)
				var roleErr *jsplugin.ReferenceRoleError
				if errors.As(err, &roleErr) {
					writeTaskError(rc.Writer, http.StatusBadRequest,
						fmt.Sprintf("reference role %q is not supported by model %q", roleErr.Role, modelName), common.ErrCodeReferenceNotSupported)
					return
				}
				if err != nil {
					// 解码失败对客户端即请求不可接受；消息可能内嵌密钥/签名片段，同 /pjs 口径净化
					writeTaskError(rc.Writer, http.StatusBadRequest, jsplugin.SanitizeHookMessage(err.Error()), "")
					return
				}
				if plan == nil {
					writeTaskError(rc.Writer, http.StatusBadRequest,
						fmt.Sprintf("model %q is served by JS plugin %q without standard endpoint support (plugin should declare meta.standardVideos); submit via its native routes /pjs/%s/...", modelName, pluginKey, pluginKey), "")
					return
				}
				ctx = jsplugin.WithSubmitPlan(ctx, plan)
			}
			platform = constant.TaskPlatform("js:" + pluginKey)
		} else {
			g.Log().Warningf(ctx, "HandleTaskSubmit: js task channel is not bound to a plugin (model=%s, channelID=%d)", modelName, channelMeta.ChannelID)
			writeTaskError(rc.Writer, http.StatusBadRequest, "js task channel is not bound to a plugin (settings.plugin_key)", "")
			return
		}
	} else {
		var ok bool
		platform, ok = constant.ProviderTypeToTaskPlatform(providerType)
		if !ok {
			g.Log().Warningf(ctx, "HandleTaskSubmit: unsupported task platform, channelType=%d, modelName=%s", channelMeta.ChannelType, modelName)
			writeTaskError(rc.Writer, http.StatusBadRequest, "unsupported task platform", "")
			return
		}
	}

	// 3. 获取 TaskAdaptor
	adaptor, err := taskchannel.GetAdaptor(providerType)
	if err != nil {
		g.Log().Errorf(ctx, "HandleTaskSubmit: adaptor not found, providerType=%d, err=%v", providerType, err)
		writeTaskError(rc.Writer, http.StatusInternalServerError, err.Error(), "")
		return
	}

	g.Log().Debugf(ctx, "HandleTaskSubmit: modelName=%s, platform=%s, channelID=%d, channelType=%d, baseURL=%s, upstreamModel=%s", modelName, platform, channelMeta.ChannelID, channelMeta.ChannelType, channelMeta.BaseURL, channelMeta.UpstreamModelName)

	// 4. 构建 RelayInfo
	// 渠道调试日志：开关开启且匹配目标过滤时创建会话（捕获段1 + 包装段4 writer），
	// 提交为单次尝试（retry_index=0），捕获器经 attemptCtx 注入传输层镜像段2/3。
	// writer 层级：审计 capture（外层，入口胶水包）← DebugClientWriter（内层），与同步链路同构
	var dbgAttempt *common.DebugAttempt
	if channelMeta.Settings.DebugLogEnabled &&
		channelMeta.Settings.DebugTargetMatch(rc.TenantID, rc.UserID, rc.ApiKeyID) {
		rc.Debug = common.NewDebugSession(rc.RequestID, rc.TenantID, rc.UserID, rc.ApiKeyID, path)
		rc.Debug.CaptureClientRequest(headers, body)
		dw := common.NewDebugClientWriter(rc.Writer)
		rc.Debug.SetClientWriter(dw)
		rc.Writer = dw
		dbgAttempt = rc.Debug.BeginTaskAttempt(channelMeta, modelName,
			relayModeString(constant.RelayMode(relayMode)), 0)
	}
	attemptCtx := ctx
	if dbgAttempt != nil {
		attemptCtx = common.WithDebugAttempt(ctx, dbgAttempt.Capture)
	}

	info := &common.RelayInfo{
		Context:         attemptCtx,
		TenantID:        rc.TenantID,
		UserID:          rc.UserID,
		ApiKeyID:        rc.ApiKeyID,
		RequestID:       rc.RequestID,
		RelayMode:       relayMode,
		OriginModelName: modelName,
		RequestURLPath:  path,
		RequestHeaders:  headers,
		StartTime:       time.Now(),
		ChannelMeta:     channelMeta,
	}
	adaptor.Init(info)
	dbgAttempt.CaptureProtocol(info)

	// 5. 校验请求
	if taskErr := adaptor.ValidateRequest(ctx, info, body); taskErr != nil {
		g.Log().Warningf(ctx, "HandleTaskSubmit: validate failed, model=%s, err=%s", modelName, taskErr.Message)
		writeTaskError(rc.Writer, taskErr.StatusCode, taskErr.Message, taskErr.ErrCode)
		return
	}

	// 5.5 扩展字段 extra：预扣前校验（形态 + 保护键），构建上游请求体后平铺深合并。
	// JS 插件自行构建上游请求，extra 留在任务体内由插件解码钩子按需读取，网关不合并
	var extra map[string]any
	if providerType != constant.ProviderJSTask {
		var taskErr *common.TaskError
		if extra, taskErr = common.ParseTaskExtra(req[common.ExtraFieldName]); taskErr == nil {
			var protected []string
			if p, ok := adaptor.(common.ExtraProtectedPathsProvider); ok {
				protected = p.ExtraProtectedPaths()
			}
			taskErr = common.ValidateTaskExtra(extra, protected)
		}
		if taskErr != nil {
			writeTaskError(rc.Writer, taskErr.StatusCode, taskErr.Message, taskErr.ErrCode)
			return
		}
	}

	// 6. 估算计费 + 预扣（ratios 为计费上下文：float64 乘数 + spec.* 规格事实值；
	// body 同传给 EstimateTaskCost 供参数倍率按归一化任务体匹配，命中注入 ratios）
	ratios, estimateErr := estimateTaskRatios(ctx, adaptor, info, body)
	if estimateErr != nil {
		g.Log().Warningf(ctx, "HandleTaskSubmit: estimate billing rejected, model=%s, status=%d, err=%s",
			modelName, estimateErr.StatusCode, estimateErr.Message)
		writeTaskError(rc.Writer, estimateErr.StatusCode, estimateErr.Message, estimateErr.ErrCode)
		return
	}
	if ratios == nil {
		// 计费层会向 ratios 注入冻结值（参数倍率命中、公式求值上下文），nil 时注入丢失
		ratios = map[string]any{}
	}
	estimatedCost, err := billingProvider.EstimateTaskCost(ctx, rc.TenantID, modelName, ratios, body, headers)
	if err != nil {
		if errors.Is(err, common.ErrBillingFormulaEval) {
			g.Log().Warningf(ctx, "HandleTaskSubmit: billing formula rejected request, model=%s, err=%v", modelName, err)
			writeTaskError(rc.Writer, http.StatusBadRequest, common.ErrBillingFormulaEval.Error(), "")
			return
		}
		// 未配价模型 fail-closed：与同步路径同文案的请求错误，而非按占位价放行
		if errors.Is(err, common.ErrModelPricingNotConfigured) {
			g.Log().Errorf(ctx, "HandleTaskSubmit: model pricing not configured, model=%s, err=%v", modelName, err)
			writeTaskError(rc.Writer, http.StatusBadRequest, "model pricing not configured: "+modelName, "")
			return
		}
		// 其余（取价故障、方案未注册等定价异常）是内部错误：完整错误链只进日志，
		// 不向客户端泄露内部细节
		g.Log().Errorf(ctx, "HandleTaskSubmit: estimate cost failed, model=%s, err=%v", modelName, err)
		writeTaskError(rc.Writer, http.StatusInternalServerError, "billing temporarily unavailable", "")
		return
	}
	g.Log().Debugf(ctx, "HandleTaskSubmit: estimatedCost=%.4f", estimatedCost.InexactFloat64())

	if err := billingProvider.CheckApiKeyQuota(ctx, rc.ApiKeyID, estimatedCost); err != nil {
		writeTaskError(rc.Writer, http.StatusPaymentRequired, "API key quota exceeded", "")
		return
	}

	preDeductAmount, err := billingProvider.PreDeductTask(ctx, rc.TenantID, rc.RequestID, estimatedCost, modelName)
	if err != nil {
		// 钱包余额不足 → 402；其余（DB/Redis 故障）为内部错误 → 500，
		// 冒充 402 会误导排障方向（与 RelayHandler 预扣段同口径）；
		// 诊断信息（预估费用/可用额度）不透出接口，仅由 wallet 层落 Warning 日志
		if errors.Is(err, common.ErrInsufficientBalance) {
			g.Log().Warningf(ctx, "HandleTaskSubmit: pre-deduct rejected, model=%s, err=%v", modelName, err)
			writeTaskError(rc.Writer, http.StatusPaymentRequired, "insufficient balance", "")
			return
		}
		g.Log().Errorf(ctx, "HandleTaskSubmit: pre-deduct internal error, model=%s, err=%v", modelName, err)
		writeTaskError(rc.Writer, http.StatusInternalServerError, "billing temporarily unavailable", "")
		return
	}

	// 7. 构建并发送请求
	requestBody, err := adaptor.BuildRequestBody(ctx, info, body)
	if err != nil {
		if err := billingProvider.SettleTaskFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount); err != nil {
			g.Log().Errorf(ctx, "HandleTaskSubmit: SettleTaskFailed error, requestID=%s, amount=%.6f, err=%v", rc.RequestID, preDeductAmount.InexactFloat64(), err)
		}
		g.Log().Errorf(ctx, "HandleTaskSubmit: build request failed, model=%s, err=%v", modelName, err)
		dbgAttempt.MarkFinal(err)
		writeTaskError(rc.Writer, http.StatusInternalServerError, "build request failed: "+err.Error(), "")
		return
	}
	if len(extra) > 0 {
		merged, mergeErr := common.MergeTaskExtra(requestBody, extra)
		if mergeErr != nil {
			if err := billingProvider.SettleTaskFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount); err != nil {
				g.Log().Errorf(ctx, "HandleTaskSubmit: SettleTaskFailed error, requestID=%s, amount=%.6f, err=%v", rc.RequestID, preDeductAmount.InexactFloat64(), err)
			}
			g.Log().Warningf(ctx, "HandleTaskSubmit: merge extra failed, model=%s, err=%v", modelName, mergeErr)
			dbgAttempt.MarkFinal(mergeErr)
			writeTaskError(rc.Writer, http.StatusBadRequest, "extra is not supported by this channel: "+mergeErr.Error(), common.ErrCodeInvalidExtra)
			return
		}
		requestBody = merged
	}

	resp, err := adaptor.DoRequest(attemptCtx, info, requestBody)
	if err != nil {
		if err := billingProvider.SettleTaskFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount); err != nil {
			g.Log().Errorf(ctx, "HandleTaskSubmit: SettleTaskFailed error, requestID=%s, amount=%.6f, err=%v", rc.RequestID, preDeductAmount.InexactFloat64(), err)
		}
		// 上游请求失败（网络/超时/拒绝等）属预期内运营事件，非代码 bug：
		// 用 Warningf 避免 glog 对 ERROR+ 自动打印调用栈污染日志（与 :229 upstream response error 一致）。
		g.Log().Warningf(ctx, "HandleTaskSubmit: upstream request failed, model=%s, err=%v", modelName, err)
		dbgAttempt.MarkFinal(err)
		writeTaskError(rc.Writer, http.StatusBadGateway, helper.SafeUpstreamErrorMessage(err), "")
		return
	}
	defer resp.Body.Close()

	g.Log().Debugf(ctx, "HandleTaskSubmit: upstream responded status=%d", resp.StatusCode)

	// 8. 解析响应
	upstreamTaskID, taskData, taskErr := adaptor.DoResponse(ctx, resp, info)
	if taskErr != nil {
		if err := billingProvider.SettleTaskFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount); err != nil {
			g.Log().Errorf(ctx, "HandleTaskSubmit: SettleTaskFailed error, requestID=%s, amount=%.6f, err=%v", rc.RequestID, preDeductAmount.InexactFloat64(), err)
		}
		g.Log().Warningf(ctx, "HandleTaskSubmit: upstream response error, model=%s, status=%d, message=%q, body=%s", modelName, taskErr.StatusCode, taskErr.Message, string(taskData))
		dbgAttempt.MarkFinal(taskErr)
		writeTaskError(rc.Writer, taskErr.StatusCode, taskErr.Message, taskErr.ErrCode)
		return
	}

	// 9. 调整计费
	adjustedRatios := adaptor.AdjustBillingOnSubmit(info, taskData)
	if adjustedRatios != nil {
		// 重估失败（如表达式计费公式在调整后的 ratios 上求值出错）时保留原预扣，
		// 不得以零值调整——那会把预扣全额退回、任务变成免费
		if newCost, estErr := billingProvider.EstimateTaskCost(ctx, rc.TenantID, modelName, adjustedRatios, body, headers); estErr != nil {
			g.Log().Warningf(ctx, "HandleTaskSubmit: re-estimate after submit failed, keep pre-deduct %.6f, model=%s, err=%v",
				preDeductAmount.InexactFloat64(), modelName, estErr)
		} else {
			preDeductAmount, _ = billingProvider.AdjustTaskBilling(ctx, rc.TenantID, rc.RequestID, preDeductAmount, newCost)
		}
	}

	// 9.5 合并最终 ratios 用于结算时还原
	finalRatios := ratios
	if adjustedRatios != nil {
		if finalRatios == nil {
			finalRatios = adjustedRatios
		} else {
			merged := make(map[string]any, len(finalRatios)+len(adjustedRatios))
			for k, v := range finalRatios {
				merged[k] = v
			}
			for k, v := range adjustedRatios {
				merged[k] = v
			}
			finalRatios = merged
		}
	}

	// 10. 生成公开任务 ID 并创建记录（OpenAI Videos 协议用 video_ 前缀对齐官方形态）
	publicTaskID := generatePublicTaskID()
	if rc.Protocol == videosProtocolOpenAI {
		publicTaskID = generatePublicTaskIDWithPrefix("video")
	}
	now := time.Now()

	// 上游调用追踪 ID：优先响应头（与同步对话链路 helper.ExtractUpstreamRequestID 同源，
	// 覆盖 OpenAI/Anthropic 等返回标准头的上游）；无候选头时由供应商可选能力从提交
	// 响应体提取（如 DashScope 顶层 request_id）。与 upstream_task_id（任务句柄）互补
	upstreamRequestID := helper.ExtractUpstreamRequestID(resp.Header)
	if upstreamRequestID == "" {
		if ex, ok := adaptor.(common.UpstreamRequestIDExtractor); ok {
			upstreamRequestID = ex.ExtractUpstreamRequestID(taskData)
		}
	}

	privateDataMap := map[string]any{
		"upstream_task_id": upstreamTaskID,
		"task_type":        platform,
		// 入站 relay 模式随任务持久化：结算写用量日志时还原（/v1/videos、/suno、图片异步端点
		// 共用任务管线，终态离线结算时已无 HTTP 上下文可查）
		"relay_mode": relayMode,
		"billing_context": map[string]any{
			"ratios":     finalRatios,
			"model_name": modelName,
			// pre_deduct 快照落 JSONB，读取端 privateData.PreDeduct 为 float64。
			// decimal 默认 MarshalJSON 带引号（"0.1"），会导致读取端反序列化整个 blob 失败，
			// 进而 Ratios 也读不出、轮询判为「invalid private data」。故此处显式转 float64。
			"pre_deduct": preDeductAmount.InexactFloat64(),
		},
	}
	if upstreamRequestID != "" {
		privateDataMap["upstream_request_id"] = upstreamRequestID
	}
	if rc.RequestEcho != nil {
		privateDataMap["request_echo"] = rc.RequestEcho
	}
	// JS 任务插件状态（parseSubmitResponse 返回的 state，任务桥回填解码计划）：
	// 随私有数据持久化，轮询时回带给插件；不进 data（data 对客户端可见）
	if plan := jsplugin.SubmitPlanFromContext(ctx); plan != nil && len(plan.State) > 0 {
		privateDataMap["plugin_state"] = json.RawMessage(plan.State)
	}
	privateData, _ := json.Marshal(privateDataMap)

	requestMeta := common.ExtractTaskRequestMeta(constant.RelayMode(relayMode), body, finalRatios)
	rc.RequestMeta = requestMeta

	task := &common.AsyncTask{
		PublicTaskID:    publicTaskID,
		RequestID:       rc.RequestID,
		Platform:        string(platform),
		Action:          "generate",
		Status:          "SUBMITTED",
		Progress:        "0%",
		TenantID:        rc.TenantID,
		UserID:          rc.UserID,
		ApiKeyID:        rc.ApiKeyID,
		ChannelID:       channelMeta.ChannelID,
		ModelName:       modelName,
		UpstreamModel:   channelMeta.UpstreamModelName,
		PreDeductAmount: preDeductAmount,
		Data:            taskData,
		PrivateData:     privateData,
		RequestMeta:     requestMeta,
		SubmitTime:      &now,
	}

	if err := dataProvider.CreateTask(ctx, task); err != nil {
		if err := billingProvider.SettleTaskFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount); err != nil {
			g.Log().Errorf(ctx, "HandleTaskSubmit: SettleTaskFailed error, requestID=%s, amount=%.6f, err=%v", rc.RequestID, preDeductAmount.InexactFloat64(), err)
		}
		g.Log().Errorf(ctx, "HandleTaskSubmit: create task record failed, publicTaskID=%s, model=%s, err=%v", publicTaskID, modelName, err)
		dbgAttempt.MarkFinal(err)
		writeTaskError(rc.Writer, http.StatusInternalServerError, "create task record failed: "+err.Error(), "")
		return
	}

	// 设置 TaskID 供外层审计使用
	rc.TaskID = publicTaskID
	// 调试日志：提交成功的最终尝试（段4 由 defer 的 FinalizeAndSubmit 补齐）
	dbgAttempt.MarkFinal(nil)

	// 11. 返回响应（OpenAI Videos 协议返回官方 Video 对象；MiniMax 官方协议返回 {"task_id"}
	//（v1 含 base_resp 信封）；阿里 DashScope 官方协议返回 {"output":{"task_id":...}}；
	// legacy 保持原格式）
	if rc.Protocol == videosProtocolOpenAI {
		writeVideosSubmitResponse(rc.Writer, publicTaskID, modelName, now, rc.RequestEcho)
		return
	}
	if rc.Protocol == minimaxVideoProtocol {
		writeMiniMaxSubmitResponse(rc.Writer, publicTaskID)
		return
	}
	if rc.Protocol == minimaxVideoV1Protocol {
		writeMiniMaxV1SubmitResponse(rc.Writer, publicTaskID)
		return
	}
	if rc.Protocol == aliVideoProtocol {
		writeAliVideoSubmitResponse(rc.Writer, publicTaskID, rc.RequestID, now)
		return
	}
	respBody := map[string]any{
		"id":         publicTaskID,
		"status":     "SUBMITTED",
		"model":      modelName,
		"created_at": now.Unix(),
	}
	writeJSON(rc.Writer, http.StatusOK, respBody)
}

// estimateTaskRatios 取计费上下文：适配器实现了 StrictBillingEstimator 时走严格路径
// （估算失败返回错误，提交管线据此拒绝），否则沿用 EstimateBilling 的宽松语义。
func estimateTaskRatios(ctx context.Context, adaptor common.TaskAdaptor, info *common.RelayInfo, body []byte) (map[string]any, *common.TaskError) {
	if strict, ok := adaptor.(common.StrictBillingEstimator); ok {
		return strict.EstimateBillingStrict(ctx, info, body)
	}
	return adaptor.EstimateBilling(ctx, info, body), nil
}

// StandardEntrySurface 标准任务端点路径 → 入口标识（JS 插件 standardVideos 解码用）。
// 空串 = 非支持端点：厂商原生协议端点（MiniMax/阿里等）的 body 不是通用任务体，
// 不参与标准入口合成，对 JS 插件模型保持明确拒绝。
// 导出供选渠道阶段的本地预检（internal/handler/relay）复用，防两处端点清单漂移。
func StandardEntrySurface(path string) string {
	switch path {
	case "/v1/videos":
		return contract.SurfaceOpenAIVideos
	case "/v1/video/generations":
		return contract.SurfaceVideoGenerations
	default:
		return ""
	}
}

// HandleTaskFetch 异步任务查询管线
func HandleTaskFetch(
	ctx context.Context,
	publicTaskID string,
	rc *TaskRelayContext,
	dataProvider common.TaskDataProvider,
) {
	task, err := dataProvider.GetTaskByPublicIDAndUser(ctx, publicTaskID, rc.UserID, rc.TenantID)
	if err != nil {
		g.Log().Errorf(ctx, "HandleTaskFetch: query task failed, publicTaskID=%s, err=%v", publicTaskID, err)
		writeTaskError(rc.Writer, http.StatusInternalServerError, "query task failed", "")
		return
	}
	if task == nil {
		writeTaskError(rc.Writer, http.StatusNotFound, "task not found", "")
		return
	}

	respBody := map[string]any{
		"id":         task.PublicTaskID,
		"status":     task.Status,
		"model":      task.ModelName,
		"created_at": task.CreatedAt.Unix(),
	}
	if task.Progress != "" {
		respBody["progress"] = task.Progress
	}
	if task.ResultURL != "" {
		respBody["url"] = task.ResultURL
	}
	// JS 插件任务对外只给统一内容链接（不透出上游直链；产物转存与否链接形态一致）。
	// 上游已完成但产物仍在转存 OSS：保持进行中、不给链接，转存完成后才给完成态
	deliveryPending := false
	if strings.HasPrefix(task.Platform, "js:") {
		delivery := resolveTaskDelivery(ctx, task)
		delete(respBody, "url")
		switch {
		case delivery.Pending:
			deliveryPending = true
			respBody["status"] = "IN_PROGRESS"
			respBody["progress"] = strconv.Itoa(deliveryPendingProgress) + "%"
		case delivery.ContentURL != "":
			respBody["url"] = delivery.ContentURL
		}
	}
	// sync_image「同步图片异步化」任务支持多图：把归一化的全部图片作为 data 数组吐出，
	// url 仍保留首图（向后兼容）。仅对 sync_image 任务开启——其 Data 为标准 OpenAI
	// ImageResponse；视频 / suno / mj 等平台的 Data 结构不同，不能误吐。
	if isSyncImageResultTask(task) && len(task.Data) > 0 {
		var img dto.ImageResponse
		if json.Unmarshal(task.Data, &img) == nil && len(img.Data) > 0 {
			respBody["data"] = img.Data
		}
	}
	if task.FailReason != "" {
		respBody["error"] = task.FailReason
	}
	if task.FinishTime != nil && !deliveryPending {
		respBody["completed_at"] = task.FinishTime.Unix()
	}
	// 终态成功任务附带用量摘要（usage 对象，渠道上报了哪些字段才出现哪些；
	// 按需从终态快照恢复，交付未就绪的 JS 转存窗口不展示）。provider 未实现
	// 恢复能力（测试桩等）时静默省略
	if task.Status == string(common.TaskStatusSuccess) && !deliveryPending {
		if rec, ok := dataProvider.(common.TaskUsageRecoverer); ok {
			if usage := rec.RecoverTaskUsage(ctx, task); usage != nil {
				respBody["usage"] = usage
			}
		}
	}

	writeJSON(rc.Writer, http.StatusOK, respBody)
}

// isSyncImageResultTask 判断任务是否为「同步图片异步化」任务（private_data.task_type == sync_image）。
// 仅这类任务的 Data 为归一化的 OpenAI ImageResponse，可安全地在 fetch 响应里吐 data 数组；
// 其他平台（视频 / suno / mj）的 Data 结构不同，不在此列，避免误吐内部数据。
func isSyncImageResultTask(t *common.AsyncTask) bool {
	if len(t.PrivateData) == 0 {
		return false
	}
	var pd struct {
		TaskType string `json:"task_type"`
	}
	if json.Unmarshal(t.PrivateData, &pd) != nil {
		return false
	}
	return pd.TaskType == string(constant.TaskPlatformSyncImage)
}

// writeTaskError 写入错误响应
func writeTaskError(w http.ResponseWriter, statusCode int, message, code string) {
	// 防御性兜底：抹除 message 中可能残留的上游 URL / IP（如 DoRequest 失败的 *url.Error、
	// MJ 图片代理的 http.Get 错误）。传输层域名已在主要泄露点（:215）经 SafeUpstreamErrorMessage 归一化。
	resp := map[string]any{
		"error": map[string]any{
			"type":    "invalid_request_error",
			"message": helper.RedactMessage(message),
		},
	}
	if code != "" {
		resp["error"].(map[string]any)["code"] = code
	}
	writeJSON(w, statusCode, resp)
}

// writeJSON 写入 JSON 响应
func writeJSON(w http.ResponseWriter, statusCode int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(data)
}

// generatePublicTaskID 生成公开任务 ID
func generatePublicTaskID() string {
	return fmt.Sprintf("task_%s", randomHex(32))
}

// generatePublicTaskIDWithPrefix 生成带指定前缀的公开任务 ID（如 OpenAI Videos 协议的 video_ 前缀）
func generatePublicTaskIDWithPrefix(prefix string) string {
	return fmt.Sprintf("%s_%s", prefix, randomHex(32))
}

func randomHex(n int) string {
	b := make([]byte, (n+1)/2)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b)[:n]
}

// HandleMjImageProxy Midjourney 图片代理
func HandleMjImageProxy(
	ctx context.Context,
	publicTaskID string,
	rc *TaskRelayContext,
	dataProvider common.TaskDataProvider,
	writer http.ResponseWriter,
) {
	task, err := dataProvider.GetTaskByPublicIDAndUser(ctx, publicTaskID, rc.UserID, rc.TenantID)
	if err != nil {
		g.Log().Errorf(ctx, "HandleMjImageProxy: query task failed, publicTaskID=%s, err=%v", publicTaskID, err)
		writeTaskError(writer, http.StatusInternalServerError, "query task failed", "")
		return
	}
	if task == nil {
		writeTaskError(writer, http.StatusNotFound, "task not found", "")
		return
	}

	// 从 PrivateData 提取上游任务 ID
	var private struct {
		UpstreamTaskID string `json:"upstream_task_id"`
	}
	if err := json.Unmarshal(task.PrivateData, &private); err != nil || private.UpstreamTaskID == "" {
		g.Log().Warningf(ctx, "HandleMjImageProxy: invalid task data, publicTaskID=%s, err=%v", publicTaskID, err)
		writeTaskError(writer, http.StatusInternalServerError, "invalid task data", "")
		return
	}

	// 获取渠道信息
	channel, err := dataProvider.GetChannelByID(ctx, task.ChannelID)
	if err != nil || channel == nil {
		g.Log().Errorf(ctx, "HandleMjImageProxy: channel not found, channelID=%d, err=%v", task.ChannelID, err)
		writeTaskError(writer, http.StatusInternalServerError, "channel not found", "")
		return
	}

	// 代理获取图片
	resp, err := midjourney.FetchImage(channel.BaseURL, channel.ApiKey, private.UpstreamTaskID)
	if err != nil {
		writeTaskError(writer, http.StatusBadGateway, "fetch image failed: "+err.Error(), "")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		writeTaskError(writer, resp.StatusCode, "图片获取失败", "")
		return
	}

	// 透传 Content-Type
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		writer.Header().Set("Content-Type", ct)
	}
	writer.WriteHeader(http.StatusOK)
	io.Copy(writer, resp.Body)
}
