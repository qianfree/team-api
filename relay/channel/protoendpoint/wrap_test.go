package protoendpoint

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
)

// TestOfficialURL 按协议 key 的官方路径模板（P2b 切换：URL 不依赖 target adaptor 标志位）
func TestOfficialURL(t *testing.T) {
	info := &common.RelayInfo{ChannelMeta: &common.ChannelMeta{
		BaseURL: "https://up.example.com", UpstreamModelName: "gpt-x",
	}}
	for key, want := range map[string]string{
		common.ProtocolKeyOpenAIChat:     "https://up.example.com/v1/chat/completions",
		common.ProtocolKeyResponses:      "https://up.example.com/v1/responses",
		common.ProtocolKeyEmbeddings:     "https://up.example.com/v1/embeddings",
		common.ProtocolKeyClaudeMessages: "https://up.example.com/v1/messages",
		common.ProtocolKeyGemini:         "https://up.example.com/v1beta/models/gpt-x:generateContent",
	} {
		e := &endpointAdaptor{key: key, info: info, ep: common.ProtocolEndpoint{Mode: "default"}}
		got, err := e.officialURL(info)
		assert.NoError(t, err, key)
		assert.Equal(t, want, got, key)
	}
	// 流式 gemini → streamGenerateContent?alt=sse
	info.IsStream = true
	e := &endpointAdaptor{key: common.ProtocolKeyGemini, info: info}
	got, _ := e.officialURL(info)
	assert.Equal(t, "https://up.example.com/v1beta/models/gpt-x:streamGenerateContent?alt=sse", got)
	_ = constant.RelayFormatOpenAI
}
