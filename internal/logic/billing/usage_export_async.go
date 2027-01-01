package billing

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"

	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/i18n"
	"github.com/qianfree/team-api/internal/logic/common"
	do "github.com/qianfree/team-api/internal/model/do"
	"github.com/qianfree/team-api/internal/model/entity"
	"github.com/qianfree/team-api/internal/utility/export"
)

const (
	// HandlerUsageLogExport 用量日志异步导出任务 handler 标识
	HandlerUsageLogExport = "usage_log_export"

	usageExportProgressInterval = 20000
	maxConcurrentExportsPerUnit = 2
)

var (
	usageExportTriggerMu sync.RWMutex
	usageExportTriggerFn func(taskID int64)
)

// RegisterUsageExportTrigger 由 task 包在 init() 中注册，用于在任务入库后立即触发后台执行，
// 避免 admin/tenant 直接 import task 包产生循环依赖。
func RegisterUsageExportTrigger(fn func(taskID int64)) {
	usageExportTriggerMu.Lock()
	defer usageExportTriggerMu.Unlock()
	usageExportTriggerFn = fn
}

func triggerUsageExportTask(taskID int64) {
	usageExportTriggerMu.RLock()
	fn := usageExportTriggerFn
	usageExportTriggerMu.RUnlock()
	if fn != nil {
		fn(taskID)
	}
}

// UsageLogExportPayload 异步用量日志导出任务载荷（持久化于 tsk_tasks.payload JSONB）。
type UsageLogExportPayload struct {
	Source      string `json:"source"`         // "tenant" | "admin"
	Scope       string `json:"scope"`          // "tenant" | "admin" | "customer"
	Format      string `json:"format"`         // "xlsx" | "csv"（空值兼容历史默认 "csv"）
	Lang        string `json:"lang,omitempty"` // 提交时语言（i18n.FromCtx 快照）；空值=中文（兼容旧任务）
	TenantID    int64  `json:"tenant_id"`      // 租户端必填（强制隔离键）；管理端为可选租户筛选
	OwnerUserID int64  `json:"owner_user_id"`  // 发起人 ID（租户 member 隔离 & 审计）
	OwnerRole   string `json:"owner_role"`     // 发起人角色

	// 通用筛选条件
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date,omitempty"`
	Model       string `json:"model,omitempty"`
	Status      string `json:"status,omitempty"`
	RequestType int    `json:"request_type,omitempty"`

	// 租户端筛选条件
	Username string `json:"username,omitempty"`

	// 管理端专属筛选条件
	FilterID          int64  `json:"filter_id,omitempty"`
	FilterUserID      int64  `json:"filter_user_id,omitempty"`
	FilterAPIKeyID    int64  `json:"filter_api_key_id,omitempty"`
	FilterChannelID   int64  `json:"filter_channel_id,omitempty"`
	UpstreamRequestID string `json:"upstream_request_id,omitempty"`
}

// UsageLogExportResult 异步导出任务运行进度与最终结果（持久化于 tsk_tasks.result JSONB）。
type UsageLogExportResult struct {
	Stage           string `json:"stage"`                       // queued / exporting / uploading / completed
	Format          string `json:"format,omitempty"`            // xlsx / csv
	ExportedRows    int64  `json:"exported_rows"`               // 已导出记录数
	PartCount       int    `json:"part_count"`                  // 分片文件数量
	Truncated       bool   `json:"truncated,omitempty"`         // 是否达到 5000 万行上限被截断
	Currency        string `json:"currency,omitempty"`          // 本位币
	TotalActualCost string `json:"total_actual_cost,omitempty"` // 实扣费用合计（6 位小数）
	FileID          int64  `json:"file_id,omitempty"`           // fil_files.id
	Filename        string `json:"filename,omitempty"`          // 下载文件名 (.zip)
	FileSize        int64  `json:"file_size,omitempty"`         // 压缩包大小（字节）
	StoragePath     string `json:"storage_path,omitempty"`      // 对象存储路径（exports/usage/...）
	StorageProvider string `json:"storage_provider,omitempty"`  // s3 / oss / cos / local
}

