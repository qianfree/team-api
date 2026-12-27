package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/internal/dispatchadapter"
	billinglogic "github.com/qianfree/team-api/internal/logic/billing"
	commonlogic "github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/logic/monitor"
	relaylogic "github.com/qianfree/team-api/internal/logic/relay"
	tenantlogic "github.com/qianfree/team-api/internal/logic/tenant"
	"github.com/qianfree/team-api/relay/channel"
	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/common/tokenestimate"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/helper"
	"github.com/qianfree/team-api/relay/override"
	"github.com/qianfree/team-api/relaykit/dispatch"
)

// RelayContext relay 请求上下文（从 GoFrame handler 传入）
type RelayContext struct {
	TenantID        int64
	UserID          int64
	ApiKeyID        int64
	ProjectID       int64 // 通过 API Key 关联的项目 ID
	RequestID       string
	Writer          http.ResponseWriter
	Scope           string                  // API Key scope
	ClientIP        string                  // 客户端 IP
	KeyRateLimitQps int                     // API Key QPS 覆盖值，0 表示使用全局默认
	KeyConcurrency  int                     // API Key 并发限制，0 表示不限制
	KeyIpWhitelist  string                  // API Key IP 白名单
	KeyTotalQuota   float64                 // API Key 总额度，0 表示不限制
	KeyUsedQuota    float64                 // API Key 已用额度（仅展示/审计，额度检查会鲜读 DB）
	ForwardingTrace *common.ForwardingTrace // 转发路径追踪（仅管理员可见）
	Debug           *common.DebugSession    // 渠道调试日志会话（仅调试开关开启的请求非 nil）
	RequestMeta     *common.RequestMeta     // 请求规格元数据（用量日志与审计日志共用，避免重复解析）
}

// BillingResult 计费结果（返回给调用方用于设置响应头）
type BillingResult struct {
	PreDeductAmount float64
	ActualCost      float64
	RateLimitInfo   *common.RateLimitInfo
	Deprecation     *common.DeprecationInfo
	FirstTokenMs    int
}

// relayValidation 请求校验结果，供重试循环使用
type relayValidation struct {
	relayMode       constant.RelayMode
	relayModeStr    string
	modelName       string
	lookupModel     string
	isStream        bool
	estimatedTokens int
	maxTokens       int
	imageCount      int    // 图片协议顶层 n（生成张数），n>1 时按次计费按张数放大
	reasoningEffort string // 请求体推理强度/思考预算（OpenAI effort 枚举 / Claude budget:N / Gemini level），用量日志展示
	serviceTier     string // 请求体服务等级（OpenAI/Claude 顶层 service_tier），用量日志展示
	requestMeta     *common.RequestMeta
	depInfo         *common.DeprecationInfo
	billingResult   *BillingResult
	sessionSignals  dispatch.SessionSignals // 请求体中的会话信号（影子模式/新调度用）
}

type modelMappingProvider interface {
	GetModelMapping(ctx context.Context, modelName string) (standardName string, category string, err error)
}

// resolveRelayModel 校验模型在目录中存在，返回计费/调度用的目录模型名与模型分类。
// 历史上此处还承担 thinking/effort 模型名后缀（-thinking/-high 等虚拟模型语法）的
// 解析回退；该语法已于 2026-09 移除（无存量使用，思考参数一律由客户端请求参数表达），
// 目录名即请求名。
func resolveRelayModel(ctx context.Context, provider modelMappingProvider, modelName string) (string, string, error) {
	_, category, err := provider.GetModelMapping(ctx, modelName)
	if err != nil {
		return "", "", err
	}
	return modelName, category, nil
}

// checkModelCategoryMatchesMode embeddings/rerank 入口的模型分类预校验：
// 用 chat 类模型调这些端点提前本地拒绝，不再路由到渠道后由上游报出难懂的错误。
// category 为空时放行（目录数据不全不误杀）；chat 族入口不校验（主路径，兼容面最宽）。
func checkModelCategoryMatchesMode(modelName, category string, mode constant.RelayMode) error {
	var want string
	switch mode {
	case constant.RelayModeEmbeddings:
		want = "embedding"
	case constant.RelayModeRerank:
		want = "rerank"
	default:
		return nil
	}
	if category == "" || category == want {
		return nil
	}
	return constant.NewRequestError(fmt.Sprintf(
		"model %s (category: %s) does not support the %s endpoint, use a %s model instead",
		modelName, category, mode.String(), want), nil)
}

// validateEmbeddingsRequestParams embeddings 请求参数本地校验（畸形参数 400 拦截，
// 不再透传上游）。input 按 OpenAI 协议允许 string / []string / []int / [][]int
// （token ID 形态），统一约束为 JSON 字符串或数组两种形态。
func validateEmbeddingsRequestParams(rawRequest map[string]json.RawMessage) error {
	input, ok := rawRequest["input"]
	if !ok {
		return constant.NewRequestError("input is required", nil)
	}
	trimmed := bytes.TrimLeft(input, " \t\r\n")
	if len(trimmed) == 0 || (trimmed[0] != '"' && trimmed[0] != '[') {
		return constant.NewRequestError("input must be a string or an array of strings/tokens", nil)
	}
	if v, ok := rawRequest["dimensions"]; ok {
		var dim int
		if json.Unmarshal(v, &dim) == nil && dim <= 0 {
			return constant.NewRequestError("dimensions must be a positive integer", nil)
		}
	}
	if v, ok := rawRequest["encoding_format"]; ok {
		var ef string
		if json.Unmarshal(v, &ef) == nil && ef != "float" && ef != "base64" {
			return constant.NewRequestError("encoding_format must be one of: float, base64", nil)
		}
	}
	return nil
}

// validateRerankRequestParams rerank 请求参数本地校验（Cohere 风格协议）。
// documents 按 Cohere v2 允许 string 或含 text 字段的对象。
func validateRerankRequestParams(rawRequest map[string]json.RawMessage) error {
	if q, ok := rawRequest["query"]; ok {
		var query string
		if json.Unmarshal(q, &query) != nil || query == "" {
			return constant.NewRequestError("query must be a non-empty string", nil)
		}
	} else {
		return constant.NewRequestError("query is required", nil)
	}

	docs, ok := rawRequest["documents"]
	if !ok {
		return constant.NewRequestError("documents is required", nil)
	}
	var documents []json.RawMessage
	if err := json.Unmarshal(docs, &documents); err != nil || len(documents) == 0 {
		return constant.NewRequestError("documents must be a non-empty array", nil)
	}
	for i, d := range documents {
		trimmed := bytes.TrimLeft(d, " \t\r\n")
		if len(trimmed) == 0 || (trimmed[0] != '"' && trimmed[0] != '{') {
			return constant.NewRequestError(fmt.Sprintf("documents[%d] must be a string or an object with a text field", i), nil)
		}
	}

	// 数值下界约束（map 迭代序不定，用切片保证报错稳定）
	numericConstraints := []struct {
		field string
		min   int
	}{
		{"top_n", 0},
		{"max_chunks_per_doc", 1},
		{"overlap_tokens", 0},
	}
	for _, c := range numericConstraints {
		if v, ok := rawRequest[c.field]; ok {
			var n int
			if json.Unmarshal(v, &n) == nil && n < c.min {
				return constant.NewRequestError(fmt.Sprintf("%s must be >= %d", c.field, c.min), nil)
			}
		}
	}
	return nil
}

// validateRelayRequest 校验请求合法性：relay mode、QPS 限流（前置）、模型存在性、弃用状态、成员/API Key 模型范围。
// 纯校验逻辑，无 defer 副作用。
func validateRelayRequest(
	ctx context.Context,
	body []byte,
	path string,
	headers http.Header,
	rc *RelayContext,
	provider common.DataProvider,
	billing common.BillingProvider,
) (*relayValidation, error) {
	// 1. 确定 relay mode
	relayMode := constant.Path2RelayMode(path)
	if relayMode == constant.RelayModeUnknown {
		g.Log().Errorf(ctx, "[RelayHandler] Unknown relay mode for path: %s", path)
		return nil, constant.NewRequestError("unsupported endpoint: "+path, nil)
	}

	// 1.5 QPS 限流检查（尽可能前置：只依赖认证阶段就已就绪的 tenant/user/key ID，
	// 提前到请求体解析和模型权限检查之前，让超限请求以 1 次 Redis EVAL 的成本被拒绝，
	// 不再为其解析大 JSON、查模型缓存。副作用：无效请求（坏 body/无权限模型）也计入
	// QPS 计数——这是期望行为，探测型流量同样应被限流兜住。
	billingResult := &BillingResult{}
	if billing != nil {
		allowed, limitLevel, limit, remaining, resetAt := billing.CheckRateLimit(ctx, rc.TenantID, rc.UserID, rc.ApiKeyID, rc.KeyRateLimitQps)
		if !allowed {
			return nil, &RelayErrorWithRateLimit{
				StatusCode: 429,
				Message:    fmt.Sprintf("rate limit exceeded at %s level", limitLevel),
				LimitLevel: limitLevel,
				Remaining:  remaining,
				ResetAt:    resetAt,
			}
		}
		billingResult.RateLimitInfo = &common.RateLimitInfo{
			Limit:     limit,
			Remaining: remaining,
			ResetAt:   resetAt,
		}
	}

	relayModeStr := relayModeString(relayMode)
	if billing != nil {
		if !billing.CheckScope(rc.Scope, relayModeStr) {
			return nil, constant.NewAuthError("API key scope denied")
		}
		if !billing.CheckIPWhitelist(rc.KeyIpWhitelist, rc.ClientIP) {
			return nil, constant.NewAuthError("IP address is not allowed")
		}
	}

	// 2. 解析请求体获取模型名（JSON 与 multipart 双形态：官方 SDK 对 images/edits、
	// audio/transcriptions 等端点发 multipart 表单，文件 part 透传上游、此处只取标量字段）
	var rawRequest map[string]json.RawMessage
	rawRequest, err := ParseRequestBodyFields(body, headers)
	if err != nil {
		return nil, constant.NewRequestError("invalid request body", err)
	}
	requestMeta := common.ExtractRelayRequestMeta(relayMode, rawRequest)
	rc.RequestMeta = requestMeta

	modelName := ""
	if v, ok := rawRequest["model"]; ok {
		var m string
		if err := json.Unmarshal(v, &m); err == nil {
			modelName = m
		}
	}
	if modelName == "" {
		return nil, constant.NewRequestError("model is required", nil)
	}

	// 2.5 验证模型在目录中存在
	lookupModel, modelCategory, modelErr := resolveRelayModel(ctx, provider, modelName)
	if modelErr != nil {
		if modelErr == common.ErrModelNotFound {
			return nil, constant.NewRequestError("model not found: "+modelName, modelErr)
		}
		return nil, modelErr
	}

	// 2.6 模型分类与端点匹配预校验（chat 模型调 embeddings/rerank 提前本地拒绝）
	if err := checkModelCategoryMatchesMode(modelName, modelCategory, relayMode); err != nil {
		return nil, err
	}

	// 2.7 embeddings/rerank 请求参数本地校验（畸形参数 400 拦截，不再透传上游）
	switch relayMode {
	case constant.RelayModeEmbeddings:
		if err := validateEmbeddingsRequestParams(rawRequest); err != nil {
			return nil, err
		}
	case constant.RelayModeRerank:
		if err := validateRerankRequestParams(rawRequest); err != nil {
			return nil, err
		}
	}

	// 3.5 检查模型弃用状态
	depInfo, _ := provider.GetModelDeprecationInfo(ctx, lookupModel)
	if depInfo != nil && depInfo.Deprecated && depInfo.SunsetDate != "" {
		sunsetTime, _ := time.Parse("2006-01-02", depInfo.SunsetDate)
		if !sunsetTime.IsZero() && time.Now().After(sunsetTime) {
			return nil, constant.NewModelGoneError(lookupModel, depInfo.SunsetDate)
		}
	}
	billingResult.Deprecation = depInfo

	// 3.7 检查成员模型范围
	if allowed, err := provider.CheckMemberModelAccess(ctx, rc.TenantID, rc.UserID, lookupModel); err != nil {
		return nil, err
	} else if !allowed {
		return nil, constant.NewAuthError("model not allowed for this member")
	}

	// 4. API Key 模型范围校验
	if allowed, err := provider.CheckApiKeyModelAccess(ctx, rc.ApiKeyID, lookupModel); err != nil {
		return nil, err
	} else if !allowed {
		return nil, constant.NewAuthError("model not allowed for this API key")
	}

	// 5. QPS 限流已前置到步骤 1.5（见上），此处不再检查

	// 7. 估算输入 token 数
	var contentType string
	if headers != nil {
		contentType = headers.Get("Content-Type")
	}
	estimatedInputTokens := estimateInputTokens(body, contentType, lookupModel)

	var isStream bool
	if streamVal, ok := rawRequest["stream"]; ok {
		_ = json.Unmarshal(streamVal, &isStream)
	}

	// embeddings/rerank 协议不支持流式：显式拒绝而非透传上游（上游对 stream 字段行为不定）
	if isStream && (relayMode == constant.RelayModeEmbeddings || relayMode == constant.RelayModeRerank) {
		return nil, constant.NewRequestError("stream is not supported for this endpoint", nil)
	}

	var maxTokens int
	if mtVal, ok := rawRequest["max_tokens"]; ok {
		_ = json.Unmarshal(mtVal, &maxTokens)
	}
	if mcVal, ok := rawRequest["max_completion_tokens"]; ok {
		var mc int
		_ = json.Unmarshal(mcVal, &mc)
		if mc > maxTokens {
			maxTokens = mc
		}
	}
	if moVal, ok := rawRequest["max_output_tokens"]; ok {
		// Responses API 用 max_output_tokens 而非 max_tokens/max_completion_tokens
		var mo int
		_ = json.Unmarshal(moVal, &mo)
		if mo > maxTokens {
			maxTokens = mo
		}
	}

	// 图片协议顶层 n（一次生成 n 张）：按次计费需按张数放大（预扣与结算同口径）。
	// 合法值为 1~10 的整数，非法直接 400 拒绝（含同步端点对 n 的协议校验语义）；
	// token 计费模型不乘（usage 已随 n 放大）。
	var imageCount int
	if relayMode == constant.RelayModeImagesGenerations || relayMode == constant.RelayModeImagesEdits {
		imageCount, err = parseImageCount(rawRequest["n"])
		if err != nil {
			return nil, constant.NewRequestError(err.Error(), nil)
		}
	}

	return &relayValidation{
		relayMode:       relayMode,
		relayModeStr:    relayModeStr,
		modelName:       modelName,
		lookupModel:     lookupModel,
		isStream:        isStream,
		estimatedTokens: estimatedInputTokens,
		maxTokens:       maxTokens,
		imageCount:      imageCount,
		reasoningEffort: extractReasoningEffort(rawRequest),
		serviceTier:     extractServiceTier(rawRequest),
		requestMeta:     requestMeta,
		depInfo:         depInfo,
		billingResult:   billingResult,
		sessionSignals:  extractSessionSignals(rawRequest),
	}, nil
}

