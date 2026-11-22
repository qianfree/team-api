package common

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/dto"
	"github.com/qianfree/team-api/relaykit/relayconvert/convmeta"
	"github.com/qianfree/team-api/relaykit/types"
)

// ChannelMeta 渠道元信息，由调度器填充
type ChannelMeta struct {
	ChannelID int64
	// KeyID 实际使用的渠道 Key（凭证级归因；0=未知）。任务链路据此持久化
	// channel_key_id，轮询/产物下载按它取凭证（多 Key 分组防错配）
	KeyID             int64
	ChannelType       int // ProviderType 常量
	ChannelName       string
	BaseURL           string
	ApiKey            string // 解密后的上游 API Key
	UpstreamModelName string // 上游实际模型名（可能与用户请求不同）
	IsModelMapped     bool   // 是否经过模型名映射
	Settings          ChannelSettings

	// 协议能力（chn_abilities 渠道×模型级）：
	// SupportsResponses：模型支持 /v1/responses，responses 入站原样直连（不做 chat 转换）；
	// ChatViaResponses：responses-only 上游，chat 入站经桥接转换后发送 /v1/responses。
	// ChatViaResponses 隐含上游原生说 Responses 协议（UpstreamSpeaksResponses）。
	SupportsResponses bool
	ChatViaResponses  bool

	// ── 模型级协议（二期 P2）：主协议/原生集合/渠道默认/端点，由裁决链消费 ──
	UpstreamProtocol  string                      // 模型主协议（含 key 级覆盖后的最终值）；空=继承渠道默认
	NativeProtocols   []string                    // 可原生直连的协议集合
	DefaultProtocol   string                      // 渠道默认主协议（与 ProtocolEndpoints 任一非空=启用新链）
	ProtocolEndpoints map[string]ProtocolEndpoint // 协议端点配置
}

// ── 新裁决链方法（二期 P2，A 稿 §3.3.3；key 为 ProtocolKey* 常量）──

// ProtocolAdopted 是否已启用新裁决链：default_protocol 或 protocol_endpoints 任一配置。
// false = 整链惰性，走存量 ProviderNativeFormatFor 逻辑（存量零行为变更的实现边界）。
func (m *ChannelMeta) ProtocolAdopted() bool {
	return m != nil && (m.DefaultProtocol != "" || len(m.ProtocolEndpoints) > 0)
}

// NativeProtocolHit 入站协议命中模型原生集合（native_protocols）且该协议端点已配置
// （仅「路径可用」不够——模型必须显式声明才会原生直连，A 稿 §3.3.4）。
func (m *ChannelMeta) NativeProtocolHit(key string) bool {
	if m == nil || key == "" {
		return false
	}
	for _, p := range m.NativeProtocols {
		if p == key {
			return m.EndpointConfigured(key)
		}
	}
	return false
}

// MainProtocolKey 主协议 key：模型 upstream_protocol > 渠道 default_protocol；空 = 未定。
func (m *ChannelMeta) MainProtocolKey() string {
	if m == nil {
		return ""
	}
	if m.UpstreamProtocol != "" {
		return m.UpstreamProtocol
	}
	return m.DefaultProtocol
}

// EndpointConfigured 某协议端点是否已配置（default 模式允许无 value）。
func (m *ChannelMeta) EndpointConfigured(key string) bool {
	_, ok := m.ProtocolEndpoints[key]
	return ok
}

// UpstreamSpeaksResponses 上游（针对当前模型）是否原生支持 Responses 协议：
// supports_responses 或 chat_via_responses 任一为真即成立——后者定义上就是
// "上游只有 /v1/responses"，responses 入站在其上同样应直连而非转 chat。
func (m *ChannelMeta) UpstreamSpeaksResponses() bool {
	return m != nil && (m.SupportsResponses || m.ChatViaResponses)
}

