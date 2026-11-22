package relaykit_bridge_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/relaykit_bridge"
)

// protoInfo 构造裁决测试用 RelayInfo（chat 族 mode + 指定 ChannelMeta）
func protoInfo(inbound constant.RelayFormat, meta *common.ChannelMeta) *common.RelayInfo {
	return &common.RelayInfo{
		InboundFormat: inbound,
		RelayMode:     int(constant.RelayModeChatCompletions),
		ChannelMeta:   meta,
	}
}

func adoptedMeta(defaultProto string, native []string, endpoints ...string) *common.ChannelMeta {
	m := &common.ChannelMeta{ChannelType: int(constant.ProviderOpenAI), DefaultProtocol: defaultProto, NativeProtocols: native}
	m.ProtocolEndpoints = map[string]common.ProtocolEndpoint{}
	for _, k := range endpoints {
		m.ProtocolEndpoints[k] = common.ProtocolEndpoint{Mode: "default"}
	}
	return m
}

// TestAdjudicate_Guard 矩阵守卫（A 稿 §4.3 第 6 点，断言集一）：
// 配置命中 ⇒ EffectiveUpstreamFormat == InboundFormat；主协议按 模型>渠道默认；未启用零生效。
func TestAdjudicate_Guard(t *testing.T) {
	// ① 原生直连命中：messages 入站 ∈ native 且端点已配 ⇒ 上游=入站（无转换）
	info := protoInfo(constant.RelayFormatClaude, adoptedMeta(
		common.ProtocolKeyOpenAIChat,
		[]string{common.ProtocolKeyClaudeMessages},
		common.ProtocolKeyOpenAIChat, common.ProtocolKeyClaudeMessages,
	))
	require.Equal(t, constant.RelayFormatClaude, relaykit_bridge.EffectiveUpstreamFormat(info))
	require.Equal(t, common.ProtocolKeyClaudeMessages, relaykit_bridge.AdjudicatedProtocolKey(info))

	// ① 未命中（native 空）⇒ ② 主协议 openai_chat（转换 claude→openai）
	info = protoInfo(constant.RelayFormatClaude, adoptedMeta(
		common.ProtocolKeyOpenAIChat, nil, common.ProtocolKeyOpenAIChat,
	))
	assert.Equal(t, constant.RelayFormatOpenAI, relaykit_bridge.EffectiveUpstreamFormat(info))
	assert.Equal(t, common.ProtocolKeyOpenAIChat, relaykit_bridge.AdjudicatedProtocolKey(info))

	// ② 模型级主协议覆盖渠道默认（upstream_protocol=responses：收编后的 chat 桥）
	meta := adoptedMeta(common.ProtocolKeyOpenAIChat, nil,
		common.ProtocolKeyOpenAIChat, common.ProtocolKeyResponses)
	meta.UpstreamProtocol = common.ProtocolKeyResponses
	info = protoInfo(constant.RelayFormatOpenAI, meta)
	assert.Equal(t, constant.RelayFormatResponses, relaykit_bridge.EffectiveUpstreamFormat(info))

	// ② 主协议端点未配置 ⇒ 不支持（不猜默认路径），交回存量逻辑（openai 类型存量=openai，值恰好同、但 key 必须为空）
	info = protoInfo(constant.RelayFormatClaude, adoptedMeta(
		common.ProtocolKeyOpenAIChat, nil, common.ProtocolKeyOpenAIChat,
	))
	_ = info // openai_chat 端点已配，此用例改为：主协议=gemini 且未配 gemini 端点
	meta = adoptedMeta(common.ProtocolKeyGemini, nil, common.ProtocolKeyOpenAIChat)
	info = protoInfo(constant.RelayFormatClaude, meta)
	assert.Equal(t, "", relaykit_bridge.AdjudicatedProtocolKey(info))

	// 未启用新配置（惰性边界）：存量 multinative 渠道走原逻辑（messages 直连）
	legacy := &common.ChannelMeta{ChannelType: int(constant.ProviderNewAPI)}
	info = protoInfo(constant.RelayFormatClaude, legacy)
	assert.Equal(t, constant.RelayFormatClaude, relaykit_bridge.EffectiveUpstreamFormat(info))
	assert.Equal(t, "", relaykit_bridge.AdjudicatedProtocolKey(info))

	// ⓪ 专有 mode 门禁：embeddings 模式不进链（已启用配置也一样）
	info = protoInfo(constant.RelayFormatOpenAI, adoptedMeta(
		common.ProtocolKeyOpenAIChat, []string{common.ProtocolKeyOpenAIChat}, common.ProtocolKeyOpenAIChat,
	))
	info.RelayMode = int(constant.RelayModeEmbeddings)
	assert.Equal(t, "", relaykit_bridge.AdjudicatedProtocolKey(info))
}
