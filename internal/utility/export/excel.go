package export

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/xuri/excelize/v2"

	"github.com/qianfree/team-api/internal/consts"
	"github.com/qianfree/team-api/internal/i18n"
)

type excelStyles struct {
	header         int
	text           int
	intCell        int
	moneyCell      int
	multiplierCell int
	footerText     int
	footerInt      int
	footerMoney    int
	footerMult     int
	summaryTitle   int
	summarySection int
	summaryLabel   int
	summaryText    int
	summaryInt     int
	summaryMoney   int
	summaryMult    int
}

func newExcelStyles(f *excelize.File) excelStyles {
	thinBorder := []excelize.Border{
		{Type: "left", Color: "D1D5DB", Style: 1},
		{Type: "top", Color: "D1D5DB", Style: 1},
		{Type: "bottom", Color: "D1D5DB", Style: 1},
		{Type: "right", Color: "D1D5DB", Style: 1},
	}
	fmtText := "@"
	fmtInt := "#,##0"
	fmtMoney := "0.000000"
	fmtMult := "0.0000"

	newStyle := func(st *excelize.Style) int {
		id, _ := f.NewStyle(st)
		return id
	}

	footerFill := excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#EFF6FF"}}
	footerFont := &excelize.Font{Bold: true}

	return excelStyles{
		header: newStyle(&excelize.Style{
			Font:      &excelize.Font{Bold: true},
			Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#F3F4F6"}},
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
			Border:    thinBorder,
		}),
		text: newStyle(&excelize.Style{
			CustomNumFmt: &fmtText,
		}),
		intCell: newStyle(&excelize.Style{
			CustomNumFmt: &fmtInt,
			Alignment:    &excelize.Alignment{Horizontal: "right"},
		}),
		moneyCell: newStyle(&excelize.Style{
			CustomNumFmt: &fmtMoney,
			Alignment:    &excelize.Alignment{Horizontal: "right"},
		}),
		multiplierCell: newStyle(&excelize.Style{
			CustomNumFmt: &fmtMult,
			Alignment:    &excelize.Alignment{Horizontal: "right"},
		}),
		footerText: newStyle(&excelize.Style{
			Font:   footerFont,
			Fill:   footerFill,
			Border: thinBorder,
		}),
		footerInt: newStyle(&excelize.Style{
			Font:         footerFont,
			Fill:         footerFill,
			Border:       thinBorder,
			CustomNumFmt: &fmtInt,
			Alignment:    &excelize.Alignment{Horizontal: "right"},
		}),
		footerMoney: newStyle(&excelize.Style{
			Font:         footerFont,
			Fill:         footerFill,
			Border:       thinBorder,
			CustomNumFmt: &fmtMoney,
			Alignment:    &excelize.Alignment{Horizontal: "right"},
		}),
		footerMult: newStyle(&excelize.Style{
			Font:         footerFont,
			Fill:         footerFill,
			Border:       thinBorder,
			CustomNumFmt: &fmtMult,
			Alignment:    &excelize.Alignment{Horizontal: "right"},
		}),
		summaryTitle: newStyle(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 14},
			Alignment: &excelize.Alignment{Vertical: "center"},
		}),
		summarySection: newStyle(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 11},
			Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#E5E7EB"}},
			Alignment: &excelize.Alignment{Vertical: "center"},
		}),
		summaryLabel: newStyle(&excelize.Style{
			Font:   &excelize.Font{Bold: true},
			Fill:   excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#F9FAFB"}},
			Border: thinBorder,
		}),
		summaryText: newStyle(&excelize.Style{
			CustomNumFmt: &fmtText,
			Border:       thinBorder,
		}),
		summaryInt: newStyle(&excelize.Style{
			CustomNumFmt: &fmtInt,
			Alignment:    &excelize.Alignment{Horizontal: "right"},
			Border:       thinBorder,
		}),
		summaryMoney: newStyle(&excelize.Style{
			CustomNumFmt: &fmtMoney,
			Alignment:    &excelize.Alignment{Horizontal: "right"},
			Border:       thinBorder,
		}),
		summaryMult: newStyle(&excelize.Style{
			CustomNumFmt: &fmtMult,
			Alignment:    &excelize.Alignment{Horizontal: "right"},
			Border:       thinBorder,
		}),
	}
}