const (
	// DefaultTimeoutSeconds 非流式请求的内置默认总超时（http.Client.Timeout）。
	// 推理模型（GLM-4.5/4.6 thinking、Claude thinking 等）非流式调用需跑完整段生成才回响应头，
	// 60s 会误杀；放宽到 180s。个别仍超时的模型建议在渠道级 settings.timeout_seconds 配 >180（自动切 longRun 传输层）。
	// 该常量仅作系统设置 request_timeout_seconds 未配置时的最终兜底。
	DefaultTimeoutSeconds       = 180
	ImagesGenerationTimeoutSecs = 600

	// DefaultStreamIdleTimeoutSeconds 流式响应的内置默认空闲超时（两个 chunk 之间的最大间隔，非总时长）。
	// 仅作系统设置 streaming_timeout_seconds 未配置时的最终兜底。
	DefaultStreamIdleTimeoutSeconds = 300
)

// 全局超时配置（sys_options request_timeout_seconds / streaming_timeout_seconds），
// 0 表示未配置、回落内置默认。relay 包不 import internal（会循环依赖），
// 由 internal 侧在启动时与配置变更时（OnSettingsChanged，免重启）注入。
var (
	globalRequestTimeoutSeconds    atomic.Int64
	globalStreamIdleTimeoutSeconds atomic.Int64
)

// SetGlobalRequestTimeoutSeconds 注入全局非流式请求超时（<=0 视为未配置）。
func SetGlobalRequestTimeoutSeconds(seconds int) {
	if seconds < 0 {
		seconds = 0
	}
	globalRequestTimeoutSeconds.Store(int64(seconds))
}

// GlobalRequestTimeoutSeconds 返回全局非流式请求超时（未配置返回内置默认 180s）。
func GlobalRequestTimeoutSeconds() int {
	if v := int(globalRequestTimeoutSeconds.Load()); v > 0 {
		return v
	}
	return DefaultTimeoutSeconds
}

// SetGlobalStreamIdleTimeoutSeconds 注入全局流式空闲超时（<=0 视为未配置）。
func SetGlobalStreamIdleTimeoutSeconds(seconds int) {
	if seconds < 0 {
		seconds = 0
	}
	globalStreamIdleTimeoutSeconds.Store(int64(seconds))
}

// GlobalStreamIdleTimeoutSeconds 返回全局流式空闲超时（未配置返回内置默认 300s）。
func GlobalStreamIdleTimeoutSeconds() int {
	if v := int(globalStreamIdleTimeoutSeconds.Load()); v > 0 {
		return v
	}
	return DefaultStreamIdleTimeoutSeconds
}

// GetTimeoutSeconds 返回请求超时秒数。
// 优先级：渠道自定义 > 全局配置（系统设置）> 内置默认。图片生成/编辑模式强制最低 600s
// （即使渠道配置了更短的自定义超时）——生图普遍 30-60s+ 且 b64 响应体 MB 级下载慢，
// 短超时会在读响应体阶段误杀（edits 曾被全局 30s 配置打到 Client.Timeout 取消）。
func (s ChannelSettings) GetTimeoutSeconds(relayMode int) int {
	switch constant.RelayMode(relayMode) {
	case constant.RelayModeImagesGenerations, constant.RelayModeImagesEdits:
		if s.TimeoutSeconds > ImagesGenerationTimeoutSecs {
			return s.TimeoutSeconds
		}
		return ImagesGenerationTimeoutSecs
	}
	if s.TimeoutSeconds > 0 {
		return s.TimeoutSeconds
	}
	return GlobalRequestTimeoutSeconds()
}

// ChannelSettings 渠道配置（来自 chn_channels.settings JSONB）
// 协议端点配置 key（与 constant.RelayFormat 的对应关系由裁决层 EndpointKeyFor 维护）
const (
	ProtocolKeyOpenAIChat     = "openai_chat"
	ProtocolKeyClaudeMessages = "claude_messages"
	ProtocolKeyGemini         = "gemini"
	ProtocolKeyResponses      = "responses"
	ProtocolKeyEmbeddings     = "embeddings"
)

