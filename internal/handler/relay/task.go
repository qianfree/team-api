package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"github.com/qianfree/team-api/internal/dispatchadapter"
	"github.com/qianfree/team-api/internal/jsplugin"
	"github.com/qianfree/team-api/internal/logic/billing"
	lcommon "github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/logic/monitor"
	"github.com/qianfree/team-api/internal/logic/relay"
	"github.com/qianfree/team-api/internal/logic/task"
	"github.com/qianfree/team-api/internal/middleware"
	relay_common "github.com/qianfree/team-api/relay/common"
	relay_constant "github.com/qianfree/team-api/relay/constant"
	relay_handler "github.com/qianfree/team-api/relay/handler"
	"github.com/qianfree/team-api/relay/taskchannel"
	"github.com/qianfree/team-api/relaykit/dispatch"
	"github.com/qianfree/team-api/relaykit/types"
)

var (
	// 前两者以接口类型持有：分发器/查询链的 HTTP 层单测可临时替换为桩实现
	taskDataProvider    relay_common.TaskDataProvider    = task.DefaultAsyncProvider
	taskBillingProvider relay_common.TaskBillingProvider = billing.NewTaskBillingProvider()
	relayDataProvider                                    = relay.NewDataProvider()
)

// HandleTaskSubmit 处理异步任务提交（POST /v1/video/generations, POST /suno/submit/:action）
func HandleTaskSubmit(r *ghttp.Request) {
	body := r.GetBody()
	if len(body) == 0 {
		r.Response.WriteStatus(400, g.Map{
			"error": g.Map{"type": "invalid_request_error", "message": "request body is empty"},
		})
		return
	}

	// 参数收敛闸门（仅 /v1/video/generations）：废弃字段直接 400（黑名单见
	// video_generations_convert.go），duration/resolution/aspect_ratio/sound 统一词汇，
	// prompt 必填；归一成与 /v1/videos 同构的通用任务体后走同一管线。
	// /suno 与厂商原生入口不受影响
	if r.URL.Path == "/v1/video/generations" {
		req, taskErr := relay_handler.ParseVideoGenerationsRequest(body)
		if taskErr != nil {
			writeVideosError(r, taskErr.StatusCode, taskErr.Message, taskErr.ErrCode)
			return
		}
		// references 的 file_id（/v1/files 上传）→ 签名 URL（与 /v1/videos 同链路）
		if taskErr := relay_handler.ResolveVideosReferenceFiles(req, relayVideosFileResolver(r)); taskErr != nil {
			writeVideosError(r, taskErr.StatusCode, taskErr.Message, taskErr.ErrCode)
			return
		}
		canonical, err := relay_handler.BuildVideosTaskBody(req)
		if err != nil {
			writeVideosError(r, 500, "build task body failed", "")
			return
		}
		body = canonical
	}

	rc := &relay_handler.TaskRelayContext{
		TenantID:        middleware.GetTenantID(r.Context()),
		UserID:          middleware.GetUserID(r.Context()),
		ApiKeyID:        middleware.GetApiKeyID(r.Context()),
		ProjectID:       middleware.GetProjectID(r.Context()),
		RequestID:       r.GetCtxVar("RequestId").String(),
		Writer:          r.Response.Writer,
		Scope:           r.GetCtxVar("ApiKeyScope").String(),
		ClientIP:        r.GetClientIp(),
		KeyRateLimitQps: r.GetCtxVar(middleware.CtxKeyApiKeyRateLimitQps).Int(),
		KeyConcurrency:  r.GetCtxVar(middleware.CtxKeyApiKeyRateLimitConcurrency).Int(),
		KeyIpWhitelist:  r.GetCtxVar(middleware.CtxKeyApiKeyIpWhitelist).String(),
		KeyTotalQuota:   r.GetCtxVar(middleware.CtxKeyApiKeyTotalQuota).Float64(),
		KeyUsedQuota:    r.GetCtxVar(middleware.CtxKeyApiKeyUsedQuota).Float64(),
	}

	// 选择渠道
	channelMeta, err := selectTaskChannel(r, body)
	if err != nil {
		writeTaskChannelSelectionError(r, err)
		return
	}

	// 记录任务提交审计日志（使用 capture 模式以支持异步写入）
	capture := NewResponseCaptureWriter(r.Response.Writer)
	rc.Writer = capture

	modelName := extractModelName(body)
	registerAsyncTask(rc.RequestID, rc.TenantID, rc.UserID, rc.ProjectID, modelName, channelMeta, r.URL.Path)

	relay_handler.HandleTaskSubmit(
		r.Context(), body, r.URL.Path, r.Header,
		rc, taskDataProvider, taskBillingProvider, channelMeta,
	)

	// 提交成功后切换为任务 ID 跟踪（任务生命周期远超 HTTP 请求）
	if rc.TaskID != "" {
		monitor.SwitchToTaskID(rc.RequestID, rc.TaskID)
	} else {
		monitor.UnregisterRequest(rc.RequestID)
	}

	// 构建转发路径追踪（任务提交阶段只有一次渠道选择）
	rc.ForwardingTrace = buildTaskForwardingTrace(r.URL.Path, body, channelMeta, capture.StatusCode())

	// 异步记录审计日志
	go recordTaskSubmitAudit(buildTaskSubmitAudit(r, rc, capture, body))
}

