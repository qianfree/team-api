package aiassistant

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
)

// Client OpenAI 兼容端点的对话客户端（/chat/completions，流式 + 非流式）。
// 独立于系统渠道体系：不经调度、不计费（「独立 AI」架构决策，同 aianalysis）。
type Client struct {
	endpoint    string // 最终请求端点（按端点模式解析，见 resolveEndpoint）
	apiKey      string
	model       string
	client      *http.Client
	idleTimeout time.Duration // 流式空闲超时：连续这么久没收到上游新行即取消（≤0 禁用）
}

// ChatMessage 一条对话消息。
// 工具调用链路（Claude Code 式 agent loop）的两种扩展形态：
//   - assistant 消息携带 ToolCalls（模型发起的工具调用，Content 可为空）
//   - role=tool 消息携带 ToolCallID（宿主执行结果，Content 为结果文本）
type ChatMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	// 推理模型的思考内容回传（DeepSeek 思考模式等带 tools 时要求回传，否则 400）
	ReasoningContent string `json:"reasoning_content,omitempty"`
}

// ToolCall 一次工具调用（OpenAI 兼容形态）。
type ToolCall struct {
	Index    int           `json:"-"`    // 流式聚合用（按 index 对齐分片），不出协议
	ID       string        `json:"id"`   // 工具调用 ID（回传 tool 消息时引用）
	Type     string        `json:"type"` // 恒 "function"
	Function *ToolCallFunc `json:"function"`
}

// ToolCallFunc 工具调用的函数名与参数（Arguments 为 JSON 字符串原文）。
type ToolCallFunc struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolDef 提供给模型的工具定义（OpenAI 兼容 tools 数组项）。
type ToolDef struct {
	Type     string      `json:"type"` // "function"
	Function ToolDefFunc `json:"function"`
}

// ToolDefFunc 工具定义的函数描述（Parameters 为 JSON Schema 对象）。
type ToolDefFunc struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// Usage 一次调用的 token 计量（端点未返回时为零值）。
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// NewClient 按配置构造客户端（端点模式在此一次性解析）。
func NewClient(cfg *Config) *Client {
	return &Client{
		endpoint: resolveEndpoint(cfg),
		apiKey:   cfg.APIKey,
		model:    cfg.Model,
		// 不设整体 Timeout（会把慢生成掐断）；空闲超时见 ChatStream，总时长仍由调用方 ctx 控制
		//（等待响应头由 ResponseHeaderTimeout 兜底，客户端断开联动取消）
		client: &http.Client{
			Transport: &http.Transport{
				MaxIdleConns:          4,
				IdleConnTimeout:       90 * time.Second,
				ResponseHeaderTimeout: time.Duration(cfg.TimeoutMs) * time.Millisecond,
				TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			},
		},
		// 同一配置值兼作流式空闲超时（≤0 禁用）
		idleTimeout: time.Duration(cfg.TimeoutMs) * time.Millisecond,
	}
}

// resolveEndpoint 解析最终请求端点：base 模式 = base_url+"/chat/completions"；full 模式 = 配置原值。
func resolveEndpoint(cfg *Config) string {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if cfg.EndpointMode == EndpointModeFull {
		return base
	}
	return base + "/chat/completions"
}

// chatRequest /chat/completions 请求体。
type chatRequest struct {
	Model         string        `json:"model"`
	Messages      []ChatMessage `json:"messages"`
	MaxTokens     int           `json:"max_tokens,omitempty"`
	Temperature   float64       `json:"temperature,omitempty"`
	Stream        bool          `json:"stream,omitempty"`
	StreamOptions *streamOpts   `json:"stream_options,omitempty"`
	Tools         []ToolDef     `json:"tools,omitempty"`
	ToolChoice    string        `json:"tool_choice,omitempty"`
}

type streamOpts struct {
	IncludeUsage bool `json:"include_usage"`
}