// UsageExportTaskItem 对外返回的异步导出任务视图。
type UsageExportTaskItem struct {
	ID              int64       `json:"id"`
	Name            string      `json:"name"`
	Status          string      `json:"status"`
	Scope           string      `json:"scope"`
	Format          string      `json:"format"`
	StartDate       string      `json:"start_date"`
	EndDate         string      `json:"end_date"`
	Stage           string      `json:"stage"`
	ExportedRows    int64       `json:"exported_rows"`
	PartCount       int         `json:"part_count"`
	Truncated       bool        `json:"truncated"`
	Currency        string      `json:"currency"`
	TotalActualCost string      `json:"total_actual_cost"`
	Filename        string      `json:"filename"`
	FileSize        int64       `json:"file_size"`
	ErrorMessage    string      `json:"error_message"`
	StartedAt       *gtime.Time `json:"started_at"`
	FinishedAt      *gtime.Time `json:"finished_at"`
	CreatedAt       *gtime.Time `json:"created_at"`
}

// UsageExportZipOptions 流式分片 ZIP 写入参数。
type UsageExportZipOptions struct {
	Scope        UsageExportScope
	Format       string    // "xlsx" 或 "csv"（默认 "csv"）
	Lang         i18n.Lang // 列头/汇总标签/ZIP 内文件名的输出语言（零值=中文）
	Currency     string
	Columns      []export.Column
	Meta         []export.SummaryKV
	MaxRows      int64
	RowsPerPart  int64
	ProgressStep int64
}

// UsageExportZipStats 流式 ZIP 导出统计产出。
type UsageExportZipStats struct {
	ExportedRows    int64
	PartCount       int
	Truncated       bool
	TotalActualCost string
}

var errStopUsageExportIter = errors.New("stop usage export iteration")

