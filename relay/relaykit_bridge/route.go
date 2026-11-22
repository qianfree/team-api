package relaykit_bridge

import (
	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/helper"
	"github.com/qianfree/team-api/relaykit/relayconvert"
	"github.com/qianfree/team-api/relaykit/types"

	// blank import 触发内置转换器注册（register.init() 调用 RegisterTextConverter
	// 与 RegisterStreamConverter）。放在桥接包而非某个调用方，保证任何使用桥接的包
	//（含各 channel 包及其单测）都能拿到已注册的转换器。
	_ "github.com/qianfree/team-api/relaykit/relayconvert/register"
)

// 本文件是宿主与 relaykit 之间「转换方向 → 转换器 ID」的唯一权威映射。
// 请求桥（relay/handler）与响应桥（本包）共用，避免矩阵多副本漂移。

// KitFormat 宿主 RelayFormat → relaykit types.RelayFormat。
// 除 Responses 外字符串值一致可直接强转；Responses 两侧命名不同
// （宿主 "responses" vs relaykit "openai_responses"），必须显式映射。
func KitFormat(f constant.RelayFormat) types.RelayFormat {
	if f == constant.RelayFormatResponses {
		return types.RelayFormatOpenAIResponses
	}
	return types.RelayFormat(f)
}

// EffectiveUpstreamFormat 计算本次请求的有效上游协议格式。
// 基础值取渠道供应商原生格式；OpenAI 主协议的渠道有三种覆盖：
//   - Claude 入站 + 供应商另挂 Anthropic 兼容端点：上游实际说 Claude（同格式 → 无转换）；
//   - UseResponsesAPI：chat 入站经 /v1/responses 桥接（渠道 ChatViaResponses 配置）；
//   - Responses 入站 + 上游原生支持 Responses：保持 Responses 直连（同格式 → 无转换）。
//
// EndpointKeyOf 入站格式 → 协议端点 key（非 chat 族返回空）。
func EndpointKeyOf(f constant.RelayFormat) string {
	switch f {
	case constant.RelayFormatClaude:
		return common.ProtocolKeyClaudeMessages
	case constant.RelayFormatGemini:
		return common.ProtocolKeyGemini
	case constant.RelayFormatResponses:
		return common.ProtocolKeyResponses
	case constant.RelayFormatOpenAI:
		return common.ProtocolKeyOpenAIChat
	}
	return ""
}

// FormatOfProtocolKey 协议 key → 上游格式；ok=false 表示未知 key。
func FormatOfProtocolKey(key string) (constant.RelayFormat, bool) {
	switch key {
	case common.ProtocolKeyOpenAIChat:
		return constant.RelayFormatOpenAI, true
	case common.ProtocolKeyClaudeMessages:
		return constant.RelayFormatClaude, true
	case common.ProtocolKeyGemini:
		return constant.RelayFormatGemini, true
	case common.ProtocolKeyResponses:
		return constant.RelayFormatResponses, true
	}
	return constant.RelayFormatOpenAI, false
}

// AdjudicatedProtocolKey 新裁决链的目标协议 key（""=未启用/未裁决/非 chat 族，
// protoendpoint.Wrap 据此判断是否包装）。
func AdjudicatedProtocolKey(info *common.RelayInfo) string {
	_, key, ok := adjudicate(info)
	if !ok {
		return ""
	}
	return key
}