// chatResponse 非流式响应（只解析所需字段）。
type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage Usage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// streamToolCallDelta 工具调用分片的增量字段：index 对齐同一次调用的各分片，
// id/name 只在首片出现，arguments 逐片拼接。
type streamToolCallDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function *struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// streamDelta 单条分片的增量字段。
// 同时兼容两种思考字段：reasoning_content（DeepSeek/Qwen/GLM 等）与
// reasoning（部分兼容端点的写法），两者都不参与正文。
type streamDelta struct {
	Content          string                `json:"content"`
	ReasoningContent string                `json:"reasoning_content"`
	Reasoning        string                `json:"reasoning"`
	ToolCalls        []streamToolCallDelta `json:"tool_calls"`
}

// ReasoningText 思考增量（两种字段名任取其一）。
func (d streamDelta) ReasoningText() string {
	if d.ReasoningContent != "" {
		return d.ReasoningContent
	}
	return d.Reasoning
}

// streamChunk 流式分片。
type streamChunk struct {
	Choices []struct {
		Delta        streamDelta `json:"delta"`
		FinishReason string      `json:"finish_reason"`
	} `json:"choices"`
	Usage *Usage `json:"usage"`
}

// FinishReasonLength 上游因 max_tokens 被截断；FinishReasonToolCalls 以工具调用结束
// （等待宿主执行并回传结果后继续）；其余取值 stop / content_filter。
const (
	FinishReasonLength    = "length"
	FinishReasonToolCalls = "tool_calls"
)

// StreamResult 一次流式调用的结果。
type StreamResult struct {
	Usage        Usage
	FinishReason string     // 端点未返回时为空
	ToolCalls    []ToolCall // 本次响应聚合出的工具调用（按 index 排序；无则为空）
}

// Truncated 本次输出是否因达到 max_tokens 被截断。
// 这是「代码不完整」的唯一可靠信号——模型自然停止（stop）但漏写闭合行属另一类问题，
// 由调用方按隐式闭合单独处理。
func (r *StreamResult) Truncated() bool {
	return r != nil && r.FinishReason == FinishReasonLength
}

// ConnTestResult 连通性测试结果（与 aianalysis 同构）。
type ConnTestResult struct {
	OK         bool   `json:"ok"`
	Model      string `json:"model"`
	LatencyMs  int64  `json:"latency_ms"`
	TokensUsed int    `json:"tokens_used"`
	Reply      string `json:"reply"`
	Error      string `json:"error,omitempty"`
}

// toolCallAccumulator 流式工具调用聚合器：按 index 归并分片（id/name 首片出现，
// arguments 逐片拼接），与 OpenAI 兼容端点的增量协议一致。
type toolCallAccumulator struct {
	byIndex map[int]*ToolCall
	order   []int
}

func (a *toolCallAccumulator) feed(d streamToolCallDelta) *ToolCall {
	if a.byIndex == nil {
		a.byIndex = map[int]*ToolCall{}
	}
	tc, ok := a.byIndex[d.Index]
	if !ok {
		tc = &ToolCall{Index: d.Index, Type: "function", Function: &ToolCallFunc{}}
		a.byIndex[d.Index] = tc
		a.order = append(a.order, d.Index)
	}
	if d.ID != "" {
		tc.ID = d.ID
	}
	if d.Type != "" {
		tc.Type = d.Type
	}
	if d.Function != nil {
		if d.Function.Name != "" {
			tc.Function.Name = d.Function.Name
		}
		tc.Function.Arguments += d.Function.Arguments
	}
	return tc
}

// sorted 聚合结果（按 index 升序，即模型发出的调用顺序）。
func (a *toolCallAccumulator) sorted() []ToolCall {
	if len(a.order) == 0 {
		return nil
	}
	idxes := append([]int(nil), a.order...)
	for i := 1; i < len(idxes); i++ {
		for j := i; j > 0 && idxes[j] < idxes[j-1]; j-- {
			idxes[j], idxes[j-1] = idxes[j-1], idxes[j]
		}
	}
	out := make([]ToolCall, 0, len(idxes))
	for _, idx := range idxes {
		out = append(out, *a.byIndex[idx])
	}
	return out
}

// ToolDeltaCb 工具调用增量回调：index 对齐聚合（id/name 首次出现时给出，此后为空），
// argsDelta 为 arguments 分片原文——调用方据此向前端流式透出参数进度。
type ToolDeltaCb func(index int, id, name, argsDelta string)

