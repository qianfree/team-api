package task

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/gtime"

	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/i18n"
	"github.com/qianfree/team-api/internal/logic/billing"
	"github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/model/do"
)

const (
	usageExportBatchSize        = 2000
	usageExportProgressInterval = 20000
	// usageExportQueueHeartbeat 排队等待导出槽位时的心跳间隔。
	// MarkStuckTasksFailed 按 30 分钟无心跳回收 running 任务，排队等待远短于该阈值也会定期续命。
	usageExportQueueHeartbeat = time.Minute
)

// usageExportSem 限制进程内同时执行的千万级导出任务数量，保护主库连接池与磁盘 IO。
var usageExportSem = make(chan struct{}, 2)

var errUsageExportCancelled = errors.New("导出任务已取消")

// errUsageExportReclaimed 任务排队期间被 MarkStuckTasksFailed 按「无心跳」回收为 failed：
// 继续执行的结果会因 status=running 守卫被静默丢弃（白跑数小时并留下孤儿文件），必须立即退出。
var errUsageExportReclaimed = errors.New("导出任务已停止（排队期间被系统回收）")

func init() {
	RegisterHandler(billing.HandlerUsageLogExport, handleUsageLogExport)
	billing.RegisterUsageExportTrigger(func(taskID int64) {
		go func(id int64) {
			if err := ExecuteTask(gctx.New(), id); err != nil {
				g.Log().Warningf(gctx.New(), "async usage export task %d finished with error: %v", id, err)
			}
		}(taskID)
	})
}

