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

	"github.com/qianfree/team-api/relay/channel"
	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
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
// 与 /v1/responses）；path/url 自定义模式在 M2 收尾支持（保存校验暂不放开）。
func (e *endpointAdaptor) GetRequestURL(info *common.RelayInfo) (string, error) {
	switch e.ep.Mode {
	case "", "default":
		return e.target.GetRequestURL(info)
	case "path", "url":
		return "", fmt.Errorf("protocol endpoint custom mode (%s) not supported yet", e.ep.Mode)
	}
	return e.target.GetRequestURL(info)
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

func (e *endpointAdaptor) DoRequest(ctx context.Context, info *common.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	return e.target.DoRequest(ctx, info, requestBody)
}

func (e *endpointAdaptor) DoResponse(ctx context.Context, resp *http.Response, info *common.RelayInfo, writer http.ResponseWriter) (*common.Usage, error) {
	return e.target.DoResponse(ctx, resp, info, writer)
}