// ChatStream 流式对话：逐增量回调 onDelta（正文）与 onReasoning（思考过程），
// 返回最终 usage 与聚合出的工具调用。推理型模型会先持续输出思考内容再输出正文，
// 两条通道必须分开回传，否则前端只能干等正文首 token。
// tools 非空时请求携带工具定义（Claude Code 式 agent loop：模型以 tool_calls 结束，
// 宿主执行后以 role=tool 消息回传结果再续）。ctx 取消联动中断上游请求，及时止损 token。
func (c *Client) ChatStream(ctx context.Context, messages []ChatMessage, maxTokens int, temperature float64,
	tools []ToolDef, onDelta, onReasoning func(string), onToolDelta ToolDeltaCb) (*StreamResult, error) {
	reqBody := chatRequest{
		Model:       c.model,
		Messages:    messages,
		MaxTokens:   maxTokens,
		Temperature: temperature,
		Stream:      true,
		// OpenAI 兼容端点普遍支持/忽略该字段，最终 chunk 会带 usage 供成本透出
		StreamOptions: &streamOpts{IncludeUsage: true},
		Tools:         tools,
	}
	// tool_choice 只在携带工具定义时设置：无工具的请求带 tool_choice 会被严格端点判 400
	if len(tools) > 0 {
		reqBody.ToolChoice = "auto"
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return &StreamResult{}, err
	}

	// 流式长回复不能设总超时；改为「连续 idleTimeout 没有收到新行」才取消，兼顾卡死连接与慢生成。
	// 计时从发请求前开始（等待响应头同样受此限制），每读到一行就重置。到点后取消 ctx 使请求/
	// 读流以错误返回；该错误不包装 context.Canceled——否则 handler 的「客户端断开」过滤会吞掉
	// 日志，前端也只会看到一句 context canceled。
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var idle *time.Timer
	var idleFired atomic.Bool
	if c.idleTimeout > 0 {
		idle = time.AfterFunc(c.idleTimeout, func() {
			idleFired.Store(true)
			cancel()
		})
		defer idle.Stop()
	}
	idleErr := func() error {
		return gerror.Newf("上游流式响应空闲超时（连续 %s 未收到新内容）", c.idleTimeout)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return &StreamResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		if idleFired.Load() {
			return &StreamResult{}, idleErr()
		}
		return &StreamResult{}, gerror.Wrap(err, "调用 AI 助手端点失败")
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := readErrMessage(resp.Body)
		return &StreamResult{}, &UpstreamStatusError{StatusCode: resp.StatusCode, Body: msg}
	}

	res := &StreamResult{}
	var acc toolCallAccumulator
	reader := bufio.NewReaderSize(resp.Body, 64<<10)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			if idleFired.Load() {
				return res, idleErr()
			}
			return res, gerror.Wrap(err, "读取 AI 助手流式响应失败")
		}
		// 任意一行（含空行/保活注释帧）都算上游仍在产出，重置空闲计时
		if idle != nil {
			idle.Reset(c.idleTimeout)
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" || strings.HasPrefix(line, ":") {
			continue // 空行（事件分隔）与注释帧（保活）
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			if data == "[DONE]" {
				res.ToolCalls = acc.sorted()
				return res, nil
			}
			continue
		}
		var chunk streamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue // 兼容端点夹带的非 JSON 行，跳过不中断
		}
		if chunk.Usage != nil {
			res.Usage = *chunk.Usage
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		if fr := chunk.Choices[0].FinishReason; fr != "" {
			res.FinishReason = fr
		}
		d := chunk.Choices[0].Delta
		if r := d.ReasoningText(); r != "" && onReasoning != nil {
			onReasoning(r)
		}
		if d.Content != "" && onDelta != nil {
			onDelta(d.Content)
		}
		for _, tc := range d.ToolCalls {
			merged := acc.feed(tc)
			if onToolDelta != nil {
				var argsDelta, id, name string
				if tc.Function != nil {
					argsDelta = tc.Function.Arguments
					name = tc.Function.Name
				}
				id = tc.ID
				if id == "" {
					id = merged.ID
				}
				onToolDelta(tc.Index, id, name, argsDelta)
			}
		}
	}
	// 流未发 [DONE] 自然结束（部分兼容端点的形态），结果原样返回
	res.ToolCalls = acc.sorted()
	return res, nil
}