// ProtocolEndpoint 单个协议端点的配置（chn_channels.settings.protocol_endpoints 单项）。
type ProtocolEndpoint struct {
	Mode  string `json:"mode"`            // default=按官方路径模板拼接 / path=相对 base_url 路径 / url=完整 URL
	Value string `json:"value,omitempty"` // path 模式的路径或 url 模式的完整地址（支持 {model}/{method} 模板）
	Auth  string `json:"auth,omitempty"`  // 空=沿用渠道鉴权习惯 / bearer / x-api-key / x-goog-api-key
}

type ChannelSettings struct {
	TimeoutSeconds         int            `json:"timeout_seconds"`                     // 请求超时秒数，默认 60
	RetryCount             int            `json:"retry_count"`                         // 重试次数，默认 1
	ParamOverride          map[string]any `json:"param_override,omitempty"`            // 请求体改写规则
	HeaderOverride         map[string]any `json:"header_override,omitempty"`           // Header 改写规则
	PassThroughBodyEnabled bool           `json:"pass_through_body_enabled,omitempty"` // 直连转发：跳过协议转换，原始请求体直接转发上游

	// System Prompt 注入
	SystemPrompt         string `json:"system_prompt,omitempty"`          // 渠道级系统提示词
	SystemPromptOverride bool   `json:"system_prompt_override,omitempty"` // true=替换已有 system message，false=追加

	// 状态码重映射（JSON 格式如 {"429": 500, "403": 500}）
	StatusCodeMapping string `json:"status_code_mapping,omitempty"`

	// 字段清理（安全与成本控制）
	AllowServiceTier      bool `json:"allow_service_tier,omitempty"`      // 允许 service_tier 字段（默认移除，避免额外费用）
	AllowInferenceGeo     bool `json:"allow_inference_geo,omitempty"`     // 允许 inference_geo 字段（Claude 数据驻留）
	AllowSpeed            bool `json:"allow_speed,omitempty"`             // 允许 speed 字段（Claude 推理速度模式）
	DisableStore          bool `json:"disable_store,omitempty"`           // 禁用 store 字段（隐私保护）
	AllowSafetyIdentifier bool `json:"allow_safety_identifier,omitempty"` // 允许 safety_identifier 字段（默认移除）

	// BaseURLType base_url 填写形态：""（默认）=自动，以供应商已知版本段结尾时自动剥离；
	// "root"=站点根（域名），原样使用由 adaptor 拼完整路径；
	// "versioned"=已含版本前缀（如 /v1、/v1beta、/api/paas/v4），转发前按供应商剥离。
	// 归一化见 relay/helper.NormalizeBaseURL
	BaseURLType string `json:"base_url_type,omitempty"`

	// UseProxy 启用代理，使用系统配置的代理地址转发请求
	UseProxy bool `json:"use_proxy,omitempty"`

	// WebSearchToGoogleSearch 将客户端请求的服务端 web_search 工具映射为 Gemini 原生
	// googleSearch（仅 Gemini 上游生效；grounded 请求 Google 按搜索次数另行计价，默认关闭）
	WebSearchToGoogleSearch bool `json:"web_search_to_google_search,omitempty"`

	// DebugLogEnabled 启用渠道调试日志：记录经该渠道每次请求尝试的四段完整报文
	//（客户端↔系统↔上游，body 不截断、凭证脱敏）。数据量大，仅排查问题时开启
	DebugLogEnabled bool `json:"debug_log_enabled,omitempty"`

	// PluginKey JS 任务插件绑定（仅 ProviderJSTask 渠道有效）：
	// 指向已激活的 js_plugin_versions.plugin_key，adaptor 据此路由到具体插件实例。
	PluginKey string `json:"plugin_key,omitempty"`

	// ── 模型级协议（二期 P2，A 稿 §3.3）──
	// DefaultProtocol 渠道默认主协议（模型未声明 upstream_protocol 时的转换目标）。
	// 与 ProtocolEndpoints 任一非空 = 渠道「已启用新配置」，裁决链生效；
	// 均为空 = 整链惰性，走存量 ProviderNativeFormatFor 逻辑（存量零行为变更边界）。
	DefaultProtocol string `json:"default_protocol,omitempty"`

	// ProtocolEndpoints 按协议配置的端点（key: openai_chat/claude_messages/gemini/responses/embeddings）。
	// 仅「路径可用」语义：模型还需 native_protocols 含该协议才会原生直连（A 稿 §3.3.4）。
	ProtocolEndpoints map[string]ProtocolEndpoint `json:"protocol_endpoints,omitempty"`

	// 调试目标过滤（AND 组合，0 = 不限）：只捕捉匹配租户/成员/密钥的请求，
	// 避免调试期间把全部租户的报文都录下来
	DebugLogTenantID int64 `json:"debug_log_tenant_id,omitempty"`
	DebugLogUserID   int64 `json:"debug_log_user_id,omitempty"`
	DebugLogApiKeyID int64 `json:"debug_log_api_key_id,omitempty"`
}

