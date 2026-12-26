package common

import (
	"encoding/json"
	"unicode/utf8"

	"github.com/qianfree/team-api/relay/dto"
)

// 用量方言语义（Semantic）：标识快照的口径家族，决定 canonical 解码规则
const (
	DialectSemanticAnthropic = "anthropic" // Claude 三项并列（input 不含缓存，计费不扣减）
	DialectSemanticOpenAI    = "openai"    // 子集法（prompt 含缓存，计费按明细扣减）
	DialectSemanticGemini    = "gemini"    // 子集法 + 独立 toolUse 桶 + thoughts 输出桶
)

// 用量来源（Source）：标识快照抓取自哪个上游端点，供对账与排障区分路径
const (
	DialectSourceClaudeMessages = "claude_messages"         // Claude Messages API（流式/非流式）
	DialectSourceOAIChat        = "oai_chat"                // OpenAI Chat Completions
	DialectSourceOAIResponses   = "oai_responses"           // OpenAI Responses API
	DialectSourceRealtime       = "realtime"                // OpenAI Realtime（单次 response.done）
	DialectSourceGemini         = "gemini_generate_content" // Gemini GenerateContent
)

// RawUsageLimit 上游 usage 原文的最大留存字节数（raw 层截断保护：
// bil_usage_logs 是全系统写入量最大的表，超限截断并以 truncation 标记替代）
const RawUsageLimit = 8 * 1024

// DialectSnapshot 上游原生用量方言快照（计费真相侧车）。
//
// 设计定位（usage JSONB 改造，见《用量JSON字段改造开发计划》）：
//   - 快照 = 上游响应中原生 usage 的深拷贝，在协议归一发生**之前**捕获，
//     随 common.Usage 携带至落库/结算层，跨协议转换桥原样透传不重算
//   - 快照只驻内存：随 common.Usage 携带至落库/结算层，供 BuildUsageDetailDoc
//     补齐原生专属字段（Gemini tool_loop/模态数组、Claude thinking/TTL 等），
//     不再整体落库（对账校验 usage 文档与标量列的一致性）
//   - 三方言指针互斥（按 Semantic 二选一非空），Raw 为上游 usage JSON 原文
//     （截断保护），兜住方言 DTO 未定义的字段
type DialectSnapshot struct {
	// Semantic 方言语义（DialectSemantic* 常量），决定 canonical 解码的口径规则
	Semantic string `json:"semantic"`
	// Source 来源端点（DialectSource* 常量）
	Source string `json:"source"`
	// Estimated 估算标志：快照数值含估算成分（流中断补全、本地计数等），对账时跳过精确比对
	Estimated bool `json:"estimated,omitempty"`
	// OpenAI OpenAI 方言快照（Semantic=openai 时非空）
	OpenAI *dto.UsageWithDetails `json:"openai_usage,omitempty"`
	// Claude Claude 方言快照（Semantic=anthropic 时非空）
	Claude *dto.ClaudeUsage `json:"claude_usage,omitempty"`
	// Gemini Gemini 方言快照（Semantic=gemini 时非空）
	Gemini *dto.GeminiUsageMetadata `json:"gemini_usage_metadata,omitempty"`
	// Raw 上游 usage JSON 原样（截断至 RawUsageLimit），未截断时不含 truncated 后缀
	Raw json.RawMessage `json:"raw,omitempty"`
}

// HasTokens 报告快照是否携带任何非零 token（全零快照不应成为对账依据）
func (s *DialectSnapshot) HasTokens() bool {
	if s == nil {
		return false
	}
	if s.OpenAI != nil {
		if s.OpenAI.PromptTokens != 0 || s.OpenAI.CompletionTokens != 0 || s.OpenAI.TotalTokens != 0 {
			return true
		}
	}
	if s.Claude != nil {
		if s.Claude.InputTokens != 0 || s.Claude.OutputTokens != 0 ||
			s.Claude.CacheCreationInputTokens != 0 || s.Claude.CacheReadInputTokens != 0 {
			return true
		}
	}
	if s.Gemini != nil {
		if s.Gemini.PromptTokenCount != 0 || s.Gemini.CandidatesTokenCount != 0 ||
			s.Gemini.TotalTokenCount != 0 || s.Gemini.ThoughtsTokenCount != 0 {
			return true
		}
	}
	return false
}

