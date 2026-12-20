package dto

import "encoding/json"

// ========== Responses API 请求 ==========

// OpenAIResponsesRequest OpenAI Responses API 请求
// https://platform.openai.com/docs/api-reference/responses/create
type OpenAIResponsesRequest struct {
	Model                string          `json:"model"`
	Input                json.RawMessage `json:"input,omitempty"`
	Include              json.RawMessage `json:"include,omitempty"`
	Instructions         json.RawMessage `json:"instructions,omitempty"`
	MaxOutputTokens      *uint           `json:"max_output_tokens,omitempty"`
	Metadata             json.RawMessage `json:"metadata,omitempty"`
	ParallelToolCalls    json.RawMessage `json:"parallel_tool_calls,omitempty"`
	PreviousResponseID   string          `json:"previous_response_id,omitempty"`
	Reasoning            *Reasoning      `json:"reasoning,omitempty"`
	Store                json.RawMessage `json:"store,omitempty"`
	Stream               *bool           `json:"stream,omitempty"`
	StreamOptions        *StreamOptions  `json:"stream_options,omitempty"`
	Temperature          *float64        `json:"temperature,omitempty"`
	Text                 json.RawMessage `json:"text,omitempty"`
	ToolChoice           json.RawMessage `json:"tool_choice,omitempty"`
	Tools                json.RawMessage `json:"tools,omitempty"`
	TopP                 *float64        `json:"top_p,omitempty"`
	Logprobs             *int            `json:"logprobs,omitempty"`
	TopLogProbs          *int            `json:"top_logprobs,omitempty"`
	Truncation           json.RawMessage `json:"truncation,omitempty"`
	User                 json.RawMessage `json:"user,omitempty"`
	MaxToolCalls         *uint           `json:"max_tool_calls,omitempty"`
	Prompt               json.RawMessage `json:"prompt,omitempty"`
	ServiceTier          string          `json:"service_tier,omitempty"`
	Conversation         json.RawMessage `json:"conversation,omitempty"`
	ContextManagement    json.RawMessage `json:"context_management,omitempty"`
	Background           *bool           `json:"background,omitempty"`
	PromptCacheKey       string              `json:"prompt_cache_key,omitempty"`
	PromptCacheRetention string              `json:"prompt_cache_retention,omitempty"`
	SafetyIdentifier     string              `json:"safety_identifier,omitempty"`
	FrequencyPenalty     json.RawMessage     `json:"frequency_penalty,omitempty"`
	PresencePenalty      json.RawMessage     `json:"presence_penalty,omitempty"`
	// PromptCacheOptions GPT-5.6+ 缓存 v2 的显式控制（mode: implicit|explicit、ttl: 30m|12h、prewarm）。
	// 请求侧设置 + 响应回显同构；网关据此推导 cache_mode（explicit 标志），不参与计费
	PromptCacheOptions *PromptCacheOptions `json:"prompt_cache_options,omitempty"`
}

// PromptCacheOptions OpenAI 缓存 v2 控制参数（请求与响应回显同构）
type PromptCacheOptions struct {
	Mode    string `json:"mode,omitempty"`    // implicit | explicit
	TTL     string `json:"ttl,omitempty"`     // 30m | 12h
	Prewarm any    `json:"prewarm,omitempty"` // 预热配置
}

