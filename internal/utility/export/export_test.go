package export

import (
	"bytes"
	"encoding/csv"
	"errors"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func TestWriteCSV_TypedFormattingAndInjectionDefense(t *testing.T) {
	cols := []Column{
		{Field: "id", Header: "ID", Type: ColString},
		{Field: "name", Header: "名称", Type: ColString},
		{Field: "tokens", Header: "Token", Type: ColInt},
		{Field: "cost", Header: "费用", Type: ColMoney},
		{Field: "mul", Header: "倍率", Type: ColMultiplier},
	}

	var buf bytes.Buffer
	err := WriteCSV(&buf, Config{Columns: cols}, func(yield func(map[string]any) bool) {
		yield(map[string]any{
			"id":     "9007199254740993",
			"name":   "=CMD|' /C calc'!A0",
			"tokens": int64(12345),
			"cost":   decimal.RequireFromString("0.1234567"),
			"mul":    decimal.RequireFromString("0.85"),
		})
	})
	if err != nil {
		t.Fatalf("WriteCSV failed: %v", err)
	}

	raw := buf.Bytes()
	// 校验 UTF-8 BOM
	if len(raw) < 3 || raw[0] != 0xEF || raw[1] != 0xBB || raw[2] != 0xBF {
		t.Fatalf("expected UTF-8 BOM prefix")
	}

	records, err := csv.NewReader(bytes.NewReader(raw[3:])).ReadAll()
	if err != nil {
		t.Fatalf("parse csv failed: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 rows (header+data), got %d", len(records))
	}

	row := records[1]
	if row[0] != "9007199254740993" {
		t.Errorf("id = %q, want 9007199254740993", row[0])
	}
	// 公式注入必须前置单引号中和
	if !strings.HasPrefix(row[1], "'=") {
		t.Errorf("expected CSV formula sanitization on name, got %q", row[1])
	}
	if row[2] != "12345" {
		t.Errorf("tokens = %q, want 12345", row[2])
	}
	if row[3] != "0.123457" {
		t.Errorf("cost = %q, want 0.123457 (6 decimals)", row[3])
	}
	if row[4] != "0.8500" {
		t.Errorf("mul = %q, want 0.8500 (4 decimals)", row[4])
	}
}

func TestBuildExcelBuffer_SummaryAndTypedDetailSheet(t *testing.T) {
	cols := []Column{
		{Field: "id", Header: "日志ID", Type: ColString},
		{Field: "tokens", Header: "输入Token", Type: ColInt, Summable: true},
		{Field: "cost", Header: "实际费用", Type: ColMoney, Summable: true},
		{Field: "mul", Header: "租户倍率", Type: ColMultiplier},
	}

	data := []map[string]any{
		{
			"id":     "10000000000000001",
			"tokens": int64(1000),
			"cost":   decimal.RequireFromString("0.001500"),
			"mul":    decimal.RequireFromString("0.8"),
		},
		{
			"id":     "10000000000000002",
			"tokens": int64(2500),
			"cost":   decimal.RequireFromString("0.003250"),
			"mul":    decimal.RequireFromString("1"),
		},
	}

	cfg := Config{
		Format:       "xlsx",
		SheetName:    "用量明细",
		Columns:      cols,
		FreezeHeader: true,
		EnableFooter: true,
		SummaryBuilder: func() *SummarySheet {
			return &SummarySheet{
				SheetName: "对账汇总",
				Title:     "用量日志对账汇总",
				Meta: []SummaryKV{
					{Label: "计费币种", Value: "USD", Type: ColString},
				},
				Metrics: []SummaryKV{
					{Label: "实际费用合计(USD)", Value: decimal.RequireFromString("0.004750"), Type: ColMoney},
				},
				Tables: []SummaryTable{
					{
						Title: "按模型汇总",
						Columns: []Column{
							{Field: "model", Header: "模型标识", Type: ColString},
							{Field: "cost", Header: "实际费用", Type: ColMoney},
						},
						Rows: []map[string]any{
							{"model": "gpt-4o", "cost": decimal.RequireFromString("0.004750")},
						},
					},
				},
			}
		},
	}

	buf, err := BuildExcelBuffer(cfg, data)
	if err != nil {
		t.Fatalf("BuildExcelBuffer failed: %v", err)
	}

	f, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("OpenReader failed: %v", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) != 2 || sheets[0] != "对账汇总" || sheets[1] != "用量明细" {
		t.Fatalf("unexpected sheets order: %v", sheets)
	}

	// 验证明细页大整数 ID 为纯文本，不会变科学计数法
	idVal, err := f.GetCellValue("用量明细", "A2")
	if err != nil || idVal != "10000000000000001" {
		t.Errorf("A2 = %q (err=%v), want 10000000000000001", idVal, err)
	}

	// 验证数值列为真实数字类型（非字符串）
	cellType, err := f.GetCellType("用量明细", "C2")
	if err != nil || cellType != excelize.CellTypeUnset && cellType != excelize.CellTypeNumber {
		t.Errorf("C2 cellType = %v (err=%v), want numeric", cellType, err)
	}

	// 验证底部合计行包含 SUM 公式
	footerLabel, _ := f.GetCellValue("用量明细", "A4")
	if footerLabel != "合计" {
		t.Errorf("A4 = %q, want 合计", footerLabel)
	}
	sumTokensFormula, _ := f.GetCellFormula("用量明细", "B4")
	if sumTokensFormula != "SUM(B2:B3)" {
		t.Errorf("B4 formula = %q, want SUM(B2:B3)", sumTokensFormula)
	}
	sumCostFormula, _ := f.GetCellFormula("用量明细", "C4")
	if sumCostFormula != "SUM(C2:C3)" {
		t.Errorf("C4 formula = %q, want SUM(C2:C3)", sumCostFormula)
	}
}

func TestWriteExcelStream_OverflowSentinel(t *testing.T) {
	var buf bytes.Buffer
	err := WriteExcelStream(&buf, Config{
		Columns: []Column{{Field: "v", Header: "值", Type: ColString}},
		MaxRows: 2,
	}, func(yield func(map[string]any) bool) {
		for i := 0; i < 5; i++ {
			if !yield(map[string]any{"v": "x"}) {
				return
			}
		}
	})
	if !errors.Is(err, ErrExportRowLimitExceeded) {
		t.Fatalf("expected ErrExportRowLimitExceeded, got %v", err)
	}
}