// truncatedRawPayload raw 层超限截断后的合法 JSON 包装体（保证 json.RawMessage
// 在 BuildUsageDetailDoc / marshalUsageDetail 序列化时始终合法，避免整条
// usage 因非法 JSON 静默落 NULL）
type truncatedRawPayload struct {
	Truncated bool   `json:"truncated"`
	OrigBytes int    `json:"orig_bytes"`
	Preview   string `json:"preview"`
}

// SetRaw 附着上游 usage 原文（超限截断）。截断只影响 raw 层排障留痕，
// 不影响结构化快照（方言指针已携带完整数值）。
// 截断点回退到 UTF-8 rune 边界（避免 PG JSONB 拒绝非法编码），并以合法 JSON
// 对象包装（避免 json.RawMessage 序列化失败导致整条 usage 静默落 NULL）
func (s *DialectSnapshot) SetRaw(raw []byte) {
	if s == nil || len(raw) == 0 {
		return
	}
	if len(raw) > RawUsageLimit {
		cut := RawUsageLimit
		for cut > 0 && !utf8.RuneStart(raw[cut]) {
			cut-- // 最多回退 utf8.UTFMax-1 字节即到达 rune 边界
		}
		wrapped, err := json.Marshal(truncatedRawPayload{
			Truncated: true,
			OrigBytes: len(raw),
			Preview:   string(raw[:cut]),
		})
		if err != nil {
			s.Raw = nil
			return
		}
		s.Raw = wrapped
		return
	}
	s.Raw = append(json.RawMessage{}, raw...)
}

// MarkEstimated 标记快照所属请求的归一层含估算成分（流中断补齐、文本分词估算等）。
// 只改标志不动数值：快照本身仍是上游原生值，对账据此跳过精确比对防误报
func (s *DialectSnapshot) MarkEstimated() {
	if s != nil {
		s.Estimated = true
	}
}

// Clone 深拷贝（嵌套指针与 slice 一并复制，防快照与后续归一逻辑共享可变状态）
func (s *DialectSnapshot) Clone() *DialectSnapshot {
	if s == nil {
		return nil
	}
	out := &DialectSnapshot{
		Semantic:  s.Semantic,
		Source:    s.Source,
		Estimated: s.Estimated,
	}
	if s.OpenAI != nil {
		out.OpenAI = cloneUsageWithDetails(s.OpenAI)
	}
	if s.Claude != nil {
		out.Claude = cloneClaudeUsage(s.Claude)
	}
	if s.Gemini != nil {
		out.Gemini = cloneGeminiUsageMetadata(s.Gemini)
	}
	if len(s.Raw) > 0 {
		out.Raw = append(json.RawMessage{}, s.Raw...)
	}
	return out
}

// NewClaudeDialectSnapshot 构造 Claude 方言快照（深拷贝入参，调用方后续修改不影响快照）
func NewClaudeDialectSnapshot(u *dto.ClaudeUsage) *DialectSnapshot {
	if u == nil {
		return nil
	}
	return &DialectSnapshot{
		Semantic: DialectSemanticAnthropic,
		Source:   DialectSourceClaudeMessages,
		Claude:   cloneClaudeUsage(u),
	}
}

// NewOpenAIDialectSnapshot 构造 OpenAI 方言快照（source 区分 chat/responses/realtime；
// Responses 路径入参为字段对位后的 UsageWithDetails，语义同构 input/output_tokens）
func NewOpenAIDialectSnapshot(u *dto.UsageWithDetails, source string) *DialectSnapshot {
	if u == nil {
		return nil
	}
	return &DialectSnapshot{
		Semantic: DialectSemanticOpenAI,
		Source:   source,
		OpenAI:   cloneUsageWithDetails(u),
	}
}

// NewGeminiDialectSnapshot 构造 Gemini 方言快照
func NewGeminiDialectSnapshot(um *dto.GeminiUsageMetadata) *DialectSnapshot {
	if um == nil {
		return nil
	}
	return &DialectSnapshot{
		Semantic: DialectSemanticGemini,
		Source:   DialectSourceGemini,
		Gemini:   cloneGeminiUsageMetadata(um),
	}
}

