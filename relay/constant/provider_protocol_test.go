package constant

import "testing"

// TestNormalizeUpstreamProtocol 覆盖渠道级上游协议的归一化规则：
// Codex 锁定 responses（显式传其它值拒绝）、OpenAI 空值默认 dual、
// 其余类型不接受该设置（协议由渠道类型自身决定）。
func TestNormalizeUpstreamProtocol(t *testing.T) {
	cases := []struct {
		name      string
		provider  ProviderType
		requested string
		want      string
		wantErr   bool
	}{
		// Codex：结构性 responses-only，一切路径归一为 responses
		{"codex/empty", ProviderCodex, "", UpstreamProtocolResponses, false},
		{"codex/responses", ProviderCodex, UpstreamProtocolResponses, UpstreamProtocolResponses, false},
		{"codex/chat-rejected", ProviderCodex, UpstreamProtocolChat, "", true},
		{"codex/dual-rejected", ProviderCodex, UpstreamProtocolDual, "", true},

		// OpenAI：空值默认 dual，三个合法值原样通过，非法值拒绝
		{"openai/empty-defaults-dual", ProviderOpenAI, "", UpstreamProtocolDual, false},
		{"openai/chat", ProviderOpenAI, UpstreamProtocolChat, UpstreamProtocolChat, false},
		{"openai/responses", ProviderOpenAI, UpstreamProtocolResponses, UpstreamProtocolResponses, false},
		{"openai/dual", ProviderOpenAI, UpstreamProtocolDual, UpstreamProtocolDual, false},
		{"openai/invalid", ProviderOpenAI, "gRPC", "", true},

		// 其余类型：协议非可配置项，仅接受空值
		{"claude/empty-ok", ProviderClaude, "", "", false},
		{"claude/set-rejected", ProviderClaude, UpstreamProtocolDual, "", true},
		{"gemini/set-rejected", ProviderGemini, UpstreamProtocolChat, "", true},
		{"newapi/set-rejected", ProviderNewAPI, UpstreamProtocolResponses, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeUpstreamProtocol(tc.provider, tc.requested)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// TestProtocolFlags 枚举 → 派生布尔（调度目录 SupportsResponses / ChatViaResponses）：
// dual=responses 直连 + chat 直连、responses=responses 直连 + chat 桥接、
// chat/空/未知值=chat-only（responses 入站经转换兜底）。未知值保守回落而非放行。
func TestProtocolFlags(t *testing.T) {
	cases := []struct {
		protocol     string
		wantSupports bool
		wantVia      bool
	}{
		{UpstreamProtocolDual, true, false},
		{UpstreamProtocolResponses, true, true},
		{UpstreamProtocolChat, false, false},
		{"", false, false},      // 未配置 = chat-only 行为
		{"dualx", false, false}, // 未知值保守回落，不当作 responses-native
	}
	for _, tc := range cases {
		t.Run("protocol="+tc.protocol, func(t *testing.T) {
			supports, via := ProtocolFlags(tc.protocol)
			if supports != tc.wantSupports || via != tc.wantVia {
				t.Fatalf("got (%v,%v), want (%v,%v)", supports, via, tc.wantSupports, tc.wantVia)
			}
		})
	}
}
