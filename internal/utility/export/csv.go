package export

import (
	"encoding/csv"
	"io"
	"strconv"

	"github.com/gogf/gf/v2/net/ghttp"
)

// CSVStreamWriter 流式 CSV 写入器，供分片打包（ZIP）或直接 HTTP 响应共用。
// 统一写入 UTF-8 BOM、CRLF 换行及 CSV 公式注入防御。
type CSVStreamWriter struct {
	columns  []Column
	writer   *csv.Writer
	record   []string
	rowCount int
}

// NewCSVStreamWriter 初始化流式 CSV 写入器并立即写出 UTF-8 BOM 与表头行。
func NewCSVStreamWriter(w io.Writer, columns []Column) (*CSVStreamWriter, error) {
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return nil, err
	}
	writer := csv.NewWriter(w)
	writer.UseCRLF = true

	headers := make([]string, len(columns))
	for i, col := range columns {
		headers[i] = col.Header
	}
	if err := writer.Write(headers); err != nil {
		return nil, err
	}
	return &CSVStreamWriter{
		columns: columns,
		writer:  writer,
		record:  make([]string, len(columns)),
	}, nil
}

// WriteRow 写入单行数据（含公式注入防御），每 500 行自动 Flush 保持低内存占用。
func (sw *CSVStreamWriter) WriteRow(row map[string]any) error {
	for i, col := range sw.columns {
		sw.record[i] = sanitizeCSVField(GetCellValue(row, col))
	}
	if err := sw.writer.Write(sw.record); err != nil {
		return err
	}
	sw.rowCount++
	if sw.rowCount%500 == 0 {
		sw.writer.Flush()
		if err := sw.writer.Error(); err != nil {
			return err
		}
	}
	return nil
}

// Flush 刷新底层缓冲区并返回累计写入错误。
func (sw *CSVStreamWriter) Flush() error {
	sw.writer.Flush()
	return sw.writer.Error()
}

// WriteCSV 将数据流式写入任意 io.Writer（包含 UTF-8 BOM 与 CSV 公式注入防护）。
func WriteCSV(w io.Writer, config Config, queryFn func(yield func(map[string]any) bool)) error {
	sw, err := NewCSVStreamWriter(w, config.Columns)
	if err != nil {
		return err
	}
	queryFn(func(row map[string]any) bool {
		if err := sw.WriteRow(row); err != nil {
			return false
		}
		return true
	})
	return sw.Flush()
}

// StreamCSV writes a CSV file as a streaming HTTP response.
// queryFn receives a yield callback; call yield(row) for each data row.
// Data is fetched and written in batches to avoid loading everything into memory.
func StreamCSV(r *ghttp.Request, config Config, queryFn func(yield func(map[string]any) bool)) error {
	filename := config.Filename
	if filename == "" {
		filename = defaultFilename("export")
	}
	setDownloadHeaders(r, filename, "csv")

	return WriteCSV(r.Response.RawWriter(), config, queryFn)
}

// WriteCSVAll writes a CSV file from a complete data slice.
// For large datasets, prefer StreamCSV.
func WriteCSVAll(r *ghttp.Request, config Config, data []map[string]any) error {
	return StreamCSV(r, config, func(yield func(map[string]any) bool) {
		for _, row := range data {
			if !yield(row) {
				break
			}
		}
	})
}

// parseCSVInt safely parses an int from a CSV cell value.
func parseCSVInt(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