// HandleTaskFetch 处理异步任务查询（GET /v1/video/generations/:id, GET /suno/fetch/:id）
func HandleTaskFetch(r *ghttp.Request) {
	taskID := extractTaskID(r)
	if taskID == "" {
		r.Response.WriteStatus(400, g.Map{
			"error": g.Map{"type": "invalid_request_error", "message": "task id is required"},
		})
		return
	}

	rc := &relay_handler.TaskRelayContext{
		TenantID:  middleware.GetTenantID(r.Context()),
		UserID:    middleware.GetUserID(r.Context()),
		ApiKeyID:  middleware.GetApiKeyID(r.Context()),
		ProjectID: middleware.GetProjectID(r.Context()),
		RequestID: r.GetCtxVar("RequestId").String(),
		Writer:    r.Response.Writer,
	}

	relay_handler.HandleTaskFetch(r.Context(), taskID, rc, taskDataProvider)
}

// HandleSunoFetchBatch 处理 Suno 批量查询（POST /suno/fetch）
func HandleSunoFetchBatch(r *ghttp.Request) {
	// Suno 批量查询使用标准 HandleTaskFetch 的逻辑
	// 前端传入 JSON body 包含 task_id 列表
	taskID := r.Get("task_id").String()
	if taskID != "" {
		rc := &relay_handler.TaskRelayContext{
			TenantID:  middleware.GetTenantID(r.Context()),
			UserID:    middleware.GetUserID(r.Context()),
			ApiKeyID:  middleware.GetApiKeyID(r.Context()),
			ProjectID: middleware.GetProjectID(r.Context()),
			RequestID: r.GetCtxVar("RequestId").String(),
			Writer:    r.Response.Writer,
		}
		relay_handler.HandleTaskFetch(r.Context(), taskID, rc, taskDataProvider)
		return
	}
	r.Response.WriteStatus(400, g.Map{
		"error": g.Map{"type": "invalid_request_error", "message": "task_id is required"},
	})
}

// extractTaskID 从 URL 路径中提取任务 ID
func extractTaskID(r *ghttp.Request) string {
	path := r.URL.Path
	// /v1/video/generations/:id
	if idx := strings.LastIndex(path, "/"); idx != -1 {
		id := path[idx+1:]
		if strings.HasPrefix(id, "task_") {
			return id
		}
	}
	// 尝试从路由参数获取
	return r.Get("task_id").String()
}

type taskModelAccessChecker interface {
	CheckMemberModelAccess(ctx context.Context, tenantID, userID int64, modelName string) (bool, error)
	CheckApiKeyModelAccess(ctx context.Context, apiKeyID int64, modelName string) (bool, error)
}

func checkTaskModelAccess(
	ctx context.Context,
	checker taskModelAccessChecker,
	tenantID, userID, apiKeyID int64,
	modelName string,
) error {
	allowed, err := checker.CheckMemberModelAccess(ctx, tenantID, userID, modelName)
	if err != nil {
		return fmt.Errorf("check member model access: %w", err)
	}
	if !allowed {
		return relay_common.ErrMemberModelNotAllowed
	}

	allowed, err = checker.CheckApiKeyModelAccess(ctx, apiKeyID, modelName)
	if err != nil {
		return fmt.Errorf("check API key model access: %w", err)
	}
	if !allowed {
		return relay_common.ErrApiKeyModelNotAllowed
	}

	return nil
}

func taskChannelSelectionError(err error) (statusCode int, errType, code, message string) {
	switch {
	case errors.Is(err, relay_common.ErrTenantModelNotEnabled):
		return http.StatusForbidden, "permission_denied", "", "当前租户未启用该模型，请联系管理员"
	case errors.Is(err, relay_common.ErrMemberModelNotAllowed):
		return http.StatusForbidden, "permission_denied", "", "当前成员无权使用该模型"
	case errors.Is(err, relay_common.ErrApiKeyModelNotAllowed):
		return http.StatusForbidden, "permission_denied", "", "当前 API Key 无权使用该模型"
	case errors.Is(err, relay_common.ErrChannelUnavailable):
		return http.StatusServiceUnavailable, "server_error", "", "该模型暂无可用的渠道，请稍后重试或联系管理员"
	default:
		var capErr *relay_common.CapabilityMismatchError
		if errors.As(err, &capErr) {
			return http.StatusBadRequest, "invalid_request_error", "unsupported_parameters", capErr.Error()
		}
		// 本地校验最终失败：透传适配器/插件的状态码与 ErrCode（4xx=请求不可接受，
		// 5xx=adaptor 缺失等基础设施错误）
		var localErr *relay_common.TaskLocalValidationError
		if errors.As(err, &localErr) {
			errType := "invalid_request_error"
			if localErr.StatusCode >= http.StatusInternalServerError {
				errType = "server_error"
			}
			return localErr.StatusCode, errType, localErr.ErrCode, localErr.Message
		}
		return http.StatusServiceUnavailable, "server_error", "", err.Error()
	}
}

