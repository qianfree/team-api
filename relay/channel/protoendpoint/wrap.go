// Package protoendpoint 端点包装器（二期 P2，A 稿 §4.3 第 3 点）：
// 已启用新裁决链（default_protocol/protocol_endpoints）的渠道， adaptor 按目标协议
// 委托原生 adaptor（openai/claude/gemini），保证「判协议=选端点=体处理」三者一致——
// 体转成 chat 就用 openai 的 URL/鉴权/解析，原生直连 messages 就用 claude 的。
// 结构对照 multinative.Adaptor 的委托模式；未命中（未启用/非 chat 族）原样返回 inner。
package protoendpoint

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"strings"

	"github.com/qianfree/team-api/relay/channel"
	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/override"
	"github.com/qianfree/team-api/relay/relaykit_bridge"
)

// Wrap 渠道已启用新裁决链时按目标协议包装 adaptor；否则原样返回 inner（调用方无感知）。
func Wrap(inner common.Adaptor, info *common.RelayInfo) common.Adaptor {
	key := relaykit_bridge.AdjudicatedProtocolKey(info)
	if key == "" || inner == nil {
		return inner
	}
	target, ok := targetAdaptorFor(key)
	if !ok {
		return inner
	}
	return &endpointAdaptor{
		inner:  inner,
		target: target,
		info:   info,
		key:    key,
		ep:     info.ChannelMeta.ProtocolEndpoints[key],
	}
}

// targetAdaptorFor 目标协议 → 原生 adaptor（responses/embeddings 复用 openai adaptor，
// 与官方路径口径一致）
func targetAdaptorFor(key string) (common.Adaptor, bool) {
	var pt constant.ProviderType
	switch key {
	case common.ProtocolKeyOpenAIChat, common.ProtocolKeyResponses, common.ProtocolKeyEmbeddings:
		pt = constant.ProviderOpenAI
	case common.ProtocolKeyClaudeMessages:
		pt = constant.ProviderClaude
	case common.ProtocolKeyGemini:
		pt = constant.ProviderGemini
	default:
		return nil, false
	}
	a := channel.GetAdaptor(int(pt))
	return a, a != nil
}

// endpointAdaptor 委托实现：URL/鉴权/体处理全部走目标协议 adaptor（等价于
// 「渠道就是目标协议类型」），仅按端点配置覆盖鉴权头与自定义路径。
type endpointAdaptor struct {
	inner  common.Adaptor // 渠道类型原 adaptor（未命中路径不会被调用，保留供扩展）
	target common.Adaptor // 目标协议原生 adaptor
	info   *common.RelayInfo
	key    string
	ep     common.ProtocolEndpoint
}

func (e *endpointAdaptor) Init(info *common.RelayInfo) { e.target.Init(info) }

func (e *endpointAdaptor) GetChannelName() string { return e.inner.GetChannelName() }

// GetRequestURL default 模式 = 目标 adaptor 官方路径（openai/claude/gemini 各自的
// GetRequestURL 已按 relay mode 产出 /v1/chat/completions、/v1/messages、:generateContent
// 与 /v1/responses）；path = 相对 base_url 路径；url = 完整地址（跨域端点）。
// 模板变量：{model}=映射后的上游模型名，{method}=Gemini 的 generateContent /
// streamGenerateContent?alt=sse（其余协议恒定路径忽略该变量）。
func (e *endpointAdaptor) GetRequestURL(info *common.RelayInfo) (string, error) {
	switch e.ep.Mode {
	case "", "default":
		// default 模式按协议 key 自建官方路径（P2b 切换：URL 不再依赖 target adaptor
		// 的标志位逻辑——openai adaptor 的 /v1/responses 分支读 UseResponsesAPI，
		// 删码后该依赖必须已切断）。路径模板与各官方 adaptor 口径一致。
		return e.officialURL(info)
	case "path":
		base := strings.TrimSuffix(info.ChannelMeta.BaseURL, "/")
		if base == "" {
			return "", fmt.Errorf("protocol endpoint %s path mode requires channel base_url", e.key)
		}
		return base + fillEndpointTemplate("/"+strings.TrimPrefix(e.ep.Value, "/"), info), nil
	case "url":
		if e.ep.Value == "" {
			return "", fmt.Errorf("protocol endpoint %s url mode requires value", e.key)
		}
		return fillEndpointTemplate(e.ep.Value, info), nil
	}
	return e.target.GetRequestURL(info)
}