// IsMaxTokensRejected 判断上游错误是否在拒绝本次请求的 max_tokens
// （小上限模型的典型回应："max_tokens is too large" / "maximum context length"）。
// 命中时调用方可退回配置值重试一次——它发生在写出任何增量之前，重试安全。
func IsMaxTokensRejected(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, kw := range []string{"max_tokens", "max_output_tokens", "max new tokens", "context length"} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	// "This model's maximum context length is 8192 tokens" 这类：抬高 max_tokens 后
	// prompt+max_tokens 超窗，同样是本端抬高导致的，值得回退重试一次。
	return strings.Contains(msg, "maximum") && strings.Contains(msg, "token")
}

// UpstreamStatusError 上游返回非 2xx 状态码（供回退判定按状态码分类，不再靠字符串猜）。
// 少数兼容端点会以 2xx 返回却在响应体里带 error 对象，同样归入本类型（bodyErr 置位，文案沿用历史）。
type UpstreamStatusError struct {
	StatusCode int
	Body       string // 上游错误体里的 message（或截断后的原文）

	bodyErr bool // 2xx 但响应体带 error 对象
}

func (e *UpstreamStatusError) Error() string {
	if e.bodyErr {
		return fmt.Sprintf("AI 助手端点返回错误: %s", e.Body)
	}
	return fmt.Sprintf("AI 助手端点返回非成功状态（HTTP %d）: %s", e.StatusCode, e.Body)
}

// IsToolsRejected 判断上游错误是否在声明「不支持工具调用」（回退二：降级为无工具重试）。
// 只认 HTTP 400 且错误体提及 tool/function 的上游状态错误；429/5xx/超时/鉴权失败一律不算——
// 此前按「非 max_tokens 的任何错误」判定，会把限流与网关抖动误判成不支持工具而静默降级。
// 同时排除历史结构类报错（must be a response / tool_call_id / must be followed /
// reasoning_content）：这些说明端点支持工具，只是本次 messages 形态不合规，
// 去掉 tools 重试会原样再失败一次。
func IsToolsRejected(err error) bool {
	var se *UpstreamStatusError
	if err == nil || !errors.As(err, &se) || se.StatusCode != http.StatusBadRequest {
		return false
	}
	body := strings.ToLower(se.Body)
	if !strings.Contains(body, "tool") && !strings.Contains(body, "function") {
		return false
	}
	for _, kw := range []string{"must be a response", "tool_call_id", "must be followed", "reasoning_content"} {
		if strings.Contains(body, kw) {
			return false
		}
	}
	return true
}

// IsReasoningRejected 判断上游是否在拒收 reasoning_content 字段（部分严格端点拒收未知
// 消息字段，回传思考内容会 400）。命中时剥离后重试，并由调用方记入粘性标记。
// 「必须回传 reasoning_content」（DeepSeek 思考模式）方向相反，不算：剥离只会让它再失败一次。
func IsReasoningRejected(err error) bool {
	var se *UpstreamStatusError
	if err == nil || !errors.As(err, &se) || se.StatusCode != http.StatusBadRequest {
		return false
	}
	body := strings.ToLower(se.Body)
	if !strings.Contains(body, "reasoning") {
		return false
	}
	for _, kw := range []string{"passed back", "pass back", "must be provided", "required"} {
		if strings.Contains(body, kw) {
			return false
		}
	}
	return true
}

// HasReasoningContent 消息里是否带有 reasoning_content（剥离重试只在确实带了的情况下才有意义）。
func HasReasoningContent(msgs []ChatMessage) bool {
	for i := range msgs {
		if msgs[i].ReasoningContent != "" {
			return true
		}
	}
	return false
}