// parseImageCount 解析并校验图片协议顶层 n（JSON 数字或 multipart 字符串形态）。
// 合法值为 1~common.MaxImageCount 的整数：n=1/缺省/null 返回 0（不放大），
// 非整数或超范围返回 ErrInvalidImageCount，由调用方 400 拒绝。
func parseImageCount(raw json.RawMessage) (int, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}
	// JSON 数字先按 float64 解析（3.0 与 3 等价），整数性与范围交给 NormalizeImageCount
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return common.NormalizeImageCount(f)
	}
	// multipart 形态下标量字段保持字符串字面量（见 request_fields.go）
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		v, perr := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if perr != nil {
			return 0, common.ErrInvalidImageCount
		}
		return common.NormalizeImageCount(v)
	}
	return 0, common.ErrInvalidImageCount
}

// extractSessionSignals 从已解析的请求体提取会话信号（解析链的协议内信号部分）。
// 复用 rawRequest 的一次解析，不额外反序列化整个 body。
func extractSessionSignals(rawRequest map[string]json.RawMessage) dispatch.SessionSignals {
	var sig dispatch.SessionSignals
	if v, ok := rawRequest["metadata"]; ok {
		var meta struct {
			UserID string `json:"user_id"`
		}
		if json.Unmarshal(v, &meta) == nil {
			sig.AnthropicUserID = meta.UserID
		}
	}
	if v, ok := rawRequest["previous_response_id"]; ok {
		_ = json.Unmarshal(v, &sig.PreviousResponseID)
	}
	if v, ok := rawRequest["conversation_id"]; ok {
		_ = json.Unmarshal(v, &sig.ConversationID)
	}
	return sig
}

// extractReasoningEffort 从请求体提取推理强度（用量日志 reasoning_effort 列，VARCHAR(20)）。
// 协议归一（各协议字段互斥共存于顶层，按常见度顺序命中）：
//   - OpenAI chat 顶层 reasoning_effort（o 系 / gpt-5+，枚举 minimal/low/medium/high 等）
//   - Responses reasoning.effort
//   - Claude output_config.effort（Anthropic 官方强度枚举 low/medium/high/xhigh/max）
//   - Claude thinking.budget_tokens（无枚举语义，记 budget:N 保留真实预算）；
//     仅 type=enabled 无预算（开关形态）记 enabled
//   - Gemini generationConfig(.thinkingConfig).thinkingLevel（枚举）/ thinkingBudget
//     （数字，-1=动态记 dynamic）；camelCase 与 snake_case（generation_config）两种
//     protobuf JSON 命名均解析
//
// 未携带返回空串；结果按字符截断到列宽（PostgreSQL VARCHAR 超长报错而非截断，
// 防异常长值导致用量记录落库失败）
func extractReasoningEffort(rawRequest map[string]json.RawMessage) string {
	strVal := func(raw json.RawMessage) (string, bool) {
		var s string
		if len(raw) == 0 || json.Unmarshal(raw, &s) != nil || s == "" {
			return "", false
		}
		return s, true
	}

	// OpenAI chat：顶层 reasoning_effort
	if s, ok := strVal(rawRequest["reasoning_effort"]); ok {
		return truncateChars(s, 20)
	}
	// Responses：reasoning.effort
	if raw, ok := rawRequest["reasoning"]; ok {
		var r struct {
			Effort string `json:"effort"`
		}
		if json.Unmarshal(raw, &r) == nil && r.Effort != "" {
			return truncateChars(r.Effort, 20)
		}
	}
	// Claude：output_config.effort（Anthropic 官方思考强度枚举 low/medium/high/xhigh/max，
	// 与 thinking 手动预算互斥，是比 thinking 更直接的强度声明，优先提取）
	if raw, ok := rawRequest["output_config"]; ok {
		var oc struct {
			Effort string `json:"effort"`
		}
		if json.Unmarshal(raw, &oc) == nil && oc.Effort != "" {
			return truncateChars(oc.Effort, 20)
		}
	}
	// Claude：thinking.budget_tokens（有预算记 budget:N）；仅 type 声明思考模式时
	// 原样记录 —— enabled（playground 等客户端的开关形态）/ adaptive（Claude Code
	// 自适应思考，模型自行决定强度）；disabled 与未携带等价不记
	if raw, ok := rawRequest["thinking"]; ok {
		var t struct {
			Type         string `json:"type"`
			BudgetTokens int    `json:"budget_tokens"`
		}
		if json.Unmarshal(raw, &t) == nil {
			if t.BudgetTokens > 0 {
				// budget 为客户端可控的 64 位整数，超长值截断到列宽（防落库失败丢用量日志）
				return truncateChars(fmt.Sprintf("budget:%d", t.BudgetTokens), 20)
			}
			switch t.Type {
			case "enabled", "adaptive":
				return t.Type
			}
		}
	}
	// Gemini：generationConfig.thinkingConfig（枚举优先于数字预算）。protobuf JSON
	// 两种命名均合法：SDK 常发 camelCase，原生 REST 文档为 snake_case，两种都解析。
	// thinkingBudget=-1 是官方「动态思考」哨兵值，记 dynamic。
	geminiEffort := func(level string, budget int) string {
		if level != "" {
			return truncateChars(level, 20)
		}
		switch {
		case budget > 0:
			return truncateChars(fmt.Sprintf("budget:%d", budget), 20)
		case budget == -1:
			return "dynamic"
		}
		return ""
	}
	for _, key := range []string{"generationConfig", "generation_config"} {
		raw, ok := rawRequest[key]
		if !ok {
			continue
		}
		// camelCase：generationConfig.thinkingConfig.thinkingLevel / thinkingBudget
		var g struct {
			ThinkingConfig struct {
				ThinkingLevel  string `json:"thinkingLevel"`
				ThinkingBudget int    `json:"thinkingBudget"`
			} `json:"thinkingConfig"`
		}
		if json.Unmarshal(raw, &g) == nil {
			if v := geminiEffort(g.ThinkingConfig.ThinkingLevel, g.ThinkingConfig.ThinkingBudget); v != "" {
				return v
			}
		}
		// snake_case：generation_config.thinking_config.thinking_level / thinking_budget
		var gs struct {
			ThinkingConfig struct {
				ThinkingLevel  string `json:"thinking_level"`
				ThinkingBudget int    `json:"thinking_budget"`
			} `json:"thinking_config"`
		}
		if json.Unmarshal(raw, &gs) == nil {
			if v := geminiEffort(gs.ThinkingConfig.ThinkingLevel, gs.ThinkingConfig.ThinkingBudget); v != "" {
				return v
			}
		}
	}
	return ""
}

// extractServiceTier 从请求体提取服务等级（用量日志 service_tier 列，VARCHAR(16)）。
// OpenAI chat/Responses 与 Claude 均为顶层 service_tier（default/flex/priority 等），
// 未携带返回空串；按字符截断到列宽（同 extractReasoningEffort 的防落库失败考量）
func extractServiceTier(rawRequest map[string]json.RawMessage) string {
	var s string
	if raw, ok := rawRequest["service_tier"]; ok && json.Unmarshal(raw, &s) == nil && s != "" {
		return truncateChars(s, 16)
	}
	return ""
}

// truncateChars 按字符数截断（len(s) 不超 n 字节的 ASCII 快路径；
// PostgreSQL VARCHAR(n) 计量单位是字符不是字节）
func truncateChars(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// newSettleContext 创建结算/退款/调度上报专用上下文：脱离请求取消（客户端断开不得影响结算），
// 且超时预算从调用时刻起算。不可在请求发出前创建后跨 DoRequest/DoResponse 复用——
// 上游请求与流式转发全程可能远超 30s，提前起算的预算会在结算前耗尽，
// 导致计费记录写入、预扣退款、渠道健康上报拿到已过期的 ctx 而失败。
func newSettleContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(parent), 30*time.Second)
}

