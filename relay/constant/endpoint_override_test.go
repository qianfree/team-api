package constant

import (
	"testing"
)

// TestNormalizeEndpointOverrides 端点覆盖校验与归一化：类型门禁、键白名单、
// 路径合法性、空值清除。
func TestNormalizeEndpointOverrides(t *testing.T) {
	cases := []struct {
		name      string
		provider  ProviderType
		overrides map[string]string
		want      map[string]string
		wantErr   bool
	}{
		{
			name:      "空map归一为nil",
			provider:  ProviderOpenAI,
			overrides: map[string]string{},
			want:      nil,
		},
		{
			name:      "nil直接返回nil",
			provider:  ProviderOpenAI,
			overrides: nil,
			want:      nil,
		},
		{
			name:     "白名单类型合法路径",
			provider: ProviderNewAPI,
			overrides: map[string]string{
				EndpointKeyChatCompletions: "/api/v2/chat",
				EndpointKeyResponses:       "/v1/responses",
			},
			want: map[string]string{
				EndpointKeyChatCompletions: "/api/v2/chat",
				EndpointKeyResponses:       "/v1/responses",
			},
		},
		{
			name:     "空值键被清除(全空归一为nil)",
			provider: ProviderSub2API,
			overrides: map[string]string{
				EndpointKeyChatCompletions: "",
				EndpointKeyClaudeMessages:  "",
			},
			want: nil,
		},
		{
			name:     "混合空值只留非空",
			provider: ProviderOpenAI,
			overrides: map[string]string{
				EndpointKeyChatCompletions: "/api/v2/chat",
				EndpointKeyClaudeMessages:  "",
			},
			want: map[string]string{EndpointKeyChatCompletions: "/api/v2/chat"},
		},
		{name: "非白名单类型报错(厂商)", provider: ProviderZhipu,
			overrides: map[string]string{EndpointKeyChatCompletions: "/api/v2/chat"}, wantErr: true},
		{name: "非白名单类型报错(Codex)", provider: ProviderCodex,
			overrides: map[string]string{EndpointKeyResponses: "/v1/responses"}, wantErr: true},
		{name: "非法键报错", provider: ProviderOpenAI,
			overrides: map[string]string{"embeddings": "/v1/embeddings"}, wantErr: true},
		{name: "相对路径报错", provider: ProviderOpenAI,
			overrides: map[string]string{EndpointKeyChatCompletions: "api/v2/chat"}, wantErr: true},
		{name: "含协议头报错", provider: ProviderOpenAI,
			overrides: map[string]string{EndpointKeyChatCompletions: "https://x.com/v1/chat"}, wantErr: true},
		{name: "含查询串报错", provider: ProviderOpenAI,
			overrides: map[string]string{EndpointKeyChatCompletions: "/v1/chat?x=1"}, wantErr: true},
		{name: "含锚点报错", provider: ProviderOpenAI,
			overrides: map[string]string{EndpointKeyChatCompletions: "/v1/chat#frag"}, wantErr: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := NormalizeEndpointOverrides(c.provider, c.overrides)
			if c.wantErr {
				if err == nil {
					t.Fatalf("期望报错，got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf(" unexpected error: %v", err)
			}
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for k, v := range c.want {
				if got[k] != v {
					t.Errorf("key %q: got %q, want %q", k, got[k], v)
				}
			}
		})
	}
}

// TestSupportsEndpointOverride 类型白名单：仅 OpenAI / New API / Sub2API / Team API。
func TestSupportsEndpointOverride(t *testing.T) {
	for _, p := range []ProviderType{ProviderOpenAI, ProviderNewAPI, ProviderSub2API, ProviderTeamAPI} {
		if !SupportsEndpointOverride(p) {
			t.Errorf("%s 应支持端点覆盖", p.String())
		}
	}
	for _, p := range []ProviderType{ProviderZhipu, ProviderClaude, ProviderAzure, ProviderCloudflare, ProviderVertex, ProviderAWS, ProviderCodex} {
		if SupportsEndpointOverride(p) {
			t.Errorf("%s 不应支持端点覆盖", p.String())
		}
	}
}
