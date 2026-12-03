package billing

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/shopspring/decimal"
)

func TestComputeUsageExportTokens(t *testing.T) {
	tests := []struct {
		name               string
		input, read, cAll  int64
		c5m, c1h           int64
		wantBase, w5m, w1h int64
	}{
		{
			name:     "完整拆分：总输入含缓存读与5m/1h写",
			input:    10000,
			read:     6000,
			cAll:     2500,
			c5m:      1500,
			c1h:      1000,
			wantBase: 1500,
			w5m:      1500,
			w1h:      1000,
		},
		{
			name:     "旧数据无5m/1h拆分时兜底归入5m",
			input:    5000,
			read:     1000,
			cAll:     800,
			c5m:      0,
			c1h:      0,
			wantBase: 3200,
			w5m:      800,
			w1h:      0,
		},
		{
			name:     "异常上报导致差值为负时钳制为0",
			input:    100,
			read:     200,
			cAll:     50,
			c5m:      50,
			c1h:      0,
			wantBase: 0,
			w5m:      50,
			w1h:      0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			base, out5m, out1h := ComputeUsageExportTokens(tc.input, tc.read, tc.cAll, tc.c5m, tc.c1h)
			if base != tc.wantBase || out5m != tc.w5m || out1h != tc.w1h {
				t.Errorf("got (%d, %d, %d), want (%d, %d, %d)", base, out5m, out1h, tc.wantBase, tc.w5m, tc.w1h)
			}
		})
	}
}

func TestUsageExportSecurityBoundary(t *testing.T) {
	// 严禁出现在租户端和客户脱敏版中的平台机密字段及用户要求排除的字段
	forbiddenForTenant := map[string]bool{
		"id":                  true,
		"channel_id":          true,
		"channel_name":        true,
		"channel_type":        true,
		"upstream_model":      true,
		"upstream_endpoint":   true,
		"upstream_request_id": true,
		"account_cost":        true,
		"billing_snapshot":    true,
		"model_multiplier":    true,
		"billing_source":      true,
		"retry_index":         true,
		"client_ip":           true,
		"total_cost":          true,
		"first_token_ms":      true,
		"latency_ms":          true,
		"reasoning_tokens":    true,
		"audio_input_tokens":  true,
		"audio_output_tokens": true,
		"image_output_tokens": true,
		"input_tokens":        true, // 不能直接吐出含缓存的总输入列
	}

	for _, scope := range []UsageExportScope{UsageExportScopeTenant, UsageExportScopeCustomer} {
		cols := UsageExportColumns(scope)
		for _, col := range cols {
			if forbiddenForTenant[col.Field] {
				t.Errorf("scope=%s leaked forbidden column: %s (%s)", scope, col.Field, col.Header)
			}
		}
	}

	// 校验管理后台也排除了用户明确不需要的列
	forbiddenForAdmin := map[string]bool{
		"id":                  true,
		"billing_source":      true,
		"account_cost":        true,
		"profit":              true,
		"retry_index":         true,
		"client_ip":           true,
		"total_cost":          true,
		"first_token_ms":      true,
		"latency_ms":          true,
		"reasoning_tokens":    true,
		"audio_input_tokens":  true,
		"audio_output_tokens": true,
		"image_output_tokens": true,
		"input_tokens":        true,
	}
	for _, col := range UsageExportColumns(UsageExportScopeAdmin) {
		if forbiddenForAdmin[col.Field] {
			t.Errorf("admin scope included excluded column: %s (%s)", col.Field, col.Header)
		}
	}

	// 校验租户 SQL 白名单绝不含敏感词
	lowerSQL := strings.ToLower(UsageExportTenantSelectFields)
	for _, bad := range []string{"channel_name", "upstream_model", "upstream_request_id", "account_cost", "u.*"} {
		if strings.Contains(lowerSQL, bad) {
			t.Errorf("UsageExportTenantSelectFields must not reference %q", bad)
		}
	}
}