func writeTaskChannelSelectionError(r *ghttp.Request, err error) {
	statusCode, errType, code, message := taskChannelSelectionError(err)
	errBody := g.Map{"type": errType, "message": message}
	if code != "" {
		errBody["code"] = code
	}
	r.Response.WriteStatus(statusCode, g.Map{"error": errBody})
}

// selectTaskChannel 为异步任务选择渠道（新调度引擎单次选择）。
// 任务提交是瞬时动作：选定并物化后立即结束调度会话释放租约；
// 会话绑定已由调度器在选择时写入，提交结果不额外上报健康（与旧行为一致）。
func selectTaskChannel(r *ghttp.Request, body []byte) (*relay_common.ChannelMeta, error) {
	return selectTaskChannelFor(r, body, standardTaskChannelAccept)
}

// standardTaskChannelAccept 标准任务端点（/v1/videos、/v1/video/generations、
// /suno/submit 等）的 JS 渠道候选兜底过滤。目录快照 5s 刷新（另有 pub/sub 失效），
// 插件刚停用/换版的窗口内目录可能仍含其渠道——选中后 SynthesizeStandardPlan/
// ValidateRequest 会直接 400 且无渠道级重试（调度会话在选择循环结束时已释放），
// 把同池的其他可用渠道饿死。此处把「插件未激活 / 未声明 standardVideos」的候选
// 在选择循环内拦下并换下一候选（与 /pjs 分发器的 accept 过滤同路径，过滤不命中
// 不计为渠道健康问题——渠道没坏，只是当前不能服务这个入口）。
func standardTaskChannelAccept(meta *relay_common.ChannelMeta) bool {
	if relay_constant.ProviderType(meta.ChannelType) != relay_constant.ProviderJSTask {
		return true
	}
	return jsplugin.ChannelServesStandardEndpoint(meta.Settings.PluginKey)
}

