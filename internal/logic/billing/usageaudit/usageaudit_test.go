package usageaudit

import (
	"context"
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

	// 空 cache_creation 对象（{}）：与 resolveTokenCounts 同口径回退外层合并桶，不得丢弃
	c3, ok := Decode(&common.DialectSnapshot{
		Semantic: common.DialectSemanticAnthropic,
		Claude: &dto.ClaudeUsage{
			InputTokens: 100, CacheCreationInputTokens: 700,
			CacheCreation: &dto.ClaudeCacheUsage{},
		},
	})
	if !ok || c3.CC5m != 700 || c3.CC1h != 0 || c3.CCTotal != 700 || c3.HasTTLDetail {
		t.Errorf("claude empty cache_creation object = ok:%v %+v", ok, c3)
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

// 差异分类：构造精简统一 UsageDetailDoc 与标量列的典型组合
func TestReconcileRowCategories(t *testing.T) {
	u := &common.Usage{
		PromptTokens: 12000, CompletionTokens: 65, TotalTokens: 12065,
		CacheIncludedInPrompt: true,
		PromptTokensDetails: &common.TokenDetails{
			CachedTokens:     4000,
			CacheWriteTokens: 3000,
			CacheWriteTokensDetails: &common.CacheWriteTokensDetail{
				TTL30mTokens: 2000, TTL12hTokens: 1000,
			},
		},
		Dialect: common.NewOpenAIDialectSnapshot(&dto.UsageWithDetails{
			PromptTokens: 12000, CompletionTokens: 65,
			PromptTokensDetails: &dto.TokenDetails{
				CachedTokens:     4000,
				CacheWriteTokens: 3000,
				CacheWriteTokensDetails: &dto.CacheWriteTokensDetail{
					TTL30mTokens: 2000, TTL12hTokens: 1000,
				},
			},
		}, common.DialectSourceOAIChat),
	}
	doc, _ := json.Marshal(common.BuildUsageDetailDoc(u))

	// 一致：tokens=12000 uncached=5000 read=4000 cw=3000(2000/1000) out=65
	if cat, _ := reconcileRow(reconcileRowData{
		ID: 1, InputTokens: 12000, OutputTokens: 65,
		CacheReadTokens: 4000, CacheCreationTokens: 3000,
		CacheCreation5mTokens: 2000, CacheCreation1hTokens: 1000,
		Usage: doc,
	}); cat != "" {
		t.Errorf("consistent row got category=%s", cat)
	}

	// 缓存读丢失：标量列 cache_read=0
	if cat, _ := reconcileRow(reconcileRowData{
		ID: 2, InputTokens: 12000, OutputTokens: 65,
		CacheReadTokens: 0, CacheCreationTokens: 3000,
		CacheCreation5mTokens: 2000, CacheCreation1hTokens: 1000,
		Usage: doc,
	}); cat != DiffCacheReadMissing {
		t.Errorf("cache read missing got %s", cat)
	}

	// 缓存写丢失：标量列 cache_creation=0
	if cat, _ := reconcileRow(reconcileRowData{
		ID: 3, InputTokens: 12000, OutputTokens: 65,
		CacheReadTokens: 4000, CacheCreationTokens: 0,
		Usage: doc,
	}); cat != DiffCacheWriteMissing {
		t.Errorf("cache write missing got %s", cat)
	}

	// 输入总量不符
	if cat, _ := reconcileRow(reconcileRowData{
		ID: 4, InputTokens: 11000, OutputTokens: 65,
		CacheReadTokens: 4000, CacheCreationTokens: 3000,
		CacheCreation5mTokens: 2000, CacheCreation1hTokens: 1000,
		Usage: doc,
	}); cat != DiffInputMismatch {
		t.Errorf("input mismatch got %s", cat)
	}

	// 输出不符
	if cat, _ := reconcileRow(reconcileRowData{
		ID: 5, InputTokens: 12000, OutputTokens: 60,
		CacheReadTokens: 4000, CacheCreationTokens: 3000,
		CacheCreation5mTokens: 2000, CacheCreation1hTokens: 1000,
		Usage: doc,
	}); cat != DiffOutputMismatch {
		t.Errorf("output mismatch got %s", cat)
	}

	// TTL 分桶与标量列不符（短桶 2000/长桶 1000 vs 标量列 3000/0）
	if cat, _ := reconcileRow(reconcileRowData{
		ID: 6, InputTokens: 12000, OutputTokens: 65,
		CacheReadTokens: 4000, CacheCreationTokens: 3000,
		CacheCreation5mTokens: 3000, CacheCreation1hTokens: 0,
		Usage: doc,
	}); cat != DiffTTLMismatch {
		t.Errorf("ttl mismatch got %s, want %s", cat, DiffTTLMismatch)
	}

	// 文档自身不变式被打破：uncached 与 tokens - read - cw 不符
	brokenDoc := []byte(`{"v":1,"semantic":"openai","input":{"tokens":12000,"uncached":9999,"cache_read":4000,"cache_write":{"total":3000}},"output":{"tokens":65}}`)
	if cat, _ := reconcileRow(reconcileRowData{
		ID: 7, InputTokens: 12000, OutputTokens: 65,
		CacheReadTokens: 4000, CacheCreationTokens: 3000,
		Usage: brokenDoc,
	}); cat != DiffUncachedMismatch {
		t.Errorf("uncached mismatch got %s, want %s", cat, DiffUncachedMismatch)
	}

	// estimated 跳过
	estU := &common.Usage{PromptTokens: 100}
	estU.Dialect = common.NewOpenAIDialectSnapshot(&dto.UsageWithDetails{PromptTokens: 100}, common.DialectSourceOAIChat)
	estU.Dialect.MarkEstimated()
	estDoc, _ := json.Marshal(common.BuildUsageDetailDoc(estU))
	if cat, _ := reconcileRow(reconcileRowData{ID: 8, Usage: estDoc}); cat != DiffEstimatedSkip {
		t.Errorf("estimated got %s", cat)
	}

	// 快照/文档缺 input/output
	if cat, _ := reconcileRow(reconcileRowData{ID: 9, Usage: []byte(`{"v":1}`)}); cat != DiffSnapshotMissing {
		t.Errorf("snapshot missing got %s", cat)
	}
}

// 渠道过滤设置解析：逗号分隔字符串必须转整型切片（gf 的 IN(?) 只对 slice 展开
// 占位符，传字符串会绑定成单参数导致 PG integer 解析报错）；无效片段忽略不静默转 0
func TestParseChannelTypes(t *testing.T) {
	if got := parseChannelTypes(context.Background(), ""); got != nil {
		t.Errorf("empty filter = %v, want nil", got)
	}
	if got := parseChannelTypes(context.Background(), "3,42"); len(got) != 2 || got[0] != 3 || got[1] != 42 {
		t.Errorf("filter 3,42 = %v, want [3 42]", got)
	}
	// 空格容错 + 无效片段剔除
	if got := parseChannelTypes(context.Background(), " 3 , abc , 42 "); len(got) != 2 || got[0] != 3 || got[1] != 42 {
		t.Errorf("mixed filter = %v, want [3 42]", got)
	}
	if got := parseChannelTypes(context.Background(), "abc"); got != nil {
		t.Errorf("all-invalid filter = %v, want nil", got)
	}
}

// estimated_skip 不计入真实差异总数（避免 Realtime 等正常估算记录触发告警）
func TestCountActionableDiffs(t *testing.T) {
	totalDiff, skipped := countActionableDiffs(map[string]int{
		DiffEstimatedSkip: 5,
	})
	if totalDiff != 0 || skipped != 5 {
		t.Errorf("only estimated_skip = (%d, %d), want (0, 5)", totalDiff, skipped)
	}

	totalDiff2, skipped2 := countActionableDiffs(map[string]int{
		DiffEstimatedSkip:    3,
		DiffCacheReadMissing: 2,
		DiffInputMismatch:    1,
	})
	if totalDiff2 != 3 || skipped2 != 3 {
		t.Errorf("mixed diffs = (%d, %d), want (3, 3)", totalDiff2, skipped2)
	}
}

// OpenAI/Gemini 子集口径异常超限（cached+write > prompt）钳 0 后，
// uncached = 0 且 input.tokens 保持原始输入总量，对账不误报；真实输入被改小仍要捕获
func TestReconcileRowClampedInput(t *testing.T) {
	// OpenAI: prompt=1000, cached=800, write=500 → uncached=0
	oaiDoc, _ := json.Marshal(common.BuildUsageDetailDoc(&common.Usage{
		PromptTokens: 1000, CompletionTokens: 10, CacheIncludedInPrompt: true,
		PromptTokensDetails: &common.TokenDetails{CachedTokens: 800, CacheWriteTokens: 500},
		Dialect: common.NewOpenAIDialectSnapshot(&dto.UsageWithDetails{
			PromptTokens: 1000, CompletionTokens: 10,
			PromptTokensDetails: &dto.TokenDetails{CachedTokens: 800, CacheWriteTokens: 500},
		}, common.DialectSourceOAIChat),
	}))
	if cat, _ := reconcileRow(reconcileRowData{
		ID: 10, InputTokens: 1000, OutputTokens: 10,
		CacheReadTokens: 800, CacheCreationTokens: 500, Usage: oaiDoc,
	}); cat != "" {
		t.Errorf("clamped openai consistent row got %s, want empty", cat)
	}
	if cat, _ := reconcileRow(reconcileRowData{
		ID: 11, InputTokens: 900, OutputTokens: 10,
		CacheReadTokens: 800, CacheCreationTokens: 500, Usage: oaiDoc,
	}); cat != DiffInputMismatch {
		t.Errorf("clamped openai wrong input_tokens got %s, want %s", cat, DiffInputMismatch)
	}

	// Gemini: prompt=1000, toolUse=0, cached=1200 → uncached=0
	gemDoc, _ := json.Marshal(common.BuildUsageDetailDoc(&common.Usage{
		PromptTokens: 1000, CompletionTokens: 20, CacheIncludedInPrompt: true,
		PromptTokensDetails: &common.TokenDetails{CachedTokens: 1200},
		Dialect: common.NewGeminiDialectSnapshot(&dto.GeminiUsageMetadata{
			PromptTokenCount: 1000, CachedContentTokenCount: 1200, CandidatesTokenCount: 20,
		}),
	}))
	if cat, _ := reconcileRow(reconcileRowData{
		ID: 12, InputTokens: 1000, OutputTokens: 20,
		CacheReadTokens: 1200, Usage: gemDoc,
	}); cat != "" {
		t.Errorf("clamped gemini consistent row got %s, want empty", cat)
	}
}
