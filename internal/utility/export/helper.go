package export

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/shopspring/decimal"
)

var (
	csvContentType  = "text/csv; charset=utf-8"
	xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
)

// setDownloadHeaders sets HTTP headers for file download.
func setDownloadHeaders(r *ghttp.Request, filename, format string) {
	contentType := csvContentType
	ext := ".csv"
	if format == "xlsx" {
		contentType = xlsxContentType
		ext = ".xlsx"
	}

	encodedName := url.PathEscape(filename + ext)
	r.Response.Header().Set("Content-Type", contentType)
	r.Response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, filename+ext, encodedName))
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
}

// defaultFilename generates a default filename with timestamp.
func defaultFilename(prefix string) string {
	return fmt.Sprintf("%s_%s", prefix, time.Now().Format("20060102_150405"))
}

// detectFormat validates and normalizes the format string.
func detectFormat(format string) string {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "xlsx" || f == "excel" {
		return "xlsx"
	}
	return "csv"
}

// GetCellValue extracts a formatted string value from a row map, applying Transform or ColumnType formatting.
func GetCellValue(row map[string]any, col Column) string {
	val, ok := row[col.Field]
	if !ok {
		return ""
	}
	if col.Transform != nil {
		return col.Transform(val)
	}
	if val == nil {
		return ""
	}
	return formatTypedString(val, col.Type)
}

// formatTypedString 按列类型格式化为字符串（CSV 输出及纯文本兜底共用）。
func formatTypedString(val any, colType ColumnType) string {
	if val == nil {
		return ""
	}
	switch colType {
	case ColInt:
		if n, ok := toInt64(val); ok {
			return strconv.FormatInt(n, 10)
		}
	case ColMoney:
		if d, ok := toDecimal(val); ok {
			return d.StringFixed(6)
		}
	case ColMultiplier:
		if d, ok := toDecimal(val); ok {
			return d.StringFixed(4)
		}
	}
	switch v := val.(type) {
	case []byte:
		return string(v)
	case decimal.Decimal:
		return v.String()
	default:
		return fmt.Sprintf("%v", val)
	}
}

// getExcelCellValue 按列类型返回供 excelize 写入的原生值（数值列返回数字，文本列返回字符串）。
func getExcelCellValue(row map[string]any, col Column) any {
	val, ok := row[col.Field]
	if !ok || val == nil {
		return ""
	}
	if col.Transform != nil {
		return col.Transform(val)
	}
	return toExcelTypedValue(val, col.Type)
}

// toExcelTypedValue 将单值按列类型转换为 excelize 原生类型。
func toExcelTypedValue(val any, colType ColumnType) any {
	if val == nil {
		return ""
	}
	switch colType {
	case ColInt:
		if n, ok := toInt64(val); ok {
			return n
		}
	case ColMoney:
		if d, ok := toDecimal(val); ok {
			f, _ := d.Round(6).Float64()
			return f
		}
	case ColMultiplier:
		if d, ok := toDecimal(val); ok {
			f, _ := d.Round(4).Float64()
			return f
		}
	}
	switch v := val.(type) {
	case []byte:
		return string(v)
	case decimal.Decimal:
		return v.String()
	default:
		return fmt.Sprintf("%v", val)
	}
}

func toInt64(val any) (int64, bool) {
	switch v := val.(type) {
	case int:
		return int64(v), true
	case int8:
		return int64(v), true
	case int16:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case uint:
		return int64(v), true
	case uint32:
		return int64(v), true
	case uint64:
		return int64(v), true
	case float64:
		return int64(v), true
	case float32:
		return int64(v), true
	case decimal.Decimal:
		return v.IntPart(), true
	case []byte:
		s := strings.TrimSpace(string(v))
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n, true
		}
	case string:
		s := strings.TrimSpace(v)
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n, true
		}
	}
	return 0, false
}

func toDecimal(val any) (decimal.Decimal, bool) {
	switch v := val.(type) {
	case decimal.Decimal:
		return v, true
	case *decimal.Decimal:
		if v == nil {
			return decimal.Zero, false
		}
		return *v, true
	case float64:
		return decimal.NewFromFloat(v), true
	case float32:
		return decimal.NewFromFloat32(v), true
	case int:
		return decimal.NewFromInt(int64(v)), true
	case int64:
		return decimal.NewFromInt(v), true
	case int32:
		return decimal.NewFromInt32(v), true
	case []byte:
		s := strings.TrimSpace(string(v))
		if d, err := decimal.NewFromString(s); err == nil {
			return d, true
		}
	case string:
		s := strings.TrimSpace(v)
		if d, err := decimal.NewFromString(s); err == nil {
			return d, true
		}
	}
	return decimal.Zero, false
}

// sanitizeCSVField 防御 CSV 公式注入（CWE-1236）。
// Excel/LibreOffice/Google Sheets 打开 CSV 时，会把以 = + - @ 及 TAB(0x09)/CR(0x0D) 开头的
// 单元格当作公式求值，用户可控字段（租户名/成员名/工单标题等）可借此注入 DDE/命令执行。
// 处理策略：对以危险字符开头且【整体不是合法数字】的值，前置单引号中和为纯文本；
// 合法数字（含负号/正号/科学计数法）保持原样，避免破坏数值列的可计算性。
// 仅用于 CSV 写入；XLSX 经 excelize 以字符串类型单元格存储，Excel 不会将其当公式求值，无需处理。
func sanitizeCSVField(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		if _, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			return s // 纯数字，Excel 不会当公式，安全
		}
		return "'" + s
	}
	return s
}
