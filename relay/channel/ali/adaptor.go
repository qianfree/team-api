package ali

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

// Adaptor 阿里云 DashScope 供应商适配器
type Adaptor struct {
	info *common.RelayInfo
}

func (a *Adaptor) Init(info *common.RelayInfo) {
	a.info = info
}

// GetRequestURL 构建上游请求 URL。
// Claude 协议走 Anthropic 兼容端点，OpenAI 走 compatible-mode 端点，图像生成使用独立端点。
// Responses 协议走百炼原生端点 /compatible-mode/v1/responses（HasNativeResponsesEndpoint 登记类型派生置位）。
func (a *Adaptor) GetRequestURL(info *common.RelayInfo) (string, error) {
	baseURL := normalizeBaseURL(info.ChannelMeta.BaseURL)

	switch constant.RelayMode(info.RelayMode) {
	case constant.RelayModeClaudeMessages:
		return baseURL + "/apps/anthropic/v1/messages", nil
	case constant.RelayModeResponses, constant.RelayModeResponsesCompact:
		// 上游原生支持 Responses 协议：直连百炼 compatible-mode Responses 端点
		if info.ChannelMeta.UpstreamSpeaksResponses() {
			if constant.RelayMode(info.RelayMode) == constant.RelayModeResponsesCompact {
				return baseURL + "/compatible-mode/v1/responses/compact", nil
			}
			return baseURL + "/compatible-mode/v1/responses", nil
		}
		// 兜底（chat-only 上游）：请求体已由 relaykit 转成 OpenAI chat 格式，走 chat 端点
		return baseURL + "/compatible-mode/v1/chat/completions", nil
	// Gemini 入站：矩阵已把请求体转成 OpenAI chat 格式，走 compatible-mode chat 端点
	case constant.RelayModeChatCompletions, constant.RelayModeGeminiChat:
		return baseURL + "/compatible-mode/v1/chat/completions", nil
	case constant.RelayModeCompletions:
		return baseURL + "/compatible-mode/v1/completions", nil
	case constant.RelayModeEmbeddings:
		return baseURL + "/compatible-mode/v1/embeddings", nil
	case constant.RelayModeImagesGenerations:
		// qwen-image-2.x 等同步 multimodal 模型走 multimodal-generation 端点；
		// 其余（wanx*、qwen-image 等异步族）用 image-synthesis（异步族一般已被 gate 引导到异步端点）。
		if isMultimodalImageMode(info) {
			return baseURL + "/api/v1/services/aigc/multimodal-generation/generation", nil
		}
		return baseURL + "/api/v1/services/aigc/text2image/image-synthesis", nil
	default:
		return "", fmt.Errorf("unsupported relay mode: %d", info.RelayMode)
	}
}

// SetupRequestHeader 设置上游请求头。
// 流式请求需额外添加 X-DashScope-SSE 头。
func (a *Adaptor) SetupRequestHeader(header http.Header, info *common.RelayInfo) error {
	header.Set("Authorization", "Bearer "+info.ChannelMeta.ApiKey)
	header.Set("Content-Type", "application/json")
	header.Set("Accept", "application/json")

	if info.IsStream {
		header.Set("X-DashScope-SSE", "enable")
	}

	return nil
}

// ConvertRequest 转换请求体。
// Claude 入站直接透传到 Anthropic 兼容端点，Responses 入站保持 Responses 格式仅做模型映射，
// 其他格式先转为 OpenAI 再做 DashScope 特有适配。
func (a *Adaptor) ConvertRequest(ctx context.Context, info *common.RelayInfo, requestBody []byte) (io.Reader, error) {
	// Claude 入站：仅做模型映射，不做 DashScope top_p 裁剪（Claude 格式请求体不含 top_p）
	if info.InboundFormat == constant.RelayFormatClaude {
		return convertClaudeRequest(requestBody, info)
	}

	// 同步 multimodal 图片（qwen-image-2.x）：OpenAI Images 请求体 → DashScope messages 格式
	if isMultimodalImageMode(info) {
		return convertMultimodalImageRequest(requestBody, info)
	}

	// Responses 入站 + 上游原生支持：保持 Responses 格式，仅做模型映射
	//（不做 DashScope thinking_budget 裁剪等 chat 体适配）。
	// chat-only 上游的 Responses→chat 转换已由 relaykit 接管，该分支不可达，注册缺失时显式报错。
	if mode := constant.RelayMode(info.RelayMode); mode == constant.RelayModeResponses ||
		mode == constant.RelayModeResponsesCompact {
		if info.ChannelMeta.UpstreamSpeaksResponses() {
			return convertResponsesRequest(requestBody, info)
		}
		return nil, constant.NewChannelError("ali adaptor: relaykit converter unavailable for responses inbound on chat-only channel", nil)
	}

	processed, err := postProcessRequest(requestBody, info)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(processed), nil
}

