package helper

import (
	"testing"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
)

// TestEndpointPath 端点路径覆盖命中规则：白名单类型 + 键已配置才替换，其余回落默认。
func TestEndpointPath(t *testing.T) {
	mkInfo := func(channelType constant.ProviderType, overrides map[string]string) *common.RelayInfo {
		return &common.RelayInfo{
			ChannelMeta: &common.ChannelMeta{
				ChannelType: int(channelType),
				Settings: common.ChannelSettings{
					EndpointOverrides: overrides,
				},
			},
		}
	}

	cases := []struct {
		name        string
		info        *common.RelayInfo
		key         string
		defaultPath string
		want        string
	}{
		{
			name:        "白名单类型命中覆盖",
			info:        mkInfo(constant.ProviderOpenAI, map[string]string{constant.EndpointKeyChatCompletions: "/api/v2/chat"}),
			key:         constant.EndpointKeyChatCompletions,
			defaultPath: "/v1/chat/completions",
			want:        "/api/v2/chat",
		},
		{
			name:        "未配置回落默认",
			info:        mkInfo(constant.ProviderOpenAI, nil),
			key:         constant.EndpointKeyChatCompletions,
			defaultPath: "/v1/chat/completions",
			want:        "/v1/chat/completions",
		},
		{
			name:        "键存在但值为空串回落默认",
			info:        mkInfo(constant.ProviderOpenAI, map[string]string{constant.EndpointKeyResponses: ""}),
			key:         constant.EndpointKeyResponses,
			defaultPath: "/v1/responses",
			want:        "/v1/responses",
		},
		{
			name:        "其它键已配置不影响本键",
			info:        mkInfo(constant.ProviderNewAPI, map[string]string{constant.EndpointKeyChatCompletions: "/api/v2/chat"}),
			key:         constant.EndpointKeyClaudeMessages,
			defaultPath: "/v1/messages",
			want:        "/v1/messages",
		},
		{
			name:        "白名单外类型不生效(厂商类型)",
			info:        mkInfo(constant.ProviderZhipu, map[string]string{constant.EndpointKeyChatCompletions: "/api/v2/chat"}),
			key:         constant.EndpointKeyChatCompletions,
			defaultPath: "/api/paas/v4/chat/completions",
			want:        "/api/paas/v4/chat/completions",
		},
		{
			name:        "白名单外类型不生效(Azure复用openai适配器)",
			info:        mkInfo(constant.ProviderAzure, map[string]string{constant.EndpointKeyChatCompletions: "/api/v2/chat"}),
			key:         constant.EndpointKeyChatCompletions,
			defaultPath: "/v1/chat/completions",
			want:        "/v1/chat/completions",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := EndpointPath(c.info, c.key, c.defaultPath); got != c.want {
				t.Errorf("EndpointPath() = %q, want %q", got, c.want)
			}
		})
	}
}
