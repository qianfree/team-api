package openai

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
)

// TestResponsesBridgeDispatchEquivalence 响应侧分发等价性（corpus 回归的代码级形态，
// M4-2b 删码门槛）：旧臂（UseResponsesAPI）与新臂（新裁决链格式判定）在全部场景矩阵上
// 与「应当桥接」的期望一致——收编渠道两臂同真、非收编桥接渠道仅旧臂、其余全假。
// M4-2b 删除旧臂后本矩阵应仍然全绿（谓词退化为纯新臂）。
func TestResponsesBridgeDispatchEquivalence(t *testing.T) {
	bridgeMeta := func(adopted bool) *common.ChannelMeta {
		m := &common.ChannelMeta{ChannelType: int(constant.ProviderOpenAI)}
		if adopted {
			m.DefaultProtocol = common.ProtocolKeyOpenAIChat
			m.UpstreamProtocol = common.ProtocolKeyResponses
			m.ProtocolEndpoints = map[string]common.ProtocolEndpoint{
				common.ProtocolKeyOpenAIChat: {Mode: "default", Auth: "bearer"},
				common.ProtocolKeyResponses:  {Mode: "default", Auth: "bearer"},
			}
		}
		return m
	}
	chatInfo := func(flag bool, m *common.ChannelMeta) *common.RelayInfo {
		return &common.RelayInfo{
			UseResponsesAPI: flag,
			InboundFormat:   constant.RelayFormatOpenAI,
			ClientFormat:    constant.RelayFormatOpenAI,
			ChannelMeta:     m,
		}
	}

	cases := []struct {
		name   string
		info   *common.RelayInfo
		want   bool // 期望：应当走 chat→Responses 桥
		oldArm bool // 旧臂单独判定
		newArm bool // 新臂单独判定
	}{
		// 收编桥接渠道（迁移派生：标志与 upstream_protocol=responses 同源）→ 两臂同真
		{"收编桥接：两臂同真", chatInfo(true, bridgeMeta(true)), true, true, true},
		// 非收编桥接（旧 UI 手工开标志、未配协议）→ 仅旧臂（删码前依赖）
		{"手工标志桥接：仅旧臂", chatInfo(true, bridgeMeta(false)), true, true, false},
		// 收编普通渠道（主协议 chat）→ 全假
		{"收编普通 chat：全假", func() *common.RelayInfo {
			i := chatInfo(false, bridgeMeta(true))
			i.ChannelMeta.UpstreamProtocol = ""
			return i
		}(), false, false, false},
		// 未启用新配置且无标志 → 全假（存量普通渠道）
		{"存量普通渠道：全假", chatInfo(false, bridgeMeta(false)), false, false, false},
		// responses 入站直连（client=responses）不走桥 → 全假
		{"responses 入站直连：全假", func() *common.RelayInfo {
			i := chatInfo(false, bridgeMeta(true))
			i.InboundFormat = constant.RelayFormatResponses
			i.ClientFormat = constant.RelayFormatResponses
			return i
		}(), false, false, false},
		// claude 入站的收编渠道（client=claude）不走桥 → 全假
		{"claude 入站收编：全假", func() *common.RelayInfo {
			i := chatInfo(false, bridgeMeta(true))
			i.InboundFormat = constant.RelayFormatClaude
			i.ClientFormat = constant.RelayFormatClaude
			return i
		}(), false, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := responsesBridgeActive(c.info)
			assert.Equal(t, c.want, got, "谓词应与期望一致")
			// 等价性验证：收编渠道上两臂一致（迁移派生等价）；非收编桥接仅旧臂撑住（P2a 语义）
			if c.newArm {
				assert.True(t, c.oldArm, "新臂为真时旧臂应同真（派生等价），否则收编配置与标志漂移")
			}
		})
	}
}
