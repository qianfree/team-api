package aiassistant

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newTestClient 构造指向 mock 上游的客户端。
func newTestClient(t *testing.T, mode, path string, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	cfg := defaultConfig()
	cfg.BaseURL = srv.URL + path
	cfg.EndpointMode = mode
	cfg.APIKey = "sk-test"
	cfg.Model = "test-model"
	return NewClient(cfg)
}

// TestChatStreamDeltas 流式分片解析：delta 逐段回调、[DONE] 终止、usage 采集；
// 无工具的请求不携带 tools / tool_choice（严格端点见到无 tools 的 tool_choice 会 400）。
func TestChatStreamDeltas(t *testing.T) {
	var gotReq map[string]json.RawMessage
	client := newTestClient(t, EndpointModeBase, "", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			t.Errorf("base 模式应拼接 /chat/completions，得到 %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("缺少鉴权头")
		}
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n\n"))
		_, _ = w.Write([]byte(": keepalive\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":2,\"total_tokens\":12}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	})

	var got strings.Builder
	res, err := client.ChatStream(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, 100, 0.5, nil, func(delta string) {
		got.WriteString(delta)
	}, nil, nil)
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if got.String() != "你好" {
		t.Fatalf("增量不符: %q", got.String())
	}
	if res.Usage.TotalTokens != 12 {
		t.Fatalf("usage 不符: %+v", res.Usage)
	}
	for _, key := range []string{"tools", "tool_choice"} {
		if _, ok := gotReq[key]; ok {
			t.Fatalf("无工具请求不应携带 %s: %s", key, gotReq[key])
		}
	}
}

// TestChatStreamNoDoneFlag 流未发 [DONE] 自然结束（部分兼容端点形态）。
func TestChatStreamNoDoneFlag(t *testing.T) {
	client := newTestClient(t, EndpointModeBase, "", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n"))
	})
	var got strings.Builder
	if _, err := client.ChatStream(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, 0, 0, nil, func(s string) { got.WriteString(s) }, nil, nil); err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if got.String() != "ok" {
		t.Fatalf("增量不符: %q", got.String())
	}
}

// TestChatStreamHTTPError 上游非 2xx：错误信息带状态码与 message，且为可按状态码分类的类型化错误。
func TestChatStreamHTTPError(t *testing.T) {
	client := newTestClient(t, EndpointModeBase, "", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	})
	_, err := client.ChatStream(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, 0, 0, nil, nil, nil, nil)
	if err == nil {
		t.Fatal("应报错")
	}
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "invalid api key") {
		t.Fatalf("错误信息不符: %v", err)
	}
	var se *UpstreamStatusError
	if !errors.As(err, &se) || se.StatusCode != 401 || se.Body != "invalid api key" {
		t.Fatalf("应为 *UpstreamStatusError（401），得到 %#v", err)
	}
}

// TestChatOnceErrorInBody 2xx 但响应体带 error 对象（少数兼容端点形态）：文案沿用历史前缀，
// 同时保留真实状态码供分类。
func TestChatOnceErrorInBody(t *testing.T) {
	client := newTestClient(t, EndpointModeBase, "", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":{"message":"quota exceeded"}}`))
	})
	res := client.TestConnection(context.Background())
	if res.OK || res.Error != "AI 助手端点返回错误: quota exceeded" {
		t.Fatalf("结果不符: %+v", res)
	}
	_, _, err := client.chatOnce(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, 16, 0)
	var se *UpstreamStatusError
	if !errors.As(err, &se) || se.StatusCode != 200 {
		t.Fatalf("应为 *UpstreamStatusError（200），得到 %#v", err)
	}
}

// TestClientFullEndpointMode full 模式端点原样使用（不拼接路径）。
func TestClientFullEndpointMode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/custom/path" {
			t.Errorf("full 模式应原样请求，得到 %s", r.URL.Path)
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()
	cfg := defaultConfig()
	cfg.BaseURL = srv.URL + "/custom/path"
	cfg.EndpointMode = EndpointModeFull
	_, err := NewClient(cfg).ChatStream(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, 0, 0, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
}