// DebugTargetMatch 调试目标过滤：已设置的过滤器全部匹配（AND），未设置（0）= 不限。
// 在渠道调试开关开启的前提下由 relay 接线处调用，不匹配则整条捕获链跳过。
func (s ChannelSettings) DebugTargetMatch(tenantID, userID, apiKeyID int64) bool {
	if s.DebugLogTenantID > 0 && tenantID != s.DebugLogTenantID {
		return false
	}
	if s.DebugLogUserID > 0 && userID != s.DebugLogUserID {
		return false
	}
	if s.DebugLogApiKeyID > 0 && apiKeyID != s.DebugLogApiKeyID {
		return false
	}
	return true
}

// RelayInfo 代理请求上下文，贯穿整个 relay 请求链路
type RelayInfo struct {
	Context context.Context

	// 认证信息（由 API Key 中间件设置）
	TenantID  int64
	UserID    int64
	ApiKeyID  int64
	ProjectID int64 // 通过 API Key 关联的项目 ID

	// 请求元信息
	RequestID       string
	RelayMode       int // RelayMode 常量
	IsStream        bool
	OriginModelName string // 用户请求的模型名
	RequestURLPath  string
	RequestHeaders  http.Header
	// RequestBody 客户端原始请求体（转发改写前的入站 JSON）。formula 计费的
	// param() 请求规则探测用：预扣与结算共用同一份（RelayHandler 作用域常驻，
	// GoFrame 请求体已缓存，无重复读取问题）；任务路径不使用（探测值提交时冻结进 ratios）
	RequestBody []byte
	StartTime   time.Time

	// ImageCount 图片协议顶层 n（一次生成 n 张，入口已校验为 1~10 的整数，非法值 400 拒绝）。
	// 按次计费（per_request）按张数放大（预扣与结算同口径）；token 计费不乘——usage 已随 n 放大。
	// 0/1 表示无放大。
	ImageCount int

	// 渠道信息（由调度器设置）
	ChannelMeta *ChannelMeta

	// 重试状态
	RetryIndex int
	LastError  error

	// 响应追踪
	StreamStatus      *StreamStatus
	FirstResponseTime time.Time

	// 上游请求 ID（从上游响应头提取，见 helper.ExtractUpstreamRequestID）。
	// 重试时每次尝试覆盖，终值为最后一次尝试的 ID；用于排障时在上游日志中
	// 定位同一次调用。Realtime（WebSocket）链路无 HTTP 响应头，恒为空。
	UpstreamRequestID string

	// 入站格式：openai / claude / gemini / responses
	// 决定适配器是否需要做格式转换
	InboundFormat constant.RelayFormat

	// ClientFormat 客户端原始请求格式（在格式转换前保存）
	ClientFormat constant.RelayFormat

	// RuntimeHeadersOverride 由 ParamOverride 中的 set_header/delete_header 操作
	// 动态产生的 header 覆盖，优先级高于 ChannelSettings.HeaderOverride。
	RuntimeHeadersOverride map[string]string

	// UseResponsesAPI 桥接标志：客户端发送 Chat Completions，但请求应通过 Responses API 发送到上游
	UseResponsesAPI bool

	// ResponsesRequest responses 入站请求快照（ConvertResponsesToOpenAI 解析后 stash），
	// 供 chat 上游响应合成回 Responses 格式时 echo temperature/top_p/max_output_tokens/instructions。
	// 直连（原生 Responses 上游）路径不填充，合成时保持默认值。
	ResponsesRequest *dto.OpenAIResponsesRequest

	// Thinking 后缀路由（从模型名解析，供适配器消费）
	BaseModelName string // 计费/调度用的目录模型名（lookup 口径，现恒等于 OriginModelName）

	// WebSocket 连接（仅 Realtime 模式使用）
	ClientConn interface{} // *websocket.Conn — 使用 interface{} 避免 relay 层直接依赖 gorilla/websocket
	TargetConn interface{} // *websocket.Conn — 上游 WebSocket 连接

	// relaykit Meta 接口所需字段
	estimatePromptTokens int
	claudeConvertInfo    *convmeta.ClaudeConvertInfo
	sendResponseCount    int
	conversionChain      []types.RelayFormat
	convOptions          *convmeta.Options
}

