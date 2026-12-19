package common

import (
	"context"
	"net/http"
	"strings"

	"github.com/qianfree/team-api/relay/constant"
)

// DebugSession 渠道调试日志会话：挂载于 RelayContext.Debug，整请求存活。
// 重试循环中首个「调试开关开启」的渠道尝试触发创建：捕获段1（客户端请求）并包装段4
// 的客户端响应 writer（保持到请求结束，中间失败尝试不向客户端写字节，累积字节即最终响应）。
// 中间失败尝试经 DebugAttempt.Submit 立即落库（is_final=false）；最终尝试经 MarkFinal
// 挂起，由外层 handler 在响应写完后调用 FinalizeAndSubmit 补段4并统一提交（幂等）。
type DebugSession struct {
	requestID string
	tenantID  int64
	userID    int64
	apiKeyID  int64
	path      string

	clientReqHeaders map[string]string // 段1（脱敏后）
	clientReqBody    []byte            // 段1 完整请求体

	clientWriter *DebugClientWriter // 段4 捕获 writer

	pending   *DebugAttempt // MarkFinal 挂起的最终尝试
	finalized bool
}

// NewDebugSession 创建调试会话
func NewDebugSession(requestID string, tenantID, userID, apiKeyID int64, path string) *DebugSession {
	return &DebugSession{
		requestID: requestID,
		tenantID:  tenantID,
		userID:    userID,
		apiKeyID:  apiKeyID,
		path:      path,
	}
}

// CaptureClientRequest 捕获段1：客户端请求头（脱敏）+ 完整请求体
func (s *DebugSession) CaptureClientRequest(headers http.Header, body []byte) {
	s.clientReqHeaders = MaskHeaders(headers)
	s.clientReqBody = body
}

// SetClientWriter 回填段4捕获 writer（由 RelayHandler 包装 rc.Writer 后调用）
func (s *DebugSession) SetClientWriter(w *DebugClientWriter) {
	s.clientWriter = w
}

// BeginAttempt 为当前渠道尝试创建捕获上下文（每轮重试一次）
func (s *DebugSession) BeginAttempt(selection *ChannelSelection, modelName, relayModeStr string, isStream bool, retryIndex int) *DebugAttempt {
	return &DebugAttempt{
		session:       s,
		Capture:       &DebugAttemptCapture{},
		channelID:     selection.ChannelID,
		channelName:   selection.ChannelName,
		channelType:   selection.ChannelType,
		modelName:     modelName,
		upstreamModel: selection.UpstreamModelName,
		relayMode:     relayModeStr,
		isStream:      isStream,
		retryIndex:    retryIndex,
	}
}

// BeginTaskAttempt 为异步任务提交创建捕获上下文。任务提交为单次尝试（无重试循环），
// isStream 恒 false，渠道元信息取 ChannelMeta（任务链路经 selectTaskChannel 物化，
// 无 ChannelSelection）。上游请求经适配器 DoRequest(ctx) 携带的捕获器镜像段2/3。
func (s *DebugSession) BeginTaskAttempt(meta *ChannelMeta, modelName, relayModeStr string, retryIndex int) *DebugAttempt {
	return &DebugAttempt{
		session:       s,
		Capture:       &DebugAttemptCapture{},
		channelID:     meta.ChannelID,
		channelName:   meta.ChannelName,
		channelType:   meta.ChannelType,
		modelName:     modelName,
		upstreamModel: meta.UpstreamModelName,
		relayMode:     relayModeStr,
		isStream:      false,
		retryIndex:    retryIndex,
	}
}

// DebugAttempt 单次尝试的调试上下文：会话引用 + 渠道元数据 + 传输层捕获器。
// Capture 经 WithDebugAttempt 挂入 ctx，由 DebugRoundTripper 填充段2/段3。
type DebugAttempt struct {
	session *DebugSession
	Capture *DebugAttemptCapture

	channelID     int64
	channelName   string
	channelType   int
	modelName     string
	upstreamModel string
	relayMode     string
	isStream      bool
	retryIndex    int
	errText       string
	conversion    *DebugConversion // 协议转换信息（CaptureProtocol 快照）
}