// cloneUsageWithDetails 深拷贝 OpenAI 方言 usage
func cloneUsageWithDetails(u *dto.UsageWithDetails) *dto.UsageWithDetails {
	if u == nil {
		return nil
	}
	out := &dto.UsageWithDetails{
		PromptTokens:         u.PromptTokens,
		CompletionTokens:     u.CompletionTokens,
		TotalTokens:          u.TotalTokens,
		PromptCacheHitTokens: u.PromptCacheHitTokens,
	}
	if u.PromptTokensDetails != nil {
		out.PromptTokensDetails = cloneDtoTokenDetails(u.PromptTokensDetails)
	}
	if u.CompletionTokenDetails != nil {
		out.CompletionTokenDetails = cloneDtoTokenDetails(u.CompletionTokenDetails)
	}
	return out
}

// cloneDtoTokenDetails 深拷贝 TokenDetails（模态细分与 TTL 细分的嵌套指针一并复制）
func cloneDtoTokenDetails(td *dto.TokenDetails) *dto.TokenDetails {
	if td == nil {
		return nil
	}
	out := &dto.TokenDetails{
		CachedTokens:             td.CachedTokens,
		CachedCreationTokens:     td.CachedCreationTokens,
		CachedCreation5mTokens:   td.CachedCreation5mTokens,
		CachedCreation1hTokens:   td.CachedCreation1hTokens,
		CacheWriteTokens:         td.CacheWriteTokens,
		AudioTokens:              td.AudioTokens,
		TextTokens:               td.TextTokens,
		ImageTokens:              td.ImageTokens,
		ReasoningTokens:          td.ReasoningTokens,
		AcceptedPredictionTokens: td.AcceptedPredictionTokens,
		RejectedPredictionTokens: td.RejectedPredictionTokens,
	}
	if td.CachedTokensDetails != nil {
		d := *td.CachedTokensDetails
		out.CachedTokensDetails = &d
	}
	if td.CacheWriteTokensDetails != nil {
		d := *td.CacheWriteTokensDetails
		out.CacheWriteTokensDetails = &d
	}
	return out
}

// cloneClaudeUsage 深拷贝 Claude 方言 usage（含嵌套指针与 map）
func cloneClaudeUsage(u *dto.ClaudeUsage) *dto.ClaudeUsage {
	if u == nil {
		return nil
	}
	out := &dto.ClaudeUsage{
		InputTokens:              u.InputTokens,
		OutputTokens:             u.OutputTokens,
		CacheCreationInputTokens: u.CacheCreationInputTokens,
		CacheReadInputTokens:     u.CacheReadInputTokens,
		ServiceTier:              u.ServiceTier,
		InferenceGeo:             u.InferenceGeo,
		Speed:                    u.Speed,
	}
	if u.CacheCreation != nil {
		c := *u.CacheCreation
		out.CacheCreation = &c
	}
	if u.OutputTokensDetails != nil {
		d := *u.OutputTokensDetails
		out.OutputTokensDetails = &d
	}
	if u.ServerToolUse != nil && len(u.ServerToolUse.Counts) > 0 {
		counts := make(map[string]int, len(u.ServerToolUse.Counts))
		for k, v := range u.ServerToolUse.Counts {
			counts[k] = v
		}
		out.ServerToolUse = &dto.ClaudeServerToolUsage{Counts: counts}
	}
	return out
}

// cloneGeminiUsageMetadata 深拷贝 Gemini 方言 usage（含模态明细 slice）
func cloneGeminiUsageMetadata(um *dto.GeminiUsageMetadata) *dto.GeminiUsageMetadata {
	if um == nil {
		return nil
	}
	out := &dto.GeminiUsageMetadata{
		PromptTokenCount:        um.PromptTokenCount,
		CandidatesTokenCount:    um.CandidatesTokenCount,
		TotalTokenCount:         um.TotalTokenCount,
		CachedContentTokenCount: um.CachedContentTokenCount,
		ThoughtsTokenCount:      um.ThoughtsTokenCount,
		ToolUsePromptTokenCount: um.ToolUsePromptTokenCount,
		ServiceTier:             um.ServiceTier,
	}
	out.PromptTokensDetails = append([]dto.GeminiModalityTokenCount{}, um.PromptTokensDetails...)
	out.CandidatesTokensDetails = append([]dto.GeminiModalityTokenCount{}, um.CandidatesTokensDetails...)
	out.ToolUsePromptTokensDetails = append([]dto.GeminiModalityTokenCount{}, um.ToolUsePromptTokensDetails...)
	out.CacheTokensDetails = append([]dto.GeminiModalityTokenCount{}, um.CacheTokensDetails...)
	return out
}
