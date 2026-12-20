package constant

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

// ProviderType 定义 AI 供应商类型，与 chn_channels.type 字段对应
type ProviderType int

const (
	ProviderOpenAI      ProviderType = 1
	ProviderClaude      ProviderType = 2
	ProviderGemini      ProviderType = 3
	ProviderAli         ProviderType = 4
	ProviderTencent     ProviderType = 6
	ProviderZhipu       ProviderType = 7
	ProviderDeepSeek    ProviderType = 8
	ProviderMoonshot    ProviderType = 9
	ProviderVolcengine  ProviderType = 10
	ProviderAWS         ProviderType = 11
	ProviderAzure       ProviderType = 12
	ProviderVertex      ProviderType = 13
	ProviderMistral     ProviderType = 15
	ProviderXAI         ProviderType = 16
	ProviderAI360       ProviderType = 17
	ProviderLingyi      ProviderType = 18
	ProviderBaiduV2     ProviderType = 19
	ProviderCloudflare  ProviderType = 20
	ProviderOllama      ProviderType = 22
	ProviderSiliconFlow ProviderType = 25
	ProviderXunfei      ProviderType = 26
	ProviderOpenRouter  ProviderType = 27
	ProviderXInference  ProviderType = 28
	ProviderMiniMax     ProviderType = 29
	ProviderSubmodel    ProviderType = 30
	// 32 = Coze（扣子）、33 = Dify：渠道已于 v0.2 移除，编号永久保留不再复用，
	// 避免历史 bil_usage_logs / aud_request_logs 中的 channel_type 被新渠道串味。
	ProviderJimeng     ProviderType = 34
	ProviderCodex      ProviderType = 35
	ProviderSora       ProviderType = 37
	ProviderKling      ProviderType = 38
	ProviderSuno       ProviderType = 39
	ProviderMidjourney ProviderType = 40
	ProviderNewAPI     ProviderType = 41
	ProviderSub2API    ProviderType = 42
	// ProviderJSTask JS 任务插件渠道：adaptor 由 relay/taskchannel/jsbridge 提供，
	// 具体插件由 settings.plugin_key 绑定（见 docs/JS插件体系架构与调用链分析.md）。
	ProviderJSTask ProviderType = 43
	// ProviderTeamAPI 本项目（team-api）实例作为上游：聚合平台类型，多协议原生透传
	//（multinative adaptor），需自行填写实例地址。
	ProviderTeamAPI ProviderType = 44
)

// String 返回供应商类型名称
func (p ProviderType) String() string {
	switch p {
	case ProviderOpenAI:
		return "OpenAI"
	case ProviderClaude:
		return "Claude"
	case ProviderGemini:
		return "Gemini"
	case ProviderAli:
		return "Ali"
	case ProviderTencent:
		return "Tencent"
	case ProviderZhipu:
		return "Zhipu"
	case ProviderDeepSeek:
		return "DeepSeek"
	case ProviderMoonshot:
		return "Moonshot"
	case ProviderVolcengine:
		return "Volcengine"
	case ProviderAWS:
		return "AWS Bedrock"
	case ProviderAzure:
		return "Azure OpenAI"
	case ProviderVertex:
		return "Vertex AI"
	case ProviderMistral:
		return "Mistral"
	case ProviderXAI:
		return "xAI"
	case ProviderAI360:
		return "360"
	case ProviderLingyi:
		return "Lingyi"
	case ProviderBaiduV2:
		return "Baidu V2"
	case ProviderCloudflare:
		return "Cloudflare"
	case ProviderOllama:
		return "Ollama"
	case ProviderSiliconFlow:
		return "SiliconFlow"
	case ProviderXunfei:
		return "Xunfei"
	case ProviderOpenRouter:
		return "OpenRouter"
	case ProviderXInference:
		return "XInference"
	case ProviderMiniMax:
		return "MiniMax"
	case ProviderSubmodel:
		return "Submodel"
	case ProviderJimeng:
		return "Jimeng"
	case ProviderCodex:
		return "Codex"
	case ProviderSora:
		return "Sora"
	case ProviderKling:
		return "Kling"
	case ProviderSuno:
		return "Suno"
	case ProviderMidjourney:
		return "Midjourney"
	case ProviderNewAPI:
		return "New API"
	case ProviderSub2API:
		return "Sub2API"
	case ProviderJSTask:
		return "JS Task Plugin"
	case ProviderTeamAPI:
		return "Team API"
	default:
		return "Unknown"
	}
}

// IsMultiNativeProvider 判断是否为多协议原生透传供应商。
// 这类供应商（New API / Sub2API / Team API 聚合网关）的上游同时原生支持
// OpenAI / Claude / Gemini 协议，入站为这三种格式之一时可原样直连转发，
// 无需格式归一化。
func IsMultiNativeProvider(providerType int) bool {
	switch ProviderType(providerType) {
	case ProviderNewAPI, ProviderSub2API, ProviderTeamAPI:
		return true
	}
	return false
}