// selectTaskChannelFor 带候选过滤的渠道选择：accept 返回 false 的候选视为不可用，
// 上报后取下一候选（与物化失败同路径；过滤不命中不计为渠道健康问题——渠道本身
// 没坏，只是不属于本次调度的目标集合）。/pjs 分发器用它把候选约束为本插件的渠道
// （上游模型跨插件可重名，归属由渠道 plugin_key 决定）。
func selectTaskChannelFor(r *ghttp.Request, body []byte, accept func(*relay_common.ChannelMeta) bool) (*relay_common.ChannelMeta, error) {
	// 从请求体提取模型名
	var req struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Model == "" {
		return nil, relay_common.ErrChannelUnavailable
	}

	ctx := r.Context()
	tenantID := middleware.GetTenantID(ctx)
	userID := middleware.GetUserID(ctx)
	apiKeyID := middleware.GetApiKeyID(ctx)

	if err := checkTaskModelAccess(ctx, relayDataProvider, tenantID, userID, apiKeyID, req.Model); err != nil {
		return nil, err
	}

	enabled, channelScope, err := relayDataProvider.CheckTenantModelAccess(ctx, tenantID, req.Model)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, relay_common.ErrTenantModelNotEnabled
	}

	profile := dispatch.RequestProfile{
		RequestID: r.GetCtxVar("RequestId").String(),
		TenantID:  tenantID,
		UserID:    userID,
		APIKeyID:  apiKeyID,
		Model:     req.Model,
		Scope:     channelScope,
		// 规格能力需求：请求体提取（分辨率/时长/宽高比/音频/参考素材），
		// 未声明能力的渠道不受影响（nil 声明 = 不限制）
		Caps: relay_common.ExtractTaskCapabilities(body),
		// 任务提交瞬时完成且规格可变：不持久化会话绑定，仅 HRW 确定性选路
		// （避免偶发高规格请求把会话黏到支持高规格的渠道）
		NoSessionBinding: true,
		Replay:           dispatch.ReplayUnsafe,
		Policy:           dispatchadapter.TenantRoutingPolicy(ctx, tenantID),
	}
	sess := dispatchadapter.Coordinator(ctx).Route(ctx, profile)
	defer sess.Finish(context.WithoutCancel(ctx), false, 0) // 立即释放租约：提交动作瞬时完成，不长占并发额度

	// P1 本地校验换选（防漏配）：静态能力声明漏配时渠道实际不支持当前请求规格，
	// 适配器/插件校验在预检阶段拒绝——能力类错误无成本换下一候选（ValidateRequest
	// 位于预扣之前，无资金副作用）。限 3 次防长遍历；同插件 JS 解码计划按 pluginKey 缓存复用。
	const maxLocalValidateFailovers = 3
	planCache := make(map[string]*jsplugin.SubmitPlan) // pluginKey → 合成计划（同插件候选复用）
	var lastValidateErr *relay_common.TaskError
	localFailovers := 0

	for {
		d := sess.Next(ctx)
		if d == nil {
			monitor.TrackDispatchNoCandidate()
			// 纯能力不匹配（无熔断/满载等状态未知渠道）→ 400 unsupported_parameters，
			// 附模型能力并集提示；否则维持 503（详见设计方案 §6.2 保守判定规则）
			if diag := sess.NoChannelDiagnosis(); diag.IsOnlyCapabilityMismatch() {
				for dim, n := range diag.MismatchDims {
					for range n {
						monitor.TrackDispatchCapabilityNoMatch(req.Model, string(dim))
					}
				}
				return nil, &relay_common.CapabilityMismatchError{
					Model:     req.Model,
					Supported: dispatch.FormatCapabilitiesUnion(dispatchadapter.ModelCapabilitiesUnion(req.Model)),
				}
			}
			// 全部候选均被本地校验拒绝（换选耗尽）：透传最后一个明确的参数错误
			if lastValidateErr != nil {
				return nil, wrapLocalValidateError(lastValidateErr)
			}
			return nil, relay_common.ErrChannelUnavailable
		}
		monitor.TrackDispatchSelection(string(d.Reason), string(d.Channel.Tier), string(d.SessionKey.Source))
		if d.Excluded.Capability > 0 {
			monitor.TrackDispatchCapabilityExcluded(req.Model, d.Excluded.Capability)
		}
		selection, mErr := relayDataProvider.MaterializeSelection(ctx, d.Channel.ID, d.KeyID, req.Model)
		if mErr != nil {
			dec, _ := sess.Report(ctx, 0, types.NewError(mErr, types.ErrorCodeChannelNoAvailableKey), dispatch.DeliveryNotSent, 0, 0)
			monitor.TrackDispatchRetry(dispatch.ErrClassChannelFatal.String(), dec.String())
			if dec == dispatch.DecisionAbort {
				return nil, relay_common.ErrChannelUnavailable
			}
			continue
		}
		meta := &relay_common.ChannelMeta{
			ChannelID:         selection.ChannelID,
			ChannelType:       selection.ChannelType,
			ChannelName:       selection.ChannelName,
			BaseURL:           selection.BaseURL,
			ApiKey:            selection.ApiKey,
			UpstreamModelName: selection.UpstreamModelName,
			IsModelMapped:     selection.IsModelMapped,
			Settings:          selection.Settings,
		}
		if accept != nil && !accept(meta) {
			// 候选不属于本次调度的目标集合（如 /pjs 分发器约束本插件渠道）：
			// 上报跳过并取下一候选，不算渠道健康问题
			dec, _ := sess.Report(ctx, 0, types.NewError(gerror.New("channel filtered: not the target task plugin"), types.ErrorCodeChannelNoAvailableKey), dispatch.DeliveryNotSent, 0, 0)
			if dec == dispatch.DecisionAbort {
				return nil, relay_common.ErrChannelUnavailable
			}
			continue
		}
		// 本地无副作用预检（未预扣、未发上游）：能力类拒绝（如 reference_not_supported）
		// 换下一候选——渠道声明漏配的兜底；请求级错误（模型缺失/参数形态非法）换渠道
		// 结果相同，直接失败透传。不计渠道健康（渠道没坏，只是不服务此请求）。
		if taskErr := validateTaskChannelLocally(ctx, r.URL.Path, req.Model, body, meta, planCache); taskErr != nil {
			if !relay_common.IsCapabilityClassTaskError(taskErr) {
				return nil, wrapLocalValidateError(taskErr)
			}
			lastValidateErr = taskErr
			if localFailovers >= maxLocalValidateFailovers {
				return nil, wrapLocalValidateError(lastValidateErr)
			}
			localFailovers++
			dec, _ := sess.Report(ctx, 0, types.NewError(gerror.New(taskErr.Message), types.ErrorCodeChannelNoAvailableKey), dispatch.DeliveryNotSent, 0, 0)
			monitor.TrackDispatchRetry(dispatch.ErrClassChannelFatal.String(), dec.String())
			monitor.TrackDispatchLocalValidateFailover(req.Model)
			if dec == dispatch.DecisionAbort {
				return nil, wrapLocalValidateError(lastValidateErr)
			}
			continue
		}
		return meta, nil
	}
}