// Reasoning 推理参数（用于 o1/o3 等推理模型）
type Reasoning struct {
	Effort  string `json:"effort,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// ========== Responses API 响应 ==========

// OpenAIResponsesResponse Responses API 非流式响应
type OpenAIResponsesResponse struct {
	ID                   string              `json:"id"`
	Object               string              `json:"object"`
	CreatedAt            int                 `json:"created_at"`
	CompletedAt          int                 `json:"completed_at,omitempty"`
	Status               json.RawMessage     `json:"status"`
	Error                any                 `json:"error"`
	IncompleteDetails    any                 `json:"incomplete_details"`
	Instructions         any                 `json:"instructions"`
	MaxOutputTokens      *int                `json:"max_output_tokens"`
	MaxToolCalls         *int                `json:"max_tool_calls,omitempty"`
	Model                string              `json:"model"`
	Output               []ResponsesOutput   `json:"output"`
	OutputText           string              `json:"output_text,omitempty"`
	ParallelToolCalls    bool                `json:"parallel_tool_calls"`
	PreviousResponseID   any                 `json:"previous_response_id"`
	Prompt               any                 `json:"prompt"`
	PromptCacheKey       string              `json:"prompt_cache_key,omitempty"`
	PromptCacheRetention string              `json:"prompt_cache_retention,omitempty"`
	PromptCacheOptions   *PromptCacheOptions `json:"prompt_cache_options,omitempty"` // 请求侧配置回显（mode/ttl/prewarm）
	Reasoning            *ResponsesReasoning `json:"reasoning"`
	SafetyIdentifier     string              `json:"safety_identifier,omitempty"`
	ServiceTier          string              `json:"service_tier,omitempty"`
	Store                bool                `json:"store"`
	Background           *bool               `json:"background,omitempty"`
	Conversation         any                 `json:"conversation"`
	Temperature          *float64            `json:"temperature"`
	Text                 *ResponsesText      `json:"text,omitempty"`
	ToolChoice           any                 `json:"tool_choice"`
	Tools                []any               `json:"tools"`
	TopP                 *float64            `json:"top_p"`
	Truncation           any                 `json:"truncation"`
	Usage                *ResponsesUsage     `json:"usage,omitempty"`
	User                 any                 `json:"user"`
	Metadata             any                 `json:"metadata"`
}

// IncompleteDetails 不完整响应详情
type IncompleteDetails struct {
	Reason string `json:"reason,omitempty"`
}

// ResponsesUsage Responses API 使用量（字段名与 Chat Completions 不同）
type ResponsesUsage struct {
	InputTokens        int                 `json:"input_tokens"`
	OutputTokens       int                 `json:"output_tokens"`
	TotalTokens        int                 `json:"total_tokens"`
	InputTokensDetails *InputTokenDetails  `json:"input_tokens_details"`
	OutputTokenDetails *OutputTokenDetails `json:"output_tokens_details"`
}

// ResponsesReasoning 推理配置（响应中的 reasoning 字段）
type ResponsesReasoning struct {
	Effort  any `json:"effort"`
	Summary any `json:"summary"`
}

// ResponsesText 文本配置（响应中的 text 字段）
type ResponsesText struct {
	Format ResponsesTextFormat `json:"format"`
}

// ResponsesTextFormat 文本格式
type ResponsesTextFormat struct {
	Type string `json:"type"`
}

// InputTokenDetails 输入 token 细分
type InputTokenDetails struct {
	CachedTokens            int                     `json:"cached_tokens"`
	CachedTokensDetails     *CachedTokenDetails     `json:"cached_tokens_details,omitempty"`      // cached_tokens 的模态细分（观测字段，计费引擎不读取）
	CacheWriteTokens        int                     `json:"cache_write_tokens,omitempty"`         // 本次写入缓存的 token（input_tokens 子集，与 Claude 写入同语义，按创建价计费）
	CacheWriteTokensDetails *CacheWriteTokensDetail `json:"cache_write_tokens_details,omitempty"` // 写入的 TTL 细分（ttl_30m + ttl_12h = cache_write_tokens）
	TextTokens              int                     `json:"text_tokens,omitempty"`
	AudioTokens             int                     `json:"audio_tokens,omitempty"`
	ImageTokens             int                     `json:"image_tokens,omitempty"`
}

// OutputTokenDetails 输出 token 细分
type OutputTokenDetails struct {
	TextTokens               int `json:"text_tokens,omitempty"`
	AudioTokens              int `json:"audio_tokens,omitempty"`
	ReasoningTokens          int `json:"reasoning_tokens,omitempty"`
	AcceptedPredictionTokens int `json:"accepted_prediction_tokens,omitempty"`
	RejectedPredictionTokens int `json:"rejected_prediction_tokens,omitempty"`
}

// ResponsesOutput 响应输出项（通用结构，支持所有 output item 类型）
// 具体 type 包括：message、function_call、web_search_call、file_search_call、
// computer_call、reasoning、image_generation_call、code_interpreter_call、
// shell_call、local_shell_call、apply_patch_call、mcp_call、mcp_list_tools、
// mcp_approval_request、custom_tool_call、compaction
type ResponsesOutput struct {
	Type      string                   `json:"type"`
	ID        string                   `json:"id"`
	Status    string                   `json:"status,omitempty"`
	Role      string                   `json:"role,omitempty"`
	Content   []ResponsesOutputContent `json:"content,omitempty"`
	CallID    string                   `json:"call_id,omitempty"`
	Name      string                   `json:"name,omitempty"`
	Arguments string                   `json:"arguments,omitempty"`
	// action 字段为多态：web_search_call / shell_call / local_shell_call / apply_patch_call
	// 各类型的 action 结构不同（见 ResponsesWebSearchAction / ResponsesShellAction /
	// ResponsesPatchAction）。此处用 RawMessage 原样透传，避免多个字段共用同一 json tag
	// 导致 encoding/json 在序列化和反序列化时静默丢弃全部 action 字段。
	Action json.RawMessage `json:"action,omitempty"`
	// file_search_call
	Queries []string                    `json:"queries,omitempty"`
	Results []ResponsesFileSearchResult `json:"results,omitempty"`
	// computer_call
	PendingSafetyChecks []ResponsesSafetyCheck `json:"pending_safety_checks,omitempty"`
	// reasoning
	Summary          []ResponsesSummaryPart `json:"summary,omitempty"`
	EncryptedContent string                 `json:"encrypted_content,omitempty"`
	// image_generation_call
	Result string `json:"result,omitempty"`
	// code_interpreter_call
	Code        string                           `json:"code,omitempty"`
	ContainerID string                           `json:"container_id,omitempty"`
	Outputs     []ResponsesCodeInterpreterOutput `json:"outputs,omitempty"`
	// mcp_call
	ServerLabel       string `json:"server_label,omitempty"`
	Output            string `json:"output,omitempty"`
	Error             string `json:"error,omitempty"`
	ApprovalRequestID string `json:"approval_request_id,omitempty"`
	// mcp_list_tools
	Tools []ResponsesMCPTool `json:"tools,omitempty"`
	// mcp_approval_request
	// custom_tool_call
	Input string `json:"input,omitempty"`
}

// ResponsesOutputContent 响应输出内容块
type ResponsesOutputContent struct {
	Type        string                `json:"type"`
	Text        string                `json:"text,omitempty"`
	Annotations []ResponsesAnnotation `json:"annotations,omitempty"`
	// refusal 内容类型
	Refusal string `json:"refusal,omitempty"`
	// reasoning_text 内容类型
}

// ResponsesAnnotation 注解类型（联合结构，支持所有注解子类型）
type ResponsesAnnotation struct {
	Type     string `json:"type"`
	FileID   string `json:"file_id,omitempty"`
	Filename string `json:"filename,omitempty"`
	Index    int    `json:"index,omitempty"`
	// url_citation
	URL        string `json:"url,omitempty"`
	Title      string `json:"title,omitempty"`
	StartIndex int    `json:"start_index,omitempty"`
	EndIndex   int    `json:"end_index,omitempty"`
}

// ResponsesWebSearchAction Web 搜索动作
type ResponsesWebSearchAction struct {
	Type    string                     `json:"type"`
	Query   string                     `json:"query,omitempty"`
	URL     string                     `json:"url,omitempty"`
	Pattern string                     `json:"pattern,omitempty"`
	Sources []ResponsesWebSearchSource `json:"sources,omitempty"`
}

// ResponsesWebSearchSource Web 搜索来源
type ResponsesWebSearchSource struct {
	Type string `json:"type"`
	URL  string `json:"url,omitempty"`
}

// ResponsesFileSearchResult 文件搜索结果项
type ResponsesFileSearchResult struct {
	FileID string  `json:"file_id"`
	Text   string  `json:"text"`
	Score  float64 `json:"score"`
}

// ResponsesSafetyCheck 安全检查项
type ResponsesSafetyCheck struct {
	ID      string `json:"id"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ResponsesCodeInterpreterOutput 代码解释器输出
type ResponsesCodeInterpreterOutput struct {
	Type string `json:"type"`
	Logs string `json:"logs,omitempty"`
	URL  string `json:"url,omitempty"`
}

// ResponsesShellAction Shell 命令动作
type ResponsesShellAction struct {
	Type             string            `json:"type"`
	Command          []string          `json:"command,omitempty"`
	MaxOutputLength  *int              `json:"max_output_length,omitempty"`
	Timeout          *int              `json:"timeout,omitempty"`
	Env              map[string]string `json:"env,omitempty"`
	User             string            `json:"user,omitempty"`
	WorkingDirectory string            `json:"working_directory,omitempty"`
}

// ResponsesPatchAction 补丁动作
type ResponsesPatchAction struct {
	Type  string `json:"type"`
	Path  string `json:"path,omitempty"`
	Patch string `json:"patch,omitempty"`
}

// ResponsesMCPTool MCP 工具描述
type ResponsesMCPTool struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	InputSchema any    `json:"inputSchema,omitempty"`
	Annotations any    `json:"annotations,omitempty"`
}

