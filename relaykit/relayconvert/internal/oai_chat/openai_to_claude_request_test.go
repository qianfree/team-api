package oai_chat

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/qianfree/team-api/relaykit/dto"
	"github.com/qianfree/team-api/relaykit/relayconvert"
	"github.com/qianfree/team-api/relaykit/relayconvert/convmeta"
	"github.com/qianfree/team-api/relaykit/types"
)

func TestOpenAIToClaudeRequestConverter_Metadata(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}

	if converter.ID() != relayconvert.ConverterOpenAIChatToClaudeMessages {
		t.Errorf("ID() = %q, want %q", converter.ID(), relayconvert.ConverterOpenAIChatToClaudeMessages)
	}

	if converter.From() != types.RelayFormatOpenAI {
		t.Errorf("From() = %q, want %q", converter.From(), types.RelayFormatOpenAI)
	}

	if converter.To() != types.RelayFormatClaude {
		t.Errorf("To() = %q, want %q", converter.To(), types.RelayFormatClaude)
	}

	if converter.Quality() != relayconvert.RequestConverterQualityFair {
		t.Errorf("Quality() = %q, want %q", converter.Quality(), relayconvert.RequestConverterQualityFair)
	}
}

func TestOpenAIToClaudeRequestConverter_BasicConversion(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}
	ctx := context.Background()

	maxTokens := 1024
	stream := true
	openaiReq := &dto.GeneralOpenAIRequest{
		Model:     "gpt-4",
		MaxTokens: &maxTokens,
		Stream:    &stream,
		Messages: []dto.Message{
			{
				Role:    "user",
				Content: "Hello, Claude!",
			},
		},
	}

	info := &mockMeta{
		upstreamModel: "claude-3-opus-20240229",
	}

	result, err := converter.ConvertRequest(ctx, info, openaiReq)
	if err != nil {
		t.Fatalf("ConvertRequest failed: %v", err)
	}

	claudeReq, ok := result.(*dto.ClaudeRequest)
	if !ok {
		t.Fatalf("Expected *dto.ClaudeRequest, got %T", result)
	}

	if claudeReq.Model != "claude-3-opus-20240229" {
		t.Errorf("Model = %q, want %q", claudeReq.Model, "claude-3-opus-20240229")
	}

	if claudeReq.Stream == nil || !*claudeReq.Stream {
		t.Error("Expected Stream = true")
	}

	if claudeReq.MaxTokens == nil || *claudeReq.MaxTokens != 1024 {
		t.Errorf("MaxTokens = %v, want 1024", claudeReq.MaxTokens)
	}

	if len(claudeReq.Messages) != 1 {
		t.Fatalf("Expected 1 message, got %d", len(claudeReq.Messages))
	}

	if claudeReq.Messages[0].Role != "user" {
		t.Errorf("Message role = %q, want %q", claudeReq.Messages[0].Role, "user")
	}

	blocks, ok := claudeReq.Messages[0].Content.([]dto.ClaudeContentBlock)
	if !ok {
		t.Fatalf("Expected []ClaudeContentBlock, got %T", claudeReq.Messages[0].Content)
	}

	if len(blocks) != 1 || blocks[0].Type != "text" || *blocks[0].Text != "Hello, Claude!" {
		t.Errorf("Unexpected message content: %+v", blocks)
	}
}

func TestOpenAIToClaudeRequestConverter_SystemMessages(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}
	ctx := context.Background()

	maxTokens := 1024
	openaiReq := &dto.GeneralOpenAIRequest{
		Model:     "gpt-4",
		MaxTokens: &maxTokens,
		Messages: []dto.Message{
			{
				Role:    "system",
				Content: "You are a helpful assistant.",
			},
			{
				Role:    "system",
				Content: "Answer concisely.",
			},
			{
				Role:    "user",
				Content: "Hi",
			},
		},
	}

	info := &mockMeta{upstreamModel: "claude-3-opus-20240229"}

	result, err := converter.ConvertRequest(ctx, info, openaiReq)
	if err != nil {
		t.Fatalf("ConvertRequest failed: %v", err)
	}

	claudeReq := result.(*dto.ClaudeRequest)

	expectedSystem := "You are a helpful assistant.\n\nAnswer concisely."
	if claudeReq.System != expectedSystem {
		t.Errorf("System = %q, want %q", claudeReq.System, expectedSystem)
	}

	if len(claudeReq.Messages) != 1 {
		t.Errorf("Expected 1 user message, got %d", len(claudeReq.Messages))
	}
}