func (s excelStyles) dataStyle(colType ColumnType) int {
	switch colType {
	case ColInt:
		return s.intCell
	case ColMoney:
		return s.moneyCell
	case ColMultiplier:
		return s.multiplierCell
	default:
		return s.text
	}
}

func (s excelStyles) footerStyle(colType ColumnType) int {
	switch colType {
	case ColInt:
		return s.footerInt
	case ColMoney:
		return s.footerMoney
	case ColMultiplier:
		return s.footerMult
	default:
		return s.footerText
	}
}

func (s excelStyles) summaryValueStyle(colType ColumnType) int {
	switch colType {
	case ColInt:
		return s.summaryInt
	case ColMoney:
		return s.summaryMoney
	case ColMultiplier:
		return s.summaryMult
	default:
		return s.summaryText
	}
}

func resolveColumnWidth(col Column) float64 {
	if col.Width > 0 {
		return col.Width
	}
	// 中文字符在 Excel 中约占 2 个英文字符宽度
	w := float64(len([]rune(col.Header)))*2.0 + 4
	if w < 12 {
		w = 12
	}
	if w > 40 {
		w = 40
	}
	return w
}

// BuildExcelBuffer 生成 Excel 二进制内容（同时供 HTTP 响应写入和单元测试复用）。
// 无 ctx 场景按中文输出；HTTP 路径请使用 BuildExcelBufferCtx。
func BuildExcelBuffer(config Config, data []map[string]any) (*bytes.Buffer, error) {
	return BuildExcelBufferCtx(context.Background(), config, data)
}

// BuildExcelBufferCtx 按 ctx 语言生成 Excel 二进制内容。
func BuildExcelBufferCtx(ctx context.Context, config Config, data []map[string]any) (*bytes.Buffer, error) {
	var buf bytes.Buffer
	err := WriteExcelStreamCtx(ctx, &buf, config, func(yield func(map[string]any) bool) {
		for _, row := range data {
			if !yield(row) {
				break
			}
		}
	})
	if err != nil {
		return nil, err
	}
	return &buf, nil
}

// WriteExcelStream 边拉取边通过 excelize.StreamWriter 写入 Excel（无 ctx，按中文输出）。
// HTTP 路径请使用 WriteExcelStreamCtx；超限时提前中止并返回 ErrExportRowLimitExceeded。
func WriteExcelStream(w io.Writer, config Config, queryFn func(yield func(map[string]any) bool)) error {
	return WriteExcelStreamCtx(context.Background(), w, config, queryFn)
}

