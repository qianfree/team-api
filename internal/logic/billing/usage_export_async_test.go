package billing

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func makeSampleUsageExportRow(id int64, model, apiKey, cost string) UsageExportRow {
	c := decimal.RequireFromString(cost)
	return UsageExportRow{
		ID:                    id,
		CreatedAt:             "2026-12-01 12:00:00",
		RequestID:             fmt.Sprintf("req_%d", id),
		Username:              "alice",
		ProjectName:           "proj-alpha",
		APIKeyName:            apiKey,
		ModelName:             model,
		RequestType:           2,
		Status:                "success",
		BillingMode:           "token",
		BaseInputTokens:       1000,
		CacheReadTokens:       500,
		CacheCreation5mTokens: 200,
		CacheCreation1hTokens: 100,
		OutputTokens:          300,
		Currency:              "USD",
		InputCost:             decimal.RequireFromString("0.001000"),
		OutputCost:            decimal.RequireFromString("0.002000"),
		CacheReadCost:         decimal.RequireFromString("0.000100"),
		CacheCreationCost:     decimal.RequireFromString("0.000400"),
		ToolUsageText:         "web_search×1",
		ToolSurchargeCost:     decimal.RequireFromString("0.010000"),
		RateMultiplier:        decimal.RequireFromString("0.8"),
		TimeMultiplier:        decimal.RequireFromString("1"),
		ActualCost:            c,
	}
}

func TestUsageExportAsyncConstants(t *testing.T) {
	if UsageExportSyncMaxWindowDays != 10 {
		t.Fatalf("UsageExportSyncMaxWindowDays = %d, want 10", UsageExportSyncMaxWindowDays)
	}
	if UsageExportSyncMaxRows != 299_999 {
		t.Fatalf("UsageExportSyncMaxRows = %d, want 299999 (<300000)", UsageExportSyncMaxRows)
	}
	if UsageExportAsyncMaxRows != 50_000_000 {
		t.Fatalf("UsageExportAsyncMaxRows = %d, want 50000000", UsageExportAsyncMaxRows)
	}
	if UsageExportAsyncCSVRowsPerPart != 500_000 {
		t.Fatalf("UsageExportAsyncCSVRowsPerPart = %d, want 500000", UsageExportAsyncCSVRowsPerPart)
	}
	if UsageExportAsyncExcelRowsPerPart != 200_000 {
		t.Fatalf("UsageExportAsyncExcelRowsPerPart = %d, want 200000", UsageExportAsyncExcelRowsPerPart)
	}
}

func TestValidateUsageSyncExportWindow(t *testing.T) {
	// 9 天：严格小于 10 天，允许同步
	if err := ValidateUsageSyncExportWindow("2026-11-01 00:00:00", "2026-11-09 23:59:59"); err != nil {
		t.Fatalf("expected <10 days to pass, got %v", err)
	}
	// 正好 10 天（10 * 24h）：拒绝同步，引导后台异步导出
	if err := ValidateUsageSyncExportWindow("2026-11-01 00:00:00", "2026-11-11 00:00:00"); err == nil {
		t.Fatalf("expected >=10 days to fail sync window check")
	} else if !strings.Contains(err.Error(), "后台异步导出") {
		t.Fatalf("expected async hint in error, got %q", err.Error())
	}
}