// validateTaskChannelLocally 选渠道阶段的本地无副作用预检：复刻 HandleTaskSubmit 的
// 平台判定 → 取 adaptor → 最小 RelayInfo → ValidateRequest（不预扣、不发上游、不写响应）。
// 返回 nil 表示候选可通过；厂商适配器实现只依赖 body，jsbridge 依赖 ChannelMeta 与 ctx 计划。
func validateTaskChannelLocally(ctx context.Context, path, modelName string, body []byte,
	meta *relay_common.ChannelMeta, planCache map[string]*jsplugin.SubmitPlan) *relay_common.TaskError {

	providerType := relay_constant.ProviderType(meta.ChannelType)
	if providerType == relay_constant.ProviderJSTask {
		// JS 插件渠道：/pjs 路径 ctx 已带解码计划直接复用（accept 已约束本插件渠道）；
		// 标准端点按候选 pluginKey 合成计划并缓存（同插件的后续候选零重复执行）。
		pluginKey := meta.Settings.PluginKey
		if pluginKey == "" {
			return &relay_common.TaskError{StatusCode: http.StatusBadRequest,
				Message: "js task channel is not bound to a plugin (settings.plugin_key)"}
		}
		if jsplugin.SubmitPlanFromContext(ctx) == nil {
			surface := relay_handler.StandardEntrySurface(path)
			if surface == "" {
				return &relay_common.TaskError{StatusCode: http.StatusBadRequest,
					Message: fmt.Sprintf("model %q is served by JS plugin %q; submit via its native routes /pjs/%s/... (this endpoint is not supported for plugin models)", modelName, pluginKey, pluginKey)}
			}
			plan, cached := planCache[pluginKey]
			if !cached {
				p, err := jsplugin.SynthesizeStandardPlan(ctx, pluginKey, surface, path, body, modelName)
				if err != nil {
					var roleErr *jsplugin.ReferenceRoleError
					if errors.As(err, &roleErr) {
						return &relay_common.TaskError{StatusCode: http.StatusBadRequest,
							Message: fmt.Sprintf("reference role %q is not supported by model %q", roleErr.Role, modelName),
							ErrCode: relay_common.ErrCodeReferenceNotSupported}
					}
					// 其他解码失败对客户端即请求不可接受（与 HandleTaskSubmit 同口径净化），不换渠道
					return &relay_common.TaskError{StatusCode: http.StatusBadRequest,
						Message: jsplugin.SanitizeHookMessage(err.Error())}
				}
				plan = p
				planCache[pluginKey] = plan
			}
			if plan == nil {
				return &relay_common.TaskError{StatusCode: http.StatusBadRequest,
					Message: fmt.Sprintf("model %q is served by JS plugin %q without standard endpoint support (plugin should declare meta.standardVideos); submit via its native routes /pjs/%s/...", modelName, pluginKey, pluginKey)}
			}
			ctx = jsplugin.WithSubmitPlan(ctx, plan)
		}
	}
	adaptor, err := taskchannel.GetAdaptor(providerType)
	if err != nil {
		return &relay_common.TaskError{StatusCode: http.StatusInternalServerError, Message: err.Error()}
	}
	// 最小 RelayInfo：厂商适配器 ValidateRequest 忽略 info 只用 body；jsbridge 读 ChannelMeta
	info := &relay_common.RelayInfo{
		Context:         ctx,
		OriginModelName: modelName,
		RequestURLPath:  path,
		StartTime:       time.Now(),
		ChannelMeta:     meta,
	}
	adaptor.Init(info)
	return adaptor.ValidateRequest(ctx, info, body)
}

// wrapLocalValidateError 本地校验 TaskError → 选择阶段错误（状态码与 ErrCode 保真透传）。
func wrapLocalValidateError(taskErr *relay_common.TaskError) *relay_common.TaskLocalValidationError {
	if taskErr == nil {
		taskErr = &relay_common.TaskError{StatusCode: http.StatusBadRequest, Message: "request rejected by local validation"}
	}
	return &relay_common.TaskLocalValidationError{
		StatusCode: taskErr.StatusCode,
		Message:    taskErr.Message,
		ErrCode:    taskErr.ErrCode,
	}
}

