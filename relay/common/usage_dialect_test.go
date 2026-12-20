package common

import (
	"encoding/json"
	"testing"

	"github.com/qianfree/team-api/relay/dto"
)

func TestDialectSnapshotCloneIsolation(t *testing.T) {
	orig := &dto.ClaudeUsage{
		InputTokens:              5000,
		OutputTokens:             510,
		CacheReadInputTokens:     4000,
		CacheCreationInputTokens: 3000,
		CacheCreation:            &dto.ClaudeCacheUsage{Ephemeral5mInputTokens: 2000, Ephemeral1hInputTokens: 1000},
		ServerToolUse:            &dto.ClaudeServerToolUsage{Counts: map[string]int{"web_search": 2}},
		ServiceTier:              "standard",
	}
	snap := NewClaudeDialectSnapshot(orig)

	// 修改原对象（含嵌套指针与 map），快照不受影响
	orig.InputTokens = 99999
	orig.CacheCreation.Ephemeral5mInputTokens = 99999
	orig.ServerToolUse.Counts["web_search"] = 99999

	if snap.Claude.InputTokens != 5000 {
		t.Errorf("snapshot InputTokens = %d, want 5000", snap.Claude.InputTokens)
	}
	if snap.Claude.CacheCreation.Ephemeral5mInputTokens != 2000 {
		t.Errorf("snapshot 5m tokens = %d, want 2000", snap.Claude.CacheCreation.Ephemeral5mInputTokens)
	}
	if snap.Claude.ServerToolUse.Count("web_search") != 2 {
		t.Errorf("snapshot web_search count = %d, want 2", snap.Claude.ServerToolUse.Count("web_search"))
	}

	// Clone 的快照同样与源快照隔离
	clone := snap.Clone()
	snap.Claude.CacheCreation.Ephemeral1hInputTokens = 88888
	if clone.Claude.CacheCreation.Ephemeral1hInputTokens != 1000 {
		t.Errorf("clone 1h tokens = %d, want 1000", clone.Claude.CacheCreation.Ephemeral1hInputTokens)
	}
}

func TestDialectSnapshotSetRawTruncation(t *testing.T) {
	snap := &DialectSnapshot{Semantic: DialectSemanticOpenAI}
	small := []byte(`{"prompt_tokens":1}`)
	snap.SetRaw(small)
	if string(snap.Raw) != string(small) {
		t.Errorf("small raw = %s", snap.Raw)
	}

	big := make([]byte, RawUsageLimit+100)
	for i := range big {
		big[i] = 'a'
	}
	snap.SetRaw(big)
	if len(snap.Raw) > RawUsageLimit+64 {
		t.Errorf("truncated raw len = %d, exceeds limit+marker", len(snap.Raw))
	}
	if string(snap.Raw[len(snap.Raw)-len(`{"truncated":true}`):]) == "" {
		t.Error("truncated marker missing")
	}
}

func TestDialectSnapshotHasTokens(t *testing.T) {
	if (*DialectSnapshot)(nil).HasTokens() {
		t.Error("nil snapshot should not have tokens")
	}
	if (&DialectSnapshot{Semantic: DialectSemanticOpenAI}).HasTokens() {
		t.Error("empty snapshot should not have tokens")
	}
	if !(&DialectSnapshot{OpenAI: &dto.UsageWithDetails{PromptTokens: 1}}).HasTokens() {
		t.Error("openai snapshot with prompt tokens should have tokens")
	}
	if !(&DialectSnapshot{Claude: &dto.ClaudeUsage{CacheReadInputTokens: 1}}).HasTokens() {
		t.Error("claude snapshot with cache read should have tokens")
	}
	if !(&DialectSnapshot{Gemini: &dto.GeminiUsageMetadata{ThoughtsTokenCount: 1}}).HasTokens() {
		t.Error("gemini snapshot with thoughts should have tokens")
	}
}