// officialURL 按协议 key 产出官方标准路径（base 已由 catalog 归一化为站点根）
func (e *endpointAdaptor) officialURL(info *common.RelayInfo) (string, error) {
	base := strings.TrimSuffix(info.ChannelMeta.BaseURL, "/")
	if base == "" {
		return "", fmt.Errorf("channel base_url is empty (protocol %s)", e.key)
	}
	switch e.key {
	case common.ProtocolKeyOpenAIChat:
		return base + "/v1/chat/completions", nil
	case common.ProtocolKeyResponses:
		return base + "/v1/responses", nil
	case common.ProtocolKeyEmbeddings:
		return base + "/v1/embeddings", nil
	case common.ProtocolKeyClaudeMessages:
		return base + "/v1/messages", nil
	case common.ProtocolKeyGemini:
		return base + "/v1beta/models/" + info.GetUpstreamModelName() + ":" + geminiMethodOf(info), nil
	}
	return "", fmt.Errorf("no official path template for protocol %s", e.key)
}

// fillEndpointTemplate 填充端点模板变量（{model}/{method}）
func fillEndpointTemplate(tpl string, info *common.RelayInfo) string {
	r := strings.NewReplacer(
		"{model}", info.GetUpstreamModelName(),
		"{method}", geminiMethodOf(info),
	)
	return r.Replace(tpl)
}

func geminiMethodOf(info *common.RelayInfo) string {
	if info.GetIsStream() {
		return "streamGenerateContent?alt=sse"
	}
	return "generateContent"
}

// SetupRequestHeader 先用目标协议 adaptor 的鉴权与协议必须头习惯（claude 补
// anthropic-version、透传 anthropic-beta 等），端点显式配置 auth 时再强制覆盖——
// New API 类上游各端点普遍收 Bearer，而官方 Claude 只认 x-api-key（A 稿 §3.3.1）。
func (e *endpointAdaptor) SetupRequestHeader(header http.Header, info *common.RelayInfo) error {
	if err := e.target.SetupRequestHeader(header, info); err != nil {
		return err
	}
	apiKey := info.ChannelMeta.ApiKey
	switch e.ep.Auth {
	case "bearer":
		header.Set("Authorization", "Bearer "+apiKey)
		header.Del("x-api-key")
		header.Del("x-goog-api-key")
	case "x-api-key":
		header.Set("x-api-key", apiKey)
		header.Del("Authorization")
		header.Del("x-goog-api-key")
	case "x-goog-api-key":
		header.Set("x-goog-api-key", apiKey)
		header.Del("Authorization")
		header.Del("x-api-key")
	}
	return nil
}

func (e *endpointAdaptor) ConvertRequest(ctx context.Context, info *common.RelayInfo, requestBody []byte) (io.Reader, error) {
	return e.target.ConvertRequest(ctx, info, requestBody)
}

// DoRequest custom 端点模式覆写（target.DoRequest 内部调自己的 GetRequestURL，
// 拿不到自定义地址）；传输逻辑对齐 openai adaptor（header override 后应用、
// 池化 client、超时/代理口径一致）。default 模式纯委托 target。
func (e *endpointAdaptor) DoRequest(ctx context.Context, info *common.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	if e.ep.Mode != "path" && e.ep.Mode != "url" {
		return e.target.DoRequest(ctx, info, requestBody)
	}
	reqURL, err := e.GetRequestURL(info)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, requestBody)
	if err != nil {
		return nil, fmt.Errorf("create request failed: %w", err)
	}
	if err := e.SetupRequestHeader(httpReq.Header, info); err != nil {
		return nil, fmt.Errorf("setup request header failed: %w", err)
	}
	if hdrOverrides, hdrErr := override.ApplyHeaderOverride(info); hdrErr == nil && len(hdrOverrides) > 0 {
		override.MergeHeaderOverrides(httpReq.Header, hdrOverrides)
	}
	if httpReq.Header.Get("Content-Type") == "" && requestBody != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	client := common.NewPooledClient(
		info.ChannelMeta.Settings.GetTimeoutSeconds(info.RelayMode),
		info.ChannelMeta.Settings.UseProxy, info.IsStream)
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("send request failed: %w", err)
	}
	return resp, nil
}

func (e *endpointAdaptor) DoResponse(ctx context.Context, resp *http.Response, info *common.RelayInfo, writer http.ResponseWriter) (*common.Usage, error) {
	return e.target.DoResponse(ctx, resp, info, writer)
}