// settleSuccessfulRequest 成功路径的计费结算、健康度更新和用量记录。
func settleSuccessfulRequest(
	rc *RelayContext,
	v *relayValidation,
	usage *common.Usage,
	info *common.RelayInfo,
	selection *common.ChannelSelection,
	preDeductAmount float64,
	provider common.DataProvider,
	billing common.BillingProvider,
	headers http.Header,
	path string,
) *BillingResult {
	// 16. 结算费用（使用完整 Usage 含 cache token）
	// 重新创建 context，上游 DoResponse 可能耗时很长（长文本流式输出）
	postCtx, postCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer postCancel()

	// 上游未返回 usage 时回退请求侧估算（仅 embeddings/rerank），避免漏计费
	if applyMissingUsageFallback(usage, v) {
		g.Log().Warningf(postCtx, "[RelayHandler] upstream returned no usage, billing falls back to request-side estimate: request=%s mode=%s estimate_tokens=%d",
			rc.RequestID, v.relayModeStr, v.estimatedTokens)
	}

	var settleResult *common.SettlementResult
	// 结算守卫不得依赖冻结额：信任旁路放行的请求冻结额为 0 但必须结算（否则免费放行）。
	// 估算额下限 0.001 保证任何计费请求都满足结算条件，守卫收敛为 billing != nil。
	if billing != nil {
		settleResult = billing.SettleWithUsage(postCtx, rc.TenantID, rc.UserID, rc.ApiKeyID, selection.ChannelID,
			v.modelName, rc.RequestID, v.relayModeStr,
			usage, preDeductAmount, info)
		if settleResult != nil {
			v.billingResult.ActualCost = settleResult.ActualCost
		} else {
			g.Log().Warningf(postCtx, "[RelayHandler] Settlement failed for request=%s model=%s, refunding pre-deduct amount=%.6f",
				rc.RequestID, v.modelName, preDeductAmount)
			if rErr := billing.SettleFailed(postCtx, rc.TenantID, rc.RequestID, preDeductAmount); rErr != nil {
				g.Log().Errorf(postCtx, "[RelayHandler] Refund pre-deduct failed after settlement failure (needs reconciliation): request=%s tenant=%d err=%v",
					rc.RequestID, rc.TenantID, rErr)
			}
		}
	}

	// 16.5 累加成员已用额度（幂等重复结算 DuplicateSkip 时不得重复累加）
	if billing != nil && settleResult != nil && settleResult.ActualCost > 0 && !settleResult.DuplicateSkip {
		billing.IncrMemberQuotaUsed(postCtx, rc.TenantID, rc.UserID, settleResult.ActualCost)
		billing.IncrApiKeyQuotaUsed(postCtx, rc.ApiKeyID, settleResult.ActualCost)
	}
	if settleResult != nil && settleResult.ActualCost > 0 && rc.ProjectID > 0 {
		if err := tenantlogic.CheckProjectBudget(postCtx, rc.TenantID, rc.ProjectID); err != nil {
			g.Log().Warningf(postCtx, "[RelayHandler] Check project budget failed: tenant=%d project=%d request=%s err=%v",
				rc.TenantID, rc.ProjectID, rc.RequestID, err)
		}
	}

	// 17. 记录用量（健康上报与绑定续期已由调度会话 Finish 完成）
	firstTokenMs := 0
	if !info.FirstResponseTime.IsZero() {
		firstTokenMs = int(info.FirstResponseTime.Sub(info.StartTime).Milliseconds())
	}

	// 构建用量记录。token 标量列由 fillUsageTokenColumns 统一填充（与 usage
	// 文档同源，保证过渡期双写一致），此处只填上下文与请求规格
	usageRecord := &common.UsageRecord{
		TenantID:  rc.TenantID,
		UserID:    rc.UserID,
		ApiKeyID:  rc.ApiKeyID,
		ProjectID: rc.ProjectID,
		ChannelID: selection.ChannelID,
		ModelName: v.modelName,
		RelayMode: int(v.relayMode),
		LatencyMs: info.TotalLatencyMs(),
		IsStream:  v.isStream,
		Success:   true,
		RequestID: rc.RequestID,
		Status:    "success",

		// 请求元数据
		RequestedModel:    v.modelName,
		UpstreamModel:     selection.UpstreamModelName,
		RequestType:       requestType(v.isStream),
		UserAgent:         headers.Get("User-Agent"),
		ClientIP:          rc.ClientIP,
		FirstTokenMs:      firstTokenMs,
		ServiceTier:       v.serviceTier,     // 请求体顶层 service_tier（用量日志展示，此前断链恒空）
		ReasoningEffort:   v.reasoningEffort, // 请求体推理强度/思考预算（同上）
		InboundEndpoint:   path,
		UpstreamRequestID: info.UpstreamRequestID,

		// 渠道详情
		ChannelName: selection.ChannelName,
		ChannelType: selection.ChannelType,

		// 重试
		RetryIndex: info.RetryIndex,

		// 请求规格元数据
		RequestMeta: v.requestMeta,
	}

	// token 标量列 + 统一精简用量明细文档（同源双写，落 usage JSONB）
	fillUsageTokenColumns(usageRecord, usage)
	usageRecord.UsageDetail = common.BuildUsageDetailDoc(usage)

	if v.requestMeta != nil {
		if v.requestMeta.Count > 0 {
			usageRecord.ImageCount = v.requestMeta.Count
		}
		if v.requestMeta.Size != "" {
			usageRecord.ImageSize = v.requestMeta.Size
		} else if v.requestMeta.Resolution != "" {
			usageRecord.ImageSize = v.requestMeta.Resolution
		}
	}

	// 流式追踪：正常结束也落库（done / eof）。eof（上游未发 [DONE] 即结束）按正常结束
	// 结算但属上游侧异常信号，记录后可在用量日志直接区分，无需翻应用日志。
	if info.StreamStatus != nil {
		usageRecord.StreamEndReason = string(info.StreamStatus.GetEndReason())
	}

	// 填充结算费用数据
	if settleResult != nil {
		usageRecord.TotalCost = settleResult.BaseCost
		usageRecord.ActualCost = settleResult.ActualCost
		// bil_ 层金额一律本位币（billing_currency），禁止硬编码币种
		usageRecord.Currency = billinglogic.Currency(postCtx)
		usageRecord.PreDeductAmount = settleResult.PreDeductAmount
		usageRecord.RefundAmount = settleResult.RefundAmount
		usageRecord.SupplementAmount = settleResult.SupplementAmount
		usageRecord.BillingSnapshot = settleResult.BillingSnapshot
		usageRecord.BillingSummary = settleResult.BillingSummary
		usageRecord.BillingMode = settleResult.BillingMode
		usageRecord.BillingSource = settleResult.BillingSource
		usageRecord.RateMultiplier = settleResult.RateMultiplier
		usageRecord.InputCost = settleResult.InputCost
		usageRecord.OutputCost = settleResult.OutputCost
		usageRecord.CacheCreationCost = settleResult.CacheCreationCost
		usageRecord.CacheReadCost = settleResult.CacheReadCost
		usageRecord.ToolSurchargeCost = settleResult.ToolSurchargeCost
	}

	v.billingResult.FirstTokenMs = firstTokenMs
	provider.RecordUsage(postCtx, usageRecord)

	return v.billingResult
}

