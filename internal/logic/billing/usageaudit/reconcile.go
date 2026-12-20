package usageaudit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/glog"

	lcommon "github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/relay/common"
)

// 差异分类（对账结果聚合键）
const (
	DiffSnapshotMissing    = "snapshot_missing"     // 快照缺失/全零/方言未知：无法比对
	DiffEstimatedSkip      = "estimated_skip"       // 估算成分（流中断补全等）：跳过精确比对
	DiffCacheReadMissing   = "cache_read_missing"   // 快照有缓存读、标量列为 0（归一丢失——重点抓的 bug）
	DiffCacheWriteMissing  = "cache_write_missing"  // 快照有缓存写、标量列为 0
	DiffInputMismatch      = "input_mismatch"       // 总输入（base+read+write）与 input_tokens 不符
	DiffOutputMismatch     = "output_mismatch"      // 输出与 output_tokens 不符
	DiffBaseMismatch       = "base_mismatch"        // 裸输入（扣缓存后）不符——口径换算差异
)

// ReconcileResult 单日对账结果
type ReconcileResult struct {
	Date        string         `json:"date"`
	Scanned     int64          `json:"scanned"`
	DiffCounts  map[string]int `json:"diff_counts"`
	SampleDiffs []string       `json:"sample_diffs,omitempty"`
}

// sampleLimit 差异样本上限（日志排查用，避免刷屏）
const sampleLimit = 20

// batchSize 分批扫描行数（bil_usage_logs 大表，避免单次全量加载）
const batchSize = 500

// RunUsageReconcile 用量对账入口（cron 调用，夜间跑前一天）：
// 扫描前一天 success 且带 usage_detail 的用量记录，从方言快照独立解码计费桶，
// 与归一层落库的标量列比对。差异按类计数进 Redis（7 天过期）+ 日志告警。
// 灰度开关 usage_reconcile_enabled（默认关闭）；usage_reconcile_channel_types
// 可限定渠道类型（逗号分隔，如 "3,42"，空 = 全部渠道）。
func RunUsageReconcile(ctx context.Context) (*ReconcileResult, error) {
	if !lcommon.Config().GetBool(ctx, "usage_reconcile_enabled") {
		return &ReconcileResult{}, nil // 开关关闭，静默跳过
	}

	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	today := time.Now().Format("2006-01-02")
	result := &ReconcileResult{
		Date:       yesterday,
		DiffCounts: make(map[string]int),
	}

	channelFilter := lcommon.Config().GetString(ctx, "usage_reconcile_channel_types")

	lastID := int64(0)
	for {
		rows, err := queryReconcileBatch(ctx, yesterday, today, channelFilter, lastID)
		if err != nil {
			return result, err
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			lastID = row.ID
			result.Scanned++
			category, detail := reconcileRow(row)
			if category == "" {
				continue
			}
			result.DiffCounts[category]++
			if len(result.SampleDiffs) < sampleLimit {
				result.SampleDiffs = append(result.SampleDiffs, detail)
			}
		}
		if len(rows) < batchSize {
			break
		}
	}

	persistResult(ctx, result)
	logResult(ctx, result)
	return result, nil
}

// reconcileRow 单行比对：返回差异分类（空 = 一致）与可读明细
func reconcileRow(row reconcileRowData) (string, string) {
	var doc common.UsageDetailDoc
	if err := json.Unmarshal(row.UsageDetail, &doc); err != nil {
		return DiffSnapshotMissing, fmt.Sprintf("id=%d usage_detail 解析失败: %v", row.ID, err)
	}
	if doc.Estimated {
		return DiffEstimatedSkip, fmt.Sprintf("id=%d estimated=true", row.ID)
	}

	var snap common.DialectSnapshot
	if err := json.Unmarshal(doc.Snapshot, &snap); err != nil {
		return DiffSnapshotMissing, fmt.Sprintf("id=%d snapshot 解析失败: %v", row.ID, err)
	}
	canon, ok := Decode(&snap)
	if !ok {
		return DiffSnapshotMissing, fmt.Sprintf("id=%d semantic=%s source=%s 快照缺失/全零",
			row.ID, doc.Semantic, doc.Source)
	}

	// 标量列推算的归一桶（与 relay_handler 落库口径对位）
	colCacheRead := row.CacheReadTokens
	colCC := row.CacheCreationTokens
	colInputTotal := row.InputTokens
	colOutput := row.OutputTokens
	detailFmt := "id=%d semantic=%s source=%s channel_type=%d snapshot{base=%d read=%d cc=%d out=%d} cols{input=%d read=%d cc=%d out=%d}"

	// 分类优先级：丢失类（少计费）> 多计 > 口径差
	if canon.CacheRead > 0 && colCacheRead == 0 {
		return DiffCacheReadMissing, fmt.Sprintf(detailFmt, row.ID, doc.Semantic, doc.Source, row.ChannelType,
			canon.BaseInput, canon.CacheRead, canon.CCTotal, canon.Output,
			colInputTotal, colCacheRead, colCC, colOutput)
	}
	if canon.CCTotal > 0 && colCC == 0 {
		return DiffCacheWriteMissing, fmt.Sprintf(detailFmt, row.ID, doc.Semantic, doc.Source, row.ChannelType,
			canon.BaseInput, canon.CacheRead, canon.CCTotal, canon.Output,
			colInputTotal, colCacheRead, colCC, colOutput)
	}
	if total := canon.BaseInput + canon.CacheRead + canon.CCTotal; total != colInputTotal {
		return DiffInputMismatch, fmt.Sprintf(detailFmt, row.ID, doc.Semantic, doc.Source, row.ChannelType,
			canon.BaseInput, canon.CacheRead, canon.CCTotal, canon.Output,
			colInputTotal, colCacheRead, colCC, colOutput)
	}
	if canon.Output != colOutput {
		return DiffOutputMismatch, fmt.Sprintf(detailFmt, row.ID, doc.Semantic, doc.Source, row.ChannelType,
			canon.BaseInput, canon.CacheRead, canon.CCTotal, canon.Output,
			colInputTotal, colCacheRead, colCC, colOutput)
	}
	return "", ""
}