// HasNativeClaudeEndpoint 判断供应商是否另挂 Anthropic 兼容端点。
//
// 这类供应商主协议是 OpenAI（ProviderNativeFormat 返回 openai），但对
// RelayModeClaudeMessages 另有独立的 Anthropic 兼容端点（见各 adaptor 的
// GetRequestURL：/anthropic/v1/messages、/apps/anthropic/v1/messages、
// /api/coding/v1/messages 等），Claude 入站时上游**实际说 Claude**：
// 请求体须按 Claude 原样发出、响应体也是 Claude 格式。
//
// 因此协议格式不能只按渠道类型判定，必须叠加 relay mode——
// 漏掉这条会把 Claude 请求转成 OpenAI chat 发到 Anthropic 端点（上游 400），
// 并把返回的 Claude 响应当 OpenAI 解析（转换失败）。
//
// 新增此类供应商时同步登记：判据是 GetRequestURL 对 ClaudeMessages
// 返回了与 chat 端点**不同**的地址。若 ClaudeMessages 与 chat 共用同一端点
// （aws / baidu_v2 / mistral / openai / xai / xunfei），则上游只说 OpenAI，
// 不属于本集合，Claude 入站仍须转换。
func HasNativeClaudeEndpoint(providerType int) bool {
	switch ProviderType(providerType) {
	case ProviderAli, ProviderZhipu, ProviderDeepSeek,
		ProviderMoonshot, ProviderVolcengine, ProviderMiniMax:
		return true
	}
	return false
}

// HasNativeResponsesEndpoint 判断供应商是否另挂原生 Responses 端点。
//
// 这类供应商主协议是 OpenAI，但对 RelayModeResponses 另有独立端点（与 chat 端点
// 不同根，如智谱 chat 走 /api/paas/v4、Responses 走 /api/v1），Responses 入站时
// 上游**实际说 Responses 协议**：请求体按 Responses 原样发出（保留 previous_response_id、
// reasoning 等专有语义），响应体也是 Responses 格式。
//
// 与 openai/deepseek 等适配器里「settings 驱动的 UpstreamSpeaksResponses 分支」的区别：
// 本集合是**类型固有事实**，由 dispatchadapter.protocolFlagsOf 直接叠加为
// SupportsResponses=true（不依赖、也不开放渠道级 upstream_protocol 配置）；
// chat 入站仍走主协议 chat 端点（不触发 chat→Responses 桥接）。
//
// 新增此类供应商时同步登记：判据是 GetRequestURL 对 RelayModeResponses 返回了
// 与 chat 端点**不同**的地址（matrix_guard_test 的登记守卫会持续校验）。
func HasNativeResponsesEndpoint(providerType int) bool {
	switch ProviderType(providerType) {
	case ProviderZhipu, // https://open.bigmodel.cn/api/v1/responses
		ProviderAli,        // https://dashscope.aliyuncs.com/compatible-mode/v1/responses
		ProviderMoonshot,   // https://api.moonshot.cn/v1/responses（全球站 api.moonshot.ai 同构）
		ProviderVolcengine, // https://ark.cn-beijing.volces.com/api/v3/responses
		ProviderMiniMax:    // https://api.minimax.io/v1/responses（国内 api.minimax.chat 同构）
		return true
	}
	return false
}

// 渠道级「上游协议」（chn_channels.settings.upstream_protocol），取代迁移 000015
// 引入的 chn_abilities 渠道×模型级 supports_responses / chat_via_responses 两开关。
// 两布尔实际编码的是同一个三态概念，收敛为渠道级枚举后由调度目录派生回两布尔
// （ProtocolFlags），relay 管线继续读派生值、零改动。
const (
	// UpstreamProtocolChat 上游仅有 /v1/chat/completions：responses 入站经 Responses→chat 转换
	UpstreamProtocolChat = "chat"
	// UpstreamProtocolResponses 上游仅有 /v1/responses（responses-only，如 Codex 类中转）：
	// chat 入站经 chat→Responses 桥接
	UpstreamProtocolResponses = "responses"
	// UpstreamProtocolDual 上游双协议（如官方 OpenAI）：chat / responses 入站均原生直连透传
	UpstreamProtocolDual = "dual"
)

// SupportsUpstreamProtocolSetting 判断渠道类型是否允许配置 upstream_protocol。
// 仅 OpenAI 自定义渠道（上游协议形态未知，需运营声明）与 Codex（锁定 responses）；
// 其余类型协议由类型本身决定（各自原生格式或 chat-only），不接受该设置。
func SupportsUpstreamProtocolSetting(providerType ProviderType) bool {
	switch providerType {
	case ProviderOpenAI, ProviderCodex:
		return true
	}
	return false
}