// WriteUsageExportZip 将海量用量日志流式分片写入 ZIP 压缩包：
//   - Format=csv：每满 RowsPerPart（默认 50 万行）自动切分 usage_part_001.csv ...
//   - Format=xlsx：每满 RowsPerPart（默认 20 万行）自动切分 usage_part_001.xlsx ...（单分片流式写完立即释放资源）
//   - 边写边用 decimal.Decimal 精确累加对账汇总，末尾追加 00_对账汇总.xlsx（按语言命名）
//   - 全程常驻内存仅数十 MB，可稳定支撑 5000 万条记录导出
func WriteUsageExportZip(
	w io.Writer,
	opts UsageExportZipOptions,
	rowSource func(yield func(UsageExportRow) error) error,
	onProgress func(exportedRows int64, partCount int) error,
) (*UsageExportZipStats, error) {
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format != "xlsx" {
		format = "csv"
	}
	if opts.MaxRows <= 0 {
		opts.MaxRows = UsageExportAsyncMaxRows
	}
	if opts.RowsPerPart <= 0 {
		if format == "xlsx" {
			opts.RowsPerPart = UsageExportAsyncExcelRowsPerPart
		} else {
			opts.RowsPerPart = UsageExportAsyncCSVRowsPerPart
		}
	}
	if opts.ProgressStep <= 0 {
		opts.ProgressStep = usageExportProgressInterval
	}
	if len(opts.Columns) == 0 {
		opts.Columns = UsageExportColumns(opts.Scope)
	}

	// 本函数无 ctx 入参（测试签名约束），按载荷语言构造导出语言的 ctx；
	// 空语言按中文处理，与历史导出逐字一致
	ctx := i18n.WithLang(context.Background(), i18n.Lang(opts.Lang))
	opts.Columns = export.LocalizeColumns(ctx, opts.Columns)

	zw := zip.NewWriter(w)
	acc := NewUsageExportSummaryAccumulator(opts.Scope, opts.Currency, opts.Meta)
	acc.Lang = i18n.FromCtx(ctx)

	var (
		totalRows   int64
		partRows    int64
		partIndex   int
		truncated   bool
		csvWriter   *export.CSVStreamWriter
		excelWriter *export.ExcelPartWriter
	)

	closeCurrentPart := func() error {
		if csvWriter != nil {
			err := csvWriter.Flush()
			csvWriter = nil
			return err
		}
		if excelWriter != nil {
			// .xlsx 内部已做 deflate 压缩，打包进 ZIP 用 Store 避免二次压缩浪费 CPU
			fh := &zip.FileHeader{
				Name:     fmt.Sprintf("usage_part_%03d.xlsx", partIndex),
				Method:   zip.Store,
				Modified: time.Now(),
			}
			entry, err := zw.CreateHeader(fh)
			if err != nil {
				_ = excelWriter.Close()
				excelWriter = nil
				return fmt.Errorf("create zip xlsx entry: %w", err)
			}
			err = excelWriter.WriteToAndClose(entry)
			excelWriter = nil
			return err
		}
		return nil
	}

	openPartFn := func() error {
		if err := closeCurrentPart(); err != nil {
			return err
		}
		partIndex++
		partRows = 0
		if format == "xlsx" {
			ew, err := export.NewExcelPartWriter(ctx, i18n.T(ctx, "用量明细"), opts.Columns, true, true)
			if err != nil {
				return err
			}
			excelWriter = ew
			return nil
		}
		fh := &zip.FileHeader{
			Name:     fmt.Sprintf("usage_part_%03d.csv", partIndex),
			Method:   zip.Deflate,
			Modified: time.Now(),
		}
		entry, err := zw.CreateHeader(fh)
		if err != nil {
			return fmt.Errorf("create zip csv entry: %w", err)
		}
		csvWriter, err = export.NewCSVStreamWriter(entry, opts.Columns)
		return err
	}

	cleanupOnError := func() {
		if excelWriter != nil {
			_ = excelWriter.Close()
			excelWriter = nil
		}
		_ = zw.Close()
	}

	err := rowSource(func(row UsageExportRow) error {
		if totalRows >= opts.MaxRows {
			truncated = true
			return errStopUsageExportIter
		}
		if (csvWriter == nil && excelWriter == nil) || partRows >= opts.RowsPerPart {
			if err := openPartFn(); err != nil {
				return err
			}
		}
		// 行内枚举标签（请求类型/状态/计费模式）按任务语言输出，其余数据原样
		row.Lang = i18n.FromCtx(ctx)
		rowMap := row.ToMap(opts.Scope)
		if format == "xlsx" {
			if err := excelWriter.WriteRow(rowMap); err != nil {
				return err
			}
		} else {
			if err := csvWriter.WriteRow(rowMap); err != nil {
				return err
			}
		}
		acc.Add(row)
		totalRows++
		partRows++

		if onProgress != nil && totalRows%opts.ProgressStep == 0 {
			if err := onProgress(totalRows, partIndex); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, errStopUsageExportIter) {
		cleanupOnError()
		return nil, err
	}

	// 空结果集仍写出带表头的首分片，保证 ZIP 可读
	if csvWriter == nil && excelWriter == nil {
		if err := openPartFn(); err != nil {
			cleanupOnError()
			return nil, err
		}
	}
	if err := closeCurrentPart(); err != nil {
		cleanupOnError()
		return nil, err
	}

	if truncated {
		acc.Meta = append(acc.Meta, export.SummaryKV{
			Label: i18n.T(ctx, "截断提示"),
			Value: fmt.Sprintf(i18n.T(ctx, "已达到单次异步导出上限 %d 行，请缩小时间范围分批导出剩余数据"), opts.MaxRows),
			Type:  export.ColString,
		})
	}
	formatLabel := "CSV"
	if format == "xlsx" {
		formatLabel = "Excel (.xlsx)"
	}
	acc.Meta = append(acc.Meta,
		export.SummaryKV{Label: i18n.T(ctx, "明细格式"), Value: formatLabel, Type: export.ColString},
		export.SummaryKV{Label: i18n.T(ctx, "分片文件数"), Value: int64(partIndex), Type: export.ColInt},
	)

	// 写入独立汇总表 00_对账汇总.xlsx（纯汇总表，体积仅数 KB；ZIP 内文件名按语言翻译）
	summarySheet := export.LocalizeSummarySheet(ctx, acc.BuildSummarySheet())
	summaryBuf, err := export.BuildSummaryOnlyExcelBuffer(ctx, summarySheet)
	if err != nil {
		_ = zw.Close()
		return nil, err
	}
	summaryHeader := &zip.FileHeader{
		Name:     i18n.T(ctx, "00_对账汇总.xlsx"),
		Method:   zip.Store,
		Modified: time.Now(),
	}
	summaryEntry, err := zw.CreateHeader(summaryHeader)
	if err != nil {
		_ = zw.Close()
		return nil, fmt.Errorf("create zip summary entry: %w", err)
	}
	if _, err := summaryEntry.Write(summaryBuf.Bytes()); err != nil {
		_ = zw.Close()
		return nil, fmt.Errorf("write zip summary entry: %w", err)
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close zip writer: %w", err)
	}

	return &UsageExportZipStats{
		ExportedRows:    totalRows,
		PartCount:       partIndex,
		Truncated:       truncated,
		TotalActualCost: acc.ActualCost.StringFixed(6),
	}, nil
}

// BuildAsyncUsageExportQuery 构建异步导出 SQL（与同步导出共用同一白名单与租户隔离口径）。
func BuildAsyncUsageExportQuery(p UsageLogExportPayload, scope UsageExportScope) (selectFields, fromClause, whereClause string, args []any) {
	var conditions []string

	if p.Source == "tenant" {
		selectFields = UsageExportTenantSelectFields
		fromClause = "bil_usage_logs u LEFT JOIN tnt_users t ON u.user_id = t.id AND u.tenant_id = t.tenant_id LEFT JOIN tnt_projects p ON u.project_id = p.id LEFT JOIN api_keys ak ON u.api_key_id = ak.id"
		conditions = append(conditions, "u.tenant_id = ?")
		args = append(args, p.TenantID)

		if p.OwnerRole == "member" {
			conditions = append(conditions, "u.user_id = ?")
			args = append(args, p.OwnerUserID)
		} else if p.Username != "" {
			conditions = append(conditions, "EXISTS (SELECT 1 FROM tnt_users ut WHERE ut.id = u.user_id AND ut.tenant_id = u.tenant_id AND ut.username ILIKE ?)")
			args = append(args, common.IlikePattern(p.Username))
		}
	} else {
		fromClause = "bil_usage_logs u LEFT JOIN tnt_users t ON u.user_id = t.id AND u.tenant_id = t.tenant_id LEFT JOIN tnt_projects p ON u.project_id = p.id LEFT JOIN tnt_tenants tn ON u.tenant_id = tn.id LEFT JOIN api_keys ak ON u.api_key_id = ak.id"
		if scope == UsageExportScopeAdmin {
			selectFields = UsageExportAdminSelectFields
		} else {
			selectFields = UsageExportTenantSelectFields
		}
		if p.FilterID > 0 {
			conditions = append(conditions, "u.id = ?")
			args = append(args, p.FilterID)
		}
		if p.TenantID > 0 {
			conditions = append(conditions, "u.tenant_id = ?")
			args = append(args, p.TenantID)
		}
		if p.FilterUserID > 0 {
			conditions = append(conditions, "u.user_id = ?")
			args = append(args, p.FilterUserID)
		}
		if p.FilterAPIKeyID > 0 {
			conditions = append(conditions, "u.api_key_id = ?")
			args = append(args, p.FilterAPIKeyID)
		}
		if p.FilterChannelID > 0 {
			conditions = append(conditions, "u.channel_id = ?")
			args = append(args, p.FilterChannelID)
		}
		if p.UpstreamRequestID != "" {
			conditions = append(conditions, "u.upstream_request_id = ?")
			args = append(args, p.UpstreamRequestID)
		}
	}

	if p.Model != "" {
		conditions = append(conditions, "u.model_name = ?")
		args = append(args, p.Model)
	}
	if p.Status != "" {
		conditions = append(conditions, "u.status = ?")
		args = append(args, p.Status)
	}
	if p.RequestType > 0 {
		conditions = append(conditions, "u.request_type = ?")
		args = append(args, p.RequestType)
	}
	if p.StartDate != "" {
		conditions = append(conditions, "u.created_at >= ?")
		args = append(args, common.StartOfRange(p.StartDate))
	}
	if p.EndDate != "" {
		conditions = append(conditions, "u.created_at <= ?")
		args = append(args, common.EndOfRange(p.EndDate))
	}

	return selectFields, fromClause, strings.Join(conditions, " AND "), args
}

// BuildAsyncUsageExportMeta 构建汇总页顶部元信息（同步管理端与异步任务共用）。
// 标签由导出引擎的汇总页本地化统一翻译；此处按 ctx 语言翻译取值侧的固定词
// （导出视角/至今/枚举标签），用户输入的筛选值原样保留。
func BuildAsyncUsageExportMeta(ctx context.Context, p UsageLogExportPayload, scope UsageExportScope) []export.SummaryKV {
	endDisplay := p.EndDate
	if endDisplay == "" {
		endDisplay = i18n.T(ctx, "至今")
	}
	meta := make([]export.SummaryKV, 0, 6)
	if p.Source == "admin" {
		scopeLabel := i18n.T(ctx, "运营全量版")
		if scope == UsageExportScopeCustomer {
			scopeLabel = i18n.T(ctx, "客户对账版（已脱敏）")
		}
		meta = append(meta, export.SummaryKV{Label: "导出视角", Value: scopeLabel, Type: export.ColString})
	}
	meta = append(meta, export.SummaryKV{
		Label: "时间范围",
		Value: fmt.Sprintf("%s ~ %s", p.StartDate, endDisplay),
		Type:  export.ColString,
	})
	if p.Source == "admin" && p.TenantID > 0 {
		meta = append(meta, export.SummaryKV{Label: "租户ID筛选", Value: fmt.Sprintf("%d", p.TenantID), Type: export.ColString})
	}
	if p.Source == "tenant" && p.Username != "" && p.OwnerRole != "member" {
		meta = append(meta, export.SummaryKV{Label: "用户名筛选", Value: p.Username, Type: export.ColString})
	}
	if p.Model != "" {
		meta = append(meta, export.SummaryKV{Label: "模型筛选", Value: p.Model, Type: export.ColString})
	}
	if p.Status != "" {
		meta = append(meta, export.SummaryKV{Label: "状态筛选", Value: FormatUsageStatusLabel(i18n.FromCtx(ctx), p.Status), Type: export.ColString})
	}
	if p.RequestType > 0 {
		meta = append(meta, export.SummaryKV{Label: "请求类型筛选", Value: FormatRequestTypeLabel(i18n.FromCtx(ctx), p.RequestType), Type: export.ColString})
	}
	return meta
}

// SubmitUsageLogExportTask 校验时间窗与并发上限、写入 tsk_tasks 并异步触发后台执行。
func SubmitUsageLogExportTask(ctx context.Context, p UsageLogExportPayload) (int64, error) {
	if err := common.ValidateDateTimeParam(p.StartDate, "开始时间"); err != nil {
		return 0, err
	}
	if err := common.ValidateDateTimeParam(p.EndDate, "结束时间"); err != nil {
		return 0, err
	}
	if err := common.ValidateExportTimeWindow(p.StartDate, p.EndDate, UsageExportAsyncMaxWindowDays); err != nil {
		return 0, err
	}

	p.Format = NormalizeUsageExportFormat(p.Format)
	// 快照提交时的语言：任务由后台协程执行，ctx 语言不会自然延续，靠载荷恢复
	p.Lang = string(i18n.FromCtx(ctx))

	// 并发限额的 Count→Insert 必须串行化：TOCTOU 窗口内并发请求会同时通过
	// Count 检查并各自插入，突破每单元 2 个的排队上限（并放大后台排队面）。
	// 用事务 + pg_advisory_xact_lock 以 source(+tenant) 为键加锁，事务结束自动释放；
	// 锁粒度按限额单元划分，不同租户的提交互不阻塞。
	lockKey := "usage_export:" + p.Source
	if p.Source == "tenant" {
		lockKey += ":" + strconv.FormatInt(p.TenantID, 10)
		p.Scope = string(UsageExportScopeTenant)
	} else {
		p.Scope = string(NormalizeUsageExportScope(p.Scope))
	}

	var taskID int64
	err := dao.TskTasks.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", lockKey); err != nil {
			return gerror.Wrap(err, "acquire usage export limit lock")
		}
		q := dao.TskTasks.Ctx(ctx).
			Where("handler", HandlerUsageLogExport).
			WhereIn("status", []string{"pending", "running"}).
			Where("payload->>'source' = ?", p.Source)
		if p.Source == "tenant" {
			q = q.Where("(payload->>'tenant_id')::bigint = ?", p.TenantID)
		}
		activeCount, err := q.Count()
		if err != nil {
			return err
		}
		if activeCount >= maxConcurrentExportsPerUnit {
			return common.NewBadRequestErrorf("当前已有 %d 个用量导出任务正在排队或执行中，请等待完成后再提交", maxConcurrentExportsPerUnit)
		}

		endLabel := p.EndDate
		if endLabel == "" {
			endLabel = "至今"
		}
		taskName := fmt.Sprintf("用量日志异步导出 (%s ~ %s)", p.StartDate, endLabel)
		if p.Source == "tenant" {
			taskName = fmt.Sprintf("用量对账单异步导出 (%s ~ %s)", p.StartDate, endLabel)
		}

		payloadJSON, err := json.Marshal(p)
		if err != nil {
			return gerror.Wrapf(err, "marshal export payload")
		}

		res, err := dao.TskTasks.Ctx(ctx).Data(do.TskTasks{
			Name:       taskName,
			Handler:    HandlerUsageLogExport,
			Payload:    payloadJSON,
			Status:     "pending",
			MaxRetries: 0, // 千万级导出不自动重试，避免重复扫库；失败由用户确认后重新提交
		}).Insert()
		if err != nil {
			return err
		}
		taskID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return 0, err
	}

	triggerUsageExportTask(taskID)
	return taskID, nil
}