// HandleMjSubmit 处理 Midjourney 任务提交（POST /mj/submit/:action）
func HandleMjSubmit(r *ghttp.Request) {
	body := r.GetBody()
	if len(body) == 0 {
		r.Response.WriteStatus(400, g.Map{
			"error": g.Map{"type": "invalid_request_error", "message": "request body is empty"},
		})
		return
	}

	rc := &relay_handler.TaskRelayContext{
		TenantID:        middleware.GetTenantID(r.Context()),
		UserID:          middleware.GetUserID(r.Context()),
		ApiKeyID:        middleware.GetApiKeyID(r.Context()),
		ProjectID:       middleware.GetProjectID(r.Context()),
		RequestID:       r.GetCtxVar("RequestId").String(),
		Writer:          r.Response.Writer,
		Scope:           r.GetCtxVar("ApiKeyScope").String(),
		ClientIP:        r.GetClientIp(),
		KeyRateLimitQps: r.GetCtxVar(middleware.CtxKeyApiKeyRateLimitQps).Int(),
		KeyConcurrency:  r.GetCtxVar(middleware.CtxKeyApiKeyRateLimitConcurrency).Int(),
		KeyIpWhitelist:  r.GetCtxVar(middleware.CtxKeyApiKeyIpWhitelist).String(),
		KeyTotalQuota:   r.GetCtxVar(middleware.CtxKeyApiKeyTotalQuota).Float64(),
		KeyUsedQuota:    r.GetCtxVar(middleware.CtxKeyApiKeyUsedQuota).Float64(),
	}

	channelMeta, err := selectTaskChannel(r, body)
	if err != nil {
		writeTaskChannelSelectionError(r, err)
		return
	}

	capture := NewResponseCaptureWriter(r.Response.Writer)
	rc.Writer = capture

	modelName := extractModelName(body)
	registerAsyncTask(rc.RequestID, rc.TenantID, rc.UserID, rc.ProjectID, modelName, channelMeta, r.URL.Path)

	relay_handler.HandleTaskSubmit(
		r.Context(), body, r.URL.Path, r.Header,
		rc, taskDataProvider, taskBillingProvider, channelMeta,
	)

	if rc.TaskID != "" {
		monitor.SwitchToTaskID(rc.RequestID, rc.TaskID)
	} else {
		monitor.UnregisterRequest(rc.RequestID)
	}

	rc.ForwardingTrace = buildTaskForwardingTrace(r.URL.Path, body, channelMeta, capture.StatusCode())
	go recordTaskSubmitAudit(buildTaskSubmitAudit(r, rc, capture, body))
}

// HandleAliImageSubmit 处理异步图片生成任务提交（POST /v1/images/generations/async）
func HandleAliImageSubmit(r *ghttp.Request) {
	body := r.GetBody()
	if len(body) == 0 {
		r.Response.WriteStatus(400, g.Map{
			"error": g.Map{"type": "invalid_request_error", "message": "request body is empty"},
		})
		return
	}

	rc := &relay_handler.TaskRelayContext{
		TenantID:        middleware.GetTenantID(r.Context()),
		UserID:          middleware.GetUserID(r.Context()),
		ApiKeyID:        middleware.GetApiKeyID(r.Context()),
		ProjectID:       middleware.GetProjectID(r.Context()),
		RequestID:       r.GetCtxVar("RequestId").String(),
		Writer:          r.Response.Writer,
		Scope:           r.GetCtxVar("ApiKeyScope").String(),
		ClientIP:        r.GetClientIp(),
		KeyRateLimitQps: r.GetCtxVar(middleware.CtxKeyApiKeyRateLimitQps).Int(),
		KeyConcurrency:  r.GetCtxVar(middleware.CtxKeyApiKeyRateLimitConcurrency).Int(),
		KeyIpWhitelist:  r.GetCtxVar(middleware.CtxKeyApiKeyIpWhitelist).String(),
		KeyTotalQuota:   r.GetCtxVar(middleware.CtxKeyApiKeyTotalQuota).Float64(),
		KeyUsedQuota:    r.GetCtxVar(middleware.CtxKeyApiKeyUsedQuota).Float64(),
		// 图片生成端点（含同步厂商异步化）：relay 模式为图片而非任务管线的视频回退值，
		// 随任务 private_data 持久化，终态结算写用量日志时还原
		RelayMode: int(relay_constant.RelayModeImagesGenerations),
	}

	// 图片协议顶层 n 预校验：必须为 1~10 的整数（按次计费按张数放大，异常值在入口
	// 统一 400 拒绝，与同步端点同口径）。三条分流（阿里 taskchannel / 同步异步化 / 禁用）
	// 共用此拦截，阿里分支的 ratios["count"] 由此保证合法。
	if _, err := extractImageCountFromBody(body); err != nil {
		writeSyncImageError(rc.Writer, http.StatusBadRequest, err.Error())
		return
	}

	channelMeta, err := selectTaskChannel(r, body)
	if err != nil {
		writeTaskChannelSelectionError(r, err)
		return
	}

	capture := NewResponseCaptureWriter(r.Response.Writer)
	rc.Writer = capture

	modelName := extractModelName(body)
	registerAsyncTask(rc.RequestID, rc.TenantID, rc.UserID, rc.ProjectID, modelName, channelMeta, r.URL.Path)

	// 异步图片端点分流。判「是否真有异步图片上游」用 constant.IsAsyncImageModel（唯一真相源，
	// 与 sync gate / async_image 标记同源）——目前仅阿里 image-synthesis（wanx / qwen-image /
	// wan2.2-t2i 等）为 true，走 taskchannel 提交拿 task_id。
	//
	// 其余图片模型上游都是同步阻塞返回，交 sync_image worker 池包装成可轮询任务（worker 直连各自
	// 同步 channel.Adaptor）：阿里 multimodal（qwen-image-2.x/z-image/wan2.6-t2i/wan2.7-image）恒走；
	// OpenAI / Gemini(imagen) / 火山(seedream) 等同步厂商受「同步图片异步化」总开关约束。
	//
	// 不能用 ProviderTypeToTaskPlatform 笼统判「异步厂商」——Gemini/火山的 taskchannel 是视频
	//（veo/seedance）专用，把它们的图片模型送进去会被当视频构造请求而失败。
	providerType := relay_constant.ProviderType(channelMeta.ChannelType)
	isAliSyncMultimodal := providerType == relay_constant.ProviderAli &&
		relay_constant.IsAliSyncMultimodalImageModel(channelMeta.UpstreamModelName)
	syncImageEnabled := lcommon.Config().GetBool(r.Context(), "sync_image_async_enabled")

	switch {
	case relay_constant.IsAsyncImageModel(providerType, channelMeta.UpstreamModelName):
		// 真·异步图片上游（阿里 image-synthesis）：taskchannel 提交 + 轮询
		relay_handler.HandleTaskSubmit(
			r.Context(), body, r.URL.Path, r.Header,
			rc, taskDataProvider, taskBillingProvider, channelMeta,
		)
	case isAliSyncMultimodal || syncImageEnabled:
		// 同步阻塞图片：worker 池异步化（阿里 multimodal 恒走；其余同步厂商受开关约束）
		HandleSyncImageSubmit(r, body, rc, channelMeta)
	default:
		// 同步厂商 + 「同步图片异步化」关闭：异步端点不支持。附带 code=image_async_disabled，
		// 供在线体验前端识别并优雅降级到同步端点 /v1/images/generations。
		writeSyncImageErrorWithCode(rc.Writer, 400, "image_async_disabled",
			"async image generation is disabled for this model; call POST /v1/images/generations instead")
	}

	if rc.TaskID != "" {
		monitor.SwitchToTaskID(rc.RequestID, rc.TaskID)
	} else {
		monitor.UnregisterRequest(rc.RequestID)
	}

	rc.ForwardingTrace = buildTaskForwardingTrace(r.URL.Path, body, channelMeta, capture.StatusCode())
	go recordTaskSubmitAudit(buildTaskSubmitAudit(r, rc, capture, body))
}