// NormalizeUpstreamProtocol 校验并归一化渠道的 upstream_protocol 设置值：
//   - Codex（35）：结构上 responses-only（adaptor 仅接受 Responses 模式），锁定 responses，
//     显式传入其它值视为配置错误；
//   - OpenAI（1）：空值默认 dual（官方类上游最常见形态），非空须为合法枚举；
//   - 其余类型：仅接受空值（协议不是它们的可配置项）。
//
// 返回归一化后的值（可能为空串 = 不写入 settings，键缺省即「未配置」）。
func NormalizeUpstreamProtocol(providerType ProviderType, requested string) (string, error) {
	switch {
	case providerType == ProviderCodex:
		if requested != "" && requested != UpstreamProtocolResponses {
			return "", gerror.Newf("Codex 渠道仅支持 Responses 协议，不能设置为 %q", requested)
		}
		return UpstreamProtocolResponses, nil
	case providerType == ProviderOpenAI:
		switch requested {
		case "":
			return UpstreamProtocolDual, nil
		case UpstreamProtocolChat, UpstreamProtocolResponses, UpstreamProtocolDual:
			return requested, nil
		}
		return "", gerror.Newf("无效的上游协议 %q（可选：chat / responses / dual）", requested)
	default:
		if requested != "" {
			return "", gerror.Newf("渠道类型 %s 不支持配置上游协议", providerType.String())
		}
		return "", nil
	}
}

// ProtocolFlags 渠道 upstream_protocol → 调度目录派生的两布尔
// （dispatch.Channel / ChannelMeta.SupportsResponses 与 ChatViaResponses）：
//   - dual → (true, false)：responses 入站直连 /v1/responses，chat 入站原生直连；
//   - responses → (true, true)：responses 入站直连，chat 入站经桥接发 /v1/responses；
//   - chat / 空 → (false, false)：responses 入站经 Responses→chat 转换兜底。
//
// 按值派生不做渠道类型门禁：迁移 000034 按旧渠道×模型标记逐渠道回填，存量
// Azure 等类型渠道若有旧标记，回填后派生结果与改造前逐字一致。
func ProtocolFlags(protocol string) (supportsResponses, chatViaResponses bool) {
	switch protocol {
	case UpstreamProtocolDual:
		return true, false
	case UpstreamProtocolResponses:
		return true, true
	default: // chat / 空 / 未知值：保守回落 chat-only 行为
		return false, false
	}
}

// 协议端点覆盖键（settings.endpoint_overrides）：键名 = RelayMode.String()，
// 值为拼接在归一化 base_url 之后的绝对路径（与适配器默认后缀同构）。
const (
	EndpointKeyChatCompletions = "chat_completions"
	EndpointKeyClaudeMessages  = "claude_messages"
	EndpointKeyResponses       = "responses"
)

// SupportsEndpointOverride 判断渠道类型是否开放「协议端点路径覆盖」。
// 仅上游形态未知的类型开放：OpenAI 自定义渠道与 New API / Sub2API / Team API
// 聚合网关。厂商类型的路径是类型固有事实（覆盖是脚枪，且与版本段剥离表/端点
// 登记守卫语义冲突）；Azure/Cloudflare/Vertex/AWS 的 URL 含部署名/账号 ID/
// 查询串，整体替换路径不安全，一律排除。
func SupportsEndpointOverride(providerType ProviderType) bool {
	switch providerType {
	case ProviderOpenAI, ProviderNewAPI, ProviderSub2API, ProviderTeamAPI:
		return true
	}
	return false
}

// NormalizeEndpointOverrides 校验并归一化渠道的 endpoint_overrides 设置：
//   - 类型门禁：非白名单类型传非空 map 直接报错（协议行为由类型决定，不可覆盖）；
//   - 键限三个协议端点键；值须为 "/" 开头的绝对路径，不含 scheme/host/
//     query/fragment，长度 ≤ 200；
//   - 空值键 = 清除该项；全空 / 空 map 归一为 nil（键缺省即「未配置」）。
func NormalizeEndpointOverrides(providerType ProviderType, overrides map[string]string) (map[string]string, error) {
	if len(overrides) == 0 {
		return nil, nil
	}
	if !SupportsEndpointOverride(providerType) {
		return nil, gerror.Newf("渠道类型 %s 不支持配置端点覆盖", providerType.String())
	}
	for key, path := range overrides {
		switch key {
		case EndpointKeyChatCompletions, EndpointKeyClaudeMessages, EndpointKeyResponses:
		default:
			return nil, gerror.Newf("无效的端点键 %q（可选：%s / %s / %s）",
				key, EndpointKeyChatCompletions, EndpointKeyClaudeMessages, EndpointKeyResponses)
		}
		if path == "" {
			continue
		}
		if !strings.HasPrefix(path, "/") || strings.Contains(path, "://") ||
			strings.Contains(path, "?") || strings.Contains(path, "#") || len(path) > 200 {
			return nil, gerror.Newf("端点 %q 的路径 %q 非法：须以 / 开头、不含协议头/查询串/锚点、长度 ≤ 200", key, path)
		}
	}
	out := make(map[string]string, len(overrides))
	for key, path := range overrides {
		if path != "" {
			out[key] = path
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}