// PostProcessConvertedRequest 见 common.RequestPostProcessor：
// relaykit 完成格式转换后接回 DashScope 私有适配（按上游模型名剥离 thinking_budget）。
func (a *Adaptor) PostProcessConvertedRequest(ctx context.Context, info *common.RelayInfo, body []byte) ([]byte, error) {
	return postProcessRequest(body, info)
}

// postProcessRequest DashScope 私有请求适配：请求体须已是 OpenAI chat 格式。
func postProcessRequest(requestBody []byte, info *common.RelayInfo) ([]byte, error) {
	// DashScope 参数适配（按上游模型名剥离不支持的 thinking_budget）
	converted, err := convertRequest(requestBody, info.ChannelMeta.UpstreamModelName)
	if err != nil {
		return nil, err
	}

	// 模型名映射
	if info.ChannelMeta.IsModelMapped {
		var rawMap map[string]json.RawMessage
		if err := json.Unmarshal(converted, &rawMap); err != nil {
			return converted, nil
		}
		rawMap["model"] = json.RawMessage(`"` + info.ChannelMeta.UpstreamModelName + `"`)
		mapped, err := json.Marshal(rawMap)
		if err != nil {
			return nil, fmt.Errorf("marshal mapped request failed: %w", err)
		}
		return mapped, nil
	}

	return converted, nil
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

	return client.Do(httpReq)
}

// DoResponse 处理上游响应。
// Claude 入站委托 claude.Adaptor 原生直通；其他格式委托 openai.Adaptor。
func (a *Adaptor) DoResponse(ctx context.Context, resp *http.Response, info *common.RelayInfo, writer http.ResponseWriter) (*common.Usage, error) {
	// 同步 multimodal 图片（qwen-image-2.x）：DashScope multimodal 响应 → OpenAI Images 响应
	if isMultimodalImageMode(info) {
		return handleMultimodalImageResponse(resp, writer)
	}

	if info.GetOriginalClientFormat() == constant.RelayFormatClaude {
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

// normalizeBaseURL 归一化渠道 base URL 为 DashScope 裸域名。
//
// adaptor 各端点自行拼接完整路径（compatible-mode / apps/anthropic / api/v1/services），
// 因此 base 必须是裸域名。但用户手填时有三种常见写法都很自然：
//
//	https://dashscope.aliyuncs.com
//	https://dashscope.aliyuncs.com/compatible-mode        （旧版默认值、控制台文档）
//	https://dashscope.aliyuncs.com/compatible-mode/v1     （阿里 OpenAI SDK 文档的 base_url）
//
// 后两种若直接拼接会产生 /compatible-mode/compatible-mode/v1/... 这类重复路径，
// DashScope 网关在路由层直接返回 404 且响应体为空，极难定位。
// 这里统一剥离已知后缀，让三种写法都能正常工作。
func normalizeBaseURL(raw string) string {
	base := strings.TrimSuffix(strings.TrimSpace(raw), "/")
	// 从长到短依次剥离，避免先匹配短后缀导致残留
	for _, suffix := range []string{"/compatible-mode/v1", "/compatible-mode"} {
		if strings.HasSuffix(base, suffix) {
			base = strings.TrimSuffix(base, suffix)
			break
		}
	}
	return strings.TrimSuffix(base, "/")
}

// convertClaudeRequest 处理 Claude 入站请求的模型映射。
func convertClaudeRequest(requestBody []byte, info *common.RelayInfo) (io.Reader, error) {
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

// convertResponsesRequest 处理 Responses 入站请求的最小改写（仅模型名映射），
// 保持 Responses 体原样语义直发百炼原生端点（不做 chat 体私有适配）。
func convertResponsesRequest(requestBody []byte, info *common.RelayInfo) (io.Reader, error) {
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