// StripReasoningContent 返回剥离全部 reasoning_content 的消息副本（不改动入参）。
func StripReasoningContent(msgs []ChatMessage) []ChatMessage {
	if msgs == nil {
		return nil
	}
	out := make([]ChatMessage, len(msgs))
	copy(out, msgs)
	for i := range out {
		out[i].ReasoningContent = ""
	}
	return out
}

// reasoningRejectedEndpoints 已确认拒收 reasoning_content 的「端点|模型」集合（进程内粘性，
// 不落库：重启后最多多付一次失败请求即可重新习得）。
var reasoningRejectedEndpoints sync.Map

// RejectKey 拒收标记的键：请求端点 + 模型（同一端点换模型可能就接受，故带模型）。
func RejectKey(cfg *Config) string {
	return resolveEndpoint(cfg) + "|" + cfg.Model
}

// MarkReasoningRejected 记下该端点+模型拒收 reasoning_content：后续请求直接预剥离，省掉一次必败请求。
func MarkReasoningRejected(key string) {
	if key != "" {
		reasoningRejectedEndpoints.Store(key, true)
	}
}

// ReasoningRejected 该端点+模型是否已确认拒收 reasoning_content。
func ReasoningRejected(key string) bool {
	v, ok := reasoningRejectedEndpoints.Load(key)
	if !ok {
		return false
	}
	rejected, _ := v.(bool)
	return rejected
}

// TestConnection 用最小补全验证端点/密钥/模型可用性（非流式）。
// 失败本身是有效结果，不返回 error——由接口层原样呈现给管理员。
func (c *Client) TestConnection(ctx context.Context) *ConnTestResult {
	res := &ConnTestResult{Model: c.model}
	start := time.Now()
	content, usage, err := c.chatOnce(ctx, []ChatMessage{
		{Role: "user", Content: "连通性测试，请回复：ok"},
	}, 16, 0)
	res.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.OK = true
	res.TokensUsed = usage.TotalTokens
	res.Reply = content
	return res
}

// chatOnce 非流式单次补全。
func (c *Client) chatOnce(ctx context.Context, messages []ChatMessage, maxTokens int, temperature float64) (string, Usage, error) {
	var zero Usage
	reqBody := chatRequest{
		Model:       c.model,
		Messages:    messages,
		MaxTokens:   maxTokens,
		Temperature: temperature,
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", zero, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", zero, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return "", zero, gerror.Wrap(err, "调用 AI 助手端点失败")
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", zero, gerror.Wrap(err, "读取 AI 助手响应失败")
	}
	var parsed chatResponse
	_ = json.Unmarshal(raw, &parsed)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := parsed.Error.Message
		if msg == "" {
			msg = truncateForLog(string(raw), 200)
		}
		return "", zero, &UpstreamStatusError{StatusCode: resp.StatusCode, Body: msg}
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", zero, &UpstreamStatusError{StatusCode: resp.StatusCode, Body: parsed.Error.Message, bodyErr: true}
	}
	if len(parsed.Choices) == 0 {
		return "", zero, gerror.Newf("AI 助手端点响应缺少 choices（HTTP %d）", resp.StatusCode)
	}
	return parsed.Choices[0].Message.Content, parsed.Usage, nil
}

// readErrMessage 读取错误响应体的 message（容错非 JSON 响应，如网关 HTML 错误页）。
func readErrMessage(r io.Reader) string {
	raw, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return ""
	}
	var parsed struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &parsed) == nil {
		if parsed.Error != nil && parsed.Error.Message != "" {
			return parsed.Error.Message
		}
		if parsed.Message != "" {
			return parsed.Message
		}
	}
	return truncateForLog(string(raw), 200)
}

// truncateForLog 供错误信息截断原文片段（按字符截，避免中文乱码）。
func truncateForLog(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "…"
}

// String 供日志输出的脱敏摘要。
func (c *Client) String() string {
	key := ""
	if c.apiKey != "" {
		key = fmt.Sprintf("key(%d chars)", len(c.apiKey))
	}
	return fmt.Sprintf("AssistantClient{endpoint=%s model=%s %s}", c.endpoint, c.model, key)
}