// RelayHandler 共享的 relay 请求编排逻辑（带重试 + 计费）
func RelayHandler(ctx context.Context, body []byte, path string, headers http.Header, rc *RelayContext, provider common.DataProvider, billing common.BillingProvider) (*common.Usage, *BillingResult, error) {
	// 客户端已断开的请求直接终止（fail-fast）：断开风暴下若继续空转流水线，
	// 额度检查会误报 "load failed ... skipping check"、调度器会把 canceled ctx
	// 误报成"无可用渠道"，还平白消耗限流/并发/DB 资源。
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	// 校验请求（relay mode、模型、权限、限流）
	v, err := validateRelayRequest(ctx, body, path, headers, rc, provider, billing)
	if err != nil {
		return nil, nil, err
	}

	// /v1/files 引用重写：messages 中 image_url.url 的 file-xxx 在此统一替换为对象
	// 存储签名 URL（URL/data URI 引用一律透传）。置于重试循环之前：透传/relaykit/
	// adaptor 三条转换路径共享重写后的 body，且重试不会重复解析。引用不存在按
	// 客户端错误快速失败，避免 file-xxx 原样送上游后报出难以排查的上游错误。
	if newBody, changed, ferr := relaylogic.RewriteImageFileRefsInBody(ctx, rc.TenantID, body); ferr != nil {
		return nil, nil, constant.NewRequestError(ferr.Error(), ferr)
	} else if changed {
		body = newBody
	}

	// 在写入任何响应体之前设置限流/弃用 header（流式响应中 WriteHeader 后无法追加）
	setPreResponseHeaders(rc.Writer, v.billingResult)

	// 资源准备（并发控制 + 监控注册 + 预扣）
	if billing != nil {
		if !billing.AcquireConcurrent(ctx, rc.TenantID, rc.UserID, rc.ApiKeyID, v.modelName) {
			return nil, nil, constant.NewRateLimitError("concurrent request limit exceeded")
		}
		defer billing.ReleaseConcurrent(ctx, rc.TenantID, rc.UserID, rc.ApiKeyID, v.modelName)

		if !billing.AcquireApiKeyConcurrent(ctx, rc.ApiKeyID, rc.KeyConcurrency) {
			return nil, nil, constant.NewRateLimitError("API key concurrent request limit exceeded")
		}
		defer billing.ReleaseApiKeyConcurrent(ctx, rc.ApiKeyID)
	}

	monitor.RegisterRequest(&monitor.TrackedRequest{
		RequestID: rc.RequestID,
		TenantID:  rc.TenantID,
		UserID:    rc.UserID,
		ProjectID: rc.ProjectID,
		ModelName: v.modelName,
		IsStream:  v.isStream,
		StartTime: time.Now(),
		Path:      path,
	})
	defer monitor.UnregisterRequest(rc.RequestID)

	var preDeductAmount float64 // 实际冻结额（结算/退款口径；信任旁路放行时为 0）
	if billing != nil {
		// 估算额与冻结额分离（PreDeductWithTrust）：额度是"控制线"计数器，按估算额预检；
		// 资金侧只有冻结额参与结算与退款。文本对话族（isTextRelayMode）且可用余额超过
		// 信任阈值时不冻结直接放行，结算按实际用量全额扣款（允许负余额）。
		estimated, frozen, err := billing.PreDeductWithTrust(ctx, rc.TenantID, v.modelName, v.imageCount, v.estimatedTokens, v.maxTokens, rc.RequestID, headers, body, isTextRelayMode(v.relayMode))
		if err != nil {
			// 未配价模型 fail-closed：返回明确的请求错误，而非误导性的"余额不足"
			if errors.Is(err, common.ErrModelPricingNotConfigured) {
				return nil, nil, constant.NewRequestError("model pricing not configured: "+v.modelName, err)
			}
			// 表达式计费公式在本次请求上求值失败（多为请求参数类型与公式不符）：请求错误而非余额不足
			if errors.Is(err, common.ErrBillingFormulaEval) {
				return nil, nil, constant.NewRequestError(common.ErrBillingFormulaEval.Error()+": "+v.modelName, err)
			}
			// 钱包余额不足（Lua 返回码 0 哨兵）：402；其余（DB/Redis/定价查询故障）是
			// 内部错误，冒充 402 会误导排障方向且向客户端泄露内部细节，一律 500。
			// 402 不带 Cause：客户端只见干净文案，完整错误链留在写出器 5xx 日志中；
			// 预估费用/可用额度等诊断信息不透出接口，仅由 wallet 层落 Warning 日志。
			if errors.Is(err, common.ErrInsufficientBalance) {
				return nil, nil, constant.NewQuotaError("insufficient balance", nil)
			}
			return nil, nil, constant.NewInternalError("billing temporarily unavailable", err)
		}
		preDeductAmount = frozen
		v.billingResult.PreDeductAmount = frozen
		// 成员/Key 额度检查只做这一次（带估算额）：额度是"控制线"计数器而非资源冻结，
		// 检查前后竞态语义相同。原先预扣前额外的 Check(0) 快速闸门对全量请求
		// 各多付一次 Redis 往返，只为让"额度已耗尽"的请求少走一步预扣+退款，得不偿失
		//（该场景已被上游 QPS 限流兜底），故移除。
		if err := billing.CheckApiKeyQuota(ctx, rc.ApiKeyID, estimated); err != nil {
			_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, frozen)
			return nil, nil, constant.NewQuotaError("API key quota exceeded", nil)
		}
		if err := billing.CheckMemberQuota(ctx, rc.TenantID, rc.UserID, estimated); err != nil {
			_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, frozen)
			return nil, nil, constant.NewQuotaError("member quota exceeded", nil)
		}
	}

	// 渠道调度与请求执行（新调度引擎：Route / Next / Report / Finish）
	// 重试语义由调度核心的 FSM 决定（三预算：原地/凭证轮换/failover），handler 只执行决策。
	channelErrors := make([]string, 0)
	// responses 有状态协议不匹配的失败次数：与 channelErrors 总数相等说明本次请求的全部失败
	// 均为协议约束（无其他渠道故障），无渠道出口应返回端点切换指引而非"模型不可用"
	statefulMismatchCount := 0

	trace := &common.ForwardingTrace{
		EntryPath:      path,
		EntryFormat:    string(relayModeToInboundFormat(v.relayMode)),
		RequestedModel: v.modelName,
	}

	// 重试循环的最后一次尝试信息（携带上方 trace）：全部渠道失败（调度器耗尽）时，
	// 用量日志据此补录最后失败渠道，转发链路挂入审计日志，见 handleChannelUnavailable
	last := &lastAttemptInfo{trace: trace}

	// 租户模型权限与渠道范围校验（原 GetChannelForModel 的第一步，不属于调度模块）
	modelEnabled, channelScope, err := provider.CheckTenantModelAccess(ctx, rc.TenantID, v.lookupModel)
	if err != nil {
		// 客户端已断开：权限查询被中断不是渠道/权限问题，静默退款退出，
		// 不记失败用量、不打无可用渠道告警（与下方 MaterializeSelection 的处理一致）
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			if billing != nil && preDeductAmount > 0 {
				_ = billing.SettleFailed(context.WithoutCancel(ctx), rc.TenantID, rc.RequestID, preDeductAmount)
			}
			return nil, v.billingResult, err
		}
		result := handleChannelUnavailable(ctx, billing, provider, rc, v, preDeductAmount, channelErrors, err, "", last)
		return result.usage, result.billingResult, result.err
	}
	if !modelEnabled {
		result := handleChannelUnavailable(ctx, billing, provider, rc, v, preDeductAmount, channelErrors, common.ErrTenantModelNotEnabled, "", last)
		return result.usage, result.billingResult, result.err
	}

	sig := v.sessionSignals
	sig.HeaderSessionID = headers.Get("X-Session-Id")
	co := dispatchadapter.Coordinator(ctx)
	// 图片生成/编辑端点注入规格能力需求（quality/n/sizes/分辨率/参考图）：
	// RequestMeta 已按端点形态提取（multipart 白名单含 n/size/quality、Gemini 档位归一），
	// CapsFromRequestMeta 为纯内存映射零开销；chat 等其他模式不注入（行为不变）。
	// 同步路径不设 NoSessionBinding（保持既有绑定语义）。
	var imageCaps *dispatch.RequestCapabilities
	switch constant.RelayMode(v.relayMode) {
	case constant.RelayModeImagesGenerations, constant.RelayModeImagesEdits:
		imageCaps = common.CapsFromRequestMeta(rc.RequestMeta)
	}
	sess := co.Route(ctx, dispatch.RequestProfile{
		RequestID: rc.RequestID,
		TenantID:  rc.TenantID,
		UserID:    rc.UserID,
		APIKeyID:  rc.ApiKeyID,
		Model:     v.lookupModel,
		Scope:     channelScope,
		Caps:      imageCaps,
		Replay:    co.Policy().Replay.ReplayabilityForMode(v.relayModeStr),
		Signals:   sig,
		Proto:     protoPreference(constant.RelayMode(v.relayMode)),
		Policy:    dispatchadapter.TenantRoutingPolicy(ctx, rc.TenantID),
	})
	// 兜底：任何未显式 Finish 的退出路径释放租约（Finish 幂等，成功路径的显式调用优先生效）
	defer sess.Finish(context.WithoutCancel(ctx), false, 0)

	for attempt := 0; ; attempt++ {
		d := sess.Next(ctx)
		if d == nil {
			// 客户端已断开：调度器内部的 Redis 操作（快照/租约/绑定）被 canceled ctx
			// 中断会返回空决策，这不是"无可用渠道"——静默退款退出，不记失败用量、
			// 不打无可用渠道告警、不污染渠道健康统计
			if ctxErr := ctx.Err(); ctxErr != nil {
				if billing != nil && preDeductAmount > 0 {
					_ = billing.SettleFailed(context.WithoutCancel(ctx), rc.TenantID, rc.RequestID, preDeductAmount)
				}
				return nil, v.billingResult, ctxErr
			}
			// 无可用渠道：附带调度器的排除原因摘要（各原因独立计数，仅列非零项）。
			// 例：熔断OPEN×1 / 容量租约满×1（并发超 softLimit） / 半开探测限流×1（恢复期每窗口仅 1 个探测）
			// 全部失败均为 responses 有状态协议不匹配时，属客户端可自救的协议约束而非运营故障，
			// 静默返回端点切换指引（与上方 Abort 路径同文案），不误导为"当前模型暂时不可用"，
			// 也不按全部渠道失败记 ERROR 告警/失败用量；事件仍由审计日志与调度监控计数覆盖
			if len(channelErrors) > 0 && statefulMismatchCount == len(channelErrors) {
				if billing != nil && preDeductAmount > 0 {
					_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount)
				}
				return nil, v.billingResult, constant.NewRequestError(
					constant.StatefulResponsesSwitchEndpointHint, nil)
			}
			// 纯能力不匹配（图片规格等硬过滤全部排除）：400 invalid_request_error +
			// unsupported_parameters，附模型能力并集提示（与异步任务路径同口径）；
			// 其余原因维持 503（详见设计方案 §6.2 保守判定规则）
			if diag := sess.NoChannelDiagnosis(); diag.IsOnlyCapabilityMismatch() {
				if billing != nil && preDeductAmount > 0 {
					_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount)
				}
				for dim, n := range diag.MismatchDims {
					for range n {
						monitor.TrackDispatchCapabilityNoMatch(v.lookupModel, string(dim))
					}
				}
				capErr := &common.CapabilityMismatchError{
					Model:     v.lookupModel,
					Supported: dispatch.FormatCapabilitiesUnion(dispatchadapter.ModelCapabilitiesUnion(v.lookupModel)),
				}
				relayErr := constant.NewRequestError(capErr.Error(), capErr)
				relayErr.ErrCode = common.ErrCodeUnsupportedParameters
				return nil, v.billingResult, relayErr
			}
			result := handleChannelUnavailable(ctx, billing, provider, rc, v, preDeductAmount, channelErrors, common.ErrChannelUnavailable, sess.NoChannelDiagnosis().Summary(), last)
			return result.usage, result.billingResult, result.err
		}
		appendSchedulerDecision(trace, d, attempt)

		selection, mErr := provider.MaterializeSelection(ctx, d.Channel.ID, d.KeyID, v.lookupModel)
		if mErr != nil {
			// 客户端已断开（context.Canceled / DeadlineExceeded）：Key 查询被中断不代表渠道有问题，
			// 静默退出，不记入 channelErrors，不触发渠道健康惩罚，退还预扣款项后返回
			if errors.Is(mErr, context.Canceled) || errors.Is(mErr, context.DeadlineExceeded) {
				if billing != nil && preDeductAmount > 0 {
					_ = billing.SettleFailed(context.WithoutCancel(ctx), rc.TenantID, rc.RequestID, preDeductAmount)
				}
				return nil, v.billingResult, mErr
			}
			// Key 解密失败 / 目录元数据缺失：按渠道级致命上报换渠道，不发起上游请求
			channelErrors = append(channelErrors, fmt.Sprintf("attempt=%d channel=%d materialize_error=[%v]", attempt, d.Channel.ID, mErr))
			if decision := reportMaterializeFailure(ctx, sess, mErr); decision == dispatch.DecisionAbort {
				result := handleChannelUnavailable(ctx, billing, provider, rc, v, preDeductAmount, channelErrors, common.ErrChannelUnavailable, "", last)
				return result.usage, result.billingResult, result.err
			}
			continue
		}
		selection.SelectionReason = string(d.Reason)
		selection.Weight = int(d.Channel.BaseWeight)
		selection.HealthScore = d.Breakdown.Health * 100
		// 记录最后一次成功物化的渠道选择，供全部失败出口定位「最后实际发出请求的渠道」
		last.selection = selection
		last.attempt = attempt

		// 阿里云百炼（DashScope）异步图片模型（wanx*、qwen-image-plus 等）上游为异步任务式
		// （提交拿 task_id → 轮询取图），其 image-synthesis 端点强制异步，无法经同步
		// /v1/images/generations 一次性返回图片。命中时直接引导客户端改用异步端点。
		// 判定收敛到 constant.IsAsyncImageModel（按 provider + 模型），qwen-image-2.x 等
		// 同步 multimodal 模型不在此列，会继续走下方同步转发。租户模型列表 async_image 标记同源。
		if v.relayMode == constant.RelayModeImagesGenerations &&
			constant.IsAsyncImageModel(constant.ProviderType(selection.ChannelType), selection.UpstreamModelName) {
			if billing != nil && preDeductAmount > 0 {
				_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount)
			}
			return nil, v.billingResult, constant.NewRequestError(
				"this image model uses asynchronous generation on Alibaba DashScope; submit via POST /v1/images/generations/async and poll for the result", nil)
		}

		// 渠道调试日志：首个开启调试且匹配目标过滤（租户/成员/密钥，AND 组合，0=不限）的尝试
		// 创建会话（捕获段1客户端请求 + 包装段4 writer，writer 保持到请求结束——中间失败尝试
		// 不向客户端写字节，累积字节即最终响应）；每轮尝试独立捕获器经 attemptCtx 传递给传输层。
		// 必须用独立变量 attemptCtx，不可重赋值 ctx：否则陈旧捕获器会泄漏进下一轮 sess.Next
		// 选中无调试渠道的请求。
		var dbgAttempt *common.DebugAttempt
		if selection.Settings.DebugLogEnabled &&
			selection.Settings.DebugTargetMatch(rc.TenantID, rc.UserID, rc.ApiKeyID) {
			if rc.Debug == nil {
				rc.Debug = common.NewDebugSession(rc.RequestID, rc.TenantID, rc.UserID, rc.ApiKeyID, path)
				rc.Debug.CaptureClientRequest(headers, body)
				dw := common.NewDebugClientWriter(rc.Writer)
				rc.Debug.SetClientWriter(dw)
				rc.Writer = dw
			}
			dbgAttempt = rc.Debug.BeginAttempt(selection, v.modelName, v.relayModeStr, v.isStream, attempt)
		}
		attemptCtx := ctx
		if dbgAttempt != nil {
			attemptCtx = common.WithDebugAttempt(ctx, dbgAttempt.Capture)
		}

		info := buildRelayInfo(attemptCtx, rc, v, selection, path, headers, body, attempt)
		dbgAttempt.CaptureProtocol(info)

		if tr := monitor.GetTrackedRequest(rc.RequestID); tr != nil {
			tr.ChannelID = selection.ChannelID
			tr.ChannelName = selection.ChannelName
		}

		adaptor := channel.GetAdaptor(selection.ChannelType)
		if adaptor == nil {
			g.Log().Errorf(ctx, "[RelayHandler] No adaptor found for channelType: %d", selection.ChannelType)
			if billing != nil && preDeductAmount > 0 {
				_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount)
			}
			dbgAttempt.MarkFinal(fmt.Errorf("unsupported channel type: %d", selection.ChannelType))
			return nil, v.billingResult, fmt.Errorf("unsupported channel type: %d", selection.ChannelType)
		}
		adaptor.Init(info)

		hop := buildTraceHop(attempt, selection, adaptor, info)

		if info.ClientFormat == "" {
			info.ClientFormat = info.InboundFormat
		}

		// 转换请求（直连模式跳过协议转换和参数改写）
		convertedBody, err := convertRequestBody(ctx, info, body, adaptor)
		if err != nil {
			// responses 有状态请求（previous_response_id）落在 chat-only 渠道：协议能力不匹配
			// 而非请求错误，换渠道可能命中 Responses 原生渠道——按渠道级致命上报驱动 failover，
			// 而非直接返回（直接返回会让有能力渠道存在时也失败）
			if errors.Is(err, constant.ErrStatefulResponsesUnsupported) {
				statefulMismatchCount++
				channelErrors = append(channelErrors, fmt.Sprintf("attempt=%d channel=%d(%s) model=%s convert_error=[%v]",
					attempt, selection.ChannelID, selection.ChannelName, v.modelName, err))
				if reportProtocolMismatch(ctx, sess, err) == dispatch.DecisionAbort {
					if billing != nil && preDeductAmount > 0 {
						_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount)
					}
					dbgAttempt.MarkFinal(err)
					return nil, v.billingResult, constant.NewRequestError(
						constant.StatefulResponsesSwitchEndpointHint, nil)
				}
				dbgAttempt.Submit(err)
				continue
			}
			if billing != nil && preDeductAmount > 0 {
				_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount)
			}
			dbgAttempt.MarkFinal(err)
			return nil, v.billingResult, err
		}

		// 容量租约已由调度器在 Next 内获取；长流式请求由续期器保活
		leaseRefresh := startDispatchLeaseRefresher(d.Channel.ID, rc.RequestID)

		upstreamCtx := context.WithoutCancel(attemptCtx)

		// 发送请求到上游
		resp, err := adaptor.DoRequest(upstreamCtx, info, convertedBody)
		if err != nil {
			leaseRefresh.Stop()
			// 送达状态标注：连接拒绝/DNS/TLS 建连失败 = 确定未送达；
			// 写出后 EOF/RST/读超时 = 可能已送达。ReplayUnsafe+MaybeSent 由 FSM 硬规则终止。
			delivery := deliveryStateOfRequestErr(err)
			// 结算/上报 ctx 此刻新建：上游挂死可耗时数分钟，请求开始时起算的预算早已耗尽
			settleCtx, settleCancel := newSettleContext(ctx)
			defer settleCancel()
			decision, backoff := sess.Report(settleCtx, dispatchStatusCode(err), err, delivery, info.LatencyMs(), 0)
			trackRetryDecision(dispatchStatusCode(err), err, delivery, decision)

			failReason := fmt.Sprintf("attempt=%d channel=%d(%s) model=%s upstreamModel=%s error=[%v] latency=%.0fms decision=%s",
				attempt, selection.ChannelID, selection.ChannelName, v.modelName, selection.UpstreamModelName, err, info.LatencyMs(), decision)
			channelErrors = append(channelErrors, failReason)
			g.Log().Warningf(ctx, "[RelayHandler] Upstream request failed: %s", failReason)

			if decision != dispatch.DecisionAbort {
				recordChannelError(rc, selection, v.modelName, attempt, false, err, info.LatencyMs())
				appendHop(trace, hop, false, err.Error(), info.LatencyMs())
				settleCancel()
				sleepBackoff(ctx, backoff)
				dbgAttempt.Submit(err)
				continue
			}

			if billing != nil && preDeductAmount > 0 {
				// 退款失败意味着预扣冻结需等 2h TTL 清扫才释放，留痕供对账
				if rErr := billing.SettleFailed(settleCtx, rc.TenantID, rc.RequestID, preDeductAmount); rErr != nil {
					g.Log().Errorf(settleCtx, "[RelayHandler] Refund pre-deduct failed after upstream request failure (needs reconciliation): request=%s tenant=%d err=%v",
						rc.RequestID, rc.TenantID, rErr)
				}
			}
			recordFailedUsage(provider, rc, selection, attempt, v.modelName, v.relayMode, v.isStream, err, info.StreamStatus, info.UpstreamRequestID, v.reasoningEffort)
			recordChannelError(rc, selection, v.modelName, attempt, true, err, info.LatencyMs())
			finalizeTrace(trace, rc, hop, false, attempt, selection, err.Error(), info.LatencyMs())
			dbgAttempt.MarkFinal(err)
			return nil, v.billingResult, helper.RemapStatusCode(constant.NewUpstreamError(502, "请求处理失败", err), info.ChannelMeta.Settings.StatusCodeMapping)
		}

		if !v.isStream {
			info.SetFirstResponseTime()
		}

		// 捕获上游请求 ID（所有对话类渠道适配器的响应统一经过此处）：
		// 流式/非流式响应头在首帧/响应体之前就已就位。存入 info 使失败路径
		// （DoResponse 出错、流中断）的用量记录同样携带，排障错误请求往往更有价值；
		// 重试时每次尝试覆盖，终值 = 最后一次尝试。
		info.UpstreamRequestID = helper.ExtractUpstreamRequestID(resp.Header)

		// 处理上游响应
		usage, err := adaptor.DoResponse(ctx, resp, info, rc.Writer)
		leaseRefresh.Stop()
		if err != nil {
			err = helper.RemapStatusCode(err, info.ChannelMeta.Settings.StatusCodeMapping)

			if info.StreamStatus != nil && info.StreamStatus.IsPartialStreamEnd() {
				g.Log().Warningf(ctx, "[RelayHandler] Stream interrupted: request=%s tenant=%d channel=%d(%s) adaptor=%s model=%s attempt=%d reason=%s ctx_err=%v usage=%v pre_deduct=%.6f",
					rc.RequestID, rc.TenantID, selection.ChannelID, selection.ChannelName, adaptor.GetChannelName(), v.modelName,
					attempt, info.StreamStatus.Summary(), ctx.Err(), usage, preDeductAmount)
				// 客户端已收到部分流：不可重试（响应已污染），上报健康后按流中断结算
				// 结算 ctx 此刻新建：流式转发全程可能远超 30s，且请求 ctx 已随客户端断开而取消
				settleCtx, settleCancel := newSettleContext(ctx)
				defer settleCancel()
				_, _ = sess.Report(settleCtx, dispatchStatusCode(err), err, dispatch.DeliveryResponseStarted, info.LatencyMs(), 0)
				streamUsage := usage
				if streamUsage == nil {
					streamUsage = &common.Usage{}
				}
				var interruptSettle *common.SettlementResult
				// 守卫不依赖冻结额（信任旁路放行的请求冻结额为 0 但须按已消费部分结算）
				if billing != nil {
					settleResult, err := billing.SettleStreamInterrupted(settleCtx, rc.TenantID, rc.UserID, rc.ApiKeyID, selection.ChannelID,
						v.modelName, rc.RequestID, v.relayModeStr, streamUsage, preDeductAmount, rc.ProjectID, info.ImageCount, info.StartTime, headers, body)
					if err != nil {
						g.Log().Warningf(settleCtx, "[RelayHandler] Stream interrupted settlement failed: tenant=%d project=%d request=%s err=%v",
							rc.TenantID, rc.ProjectID, rc.RequestID, err)
					} else if rc.ProjectID > 0 {
						if err := tenantlogic.CheckProjectBudget(settleCtx, rc.TenantID, rc.ProjectID); err != nil {
							g.Log().Warningf(settleCtx, "[RelayHandler] Check project budget failed: tenant=%d project=%d request=%s err=%v",
								rc.TenantID, rc.ProjectID, rc.RequestID, err)
						}
					}
					if settleResult != nil && settleResult.ActualCost > 0 && !settleResult.DuplicateSkip {
						billing.IncrMemberQuotaUsed(settleCtx, rc.TenantID, rc.UserID, settleResult.ActualCost)
						billing.IncrApiKeyQuotaUsed(settleCtx, rc.ApiKeyID, settleResult.ActualCost)
					}
					interruptSettle = settleResult
				}
				recordFailedUsageWithTokens(provider, rc, selection, attempt, v.modelName, v.relayMode, v.isStream, err, streamUsage, interruptSettle, info.StreamStatus, info.UpstreamRequestID, v.reasoningEffort)
				// 客户端断开的哨兵错误补充形态标注（首字节前/流中途）再落转发追踪与调试日志：
				// 哨兵原文无归因价值，历史上多次误导排障方向（首字节前断开多源于客户端自身超时/取消）
				errText := info.AnnotateClientGoneText(err)
				finalizeTrace(trace, rc, hop, false, attempt, selection, errText, info.LatencyMs())
				dbgAttempt.MarkFinal(errors.New(errText))
				return usage, v.billingResult, err
			}

			// 送达状态判定：
			// 1. adaptor 显式标记 ResponseWritten → 已写出，必须终止；
			// 2. 流式请求且流已实际开始（StreamStatus 已有结束原因）→ 已写出 SSE 数据，必须终止；
			// 3. 流式请求但流尚未开始（上游在 SSE 头之前返回错误，StreamStatus 无结束原因）
			//    → 未向客户端写出任何字节，允许换渠道重试；
			// 4. 非流式请求 → 已收到完整错误响应，可按分类决定原地重试/换渠道。
			delivery := dispatch.DeliveryResponseReceived
			if constant.IsResponseWritten(err) {
				delivery = dispatch.DeliveryResponseStarted
			} else if v.isStream && (info.StreamStatus == nil || info.StreamStatus.GetEndReason() != "") {
				// StreamStatus 为 nil：保守兜底，按旧行为终止（遗留流式处理器可能未初始化 StreamStatus）
				// GetEndReason() != ""：流已开始传输后出错，字节已提交给客户端，必须终止
				delivery = dispatch.DeliveryResponseStarted
			}
			// 结算/上报 ctx 此刻新建：DoResponse（含长流式转发）可能已消耗任意时长
			settleCtx, settleCancel := newSettleContext(ctx)
			defer settleCancel()
			decision, backoff := sess.Report(settleCtx, dispatchStatusCode(err), err, delivery, info.LatencyMs(), retryAfterOf(err))
			trackRetryDecision(dispatchStatusCode(err), err, delivery, decision)

			if decision != dispatch.DecisionAbort {
				g.Log().Warningf(ctx, "[RelayHandler] DoResponse failed (will retry): adaptor=%s, inboundFormat=%s, channel=%d(%s) model=%s attempt=%d error=%v latency=%.0fms decision=%s",
					adaptor.GetChannelName(), info.InboundFormat, selection.ChannelID, selection.ChannelName, v.modelName, attempt, err, info.LatencyMs(), decision)
			} else {
				// 上游响应错误属于预期内的运营事件（4xx/5xx/超时等），非代码 bug：
				// 用 Warningf 避免触发 glog 默认对 ERROR+ 级别自动打印调用栈（StStatus=1），
				// 堆栈只会复述对所有请求都一样的中间件链，污染日志且无诊断价值。
				g.Log().Warningf(ctx, "[RelayHandler] DoResponse failed (abort): adaptor=%s, inboundFormat=%s, channel=%d(%s) model=%s attempt=%d error=%v latency=%.0fms decision=%s",
					adaptor.GetChannelName(), info.InboundFormat, selection.ChannelID, selection.ChannelName, v.modelName, attempt, err, info.LatencyMs(), decision)
			}
			channelErrors = append(channelErrors, fmt.Sprintf("attempt=%d channel=%d(%s) model=%s doResponse_error=[%v] latency=%.0fms",
				attempt, selection.ChannelID, selection.ChannelName, v.modelName, err, info.LatencyMs()))

			if decision != dispatch.DecisionAbort {
				recordChannelError(rc, selection, v.modelName, attempt, false, err, info.LatencyMs())
				appendHop(trace, hop, false, err.Error(), info.LatencyMs())
				settleCancel()
				sleepBackoff(ctx, backoff)
				dbgAttempt.Submit(err)
				continue
			}

			if billing != nil && preDeductAmount > 0 {
				// 退款失败意味着预扣冻结需等 2h TTL 清扫才释放，留痕供对账
				if rErr := billing.SettleFailed(settleCtx, rc.TenantID, rc.RequestID, preDeductAmount); rErr != nil {
					g.Log().Errorf(settleCtx, "[RelayHandler] Refund pre-deduct failed after response failure (needs reconciliation): request=%s tenant=%d err=%v",
						rc.RequestID, rc.TenantID, rErr)
				}
			}
			recordFailedUsage(provider, rc, selection, attempt, v.modelName, v.relayMode, v.isStream, err, info.StreamStatus, info.UpstreamRequestID, v.reasoningEffort)
			recordChannelError(rc, selection, v.modelName, attempt, true, err, info.LatencyMs())
			finalizeTrace(trace, rc, hop, false, attempt, selection, err.Error(), info.LatencyMs())
			dbgAttempt.MarkFinal(err)
			return nil, v.billingResult, err
		}

		// 成功路径：绑定续期 + 健康上报由 Finish 完成
		dbgAttempt.MarkFinal(nil)
		finishCtx, finishCancel := newSettleContext(ctx)
		defer finishCancel()
		sess.Finish(finishCtx, true, info.LatencyMs())
		appendHop(trace, hop, true, "", info.LatencyMs())
		trace.TotalAttempts = attempt + 1
		trace.UpstreamModel = selection.UpstreamModelName
		trace.ModelMapped = selection.IsModelMapped
		rc.ForwardingTrace = trace

		result := settleSuccessfulRequest(rc, v, usage, info, selection, preDeductAmount, provider, billing, headers, path)
		return usage, result, nil
	}
}