// WriteExcelStreamCtx 边拉取边通过 excelize.StreamWriter 写入 Excel，
// 避免 30 万行全量 []map[string]any 驻留内存；超限时提前中止并返回 ErrExportRowLimitExceeded。
// 文件内容固定词（合计/对账汇总等）按 ctx 语言翻译；错误消息保持中文原文，
// 由统一响应出口按请求语言翻译。
func WriteExcelStreamCtx(ctx context.Context, w io.Writer, config Config, queryFn func(yield func(map[string]any) bool)) error {
	maxRows := config.GetMaxRows()

	f := excelize.NewFile()
	defer f.Close()

	styles := newExcelStyles(f)

	// 默认/兜底汇总 Sheet 名与合计行标签按语言翻译（重命名与写入引用同一译名，
	// 且英文译名满足 Excel 工作表名约束：≤31 字符、不含 : \ / ? * [ ]）
	totalLabel := i18n.T(ctx, "合计")
	summaryDefaultSheet := i18n.T(ctx, "对账汇总")

	hasSummary := config.SummaryBuilder != nil
	detailSheet := config.GetSheetName()
	summaryPlaceholder := "__summary_placeholder__"
	if hasSummary {
		if err := f.SetSheetName("Sheet1", summaryPlaceholder); err != nil {
			return fmt.Errorf("准备汇总工作表失败: %w", err)
		}
		if _, err := f.NewSheet(detailSheet); err != nil {
			return fmt.Errorf("创建明细工作表失败: %w", err)
		}
	} else if detailSheet != "Sheet1" {
		if err := f.SetSheetName("Sheet1", detailSheet); err != nil {
			return fmt.Errorf("重命名工作表失败: %w", err)
		}
	}

	sw, err := f.NewStreamWriter(detailSheet)
	if err != nil {
		return fmt.Errorf("初始化流式写入器失败: %w", err)
	}

	// StreamWriter 要求在写入行之前设置列宽
	for i, col := range config.Columns {
		_ = sw.SetColWidth(i+1, i+1, resolveColumnWidth(col))
	}

	// 表头行
	headerCells := make([]any, len(config.Columns))
	for i, col := range config.Columns {
		headerCells[i] = excelize.Cell{StyleID: styles.header, Value: col.Header}
	}
	if err := sw.SetRow("A1", headerCells, excelize.RowOpts{Height: 22}); err != nil {
		return fmt.Errorf("写入表头失败: %w", err)
	}

	// 流式写入数据行
	rowCells := make([]any, len(config.Columns))
	var (
		rowCount int
		overflow bool
		writeErr error
	)
	queryFn(func(row map[string]any) bool {
		if rowCount >= maxRows {
			overflow = true
			return false
		}
		rowNum := rowCount + 2
		for colIdx, col := range config.Columns {
			rowCells[colIdx] = excelize.Cell{
				StyleID: styles.dataStyle(col.Type),
				Value:   getExcelCellValue(row, col),
			}
		}
		cellRef, _ := excelize.CoordinatesToCellName(1, rowNum)
		if err := sw.SetRow(cellRef, rowCells); err != nil {
			writeErr = fmt.Errorf("写入第 %d 行数据失败: %w", rowNum, err)
			return false
		}
		rowCount++
		return true
	})
	if writeErr != nil {
		return writeErr
	}
	if overflow {
		// 必须挂业务码：统一响应出口只放行业务码/4xx 的原始消息，否则这条分流引导
		// 会被脱敏成「服务器内部错误」并落 sys_error_logs，前端 fallback_async 自动分流随之失效。
		// 前端凭 CodeExportRequiresAsync（而非中文文案）判断转异步，多语言下依然成立。
		// WrapCode 保持对哨兵的包装关系，errors.Is 识别不受影响。
		return gerror.WrapCode(gcode.New(consts.CodeExportRequiresAsync, "", nil), ErrExportRowLimitExceeded,
			fmt.Sprintf("数据量超过同步导出上限 %d 行，请使用后台异步导出", maxRows))
	}

	// 可选合计行（对 Summable 列写入 Excel SUM 公式）
	if config.EnableFooter && rowCount > 0 && len(config.Columns) > 0 {
		footerRow := rowCount + 2
		footerCells := make([]any, len(config.Columns))
		for i, col := range config.Columns {
			if i == 0 {
				footerCells[i] = excelize.Cell{StyleID: styles.footerText, Value: totalLabel}
				continue
			}
			if col.Summable {
				colName, _ := excelize.ColumnNumberToName(i + 1)
				footerCells[i] = excelize.Cell{
					StyleID: styles.footerStyle(col.Type),
					Formula: fmt.Sprintf("SUM(%s2:%s%d)", colName, colName, rowCount+1),
				}
			} else {
				footerCells[i] = excelize.Cell{StyleID: styles.footerText, Value: ""}
			}
		}
		cellRef, _ := excelize.CoordinatesToCellName(1, footerRow)
		if err := sw.SetRow(cellRef, footerCells, excelize.RowOpts{Height: 21}); err != nil {
			return fmt.Errorf("写入合计行失败: %w", err)
		}
	}

	if err := sw.Flush(); err != nil {
		return fmt.Errorf("刷新工作表失败: %w", err)
	}

	// 冻结首行 + 表头自动筛选（仅筛选数据行，不包含底部合计行）
	if config.FreezeHeader && len(config.Columns) > 0 {
		_ = f.SetPanes(detailSheet, &excelize.Panes{
			Freeze:      true,
			YSplit:      1,
			TopLeftCell: "A2",
			ActivePane:  "bottomLeft",
		})
		lastCol, _ := excelize.ColumnNumberToName(len(config.Columns))
		lastDataRow := rowCount + 1
		if lastDataRow < 1 {
			lastDataRow = 1
		}
		_ = f.AutoFilter(detailSheet, fmt.Sprintf("A1:%s%d", lastCol, lastDataRow), nil)
	}

	// 所有明细行拉取完毕后再构建汇总页，确保汇总与明细 100% 同步
	if hasSummary {
		summary := config.SummaryBuilder()
		if summary != nil {
			summarySheetName := summary.SheetName
			if summarySheetName == "" {
				summarySheetName = summaryDefaultSheet
			}
			if summarySheetName == detailSheet {
				summarySheetName = summaryDefaultSheet
			}
			if err := f.SetSheetName(summaryPlaceholder, summarySheetName); err != nil {
				return fmt.Errorf("重命名汇总工作表失败: %w", err)
			}
			if err := writeSummarySheet(ctx, f, summarySheetName, summary, styles); err != nil {
				return err
			}
			f.SetActiveSheet(0)
		} else {
			_ = f.DeleteSheet(summaryPlaceholder)
		}
	}

	if err := f.Write(w); err != nil {
		return fmt.Errorf("写出 Excel 失败: %w", err)
	}
	return nil
}

