package helper

import (
	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
)

// EndpointPath 返回当前请求实际使用的端点路径：命中覆盖（白名单类型 + 该端点键
// 已配置）返回覆盖路径，否则返回 defaultPath。
//
// key 由调用方按「实际命中的端点」显式传入（constant.EndpointKey*）——如
// chat_via_responses 桥接虽是 chat 入站，命中的却是 responses 端点，应传 responses 键。
// 最终 URL = 归一化 base_url + 返回值（与适配器默认后缀同构拼接，带前缀的反代根
// 如 https://corp.example.com/llm 也能正确表达）。
func EndpointPath(info *common.RelayInfo, key, defaultPath string) string {
	if info == nil || info.ChannelMeta == nil {
		return defaultPath
	}
	if !constant.SupportsEndpointOverride(constant.ProviderType(info.ChannelMeta.ChannelType)) {
		return defaultPath
	}
	if path, ok := info.ChannelMeta.Settings.EndpointOverrides[key]; ok && path != "" {
		return path
	}
	return defaultPath
}