// buildRelayInfo 从渠道选择结果构建 RelayInfo
// attempt 为当前重试轮次（0=首次），写入 RetryIndex 供 ParamOverride「是否重试」规则与 bil_usage_logs.retry_index 使用（C3）。
func buildRelayInfo(ctx context.Context, rc *RelayContext, v *relayValidation, selection *common.ChannelSelection, path string, headers http.Header, body []byte, attempt int) *common.RelayInfo {
	info := &common.RelayInfo{
		Context:         ctx,
		TenantID:        rc.TenantID,
		UserID:          rc.UserID,
		ApiKeyID:        rc.ApiKeyID,
		ProjectID:       rc.ProjectID,
		RequestID:       rc.RequestID,
		RetryIndex:      attempt,
		RelayMode:       int(v.relayMode),
		IsStream:        v.isStream,
		ImageCount:      v.imageCount,
		OriginModelName: v.modelName,
		BaseModelName:   v.lookupModel,
		RequestURLPath:  path,
		RequestHeaders:  headers,
		RequestBody:     body,
		StartTime:       time.Now(),
		StreamStatus:    common.NewStreamStatus(),
		InboundFormat:   relayModeToInboundFormat(v.relayMode),
		ChannelMeta: &common.ChannelMeta{
			ChannelID:         selection.ChannelID,
			ChannelType:       selection.ChannelType,
			ChannelName:       selection.ChannelName,
			BaseURL:           selection.BaseURL,
			ApiKey:            selection.ApiKey,
			UpstreamModelName: selection.UpstreamModelName,
			IsModelMapped:     selection.IsModelMapped,
			Settings:          selection.Settings,

			SupportsResponses: selection.SupportsResponses,
			ChatViaResponses:  selection.ChatViaResponses,
		},
	}
	// responses-only 上游桥接：chat 入站经 /v1/responses 发送（chat→Responses 请求转换 +
	// Responses→chat 响应转换）。仅对 OpenAI chat 入站生效；claude/gemini 入站需
	// Responses→原生格式链式转换，暂不支持（此类渠道上会 404，运营应避免混用）。
	if selection.ChatViaResponses && v.relayMode == constant.RelayModeChatCompletions {
		info.UseResponsesAPI = true
	}
	// 流中断结算时上游 usage 常缺失，记录请求侧输入估算值（与预扣同源）供输入计费兜底
	info.SetEstimatePromptTokens(v.estimatedTokens)
	return info
}

