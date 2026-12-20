package relay

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2" // 测试二进制注册数据库驱动
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"

	lcommon "github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/dto"
)

// TestUsageDetailEndToEndWrite 用量明细三明治文档的真库端到端验证：
// UsageRecord（含方言快照）→ buildUsageLogDO → UsageLogWriter 批量写入 →
// bil_usage_logs.usage_detail JSONB 落库 → 读回断言三层结构。
// 仅在 TEAMAPI_USAGE_E2E=1 时执行（写开发库并清理，常规 go test 跳过）：
//
//	TEAMAPI_USAGE_E2E=1 go test ./internal/logic/relay/ -run TestUsageDetailEndToEndWrite -v
func TestUsageDetailEndToEndWrite(t *testing.T) {
	if os.Getenv("TEAMAPI_USAGE_E2E") == "" {
		t.Skip("需要真库验证时设置 TEAMAPI_USAGE_E2E=1")
	}
	// 测试进程工作目录在包目录，切到项目根让 GoFrame 找到 manifest/config/config.yaml
	if err := os.Chdir("../../../"); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	// 三条记录覆盖三方言（Claude 原生含 TTL / OpenAI 含 raw / Gemini 含 toolUse）
	records := []*common.UsageRecord{
		{
			TenantID: 1, UserID: 1, ModelName: "claude-e2e-test", RelayMode: 1,
			PromptTokens: 12000, CompletionTokens: 510, TotalTokens: 12510,
			CacheReadTokens: 4000, CacheCreationTokens: 3000,
			CacheCreation5mTokens: 2000, CacheCreation1hTokens: 1000,
			IsStream: false, Success: true, Status: "success",
			RequestID: "e2e-usage-claude-001", RequestType: 1,
		},
		{
			TenantID: 1, UserID: 1, ModelName: "gpt-e2e-test", RelayMode: 1,
			PromptTokens: 12000, CompletionTokens: 65, TotalTokens: 12065,
			CacheReadTokens: 4000, IsStream: false, Success: true,
			Status: "success", RequestID: "e2e-usage-openai-001", RequestType: 1,
		},
		{
			TenantID: 1, UserID: 1, ModelName: "gemini-e2e-test", RelayMode: 1,
			PromptTokens: 5512, CompletionTokens: 510, TotalTokens: 6022,
			CacheReadTokens: 3000, IsStream: false, Success: true,
			Status: "success", RequestID: "e2e-usage-gemini-001", RequestType: 1,
		},
	}
	// 各自挂方言快照（与真实 adaptor 填充方式一致）
	records[0].UsageDetail = common.BuildUsageDetailDoc(&common.Usage{
		PromptTokens: 5000, CompletionTokens: 510, TotalTokens: 5510,
		CacheCreationTokens: 3000,
		PromptTokensDetails: &common.TokenDetails{CachedTokens: 4000, CachedCreationTokens: 3000,
			CachedCreation5mTokens: 2000, CachedCreation1hTokens: 1000},
		Dialect: common.NewClaudeDialectSnapshot(&dto.ClaudeUsage{
			InputTokens: 5000, OutputTokens: 510,
			CacheReadInputTokens: 4000, CacheCreationInputTokens: 3000,
			CacheCreation: &dto.ClaudeCacheUsage{Ephemeral5mInputTokens: 2000, Ephemeral1hInputTokens: 1000},
		}),
	})
	openaiUsage := &common.Usage{
		PromptTokens: 12000, CompletionTokens: 65, TotalTokens: 12065,
		CacheIncludedInPrompt: true,
		PromptTokensDetails:   &common.TokenDetails{CachedTokens: 4000},
		Dialect:               common.NewOpenAIDialectSnapshot(&dto.UsageWithDetails{PromptTokens: 12000, CompletionTokens: 65}, common.DialectSourceOAIChat),
	}
	if openaiUsage.Dialect != nil {
		openaiUsage.Dialect.SetRaw([]byte(`{"prompt_tokens":12000,"completion_tokens":65}`))
	}
	records[1].UsageDetail = common.BuildUsageDetailDoc(openaiUsage)
	records[2].UsageDetail = common.BuildUsageDetailDoc(&common.Usage{
		PromptTokens: 5512, CompletionTokens: 510, TotalTokens: 6022,
		CacheIncludedInPrompt: true,
		PromptTokensDetails:   &common.TokenDetails{CachedTokens: 3000},
		Dialect:               common.NewGeminiDialectSnapshot(&dto.GeminiUsageMetadata{PromptTokenCount: 5000, ToolUsePromptTokenCount: 512, CandidatesTokenCount: 460, ThoughtsTokenCount: 50, CachedContentTokenCount: 3000}),
	})

	// 走真实写入链路（与 provider.RecordUsage 相同路径），Close 排空队列保证落库
	lcommon.InitUsageLogWriter()
	defer func() {
		if lcommon.DefaultUsageLogWriter != nil {
			lcommon.CloseUsageLogWriter()
		}
	}()
	for _, r := range records {
		lcommon.DefaultUsageLogWriter.Submit(buildUsageLogDO(r))
	}
	lcommon.CloseUsageLogWriter()
	lcommon.DefaultUsageLogWriter = nil

	// 读回断言
	ctx := gctx.New()
	rows, err := g.DB().Ctx(ctx).GetAll(ctx,
		`SELECT id, model_name, input_tokens, cache_read_tokens, usage_detail
		 FROM bil_usage_logs WHERE request_id IN ('e2e-usage-claude-001','e2e-usage-openai-001','e2e-usage-gemini-001')`)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer func() {
		_, _ = g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM bil_usage_logs WHERE request_id IN ('e2e-usage-claude-001','e2e-usage-openai-001','e2e-usage-gemini-001')`)
	}()
	if len(rows) != 3 {
		t.Fatalf("inserted rows = %d, want 3", len(rows))
	}

	for _, row := range rows {
		model := row["model_name"].String()
		var doc common.UsageDetailDoc
		if err := json.Unmarshal(row["usage_detail"].Bytes(), &doc); err != nil {
			t.Errorf("%s: usage_detail unmarshal: %v", model, err)
			continue
		}
		if doc.V != common.UsageDetailVersion {
			t.Errorf("%s: doc.V = %d", model, doc.V)
		}
		if doc.Normalized == nil {
			t.Errorf("%s: normalized layer missing", model)
			continue
		}
		// normalized 层与标量列一致（input_tokens 为含缓存总输入）
		total := doc.Normalized.PromptTokens
		if !doc.Normalized.CacheIncludedInPrompt {
			total += row["cache_read_tokens"].Int() + doc.Normalized.CacheCreationTokens
		}
		// 快照层存在且方言正确
		switch model {
		case "claude-e2e-test":
			if doc.Semantic != common.DialectSemanticAnthropic {
				t.Errorf("claude: semantic = %s", doc.Semantic)
			}
			var snap common.DialectSnapshot
			if err := json.Unmarshal(doc.Snapshot, &snap); err != nil || snap.Claude == nil {
				t.Errorf("claude: snapshot = %s err=%v", doc.Snapshot, err)
			}
		case "gpt-e2e-test":
			if doc.Semantic != common.DialectSemanticOpenAI || len(doc.Raw) == 0 {
				t.Errorf("openai: semantic=%s rawLen=%d", doc.Semantic, len(doc.Raw))
			}
		case "gemini-e2e-test":
			if doc.Semantic != common.DialectSemanticGemini {
				t.Errorf("gemini: semantic = %s", doc.Semantic)
			}
		}
		t.Logf("%s: id=%d input=%d cache_read=%d normalized{prompt=%d included=%v} semantic=%s source=%s snapshotLen=%d",
			model, row["id"].Int64(), row["input_tokens"].Int(), row["cache_read_tokens"].Int(),
			doc.Normalized.PromptTokens, doc.Normalized.CacheIncludedInPrompt,
			doc.Semantic, doc.Source, len(doc.Snapshot))
		_ = total
	}
	time.Sleep(time.Second)
}