// GetOriginalClientFormat 返回客户端原始请求格式
func (info *RelayInfo) GetOriginalClientFormat() constant.RelayFormat {
	if info.ClientFormat != "" {
		return info.ClientFormat
	}
	return info.InboundFormat
}

// SetFirstResponseTime 记录首次响应时间
func (info *RelayInfo) SetFirstResponseTime() {
	if info.FirstResponseTime.IsZero() {
		info.FirstResponseTime = time.Now()
	}
}

// LatencyMs 返回首字节延迟（毫秒）
func (info *RelayInfo) LatencyMs() float64 {
	if info.FirstResponseTime.IsZero() {
		return 0
	}
	return float64(info.FirstResponseTime.Sub(info.StartTime).Milliseconds())
}

// TotalLatencyMs 返回总延迟（毫秒）
func (info *RelayInfo) TotalLatencyMs() float64 {
	return float64(time.Since(info.StartTime).Milliseconds())
}

// ============================================================================
// convmeta.Meta 接口实现（供 relaykit 转换器使用）
// ============================================================================

var _ convmeta.Meta = (*RelayInfo)(nil)

func (info *RelayInfo) GetOriginModelName() string {
	if info == nil {
		return ""
	}
	return info.OriginModelName
}

func (info *RelayInfo) GetUpstreamModelName() string {
	if info == nil || info.ChannelMeta == nil {
		return ""
	}
	return info.ChannelMeta.UpstreamModelName
}

func (info *RelayInfo) HasChannelMeta() bool {
	return info != nil && info.ChannelMeta != nil
}

func (info *RelayInfo) GetChannelID() int {
	if info == nil || info.ChannelMeta == nil {
		return 0
	}
	return int(info.ChannelMeta.ChannelID)
}

func (info *RelayInfo) GetChannelType() int {
	if info == nil || info.ChannelMeta == nil {
		return 0
	}
	return info.ChannelMeta.ChannelType
}

func (info *RelayInfo) GetIsStream() bool {
	if info == nil {
		return false
	}
	return info.IsStream
}

func (info *RelayInfo) GetEstimatePromptTokens() int {
	if info == nil {
		return 0
	}
	return info.estimatePromptTokens
}

// SetEstimatePromptTokens 记录请求侧估算的输入 token 数（与预扣估价同源），
// 供流中断结算时在上游 usage 缺失的情况下按估算值对输入正常计费。
func (info *RelayInfo) SetEstimatePromptTokens(tokens int) {
	if info == nil {
		return
	}
	info.estimatePromptTokens = tokens
}

func (info *RelayInfo) EnsureClaudeConvertInfo() *convmeta.ClaudeConvertInfo {
	if info == nil {
		return &convmeta.ClaudeConvertInfo{LastMessagesType: convmeta.LastMessageTypeNone}
	}
	if info.claudeConvertInfo == nil {
		info.claudeConvertInfo = &convmeta.ClaudeConvertInfo{LastMessagesType: convmeta.LastMessageTypeNone}
	}
	return info.claudeConvertInfo
}

func (info *RelayInfo) GetSendResponseCount() int {
	if info == nil {
		return 0
	}
	return info.sendResponseCount
}