// convertRequestBody 根据是否直连模式转换请求体
func convertRequestBody(ctx context.Context, info *common.RelayInfo, body []byte, adaptor common.Adaptor) (io.Reader, error) {
	if canPassThrough(info) {
		if info.InboundFormat == constant.RelayFormatGemini {
			body = helper.StripStreamField(body)
		}
		return bytes.NewReader(body), nil
	}

	// relaykit 转换器路径（唯一路径，hard-fail）：方向命中后解析/转换失败直接拒绝请求；
	// 未命中方向（同格式直连、非文本模式等）走 adaptor 的原生后处理路径。
	var convertedBody io.Reader
	relaykitBody, handled, relaykitErr := tryConvertRequestViaRelaykit(ctx, info, body)
	switch {
	case handled && relaykitErr != nil:
		if !errors.Is(relaykitErr, constant.ErrStatefulResponsesUnsupported) {
			g.Log().Errorf(ctx, "[RelayHandler] relaykit ConvertRequest failed: inboundFormat=%s, error=%v",
				info.InboundFormat, relaykitErr)
		}
		return nil, relaykitErr
	case handled:
		convertedBody = relaykitBody
		// 供应商私有后处理：矩阵按格式裁决、与供应商无关，命中后 adaptor.ConvertRequest
		// 不再被调用，其中的私有请求适配（zhipu GLM 参数兼容、ali DashScope 参数裁剪）
		// 会随之丢失。此处按可选接口接回，仅 relaykit 路径调用。
		if pp, ok := adaptor.(common.RequestPostProcessor); ok {
			relaykitBytes, err := io.ReadAll(convertedBody)
			if err != nil {
				return nil, fmt.Errorf("read relaykit converted body: %w", err)
			}
			processed, err := pp.PostProcessConvertedRequest(ctx, info, relaykitBytes)
			if err != nil {
				g.Log().Errorf(ctx, "[RelayHandler] provider request post-process failed: adaptor=%s, inboundFormat=%s, error=%v",
					adaptor.GetChannelName(), info.InboundFormat, err)
				return nil, err
			}
			convertedBody = bytes.NewReader(processed)
		}
	default:
		legacyBody, err := adaptor.ConvertRequest(ctx, info, body)
		if err != nil {
			// responses 有状态协议不匹配为预期内错误（上层按哨兵驱动换渠道并向客户端返回
			// 端点切换指引），不打 ERRO 噪音；其余转换失败仍按内部错误记录
			if !errors.Is(err, constant.ErrStatefulResponsesUnsupported) {
				g.Log().Errorf(ctx, "[RelayHandler] ConvertRequest failed: adaptor=%s, inboundFormat=%s, error=%v",
					adaptor.GetChannelName(), info.InboundFormat, err)
			}
			return nil, err
		}
		convertedBody = legacyBody
	}

	// 注入渠道系统提示词
	if info.ChannelMeta.Settings.SystemPrompt != "" {
		bodyBytes, _ := io.ReadAll(convertedBody)
		bodyBytes = helper.InjectSystemPrompt(bodyBytes, info)
		convertedBody = bytes.NewReader(bodyBytes)
	}

	// 应用请求体改写（ParamOverride）
	if info.ChannelMeta.Settings.ParamOverride != nil {
		bodyBytes, err := io.ReadAll(convertedBody)
		if err != nil {
			g.Log().Errorf(ctx, "[RelayHandler] Read converted body for param override failed: %v", err)
			return nil, err
		}
		bodyBytes, err = override.ApplyParamOverride(bodyBytes, info)
		if err != nil {
			if retErr, ok := override.AsReturnError(err); ok {
				return nil, constant.NewUpstreamError(retErr.StatusCode, retErr.Message, retErr)
			}
			return nil, err
		}
		convertedBody = bytes.NewReader(bodyBytes)
	}

	// 字段清理
	sanitized, _ := io.ReadAll(convertedBody)
	sanitizeSettings := info.ChannelMeta.Settings
	// speech 的 speed 是 TTS 语速参数（0.25~4.0），与 SanitizeFields 默认移除的
	// Claude 推理速度模式同名参数含义不同：按模式放行，避免语速控制被误删
	if constant.RelayMode(info.RelayMode) == constant.RelayModeAudioSpeech {
		sanitizeSettings.AllowSpeed = true
	}
	sanitized = helper.SanitizeFields(sanitized, sanitizeSettings)
	return bytes.NewReader(sanitized), nil
}

// lastAttemptInfo 重试循环的最后一次尝试信息。
// 全部渠道失败（调度器耗尽 / 物化失败终止）时：用量日志据此补录最后失败渠道——
// 此前该出口固定传 nil，多渠道连环失败的 error 记录渠道字段全空，管理员无从定位
// 报错渠道；trace 则挂入 rc.ForwardingTrace，让审计日志保留每跳渠道与错误的完整链路。
type lastAttemptInfo struct {
	trace     *common.ForwardingTrace  // 本请求累积的转发链路（调度决策 + 每跳结果）
	selection *common.ChannelSelection // 最后一次成功物化的渠道选择（nil=从未物化成功）
	attempt   int                      // selection 对应的重试轮次（0=首次）
}

// channelUnavailableResult 渠道不可用时的返回值
type channelUnavailableResult struct {
	usage         *common.Usage
	billingResult *BillingResult
	err           error
}

// handleChannelUnavailable 处理渠道选择失败：退还预扣、记录错误
func handleChannelUnavailable(
	ctx context.Context,
	billing common.BillingProvider,
	provider common.DataProvider,
	rc *RelayContext,
	v *relayValidation,
	preDeductAmount float64,
	channelErrors []string,
	err error,
	noChannelDiag string, // 调度器无可用渠道时的排除原因摘要（NoChannelDiag.Summary()），无诊断信息传 ""
	last *lastAttemptInfo, // 重试循环最后一次尝试信息：全部失败分支补录最后失败渠道与转发链路
) *channelUnavailableResult {
	if err != common.ErrChannelUnavailable {
		if billing != nil && preDeductAmount > 0 {
			_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount)
		}
		return &channelUnavailableResult{nil, v.billingResult, err}
	}

	diagSuffix := ""
	if noChannelDiag != "" {
		diagSuffix = " 原因: " + noChannelDiag
	}

	if len(channelErrors) > 0 {
		if billing != nil && preDeductAmount > 0 {
			_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount)
		}
		// 全部渠道失败是真实运营告警，保留 ERROR 级别；但调用栈固定无意义，禁用堆栈打印
		g.Log().Stack(false).Errorf(ctx, "[RelayHandler] All %d channels failed for model=%s tenant=%d user=%d request=%s.%s Failure details: %s",
			len(channelErrors), v.modelName, rc.TenantID, rc.UserID, rc.RequestID, diagSuffix, strings.Join(channelErrors, "\n"))
		// 补挂转发链路（每跳渠道与错误已在重试循环中累积）：此前该出口不调 finalizeTrace，
		// rc.ForwardingTrace 恒为空，审计日志看不到各渠道尝试详情。每轮失败尝试各追加
		// 一条 channelErrors，即尝试总数
		last.trace.TotalAttempts = len(channelErrors)
		if last.selection != nil {
			last.trace.UpstreamModel = last.selection.UpstreamModelName
			last.trace.ModelMapped = last.selection.IsModelMapped
		}
		rc.ForwardingTrace = last.trace
		// 用户侧只返回通用错误，不暴露渠道数量和详情
		allFailedErr := constant.NewChannelError(
			"当前模型暂时不可用",
			constant.ErrAllChannelsFailed,
		)
		// 用量日志补录最后一次实际发出请求的渠道（多渠道连环失败不再渠道留空）；
		// error_message 对租户可见，保持通用文案不拼渠道详情，完整明细看审计转发链路
		recordFailedUsage(provider, rc, last.selection, last.attempt, v.modelName, v.relayMode, v.isStream, allFailedErr, nil, "", v.reasoningEffort)
		return &channelUnavailableResult{nil, v.billingResult, allFailedErr}
	}

	if billing != nil && preDeductAmount > 0 {
		_ = billing.SettleFailed(ctx, rc.TenantID, rc.RequestID, preDeductAmount)
	}
	// 无可用渠道属于正常业务条件（模型未配渠道/容量满/熔断中等），降级为 Warning 并禁用堆栈打印；
	// 具体原因由调度器的排除明细摘要给出（熔断OPEN/半开探测限流/容量租约满/凭证冷却/目录为空）
	g.Log().Stack(false).Warningf(ctx, "[RelayHandler] 无可用渠道: model=%s tenant=%d user=%d request=%s%s",
		v.modelName, rc.TenantID, rc.UserID, rc.RequestID, diagSuffix)
	// 用户侧返回通用错误，不暴露 "channel" 字眼
	noChErr := constant.NewChannelError("当前模型暂时不可用", err)
	// 无可用渠道时请求未转发到任何上游（与 QPS 限流、权限/额度拒绝等前置拦截同理），
	// 不记用量日志，避免零消耗的 error 记录污染请求日志；运营侧的“被拒请求量”已由
	// 上方 Warning 日志、调度器排除明细指标、chn_error_events 覆盖。
	return &channelUnavailableResult{nil, v.billingResult, noChErr}
}