// ListUsageLogExportTasks 分页查询异步用量导出任务列表（强制按 source / tenant_id / member 隔离）。
func ListUsageLogExportTasks(ctx context.Context, source string, tenantID, userID int64, role string, page, pageSize int) ([]*UsageExportTaskItem, int, error) {
	page, pageSize = common.NormalizePagination(page, pageSize)

	m := dao.TskTasks.Ctx(ctx).
		Where("handler", HandlerUsageLogExport).
		Where("payload->>'source' = ?", source)
	if source == "tenant" {
		m = m.Where("(payload->>'tenant_id')::bigint = ?", tenantID)
		if role == "member" {
			m = m.Where("(payload->>'owner_user_id')::bigint = ?", userID)
		}
	}

	total, err := m.Count()
	if err != nil {
		return nil, 0, err
	}

	var tasks []*entity.TskTasks
	if err := m.OrderDesc("id").Page(page, pageSize).Scan(&tasks); err != nil {
		return nil, 0, err
	}

	items := make([]*UsageExportTaskItem, 0, len(tasks))
	for _, t := range tasks {
		items = append(items, taskEntityToExportItem(ctx, t))
	}
	return items, total, nil
}

// CancelUsageLogExportTask 取消指定异步导出任务（带归属校验）。
func CancelUsageLogExportTask(ctx context.Context, taskID int64, source string, tenantID, userID int64, role string) error {
	t, _, err := loadOwnedUsageExportTask(ctx, taskID, source, tenantID, userID, role)
	if err != nil {
		return err
	}
	if t.Status != "pending" && t.Status != "running" {
		return common.NewBadRequestError("仅排队中或执行中的导出任务可取消")
	}
	res, err := dao.TskTasks.Ctx(ctx).
		Where("id", taskID).
		WhereIn("status", []string{"pending", "running"}).
		Data(do.TskTasks{
			Status:     "cancelled",
			FinishedAt: gtime.Now(),
		}).Update()
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return common.NewBadRequestError("任务已结束，无法取消")
	}
	return nil
}