func TestWriteUsageExportZip_ExcelSharding(t *testing.T) {
	var buf bytes.Buffer
	stats, err := WriteUsageExportZip(&buf, UsageExportZipOptions{
		Scope:       UsageExportScopeTenant,
		Format:      "xlsx",
		Currency:    "USD",
		MaxRows:     10,
		RowsPerPart: 2,
	}, func(yield func(UsageExportRow) error) error {
		for i := int64(1); i <= 5; i++ {
			if err := yield(makeSampleUsageExportRow(i, "gpt-4o", "key-1", "0.020000")); err != nil {
				return err
			}
		}
		return nil
	}, nil)
	if err != nil {
		t.Fatalf("WriteUsageExportZip(xlsx) failed: %v", err)
	}
	if stats.ExportedRows != 5 || stats.PartCount != 3 || stats.Truncated {
		t.Fatalf("unexpected xlsx zip stats: %+v", stats)
	}
	if stats.TotalActualCost != "0.100000" {
		t.Fatalf("TotalActualCost = %s, want 0.100000", stats.TotalActualCost)
	}

	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("open zip failed: %v", err)
	}
	entries := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		entries[f.Name] = f
	}
	for _, name := range []string{"00_对账汇总.xlsx", "usage_part_001.xlsx", "usage_part_002.xlsx", "usage_part_003.xlsx"} {
		zf, ok := entries[name]
		if !ok {
			t.Fatalf("missing expected xlsx entry %s in zip", name)
		}
		rc, err := zf.Open()
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		raw, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		xl, err := excelize.OpenReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("parse excel %s: %v", name, err)
		}
		if name == "usage_part_001.xlsx" {
			headerA1, _ := xl.GetCellValue("用量明细", "A1")
			if headerA1 != "请求时间" {
				t.Errorf("%s A1 = %q, want 请求时间", name, headerA1)
			}
			footerA4, _ := xl.GetCellValue("用量明细", "A4")
			if footerA4 != "合计" {
				t.Errorf("%s A4 = %q, want 合计", name, footerA4)
			}
		}
		_ = xl.Close()
	}
}

func TestWriteUsageExportZip_ShardingAndTruncationAndSummary(t *testing.T) {
	var buf bytes.Buffer
	var progressHits []int64

	// 模拟 7 条输入，每片 2 条，上限 5 条 → 应导出 5 条、3 个 CSV 分片（2+2+1）+ 1 份汇总 Excel，并标记 truncated=true
	stats, err := WriteUsageExportZip(&buf, UsageExportZipOptions{
		Scope:        UsageExportScopeTenant,
		Currency:     "USD",
		MaxRows:      5,
		RowsPerPart:  2,
		ProgressStep: 2,
	}, func(yield func(UsageExportRow) error) error {
		for i := int64(1); i <= 7; i++ {
			row := makeSampleUsageExportRow(i, "claude-sonnet-4", "prod-key", "0.013500")
			if err := yield(row); err != nil {
				return err
			}
		}
		return nil
	}, func(exportedRows int64, partCount int) error {
		progressHits = append(progressHits, exportedRows)
		return nil
	})
	if err != nil {
		t.Fatalf("WriteUsageExportZip failed: %v", err)
	}

	if stats.ExportedRows != 5 || stats.PartCount != 3 || !stats.Truncated {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if stats.TotalActualCost != "0.067500" {
		t.Fatalf("TotalActualCost = %s, want 0.067500", stats.TotalActualCost)
	}
	if len(progressHits) != 2 || progressHits[0] != 2 || progressHits[1] != 4 {
		t.Fatalf("unexpected progress callbacks: %v", progressHits)
	}

	// 解压校验 ZIP 内容
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("open zip failed: %v", err)
	}
	entries := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		entries[f.Name] = f
	}

	wantCSVCounts := map[string]int{
		"usage_part_001.csv": 3, // header + 2 rows
		"usage_part_002.csv": 3, // header + 2 rows
		"usage_part_003.csv": 2, // header + 1 row
	}
	for name, wantLines := range wantCSVCounts {
		zf, ok := entries[name]
		if !ok {
			t.Fatalf("missing zip entry %s", name)
		}
		rc, err := zf.Open()
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		raw, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if len(raw) < 3 || raw[0] != 0xEF || raw[1] != 0xBB || raw[2] != 0xBF {
			t.Fatalf("%s missing UTF-8 BOM", name)
		}
		recs, err := csv.NewReader(bytes.NewReader(raw[3:])).ReadAll()
		if err != nil {
			t.Fatalf("parse csv %s: %v", name, err)
		}
		if len(recs) != wantLines {
			t.Errorf("%s line count = %d, want %d", name, len(recs), wantLines)
		}
		// 首列必须是「请求时间」（已移除日志ID）
		if recs[0][0] != "请求时间" {
			t.Errorf("%s first header = %q, want 请求时间", name, recs[0][0])
		}
	}

	// 校验 00_对账汇总.xlsx 可正常读取
	sumFile, ok := entries["00_对账汇总.xlsx"]
	if !ok {
		t.Fatalf("missing 00_对账汇总.xlsx in zip")
	}
	rc, err := sumFile.Open()
	if err != nil {
		t.Fatalf("open summary xlsx: %v", err)
	}
	sumBytes, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("read summary xlsx: %v", err)
	}
	xl, err := excelize.OpenReader(bytes.NewReader(sumBytes))
	if err != nil {
		t.Fatalf("excelize open summary: %v", err)
	}
	defer xl.Close()
	if sheets := xl.GetSheetList(); len(sheets) != 1 || sheets[0] != "对账汇总" {
		t.Fatalf("unexpected summary sheets: %v", sheets)
	}
}