// ========== Responses API 流式响应 ==========

// ResponsesStreamResponse 流式事件包装
type ResponsesStreamResponse struct {
	Type         string                   `json:"type"`
	Response     *OpenAIResponsesResponse `json:"response,omitempty"`
	Delta        string                   `json:"delta,omitempty"`
	Item         *ResponsesOutput         `json:"item,omitempty"`
	OutputIndex  *int                     `json:"output_index,omitempty"`
	ContentIndex *int                     `json:"content_index,omitempty"`
	SummaryIndex *int                     `json:"summary_index,omitempty"`
	ItemID       string                   `json:"item_id,omitempty"`
	Part         *ResponsesSummaryPart    `json:"part,omitempty"`
}

// ResponsesSummaryPart 推理摘要部分
type ResponsesSummaryPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// HasError 检查响应是否包含错误
func (r *OpenAIResponsesResponse) HasError() bool {
	if r.Error == nil {
		return false
	}
	return true
}

// StatusString 返回 response.status 的字符串值。Status 以 RawMessage 承载（上游可能给 null /
// 缺省），这里把带引号的 JSON 字符串解出来，解析失败返回空串。
func (r *OpenAIResponsesResponse) StatusString() string {
	if r == nil || len(r.Status) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(r.Status, &s); err != nil {
		return ""
	}
	return s
}