// UsageExportDownloadInfo 下载地址响应（对象存储直连预签名 URL 或本地流式下载路径）。
type UsageExportDownloadInfo struct {
	Direct      bool   `json:"direct"`
	DownloadURL string `json:"download_url"`
	Filename    string `json:"filename"`
	FileSize    int64  `json:"file_size"`
}

// DownloadUsageLogExportTask 处理导出结果下载：
//   - stream=false：对象存储返回短时效预签名 URL（direct=true），本地存储返回鉴权流式路径（direct=false）
//   - stream=true：直接通过 HTTP 响应流式输出 ZIP 文件（适配 local 存储）
func DownloadUsageLogExportTask(
	ctx context.Context,
	taskID int64,
	source string,
	tenantID, userID int64,
	role string,
	stream bool,
	localStreamPath string,
) (*UsageExportDownloadInfo, error) {
	t, _, err := loadOwnedUsageExportTask(ctx, taskID, source, tenantID, userID, role)
	if err != nil {
		return nil, err
	}
	if t.Status != "succeeded" {
		return nil, common.NewBadRequestError("导出任务尚未完成，暂不可下载")
	}

	var res UsageLogExportResult
	if t.Result != "" {
		_ = json.Unmarshal([]byte(t.Result), &res)
	}
	if res.FileID <= 0 || res.StoragePath == "" {
		return nil, common.NewNotFoundError("导出文件")
	}

	fileSvc, err := common.NewFileServiceFromConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("初始化文件存储失败: %w", err)
	}

	fileTenantID := int64(0)
	if source == "tenant" {
		fileTenantID = tenantID
	}

	var fileRec *common.FileRecord
	fq := dao.FilFiles.Ctx(ctx).Where("id", res.FileID)
	if fileTenantID > 0 {
		fq = fq.Where("tenant_id", fileTenantID)
	}
	if err := fq.Scan(&fileRec); err != nil {
		return nil, err
	}
	if fileRec == nil {
		return nil, common.NewNotFoundError("导出文件（可能已过期清理，请重新导出）")
	}

	filename := res.Filename
	if filename == "" {
		filename = fileRec.OriginalName
	}
	if filename == "" {
		filename = fmt.Sprintf("usage_export_%d.zip", taskID)
	}

	if !stream && fileSvc.ProviderName() != "local" {
		presignedURL, err := fileSvc.Provider().PresignedURL(ctx, fileRec.StoragePath, 15*time.Minute)
		if err != nil {
			return nil, fmt.Errorf("生成下载链接失败: %w", err)
		}
		return &UsageExportDownloadInfo{
			Direct:      true,
			DownloadURL: presignedURL,
			Filename:    filename,
			FileSize:    fileRec.Size,
		}, nil
	}

	if !stream {
		return &UsageExportDownloadInfo{
			Direct:      false,
			DownloadURL: localStreamPath,
			Filename:    filename,
			FileSize:    fileRec.Size,
		}, nil
	}

	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, gerror.New("请求上下文无效")
	}
	reader, err := fileSvc.Provider().Download(ctx, fileRec.StoragePath)
	if err != nil {
		return nil, fmt.Errorf("读取导出文件失败: %w", err)
	}
	defer reader.Close()

	writeZipStreamHeaders(r, filename, fileRec.Size)
	if _, err := io.Copy(r.Response.RawWriter(), reader); err != nil {
		g.Log().Warningf(ctx, "stream usage export task %d interrupted: %v", taskID, err)
	}
	return nil, nil
}