func TestOpenAIToClaudeRequestConverter_ToolCalls(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}
	ctx := context.Background()

	maxTokens := 1024
	parameters := json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}}}`)

	openaiReq := &dto.GeneralOpenAIRequest{
		Model:     "gpt-4",
		MaxTokens: &maxTokens,
		Tools: []dto.Tool{
			{
				Type: "function",
				Function: dto.FunctionDef{
					Name:        "get_weather",
					Description: "Get weather",
					Parameters:  parameters,
				},
			},
		},
		ToolChoice: "auto",
		Messages: []dto.Message{
			{
				Role:    "user",
				Content: "What's the weather?",
			},
			{
				Role:    "assistant",
				Content: "",
				ToolCalls: []dto.ToolCall{
					{
						ID:   "call_123",
						Type: "function",
						Function: dto.FunctionCall{
							Name:      "get_weather",
							Arguments: `{"city":"San Francisco"}`,
						},
					},
				},
			},
			{
				Role:       "tool",
				Content:    "Sunny, 72°F",
				ToolCallID: "call_123",
			},
		},
	}

	info := &mockMeta{upstreamModel: "claude-3-opus-20240229"}

	result, err := converter.ConvertRequest(ctx, info, openaiReq)
	if err != nil {
		t.Fatalf("ConvertRequest failed: %v", err)
	}

	claudeReq := result.(*dto.ClaudeRequest)

	// 校验 tools
	if len(claudeReq.Tools) != 1 {
		t.Fatalf("Expected 1 tool, got %d", len(claudeReq.Tools))
	}

	if claudeReq.Tools[0].Name != "get_weather" {
		t.Errorf("Tool name = %q, want %q", claudeReq.Tools[0].Name, "get_weather")
	}

	// 校验 tool_choice
	toolChoice, ok := claudeReq.ToolChoice.(map[string]any)
	if !ok {
		t.Fatalf("Expected map[string]any for ToolChoice, got %T", claudeReq.ToolChoice)
	}

	if toolChoice["type"] != "auto" {
		t.Errorf("ToolChoice type = %q, want %q", toolChoice["type"], "auto")
	}

	// 校验 messages：user、带 tool_use 的 assistant、带 tool_result 的 user
	if len(claudeReq.Messages) != 3 {
		t.Fatalf("Expected 3 messages, got %d", len(claudeReq.Messages))
	}

	// assistant 消息应包含 tool_use block
	assistantBlocks, ok := claudeReq.Messages[1].Content.([]dto.ClaudeContentBlock)
	if !ok {
		t.Fatalf("Expected []ClaudeContentBlock for assistant, got %T", claudeReq.Messages[1].Content)
	}

	foundToolUse := false
	for _, block := range assistantBlocks {
		if block.Type == "tool_use" {
			foundToolUse = true
			if block.Name != "get_weather" {
				t.Errorf("Tool use name = %q, want %q", block.Name, "get_weather")
			}
		}
	}

	if !foundToolUse {
		t.Error("Expected tool_use block in assistant message")
	}

	// tool 结果消息的 role 应为 user，并包含 tool_result block
	if claudeReq.Messages[2].Role != "user" {
		t.Errorf("Tool result message role = %q, want %q", claudeReq.Messages[2].Role, "user")
	}

	toolResultBlocks, ok := claudeReq.Messages[2].Content.([]dto.ClaudeContentBlock)
	if !ok {
		t.Fatalf("Expected []ClaudeContentBlock for tool result, got %T", claudeReq.Messages[2].Content)
	}

	if len(toolResultBlocks) != 1 || toolResultBlocks[0].Type != "tool_result" {
		t.Errorf("Expected single tool_result block, got %+v", toolResultBlocks)
	}

	if toolResultBlocks[0].ToolUseID != "call_123" {
		t.Errorf("ToolUseID = %q, want %q", toolResultBlocks[0].ToolUseID, "call_123")
	}
}

func TestOpenAIToClaudeRequestConverter_MaxTokensDefault(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}
	ctx := context.Background()

	openaiReq := &dto.GeneralOpenAIRequest{
		Model:     "gpt-4",
		MaxTokens: nil, // 不提供 max_tokens
		Messages: []dto.Message{
			{Role: "user", Content: "Test"},
		},
	}

	t.Run("with default available", func(t *testing.T) {
		info := &mockMeta{
			upstreamModel: "claude-3-opus-20240229",
			opts: &convmeta.Options{
				Claude: convmeta.ClaudeOptions{
					DefaultMaxTokens: func(modelName string) int {
						defaults := map[string]int{
							"claude-3-opus-20240229": 4096,
						}
						return defaults[modelName]
					},
				},
			},
		}

		result, err := converter.ConvertRequest(ctx, info, openaiReq)
		if err != nil {
			t.Fatalf("ConvertRequest failed: %v", err)
		}

		claudeReq := result.(*dto.ClaudeRequest)

		if claudeReq.MaxTokens == nil || *claudeReq.MaxTokens != 4096 {
			t.Errorf("MaxTokens = %v, want 4096", claudeReq.MaxTokens)
		}
	})

	t.Run("without default", func(t *testing.T) {
		info := &mockMeta{
			upstreamModel: "claude-3-opus-20240229",
		}

		_, err := converter.ConvertRequest(ctx, info, openaiReq)
		if err == nil {
			t.Error("Expected error when max_tokens not provided and no default available")
		}
	})
}

func TestOpenAIToClaudeRequestConverter_MaxCompletionTokensFallback(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}
	ctx := context.Background()

	mct := 1234
	openaiReq := &dto.GeneralOpenAIRequest{
		Model:               "gpt-5",
		MaxTokens:           nil, // 只带 max_completion_tokens（OpenAI 推理模型族标准形态）
		MaxCompletionTokens: &mct,
		Messages: []dto.Message{
			{Role: "user", Content: "Test"},
		},
	}
	info := &mockMeta{
		upstreamModel: "claude-sonnet-4-5",
		opts: &convmeta.Options{
			Claude: convmeta.ClaudeOptions{
				DefaultMaxTokens: func(string) int { return 4096 },
			},
		},
	}

	result, err := converter.ConvertRequest(ctx, info, openaiReq)
	if err != nil {
		t.Fatalf("ConvertRequest failed: %v", err)
	}

	claudeReq := result.(*dto.ClaudeRequest)
	if claudeReq.MaxTokens == nil || *claudeReq.MaxTokens != 1234 {
		t.Errorf("MaxTokens = %v, want 1234（max_completion_tokens 不得被默认值顶替）", claudeReq.MaxTokens)
	}
}

func TestOpenAIToClaudeRequestConverter_ToolChoiceVariants(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}
	ctx := context.Background()

	maxTokens := 1024
	parameters := json.RawMessage(`{"type":"object"}`)

	tests := []struct {
		name         string
		toolChoice   any
		expectedType string
		expectedName string
		expectNil    bool
	}{
		{
			name:         "auto",
			toolChoice:   "auto",
			expectedType: "auto",
		},
		{
			name:         "required",
			toolChoice:   "required",
			expectedType: "any",
		},
		{
			name:       "none",
			toolChoice: "none",
			expectNil:  true,
		},
		{
			name: "specific function",
			toolChoice: map[string]any{
				"type": "function",
				"function": map[string]any{
					"name": "get_weather",
				},
			},
			expectedType: "tool",
			expectedName: "get_weather",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			openaiReq := &dto.GeneralOpenAIRequest{
				Model:     "gpt-4",
				MaxTokens: &maxTokens,
				Tools: []dto.Tool{
					{
						Type: "function",
						Function: dto.FunctionDef{
							Name:       "get_weather",
							Parameters: parameters,
						},
					},
				},
				ToolChoice: tt.toolChoice,
				Messages: []dto.Message{
					{Role: "user", Content: "Test"},
				},
			}

			info := &mockMeta{upstreamModel: "claude-3-opus-20240229"}

			result, err := converter.ConvertRequest(ctx, info, openaiReq)
			if err != nil {
				t.Fatalf("ConvertRequest failed: %v", err)
			}

			claudeReq := result.(*dto.ClaudeRequest)

			if tt.expectNil {
				if claudeReq.ToolChoice != nil {
					t.Errorf("Expected ToolChoice to be nil, got %v", claudeReq.ToolChoice)
				}
				return
			}

			toolChoice, ok := claudeReq.ToolChoice.(map[string]any)
			if !ok {
				t.Fatalf("Expected map[string]any for ToolChoice, got %T", claudeReq.ToolChoice)
			}

			if toolChoice["type"] != tt.expectedType {
				t.Errorf("ToolChoice type = %q, want %q", toolChoice["type"], tt.expectedType)
			}

			if tt.expectedName != "" {
				if toolChoice["name"] != tt.expectedName {
					t.Errorf("ToolChoice name = %q, want %q", toolChoice["name"], tt.expectedName)
				}
			}
		})
	}
}

func TestOpenAIToClaudeRequestConverter_MultiModalContent(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}
	ctx := context.Background()

	maxTokens := 1024
	openaiReq := &dto.GeneralOpenAIRequest{
		Model:     "gpt-4-vision",
		MaxTokens: &maxTokens,
		Messages: []dto.Message{
			{
				Role: "user",
				Content: []dto.ContentPart{
					{
						Type: "text",
						Text: "What's in this image?",
					},
					{
						Type: "image_url",
						ImageURL: &dto.ImageURL{
							URL: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAUA",
						},
					},
				},
			},
		},
	}

	info := &mockMeta{upstreamModel: "claude-3-opus-20240229"}

	result, err := converter.ConvertRequest(ctx, info, openaiReq)
	if err != nil {
		t.Fatalf("ConvertRequest failed: %v", err)
	}

	claudeReq := result.(*dto.ClaudeRequest)

	if len(claudeReq.Messages) != 1 {
		t.Fatalf("Expected 1 message, got %d", len(claudeReq.Messages))
	}

	blocks, ok := claudeReq.Messages[0].Content.([]dto.ClaudeContentBlock)
	if !ok {
		t.Fatalf("Expected []ClaudeContentBlock, got %T", claudeReq.Messages[0].Content)
	}

	if len(blocks) != 2 {
		t.Fatalf("Expected 2 blocks, got %d", len(blocks))
	}

	if blocks[0].Type != "text" || *blocks[0].Text != "What's in this image?" {
		t.Errorf("First block: type=%q text=%q", blocks[0].Type, *blocks[0].Text)
	}

	if blocks[1].Type != "image" {
		t.Errorf("Second block type = %q, want %q", blocks[1].Type, "image")
	}

	if blocks[1].Source == nil {
		t.Error("Expected Source to be set for image block")
	}
}

// mockMeta 实现用于测试的 convmeta.Meta 接口
type mockMeta struct {
	upstreamModel string
	originModel   string
	opts          *convmeta.Options
}

func (m *mockMeta) GetUpstreamModelName() string {
	return m.upstreamModel
}

func (m *mockMeta) GetOriginModelName() string {
	if m.originModel != "" {
		return m.originModel
	}
	return "gpt-4"
}

func (m *mockMeta) GetOptions() *convmeta.Options {
	if m.opts != nil {
		return m.opts
	}
	return &convmeta.Options{}
}

func (m *mockMeta) HasChannelMeta() bool {
	return true
}

func (m *mockMeta) GetChannelID() int {
	return 0
}

func (m *mockMeta) GetChannelType() int {
	return 0
}

func (m *mockMeta) GetIsStream() bool {
	return false
}

func (m *mockMeta) GetReasoningEffort() string {
	return ""
}

func (m *mockMeta) SetReasoningEffort(effort string) {
}

func (m *mockMeta) GetEstimatePromptTokens() int {
	return 0
}

func (m *mockMeta) EnsureClaudeConvertInfo() *convmeta.ClaudeConvertInfo {
	return &convmeta.ClaudeConvertInfo{}
}

func (m *mockMeta) GetSendResponseCount() int {
	return 0
}

func (m *mockMeta) IncrSendResponseCount() {
}

func (m *mockMeta) AppendRequestConversion(format types.RelayFormat) {
}

func (m *mockMeta) ConvOptions() *convmeta.Options {
	return m.GetOptions()
}

// TestOpenAIToClaudeRequestConverter_WebSearchOptions chat 的 web_search_options
// 必须还原为 claude 原生 web_search 工具——它是 Responses→OpenAI→Claude 链上
// 服务端搜索能力的中间载体（codex 的 web_search 工具依赖这条链触达 claude 渠道）。
func TestOpenAIToClaudeRequestConverter_WebSearchOptions(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}
	opts := json.RawMessage(`{"search_context_size":"medium"}`)
	out, err := converter.ConvertRequest(context.Background(), &convmeta.Values{}, &dto.GeneralOpenAIRequest{
		Model:            "claude-sonnet-5",
		Messages:         []dto.Message{{Role: "user", Content: "今天有什么新闻"}},
		MaxTokens:        intPtr(4096),
		WebSearchOptions: opts,
	})
	if err != nil {
		t.Fatalf("ConvertRequest: %v", err)
	}
	claudeReq, ok := out.(*dto.ClaudeRequest)
	if !ok {
		t.Fatalf("输出类型 %T", out)
	}
	found := false
	for _, tool := range claudeReq.Tools {
		if tool.Type == "web_search_20250305" && tool.Name == "web_search" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("web_search_options 应还原为 claude 原生 web_search 工具，实际 tools: %+v", claudeReq.Tools)
	}
}

// 无参函数工具转换后必须携带 input_schema：Claude 的 custom tool 要求该字段必填。
func TestOpenAIToClaudeRequestConverter_ToolWithoutParameters(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}
	maxTokens := 1024
	openaiReq := &dto.GeneralOpenAIRequest{
		Model:     "gpt-4",
		MaxTokens: &maxTokens,
		Messages:  []dto.Message{{Role: "user", Content: "现在几点"}},
		Tools: []dto.Tool{{
			Type:     "function",
			Function: dto.FunctionDef{Name: "get_current_time", Description: "无参数"},
		}},
	}

	result, err := converter.ConvertRequest(context.Background(), &mockMeta{upstreamModel: "claude-3-opus-20240229"}, openaiReq)
	if err != nil {
		t.Fatalf("ConvertRequest error: %v", err)
	}

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var body struct {
		Tools []map[string]any `json:"tools"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if len(body.Tools) != 1 {
		t.Fatalf("got %d tools, want 1: %s", len(body.Tools), data)
	}
	if _, ok := body.Tools[0]["input_schema"]; !ok {
		t.Errorf("input_schema missing in %s", data)
	}
}

// 工具全部为非 function 类型时被过滤空，tools 与 tool_choice 都不得出现在请求体中：
// 只发 tool_choice 会形成孤儿字段，被 Claude 拒绝。
func TestOpenAIToClaudeRequestConverter_AllToolsFilteredDropsToolChoice(t *testing.T) {
	converter := &OpenAIToClaudeRequestConverter{}
	maxTokens := 1024
	openaiReq := &dto.GeneralOpenAIRequest{
		Model:      "gpt-4",
		MaxTokens:  &maxTokens,
		Messages:   []dto.Message{{Role: "user", Content: "hi"}},
		Tools:      []dto.Tool{{Type: "custom", Function: dto.FunctionDef{Name: "freeform"}}},
		ToolChoice: "required",
	}

	result, err := converter.ConvertRequest(context.Background(), &mockMeta{upstreamModel: "claude-3-opus-20240229"}, openaiReq)
	if err != nil {
		t.Fatalf("ConvertRequest error: %v", err)
	}

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var body map[string]any
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if _, ok := body["tools"]; ok {
		t.Errorf("tools should be absent, got %s", data)
	}
	if _, ok := body["tool_choice"]; ok {
		t.Errorf("tool_choice should be absent without tools, got %s", data)
	}
}