// registerAsyncTask 注册异步任务到实时监控
func registerAsyncTask(requestID string, tenantID, userID, projectID int64, modelName string, channelMeta *relay_common.ChannelMeta, path string) {
	monitor.RegisterRequest(&monitor.TrackedRequest{
		RequestID:   requestID,
		TenantID:    tenantID,
		UserID:      userID,
		ProjectID:   projectID,
		ModelName:   modelName,
		ChannelID:   channelMeta.ChannelID,
		ChannelName: channelMeta.ChannelName,
		IsStream:    false,
		StartTime:   time.Now(),
		Path:        path,
		IsAsyncTask: true,
	})
}

// HandleMjFetch 处理 Midjourney 任务查询（GET /mj/task/:id/fetch）
func HandleMjFetch(r *ghttp.Request) {
	taskID := r.Get("task_id").String()
	if taskID == "" {
		taskID = extractMjTaskID(r)
	}
	if taskID == "" {
		r.Response.WriteStatus(400, g.Map{
			"error": g.Map{"type": "invalid_request_error", "message": "task id is required"},
		})
		return
	}

	rc := &relay_handler.TaskRelayContext{
		TenantID:  middleware.GetTenantID(r.Context()),
		UserID:    middleware.GetUserID(r.Context()),
		ApiKeyID:  middleware.GetApiKeyID(r.Context()),
		ProjectID: middleware.GetProjectID(r.Context()),
		RequestID: r.GetCtxVar("RequestId").String(),
		Writer:    r.Response.Writer,
	}

	relay_handler.HandleTaskFetch(r.Context(), taskID, rc, taskDataProvider)
}