func TestWriteUsageExportZip_EmptyAndCancellation(t *testing.T) {
	// 空结果集仍应生成合法 ZIP（含空表头 CSV + 汇总 Excel）
	var emptyBuf bytes.Buffer
	stats, err := WriteUsageExportZip(&emptyBuf, UsageExportZipOptions{
		Scope:    UsageExportScopeTenant,
		Currency: "CNY",
	}, func(yield func(UsageExportRow) error) error {
		return nil
	}, nil)
	if err != nil {
		t.Fatalf("empty export failed: %v", err)
	}
	if stats.ExportedRows != 0 || stats.PartCount != 1 {
		t.Fatalf("unexpected empty stats: %+v", stats)
	}

	// 取消回调返回错误时必须立即中断
	cancelErr := errors.New("cancelled by user")
	var cancelBuf bytes.Buffer
	_, err = WriteUsageExportZip(&cancelBuf, UsageExportZipOptions{
		Scope:        UsageExportScopeTenant,
		Currency:     "USD",
		ProgressStep: 1,
	}, func(yield func(UsageExportRow) error) error {
		for i := int64(1); i <= 10; i++ {
			if err := yield(makeSampleUsageExportRow(i, "gpt-4o", "k1", "0.01")); err != nil {
				return err
			}
		}
		return nil
	}, func(exportedRows int64, partCount int) error {
		return cancelErr
	})
	if !errors.Is(err, cancelErr) {
		t.Fatalf("expected cancelErr, got %v", err)
	}
}

func TestBuildAsyncUsageExportQuery_TenantIsolation(t *testing.T) {
	selectSQL, _, whereSQL, args := BuildAsyncUsageExportQuery(UsageLogExportPayload{
		Source:      "tenant",
		Scope:       "admin", // 即使传入 admin，租户查询也只用白名单且强制隔离
		TenantID:    42,
		OwnerUserID: 7,
		OwnerRole:   "member",
		StartDate:   "2026-01-01",
	}, UsageExportScopeTenant)

	if strings.Contains(strings.ToLower(selectSQL), "channel_name") ||
		strings.Contains(strings.ToLower(selectSQL), "upstream_model") {
		t.Fatalf("tenant async SQL must not select internal columns: %s", selectSQL)
	}
	if !strings.Contains(whereSQL, "u.tenant_id = ?") || !strings.Contains(whereSQL, "u.user_id = ?") {
		t.Fatalf("member tenant query must enforce tenant_id and user_id isolation: %s", whereSQL)
	}
	if len(args) < 2 || args[0] != int64(42) || args[1] != int64(7) {
		t.Fatalf("unexpected tenant isolation args: %v", args)
	}
}