// TestTestConnection 连通性测试成功路径。
func TestTestConnection(t *testing.T) {
	client := newTestClient(t, EndpointModeBase, "", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}],"usage":{"total_tokens":8}}`))
	})
	res := client.TestConnection(context.Background())
	if !res.OK || res.Reply != "ok" || res.TokensUsed != 8 {
		t.Fatalf("结果不符: %+v", res)
	}
}

// TestChatStreamReasoning 推理型模型：思考内容走 onReasoning，正文走 onDelta，
// 两条通道互不混入（前端据此渲染「思考过程」折叠块）。
func TestChatStreamReasoning(t *testing.T) {
	client := newTestClient(t, EndpointModeBase, "", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"先看契约\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"reasoning\":\"再动手\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"好了\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	})

	var think, body strings.Builder
	_, err := client.ChatStream(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, 100, 0.5, nil,
		func(s string) { body.WriteString(s) }, func(s string) { think.WriteString(s) }, nil)
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if think.String() != "先看契约再动手" {
		t.Fatalf("思考增量不符: %q", think.String())
	}
	if body.String() != "好了" {
		t.Fatalf("正文增量不符: %q", body.String())
	}
}

// TestChatStreamFinishReason 截断信号：finish_reason=length 必须被采集，
// 上层据此发 truncated 事件（否则截断的代码会被当成完整代码校验/展示）。
func TestChatStreamFinishReason(t *testing.T) {
	client := newTestClient(t, EndpointModeBase, "", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"const a =\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"length\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	})
	res, err := client.ChatStream(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, 4096, 0.2, nil, func(string) {}, nil, nil)
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if !res.Truncated() {
		t.Fatalf("应识别为截断，finish_reason=%q", res.FinishReason)
	}
}

// TestIsMaxTokensRejected 上游拒绝 max_tokens 的识别（用于回退重试）。
func TestIsMaxTokensRejected(t *testing.T) {
	cases := map[string]bool{
		"AI 助手端点返回非成功状态（HTTP 400）: max_tokens is too large":                     true,
		"AI 助手端点返回非成功状态（HTTP 400）: This model's maximum context length is 8192": true,
		"AI 助手端点返回非成功状态（HTTP 401）: invalid api key":                             false,
		"context canceled": false,
	}
	for msg, want := range cases {
		if got := IsMaxTokensRejected(errors.New(msg)); got != want {
			t.Fatalf("%q => %v, want %v", msg, got, want)
		}
	}
	if IsMaxTokensRejected(nil) {
		t.Fatal("nil 不应判定为拒绝")
	}
}

// TestIsToolsRejected 只有「HTTP 400 + 错误体指向 tool/function」才算端点不支持工具；
// 限流/网关抖动/超时/历史结构类报错一律不算（历史结构错误说明端点支持工具，去掉工具重试会原样再失败）。
func TestIsToolsRejected(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"429 限流", &UpstreamStatusError{StatusCode: 429, Body: "rate limit"}, false},
		{"502 网关抖动", &UpstreamStatusError{StatusCode: 502, Body: "bad gateway"}, false},
		{"明确不支持 tools", &UpstreamStatusError{StatusCode: 400, Body: "tools is not supported for this model"}, true},
		{"tool_choice 取值被拒", &UpstreamStatusError{StatusCode: 400, Body: "Invalid value for 'tool_choice'"}, true},
		{"孤儿 tool 属历史结构错误", &UpstreamStatusError{StatusCode: 400, Body: "messages with role 'tool' must be a response to a preceding message with 'tool_calls'"}, false},
		{"缺 reasoning_content 回传属历史结构错误", &UpstreamStatusError{StatusCode: 400, Body: "reasoning_content must be passed back"}, false},
		{"非上游状态错误", errors.New("context deadline exceeded"), false},
		{"nil", nil, false},
	}
	for _, c := range cases {
		if got := IsToolsRejected(c.err); got != c.want {
			t.Fatalf("%s: IsToolsRejected => %v, want %v", c.name, got, c.want)
		}
	}
}

// TestIsReasoningRejected 只有「HTTP 400 + 错误体提及 reasoning」才算端点拒收思考内容字段。
func TestIsReasoningRejected(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"拒收未知字段", &UpstreamStatusError{StatusCode: 400, Body: "Unrecognized request argument: reasoning_content"}, true},
		{"工具不支持与思考无关", &UpstreamStatusError{StatusCode: 400, Body: "tools is not supported"}, false},
		{"500 提及 reasoning 也不算", &UpstreamStatusError{StatusCode: 500, Body: "reasoning"}, false},
		// DeepSeek 思考模式的要求方向相反（要多传而不是不传），剥离重试只会再失败一次
		{"要求必须回传（方向相反）", &UpstreamStatusError{StatusCode: 400, Body: "The `reasoning_content` in the thinking mode must be passed back to the API"}, false},
		{"要求必须提供（方向相反）", &UpstreamStatusError{StatusCode: 400, Body: "reasoning_content is required in thinking mode"}, false},
		{"nil", nil, false},
	}
	for _, c := range cases {
		if got := IsReasoningRejected(c.err); got != c.want {
			t.Fatalf("%s: IsReasoningRejected => %v, want %v", c.name, got, c.want)
		}
	}
}

// TestHasReasoningContent 剥离重试的前置守卫：只有请求确实带了思考内容才值得剥。
func TestHasReasoningContent(t *testing.T) {
	if HasReasoningContent(nil) || HasReasoningContent([]ChatMessage{{Role: "assistant", Content: "x"}}) {
		t.Fatal("没有 reasoning_content 时应为 false")
	}
	if !HasReasoningContent([]ChatMessage{
		{Role: "user", Content: "x"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "c1"}}, ReasoningContent: "想"},
	}) {
		t.Fatal("带有 reasoning_content 时应为 true")
	}
}

// TestReasoningRejectedSticky 拒收标记按「端点|模型」粘性保存，未标记的键返回 false。
func TestReasoningRejectedSticky(t *testing.T) {
	cfg := &Config{BaseURL: "https://api.example.com/v1/", EndpointMode: EndpointModeBase, Model: "m1"}
	key := RejectKey(cfg)
	if key != "https://api.example.com/v1/chat/completions|m1" {
		t.Fatalf("RejectKey 不符: %s", key)
	}
	if ReasoningRejected(key) {
		t.Fatal("未标记不应判定为拒收")
	}
	MarkReasoningRejected(key)
	if !ReasoningRejected(key) {
		t.Fatal("标记后应判定为拒收")
	}
	// 换模型是另一个键
	if ReasoningRejected(RejectKey(&Config{BaseURL: cfg.BaseURL, EndpointMode: EndpointModeBase, Model: "m2"})) {
		t.Fatal("不同模型不应共享标记")
	}
}

// toolByName 按函数名取内置工具定义（工具集后续会增删/重排，测试不依赖下标）。
func toolByName(t *testing.T, name string) ToolDef {
	t.Helper()
	for _, tool := range PluginCodeTools {
		if tool.Function.Name == name {
			return tool
		}
	}
	t.Fatalf("PluginCodeTools 中不存在工具 %q", name)
	return ToolDef{}
}

// TestChatStreamToolCalls 流式工具调用：分片聚合（id/name 首片、arguments 逐片拼接）、
// 多调用按 index 排序、finish_reason=tool_calls 采集、onToolDelta 增量回调、
// 请求体携带 tools 定义（agent loop 的必备链路）。
func TestChatStreamToolCalls(t *testing.T) {
	var gotReq struct {
		Tools []struct {
			Type     string `json:"type"`
			Function struct {
				Name       string `json:"name"`
				Parameters struct {
					Type string `json:"type"`
				} `json:"parameters"`
			} `json:"function"`
		} `json:"tools"`
		ToolChoice string `json:"tool_choice"`
	}
	client := newTestClient(t, EndpointModeBase, "", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.Header().Set("Content-Type", "text/event-stream")
		// 工具调用分片（OpenAI 流式形态）：首片带 id/name，arguments 逐片拼接
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_a","type":"function","function":{"name":"write_code","arguments":""}}]}}]}` + "\n\n"))
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"code\":\"// he"}}]}}]}` + "\n\n"))
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"llo\"}"}}]}}]}` + "\n\n"))
		// 第二个调用（index 1）
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"tool_calls":[{"index":1,"id":"call_b","type":"function","function":{"name":"validate_code","arguments":"{}"}}]}}]}` + "\n\n"))
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	})

	tools := []ToolDef{toolByName(t, "write_code"), toolByName(t, "validate_code")}
	type delta struct {
		index          int
		id, name, args string
	}
	var deltas []delta
	res, err := client.ChatStream(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, 4096, 0.2,
		tools, nil, nil, func(index int, id, name, argsDelta string) {
			deltas = append(deltas, delta{index, id, name, argsDelta})
		})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if res.FinishReason != FinishReasonToolCalls {
		t.Fatalf("finish_reason 应为 tool_calls，得到 %q", res.FinishReason)
	}
	if len(res.ToolCalls) != 2 {
		t.Fatalf("应聚合出 2 个工具调用，得到 %d", len(res.ToolCalls))
	}
	a, b := res.ToolCalls[0], res.ToolCalls[1]
	if a.ID != "call_a" || a.Function == nil || a.Function.Name != "write_code" || a.Function.Arguments != `{"code":"// hello"}` {
		t.Fatalf("第一个调用聚合异常: %+v", a)
	}
	if b.ID != "call_b" || b.Function.Name != "validate_code" || b.Function.Arguments != "{}" {
		t.Fatalf("第二个调用聚合异常: %+v", b)
	}
	if len(deltas) != 4 || deltas[0].name != "write_code" || deltas[0].id != "call_a" || deltas[3].name != "validate_code" {
		t.Fatalf("增量回调异常: %+v", deltas)
	}
	if len(gotReq.Tools) != 2 || gotReq.Tools[0].Function.Name != "write_code" || gotReq.Tools[0].Function.Parameters.Type != "object" {
		t.Fatalf("请求未携带 tools 定义: %+v", gotReq.Tools)
	}
	if gotReq.ToolChoice != "auto" {
		t.Fatalf("tool_choice 应为 auto: %q", gotReq.ToolChoice)
	}
}

// TestChatStreamReasoningContentSerialized assistant 消息的 reasoning_content 非空才出协议：
// 空值不出键（omitempty），严格端点不会因为空字段被判 400。
func TestChatStreamReasoningContentSerialized(t *testing.T) {
	var gotMsgs []map[string]json.RawMessage
	client := newTestClient(t, EndpointModeBase, "", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []map[string]json.RawMessage `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotMsgs = req.Messages
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	})
	_, err := client.ChatStream(context.Background(), []ChatMessage{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "a", ReasoningContent: "abc"},
		{Role: "assistant", Content: "b"},
	}, 0, 0, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if len(gotMsgs) != 3 {
		t.Fatalf("请求消息数不符: %d", len(gotMsgs))
	}
	if got := string(gotMsgs[1]["reasoning_content"]); got != `"abc"` {
		t.Fatalf("reasoning_content 应序列化为 \"abc\"，得到 %s", got)
	}
	if _, ok := gotMsgs[2]["reasoning_content"]; ok {
		t.Fatalf("空 reasoning_content 不应出键: %v", gotMsgs[2])
	}
}