// CaptureProtocol 快照协议转换信息（RelayHandler 在 buildRelayInfo 之后调用一次）。
// 上游协议按实际转发路径推导，判定顺序对齐 relaykit_bridge.EffectiveUpstreamFormat
// （common 不能反向 import 该包会循环依赖，故按同序复刻）：
// 直传 > Responses 桥接 > Responses 直连 > Anthropic 端点直通 > 多协议原生透传 > 渠道原生协议。
// 能力标志（UpstreamSpeaksResponses 等）只代表渠道"有没有"该端点，必须叠加入站格式
// 才是本请求实际走的路径——此前 Claude 入站撞上登记了 Responses 端点的渠道（智谱等）
// 被误标为 "claude → responses（Responses 直连）"，而实际直通的是 Anthropic 兼容端点。
// 两处同步（判定顺序、default 分支的模型感知原生格式、直传排除项）由
// relaykit_bridge 的 route_parity_test 表驱动矩阵守卫，改动本函数时跑该测试核对。
func (a *DebugAttempt) CaptureProtocol(info *RelayInfo) {
	if a == nil || info == nil {
		return
	}
	conv := &DebugConversion{
		ClientFormat: string(info.GetOriginalClientFormat()),
	}
	switch {
	case info.ChannelMeta != nil && info.ChannelMeta.Settings.PassThroughBodyEnabled &&
		!passthroughExcluded(info):
		conv.UpstreamFormat = conv.ClientFormat
		conv.Bridge = "pass_through"
	case info.UseResponsesAPI:
		conv.UpstreamFormat = string(constant.RelayFormatResponses)
		conv.Bridge = "responses_api"
	case info.InboundFormat == constant.RelayFormatResponses &&
		info.ChannelMeta != nil && info.ChannelMeta.UpstreamSpeaksResponses():
		conv.UpstreamFormat = string(constant.RelayFormatResponses)
		conv.Bridge = "responses_direct"
	case info.ChannelMeta != nil && info.InboundFormat == constant.RelayFormatClaude &&
		constant.HasNativeClaudeEndpoint(info.ChannelMeta.ChannelType):
		// Claude 入站 + 供应商另挂 Anthropic 兼容端点（如智谱 /api/anthropic/v1/messages）：
		// Claude 体原样直通，不经任何转换
		conv.UpstreamFormat = string(constant.RelayFormatClaude)
	case info.ChannelMeta != nil && constant.IsMultiNativeProvider(info.ChannelMeta.ChannelType) &&
		isNativePassthroughFormat(info.InboundFormat):
		// 多协议原生透传渠道（Team API 聚合等）：三种入站一律同格式直达
		conv.UpstreamFormat = string(info.InboundFormat)
	default:
		conv.UpstreamFormat = nativeUpstreamFormatOf(info, a.channelType)
	}
	for _, f := range info.ConversionChain() {
		conv.Chain = append(conv.Chain, string(f))
	}
	// relaykit 链未覆盖（直传/同构/adaptor 手写转换）且两端协议不同时，兜底记录两端
	if len(conv.Chain) == 0 && conv.UpstreamFormat != conv.ClientFormat {
		conv.Chain = []string{conv.ClientFormat, conv.UpstreamFormat}
	}
	a.conversion = conv
}

// nativeUpstreamFormatOf 渠道在当前模型下的上游原生协议（展示用途），与
// helper.ProviderNativeFormatForModel 同构（common 不能 import helper——helper
// 依赖 common 会循环引用，故按同构复刻，两处同步由 relaykit_bridge 的
// route_parity_test 守卫）。此前只看渠道类型：Vertex 是模型名驱动的双协议上游
// （Claude 模型会误标成 gemini）、Ollama 有自有 wire 格式（会误标成 openai）。
// 模型名取 UpstreamModelName，缺省回落客户端请求模型名，与 helper 口径一致。
func nativeUpstreamFormatOf(info *RelayInfo, fallbackType int) string {
	providerType := fallbackType
	if info != nil && info.ChannelMeta != nil {
		providerType = info.ChannelMeta.ChannelType
	}
	switch constant.ProviderType(providerType) {
	case constant.ProviderVertex:
		// Vertex：模型名含 "claude" 走 Claude 侧（rawPredict），否则 Gemini 侧
		if vertexSpeaksClaude(info) {
			return string(constant.RelayFormatClaude)
		}
		return string(constant.RelayFormatGemini)
	case constant.ProviderClaude:
		return string(constant.RelayFormatClaude)
	case constant.ProviderGemini:
		return string(constant.RelayFormatGemini)
	case constant.ProviderOllama:
		return string(constant.RelayFormatOllama)
	default:
		return string(constant.RelayFormatOpenAI)
	}
}

// vertexSpeaksClaude Vertex 渠道当前模型是否走 Claude 侧协议，判据与
// helper.VertexModelFormat 同构（模型名不区分大小写包含 "claude"），
// 两处同步由 relaykit_bridge 的 route_parity_test 守卫。
func vertexSpeaksClaude(info *RelayInfo) bool {
	if info == nil || info.ChannelMeta == nil ||
		constant.ProviderType(info.ChannelMeta.ChannelType) != constant.ProviderVertex {
		return false
	}
	model := info.ChannelMeta.UpstreamModelName
	if model == "" {
		model = info.OriginModelName
	}
	return strings.Contains(strings.ToLower(model), "claude")
}