// IncompleteReason 返回 incomplete_details.reason（max_output_tokens / content_filter），
// 兼容 JSON 解码后的 map 形态与 Go 侧构造的 IncompleteDetails 结构体形态；无则返回空串。
func (r *OpenAIResponsesResponse) IncompleteReason() string {
	if r == nil || r.IncompleteDetails == nil {
		return ""
	}
	switch d := r.IncompleteDetails.(type) {
	case IncompleteDetails:
		return d.Reason
	case *IncompleteDetails:
		if d != nil {
			return d.Reason
		}
		return ""
	case map[string]any:
		reason, _ := d["reason"].(string)
		return reason
	}
	raw, err := json.Marshal(r.IncompleteDetails)
	if err != nil {
		return ""
	}
	var d IncompleteDetails
	if err := json.Unmarshal(raw, &d); err != nil {
		return ""
	}
	return d.Reason
}

// TruncatedFinishReason 把 Responses 的 incomplete 终止态映射为 chat 的 finish_reason：
// max_output_tokens → length、content_filter → content_filter；status 非 incomplete 返回空串
// （调用方沿用 stop / tool_calls 判定）。incomplete 但 reason 缺失时按 length 处理——
// 这是 incomplete 的绝对主因，比假装 stop 更接近真相。
//
// 此前 Responses 上游 → chat 客户端的两条路径一律发 finish_reason=stop，被 max_output_tokens
// 截断的回答在客户端看来是完整答案。
func (r *OpenAIResponsesResponse) TruncatedFinishReason() string {
	if r.StatusString() != "incomplete" {
		return ""
	}
	switch r.IncompleteReason() {
	case "content_filter":
		return "content_filter"
	default:
		return "length"
	}
}