// handleUsageLogExport 执行 5000 万级用量日志异步导出任务。
func handleUsageLogExport(ctx context.Context, rawPayload json.RawMessage) (any, error) {
	var p billing.UsageLogExportPayload
	if err := json.Unmarshal(rawPayload, &p); err != nil {
		return nil, fmt.Errorf("解析导出任务参数失败: %w", err)
	}
	// 恢复提交任务时的语言（列头/汇总标签/文件名按该语言输出）；
	// 旧任务载荷无 lang 字段 → 不注入，i18n.FromCtx 兜底中文，与历史导出逐字一致
	if p.Lang != "" {
		ctx = i18n.WithLang(ctx, i18n.Lang(p.Lang))
	}
	taskID := TaskIDFromContext(ctx)

	// 全局仅 2 个导出槽位：任务 claim 为 running 后可能在信号量上排队数十分钟。
	// 排队期间必须周期性刷新心跳并校验状态——否则会被 MarkStuckTasksFailed 按
	// 「30 分钟无心跳」回收为 failed，之后继续跑完的导出结果又会因 status=running
	// 守卫被静默丢弃（白跑数小时并留下孤儿文件）。
	semHeartbeat := time.NewTicker(usageExportQueueHeartbeat)
	defer semHeartbeat.Stop()
acquire:
	for {
		select {
		case usageExportSem <- struct{}{}:
			break acquire
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-semHeartbeat.C:
			if _, err := dao.TskTasks.Ctx(ctx).
				Where("id", taskID).
				Where("status", StatusRunning).
				Data(do.TskTasks{UpdatedAt: gtime.Now()}).
				Update(); err != nil {
				// 心跳失败不中断排队（DB 抖动不应误杀任务），由下一轮补刷
				g.Log().Warningf(ctx, "refresh usage export task %d heartbeat: %v", taskID, err)
			}
			if IsTaskCancelled(ctx, taskID) {
				return nil, errUsageExportCancelled
			}
			if !IsTaskActive(ctx, taskID) {
				return nil, errUsageExportReclaimed
			}
		}
	}
	defer func() { <-usageExportSem }()

	if IsTaskCancelled(ctx, taskID) {
		return nil, errUsageExportCancelled
	}
	if !IsTaskActive(ctx, taskID) {
		return nil, errUsageExportReclaimed
	}

	// 纵深防御：租户端任务无论载荷如何，一律强制使用最严格的租户白名单视角
	scope := billing.UsageExportScopeTenant
	if p.Source == "admin" {
		scope = billing.NormalizeUsageExportScope(p.Scope)
	}

	format := billing.NormalizeUsageExportFormat(p.Format)
	currency := billing.Currency(ctx)
	columns := billing.UsageExportColumns(scope)
	selectFields, fromClause, whereClause, filterArgs := billing.BuildAsyncUsageExportQuery(p, scope)
	meta := billing.BuildAsyncUsageExportMeta(ctx, p, scope)

	_ = UpdateTaskProgress(ctx, taskID, billing.UsageLogExportResult{
		Stage:    "exporting",
		Format:   format,
		Currency: currency,
	})

	// 流式落盘到临时 ZIP 文件，任务结束（含失败/取消）务必清理临时文件
	tmpFile, err := os.CreateTemp("", fmt.Sprintf("usage_export_%d_*.zip", taskID))
	if err != nil {
		return nil, fmt.Errorf("创建导出临时文件失败: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	bw := bufio.NewWriterSize(tmpFile, 1<<20)

	stats, err := billing.WriteUsageExportZip(bw, billing.UsageExportZipOptions{
		Scope:        scope,
		Format:       format,
		Lang:         i18n.FromCtx(ctx),
		Currency:     currency,
		Columns:      columns,
		Meta:         meta,
		MaxRows:      billing.UsageExportAsyncMaxRows,
		ProgressStep: usageExportProgressInterval,
	}, func(yield func(billing.UsageExportRow) error) error {
		var cursorID int64
		for {
			if IsTaskCancelled(ctx, taskID) {
				return errUsageExportCancelled
			}
			if !IsTaskActive(ctx, taskID) {
				return errUsageExportReclaimed
			}

			sql := "SELECT " + selectFields + " FROM " + fromClause
			batchArgs := append([]any{}, filterArgs...)
			if whereClause != "" {
				sql += " WHERE " + whereClause
				if cursorID > 0 {
					sql += " AND u.id < ?"
					batchArgs = append(batchArgs, cursorID)
				}
			} else if cursorID > 0 {
				sql += " WHERE u.id < ?"
				batchArgs = append(batchArgs, cursorID)
			}
			sql += " ORDER BY u.id DESC LIMIT ?"
			batchArgs = append(batchArgs, usageExportBatchSize)

			rows, err := g.DB().Ctx(ctx).Query(ctx, sql, batchArgs...)
			if err != nil {
				return fmt.Errorf("查询用量日志批次失败 (cursor=%d): %w", cursorID, err)
			}
			for _, rec := range rows {
				parsed := billing.ParseUsageExportRecord(rec, currency, scope)
				if err := yield(parsed); err != nil {
					return err
				}
				cursorID = parsed.ID
			}
			if len(rows) < usageExportBatchSize {
				break
			}
		}
		return nil
	}, func(exportedRows int64, partCount int) error {
		if IsTaskCancelled(ctx, taskID) {
			return errUsageExportCancelled
		}
		if !IsTaskActive(ctx, taskID) {
			return errUsageExportReclaimed
		}
		_ = UpdateTaskProgress(ctx, taskID, billing.UsageLogExportResult{
			Stage:        "exporting",
			Format:       format,
			ExportedRows: exportedRows,
			PartCount:    partCount,
			Currency:     currency,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := bw.Flush(); err != nil {
		return nil, fmt.Errorf("刷新压缩包缓冲失败: %w", err)
	}

	if IsTaskCancelled(ctx, taskID) {
		return nil, errUsageExportCancelled
	}
	if !IsTaskActive(ctx, taskID) {
		return nil, errUsageExportReclaimed
	}

	_ = UpdateTaskProgress(ctx, taskID, billing.UsageLogExportResult{
		Stage:           "uploading",
		Format:          format,
		ExportedRows:    stats.ExportedRows,
		PartCount:       stats.PartCount,
		Truncated:       stats.Truncated,
		Currency:        currency,
		TotalActualCost: stats.TotalActualCost,
	})

	statInfo, err := tmpFile.Stat()
	if err != nil {
		return nil, fmt.Errorf("读取导出文件信息失败: %w", err)
	}
	if _, err := tmpFile.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("重置导出文件指针失败: %w", err)
	}

	fileSvc, err := common.NewFileServiceFromConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("初始化文件存储失败: %w", err)
	}

	ts := time.Now().Format("20060102_150405")
	// 压缩包文件名前缀按任务语言翻译（中文请求逐字一致）
	filenamePrefix := i18n.T(ctx, "用量对账单")
	if scope == billing.UsageExportScopeAdmin {
		filenamePrefix = i18n.T(ctx, "用量日志")
	}
	downloadFilename := fmt.Sprintf("%s_%s.zip", filenamePrefix, ts)
	// storage_path 必须保留 "exports/" 前缀，自动纳入 export_file_cleanup 定时过期清理
	storageKey := fmt.Sprintf("exports/usage/%s_%d_%d_%s.zip", p.Source, p.TenantID, taskID, ts)

	fileTenantID := p.TenantID
	if p.Source == "admin" {
		fileTenantID = 0
	}

	fileRec, err := fileSvc.UploadWithKey(ctx, &common.FileUpload{
		Reader:      tmpFile,
		Filename:    downloadFilename,
		ContentType: "application/zip",
		Size:        statInfo.Size(),
		TenantID:    fileTenantID,
		UserID:      p.OwnerUserID,
	}, storageKey)
	if err != nil {
		return nil, fmt.Errorf("上传导出文件到存储失败: %w", err)
	}

	g.Log().Infof(ctx, "async usage export task %d completed: source=%s scope=%s rows=%d parts=%d size=%d provider=%s",
		taskID, p.Source, scope, stats.ExportedRows, stats.PartCount, statInfo.Size(), fileSvc.ProviderName())

	return billing.UsageLogExportResult{
		Stage:           "completed",
		Format:          format,
		ExportedRows:    stats.ExportedRows,
		PartCount:       stats.PartCount,
		Truncated:       stats.Truncated,
		Currency:        currency,
		TotalActualCost: stats.TotalActualCost,
		FileID:          fileRec.ID,
		Filename:        downloadFilename,
		FileSize:        statInfo.Size(),
		StoragePath:     storageKey,
		StorageProvider: fileSvc.ProviderName(),
	}, nil
}
