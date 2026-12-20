package relaykit_bridge

import (
	"context"
	"testing"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
)

// TestCaptureProtocolMatchesEffectiveUpstreamFormat 守卫 common.DebugAttempt.CaptureProtocol
// 与本包 EffectiveUpstreamFormat 的推导一致性。两者按同序复刻（common 不能反向 import
// 本包会循环依赖），本矩阵保证任何一侧调整判定顺序/语义时另一侧立即失配暴露漂移：
//   - 转换路径矩阵（passthrough=false）：CaptureProtocol 标注的上游格式必须与
//     EffectiveUpstreamFormat 的返回值一致——这是 relay 实际转发路径的同一个真相源；
//   - 直传矩阵（passthrough=true）：PassThroughBodyEnabled 请求不经 convertRequestViaRelaykit
//     （CanPassthrough 判定先行短路），EffectiveUpstreamFormat 从不消费该输入，单独
//     断言 CaptureProtocol 侧语义（bridge=pass_through、上游格式=客户端原始格式）；
//   - 直传排除矩阵（passthroughExcluded=true）：显式开直连但 CanPassthrough 排除的
//     组合实际仍走转换路径，标注不得记 pass_through，落后续分支后须与
//     EffectiveUpstreamFormat 一致。
//
// 矩阵只枚举 buildRelayInfo 实际可能产出的组合：UseResponsesAPI 仅出现在
// ChatViaResponses 渠道的 chat 入站（relay_handler 在 buildRelayInfo 设置），
// 不会与 Claude 入站同时出现；info.ChannelMeta 恒非空（EffectiveUpstreamFormat
// 解引用该字段，转换路径上游无 nil meta）。
func TestCaptureProtocolMatchesEffectiveUpstreamFormat(t *testing.T) {
	zhipu := int(constant.ProviderZhipu)
	openaiType := int(constant.ProviderOpenAI)
	deepseek := int(constant.ProviderDeepSeek)
	claudeProvider := int(constant.ProviderClaude)
	geminiProvider := int(constant.ProviderGemini)
	vertex := int(constant.ProviderVertex)
	ollama := int(constant.ProviderOllama)
	teamAPI := int(constant.ProviderTeamAPI)

	cases := []struct {
		name string
		info *common.RelayInfo
		// passThrough：显式直连且未被排除，请求原样透传（EffectiveUpstreamFormat 不消费）
		passThrough bool
		// passThroughExcluded：显式直连但命中 CanPassthrough 排除项（handler.CanPassthrough
		// 同判据），实际仍走转换路径，与转换路径矩阵同样对照 EffectiveUpstreamFormat
		passThroughExcluded bool
	}{
		// === 转换路径矩阵 ===
		{name: "智谱 Claude 入站直通 Anthropic 端点",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatClaude, RelayMode: int(constant.RelayModeClaudeMessages),
				ChannelMeta: &common.ChannelMeta{ChannelType: zhipu, SupportsResponses: true}}},
		{name: "智谱 Responses 入站直连",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatResponses, RelayMode: int(constant.RelayModeResponses),
				ChannelMeta: &common.ChannelMeta{ChannelType: zhipu, SupportsResponses: true}}},
		{name: "智谱 chat 入站走主协议",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeChatCompletions),
				ChannelMeta: &common.ChannelMeta{ChannelType: zhipu, SupportsResponses: true}}},
		{name: "智谱 gemini 入站转 openai",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatGemini, RelayMode: int(constant.RelayModeGeminiChat),
				ChannelMeta: &common.ChannelMeta{ChannelType: zhipu, SupportsResponses: true}}},
		{name: "chat 入站经 Responses 桥接",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeChatCompletions),
				UseResponsesAPI: true, ChannelMeta: &common.ChannelMeta{ChannelType: openaiType, ChatViaResponses: true}}},
		{name: "Responses 入站撞 chat_via_responses 渠道直连",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatResponses, RelayMode: int(constant.RelayModeResponses),
				ChannelMeta: &common.ChannelMeta{ChannelType: openaiType, ChatViaResponses: true}}},
		{name: "openai 渠道 Responses 入站无能力位转 chat",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatResponses, RelayMode: int(constant.RelayModeResponses),
				ChannelMeta: &common.ChannelMeta{ChannelType: openaiType}}},
		{name: "openai 渠道 Responses 能力位直连",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatResponses, RelayMode: int(constant.RelayModeResponses),
				ChannelMeta: &common.ChannelMeta{ChannelType: openaiType, SupportsResponses: true}}},
		{name: "deepseek Claude 入站直通 Anthropic 端点",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatClaude, RelayMode: int(constant.RelayModeClaudeMessages),
				ChannelMeta: &common.ChannelMeta{ChannelType: deepseek}}},
		{name: "Claude 渠道 chat 入站转 claude",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeChatCompletions),
				ChannelMeta: &common.ChannelMeta{ChannelType: claudeProvider}}},
		{name: "Claude 渠道 claude 入站同构",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatClaude, RelayMode: int(constant.RelayModeClaudeMessages),
				ChannelMeta: &common.ChannelMeta{ChannelType: claudeProvider}}},
		{name: "Gemini 渠道 chat 入站转 gemini",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeChatCompletions),
				ChannelMeta: &common.ChannelMeta{ChannelType: geminiProvider}}},
		{name: "Vertex Gemini 模型 chat 入站转 gemini",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeChatCompletions),
				ChannelMeta: &common.ChannelMeta{ChannelType: vertex, UpstreamModelName: "gemini-2.0-flash"}},
		},
		{name: "Vertex Claude 模型 chat 入站转 claude",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeChatCompletions),
				ChannelMeta: &common.ChannelMeta{ChannelType: vertex, UpstreamModelName: "claude-3-7-sonnet@anthropic"}},
		},
		{name: "Vertex Claude 模型 claude 入站同构",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatClaude, RelayMode: int(constant.RelayModeClaudeMessages),
				ChannelMeta: &common.ChannelMeta{ChannelType: vertex, UpstreamModelName: "claude-3-7-sonnet@anthropic"}},
		},
		{name: "Vertex Claude 模型 gemini 入站转 claude",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatGemini, RelayMode: int(constant.RelayModeGeminiChat),
				ChannelMeta: &common.ChannelMeta{ChannelType: vertex, UpstreamModelName: "claude-3-7-sonnet@anthropic"}},
		},
		{name: "Ollama 渠道 chat 入站转 ollama",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeChatCompletions),
				ChannelMeta: &common.ChannelMeta{ChannelType: ollama}},
		},
		{name: "TeamAPI 聚合 chat 入站原生透传",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeChatCompletions),
				ChannelMeta: &common.ChannelMeta{ChannelType: teamAPI}}},
		{name: "TeamAPI 聚合 claude 入站原生透传",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatClaude, RelayMode: int(constant.RelayModeClaudeMessages),
				ChannelMeta: &common.ChannelMeta{ChannelType: teamAPI}}},
		{name: "TeamAPI 聚合 gemini 入站原生透传",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatGemini, RelayMode: int(constant.RelayModeGeminiChat),
				ChannelMeta: &common.ChannelMeta{ChannelType: teamAPI}}},
		{name: "TeamAPI 聚合 Responses 入站转 openai",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatResponses, RelayMode: int(constant.RelayModeResponses),
				ChannelMeta: &common.ChannelMeta{ChannelType: teamAPI}}},

		// === 直传矩阵（CaptureProtocol 独有语义） ===
		{name: "openai 渠道显式直传",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeChatCompletions),
				ChannelMeta: &common.ChannelMeta{ChannelType: openaiType,
					Settings: common.ChannelSettings{PassThroughBodyEnabled: true}}},
			passThrough: true},
		{name: "openai 渠道显式直传 claude 入站",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatClaude, RelayMode: int(constant.RelayModeClaudeMessages),
				ChannelMeta: &common.ChannelMeta{ChannelType: openaiType,
					Settings: common.ChannelSettings{PassThroughBodyEnabled: true}}},
			passThrough: true},

		// === 直传排除矩阵（CanPassthrough 排除项，实际仍走转换路径） ===
		{name: "chat_via_responses 渠道显式直传 chat 入站仍桥接",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeChatCompletions),
				UseResponsesAPI: true, // relay_handler.buildRelayInfo 对 ChatViaResponses+chat 入站设置
				ChannelMeta: &common.ChannelMeta{ChannelType: openaiType, ChatViaResponses: true,
					Settings: common.ChannelSettings{PassThroughBodyEnabled: true}}},
			passThroughExcluded: true},
		{name: "Vertex Claude 模型显式直传仍走 adaptor",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatClaude, RelayMode: int(constant.RelayModeClaudeMessages),
				ChannelMeta: &common.ChannelMeta{ChannelType: vertex, UpstreamModelName: "claude-3-7-sonnet@anthropic",
					Settings: common.ChannelSettings{PassThroughBodyEnabled: true}}},
			passThroughExcluded: true},
		{name: "Gemini 图片生成显式直传仍走 adaptor",
			info: &common.RelayInfo{InboundFormat: constant.RelayFormatOpenAI, RelayMode: int(constant.RelayModeImagesGenerations),
				ChannelMeta: &common.ChannelMeta{ChannelType: geminiProvider,
					Settings: common.ChannelSettings{PassThroughBodyEnabled: true}}},
			passThroughExcluded: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conv := captureProtocolConversion(t, tc.info)

			if tc.passThrough {
				// 直传请求不经转换路径，EffectiveUpstreamFormat 无对应输入可对照；
				// 断言 CaptureProtocol 的直传语义：上游=客户端原始格式 + bridge 标记
				if conv.Bridge != "pass_through" {
					t.Errorf("显式直传应标注 bridge=pass_through，实际 %q", conv.Bridge)
				}
				if conv.UpstreamFormat != conv.ClientFormat {
					t.Errorf("直传上游格式 %q 应等于客户端格式 %q", conv.UpstreamFormat, conv.ClientFormat)
				}
				return
			}

			want := EffectiveUpstreamFormat(tc.info)
			if conv.UpstreamFormat != string(want) {
				t.Errorf("CaptureProtocol 推导上游格式 %q，EffectiveUpstreamFormat 推导 %q——两处判定漂移",
					conv.UpstreamFormat, want)
			}
			if tc.passThroughExcluded && conv.Bridge == "pass_through" {
				t.Errorf("直传排除组合（实际仍走转换路径）不得标注 pass_through")
			}
		})
	}
}

// captureProtocolConversion 跑一遍 DebugSession/DebugAttempt 的协议捕获链路，返回落库
// 记录中的协议转换信息（DebugAttempt.conversion 未导出，经 SubmitDebugLog 钩子读取）。
func captureProtocolConversion(t *testing.T, info *common.RelayInfo) *common.DebugConversion {
	t.Helper()

	var captured *common.DebugLogRecord
	prevHook := common.SubmitDebugLog
	common.SubmitDebugLog = func(_ context.Context, rec *common.DebugLogRecord) {
		captured = rec
	}
	defer func() { common.SubmitDebugLog = prevHook }()

	s := common.NewDebugSession("parity-test", 1, 1, 1, "/v1/chat/completions")
	attempt := s.BeginAttempt(&common.ChannelSelection{
		ChannelID:   1,
		ChannelType: info.ChannelMeta.ChannelType,
	}, "m", "chat_completions", false, 0)
	attempt.CaptureProtocol(info)
	attempt.Submit(nil)

	if captured == nil || captured.Conversion == nil {
		t.Fatal("SubmitDebugLog 钩子未捕获到含协议转换信息的调试记录")
	}
	return captured.Conversion
}
