package volcengine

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
	"github.com/qianfree/team-api/relay/helper"
)

// openaiAdaptor 火山 OpenAI 兼容链路（/api/v3/*），处理非 Claude 入站。
// bot- 前缀模型使用 bots 端点。
type openaiAdaptor struct{}

func (a *openaiAdaptor) Init(info *common.RelayInfo) {}

// GetRequestURL 构建上游请求 URL。
func (a *openaiAdaptor) GetRequestURL(info *common.RelayInfo) (string, error) {
	baseURL := strings.TrimSuffix(info.ChannelMeta.BaseURL, "/")

	modelName := info.OriginModelName
	if info.ChannelMeta.IsModelMapped {
		modelName = info.ChannelMeta.UpstreamModelName
	}

	switch constant.RelayMode(info.RelayMode) {
	case constant.RelayModeResponses, constant.RelayModeResponsesCompact:
		// 上游原生支持 Responses 协议：直连 Ark Responses 端点
		//（模型维度端点，bot- 前缀不分流）
		if info.ChannelMeta.UpstreamSpeaksResponses() {
			if constant.RelayMode(info.RelayMode) == constant.RelayModeResponsesCompact {
				return baseURL + "/api/v3/responses/compact", nil
			}
			return baseURL + "/api/v3/responses", nil
		}
		// 兜底（chat-only 上游）：矩阵已把请求体转成 OpenAI chat 格式，走 chat 端点
		if strings.HasPrefix(modelName, "bot-") {
			return baseURL + "/api/v3/bots/chat/completions", nil
		}
		return baseURL + "/api/v3/chat/completions", nil
	// Gemini 入站：矩阵已把请求体转成 OpenAI chat 格式，走 chat 端点
	case constant.RelayModeChatCompletions, constant.RelayModeGeminiChat:
		if strings.HasPrefix(modelName, "bot-") {
			return baseURL + "/api/v3/bots/chat/completions", nil
		}
		return baseURL + "/api/v3/chat/completions", nil
	case constant.RelayModeEmbeddings:
		return baseURL + "/api/v3/embeddings", nil
	case constant.RelayModeRerank:
		return baseURL + "/api/v3/rerank", nil
	case constant.RelayModeImagesGenerations:
		return baseURL + "/api/v3/images/generations", nil
	case constant.RelayModeAudioSpeech:
		// Ark OpenAI 兼容 TTS 端点：JSON 请求、二进制音频响应（响应由委托的 openai 适配器透传）
		return baseURL + "/api/v3/audio/speech", nil
	case constant.RelayModeAudioTranscription:
		// Ark OpenAI 兼容（Whisper 风格）转写端点：multipart 文件上传。
		// audio/translations 在 Ark 侧无支持证据，不注册：翻译请求命中火山渠道时
		// 走 default 分支显式报错，优于静默转发到不存在的上游路径。
		return baseURL + "/api/v3/audio/transcriptions", nil
	default:
		return "", fmt.Errorf("volcengine(openai): unsupported relay mode: %d", info.RelayMode)
	}
}

func (a *openaiAdaptor) SetupRequestHeader(header http.Header, info *common.RelayInfo) error {
	setupHeader(header, info)
	return nil
}

// ConvertRequest 非 OpenAI 格式先转换为 OpenAI，再做模型映射。
// 流式请求注入 stream_options.include_usage，确保火山 OpenAI 端点在流式响应末尾
// 返回 usage（计费需要）；images 模式使用原生参数，不注入。
// Responses 入站 + 上游原生支持时保持 Responses 格式，仅做模型映射。
// 注：不注入 reasoning_effort——火山 OpenAI 端点用 doubao 原生 thinking 而非 reasoning_effort。
func (a *openaiAdaptor) ConvertRequest(ctx context.Context, info *common.RelayInfo, requestBody []byte) (io.Reader, error) {
	// Responses 入站 + 上游原生支持：保持 Responses 格式，仅做模型映射
	//（不 ConvertToOpenAI、不注入 stream_options——usage 由 response.completed 事件携带）。
	// chat-only 上游的 Responses→chat 转换已由 relaykit 接管，该分支不可达，注册缺失时显式报错。
	if mode := constant.RelayMode(info.RelayMode); mode == constant.RelayModeResponses ||
		mode == constant.RelayModeResponsesCompact {
		if info.ChannelMeta.UpstreamSpeaksResponses() {
			return mapModelIfNeeded(requestBody, info), nil
		}
		return nil, constant.NewChannelError("volcengine adaptor: relaykit converter unavailable for responses inbound on chat-only channel", nil)
	}

	if info.InboundFormat != "" && info.InboundFormat != constant.RelayFormatOpenAI {
		converted, err := openai.ConvertToOpenAI(requestBody, info)
		if err != nil {
			return nil, err
		}
		requestBody = converted
	}
	mode := constant.RelayMode(info.RelayMode)
	// Audio speech/STT：Ark OpenAI 兼容端点按 OpenAI 原生体接收，不注入 stream_options；
	// 模型映射时 speech（JSON）通用替换，STT（multipart）在表单字段层改写（公共 helper）
	switch mode {
	case constant.RelayModeAudioSpeech:
		return mapModelIfNeeded(requestBody, info), nil
	case constant.RelayModeAudioTranscription:
		return bytes.NewReader(helper.RewriteAudioMultipartModel(requestBody, info)), nil
	}
	if mode == constant.RelayModeImagesGenerations {
		// 系统多图参考字段 images[] → Ark 原生 image 对象数组（Ark 不认 images，
		// 透传会静默丢垫图）；单图 image 约定与 Ark 原生形态透传不受影响
		requestBody = normalizeArkReferenceImages(requestBody)
	}
	result := mapModelIfNeeded(requestBody, info)
	if mode != constant.RelayModeImagesGenerations && mode != constant.RelayModeImagesEdits {
		result = openai.InjectStreamOptions(result, info)
	}
	return result, nil
}

