package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/qianfree/team-api/relay/constant"
)

// TestValidateProtocolSettings_LayeredAdmission 准入按字段分层：
// 协议端点对全部渠道类型开放；default_protocol 仅限 OpenAI 兼容 / New API / Sub2API。
func TestValidateProtocolSettings_LayeredAdmission(t *testing.T) {
	respOnly := ChannelSettings{ProtocolEndpoints: map[string]ProtocolEndpoint{
		ProtocolKeyResponses: {Mode: "default", Auth: "bearer"},
	}}

	t.Run("端点对全部类型开放", func(t *testing.T) {
		for _, pt := range []constant.ProviderType{
			constant.ProviderOpenAI, constant.ProviderNewAPI, constant.ProviderSub2API,
			constant.ProviderDeepSeek, constant.ProviderMoonshot, constant.ProviderZhipu,
			constant.ProviderClaude, constant.ProviderGemini, constant.ProviderVertex,
		} {
			assert.True(t, ProtocolConfigAllowed(int(pt)), pt.String())
			assert.NoError(t, ValidateProtocolSettings(int(pt), respOnly), pt.String())
		}
	})

	t.Run("default_protocol 仅白名单类型", func(t *testing.T) {
		withDefault := respOnly
		withDefault.DefaultProtocol = ProtocolKeyResponses
		for _, pt := range []constant.ProviderType{constant.ProviderOpenAI, constant.ProviderNewAPI, constant.ProviderSub2API} {
			assert.True(t, DefaultProtocolAllowed(int(pt)), pt.String())
			assert.NoError(t, ValidateProtocolSettings(int(pt), withDefault), pt.String())
		}
		for _, pt := range []constant.ProviderType{
			constant.ProviderDeepSeek, constant.ProviderMoonshot, constant.ProviderZhipu,
			constant.ProviderClaude, constant.ProviderGemini, constant.ProviderVertex,
			constant.ProviderAli, constant.ProviderVolcengine,
		} {
			assert.False(t, DefaultProtocolAllowed(int(pt)), pt.String())
			// 非白名单带主协议 → 拒绝（防短路其原生格式推导）
			err := ValidateProtocolSettings(int(pt), withDefault)
			require.Error(t, err, pt.String())
			assert.Contains(t, err.Error(), "不支持配置默认主协议", pt.String())
		}
	})

	t.Run("未启用配置不做准入检查", func(t *testing.T) {
		assert.NoError(t, ValidateProtocolSettings(int(constant.ProviderVertex), ChannelSettings{}))
	})
}
