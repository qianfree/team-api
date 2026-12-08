package handler

import (
	"encoding/json"
	"testing"
)

func TestExtractReasoningEffort(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		// OpenAI chat：顶层 reasoning_effort（o 系 / gpt-5+）
		{"openai effort", `{"model":"gpt-5","reasoning_effort":"high"}`, "high"},
		{"openai effort minimal", `{"reasoning_effort":"minimal"}`, "minimal"},
		// Responses：reasoning.effort
		{"responses effort", `{"model":"gpt-5","reasoning":{"effort":"medium"}}`, "medium"},
		// Claude：output_config.effort（Anthropic 官方强度枚举，优先于 thinking）
		{"claude effort", `{"output_config":{"effort":"max"}}`, "max"},
		{"claude effort xhigh", `{"output_config":{"effort":"xhigh"}}`, "xhigh"},
		{"effort 优先于 thinking", `{"output_config":{"effort":"high"},"thinking":{"type":"adaptive"}}`, "high"},
		// Claude：thinking.budget_tokens → budget:N
		{"claude budget", `{"model":"claude-sonnet-4","thinking":{"type":"enabled","budget_tokens":16000}}`, "budget:16000"},
		// Claude：仅 type=enabled 无预算（playground 开关形态）→ enabled
		{"claude enabled 无预算", `{"thinking":{"type":"enabled"}}`, "enabled"},
		// Claude：adaptive（Claude Code 自适应思考，无 budget）→ adaptive
		{"claude adaptive", `{"thinking":{"type":"adaptive","display":"updates"}}`, "adaptive"},
		// Claude：disabled 与未携带等价 → 空串
		{"claude disabled", `{"thinking":{"type":"disabled"}}`, ""},
		// Gemini：thinkingLevel 枚举优先于 thinkingBudget
		{"gemini level", `{"generationConfig":{"thinkingConfig":{"thinkingLevel":"high"}}}`, "high"},
		{"gemini budget", `{"generationConfig":{"thinkingConfig":{"thinkingBudget":8192}}}`, "budget:8192"},
		{"gemini level 优先", `{"generationConfig":{"thinkingConfig":{"thinkingLevel":"low","thinkingBudget":1024}}}`, "low"},
		// Gemini：原生 REST snake_case 形态（generation_config.thinking_config）
		{"gemini snake_case level", `{"generation_config":{"thinking_config":{"thinking_level":"medium"}}}`, "medium"},
		{"gemini snake_case budget", `{"generation_config":{"thinking_config":{"thinking_budget":4096}}}`, "budget:4096"},
		// Gemini：thinkingBudget=-1 官方「动态思考」哨兵值 → dynamic
		{"gemini budget 动态", `{"generationConfig":{"thinkingConfig":{"thinkingBudget":-1}}}`, "dynamic"},
		// OpenAI gpt-5.1+ 新枚举：none（显式关闭）/ xhigh
		{"openai none", `{"reasoning_effort":"none"}`, "none"},
		{"openai xhigh", `{"reasoning_effort":"xhigh"}`, "xhigh"},
		// 未携带 / 无效值 → 空串
		{"无思考参数", `{"model":"gpt-4o"}`, ""},
		{"空 effort", `{"reasoning_effort":""}`, ""},
		{"budget 非正数", `{"thinking":{"budget_tokens":0}}`, ""},
		// 优先级：OpenAI 顶层命中后不再看 thinking
		{"openai 优先", `{"reasoning_effort":"low","thinking":{"budget_tokens":9999}}`, "low"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var raw map[string]json.RawMessage
			if err := json.Unmarshal([]byte(tt.body), &raw); err != nil {
				t.Fatal(err)
			}
			if got := extractReasoningEffort(raw); got != tt.want {
				t.Errorf("extractReasoningEffort(%s) = %q, want %q", tt.body, got, tt.want)
			}
		})
	}

	// 畸形结构不 panic，返回空串
	var malformed map[string]json.RawMessage
	_ = json.Unmarshal([]byte(`{"reasoning":"not-an-object","thinking":[1,2],"generationConfig":3}`), &malformed)
	if got := extractReasoningEffort(malformed); got != "" {
		t.Errorf("畸形请求体应返回空串, got %q", got)
	}

	// 超长值按字符截断到列宽 VARCHAR(20)
	var long map[string]json.RawMessage
	_ = json.Unmarshal([]byte(`{"reasoning_effort":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`), &long)
	if got := extractReasoningEffort(long); len([]rune(got)) != 20 {
		t.Errorf("超长值应截断到 20 字符, got %d", len([]rune(got)))
	}
}