// StreamExcel 流式构建 Excel 并直接写入 HTTP 响应（超限时响应头尚未发出，可干净返回 JSON 错误）。
func StreamExcel(r *ghttp.Request, config Config, queryFn func(yield func(map[string]any) bool)) error {
	var buf bytes.Buffer
	if err := WriteExcelStreamCtx(r.Context(), &buf, config, queryFn); err != nil {
		return err
	}

	filename := config.Filename
	if filename == "" {
		filename = defaultFilename("export")
	}
	setDownloadHeaders(r, filename, "xlsx")

	_, err := r.Response.RawWriter().Write(buf.Bytes())
	return err
}

// ExcelPartWriter 单个分片 Excel 的流式写入器，供千万级异步导出按分片写入 ZIP 压缩包。
// 借助 excelize.StreamWriter 的大文件落盘机制，每写完一个分片即释放文件对象，内存常驻极低。
type ExcelPartWriter struct {
	file         *excelize.File
	sw           *excelize.StreamWriter
	sheet        string
	columns      []Column
	styles       excelStyles
	rowCells     []any
	rowCount     int
	freezeHeader bool
	enableFooter bool
	lang         i18n.Lang
}

// NewExcelPartWriter 创建一个分片 Excel 流式写入器并写出表头。
// sheet 与 columns 由调用方按语言翻译后传入；合计行等文件内固定词按 ctx 语言翻译。
func NewExcelPartWriter(ctx context.Context, sheet string, columns []Column, freezeHeader, enableFooter bool) (*ExcelPartWriter, error) {
	if sheet == "" {
		sheet = i18n.T(ctx, "用量明细")
	}
	f := excelize.NewFile()
	if sheet != "Sheet1" {
		if err := f.SetSheetName("Sheet1", sheet); err != nil {
			_ = f.Close()
			return nil, fmt.Errorf("重命名分片工作表失败: %w", err)
		}
	}
	styles := newExcelStyles(f)
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("初始化分片流式写入器失败: %w", err)
	}
	for i, col := range columns {
		_ = sw.SetColWidth(i+1, i+1, resolveColumnWidth(col))
	}
	headerCells := make([]any, len(columns))
	for i, col := range columns {
		headerCells[i] = excelize.Cell{StyleID: styles.header, Value: col.Header}
	}
	if err := sw.SetRow("A1", headerCells, excelize.RowOpts{Height: 22}); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("写入分片表头失败: %w", err)
	}
	return &ExcelPartWriter{
		file:         f,
		sw:           sw,
		sheet:        sheet,
		columns:      columns,
		styles:       styles,
		rowCells:     make([]any, len(columns)),
		freezeHeader: freezeHeader,
		enableFooter: enableFooter,
		lang:         i18n.FromCtx(ctx),
	}, nil
}