// 三协议各构建一例 Usage，验证 BuildUsageDetailDoc 三层组装
func TestBuildUsageDetailDocThreeDialects(t *testing.T) {
	// Claude：方言快照 + 归一层（三项并列口径）
	claudeUsage := &Usage{
		PromptTokens:        5000,
		CompletionTokens:    510,
		TotalTokens:         5510,
		CacheCreationTokens: 3000,
		PromptTokensDetails: &TokenDetails{
			CachedTokens:         4000,
			CachedCreationTokens: 3000,
		},
		Dialect: NewClaudeDialectSnapshot(&dto.ClaudeUsage{
			InputTokens:              5000,
			OutputTokens:             510,
			CacheReadInputTokens:     4000,
			CacheCreationInputTokens: 3000,
		}),
	}
	doc := BuildUsageDetailDoc(claudeUsage)
	if doc.V != UsageDetailVersion || doc.Semantic != DialectSemanticAnthropic || doc.Source != DialectSourceClaudeMessages {
		t.Errorf("claude doc meta = %+v", doc)
	}
	if doc.Normalized.PromptTokens != 5000 || doc.Normalized.CacheIncludedInPrompt {
		t.Errorf("claude normalized = %+v", doc.Normalized)
	}
	var snap DialectSnapshot
	if err := json.Unmarshal(doc.Snapshot, &snap); err != nil {
		t.Fatalf("snapshot unmarshal: %v", err)
	}
	if snap.Claude == nil || snap.Claude.CacheReadInputTokens != 4000 {
		t.Errorf("claude snapshot = %+v", snap.Claude)
	}
	if len(doc.Raw) > 0 {
		t.Error("claude usage without raw should produce empty raw layer")
	}

	// OpenAI：含缓存子集口径 + raw 原文
	openaiUsage := &Usage{
		PromptTokens:          12000,
		CompletionTokens:      510,
		TotalTokens:           12510,
		CacheIncludedInPrompt: true,
		PromptTokensDetails:   &TokenDetails{CachedTokens: 4000},
		ToolCalls:             map[string]int{"web_search": 1},
		Facts:                 map[string]float64{"audio_seconds": 3.5},
		Dialect:               NewOpenAIDialectSnapshot(&dto.UsageWithDetails{PromptTokens: 12000, CompletionTokens: 510}, DialectSourceOAIChat),
	}
	if openaiUsage.Dialect != nil {
		openaiUsage.Dialect.SetRaw([]byte(`{"prompt_tokens":12000}`))
	}
	doc2 := BuildUsageDetailDoc(openaiUsage)
	if doc2.Semantic != DialectSemanticOpenAI || !doc2.Normalized.CacheIncludedInPrompt {
		t.Errorf("openai doc = %+v", doc2)
	}
	if doc2.Normalized.Tools["web_search"] != 1 || doc2.Normalized.Facts["audio_seconds"] != 3.5 {
		t.Errorf("openai normalized tools/facts = %+v", doc2.Normalized)
	}
	if string(doc2.Raw) != `{"prompt_tokens":12000}` {
		t.Errorf("openai raw = %s", doc2.Raw)
	}
	// 快照序列化不应重复包含 raw（独立放顶层）
	var snap2 DialectSnapshot
	if err := json.Unmarshal(doc2.Snapshot, &snap2); err != nil {
		t.Fatalf("snapshot unmarshal: %v", err)
	}
	if len(snap2.Raw) != 0 {
		t.Error("snapshot layer should not embed raw")
	}

	// Gemini：含 toolUse 并入后的含缓存口径
	geminiUsage := &Usage{
		PromptTokens:          5512, // prompt 5000 + toolUse 512
		CompletionTokens:      510,
		CacheIncludedInPrompt: true,
		PromptTokensDetails:   &TokenDetails{CachedTokens: 4000},
		Dialect:               NewGeminiDialectSnapshot(&dto.GeminiUsageMetadata{PromptTokenCount: 5000, ToolUsePromptTokenCount: 512, CachedContentTokenCount: 4000}),
	}
	doc3 := BuildUsageDetailDoc(geminiUsage)
	if doc3.Semantic != DialectSemanticGemini || doc3.Source != DialectSourceGemini {
		t.Errorf("gemini doc meta = %+v", doc3)
	}
}

func TestBuildUsageDetailDocNilCases(t *testing.T) {
	if BuildUsageDetailDoc(nil) != nil {
		t.Error("nil usage should produce nil doc")
	}
	// 全零且无快照 → nil（不产生空文档）
	if BuildUsageDetailDoc(&Usage{}) != nil {
		t.Error("all-zero usage without dialect should produce nil doc")
	}
}

func TestParseUsageDetailNormalized(t *testing.T) {
	if ParseUsageDetailNormalized(nil) != nil || ParseUsageDetailNormalized(12345) != nil {
		t.Error("invalid input should return nil")
	}
	if ParseUsageDetailNormalized("not json") != nil {
		t.Error("invalid json should return nil")
	}

	usage := &Usage{
		PromptTokens:          100,
		CompletionTokens:      20,
		CacheIncludedInPrompt: true,
		Dialect:               NewOpenAIDialectSnapshot(&dto.UsageWithDetails{PromptTokens: 100}, DialectSourceOAIChat),
	}
	if usage.Dialect != nil {
		usage.Dialect.SetRaw([]byte(`{"prompt_tokens":100}`))
	}
	data, err := json.Marshal(BuildUsageDetailDoc(usage))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	nu := ParseUsageDetailNormalized(string(data))
	if nu == nil || nu.PromptTokens != 100 || !nu.CacheIncludedInPrompt {
		t.Errorf("normalized = %+v", nu)
	}
}

func TestApplyPromptCacheHitFallback(t *testing.T) {
	// 无 details：回填 hit
	u := &Usage{PromptTokens: 100}
	ApplyPromptCacheHitFallback(u, 60)
	if u.PromptTokensDetails == nil || u.PromptTokensDetails.CachedTokens != 60 {
		t.Errorf("fallback cached = %+v", u.PromptTokensDetails)
	}

	// 官方字段已存在：不覆盖（双报防御）
	u2 := &Usage{PromptTokensDetails: &TokenDetails{CachedTokens: 55}}
	ApplyPromptCacheHitFallback(u2, 60)
	if u2.PromptTokensDetails.CachedTokens != 55 {
		t.Errorf("official field overwritten: %d", u2.PromptTokensDetails.CachedTokens)
	}

	// hit 为 0：不动作
	u3 := &Usage{}
	ApplyPromptCacheHitFallback(u3, 0)
	if u3.PromptTokensDetails != nil {
		t.Error("zero hit should not create details")
	}
}
