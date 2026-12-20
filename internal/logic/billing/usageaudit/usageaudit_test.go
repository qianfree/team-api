package usageaudit

import (
	"encoding/json"
	"testing"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/dto"
)

// Claude 方言：三项并列不扣减，TTL 双桶优先
func TestDecodeClaude(t *testing.T) {
	c, ok := Decode(&common.DialectSnapshot{
		Semantic: common.DialectSemanticAnthropic,
		Claude: &dto.ClaudeUsage{
			InputTokens: 5000, OutputTokens: 510,
			CacheReadInputTokens:     4000,
			CacheCreationInputTokens: 3000,
			CacheCreation:            &dto.ClaudeCacheUsage{Ephemeral5mInputTokens: 2000, Ephemeral1hInputTokens: 1000},
		},
	})
	if !ok {
		t.Fatal("expected ok")
	}
	if c.BaseInput != 5000 || c.CacheRead != 4000 || c.CC5m != 2000 || c.CC1h != 1000 || c.CCTotal != 3000 || c.Output != 510 {
		t.Errorf("claude counts = %+v", c)
	}
	if !c.HasTTLDetail {
		t.Error("HasTTLDetail = false, want true")
	}

	// 无 TTL 子对象：合并桶全按短桶
	c2, _ := Decode(&common.DialectSnapshot{
		Semantic: common.DialectSemanticAnthropic,
		Claude: &dto.ClaudeUsage{
			InputTokens: 100, CacheCreationInputTokens: 700,
		},
	})
	if c2.CC5m != 700 || c2.CC1h != 0 || c2.CCTotal != 700 || c2.HasTTLDetail {
		t.Errorf("claude merged bucket = %+v", c2)
	}
}

// OpenAI 方言：子集扣减；原生 TTL 细分归一（30m→短桶、12h→长桶）；DeepSeek 回填
func TestDecodeOpenAI(t *testing.T) {
	// Responses 原生 TTL 细分
	c, ok := Decode(&common.DialectSnapshot{
		Semantic: common.DialectSemanticOpenAI,
		OpenAI: &dto.UsageWithDetails{
			PromptTokens: 12000, CompletionTokens: 65,
			PromptTokensDetails: &dto.TokenDetails{
				CachedTokens:     4000,
				CacheWriteTokens: 3000,
				CacheWriteTokensDetails: &dto.CacheWriteTokensDetail{
					TTL30mTokens: 2000, TTL12hTokens: 1000,
				},
			},
		},
	})
	if !ok {
		t.Fatal("expected ok")
	}
	// base = 12000 - 4000 - 3000 = 5000；写入桶取 TTL 细分
	if c.BaseInput != 5000 || c.CacheRead != 4000 || c.CC5m != 2000 || c.CC1h != 1000 {
		t.Errorf("openai counts = %+v", c)
	}

	// 无细分：max(cached_creation, cache_write) 合并桶按短桶
	c2, _ := Decode(&common.DialectSnapshot{
		Semantic: common.DialectSemanticOpenAI,
		OpenAI: &dto.UsageWithDetails{
			PromptTokens: 1000,
			PromptTokensDetails: &dto.TokenDetails{
				CachedTokens:         300,
				CachedCreationTokens: 100,
				CacheWriteTokens:     250,
			},
		},
	})
	if c2.CC5m != 250 || c2.CCTotal != 250 || c2.HasTTLDetail {
		t.Errorf("openai merged = %+v", c2)
	}
	if c2.BaseInput != 1000-300-250 {
		t.Errorf("openai merged base = %d", c2.BaseInput)
	}

	// DeepSeek：cached 缺失时 prompt_cache_hit_tokens 回填
	c3, _ := Decode(&common.DialectSnapshot{
		Semantic: common.DialectSemanticOpenAI,
		OpenAI: &dto.UsageWithDetails{
			PromptTokens: 1000, PromptCacheHitTokens: 600,
		},
	})
	if c3.CacheRead != 600 || c3.BaseInput != 400 {
		t.Errorf("deepseek fallback = %+v", c3)
	}

	// cached+write 超 prompt（官方口径 cache_write 为未调整前缀数）：base 钳 0
	c4, _ := Decode(&common.DialectSnapshot{
		Semantic: common.DialectSemanticOpenAI,
		OpenAI: &dto.UsageWithDetails{
			PromptTokens: 1000,
			PromptTokensDetails: &dto.TokenDetails{
				CachedTokens: 800, CacheWriteTokens: 500,
			},
		},
	})
	if c4.BaseInput != 0 {
		t.Errorf("clamped base = %d, want 0", c4.BaseInput)
	}
}