// WriteRow 写入一行明细数据。
func (p *ExcelPartWriter) WriteRow(row map[string]any) error {
	rowNum := p.rowCount + 2
	for colIdx, col := range p.columns {
		p.rowCells[colIdx] = excelize.Cell{
			StyleID: p.styles.dataStyle(col.Type),
			Value:   getExcelCellValue(row, col),
		}
	}
	cellRef, _ := excelize.CoordinatesToCellName(1, rowNum)
	if err := p.sw.SetRow(cellRef, p.rowCells); err != nil {
		return err
	}
	p.rowCount++
	return nil
}

// WriteToAndClose 刷新合计行、冻结窗格与自动筛选，将 .xlsx 写入目标 writer 并关闭释放资源。
func (p *ExcelPartWriter) WriteToAndClose(w io.Writer) error {
	defer p.file.Close()

	if p.enableFooter && p.rowCount > 0 && len(p.columns) > 0 {
		footerRow := p.rowCount + 2
		footerCells := make([]any, len(p.columns))
		for i, col := range p.columns {
			if i == 0 {
				footerCells[i] = excelize.Cell{StyleID: p.styles.footerText, Value: i18n.TL(p.lang, "合计")}
				continue
			}
			if col.Summable {
				colName, _ := excelize.ColumnNumberToName(i + 1)
				footerCells[i] = excelize.Cell{
					StyleID: p.styles.footerStyle(col.Type),
					Formula: fmt.Sprintf("SUM(%s2:%s%d)", colName, colName, p.rowCount+1),
				}
			} else {
				footerCells[i] = excelize.Cell{StyleID: p.styles.footerText, Value: ""}
			}
		}
		cellRef, _ := excelize.CoordinatesToCellName(1, footerRow)
		if err := p.sw.SetRow(cellRef, footerCells, excelize.RowOpts{Height: 21}); err != nil {
			return fmt.Errorf("写入分片合计行失败: %w", err)
		}
	}

	if err := p.sw.Flush(); err != nil {
		return fmt.Errorf("刷新分片工作表失败: %w", err)
	}

	if p.freezeHeader && len(p.columns) > 0 {
		_ = p.file.SetPanes(p.sheet, &excelize.Panes{
			Freeze:      true,
			YSplit:      1,
			TopLeftCell: "A2",
			ActivePane:  "bottomLeft",
		})
		lastCol, _ := excelize.ColumnNumberToName(len(p.columns))
		lastDataRow := p.rowCount + 1
		if lastDataRow < 1 {
			lastDataRow = 1
		}
		_ = p.file.AutoFilter(p.sheet, fmt.Sprintf("A1:%s%d", lastCol, lastDataRow), nil)
	}

	return p.file.Write(w)
}

// Close 仅关闭释放资源（用于异常中断时清理）。
func (p *ExcelPartWriter) Close() error {
	if p.file != nil {
		return p.file.Close()
	}
	return nil
}

