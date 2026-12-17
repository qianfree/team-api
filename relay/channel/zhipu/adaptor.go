package zhipu

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/qianfree/team-api/relay/channel/claude"
	"github.com/qianfree/team-api/relay/channel/openai"
	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/override"
)

// Adaptor 智谱 GLM 供应商适配器（V4 OpenAI 兼容接口）
type Adaptor struct {
	info *common.RelayInfo
}

func (a *Adaptor) Init(info *common.RelayInfo) {
	a.info = info
}

// GetRequestURL 构建上游请求 URL。
// 智谱 V4 API 路径为 /api/paas/v4/xxx，与标准 OpenAI 路径不同。
// Claude 协议请求走 Anthropic 兼容端点 /api/anthropic/v1/messages。
// Responses 协议走智谱独立端点 /api/v1/responses（与 chat 端点不同根，
// 由 HasNativeResponsesEndpoint 登记类型派生 SupportsResponses 置位）。
func (a *Adaptor) GetRequestURL(info *common.RelayInfo) (string, error) {
	baseURL := strings.TrimSuffix(info.ChannelMeta.BaseURL, "/")

	switch constant.RelayMode(info.RelayMode) {
	case constant.RelayModeClaudeMessages:
		return baseURL + "/api/anthropic/v1/messages", nil
	case constant.RelayModeResponses, constant.RelayModeResponsesCompact:
		// 上游原生支持 Responses 协议：直连智谱 Responses 端点
		if info.ChannelMeta.UpstreamSpeaksResponses() {
			if constant.RelayMode(info.RelayMode) == constant.RelayModeResponsesCompact {
				return baseURL + "/api/v1/responses/compact", nil
			}
			return baseURL + "/api/v1/responses", nil
		}
		// 兜底（chat-only 上游）：请求体已由 relaykit 转成 chat 格式再发送
		return baseURL + "/api/paas/v4/chat/completions", nil
	case constant.RelayModeChatCompletions:
		return baseURL + "/api/paas/v4/chat/completions", nil
	case constant.RelayModeEmbeddings:
		return baseURL + "/api/paas/v4/embeddings", nil
	case constant.RelayModeImagesGenerations:
		return baseURL + "/api/paas/v4/images/generations", nil
	default:
		return baseURL + "/api/paas/v4/chat/completions", nil
	}
}

func (a *Adaptor) SetupRequestHeader(header http.Header, info *common.RelayInfo) error {
	header.Set("Authorization", "Bearer "+info.ChannelMeta.ApiKey)

	// 透传客户端 Content-Type，无则回退 application/json
	if ct := info.RequestHeaders.Get("Content-Type"); ct != "" {
		header.Set("Content-Type", ct)
	} else {
		header.Set("Content-Type", "application/json")
	}

	// 透传客户端 Accept，流式请求回退 text/event-stream，否则 application/json
	if accept := info.RequestHeaders.Get("Accept"); accept != "" {
		header.Set("Accept", accept)
	} else if info.IsStream {
		header.Set("Accept", "text/event-stream")
	} else {
		header.Set("Accept", "application/json")
	}

	return nil
}

// ConvertRequest 转换请求体。
// Claude 入站格式直接透传到智谱 Anthropic 端点，Responses 入站保持 Responses 格式
// 仅做模型映射，其他格式先转为 OpenAI 再做 GLM 特有适配。
func (a *Adaptor) ConvertRequest(ctx context.Context, info *common.RelayInfo, requestBody []byte) (io.Reader, error) {
	// Claude 入站：透传请求体，仅做模型映射
	if info.InboundFormat == constant.RelayFormatClaude {
		return convertClaudeRequestForZhipu(requestBody, info)
	}

	// Responses 入站 + 上游原生支持：保持 Responses 格式，仅做模型映射。
	// chat-only 上游的 Responses→chat 转换已由 relaykit 接管（矩阵 Responses→OpenAI +
	// PostProcessConvertedRequest 接回 GLM 适配），该分支不可达，注册缺失时显式报错。
	if mode := constant.RelayMode(info.RelayMode); mode == constant.RelayModeResponses ||
		mode == constant.RelayModeResponsesCompact {
		if info.ChannelMeta.UpstreamSpeaksResponses() {
			return convertResponsesRequestForZhipu(requestBody, info)
		}
		return nil, constant.NewChannelError("zhipu adaptor: relaykit converter unavailable for responses inbound on chat-only channel", nil)
	}

	processed, err := postProcessRequest(requestBody, info)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(processed), nil
}

// PostProcessConvertedRequest 见 common.RequestPostProcessor：
// relaykit 完成格式转换后接回智谱私有适配（GLM 参数兼容：top_p 裁剪、图片前缀剥离）。
func (a *Adaptor) PostProcessConvertedRequest(ctx context.Context, info *common.RelayInfo, body []byte) ([]byte, error) {
	return postProcessRequest(body, info)
}

