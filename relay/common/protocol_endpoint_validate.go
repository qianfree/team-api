// Package 内文件：协议端点配置校验（二期 P2，A 稿 §3.3.1/§4.3 第 7 点）。
// 保存时校验（管理后台 UpdateChannel），拦截会把配置错误变成上游 404 / 流量无候选的形态。
package common

import (
	"fmt"
	"strings"

	"github.com/qianfree/team-api/relay/constant"
)

// defaultProtocolAllowedTypes 允许配置 default_protocol 的渠道类型白名单。
//
// 准入按字段分层：
//   - default_protocol 会经裁决②的 MainProtocol 短路存量原生格式推导（Vertex 按模型名
//     二分、六家 Claude 兼容端点、multinative 桥），这些类型配置后行为不可预期 → 限 1/41/42；
//   - protocol_endpoints 只是「路径可用」，必须模型显式声明 native_protocols 才会生效
//     （裁决①），不触碰主协议推导 → 对全部渠道类型放开。收编派生（迁移 000034 规则 6a/6c）
//     覆盖全部渠道类型，若端点也设白名单，非白名单渠道会落入「端点已生效但面板保存被拒」的矛盾。
var defaultProtocolAllowedTypes = map[int]bool{
	int(constant.ProviderOpenAI):  true,
	int(constant.ProviderNewAPI):  true,
	int(constant.ProviderSub2API): true,
}

// ProtocolConfigAllowed 该渠道类型是否允许配置协议端点（protocol_endpoints）。
// 全部类型均允许（见 defaultProtocolAllowedTypes 的分层说明）。
func ProtocolConfigAllowed(channelType int) bool {
	return true
}

// DefaultProtocolAllowed 该渠道类型是否允许配置渠道默认主协议（default_protocol）。
// 管理后台据此决定端点面板的「默认协议」下拉是否可用。
func DefaultProtocolAllowed(channelType int) bool {
	return defaultProtocolAllowedTypes[channelType]
}

// ValidateProtocolSettings 校验渠道 settings 中的模型级协议配置。
// 返回 nil 表示无配置或配置合法；未启用（无 default_protocol 且无端点）的渠道不做类型准入检查。
func ValidateProtocolSettings(channelType int, s ChannelSettings) error {
	adopted := s.DefaultProtocol != "" || len(s.ProtocolEndpoints) > 0
	if !adopted {
		return nil
	}
	// 类型准入只针对 default_protocol（见 defaultProtocolAllowedTypes）
	if s.DefaultProtocol != "" && !defaultProtocolAllowedTypes[channelType] {
		return fmt.Errorf("该渠道类型（%d）不支持配置默认主协议（仅 OpenAI 兼容 / New API / Sub2API）；可配置协议端点", channelType)
	}
	if s.DefaultProtocol != "" {
		if !isChatProtocolKey(s.DefaultProtocol) {
			return fmt.Errorf("default_protocol 取值非法：%s", s.DefaultProtocol)
		}
		if _, ok := s.ProtocolEndpoints[s.DefaultProtocol]; !ok {
			// 主协议端点缺失 ⇒ 裁决链第④步会把该渠道全部候选排除（流量直接无候选）
			return fmt.Errorf("default_protocol=%s 但未配置该协议端点（protocol_endpoints.%s），渠道将不可用", s.DefaultProtocol, s.DefaultProtocol)
		}
	}
	for key, ep := range s.ProtocolEndpoints {
		switch key {
		case ProtocolKeyOpenAIChat, ProtocolKeyClaudeMessages, ProtocolKeyGemini, ProtocolKeyResponses, ProtocolKeyEmbeddings:
		default:
			return fmt.Errorf("未知的协议端点 key：%s", key)
		}
		switch ep.Mode {
		case "", "default":
		case "path":
			if strings.TrimSpace(ep.Value) == "" {
				return fmt.Errorf("端点 %s 的 path 模式必须填写路径", key)
			}
		case "url":
			v := strings.TrimSpace(ep.Value)
			if !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
				return fmt.Errorf("端点 %s 的 url 模式必须以 http(s):// 开头", key)
			}
		default:
			return fmt.Errorf("端点 %s 的 mode 取值非法：%s（default/path/url）", key, ep.Mode)
		}
		switch ep.Auth {
		case "", "inherit", "bearer", "x-api-key", "x-goog-api-key":
		default:
			return fmt.Errorf("端点 %s 的 auth 取值非法：%s", key, ep.Auth)
		}
		// Gemini 协议模型名在 URL 路径中：自定义地址缺失 {model} 会把所有模型打到同一 URL
		if key == ProtocolKeyGemini && (ep.Mode == "path" || ep.Mode == "url") &&
			!strings.Contains(ep.Value, "{model}") {
			return fmt.Errorf("gemini 端点的自定义地址必须包含 {model} 占位符")
		}
	}
	return nil
}

// IsChatProtocolKey 是否是对话族协议 key（openai_chat / claude_messages / gemini / responses）。
// embeddings 不在其中：非对话模式不进裁决链，只能作为端点地址配置的预留项。
func IsChatProtocolKey(key string) bool {
	return isChatProtocolKey(key)
}

func isChatProtocolKey(key string) bool {
	switch key {
	case ProtocolKeyOpenAIChat, ProtocolKeyClaudeMessages, ProtocolKeyGemini, ProtocolKeyResponses:
		return true
	}
	return false
}