// reconcileRowData 对账扫描行
type reconcileRowData struct {
	ID                  int64           `json:"id"`
	ChannelType         int             `json:"channel_type"`
	InputTokens         int             `json:"input_tokens"`
	OutputTokens        int             `json:"output_tokens"`
	CacheReadTokens     int             `json:"cache_read_tokens"`
	CacheCreationTokens int             `json:"cache_creation_tokens"`
	UsageDetail         json.RawMessage `json:"usage_detail"`
}

// queryReconcileBatch 分批查询前一天待对账行（按 id 翻页，批间幂等）
func queryReconcileBatch(ctx context.Context, yesterday, today, channelFilter string, lastID int64) ([]reconcileRowData, error) {
	db := g.DB().Ctx(ctx)
	where := "created_at >= ? AND created_at < ? AND status = 'success' AND usage_detail IS NOT NULL AND id > ?"
	args := []any{yesterday + " 00:00:00", today + " 00:00:00", lastID}
	if channelFilter != "" {
		where += " AND channel_type IN (?)"
		args = append(args, channelFilter)
	}
	rows, err := db.GetAll(ctx, fmt.Sprintf(
		`SELECT id, channel_type, input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, usage_detail
		 FROM bil_usage_logs WHERE %s ORDER BY id LIMIT %d`, where, batchSize), args...)
	if err != nil {
		return nil, err
	}
	out := make([]reconcileRowData, 0, len(rows))
	for _, r := range rows {
		item := reconcileRowData{
			ID:                  r["id"].Int64(),
			ChannelType:         r["channel_type"].Int(),
			InputTokens:         r["input_tokens"].Int(),
			OutputTokens:        r["output_tokens"].Int(),
			CacheReadTokens:     r["cache_read_tokens"].Int(),
			CacheCreationTokens: r["cache_creation_tokens"].Int(),
			UsageDetail:         json.RawMessage(r["usage_detail"].Bytes()),
		}
		out = append(out, item)
	}
	return out, nil
}

// persistResult 差异计数写入 Redis（7 天过期）：usage:reconcile:{date}:scanned 与 :{category}
func persistResult(ctx context.Context, result *ReconcileResult) {
	redis := g.Redis()
	if redis == nil {
		glog.Warningf(ctx, "usage_reconcile: redis unavailable, skip counters")
		return
	}
	base := "usage:reconcile:" + result.Date
	_, _ = redis.Do(ctx, "SET", base+":scanned", result.Scanned, "EX", 7*24*3600)
	for category, count := range result.DiffCounts {
		_, _ = redis.Do(ctx, "SET", base+":"+category, count, "EX", 7*24*3600)
	}
}

// logResult 汇总日志：有差异行时 Warning（供日志告警体系采集），零差异 Info
func logResult(ctx context.Context, result *ReconcileResult) {
	if result.Scanned == 0 {
		glog.Infof(ctx, "usage_reconcile: date=%s 无待对账记录（开关未开或无 usage_detail 数据）", result.Date)
		return
	}
	totalDiff := 0
	for _, c := range result.DiffCounts {
		totalDiff += c
	}
	if totalDiff == 0 {
		glog.Infof(ctx, "usage_reconcile: date=%s 对账通过 scanned=%d 零差异（归一层与方言快照一致）",
			result.Date, result.Scanned)
		return
	}
	glog.Warningf(ctx, "usage_reconcile: date=%s scanned=%d 差异=%d 分类=%v 样本(前%d):\n%s",
		result.Date, result.Scanned, totalDiff, result.DiffCounts, len(result.SampleDiffs),
		joinLines(result.SampleDiffs))
}

func joinLines(lines []string) string {
	out := ""
	for i, l := range lines {
		if i > 0 {
			out += "\n"
		}
		out += l
	}
	return out
}