// HandleMjImage 处理 Midjourney 图片代理（GET /mj/image/:id）
func HandleMjImage(r *ghttp.Request) {
	taskID := r.Get("task_id").String()
	if taskID == "" {
		taskID = extractMjTaskID(r)
	}
	if taskID == "" {
		r.Response.WriteStatus(400, g.Map{
			"error": g.Map{"type": "invalid_request_error", "message": "task id is required"},
		})
		return
	}

	rc := &relay_handler.TaskRelayContext{
		TenantID:  middleware.GetTenantID(r.Context()),
		UserID:    middleware.GetUserID(r.Context()),
		ApiKeyID:  middleware.GetApiKeyID(r.Context()),
		ProjectID: middleware.GetProjectID(r.Context()),
		RequestID: r.GetCtxVar("RequestId").String(),
		Writer:    r.Response.Writer,
	}

	relay_handler.HandleMjImageProxy(r.Context(), taskID, rc, taskDataProvider, r.Response.Writer)
}

// extractMjTaskID 从 MJ URL 路径提取任务 ID
func extractMjTaskID(r *ghttp.Request) string {
	path := r.URL.Path
	parts := strings.Split(path, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if strings.HasPrefix(parts[i], "task_") {
			return parts[i]
		}
	}
	return ""
}

// buildTaskSubmitAudit 在请求 goroutine 上同步构建任务提交的审计记录。
// 所有源自 request/response 的字段（r.URL、r.Header、capture 的响应体/状态码/响应头）
// 必须在 handler 返回前读取：ghttp 在 handler 返回后于服务端 goroutine 执行
// Response.Flush，net/http 会继续向底层响应头 map 补写 Date/Content-Length 等，
// 此时审计 goroutine 再读/遍历这些 map 即并发读写，直接 fatal 整个进程
// （concurrent map iteration and map write，/v1/videos 崩溃的根因）。
func buildTaskSubmitAudit(r *ghttp.Request, rc *relay_handler.TaskRelayContext, capture *ResponseCaptureWriter, body []byte) *relay_common.AuditRecord {
	requestMeta := rc.RequestMeta
	if requestMeta == nil {
		mode := relay_constant.RelayMode(rc.RelayMode)
		if mode == relay_constant.RelayModeUnknown {
			mode = relay_constant.Path2RelayMode(r.URL.Path)
		}
		requestMeta = relay_common.ExtractTaskRequestMeta(mode, body, nil)
	}
	return &relay_common.AuditRecord{
		TenantID:        rc.TenantID,
		UserID:          rc.UserID,
		ApiKeyID:        rc.ApiKeyID,
		ProjectID:       rc.ProjectID,
		RequestID:       rc.RequestID,
		Method:          "POST",
		Path:            r.URL.Path,
		QueryParams:     r.URL.RawQuery,
		StatusCode:      capture.StatusCode(),
		ClientIP:        rc.ClientIP,
		UserAgent:       r.Header.Get("User-Agent"),
		Model:           extractModelName(body),
		RequestBody:     string(body),
		ResponseBody:    capture.Body(),
		IsStream:        false,
		HeaderSessionID: r.Header.Get("X-Session-Id"),
		RequestHeaders:  captureRequestHeaders(r),
		ResponseHeaders: capture.ResponseHeaders(),
		TaskID:          rc.TaskID,
		TaskStatus:      "SUBMITTED",
		ForwardingTrace: rc.ForwardingTrace,
		RequestMeta:     requestMeta,
	}
}

// recordTaskSubmitAudit 异步落库任务提交的审计日志：只消费同步构建好的快照
// （见 buildTaskSubmitAudit），goroutine 内不触碰 request/response 活对象。
func recordTaskSubmitAudit(rec *relay_common.AuditRecord) {
	relayDataProvider.RecordAudit(context.Background(), rec)
}

// buildTaskForwardingTrace 从渠道选择结果构建转发路径追踪
func buildTaskForwardingTrace(path string, body []byte, channelMeta *relay_common.ChannelMeta, statusCode int) *relay_common.ForwardingTrace {
	var modelName string
	var req struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(body, &req) == nil {
		modelName = req.Model
	}

	providerName := ""
	if pt := relay_constant.ProviderType(channelMeta.ChannelType); pt > 0 {
		providerName = pt.String()
	}

	return &relay_common.ForwardingTrace{
		EntryPath:      path,
		EntryFormat:    "openai",
		RequestedModel: modelName,
		UpstreamModel:  channelMeta.UpstreamModelName,
		ModelMapped:    channelMeta.IsModelMapped,
		TotalAttempts:  1,
		Hops: []relay_common.ForwardingHop{
			{
				Attempt:       1,
				ChannelID:     channelMeta.ChannelID,
				ChannelName:   channelMeta.ChannelName,
				ChannelType:   channelMeta.ChannelType,
				Provider:      providerName,
				BaseURL:       channelMeta.BaseURL,
				UpstreamModel: channelMeta.UpstreamModelName,
				ModelMapped:   channelMeta.IsModelMapped,
				Success:       statusCode == 200,
			},
		},
	}
}

// extractModelName 从请求体中提取模型名称
func extractModelName(body []byte) string {
	var req struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(body, &req) == nil {
		return req.Model
	}
	return ""
}