func (info *RelayInfo) IncrSendResponseCount() {
	if info == nil {
		return
	}
	info.sendResponseCount++
}

func (info *RelayInfo) AppendRequestConversion(format types.RelayFormat) {
	if info == nil || format == "" {
		return
	}
	if n := len(info.conversionChain); n > 0 && info.conversionChain[n-1] == format {
		return
	}
	info.conversionChain = append(info.conversionChain, format)
}

// ConversionChain 返回请求侧协议转换链（relaykit 转换器追加；直传/同构路径可能为空）。
// 供渠道调试日志记录协议转换轨迹。
func (info *RelayInfo) ConversionChain() []types.RelayFormat {
	if info == nil {
		return nil
	}
	return info.conversionChain
}

// convmeta.ResponsesStash 能力接口实现：r2c 转换器把解析后的 Responses 入站请求
// 快照存进 RelayInfo.ResponsesRequest，响应合成侧（chat→Responses 回显）经此读取。
var _ convmeta.ResponsesStash = (*RelayInfo)(nil)

func (info *RelayInfo) StashResponsesRequest(req *dto.OpenAIResponsesRequest) {
	if info == nil {
		return
	}
	info.ResponsesRequest = req
}

func (info *RelayInfo) StashedResponsesRequest() *dto.OpenAIResponsesRequest {
	if info == nil {
		return nil
	}
	return info.ResponsesRequest
}

// convmeta.SoftErrorRecorder 能力接口实现：转换器跳过的无法解析行等软错误落到 StreamStatus，
// 随流结束摘要一同可见（此前这类行被静默 continue，排障只能靠逐帧对照调试日志）。
var _ convmeta.SoftErrorRecorder = (*RelayInfo)(nil)

func (info *RelayInfo) RecordConvertSoftError(msg string) {
	if info == nil || info.StreamStatus == nil {
		return
	}
	info.StreamStatus.RecordError("convert: " + msg)
}

func (info *RelayInfo) ConvOptions() *convmeta.Options {
	if info == nil {
		return &convmeta.Options{}
	}
	if info.convOptions == nil {
		info.convOptions = info.buildConvOptions()
	}
	return info.convOptions
}

// buildConvOptions 从配置系统构建转换选项快照
func (info *RelayInfo) buildConvOptions() *convmeta.Options {
	opts := &convmeta.Options{
		Claude: convmeta.ClaudeOptions{
			DefaultMaxTokens: defaultMaxTokensForClaude,
		},
		Gemini: convmeta.GeminiOptions{
			FunctionCallThoughtSignatureEnabled: true, // TODO(qian): 从渠道配置读取
			SupportsImagine:                     supportsImagineModel,
			SafetySetting:                       nil, // TODO(qian): 从渠道配置读取
			WebSearchToGoogleSearch:             info.ChannelMeta != nil && info.ChannelMeta.Settings.WebSearchToGoogleSearch,
		},
		OpenRouterDialect: info.ChannelMeta != nil && info.ChannelMeta.ChannelType == int(constant.ProviderOpenRouter),
	}
	return opts
}

// defaultMaxTokensForClaude 返回 Claude 模型的默认 max_tokens
func defaultMaxTokensForClaude(modelName string) int {
	// 根据模型返回合理的默认值
	// Claude 3.5 Sonnet 和 Opus 支持更大的输出
	switch {
	case contains(modelName, "claude-3-5-sonnet"):
		return 8192
	case contains(modelName, "claude-3-opus"):
		return 4096
	case contains(modelName, "claude-3-sonnet"):
		return 4096
	case contains(modelName, "claude-3-haiku"):
		return 4096
	default:
		return 4096
	}
}

// supportsImagineModel 检查 Gemini 模型是否支持图像生成
func supportsImagineModel(modelName string) bool {
	return contains(modelName, "imagine")
}

// contains 检查字符串是否包含子串（简单辅助函数）
func contains(s, substr string) bool {
	return len(s) >= len(substr) && indexOf(s, substr) >= 0
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
