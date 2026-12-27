package usageaudit

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/text/gstr"

	lcommon "github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/relay/common"
)

// 差异分类（对账结果聚合键）
const (
	DiffSnapshotMissing   = "snapshot_missing"    // usage 解析失败/缺 input 或 output
	DiffEstimatedSkip     = "estimated_skip"      // 估算成分（流中断补全等）：跳过精确比对，不计入告警总数
	DiffCacheReadMissing  = "cache_read_missing"  // usage 有缓存读、标量列为 0（重点抓的丢失类）
	DiffCacheWriteMissing = "cache_write_missing" // usage 有缓存写、标量列为 0
	DiffInputMismatch     = "input_mismatch"      // input.tokens 与 input_tokens 不符
	DiffOutputMismatch    = "output_mismatch"     // output.tokens 与 output_tokens 不符
	DiffUncachedMismatch  = "uncached_mismatch"   // input.uncached 与 tokens-cache_read-cache_write 不符
	DiffTTLMismatch       = "ttl_mismatch"        // 短/长 TTL 桶（5m+30m / 1h+12h）与标量列分桶不符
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
// 扫描前一天 success 且带 usage 的用量记录，校验统一用量明细文档自身不变式
// 及其与 bil_usage_logs 标量列（含 5m/1h 分桶列）的一致性。
// 差异按类计数进 Redis（7 天过期）+ 日志告警。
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

	// 渠道过滤预先解析为整型切片：gf 的 IN(?) 只对 slice 展开占位符，直接传逗号
	// 字符串会绑定成单参数（channel_type IN ('3,42')），PG 解析 integer 直接报错
	channelTypes := parseChannelTypes(ctx, lcommon.Config().GetString(ctx, "usage_reconcile_channel_types"))

	lastID := int64(0)
	for {
		rows, err := queryReconcileBatch(ctx, yesterday, today, channelTypes, lastID)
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
			// estimated 跳过行不占样本额度，避免挤掉真实差异样本
			if category != DiffEstimatedSkip && len(result.SampleDiffs) < sampleLimit {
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
	if err := json.Unmarshal(row.Usage, &doc); err != nil {
		return DiffSnapshotMissing, fmt.Sprintf("id=%d usage 解析失败: %v", row.ID, err)
	}
	if doc.Estimated {
		return DiffEstimatedSkip, fmt.Sprintf("id=%d estimated=true", row.ID)
	}
	if doc.Input == nil || doc.Output == nil {
		return DiffSnapshotMissing, fmt.Sprintf("id=%d semantic=%s source=%s 缺 input/output",
			row.ID, doc.Semantic, doc.Source)
	}

	in := doc.Input
	out := doc.Output
	cwTotal, shortTTL, longTTL, hasTTL := 0, 0, 0, false
	if in.CacheWrite != nil {
		cwTotal = in.CacheWrite.Total
		shortTTL = in.CacheWrite.TTL5m + in.CacheWrite.TTL30m
		longTTL = in.CacheWrite.TTL1h + in.CacheWrite.TTL12h
		hasTTL = shortTTL > 0 || longTTL > 0
	}

	detailFmt := "id=%d semantic=%s source=%s channel_type=%d detail{in=%d uncached=%d read=%d cw=%d(%d/%d) out=%d} cols{in=%d read=%d cw=%d(%d/%d) out=%d}"
	detail := func() string {
		return fmt.Sprintf(detailFmt, row.ID, doc.Semantic, doc.Source, row.ChannelType,
			in.Tokens, in.UncachedTokens, in.CacheRead, cwTotal, shortTTL, longTTL, out.Tokens,
			row.InputTokens, row.CacheReadTokens, row.CacheCreationTokens,
			row.CacheCreation5mTokens, row.CacheCreation1hTokens, row.OutputTokens)
	}

	// 1. 丢失类优先（少计费）
	if in.CacheRead > 0 && row.CacheReadTokens == 0 {
		return DiffCacheReadMissing, detail()
	}
	if cwTotal > 0 && row.CacheCreationTokens == 0 {
		return DiffCacheWriteMissing, detail()
	}
	// 2. 总量一致性
	if in.Tokens != row.InputTokens {
		return DiffInputMismatch, detail()
	}
	if out.Tokens != row.OutputTokens {
		return DiffOutputMismatch, detail()
	}
	// 3. 文档自身不变式：uncached = max(0, tokens - cache_read - cache_write.total)
	expectedUncached := max(0, in.Tokens-in.CacheRead-cwTotal)
	if in.UncachedTokens != expectedUncached {
		return DiffUncachedMismatch, detail()
	}
	// 4. TTL 归一分桶核对（短桶 5m+30m ↔ cache_creation_5m_tokens；长桶 1h+12h ↔ cache_creation_1h_tokens）
	if hasTTL && (shortTTL != row.CacheCreation5mTokens || longTTL != row.CacheCreation1hTokens) {
		return DiffTTLMismatch, detail()
	}
	return "", ""
}

// reconcileRowData 对账扫描行
type reconcileRowData struct {
	ID                    int64           `json:"id"`
	ChannelType           int             `json:"channel_type"`
	InputTokens           int             `json:"input_tokens"`
	OutputTokens          int             `json:"output_tokens"`
	CacheReadTokens       int             `json:"cache_read_tokens"`
	CacheCreationTokens   int             `json:"cache_creation_tokens"`
	CacheCreation5mTokens int             `json:"cache_creation_5m_tokens"`
	CacheCreation1hTokens int             `json:"cache_creation_1h_tokens"`
	Usage                 json.RawMessage `json:"usage"`
}

// parseChannelTypes 解析灰度渠道过滤设置为整型切片：非数字片段告警并忽略
// （静默转 0 会让 IN (0) 匹配不到任何渠道，掩盖配置错误）
func parseChannelTypes(ctx context.Context, raw string) []int {
	if raw == "" {
		return nil
	}
	var out []int
	for _, part := range gstr.SplitAndTrim(raw, ",") {
		v, err := strconv.Atoi(part)
		if err != nil {
			glog.Warningf(ctx, "usage_reconcile: 忽略无效渠道类型 %q（usage_reconcile_channel_types 应为逗号分隔整数）", part)
			continue
		}
		out = append(out, v)
	}
	return out
}

// queryReconcileBatch 分批查询前一天待对账行（按 id 翻页，批间幂等）
func queryReconcileBatch(ctx context.Context, yesterday, today string, channelTypes []int, lastID int64) ([]reconcileRowData, error) {
	db := g.DB().Ctx(ctx)
	where := "created_at >= ? AND created_at < ? AND status = 'success' AND usage IS NOT NULL AND id > ?"
	args := []any{yesterday + " 00:00:00", today + " 00:00:00", lastID}
	if len(channelTypes) > 0 {
		where += " AND channel_type IN (?)"
		args = append(args, channelTypes)
	}
	rows, err := db.GetAll(ctx, fmt.Sprintf(
		`SELECT id, channel_type, input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens,
		        cache_creation_5m_tokens, cache_creation_1h_tokens, usage
		 FROM bil_usage_logs WHERE %s ORDER BY id LIMIT %d`, where, batchSize), args...)
	if err != nil {
		return nil, err
	}
	out := make([]reconcileRowData, 0, len(rows))
	for _, r := range rows {
		item := reconcileRowData{
			ID:                    r["id"].Int64(),
			ChannelType:           r["channel_type"].Int(),
			InputTokens:           r["input_tokens"].Int(),
			OutputTokens:          r["output_tokens"].Int(),
			CacheReadTokens:       r["cache_read_tokens"].Int(),
			CacheCreationTokens:   r["cache_creation_tokens"].Int(),
			CacheCreation5mTokens: r["cache_creation_5m_tokens"].Int(),
			CacheCreation1hTokens: r["cache_creation_1h_tokens"].Int(),
			Usage:                 json.RawMessage(r["usage"].Bytes()),
		}
		out = append(out, item)
	}
	return out, nil
}

// countActionableDiffs 统计需要告警的真实差异行数（排除 estimated_skip 等预期跳过分类）
func countActionableDiffs(diffCounts map[string]int) (totalDiff, skipped int) {
	for category, c := range diffCounts {
		if category == DiffEstimatedSkip {
			skipped += c
			continue
		}
		totalDiff += c
	}
	return totalDiff, skipped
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

// logResult 汇总日志：有真实差异行时 Warning（供日志告警体系采集），零差异（含仅 skipped）Info
func logResult(ctx context.Context, result *ReconcileResult) {
	if result.Scanned == 0 {
		glog.Infof(ctx, "usage_reconcile: date=%s 无待对账记录（开关未开或无 usage 数据）", result.Date)
		return
	}
	totalDiff, skipped := countActionableDiffs(result.DiffCounts)
	if totalDiff == 0 {
		glog.Infof(ctx, "usage_reconcile: date=%s 对账通过 scanned=%d skipped=%d 零差异（usage 与标量列一致）",
			result.Date, result.Scanned, skipped)
		return
	}
	glog.Warningf(ctx, "usage_reconcile: date=%s scanned=%d skipped=%d 差异=%d 分类=%v 样本(前%d):\n%s",
		result.Date, result.Scanned, skipped, totalDiff, result.DiffCounts, len(result.SampleDiffs),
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