// passthroughExcluded 显式开启直连（PassThroughBodyEnabled）时的排除项，与
// handler.CanPassthrough 中「显式开关之前」的排除分支同判据（common 不能 import
// handler 会循环依赖，故按同构复刻）：命中任一项时请求实际仍走转换/adaptor 改写
// 路径，调试标注不得记为 pass_through，落后续分支按实际路径标注。
func passthroughExcluded(info *RelayInfo) bool {
	mode := constant.RelayMode(info.RelayMode)
	channelType := constant.ProviderType(info.ChannelMeta.ChannelType)
	// Gemini 图片生成/编辑：generateContent/predict 结构不一致，必须经 adaptor 组装
	if (mode == constant.RelayModeImagesGenerations || mode == constant.RelayModeImagesEdits) &&
		channelType == constant.ProviderGemini {
		return true
	}
	// responses-only 桥接渠道的 chat 入站：必须经 chat→Responses 桥接
	if info.ChannelMeta.ChatViaResponses && mode == constant.RelayModeChatCompletions {
		return true
	}
	// Vertex Claude 模型：rawPredict 需体内改写，必须经 adaptor
	if channelType == constant.ProviderVertex && vertexSpeaksClaude(info) {
		return true
	}
	return false
}

// isNativePassthroughFormat 多协议原生透传渠道可同格式直达的入站格式。
func isNativePassthroughFormat(f constant.RelayFormat) bool {
	switch f {
	case constant.RelayFormatOpenAI, constant.RelayFormatClaude, constant.RelayFormatGemini:
		return true
	}
	return false
}

// Submit 中间失败尝试：立即经钩子异步落库（is_final=false，段4为空——该尝试未向客户端写出字节）
func (a *DebugAttempt) Submit(err error) {
	if a == nil {
		return
	}
	a.errText = debugErrText(err)
	if hook := SubmitDebugLog; hook != nil {
		hook(context.Background(), a.buildRecord(false, 0, 0))
	}
}

// MarkFinal 标记为最终尝试（成功/终止/流中断）：挂起等待外层 FinalizeAndSubmit 补段4后提交
func (a *DebugAttempt) MarkFinal(err error) {
	if a == nil {
		return
	}
	a.errText = debugErrText(err)
	a.session.pending = a
}

// FinalizeAndSubmit 补段4并提交最终尝试记录。由外层 handler 在客户端响应写完后调用
// （recordAudit 收尾处），幂等：重复调用或无挂起尝试时为 no-op。
func (s *DebugSession) FinalizeAndSubmit(totalLatencyMs, firstTokenMs int64) {
	if s == nil || s.finalized {
		return
	}
	s.finalized = true
	a := s.pending
	if a == nil {
		return
	}
	if hook := SubmitDebugLog; hook != nil {
		hook(context.Background(), a.buildRecord(true, totalLatencyMs, firstTokenMs))
	}
}

// buildRecord 汇总四段与元数据构建落库记录。isFinal=true 时从 clientWriter 补段4。
func (a *DebugAttempt) buildRecord(isFinal bool, totalLatencyMs, firstTokenMs int64) *DebugLogRecord {
	s := a.session
	snap := a.Capture.snapshot()

	rec := &DebugLogRecord{
		ChannelID:     a.channelID,
		ChannelName:   a.channelName,
		ChannelType:   a.channelType,
		RequestID:     s.requestID,
		TenantID:      s.tenantID,
		UserID:        s.userID,
		ApiKeyID:      s.apiKeyID,
		ModelName:     a.modelName,
		UpstreamModel: a.upstreamModel,
		RelayMode:     a.relayMode,
		InboundPath:   s.path,
		UpstreamURL:   snap.URL,
		IsStream:      a.isStream,
		RetryIndex:    a.retryIndex,
		IsFinal:       isFinal,

		UpstreamStatusCode: snap.Status,
		Error:              a.errText,

		// 段1（会话级，全部尝试共享）
		ClientReqHeaders: s.clientReqHeaders,
		ClientReqBody:    s.clientReqBody,

		// 段2/段3（传输层捕获）
		UpstreamReqHeaders:  snap.ReqHeaders,
		UpstreamReqBody:     snap.ReqBody,
		UpstreamRespHeaders: snap.RespHeaders,
		UpstreamRespBody:    snap.RespBody,

		UpstreamLatencyMs: snap.LatencyMs,

		Conversion: a.conversion,
	}

	if snap.Err != "" && rec.Error == "" {
		// 传输层错误（连接失败等）未被上层 err 覆盖时兜底保留
		rec.Error = snap.Err
	}

	if isFinal && s.clientWriter != nil {
		// 段4：客户端响应
		rec.ClientRespHeaders = s.clientWriter.HeaderSnapshot()
		rec.ClientRespBody = s.clientWriter.Bytes()
		rec.ClientStatusCode = s.clientWriter.StatusCode()
		rec.TotalLatencyMs = totalLatencyMs
		rec.FirstTokenMs = firstTokenMs
	}
	return rec
}

func debugErrText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