func (a *openaiAdaptor) DoRequest(ctx context.Context, info *common.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	url, err := a.GetRequestURL(info)
	if err != nil {
		return nil, err
	}
	return doSend(ctx, info, url, requestBody)
}

// DoResponse 委托 OpenAI 适配器处理上游响应。
func (a *openaiAdaptor) DoResponse(ctx context.Context, resp *http.Response, info *common.RelayInfo, writer http.ResponseWriter) (*common.Usage, error) {
	delegate := &openai.Adaptor{}
	delegate.Init(info)
	return delegate.DoResponse(ctx, resp, info, writer)
}

func (a *openaiAdaptor) GetChannelName() string { return ChannelName }

// claudeAdaptor 火山 Anthropic 兼容链路（/api/coding/v1/messages），处理 Claude 入站。
type claudeAdaptor struct{}

func (a *claudeAdaptor) Init(info *common.RelayInfo) {}

// GetRequestURL 构建上游请求 URL（Anthropic 兼容端点）。
func (a *claudeAdaptor) GetRequestURL(info *common.RelayInfo) (string, error) {
	baseURL := strings.TrimSuffix(info.ChannelMeta.BaseURL, "/")
	switch constant.RelayMode(info.RelayMode) {
	case constant.RelayModeClaudeMessages:
		return baseURL + "/api/coding/v1/messages", nil
	default:
		return "", fmt.Errorf("volcengine(claude): unsupported relay mode: %d", info.RelayMode)
	}
}

// SetupRequestHeader 设置上游请求头。Anthropic 兼容端点除统一鉴权头外还需携带
// Anthropic 协议头：anthropic-version 声明协议版本，anthropic-beta 透传客户端的
// 能力协商值（不透传会静默丢失 interleaved thinking 等能力请求）。
func (a *claudeAdaptor) SetupRequestHeader(header http.Header, info *common.RelayInfo) error {
	setupHeader(header, info)
	header.Set("anthropic-version", "2023-06-01")
	if info.RequestHeaders != nil {
		if v := info.RequestHeaders.Get("anthropic-beta"); v != "" {
			header.Set("anthropic-beta", v)
		}
	}
	return nil
}

// ConvertRequest Claude 入站：火山 Anthropic 端点接受原生 Claude 格式，仅做模型映射。
func (a *claudeAdaptor) ConvertRequest(ctx context.Context, info *common.RelayInfo, requestBody []byte) (io.Reader, error) {
	return mapModelIfNeeded(requestBody, info), nil
}

func (a *claudeAdaptor) DoRequest(ctx context.Context, info *common.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	url, err := a.GetRequestURL(info)
	if err != nil {
		return nil, err
	}
	return doSend(ctx, info, url, requestBody)
}

// DoResponse 委托 Claude 适配器处理上游响应（Claude 客户端走原生直通）。
func (a *claudeAdaptor) DoResponse(ctx context.Context, resp *http.Response, info *common.RelayInfo, writer http.ResponseWriter) (*common.Usage, error) {
	delegate := &claude.Adaptor{}
	delegate.Init(info)
	return delegate.DoResponse(ctx, resp, info, writer)
}

func (a *claudeAdaptor) GetChannelName() string { return ChannelName }

// mapModelIfNeeded 模型名映射（两链路共用）。等价于原 convertClaudeRequest 的映射逻辑。
func mapModelIfNeeded(requestBody []byte, info *common.RelayInfo) io.Reader {
	if !info.ChannelMeta.IsModelMapped {
		return bytes.NewReader(requestBody)
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(requestBody, &rawMap); err != nil {
		return bytes.NewReader(requestBody)
	}
	rawMap["model"] = json.RawMessage(`"` + info.ChannelMeta.UpstreamModelName + `"`)
	converted, err := json.Marshal(rawMap)
	if err != nil {
		return bytes.NewReader(requestBody)
	}
	return bytes.NewReader(converted)
}

// 确保两个子适配器实现接口
var (
	_ common.Adaptor = (*openaiAdaptor)(nil)
	_ common.Adaptor = (*claudeAdaptor)(nil)
)