// adjudicate 新裁决链（A 稿 §3.3.3）：
//
//	⓪ 专有 mode 门禁（embeddings/rerank/audio/images 不进链，adaptor 原生处理）
//	惰性边界：未启用新配置的渠道整链不生效（存量零行为变更）
//	① 原生直连：入站协议 ∈ native_protocols 且端点已配
//	② 主协议：模型 > 渠道默认；未配端点 = 该渠道不支持该协议（不猜默认路径，
//	  交回存量逻辑由候选排除兜底——配置错误表现为明确不支持而非上游 404）
func adjudicate(info *common.RelayInfo) (constant.RelayFormat, string, bool) {
	if info == nil || info.ChannelMeta == nil {
		return constant.RelayFormatOpenAI, "", false
	}
	if !isConvertibleRelayMode(info.RelayMode) {
		return constant.RelayFormatOpenAI, "", false
	}
	m := info.ChannelMeta
	if !m.ProtocolAdopted() {
		return constant.RelayFormatOpenAI, "", false
	}
	// ① 原生直连
	if inKey := EndpointKeyOf(info.InboundFormat); inKey != "" && m.NativeProtocolHit(inKey) {
		return info.InboundFormat, inKey, true
	}
	// ② 主协议
	main := m.MainProtocolKey()
	if main == "" || !m.EndpointConfigured(main) {
		return constant.RelayFormatOpenAI, "", false
	}
	f, ok := FormatOfProtocolKey(main)
	if !ok {
		return constant.RelayFormatOpenAI, "", false
	}
	return f, main, true
}

func EffectiveUpstreamFormat(info *common.RelayInfo) constant.RelayFormat {
	// 第 0 步（二期 P2）：已启用新配置的渠道按配置裁决（含专有 mode 门禁与惰性边界）；
	// 收编过渡期 chat_via_responses 桥由 ② 承接（upstream_protocol=responses 派生）
	if f, _, ok := adjudicate(info); ok {
		return f
	}
	// 取模型维度的原生格式：Vertex 是模型名驱动的双协议上游（Gemini / Claude），
	// 按渠道类型判会落到 openai 并让矩阵把体转成 chat 发到原生端点
	upstream := helper.ProviderNativeFormatFor(info)
	if upstream != constant.RelayFormatOpenAI {
		return upstream
	}
	// Anthropic 兼容端点覆盖：这类渠道 GetRequestURL 对 ClaudeMessages 返回独立的
	// /anthropic/v1/messages 类地址，请求与响应两侧都是 Claude 口径。若按主协议
	// 判成 OpenAI，会把 Claude 体转成 chat 发到 Anthropic 端点、再把 Claude 响应
	// 当 OpenAI 解析，两侧同时断链。
	if info.InboundFormat == constant.RelayFormatClaude &&
		constant.HasNativeClaudeEndpoint(info.ChannelMeta.ChannelType) {
		return constant.RelayFormatClaude
	}
	if info.UseResponsesAPI {
		return constant.RelayFormatResponses
	}
	if info.InboundFormat == constant.RelayFormatResponses && info.ChannelMeta.UpstreamSpeaksResponses() {
		return constant.RelayFormatResponses
	}
	// 多协议原生透传渠道覆盖：上游（New API / Sub2API）同时原生支持 OpenAI/Claude/Gemini，
	// 三种入站一律同格式直达（与 inboundMatchesChannelNative 的判定口径一致）。
	// 若按主协议判成 OpenAI，配置了模型映射/参数改写等强制走转换路径的场景会把
	// Claude/Gemini 体转成 chat，而 multinative 按入站格式选原生端点（/v1/messages、
	// :generateContent），体与端点错配、上游 400。模型名替换等由 multinative 委托的
	// 原生 adaptor 在同格式内完成（adaptor.ConvertRequest 路径）。
	if constant.IsMultiNativeProvider(info.ChannelMeta.ChannelType) {
		switch info.InboundFormat {
		case constant.RelayFormatOpenAI, constant.RelayFormatClaude, constant.RelayFormatGemini:
			return info.InboundFormat
		}
	}
	return upstream
}