// buildTraceHop 构建转发追踪的单跳记录
func buildTraceHop(attempt int, selection *common.ChannelSelection, adaptor common.Adaptor, info *common.RelayInfo) common.ForwardingHop {
	var upstreamURL string
	if u, err := adaptor.GetRequestURL(info); err == nil {
		upstreamURL = u
	}
	return common.ForwardingHop{
		Attempt:         attempt,
		ChannelID:       selection.ChannelID,
		ChannelName:     selection.ChannelName,
		ChannelType:     selection.ChannelType,
		Provider:        constant.ProviderType(selection.ChannelType).String(),
		BaseURL:         selection.BaseURL,
		UpstreamURL:     upstreamURL,
		UpstreamModel:   selection.UpstreamModelName,
		ModelMapped:     selection.IsModelMapped,
		SelectionReason: selection.SelectionReason,
		Priority:        selection.Priority,
		Weight:          selection.Weight,
		HealthScore:     selection.HealthScore,
	}
}

// appendHop 追加一条 hop 到 trace
func appendHop(trace *common.ForwardingTrace, hop common.ForwardingHop, success bool, errMsg string, latencyMs float64) {
	hop.Success = success
	hop.Error = errMsg
	hop.LatencyMs = latencyMs
	trace.Hops = append(trace.Hops, hop)
}

// finalizeTrace 设置 trace 的最终状态并写入 rc
func finalizeTrace(trace *common.ForwardingTrace, rc *RelayContext, hop common.ForwardingHop, success bool, attempt int, selection *common.ChannelSelection, errMsg string, latencyMs float64) {
	hop.Success = success
	hop.Error = errMsg
	hop.LatencyMs = latencyMs
	trace.Hops = append(trace.Hops, hop)
	trace.TotalAttempts = attempt + 1
	trace.UpstreamModel = selection.UpstreamModelName
	trace.ModelMapped = selection.IsModelMapped
	rc.ForwardingTrace = trace
}

// RelayErrorWithRateLimit 带 429 限流信息的错误
type RelayErrorWithRateLimit struct {
	StatusCode int
	Message    string
	LimitLevel string
	Remaining  int
	ResetAt    int64
}

func (e *RelayErrorWithRateLimit) Error() string {
	return e.Message
}

// applyStreamEndDiag 把流式结束原因落进失败用量记录，替代无归因价值的哨兵文案。
// stream_end_reason 区分 client_gone / handler_stop / scanner_err / timeout / ping_fail / eof，
// error_message 保留真实底层错误（ctx 取消原因、写客户端失败的 TCP 错误等）；
// 哨兵错误（ErrStreamInterrupted）或状态里已带底层错误时直接用摘要，其余追加在原始错误后。
// error_message 对租户端可见，全部经 RedactMessage/SafeUpstreamErrorMessage 脱敏：
// 摘要中的本地连接地址抹 IP，外层错误按传输层归一化，禁止上游域名/URL/IP 落入用量日志。
func applyStreamEndDiag(record *common.UsageRecord, streamStatus *common.StreamStatus, err error) {
	if streamStatus == nil {
		return
	}
	reason := streamStatus.GetEndReason()
	if reason == "" {
		return
	}
	record.StreamEndReason = string(reason)
	summary := helper.RedactMessage(streamStatus.Summary())
	if err == nil || errors.Is(err, common.ErrStreamInterrupted) || streamStatus.Error() != nil {
		record.ErrorMessage = summary
		return
	}
	record.ErrorMessage = helper.SafeUpstreamErrorMessage(err) + " [stream: " + summary + "]"
}

// recordFailedUsage 记录失败用量。
// selection 非 nil 时记录具体失败渠道（ID/名称/类型/上游模型），便于在用量日志定位失败渠道；
// 全部渠道失败时为最后一次实际发出上游请求的渠道（从未发出过则 nil，渠道字段留空）。
// attempt 为该次尝试的重试轮次（0=首次），落 retry_index，与成功路径口径一致。
// streamStatus 非 nil 且已有结束原因时，同步落 stream_end_reason 并修正 error_message。
func recordFailedUsage(provider common.DataProvider, rc *RelayContext, selection *common.ChannelSelection, attempt int, modelName string, relayMode constant.RelayMode, isStream bool, err error, streamStatus *common.StreamStatus, upstreamRequestID string, reasoningEffort string) {
	record := &common.UsageRecord{
		TenantID:       rc.TenantID,
		UserID:         rc.UserID,
		ApiKeyID:       rc.ApiKeyID,
		ProjectID:      rc.ProjectID,
		ModelName:      modelName,
		RequestedModel: modelName,
		RelayMode:      int(relayMode),
		IsStream:       isStream,
		Success:        false,
		RequestID:      rc.RequestID,
		RetryIndex:     attempt,
		Status:         "error",
		// 租户端用量日志可见 error_message，须经脱敏（上游域名/URL/IP 禁止落库）；
		// 完整原始错误保留在应用日志与审计 ForwardingTrace（仅管理员可见）
		ErrorMessage:    helper.SafeUpstreamErrorMessage(err),
		ReasoningEffort: reasoningEffort,
		RequestMeta:     rc.RequestMeta,
	}
	applyStreamEndDiag(record, streamStatus, err)
	record.UpstreamRequestID = upstreamRequestID
	if selection != nil {
		record.ChannelID = selection.ChannelID
		record.ChannelName = selection.ChannelName
		record.ChannelType = selection.ChannelType
		record.UpstreamModel = selection.UpstreamModelName
	}
	provider.RecordUsage(context.Background(), record)
}

// recordFailedUsageWithTokens 记录失败用量（含 token 明细，用于流中断等已有部分 usage 的场景）。
// 与 recordFailedUsage 的区别：此函数会填充 token 字段，避免报表中流中断记录的 token 全为 0。
// attempt 为失败尝试的重试轮次（0=首次），落 retry_index。
func recordFailedUsageWithTokens(provider common.DataProvider, rc *RelayContext, selection *common.ChannelSelection, attempt int, modelName string, relayMode constant.RelayMode, isStream bool, err error, usage *common.Usage, settleResult *common.SettlementResult, streamStatus *common.StreamStatus, upstreamRequestID string, reasoningEffort string) {
	record := &common.UsageRecord{
		TenantID:       rc.TenantID,
		UserID:         rc.UserID,
		ApiKeyID:       rc.ApiKeyID,
		ProjectID:      rc.ProjectID,
		ModelName:      modelName,
		RequestedModel: modelName,
		RelayMode:      int(relayMode),
		IsStream:       isStream,
		Success:        false,
		RequestID:      rc.RequestID,
		RetryIndex:     attempt,
		Status:         "error",
		// 租户端用量日志可见 error_message，须经脱敏（上游域名/URL/IP 禁止落库）；
		// 完整原始错误保留在应用日志与审计 ForwardingTrace（仅管理员可见）
		ErrorMessage:    helper.SafeUpstreamErrorMessage(err),
		ReasoningEffort: reasoningEffort,
		RequestMeta:     rc.RequestMeta,
	}
	applyStreamEndDiag(record, streamStatus, err)
	record.UpstreamRequestID = upstreamRequestID
	if selection != nil {
		record.ChannelID = selection.ChannelID
		record.ChannelName = selection.ChannelName
		record.ChannelType = selection.ChannelType
		record.UpstreamModel = selection.UpstreamModelName
	}
	if usage != nil {
		// 流中断等场景已有部分 usage：token 标量列与 usage 文档同源双写
		// （口径与成功主路径一致，过渡期两套数据不漂移）；快照是终帧原生数值，
		// 中断估算只改归一层（Dialect 已标 Estimated）
		fillUsageTokenColumns(record, usage)
		record.UsageDetail = common.BuildUsageDetailDoc(usage)
	}
	// 流中断结算成功时补充费用字段：中断已按已传输部分实际扣费，用量记录须与账本一致，
	// 否则后台看到的中断请求永远是 0 费用（结算与用量记录是两条独立写入链路）
	if settleResult != nil {
		record.TotalCost = settleResult.BaseCost
		record.ActualCost = settleResult.ActualCost
		record.PreDeductAmount = settleResult.PreDeductAmount
		record.RefundAmount = settleResult.RefundAmount
		record.SupplementAmount = settleResult.SupplementAmount
		record.BillingMode = settleResult.BillingMode
		record.BillingSource = settleResult.BillingSource
	}
	provider.RecordUsage(context.Background(), record)
}

// recordChannelError 记录渠道错误事件到 chn_error_events（异步，不阻塞请求）
func recordChannelError(rc *RelayContext, selection *common.ChannelSelection, modelName string, attempt int, isFinal bool, err error, latencyMs float64) {
	if commonlogic.DefaultChannelErrorWriter == nil {
		return
	}

	errMsg := err.Error()
	if len(errMsg) > 500 {
		errMsg = errMsg[:500]
	}

	statusCode := 0
	errType := "unknown"
	var relayErr *constant.RelayError
	if errors.As(err, &relayErr) {
		statusCode = relayErr.StatusCode
		errType = relayErr.Type
	}

	event := map[string]any{
		"channel_id":     selection.ChannelID,
		"channel_name":   selection.ChannelName,
		"channel_type":   selection.ChannelType,
		"provider":       constant.ProviderType(selection.ChannelType).String(),
		"model_name":     modelName,
		"request_id":     rc.RequestID,
		"tenant_id":      rc.TenantID,
		"error_category": constant.ClassifyError(err),
		"status_code":    statusCode,
		"error_type":     errType,
		"error_message":  errMsg,
		"is_retryable":   constant.IsRetryable(err),
		"attempt":        attempt,
		"is_final":       isFinal,
		"latency_ms":     latencyMs,
	}
	if selection.UpstreamModelName != "" {
		event["upstream_model"] = selection.UpstreamModelName
	}
	commonlogic.DefaultChannelErrorWriter.Submit(event)
}