// Gemini 方言：toolUse 并入输入、cached 子集扣减、completion 含 thoughts
func TestDecodeGemini(t *testing.T) {
	c, ok := Decode(&common.DialectSnapshot{
		Semantic: common.DialectSemanticGemini,
		Gemini: &dto.GeminiUsageMetadata{
			PromptTokenCount: 5000, ToolUsePromptTokenCount: 512,
			CandidatesTokenCount: 460, ThoughtsTokenCount: 50,
			CachedContentTokenCount: 3000, TotalTokenCount: 9022,
		},
	})
	if !ok {
		t.Fatal("expected ok")
	}
	if c.BaseInput != 5512-3000 {
		t.Errorf("gemini base = %d, want %d", c.BaseInput, 5512-3000)
	}
	if c.CacheRead != 3000 || c.CCTotal != 0 {
		t.Errorf("gemini cache = %+v", c)
	}
	if c.Output != 510 {
		t.Errorf("gemini output = %d, want 510", c.Output)
	}
}

// 全零 / 缺失快照返回 false
func TestDecodeInvalid(t *testing.T) {
	if _, ok := Decode(nil); ok {
		t.Error("nil snapshot")
	}
	if _, ok := Decode(&common.DialectSnapshot{Semantic: "unknown"}); ok {
		t.Error("unknown semantic")
	}
	if _, ok := Decode(&common.DialectSnapshot{Semantic: common.DialectSemanticOpenAI}); ok {
		t.Error("all-zero openai")
	}
}

// 差异分类：构造 doc 与标量列的典型组合
func TestReconcileRowCategories(t *testing.T) {
	buildDoc := func(mutate func(u *common.Usage)) []byte {
		u := &common.Usage{
			PromptTokens: 12000, CompletionTokens: 65, TotalTokens: 12065,
			CacheIncludedInPrompt: true,
			PromptTokensDetails:   &common.TokenDetails{CachedTokens: 4000},
		}
		u.Dialect = common.NewOpenAIDialectSnapshot(&dto.UsageWithDetails{
			PromptTokens: 12000, CompletionTokens: 65,
			PromptTokensDetails: &dto.TokenDetails{
				CachedTokens:     4000,
				CacheWriteTokens: 3000,
				CacheWriteTokensDetails: &dto.CacheWriteTokensDetail{TTL30mTokens: 2000, TTL12hTokens: 1000},
			},
		}, common.DialectSourceOAIChat)
		mutate(u)
		data, _ := json.Marshal(common.BuildUsageDetailDoc(u))
		return data
	}

	// 一致：base=5000 read=4000 cc=3000（=12000 总输入）
	doc := buildDoc(func(u *common.Usage) {})
	cat, _ := reconcileRow(reconcileRowData{
		ID: 1, InputTokens: 12000, OutputTokens: 65,
		CacheReadTokens: 4000, CacheCreationTokens: 3000, UsageDetail: doc,
	})
	if cat != "" {
		t.Errorf("consistent row got category=%s", cat)
	}

	// 缓存读丢失：标量列 cache_read=0
	doc2 := buildDoc(func(u *common.Usage) {})
	cat2, _ := reconcileRow(reconcileRowData{
		ID: 2, InputTokens: 8000, OutputTokens: 65,
		CacheReadTokens: 0, CacheCreationTokens: 3000, UsageDetail: doc2,
	})
	if cat2 != DiffCacheReadMissing {
		t.Errorf("cache read missing got %s", cat2)
	}

	// 缓存写丢失：标量列 cache_creation=0
	cat3, _ := reconcileRow(reconcileRowData{
		ID: 3, InputTokens: 9000, OutputTokens: 65,
		CacheReadTokens: 4000, CacheCreationTokens: 0, UsageDetail: doc2,
	})
	if cat3 != DiffCacheWriteMissing {
		t.Errorf("cache write missing got %s", cat3)
	}

	// 输入总量不符（口径换算差异）
	cat4, _ := reconcileRow(reconcileRowData{
		ID: 4, InputTokens: 11000, OutputTokens: 65,
		CacheReadTokens: 4000, CacheCreationTokens: 3000, UsageDetail: doc2,
	})
	if cat4 != DiffInputMismatch {
		t.Errorf("input mismatch got %s", cat4)
	}

	// 输出不符
	cat5, _ := reconcileRow(reconcileRowData{
		ID: 5, InputTokens: 12000, OutputTokens: 60,
		CacheReadTokens: 4000, CacheCreationTokens: 3000, UsageDetail: doc2,
	})
	if cat5 != DiffOutputMismatch {
		t.Errorf("output mismatch got %s", cat5)
	}

	// estimated 跳过
	u := &common.Usage{PromptTokens: 100}
	u.Dialect = common.NewOpenAIDialectSnapshot(&dto.UsageWithDetails{PromptTokens: 100}, common.DialectSourceOAIChat)
	if u.Dialect != nil {
		u.Dialect.Estimated = true
	}
	estDoc, _ := json.Marshal(common.BuildUsageDetailDoc(u))
	cat6, _ := reconcileRow(reconcileRowData{ID: 6, UsageDetail: estDoc})
	if cat6 != DiffEstimatedSkip {
		t.Errorf("estimated got %s", cat6)
	}

	// 快照缺失
	cat7, _ := reconcileRow(reconcileRowData{ID: 7, UsageDetail: []byte(`{"v":1}`)})
	if cat7 != DiffSnapshotMissing {
		t.Errorf("snapshot missing got %s", cat7)
	}
}