// RequestConverterIDForRoute 按 (入站格式, 有效上游格式, RelayMode) 返回配对转换器 ID。
// 返回空串表示该方向无 relaykit 转换器（同格式直连、或该模式未覆盖）。
// Ollama 仅注册了 chat 路径转换器，generate/embedding 模式返回空串。
func RequestConverterIDForRoute(inbound, upstream constant.RelayFormat, relayMode int) string {
	if inbound == upstream {
		return "" // 同格式无需转换（这类请求走 passthrough）
	}
	// 转换器只实现 chat 族文本协议。embeddings/rerank/audio 等模式的请求体没有
	// chat 语义，方向命中也不能按 chat 转换（否则畸形体发上游、客户端收到误导性
	// 解析错误）；返回空串走 adaptor 原生透传路径，不支持该模式的渠道由
	// GetRequestURL/ConvertRequest 显式报错。
	if !isConvertibleRelayMode(relayMode) {
		return ""
	}
	switch {
	// OpenAI 入站 → 原生上游
	case inbound == constant.RelayFormatOpenAI && upstream == constant.RelayFormatClaude:
		return relayconvert.ConverterOpenAIChatToClaudeMessages
	case inbound == constant.RelayFormatOpenAI && upstream == constant.RelayFormatGemini:
		return relayconvert.ConverterOpenAIChatToGeminiContent
	case inbound == constant.RelayFormatOpenAI && upstream == constant.RelayFormatOllama:
		if constant.RelayMode(relayMode) != constant.RelayModeChatCompletions {
			return ""
		}
		return relayconvert.ConverterOpenAIChatToOllama
	case inbound == constant.RelayFormatOpenAI && upstream == constant.RelayFormatResponses:
		return relayconvert.ConverterOpenAIChatToOpenAIResponses

	// 非 OpenAI 入站 → OpenAI 上游（反向方向）
	case inbound == constant.RelayFormatClaude && upstream == constant.RelayFormatOpenAI:
		return relayconvert.ConverterClaudeMessagesToOpenAIChat
	case inbound == constant.RelayFormatGemini && upstream == constant.RelayFormatOpenAI:
		return relayconvert.ConverterGeminiContentToOpenAIChat
	case inbound == constant.RelayFormatResponses && upstream == constant.RelayFormatOpenAI:
		return relayconvert.ConverterOpenAIResponsesToOpenAIChat

	// 跨原生方向（请求侧：Claude→Gemini 为直连，其余为经 OpenAI 中枢的步骤链）
	case inbound == constant.RelayFormatClaude && upstream == constant.RelayFormatGemini:
		return relayconvert.ConverterClaudeMessagesToGeminiContent
	case inbound == constant.RelayFormatGemini && upstream == constant.RelayFormatClaude:
		return relayconvert.ConverterGeminiContentToClaudeMessages
	case inbound == constant.RelayFormatResponses && upstream == constant.RelayFormatClaude:
		return relayconvert.ConverterResponsesToClaudeMessages
	case inbound == constant.RelayFormatResponses && upstream == constant.RelayFormatGemini:
		return relayconvert.ConverterOpenAIResponsesToGemini

	default:
		return ""
	}
}

// ResponseConverterIDForRoute 按 (上游格式, 客户端格式) 返回配对转换器 ID。
// 响应侧与请求侧共用同一配对 ID（配对的 From=客户端入站格式、To=上游格式），
// 因此直接以 (client, upstream) 委托请求侧矩阵；RelayMode 传 chat（响应侧无模式歧义）。
func ResponseConverterIDForRoute(upstream, client constant.RelayFormat) string {
	return RequestConverterIDForRoute(client, upstream, int(constant.RelayModeChatCompletions))
}

// isConvertibleRelayMode 跨格式转换仅覆盖 chat 族文本模式——已注册的转换器
// 全部按 chat 协议语义解析请求体，其余模式（embeddings/rerank/audio/images 等）
// 即便格式方向命中也不具备转换语义。
func isConvertibleRelayMode(relayMode int) bool {
	switch constant.RelayMode(relayMode) {
	case constant.RelayModeChatCompletions, constant.RelayModeCompletions,
		constant.RelayModeClaudeMessages, constant.RelayModeGeminiChat,
		constant.RelayModeResponses, constant.RelayModeResponsesCompact:
		return true
	default:
		return false
	}
}