// postProcessRequest 智谱私有请求适配：请求体须已是 OpenAI chat 格式。
// 与 relaykit 通用处理重叠的部分（model / stream_options）为覆盖写同值，幂等。
func postProcessRequest(requestBody []byte, info *common.RelayInfo) ([]byte, error) {
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(requestBody, &rawMap); err != nil {
		return requestBody, nil
	}

	// GLM 特有的转换（TopP 裁剪、图片前缀剥离）
	rawMap = applyGLMCompatibility(rawMap)

	// 注入 stream_options（流式请求需要 usage 信息用于计费）
	rawMap = injectStreamOptions(rawMap, info)

	// 模型名映射
	if info.ChannelMeta.IsModelMapped {
		rawMap["model"] = json.RawMessage(`"` + info.ChannelMeta.UpstreamModelName + `"`)
	}

	result, err := json.Marshal(rawMap)
	if err != nil {
		return nil, fmt.Errorf("marshal converted request failed: %w", err)
	}
	return result, nil
}

// injectStreamOptions 为流式请求注入 stream_options:{include_usage:true}
func injectStreamOptions(rawMap map[string]json.RawMessage, info *common.RelayInfo) map[string]json.RawMessage {
	if !info.IsStream {
		return rawMap
	}
	if _, exists := rawMap["stream_options"]; !exists {
		rawMap["stream_options"] = json.RawMessage(`{"include_usage":true}`)
	}
	return rawMap
}

// applyGLMCompatibility 处理 GLM 特有的兼容性问题：TopP 上限裁剪、base64 图片前缀剥离
func applyGLMCompatibility(rawMap map[string]json.RawMessage) map[string]json.RawMessage {
	// TopP 裁剪：GLM 要求 top_p < 1.0
	if topPRaw, ok := rawMap["top_p"]; ok {
		var topP float64
		if err := json.Unmarshal(topPRaw, &topP); err == nil && topP >= 1.0 {
			rawMap["top_p"] = json.RawMessage(`0.99`)
		}
	}

	// base64 图片 URL 前缀剥离：GLM 视觉模型要求纯 base64 数据
	if messagesRaw, ok := rawMap["messages"]; ok {
		messagesBytes, changed := stripImageURLPrefixes(messagesRaw)
		if changed {
			rawMap["messages"] = messagesBytes
		}
	}

	return rawMap
}

func (a *Adaptor) DoRequest(ctx context.Context, info *common.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	reqURL, err := a.GetRequestURL(info)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, requestBody)
	if err != nil {
		return nil, fmt.Errorf("create request failed: %w", err)
	}

	if err := a.SetupRequestHeader(httpReq.Header, info); err != nil {
		return nil, fmt.Errorf("setup request header failed: %w", err)
	}

	if hdrOverrides, hdrErr := override.ApplyHeaderOverride(info); hdrErr == nil && len(hdrOverrides) > 0 {
		override.MergeHeaderOverrides(httpReq.Header, hdrOverrides)
	}

	timeout := info.ChannelMeta.Settings.GetTimeoutSeconds(info.RelayMode)

	client := common.NewPooledClient(timeout, info.ChannelMeta.Settings.UseProxy, info.IsStream)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("send request failed: %w", err)
	}

	// 请求体已完整发送，立即关闭释放资源
	if httpReq.Body != nil {
		_ = httpReq.Body.Close()
	}

	return resp, nil
}

// DoResponse 处理上游响应。
// Claude 入站委托 claude.Adaptor 原生直通；其他格式委托 openai.Adaptor。
func (a *Adaptor) DoResponse(ctx context.Context, resp *http.Response, info *common.RelayInfo, writer http.ResponseWriter) (*common.Usage, error) {
	clientFormat := info.GetOriginalClientFormat()
	if clientFormat == constant.RelayFormatClaude {
		delegate := &claude.Adaptor{}
		delegate.Init(info)
		return delegate.DoResponse(ctx, resp, info, writer)
	}

	delegate := &openai.Adaptor{}
	delegate.Init(info)
	return delegate.DoResponse(ctx, resp, info, writer)
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}

var _ common.Adaptor = (*Adaptor)(nil)

// convertClaudeRequestForZhipu 处理 Claude 入站请求的 GLM 兼容适配（模型映射）。
// Claude 协议请求体直接透传到智谱 Anthropic 兼容端点，无需格式转换。
func convertClaudeRequestForZhipu(requestBody []byte, info *common.RelayInfo) (io.Reader, error) {
	if !info.ChannelMeta.IsModelMapped {
		return bytes.NewReader(requestBody), nil
	}

	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(requestBody, &rawMap); err != nil {
		return bytes.NewReader(requestBody), nil
	}
	rawMap["model"] = json.RawMessage(`"` + info.ChannelMeta.UpstreamModelName + `"`)

	result, err := json.Marshal(rawMap)
	if err != nil {
		return bytes.NewReader(requestBody), nil
	}
	return bytes.NewReader(result), nil
}

// convertResponsesRequestForZhipu 处理 Responses 入站请求的最小改写（仅模型名映射）。
// 不注入 stream_options（Responses 流式的 usage 由 response.completed 事件携带）、
// 不做 GLM top_p/图片前缀裁剪——保持 Responses 体原样语义直发原生端点。
func convertResponsesRequestForZhipu(requestBody []byte, info *common.RelayInfo) (io.Reader, error) {
	if !info.ChannelMeta.IsModelMapped {
		return bytes.NewReader(requestBody), nil
	}

	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(requestBody, &rawMap); err != nil {
		return bytes.NewReader(requestBody), nil
	}
	rawMap["model"] = json.RawMessage(`"` + info.ChannelMeta.UpstreamModelName + `"`)

	result, err := json.Marshal(rawMap)
	if err != nil {
		return bytes.NewReader(requestBody), nil
	}
	return bytes.NewReader(result), nil
}