// writeSummarySheet 写入「对账汇总」工作表（导出条件 + 总览指标 + 分组统计表）。
// 区块标题（导出信息/对账汇总指标）按 ctx 语言翻译；标签与数据由调用方产出。
func writeSummarySheet(ctx context.Context, f *excelize.File, sheet string, summary *SummarySheet, styles excelStyles) error {
	row := 1
	maxCols := 2
	for _, tbl := range summary.Tables {
		if len(tbl.Columns) > maxCols {
			maxCols = len(tbl.Columns)
		}
	}
	lastColName, _ := excelize.ColumnNumberToName(maxCols)

	// 顶部标题
	if summary.Title != "" {
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), summary.Title)
		_ = f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", lastColName, row))
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", lastColName, row), styles.summaryTitle)
		_ = f.SetRowHeight(sheet, row, 28)
		row += 2
	}

	// 元信息区（导出范围/筛选条件）
	if len(summary.Meta) > 0 {
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), i18n.T(ctx, "导出信息"))
		_ = f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", lastColName, row))
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", lastColName, row), styles.summarySection)
		_ = f.SetRowHeight(sheet, row, 22)
		row++

		for _, kv := range summary.Meta {
			_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), kv.Label)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), styles.summaryLabel)
			_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", row), toExcelTypedValue(kv.Value, kv.Type))
			_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("B%d", row), styles.summaryValueStyle(kv.Type))
			row++
		}
		row++
	}

	// 核心汇总指标区
	if len(summary.Metrics) > 0 {
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), i18n.T(ctx, "对账汇总指标"))
		_ = f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", lastColName, row))
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", lastColName, row), styles.summarySection)
		_ = f.SetRowHeight(sheet, row, 22)
		row++

		for _, kv := range summary.Metrics {
			_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), kv.Label)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), styles.summaryLabel)
			_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", row), toExcelTypedValue(kv.Value, kv.Type))
			_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("B%d", row), styles.summaryValueStyle(kv.Type))
			row++
		}
		row++
	}

	// 分组汇总表（如按模型、按 API Key 汇总）
	colWidths := make(map[int]float64)
	colWidths[1] = 26
	colWidths[2] = 28

	for _, tbl := range summary.Tables {
		if tbl.Title != "" {
			tblLastCol, _ := excelize.ColumnNumberToName(max(2, len(tbl.Columns)))
			_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", row), tbl.Title)
			_ = f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", tblLastCol, row))
			_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("%s%d", tblLastCol, row), styles.summarySection)
			_ = f.SetRowHeight(sheet, row, 22)
			row++
		}

		// 表头
		for i, col := range tbl.Columns {
			cell, _ := excelize.CoordinatesToCellName(i+1, row)
			_ = f.SetCellValue(sheet, cell, col.Header)
			_ = f.SetCellStyle(sheet, cell, cell, styles.header)
			w := resolveColumnWidth(col)
			if w > colWidths[i+1] {
				colWidths[i+1] = w
			}
		}
		_ = f.SetRowHeight(sheet, row, 22)
		row++

		// 数据行
		for _, rData := range tbl.Rows {
			for i, col := range tbl.Columns {
				cell, _ := excelize.CoordinatesToCellName(i+1, row)
				_ = f.SetCellValue(sheet, cell, getExcelCellValue(rData, col))
				_ = f.SetCellStyle(sheet, cell, cell, styles.summaryValueStyle(col.Type))
			}
			row++
		}
		row++
	}

	for colIdx, width := range colWidths {
		colName, _ := excelize.ColumnNumberToName(colIdx)
		_ = f.SetColWidth(sheet, colName, colName, width)
	}

	return nil
}

// BuildSummaryOnlyExcelBuffer 生成仅含「对账汇总」工作表的 Excel 二进制内容，
// 供异步海量导出打包进 ZIP（与分片 CSV 搭配，避免 5000 万行写入单个 Excel 爆内存）。
// summary 的标签/表头由调用方按语言产出，此处按 ctx 语言翻译文件内固定词。
func BuildSummaryOnlyExcelBuffer(ctx context.Context, summary *SummarySheet) (*bytes.Buffer, error) {
	if summary == nil {
		return nil, gerror.New("汇总数据为空")
	}
	f := excelize.NewFile()
	defer f.Close()

	styles := newExcelStyles(f)
	sheetName := summary.SheetName
	if sheetName == "" {
		sheetName = i18n.T(ctx, "对账汇总")
	}
	if sheetName != "Sheet1" {
		if err := f.SetSheetName("Sheet1", sheetName); err != nil {
			return nil, fmt.Errorf("重命名汇总工作表失败: %w", err)
		}
	}
	if err := writeSummarySheet(ctx, f, sheetName, summary, styles); err != nil {
		return nil, err
	}
	f.SetActiveSheet(0)

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("生成汇总 Excel 失败: %w", err)
	}
	return buf, nil
}

// WriteExcel generates an Excel file and writes it as an HTTP response.
// The entire dataset must fit in memory; use CSV for very large exports.
func WriteExcel(r *ghttp.Request, config Config, data []map[string]any) error {
	buf, err := BuildExcelBufferCtx(r.Context(), config, data)
	if err != nil {
		return err
	}

	filename := config.Filename
	if filename == "" {
		filename = defaultFilename("export")
	}
	setDownloadHeaders(r, filename, "xlsx")

	_, err = r.Response.RawWriter().Write(buf.Bytes())
	return err
}