// TestChatStreamIdleTimeout 上游发出一帧后卡死：空闲超时到点即取消读流并返回错误
// （不设整体超时，慢生成不受影响，见其它用例）。
func TestChatStreamIdleTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done() // 模拟卡死：发了一帧后再无新内容，直到客户端断开
	}))
	defer srv.Close()

	cfg := defaultConfig()
	cfg.BaseURL = srv.URL
	cfg.EndpointMode = EndpointModeBase
	cfg.TimeoutMs = 300
	client := NewClient(cfg)

	type outcome struct {
		res *StreamResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := client.ChatStream(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, 0, 0, nil, nil, nil, nil)
		done <- outcome{res, err}
	}()
	select {
	case o := <-done:
		if o.err == nil {
			t.Fatal("空闲超时后应返回错误")
		}
		if o.res == nil {
			t.Fatal("出错时也应返回非 nil 的 StreamResult")
		}
		// 必须能与「客户端断开」（同为 context canceled）区分：否则 handler 的断连过滤会吞掉日志
		if !strings.Contains(o.err.Error(), "空闲超时") {
			t.Fatalf("错误文案应说明是空闲超时，得到: %v", o.err)
		}
		if errors.Is(o.err, context.Canceled) {
			t.Fatal("空闲超时错误不应被识别为 context.Canceled")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ChatStream 未在空闲超时后返回（疑似未生效）")
	}
}
