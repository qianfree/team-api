package common

import (
	"bytes"
	"encoding/json"
	"testing"
	"unicode/utf8"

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
	if !json.Valid(snap.Raw) {
		t.Fatalf("truncated raw is not valid JSON: %s", snap.Raw)
	}
	var meta truncatedRawPayload
	if err := json.Unmarshal(snap.Raw, &meta); err != nil {
		t.Fatalf("truncated raw unmarshal failed: %v", err)
	}
	if !meta.Truncated || meta.OrigBytes != len(big) || len(meta.Preview) != RawUsageLimit {
		t.Errorf("truncated meta = %+v, want truncated=true orig_bytes=%d preview_len=%d", meta, len(big), RawUsageLimit)
	}
	// 验证嵌入 DialectSnapshot 后整体可正常 Marshal
	if _, err := json.Marshal(snap); err != nil {
		t.Fatalf("marshal DialectSnapshot with truncated raw failed: %v", err)
	}

	// 截断点落在多字节字符中间时必须回退到 rune 边界且仍为合法 JSON：
	// 非法 UTF-8 会被 PostgreSQL JSONB 拒绝，导致整行用量日志插入失败
	multibyte := bytes.Repeat([]byte("界"), RawUsageLimit/3+50) // 每字符 3 字节，截断点必在字符中间
	snap2 := &DialectSnapshot{Semantic: DialectSemanticOpenAI}
	snap2.SetRaw(multibyte)
	if !utf8.Valid(snap2.Raw) {
		t.Errorf("truncated raw contains invalid UTF-8: %x", snap2.Raw)
	}
	if !json.Valid(snap2.Raw) {
		t.Fatalf("multibyte truncated raw is not valid JSON: %s", snap2.Raw)
	}
	var meta2 truncatedRawPayload
	if err := json.Unmarshal(snap2.Raw, &meta2); err != nil {
		t.Fatalf("multibyte truncated raw unmarshal failed: %v", err)
	}
	if !meta2.Truncated || meta2.OrigBytes != len(multibyte) || len(meta2.Preview) > RawUsageLimit {
		t.Errorf("multibyte truncated meta = %+v", meta2)
	}

	// 未截断分支必须深拷贝，调用方后续改动原 slice 不应污染快照
	copied := []byte(`{"prompt_tokens":1}`)
	snap3 := &DialectSnapshot{Semantic: DialectSemanticOpenAI}
	snap3.SetRaw(copied)
	copied[0] = 'X'
	if string(snap3.Raw) != `{"prompt_tokens":1}` {
		t.Errorf("SetRaw aliased caller slice: %s", snap3.Raw)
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

// 三协议各构建一例 Usage，验证统一精简 UsageDetailDoc 数值口径与原生字段保真
func TestBuildUsageDetailDocThreeDialects(t *testing.T) {
	// Claude：三项并列 → input.tokens=12000, uncached=5000, cache_read=4000, cache_write(5m/1h)=3000
	claudeUsage := &Usage{
		PromptTokens:        5000,
		CompletionTokens:    510,
		TotalTokens:         5510,
		CacheCreationTokens: 3000,
		PromptTokensDetails: &TokenDetails{
			CachedTokens:           4000,
			CachedCreationTokens:   3000,
			CachedCreation5mTokens: 2000,
			CachedCreation1hTokens: 1000,
		},
		Dialect: NewClaudeDialectSnapshot(&dto.ClaudeUsage{
			InputTokens:              5000,
			OutputTokens:             510,
			CacheReadInputTokens:     4000,
			CacheCreationInputTokens: 3000,
			CacheCreation:            &dto.ClaudeCacheUsage{Ephemeral5mInputTokens: 2000, Ephemeral1hInputTokens: 1000},
			OutputTokensDetails:      &dto.ClaudeOutputTokenDetails{ThinkingTokens: 120},
			ServiceTier:              "standard",
			InferenceGeo:             "us",
			Speed:                    "fast",
		}),
	}
	doc := BuildUsageDetailDoc(claudeUsage)
	if doc == nil || doc.V != UsageDetailVersion || doc.Semantic != DialectSemanticAnthropic || doc.Source != DialectSourceClaudeMessages {
		t.Fatalf("claude doc meta = %+v", doc)
	}
	if doc.Input.Tokens != 12000 || doc.Input.UncachedTokens != 5000 || doc.Input.CacheRead != 4000 {
		t.Errorf("claude input = %+v, want tokens=12000 uncached=5000 cache_read=4000", doc.Input)
	}
	if doc.Input.CacheWrite == nil || doc.Input.CacheWrite.Total != 3000 ||
		doc.Input.CacheWrite.TTL5m != 2000 || doc.Input.CacheWrite.TTL1h != 1000 ||
		doc.Input.CacheWrite.TTL30m != 0 || doc.Input.CacheWrite.TTL12h != 0 {
		t.Errorf("claude cache_write = %+v", doc.Input.CacheWrite)
	}
	if doc.Output.Tokens != 510 || doc.Output.Reasoning != 120 {
		t.Errorf("claude output = %+v, want tokens=510 reasoning=120", doc.Output)
	}
	if doc.Meta["service_tier"] != "standard" || doc.Meta["inference_geo"] != "us" || doc.Meta["speed"] != "fast" {
		t.Errorf("claude meta = %+v", doc.Meta)
	}

	// OpenAI：子集扣减 + 保留原生 30m/12h TTL 桶 + Facts
	rawOAI := &dto.UsageWithDetails{
		PromptTokens:     12000,
		CompletionTokens: 65,
		PromptTokensDetails: &dto.TokenDetails{
			CachedTokens:     4000,
			CacheWriteTokens: 3000,
			CacheWriteTokensDetails: &dto.CacheWriteTokensDetail{
				TTL30mTokens: 2000,
				TTL12hTokens: 1000,
			},
			TextTokens:  8000,
			AudioTokens: 4000,
		},
		CompletionTokenDetails: &dto.TokenDetails{
			ReasoningTokens: 15,
			TextTokens:      50,
		},
	}
	openaiUsage := &Usage{
		PromptTokens:           12000,
		CompletionTokens:       65,
		TotalTokens:            12065,
		CacheIncludedInPrompt:  true,
		PromptTokensDetails:    DtoTokenDetailsToCommon(rawOAI.PromptTokensDetails),
		CompletionTokenDetails: DtoTokenDetailsToCommon(rawOAI.CompletionTokenDetails),
		Facts:                  map[string]float64{"audio_seconds": 3.5},
		Dialect:                NewOpenAIDialectSnapshot(rawOAI, DialectSourceOAIResponses),
	}
	doc2 := BuildUsageDetailDoc(openaiUsage)
	if doc2 == nil || doc2.Semantic != DialectSemanticOpenAI || doc2.Source != DialectSourceOAIResponses {
		t.Fatalf("openai doc meta = %+v", doc2)
	}
	if doc2.Input.Tokens != 12000 || doc2.Input.UncachedTokens != 5000 || doc2.Input.CacheRead != 4000 {
		t.Errorf("openai input = %+v, want tokens=12000 uncached=5000 cache_read=4000", doc2.Input)
	}
	if doc2.Input.CacheWrite == nil || doc2.Input.CacheWrite.Total != 3000 ||
		doc2.Input.CacheWrite.TTL30m != 2000 || doc2.Input.CacheWrite.TTL12h != 1000 {
		t.Errorf("openai cache_write = %+v, want total=3000 ttl_30m=2000 ttl_12h=1000", doc2.Input.CacheWrite)
	}
	if doc2.Input.Modalities["text"] != 8000 || doc2.Input.Modalities["audio"] != 4000 {
		t.Errorf("openai input modalities = %+v", doc2.Input.Modalities)
	}
	if doc2.Output.Tokens != 65 || doc2.Output.Reasoning != 15 || doc2.Output.Modalities["text"] != 50 {
		t.Errorf("openai output = %+v", doc2.Output)
	}
	if doc2.Facts["audio_seconds"] != 3.5 {
		t.Errorf("openai facts = %+v", doc2.Facts)
	}

	// Gemini：含 toolUse 并入 + 模态数组 + cached_modalities + service_tier
	geminiUsage := &Usage{
		PromptTokens:          5512,
		CompletionTokens:      510,
		CacheIncludedInPrompt: true,
		PromptTokensDetails:   &TokenDetails{CachedTokens: 3000},
		CompletionTokenDetails: &TokenDetails{
			ReasoningTokens: 50,
		},
		Dialect: NewGeminiDialectSnapshot(&dto.GeminiUsageMetadata{
			PromptTokenCount:        5000,
			ToolUsePromptTokenCount: 512,
			CachedContentTokenCount: 3000,
			CandidatesTokenCount:    460,
			ThoughtsTokenCount:      50,
			ServiceTier:             "flex",
			PromptTokensDetails: []dto.GeminiModalityTokenCount{
				{Modality: "TEXT", TokenCount: 4000},
				{Modality: "VIDEO", TokenCount: 1000},
			},
			ToolUsePromptTokensDetails: []dto.GeminiModalityTokenCount{
				{Modality: "TEXT", TokenCount: 512},
			},
			CacheTokensDetails: []dto.GeminiModalityTokenCount{
				{Modality: "TEXT", TokenCount: 3000},
			},
			CandidatesTokensDetails: []dto.GeminiModalityTokenCount{
				{Modality: "TEXT", TokenCount: 460},
			},
		}),
	}
	doc3 := BuildUsageDetailDoc(geminiUsage)
	if doc3 == nil || doc3.Semantic != DialectSemanticGemini || doc3.Source != DialectSourceGemini {
		t.Fatalf("gemini doc meta = %+v", doc3)
	}
	if doc3.Input.Tokens != 5512 || doc3.Input.UncachedTokens != 2512 || doc3.Input.CacheRead != 3000 || doc3.Input.ToolLoop != 512 {
		t.Errorf("gemini input = %+v", doc3.Input)
	}
	if doc3.Input.CacheWrite != nil {
		t.Errorf("gemini should omit cache_write, got %+v", doc3.Input.CacheWrite)
	}
	if doc3.Input.Modalities["text"] != 4512 || doc3.Input.Modalities["video"] != 1000 {
		t.Errorf("gemini input modalities = %+v", doc3.Input.Modalities)
	}
	if doc3.Input.CachedModalities["text"] != 3000 {
		t.Errorf("gemini cached modalities = %+v", doc3.Input.CachedModalities)
	}
	if doc3.Output.Tokens != 510 || doc3.Output.Reasoning != 50 || doc3.Output.Modalities["text"] != 460 {
		t.Errorf("gemini output = %+v", doc3.Output)
	}
	if doc3.Meta["service_tier"] != "flex" {
		t.Errorf("gemini meta = %+v", doc3.Meta)
	}
}

// 验证核心展示字段（tokens / uncached / cache_read / output.tokens）
// 即使为 0 也必须显式输出；cache_write 无写入时必须省略
func TestBuildUsageDetailDocJSONPresenceAndEdgeCases(t *testing.T) {
	u := &Usage{
		PromptTokens:          100,
		CompletionTokens:      20,
		CacheIncludedInPrompt: true,
	}
	data, err := json.Marshal(BuildUsageDetailDoc(u))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	inMap := m["input"].(map[string]any)
	for _, key := range []string{"tokens", "uncached", "cache_read"} {
		if _, exists := inMap[key]; !exists {
			t.Errorf("input.%s missing when zero/present: %s", key, data)
		}
	}
	if _, exists := inMap["cache_write"]; exists {
		t.Errorf("input.cache_write should be omitted when zero: %s", data)
	}
	if _, exists := m["raw"]; exists {
		t.Errorf("raw layer should not exist: %s", data)
	}
	if _, exists := m["snapshot"]; exists {
		t.Errorf("snapshot layer should not exist: %s", data)
	}
	if _, exists := m["normalized"]; exists {
		t.Errorf("normalized layer should not exist: %s", data)
	}

	// OpenAI 异常超限（cached + write > prompt）：uncached 钳 0 不出负数
	clamped := BuildUsageDetailDoc(&Usage{
		PromptTokens:          1000,
		CompletionTokens:      10,
		CacheIncludedInPrompt: true,
		PromptTokensDetails:   &TokenDetails{CachedTokens: 800, CacheWriteTokens: 500},
	})
	if clamped.Input.Tokens != 1000 || clamped.Input.UncachedTokens != 0 ||
		clamped.Input.CacheRead != 800 || clamped.Input.CacheWrite.Total != 500 {
		t.Errorf("clamped doc input = %+v", clamped.Input)
	}

	// OpenAI TTL 细分之和超出总量（不变式破坏）：丢弃细分回退合并总量
	brokenTTL := BuildUsageDetailDoc(&Usage{
		PromptTokens:          1000,
		CacheIncludedInPrompt: true,
		PromptTokensDetails: &TokenDetails{
			CacheWriteTokens:        500,
			CacheWriteTokensDetails: &CacheWriteTokensDetail{TTL30mTokens: 400, TTL12hTokens: 300},
		},
		Dialect: NewOpenAIDialectSnapshot(&dto.UsageWithDetails{
			PromptTokens: 1000,
			PromptTokensDetails: &dto.TokenDetails{
				CacheWriteTokens:        500,
				CacheWriteTokensDetails: &dto.CacheWriteTokensDetail{TTL30mTokens: 400, TTL12hTokens: 300},
			},
		}, DialectSourceOAIChat),
	})
	if brokenTTL.Input.CacheWrite == nil || brokenTTL.Input.CacheWrite.Total != 500 ||
		brokenTTL.Input.CacheWrite.TTL30m != 0 || brokenTTL.Input.CacheWrite.TTL12h != 0 {
		t.Errorf("broken TTL doc cache_write = %+v, want total=500 with no TTL split", brokenTTL.Input.CacheWrite)
	}

	// Claude 空 cache_creation: {} 回退外层合并桶
	emptyCC := BuildUsageDetailDoc(&Usage{
		PromptTokens:        100,
		CacheCreationTokens: 700,
		PromptTokensDetails: &TokenDetails{CachedCreationTokens: 700},
		Dialect: NewClaudeDialectSnapshot(&dto.ClaudeUsage{
			InputTokens:              100,
			CacheCreationInputTokens: 700,
			CacheCreation:            &dto.ClaudeCacheUsage{},
		}),
	})
	if emptyCC.Input.CacheWrite == nil || emptyCC.Input.CacheWrite.Total != 700 ||
		emptyCC.Input.CacheWrite.TTL5m != 0 || emptyCC.Input.CacheWrite.TTL1h != 0 {
		t.Errorf("empty cache_creation doc = %+v", emptyCC.Input.CacheWrite)
	}

	// 流中断估算：Estimated=true 且使用归一层估算值
	est := BuildUsageDetailDoc(&Usage{
		PromptTokens:     500,
		CompletionTokens: 120,
		Dialect: &DialectSnapshot{
			Semantic:  DialectSemanticAnthropic,
			Source:    DialectSourceClaudeMessages,
			Estimated: true,
			Claude:    &dto.ClaudeUsage{InputTokens: 500, OutputTokens: 0},
		},
	})
	if !est.Estimated || est.Input.Tokens != 500 || est.Output.Tokens != 120 {
		t.Errorf("estimated doc = %+v", est)
	}
}

func TestBuildUsageDetailDocNilCases(t *testing.T) {
	if BuildUsageDetailDoc(nil) != nil {
		t.Error("nil usage should produce nil doc")
	}
	// 全零且无快照 → nil
	if BuildUsageDetailDoc(&Usage{}) != nil {
		t.Error("all-zero usage without dialect should produce nil doc")
	}
	// 全零即使挂了空快照也不应落空文档
	if BuildUsageDetailDoc(&Usage{
		Dialect: NewOpenAIDialectSnapshot(&dto.UsageWithDetails{}, DialectSourceOAIChat),
	}) != nil {
		t.Error("all-zero usage with empty dialect should produce nil doc")
	}
}

func TestParseUsageDetail(t *testing.T) {
	if ParseUsageDetail(nil) != nil || ParseUsageDetail(12345) != nil {
		t.Error("invalid input should return nil")
	}
	if ParseUsageDetail("not json") != nil {
		t.Error("invalid json should return nil")
	}

	usage := &Usage{
		PromptTokens:          100,
		CompletionTokens:      20,
		CacheIncludedInPrompt: true,
		PromptTokensDetails:   &TokenDetails{CachedTokens: 30},
		Dialect:               NewOpenAIDialectSnapshot(&dto.UsageWithDetails{PromptTokens: 100, CompletionTokens: 20}, DialectSourceOAIChat),
	}
	data, err := json.Marshal(BuildUsageDetailDoc(usage))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	detail := ParseUsageDetail(string(data))
	if detail == nil || detail.Input == nil || detail.Output == nil {
		t.Fatalf("parsed detail = %+v", detail)
	}
	if detail.Input.Tokens != 100 || detail.Input.UncachedTokens != 70 || detail.Input.CacheRead != 30 || detail.Output.Tokens != 20 {
		t.Errorf("parsed detail values = input:%+v output:%+v", detail.Input, detail.Output)
	}
}

// 两套 TTL 键并存时按来源取上游原生报数：Claude 系取 5m/1h 字面真相，OpenAI 系取原生 30m/12h
func TestBuildUsageDetailCacheWriteNativeTTLPriority(t *testing.T) {
	// Claude 上游经 relaykit Claude→OpenAI 转换：cached_creation 与 cache_write 同值并存，
	// 5m/1h 为字面 TTL，ttl_30m/12h 仅为兼容 OpenAI SDK 的归一映射
	claudeViaBridge := &dto.TokenDetails{
		CachedCreationTokens:    3000,
		CacheWriteTokens:        3000,
		CachedCreation5mTokens:  2000,
		CachedCreation1hTokens:  1000,
		CacheWriteTokensDetails: &dto.CacheWriteTokensDetail{TTL30mTokens: 2000, TTL12hTokens: 1000},
	}
	// OpenAI Responses 上游经 Responses→Chat 转换回灌：归一双桶与原生细分并存，cached_creation 缺席
	openAIRoundTrip := &dto.TokenDetails{
		CacheWriteTokens:        3000,
		CachedCreation5mTokens:  2000,
		CachedCreation1hTokens:  1000,
		CacheWriteTokensDetails: &dto.CacheWriteTokensDetail{TTL30mTokens: 2000, TTL12hTokens: 1000},
	}
	claudeWant := UsageDetailCacheWrite{Total: 3000, TTL5m: 2000, TTL1h: 1000}
	openAIWant := UsageDetailCacheWrite{Total: 3000, TTL30m: 2000, TTL12h: 1000}

	cases := []struct {
		name    string
		details *dto.TokenDetails
		dialect bool // true = 走 OpenAI 方言快照分支，false = 走归一 Usage 兜底分支
		want    UsageDetailCacheWrite
	}{
		{name: "claude_via_bridge_snapshot", details: claudeViaBridge, dialect: true, want: claudeWant},
		{name: "claude_via_bridge_normalized", details: claudeViaBridge, want: claudeWant},
		{name: "openai_round_trip_snapshot", details: openAIRoundTrip, dialect: true, want: openAIWant},
		{name: "openai_round_trip_normalized", details: openAIRoundTrip, want: openAIWant},
		// 兼容渠道只报扩展键（无原生细分）：按字面保留双桶
		{name: "extension_buckets_only", dialect: true, want: claudeWant, details: &dto.TokenDetails{
			CacheWriteTokens:       3000,
			CachedCreation5mTokens: 2000,
			CachedCreation1hTokens: 1000,
		}},
	}
	for _, c := range cases {
		u := &Usage{
			PromptTokens:          12000,
			CacheIncludedInPrompt: true,
			PromptTokensDetails:   DtoTokenDetailsToCommon(c.details),
		}
		if c.dialect {
			u.Dialect = NewOpenAIDialectSnapshot(&dto.UsageWithDetails{PromptTokens: 12000, PromptTokensDetails: c.details}, "upstream")
		}
		doc := BuildUsageDetailDoc(u)
		if doc == nil || doc.Input.CacheWrite == nil {
			t.Fatalf("%s: doc = %+v", c.name, doc)
		}
		if *doc.Input.CacheWrite != c.want {
			t.Errorf("%s: cache_write = %+v, want %+v", c.name, doc.Input.CacheWrite, c.want)
		}
		if doc.Input.UncachedTokens != 9000 {
			t.Errorf("%s: uncached = %d, want 9000", c.name, doc.Input.UncachedTokens)
		}
	}
}

// 工具调用计数进文档：与 tool_usage 列同源；token 全零但有工具调用的行不得整文档丢弃
func TestBuildUsageDetailDocTools(t *testing.T) {
	u := &Usage{PromptTokens: 100, ToolCalls: map[string]int{"web_search": 3}}
	doc := BuildUsageDetailDoc(u)
	if doc == nil || len(doc.Tools) != 1 || doc.Tools["web_search"] != 3 {
		t.Fatalf("doc tools = %+v", doc)
	}
	// 深拷贝：调用方后续改动 ToolCalls 不影响已构建文档
	u.ToolCalls["web_search"] = 99
	if doc.Tools["web_search"] != 3 {
		t.Errorf("tools aliases caller map: %+v", doc.Tools)
	}

	// JSON 键契约：tools 序列化为顶层键
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if tools := m["tools"].(map[string]any); tools["web_search"] != float64(3) {
		t.Errorf("json tools = %v", tools)
	}

	// 守卫：只有工具调用、token 全零 → 文档保留（纯工具附加费行不得丢明细）
	onlyTools := BuildUsageDetailDoc(&Usage{ToolCalls: map[string]int{"web_search": 1}})
	if onlyTools == nil || len(onlyTools.Tools) != 1 ||
		onlyTools.Input.Tokens != 0 || onlyTools.Output.Tokens != 0 {
		t.Errorf("tools-only doc = %+v, want non-nil with tools", onlyTools)
	}

	// 无工具调用：tools 键省略；全零且无扩展信息 → 仍返回 nil（守卫回归）
	noTools := BuildUsageDetailDoc(&Usage{PromptTokens: 10, CompletionTokens: 5})
	if noTools == nil || noTools.Tools != nil {
		t.Errorf("no-tools doc = %+v, want nil tools", noTools)
	}
	if BuildUsageDetailDoc(&Usage{}) != nil {
		t.Error("all-zero usage should yield nil doc")
	}
}

// 租户端白名单视图：只透出统一结构，方言标识 / 厂商观测字段 / 估算标志不得下发
func TestUsageDetailTenantView(t *testing.T) {
	var nilDoc *UsageDetailDoc
	if nilDoc.TenantView() != nil {
		t.Error("nil doc should yield nil view")
	}
	// 旧格式（三明治）行：缺 input/output → nil，调用方据此省略字段而非透出空壳
	legacy := ParseUsageDetail(`{"v":1,"semantic":"anthropic","source":"claude_messages","normalized":{"prompt_tokens":1}}`)
	if legacy == nil || legacy.TenantView() != nil {
		t.Errorf("legacy doc should yield nil view, got %+v", legacy)
	}

	doc := BuildUsageDetailDoc(&Usage{
		PromptTokens:        5000,
		CompletionTokens:    510,
		CacheCreationTokens: 3000,
		PromptTokensDetails: &TokenDetails{
			CachedTokens:           4000,
			CachedCreationTokens:   3000,
			CachedCreation5mTokens: 2000,
			CachedCreation1hTokens: 1000,
		},
		Facts:     map[string]float64{"audio_seconds": 3.5},
		ToolCalls: map[string]int{"web_search": 3},
		Dialect: &DialectSnapshot{
			Semantic:  DialectSemanticAnthropic,
			Source:    DialectSourceClaudeMessages,
			Estimated: true,
			Claude: &dto.ClaudeUsage{
				InputTokens:              5000,
				OutputTokens:             510,
				CacheReadInputTokens:     4000,
				CacheCreationInputTokens: 3000,
				CacheCreation:            &dto.ClaudeCacheUsage{Ephemeral5mInputTokens: 2000, Ephemeral1hInputTokens: 1000},
				ServiceTier:              "standard",
				InferenceGeo:             "us",
			},
		},
	})
	data, err := json.Marshal(doc.TenantView())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	// 白名单：完整文档带 semantic/source/estimated/meta/tools，租户视图只允许 v/input/output/tools/facts
	for key := range m {
		switch key {
		case "v", "input", "output", "tools", "facts":
		default:
			t.Errorf("tenant view leaks field %q: %s", key, data)
		}
	}
	for _, key := range []string{"v", "input", "output", "tools", "facts"} {
		if _, exists := m[key]; !exists {
			t.Errorf("tenant view missing %q: %s", key, data)
		}
	}
	in := m["input"].(map[string]any)
	if in["tokens"] != float64(12000) || in["uncached"] != float64(5000) || in["cache_read"] != float64(4000) {
		t.Errorf("tenant view input = %v", in)
	}
	if cw := in["cache_write"].(map[string]any); cw["ttl_5m"] != float64(2000) || cw["ttl_1h"] != float64(1000) {
		t.Errorf("tenant view cache_write = %v", cw)
	}
	if out := m["output"].(map[string]any); out["tokens"] != float64(510) {
		t.Errorf("tenant view output = %v", out)
	}
	if tools := m["tools"].(map[string]any); tools["web_search"] != float64(3) {
		t.Errorf("tenant view tools = %v", tools)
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
