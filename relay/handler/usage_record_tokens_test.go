package handler

import (
	"testing"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/dto"
)

// 过渡期双写一致性：fillUsageTokenColumns 填充的标量列必须与 BuildUsageDetailDoc
// 产出的 usage 文档数值一致（三方言 × 各自口径），否则列与 doc 各说各话。
func TestFillUsageTokenColumnsMatchesUsageDetailDoc(t *testing.T) {
	// Claude 三项并列口径：input=5000(裸) + read=4000 + write=3000(5m/1h)。
	// details 由 claudeUsageToTokenDetails 归一（CachedCreationTokens 一并填入）
	claude := &common.Usage{
		PromptTokens:        5000,
		CompletionTokens:    510,
		CacheCreationTokens: 3000,
		PromptTokensDetails: &common.TokenDetails{
			CachedTokens:           4000,
			CachedCreationTokens:   3000,
			CachedCreation5mTokens: 2000,
			CachedCreation1hTokens: 1000,
		},
		ToolCalls: map[string]int{"web_search": 3},
		Dialect: common.NewClaudeDialectSnapshot(&dto.ClaudeUsage{
			InputTokens: 5000, OutputTokens: 510,
			CacheReadInputTokens: 4000, CacheCreationInputTokens: 3000,
			CacheCreation: &dto.ClaudeCacheUsage{Ephemeral5mInputTokens: 2000, Ephemeral1hInputTokens: 1000},
		}),
	}
	// OpenAI 子集扣减口径：prompt=12000 已含 cached=4000，cache_write=3000（30m/12h）。
	// 真实链路在转换后执行 NormalizeCacheWriteTTL 归一（30m→5m、12h→1h），此处同构模拟
	openai := &common.Usage{
		PromptTokens:          12000,
		CompletionTokens:      65,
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
				CachedTokens: 4000, CacheWriteTokens: 3000,
				CacheWriteTokensDetails: &dto.CacheWriteTokensDetail{TTL30mTokens: 2000, TTL12hTokens: 1000},
			},
		}, common.DialectSourceOAIChat),
	}
	openai.PromptTokensDetails.NormalizeCacheWriteTTL()

	for name, usage := range map[string]*common.Usage{"claude": claude, "openai": openai} {
		record := &common.UsageRecord{}
		fillUsageTokenColumns(record, usage)
		doc := common.BuildUsageDetailDoc(usage)
		if doc == nil || doc.Input == nil {
			t.Fatalf("%s: doc = %+v", name, doc)
		}
		if record.PromptTokens != doc.Input.Tokens {
			t.Errorf("%s: input_tokens 列 = %d, doc.input.tokens = %d（口径分叉）", name, record.PromptTokens, doc.Input.Tokens)
		}
		if record.CompletionTokens != doc.Output.Tokens {
			t.Errorf("%s: output_tokens 列 = %d, doc.output.tokens = %d", name, record.CompletionTokens, doc.Output.Tokens)
		}
		if record.CacheReadTokens != doc.Input.CacheRead {
			t.Errorf("%s: cache_read_tokens 列 = %d, doc.input.cache_read = %d", name, record.CacheReadTokens, doc.Input.CacheRead)
		}
		if doc.Input.CacheWrite == nil || record.CacheCreationTokens != doc.Input.CacheWrite.Total {
			t.Errorf("%s: cache_creation_tokens 列 = %d, doc.input.cache_write.total = %+v", name, record.CacheCreationTokens, doc.Input.CacheWrite)
		}
		// TTL 分桶：列 5m/1h（归一双桶）与 doc 短桶(5m+30m)/长桶(1h+12h) 对位
		shortTTL := doc.Input.CacheWrite.TTL5m + doc.Input.CacheWrite.TTL30m
		longTTL := doc.Input.CacheWrite.TTL1h + doc.Input.CacheWrite.TTL12h
		if record.CacheCreation5mTokens != shortTTL || record.CacheCreation1hTokens != longTTL {
			t.Errorf("%s: TTL 分桶 列(5m=%d,1h=%d) doc(short=%d,long=%d)",
				name, record.CacheCreation5mTokens, record.CacheCreation1hTokens, shortTTL, longTTL)
		}
		// 工具计数同源
		if len(record.ToolUsage) != len(doc.Tools) {
			t.Errorf("%s: tool_usage 列 = %v, doc.tools = %v", name, record.ToolUsage, doc.Tools)
		}
		// 总量重算
		if record.TotalTokens != record.PromptTokens+record.CompletionTokens {
			t.Errorf("%s: total_tokens = %d, want %d", name, record.TotalTokens, record.PromptTokens+record.CompletionTokens)
		}
	}

	// 中断估算场景（recordFailedUsageWithTokens 路径）：usage 原生 PromptTokens
	// 不含缓存，fillUsageTokenColumns 必须按含缓存口径入列，与 doc 一致
	record := &common.UsageRecord{}
	fillUsageTokenColumns(record, claude)
	if record.PromptTokens != 12000 {
		t.Errorf("interrupted claude input_tokens = %d, want 12000（含缓存口径）", record.PromptTokens)
	}
}