func TestFormatToolUsageText(t *testing.T) {
	if got := FormatToolUsageText(""); got != "" {
		t.Errorf("empty = %q, want empty", got)
	}
	if got := FormatToolUsageText(`{"web_search":3,"code_execution":1}`); got != "code_execution×1, web_search×3" {
		t.Errorf("got %q, want %q", got, "code_execution×1, web_search×3")
	}
	if got := FormatToolUsageText(`{"web_search":0}`); got != "" {
		t.Errorf("zero count = %q, want empty", got)
	}
}

func TestParseAndAccumulateSummary_DecimalPrecision(t *testing.T) {
	rec1 := gdb.Record{
		"id":                       gvar.New(int64(101)),
		"created_at":               gvar.New("2026-12-01 10:00:00"),
		"request_id":               gvar.New("req_001"),
		"username":                 gvar.New("alice"),
		"project_name":             gvar.New("proj-a"),
		"api_key_name":             gvar.New("prod-key"),
		"model_name":               gvar.New("claude-sonnet-4"),
		"request_type":             gvar.New(2),
		"status":                   gvar.New("success"),
		"billing_mode":             gvar.New("token"),
		"input_tokens":             gvar.New(int64(5000)),
		"cache_read_tokens":        gvar.New(int64(2000)),
		"cache_creation_tokens":    gvar.New(int64(1000)),
		"cache_creation_5m_tokens": gvar.New(int64(600)),
		"cache_creation_1h_tokens": gvar.New(int64(400)),
		"output_tokens":            gvar.New(int64(500)),
		"input_cost":               gvar.New("0.006000"),
		"output_cost":              gvar.New("0.007500"),
		"cache_read_cost":          gvar.New("0.000600"),
		"cache_creation_cost":      gvar.New("0.004000"),
		"tool_usage":               gvar.New(`{"web_search":2}`),
		"tool_surcharge_cost":      gvar.New("0.020000"),
		"rate_multiplier":          gvar.New("0.8"),
		"time_multiplier":          gvar.New("0.5"),
		"time_rule":                gvar.New("夜间优惠"),
		"actual_cost":              gvar.New("0.038100"),
		// 即使误传入敏感字段，租户视角解析也不应写入导出 map
		"channel_name":   gvar.New("secret-channel"),
		"upstream_model": gvar.New("secret-upstream"),
	}

	row := ParseUsageExportRecord(rec1, "USD", UsageExportScopeTenant)
	if row.BaseInputTokens != 2000 || row.CacheCreation5mTokens != 600 || row.CacheCreation1hTokens != 400 {
		t.Fatalf("unexpected tokens: base=%d 5m=%d 1h=%d", row.BaseInputTokens, row.CacheCreation5mTokens, row.CacheCreation1hTokens)
	}
	if row.ToolUsageText != "web_search×2" {
		t.Fatalf("unexpected tool usage: %q", row.ToolUsageText)
	}

	m := row.ToMap(UsageExportScopeTenant)
	if _, leaked := m["channel_name"]; leaked {
		t.Fatalf("channel_name leaked into tenant map")
	}
	if _, leaked := m["upstream_model"]; leaked {
		t.Fatalf("upstream_model leaked into tenant map")
	}
	if m["api_key_name"] != "prod-key" {
		t.Fatalf("api_key_name = %v, want prod-key", m["api_key_name"])
	}
	if m["time_rule"] != "夜间优惠" {
		t.Fatalf("time_rule = %v, want 夜间优惠", m["time_rule"])
	}

	acc := NewUsageExportSummaryAccumulator(UsageExportScopeTenant, "USD", nil)
	acc.Add(row)
	acc.Add(row)

	wantActual := decimal.RequireFromString("0.076200")
	if !acc.ActualCost.Equal(wantActual) {
		t.Fatalf("ActualCost = %s, want %s", acc.ActualCost.StringFixed(6), wantActual.StringFixed(6))
	}
	summary := acc.BuildSummarySheet()
	if summary.SheetName != "对账汇总" || len(summary.Tables) != 2 {
		t.Fatalf("unexpected summary sheet: name=%s tables=%d", summary.SheetName, len(summary.Tables))
	}
}
