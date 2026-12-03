package export

import (
	"context"
	"errors"
	"fmt"

	"github.com/gogf/gf/v2/frame/g"
)

// ErrExportRowLimitExceeded 同步导出超过行数上限时返回（调用方或前端可据此自动转后台异步导出）。
var ErrExportRowLimitExceeded = errors.New("export row limit exceeded")

// ColumnType 定义导出列的单元格数据类型。
// 默认值 ColString 保持与历史导出 100% 兼容；数值列显式声明类型后，
// Excel 会按原生数值写入并配置数字格式，方便直接 SUM / 透视对账。
type ColumnType int

const (
	ColString     ColumnType = iota // 文本（默认）：避免大整数转科学计数法
	ColInt                          // 整数（Token、次数等）：Excel #,##0
	ColMoney                        // 金额（本位币，6 位小数）：Excel 0.000000
	ColMultiplier                   // 倍率（4 位小数）：Excel 0.0000
)

// Column defines one column in the exported file.
type Column struct {
	Field     string           // Key in the data map
	Header    string           // Display header (Chinese)
	Type      ColumnType       // Optional cell data type (default ColString)
	Width     float64          // Optional Excel column width override
	Summable  bool             // Excel 明细页底部是否纳入 SUM 合计行
	Transform func(any) string // Optional value transformer
}

// SummaryKV 汇总页键值对（导出条件或核心统计指标）。
type SummaryKV struct {
	Label string
	Value any
	Type  ColumnType
}

// SummaryTable 汇总页分组统计表（如按模型汇总）。
type SummaryTable struct {
	Title   string
	Columns []Column
	Rows    []map[string]any
}

// SummarySheet Excel 对账汇总页配置。
type SummarySheet struct {
	SheetName string         // 默认 "对账汇总"
	Title     string         // 顶部主标题
	Meta      []SummaryKV    // 导出范围/筛选条件等元信息
	Metrics   []SummaryKV    // 核心对账汇总指标
	Tables    []SummaryTable // 分组汇总明细表
}

// Config holds the full export configuration.
type Config struct {
	Format         string               // "csv" or "xlsx"
	Filename       string               // Without extension
	SheetName      string               // 明细 Sheet 名称（默认 "Sheet1"）
	Columns        []Column             // Ordered column definitions
	MaxRows        int                  // Safety cap for Excel (default 100000)
	CSVMaxRows     int                  // Optional cap for CSV (default = GetMaxRows())
	FreezeHeader   bool                 // Excel 冻结首行并开启自动筛选
	EnableFooter   bool                 // Excel 明细页底部追加合计行
	SummaryBuilder func() *SummarySheet // Excel 汇总页构建器（在所有明细行拉取完毕后调用）
}

// GetMaxRows returns the configured max rows for Excel or the default.
func (c Config) GetMaxRows() int {
	if c.MaxRows <= 0 {
		return 100000
	}
	return c.MaxRows
}

// GetCSVMaxRows returns the configured max rows for CSV (defaults to GetMaxRows).
func (c Config) GetCSVMaxRows() int {
	if c.CSVMaxRows > 0 {
		return c.CSVMaxRows
	}
	return c.GetMaxRows()
}

// GetSheetName returns the detail sheet name (defaults to "Sheet1").
func (c Config) GetSheetName() string {
	if c.SheetName != "" {
		return c.SheetName
	}
	return "Sheet1"
}

// GenericExport handles format normalization and xlsx/csv branching.
// queryFn yields data rows — same callback as StreamCSV's queryFn.
// For xlsx: collects rows from queryFn (capped), then calls WriteExcel.
// For csv: passes queryFn to StreamCSV for streaming (capped).
//
// 行数上限在这里统一强制执行（对拉取过程截停，而不是拉完再检查）：
// 导出的数据源是「无总量保证」的分批循环查询，上限是防止一次导出请求
// 拖着数据库扫全量大表的最后一道护栏。
//   - xlsx：达到上限直接返回错误（此时还未写出任何响应，能干净地报错），
//     并且不再继续拉取 —— 旧实现是全部拉进内存后才检查，护栏形同虚设；
//   - csv：边查边流式写出，表头和数据已经发给客户端，超限时无法再改报错误，
//     只能停止拉取并在文件末尾追加一行可见的截断标记，避免使用者
//     误把部分数据当作全量。
func GenericExport(ctx context.Context, config Config, queryFn func(yield func(map[string]any) bool)) error {
	r := g.RequestFromCtx(ctx)
	config.Format = detectFormat(config.Format)

	if config.Format == "xlsx" {
		return StreamExcel(r, config, queryFn)
	}

	csvMaxRows := config.GetCSVMaxRows()
	truncated := false
	capped := func(yield func(map[string]any) bool) {
		rowCount := 0
		queryFn(func(row map[string]any) bool {
			if rowCount >= csvMaxRows {
				truncated = true
				return false
			}
			rowCount++
			return yield(row)
		})
		if truncated && len(config.Columns) > 0 {
			yield(map[string]any{
				config.Columns[0].Field: fmt.Sprintf("注意：已达到同步导出上限 %d 行，结果被截断，请改用后台异步导出获取完整数据", csvMaxRows),
			})
		}
	}
	return StreamCSV(r, config, capped)
}