// inlineMediaTokenCost 单个内联媒体（base64 图片/音频）在预扣估算中的固定 token 成本。
// 视觉输入的真实 token 数与分辨率/切片策略强相关（OpenAI 1024px 约 765~1105，Gemini 约 258），
// 这里取保守上界即可——预扣只是闸门，最终以上游 usage 结算，多退少补。
const inlineMediaTokenCost = 1500

// applyMissingUsageFallback 上游未返回 usage 时的计费兜底，返回是否生效。
//
// 部分 OpenAI 兼容网关的 embeddings/rerank 响应不带 usage 字段，按 0 token 结算
// （预扣全额退还）会造成漏计费。这两个模式的成本几乎全部在输入侧，回退到请求侧
// 估算（与预扣同源的 estimateInputTokens）比按 0 结算更接近真实成本；上游正常
// 返回 usage 时本函数不改变任何数值。
// chat 族不启用：流式已注入 stream_options 保证 usage，异常 0 usage 场景交由
// 对账处理，避免粗估口径影响主路径计费。
func applyMissingUsageFallback(usage *common.Usage, v *relayValidation) bool {
	if usage == nil || v == nil || v.estimatedTokens <= 0 {
		return false
	}
	switch v.relayMode {
	case constant.RelayModeEmbeddings, constant.RelayModeRerank:
	default:
		return false
	}
	if usage.TotalInputTokens() > 0 || usage.CompletionTokens > 0 || usage.TotalTokens > 0 {
		return false
	}
	usage.PromptTokens = v.estimatedTokens
	usage.TotalTokens = v.estimatedTokens
	return true
}

// isTextRelayMode 判断是否为可参与预扣信任旁路的文本对话族模式（token 计费、
// 输出侧成本可由结算多退少补）。排除项及理由：图片生成/编辑（per_request 按次定价，
// 单笔可高价且张数已知，须足额冻结）、音频（时长不可知，费用敞口大）、realtime
// （独立预扣管线，会话按分钟累积）、任务类（独立 TaskBillingProvider）。
func isTextRelayMode(mode constant.RelayMode) bool {
	switch mode {
	case constant.RelayModeChatCompletions,
		constant.RelayModeCompletions,
		constant.RelayModeResponses,
		constant.RelayModeResponsesCompact,
		constant.RelayModeClaudeMessages,
		constant.RelayModeGeminiChat,
		constant.RelayModeModerations,
		constant.RelayModeEmbeddings,
		constant.RelayModeRerank:
		return true
	}
	return false
}

// estimateInputTokens 估算输入 token 数（仅用于预扣，结算以上游 usage 为准）。
//
// 文本部分用内嵌 tiktoken 分词计数（按模型选编码：OpenAI 系精确，其余 cl100k
// 近似；中文/代码/JSON 密集的请求比旧「字节数/4」口径准得多）；base64 内联媒体
// 不能按字节折算——一张 2MB 的图会被估成约 70 万 token，预扣直接冻穿余额，
// 余额略少的租户根本发不出请求。故剥离内联媒体载荷后只对剩余文本分词，
// 媒体按每个固定成本计入。multipart 体（STT 音频、图片编辑的文件表单）同理
// 走固定成本口径，见 estimateMultipartInputTokens。
func estimateInputTokens(body []byte, contentType, model string) int {
	if isMultipartContentType(contentType) {
		return estimateMultipartInputTokens(body, contentType, model)
	}
	_, mediaCount := commonlogic.ScanInlineMediaBytes(body)
	textTokens := tokenestimate.CountTextForModel(model, string(commonlogic.StripInlineMediaBytes(body)))
	estimated := textTokens + mediaCount*inlineMediaTokenCost
	if estimated == 0 && len(body) > 0 {
		estimated = 1
	}
	return estimated
}

// tokenDetailField 安全提取 TokenDetails 中的字段值
func tokenDetailField(details *common.TokenDetails, getter func(*common.TokenDetails) int) int {
	if details == nil {
		return 0
	}
	return getter(details)
}

// fillUsageTokenColumns 从归一 Usage 填充用量记录的全部 token 标量列。
// 成功主路径、流中断失败路径与 Realtime 会话路径共用本函数，保证标量列与
// usage JSONB 文档（BuildUsageDetailDoc 同源）双写一致——过渡期两套
// 数据并存，口径变更只改此处与 BuildUsageDetailDoc。
//
// input_tokens 统一按「含缓存总输入」口径入库（Claude 口径未含缓存时补加），
// 保证跨渠道 SUM 聚合语义一致；total_tokens 同步按 totalInput+output 重算。
func fillUsageTokenColumns(record *common.UsageRecord, usage *common.Usage) {
	if usage == nil {
		return
	}
	totalInput := usage.TotalInputTokens()
	totalTokens := totalInput + usage.CompletionTokens
	if totalTokens == 0 {
		totalTokens = usage.TotalTokens
	}
	record.PromptTokens = totalInput
	record.CompletionTokens = usage.CompletionTokens
	record.TotalTokens = totalTokens
	record.CachedTokens = tokenDetailField(usage.PromptTokensDetails, func(d *common.TokenDetails) int { return d.CachedTokens })
	record.AudioTokens = tokenDetailField(usage.PromptTokensDetails, func(d *common.TokenDetails) int { return d.AudioTokens }) +
		tokenDetailField(usage.CompletionTokenDetails, func(d *common.TokenDetails) int { return d.AudioTokens })
	record.ImageTokens = tokenDetailField(usage.PromptTokensDetails, func(d *common.TokenDetails) int { return d.ImageTokens })
	record.ReasoningTokens = tokenDetailField(usage.CompletionTokenDetails, func(d *common.TokenDetails) int { return d.ReasoningTokens })

	// Cache token 明细。cache_creation_tokens 列统一记录「写入缓存的 token」：
	// Claude 为 cache_creation_input_tokens，OpenAI 为 cache_write_tokens（同一物理事件，
	// 计费侧 resolveTokenCounts 合并桶按 CacheCreationPrice 计价）。
	// 两条来源路径互斥填充、相加恒为单次值：原生 Claude 通道只填顶层
	// CacheCreationTokens（details 不含 CacheWriteTokens）；relaykit 转换路径
	// 由 bridge 只映射 details.CacheWriteTokens（不填顶层，防同源双计）——Claude 系
	// 转换器 details 内 CachedCreationTokens 与 CacheWriteTokens 同值并存，本列只
	// 读后者，计费侧取分桶/max 亦不叠加。
	// 5m/1h 分桶列为 TTL 归一双桶（短桶含 GPT 30m、长桶含 GPT 12h，见 common.NormalizeCacheWriteTTL）
	record.CacheCreationTokens = usage.CacheCreationTokens +
		tokenDetailField(usage.PromptTokensDetails, func(d *common.TokenDetails) int { return d.CacheWriteTokens })
	record.CacheCreation5mTokens = tokenDetailField(usage.PromptTokensDetails, func(d *common.TokenDetails) int { return d.CachedCreation5mTokens })
	record.CacheCreation1hTokens = tokenDetailField(usage.PromptTokensDetails, func(d *common.TokenDetails) int { return d.CachedCreation1hTokens })
	record.CacheReadTokens = tokenDetailField(usage.PromptTokensDetails, func(d *common.TokenDetails) int { return d.CachedTokens })

	// 音频 token 分离
	record.AudioInputTokens = tokenDetailField(usage.PromptTokensDetails, func(d *common.TokenDetails) int { return d.AudioTokens })
	record.AudioOutputTokens = tokenDetailField(usage.CompletionTokenDetails, func(d *common.TokenDetails) int { return d.AudioTokens })

	// 其他 token
	record.ImageOutputTokens = tokenDetailField(usage.CompletionTokenDetails, func(d *common.TokenDetails) int { return d.ImageTokens })

	// 工具调用计数（联网搜索/云端工具按次附加费的采集侧数据）：
	// 结算失败（settleResult nil）时仍落计数，供对账排查
	record.ToolUsage = usage.ToolCalls
}

// setPreResponseHeaders 在写入响应体之前设置限流和弃用 header
func setPreResponseHeaders(w http.ResponseWriter, br *BillingResult) {
	if br == nil {
		return
	}
	if info := br.RateLimitInfo; info != nil {
		w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", info.Limit))
		w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", info.Remaining))
		w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", info.ResetAt))
	}
	if dep := br.Deprecation; dep != nil {
		w.Header().Set("Deprecation", "true")
		if dep.SunsetDate != "" {
			w.Header().Set("Sunset", dep.SunsetDate)
		}
		if dep.ReplacementModel != "" {
			w.Header().Set("Link", fmt.Sprintf("</v1/models/%s>; rel=\"successor-version\"", dep.ReplacementModel))
		}
	}
}

// protoPreference 入站端点协议 → 调度软偏好（只降权不排除）：
// responses 端点偏好声明支持 Responses 协议的渠道（避免经 chat 转换丢失有状态特性），
// chat 端点偏好原生 chat 渠道（responses-only 桥接渠道降权但仍可服务），其余端点无偏好。
func protoPreference(mode constant.RelayMode) dispatch.ProtoPreference {
	switch mode {
	case constant.RelayModeResponses, constant.RelayModeResponsesCompact:
		return dispatch.ProtoResponses
	case constant.RelayModeChatCompletions:
		return dispatch.ProtoChat
	}
	return dispatch.ProtoAny
}

// requestType 根据 isStream 返回请求类型
func requestType(isStream bool) int {
	if isStream {
		return 2
	}
	return 1
}

// relayModeToInboundFormat 根据 relay mode 推断入站请求格式
func relayModeToInboundFormat(mode constant.RelayMode) constant.RelayFormat {
	switch mode {
	case constant.RelayModeClaudeMessages:
		return constant.RelayFormatClaude
	case constant.RelayModeGeminiChat:
		return constant.RelayFormatGemini
	case constant.RelayModeResponses, constant.RelayModeResponsesCompact:
		return constant.RelayFormatResponses
	default:
		return constant.RelayFormatOpenAI
	}
}

// relayModeString 转换 relay mode 为字符串
func relayModeString(mode constant.RelayMode) string {
	switch mode {
	case constant.RelayModeChatCompletions:
		return "chat_completions"
	case constant.RelayModeCompletions:
		return "completions"
	case constant.RelayModeEmbeddings:
		return "embeddings"
	case constant.RelayModeImagesGenerations:
		return "images_generations"
	case constant.RelayModeAudioSpeech:
		return "audio_speech"
	case constant.RelayModeAudioTranscription:
		return "audio_transcriptions"
	case constant.RelayModeAudioTranslation:
		return "audio_translations"
	case constant.RelayModeRerank:
		return "rerank"
	case constant.RelayModeResponses, constant.RelayModeResponsesCompact:
		return "responses"
	case constant.RelayModeRealtime:
		return "realtime"
	case constant.RelayModeClaudeMessages:
		return "claude_messages"
	case constant.RelayModeGeminiChat:
		return "gemini_generate_content"
	case constant.RelayModeModerations:
		return "moderations"
	case constant.RelayModeImagesEdits:
		return "images_edits"
	case constant.RelayModeMjSubmit:
		return "mj_submit"
	case constant.RelayModeMjFetch:
		return "mj_fetch"
	case constant.RelayModeMjImage:
		return "mj_image"
	case constant.RelayModeVideoGenerations:
		return "video_generations"
	case constant.RelayModeVideos:
		return "videos"
	case constant.RelayModeVideoFetch:
		return "video_fetch"
	case constant.RelayModeSunoSubmit:
		return "suno_submit"
	case constant.RelayModeSunoFetch:
		return "suno_fetch"
	case constant.RelayModeMiniMaxVideo:
		return "minimax_video"
	case constant.RelayModeAliVideo:
		return "ali_video"
	default:
		return ""
	}
}