func writeZipStreamHeaders(r *ghttp.Request, filename string, size int64) {
	encoded := url.PathEscape(filename)
	r.Response.Header().Set("Content-Type", "application/zip")
	r.Response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, filename, encoded))
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	if size > 0 {
		r.Response.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
}

func loadOwnedUsageExportTask(ctx context.Context, taskID int64, source string, tenantID, userID int64, role string) (*entity.TskTasks, *UsageLogExportPayload, error) {
	var t *entity.TskTasks
	m := dao.TskTasks.Ctx(ctx).
		Where("id", taskID).
		Where("handler", HandlerUsageLogExport).
		Where("payload->>'source' = ?", source)
	if source == "tenant" {
		m = m.Where("(payload->>'tenant_id')::bigint = ?", tenantID)
		if role == "member" {
			m = m.Where("(payload->>'owner_user_id')::bigint = ?", userID)
		}
	}
	if err := m.Scan(&t); err != nil {
		return nil, nil, err
	}
	if t == nil {
		return nil, nil, common.NewNotFoundError("导出任务")
	}
	var p UsageLogExportPayload
	if t.Payload != "" {
		_ = json.Unmarshal([]byte(t.Payload), &p)
	}
	return t, &p, nil
}

// taskEntityToExportItem 任务实体 → 列表视图。
// ErrorMessage 混有系统写入的中文固定值（如执行超时）与执行错误原文：固定值按请求语言
// 翻译，原文匹配不到词典时原样回落；库中原文不动。
func taskEntityToExportItem(ctx context.Context, t *entity.TskTasks) *UsageExportTaskItem {
	var p UsageLogExportPayload
	if t.Payload != "" {
		_ = json.Unmarshal([]byte(t.Payload), &p)
	}
	var res UsageLogExportResult
	if t.Result != "" {
		_ = json.Unmarshal([]byte(t.Result), &res)
	}
	stage := res.Stage
	if stage == "" {
		switch t.Status {
		case "pending":
			stage = "queued"
		case "running":
			stage = "exporting"
		case "succeeded":
			stage = "completed"
		default:
			stage = t.Status
		}
	}
	format := p.Format
	if format == "" {
		format = res.Format
	}
	if format == "" {
		format = "csv"
	}
	return &UsageExportTaskItem{
		ID:              t.Id,
		Name:            t.Name,
		Status:          t.Status,
		Scope:           p.Scope,
		Format:          format,
		StartDate:       p.StartDate,
		EndDate:         p.EndDate,
		Stage:           stage,
		ExportedRows:    res.ExportedRows,
		PartCount:       res.PartCount,
		Truncated:       res.Truncated,
		Currency:        res.Currency,
		TotalActualCost: res.TotalActualCost,
		Filename:        res.Filename,
		FileSize:        res.FileSize,
		ErrorMessage:    i18n.T(ctx, t.ErrorMessage),
		StartedAt:       t.StartedAt,
		FinishedAt:      t.FinishedAt,
		CreatedAt:       t.CreatedAt,
	}
}
