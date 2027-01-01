package billing

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/shopspring/decimal"

	"github.com/qianfree/team-api/internal/consts"
	"github.com/qianfree/team-api/internal/i18n"
	"github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/utility/export"
)

// UsageExportScope 用量日志导出视角：
//   - UsageExportScopeTenant：租户控制台导出（严格脱敏白名单，绝不含平台内部字段）
//   - UsageExportScopeAdmin：管理后台运营全量导出（含租户、渠道、上游模型、上游请求ID等）
//   - UsageExportScopeCustomer：管理后台客户对账脱敏导出（去掉渠道/上游等平台内部信息，可直接发给客户对账）
type UsageExportScope string

const (
	UsageExportScopeTenant   UsageExportScope = "tenant"
	UsageExportScopeAdmin    UsageExportScope = "admin"
	UsageExportScopeCustomer UsageExportScope = "customer"
)

const (
	// UsageExportSyncMaxWindowDays 同步导出时间跨度上限（严格小于 10 天）
	UsageExportSyncMaxWindowDays = 10
	// UsageExportSyncMaxRows 同步导出记录数上限（严格小于 30 万条，即最多 299,999 条）
	UsageExportSyncMaxRows = 299_999
	// UsageExportAsyncMaxRows 异步导出任务最大行数上限（五千万条）
	UsageExportAsyncMaxRows int64 = 50_000_000
	// UsageExportAsyncCSVRowsPerPart 异步 CSV 分片每片行数（50 万行/片）
	UsageExportAsyncCSVRowsPerPart int64 = 500_000
	// UsageExportAsyncExcelRowsPerPart 异步 Excel 分片每片行数（20 万行/片，兼顾打开性能与分片数量）
	UsageExportAsyncExcelRowsPerPart int64 = 200_000
	// UsageExportAsyncMaxWindowDays 异步导出允许的最大时间跨度（天）
	UsageExportAsyncMaxWindowDays = 366
)

// NormalizeUsageExportFormat 规范化导出格式（xlsx / csv，默认 xlsx）。
func NormalizeUsageExportFormat(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "csv":
		return "csv"
	default:
		return "xlsx"
	}
}

// ValidateUsageSyncExportWindow 校验同步导出时间窗：开始时间必填，且跨度严格小于 10 天；
// 达到或超过 10 天返回明确提示，引导走后台异步导出。
func ValidateUsageSyncExportWindow(start, end string) error {
	if start == "" {
		return common.NewBadRequestError("导出必须指定开始时间")
	}
	startAt := gtime.NewFromStr(common.StartOfRange(start))
	if startAt == nil {
		return common.NewBadRequestError("开始时间格式不正确")
	}
	endAt := gtime.Now()
	if end != "" {
		if endAt = gtime.NewFromStr(common.EndOfRange(end)); endAt == nil {
			return common.NewBadRequestError("结束时间格式不正确")
		}
	}
	if endAt.Before(startAt) {
		return common.NewBadRequestError("结束时间不能早于开始时间")
	}
	if endAt.Sub(startAt) >= time.Duration(UsageExportSyncMaxWindowDays)*24*time.Hour {
		// 前端凭 CodeExportRequiresAsync 判断转异步导出，不得用回 400（文案判断在多语言下会失效）
		return common.NewBusinessErrorf(consts.CodeExportRequiresAsync, "同步导出时间跨度需小于 %d 天，请使用后台异步导出", UsageExportSyncMaxWindowDays)
	}
	return nil
}

// NormalizeUsageExportScope 规范化管理后台导出视角参数（默认 admin 全量视角）。
func NormalizeUsageExportScope(raw string) UsageExportScope {
	if strings.EqualFold(strings.TrimSpace(raw), string(UsageExportScopeCustomer)) {
		return UsageExportScopeCustomer
	}
	return UsageExportScopeAdmin
}

// UsageExportTenantSelectFields 租户端及客户脱敏导出专用 SQL 白名单。
// 严格禁止 SELECT u.* 或拉取 billing_snapshot 原文、channel_*、upstream_*、account_cost 等平台敏感字段；
// 时段乘数与命中时段仅在 SQL 层提取 JSONB 安全子键。
const UsageExportTenantSelectFields = `u.id, u.created_at, COALESCE(u.request_id, '') AS request_id, COALESCE(u.task_id, '') AS task_id,
	COALESCE(t.username, '') AS username, COALESCE(p.name, '') AS project_name, COALESCE(ak.name, '') AS api_key_name,
	u.model_name, u.request_type, u.status, COALESCE(u.billing_mode, '') AS billing_mode,
	u.input_tokens, u.cache_read_tokens, u.cache_creation_tokens, u.cache_creation_5m_tokens, u.cache_creation_1h_tokens,
	u.output_tokens, u.image_count, COALESCE(u.duration_seconds, 0) AS duration_seconds,
	u.input_cost, u.output_cost, u.cache_read_cost, u.cache_creation_cost,
	COALESCE(u.tool_usage::text, '') AS tool_usage, u.tool_surcharge_cost,
	u.rate_multiplier,
	COALESCE(u.billing_snapshot->'multipliers'->>'time_multiplier', '') AS time_multiplier,
	COALESCE(u.billing_snapshot->'multipliers'->>'time_rule', '') AS time_rule,
	COALESCE(NULLIF(u.actual_cost, 0), u.total_cost) AS actual_cost`

// UsageExportAdminSelectFields 管理后台运营全量导出 SQL 白名单（在租户白名单上追加租户/渠道/上游排障列）。
const UsageExportAdminSelectFields = UsageExportTenantSelectFields + `,
	u.tenant_id, COALESCE(tn.name, '') AS tenant_name, u.api_key_id,
	COALESCE(u.channel_name, '') AS channel_name, COALESCE(u.upstream_model, '') AS upstream_model,
	COALESCE(u.upstream_request_id, '') AS upstream_request_id, COALESCE(u.stream_end_reason, '') AS stream_end_reason`

// UsageExportColumns 按视角返回导出列定义（强类型 + Excel 宽度 + 合计行标记）。
func UsageExportColumns(scope UsageExportScope) []export.Column {
	isAdminFull := scope == UsageExportScopeAdmin

	cols := make([]export.Column, 0, 35)
	cols = append(cols,
		export.Column{Field: "created_at", Header: "请求时间", Type: export.ColString, Width: 20},
		export.Column{Field: "request_id", Header: "请求ID", Type: export.ColString, Width: 28},
		export.Column{Field: "task_id", Header: "异步任务ID", Type: export.ColString, Width: 22},
	)
	if isAdminFull {
		cols = append(cols,
			export.Column{Field: "upstream_request_id", Header: "上游请求ID", Type: export.ColString, Width: 28},
			export.Column{Field: "tenant_id", Header: "租户ID", Type: export.ColString, Width: 12},
			export.Column{Field: "tenant_name", Header: "租户名称", Type: export.ColString, Width: 20},
		)
	}
	cols = append(cols,
		export.Column{Field: "username", Header: "用户名", Type: export.ColString, Width: 16},
		export.Column{Field: "project_name", Header: "所属项目", Type: export.ColString, Width: 18},
		export.Column{Field: "api_key_name", Header: "API Key名称", Type: export.ColString, Width: 20},
	)
	if isAdminFull {
		cols = append(cols,
			export.Column{Field: "api_key_id", Header: "API Key ID", Type: export.ColString, Width: 12},
		)
	}
	cols = append(cols,
		export.Column{Field: "model_name", Header: "模型标识", Type: export.ColString, Width: 26},
	)
	if isAdminFull {
		cols = append(cols,
			export.Column{Field: "channel_name", Header: "渠道名称", Type: export.ColString, Width: 20},
			export.Column{Field: "upstream_model", Header: "上游实际模型", Type: export.ColString, Width: 26},
		)
	}
	cols = append(cols,
		export.Column{Field: "request_type", Header: "请求类型", Type: export.ColString, Width: 12},
		export.Column{Field: "status", Header: "状态", Type: export.ColString, Width: 10},
	)
	if isAdminFull {
		cols = append(cols,
			export.Column{Field: "stream_end_reason", Header: "流结束原因", Type: export.ColString, Width: 14},
		)
	}
	cols = append(cols,
		export.Column{Field: "billing_mode", Header: "计费模式", Type: export.ColString, Width: 12},
		export.Column{Field: "base_input_tokens", Header: "输入Token(不含缓存)", Type: export.ColInt, Width: 20, Summable: true},
		export.Column{Field: "cache_read_tokens", Header: "缓存读取Token", Type: export.ColInt, Width: 16, Summable: true},
		export.Column{Field: "cache_creation_5m_tokens", Header: "缓存写入5m Token", Type: export.ColInt, Width: 18, Summable: true},
		export.Column{Field: "cache_creation_1h_tokens", Header: "缓存写入1h Token", Type: export.ColInt, Width: 18, Summable: true},
		export.Column{Field: "output_tokens", Header: "输出Token", Type: export.ColInt, Width: 14, Summable: true},
		export.Column{Field: "image_count", Header: "生成图片数", Type: export.ColInt, Width: 12, Summable: true},
		export.Column{Field: "duration_seconds", Header: "视频时长(秒)", Type: export.ColInt, Width: 14, Summable: true},
		export.Column{Field: "currency", Header: "币种", Type: export.ColString, Width: 8},
		export.Column{Field: "input_cost", Header: "输入费用", Type: export.ColMoney, Width: 14, Summable: true},
		export.Column{Field: "output_cost", Header: "输出费用", Type: export.ColMoney, Width: 14, Summable: true},
		export.Column{Field: "cache_read_cost", Header: "缓存读取费用", Type: export.ColMoney, Width: 14, Summable: true},
		export.Column{Field: "cache_creation_cost", Header: "缓存写入费用", Type: export.ColMoney, Width: 14, Summable: true},
		export.Column{Field: "tool_usage", Header: "工具调用明细", Type: export.ColString, Width: 24},
		export.Column{Field: "tool_surcharge_cost", Header: "工具附加费", Type: export.ColMoney, Width: 14, Summable: true},
		export.Column{Field: "rate_multiplier", Header: "租户倍率", Type: export.ColMultiplier, Width: 12},
		export.Column{Field: "time_multiplier", Header: "时段乘数", Type: export.ColMultiplier, Width: 12},
		export.Column{Field: "time_rule", Header: "命中时段", Type: export.ColString, Width: 16},
		export.Column{Field: "actual_cost", Header: "实际费用", Type: export.ColMoney, Width: 16, Summable: true},
	)
	return cols
}

// UsageExportRow 用量日志单行标准化数据（从 DB 行解析而来，供行导出与对账汇总共用）。
type UsageExportRow struct {
	// Lang 行内枚举标签（请求类型/状态/计费模式）的输出语言；零值=中文。
	// 由导出链路在 ToMap 前设置（同步=请求语言，异步=任务载荷语言），
	// 仅影响标签列，用户数据（模型名/请求ID 等）不受影响。
	Lang                  i18n.Lang
	ID                    int64
	CreatedAt             string
	RequestID             string
	TaskID                string
	UpstreamRequestID     string
	TenantID              int64
	TenantName            string
	Username              string
	ProjectName           string
	APIKeyID              int64
	APIKeyName            string
	ModelName             string
	ChannelName           string
	UpstreamModel         string
	RequestType           int
	Status                string
	StreamEndReason       string
	BillingMode           string
	BaseInputTokens       int64
	CacheReadTokens       int64
	CacheCreation5mTokens int64
	CacheCreation1hTokens int64
	OutputTokens          int64
	ImageCount            int64
	DurationSeconds       int64
	Currency              string
	InputCost             decimal.Decimal
	OutputCost            decimal.Decimal
	CacheReadCost         decimal.Decimal
	CacheCreationCost     decimal.Decimal
	ToolUsageText         string
	ToolSurchargeCost     decimal.Decimal
	RateMultiplier        decimal.Decimal
	TimeMultiplier        decimal.Decimal
	TimeRule              string
	ActualCost            decimal.Decimal
}

// ComputeUsageExportTokens 计算导出用的 Token 拆分口径：
//   - 数据库 input_tokens 存的是「含缓存总输入 = 基础输入 + 缓存读取 + 缓存写入」
//   - baseInput = max(0, input_tokens - cache_read_tokens - cache_creation_tokens)
//   - 旧数据未细分 5m/1h（5m=0 且 1h=0 但 cache_creation_tokens>0）时，按计费规则归入 5m 桶
func ComputeUsageExportTokens(inputTokens, cacheRead, cacheCreationTotal, cache5m, cache1h int64) (baseInput, out5m, out1h int64) {
	out5m = cache5m
	out1h = cache1h
	if out5m == 0 && out1h == 0 && cacheCreationTotal > 0 {
		out5m = cacheCreationTotal
	}
	creationUsed := cacheCreationTotal
	if sumBuckets := out5m + out1h; sumBuckets > creationUsed {
		creationUsed = sumBuckets
	}
	baseInput = inputTokens - cacheRead - creationUsed
	if baseInput < 0 {
		baseInput = 0
	}
	return baseInput, out5m, out1h
}

// ParseUsageExportRecord 将数据库记录解析为标准化 UsageExportRow。
func ParseUsageExportRecord(rec gdb.Record, currency string, scope UsageExportScope) UsageExportRow {
	baseInput, cache5m, cache1h := ComputeUsageExportTokens(
		rec["input_tokens"].Int64(),
		rec["cache_read_tokens"].Int64(),
		rec["cache_creation_tokens"].Int64(),
		rec["cache_creation_5m_tokens"].Int64(),
		rec["cache_creation_1h_tokens"].Int64(),
	)

	rateMul := parseRecordDecimal(rec, "rate_multiplier")
	if rateMul.IsZero() {
		rateMul = decimal.NewFromInt(1)
	}
	timeMul := parseRecordDecimal(rec, "time_multiplier")
	if timeMul.IsZero() {
		timeMul = decimal.NewFromInt(1)
	}

	row := UsageExportRow{
		ID:                    rec["id"].Int64(),
		CreatedAt:             formatRecordTime(rec["created_at"]),
		RequestID:             rec["request_id"].String(),
		TaskID:                rec["task_id"].String(),
		Username:              rec["username"].String(),
		ProjectName:           rec["project_name"].String(),
		APIKeyName:            rec["api_key_name"].String(),
		ModelName:             rec["model_name"].String(),
		RequestType:           rec["request_type"].Int(),
		Status:                rec["status"].String(),
		BillingMode:           rec["billing_mode"].String(),
		BaseInputTokens:       baseInput,
		CacheReadTokens:       rec["cache_read_tokens"].Int64(),
		CacheCreation5mTokens: cache5m,
		CacheCreation1hTokens: cache1h,
		OutputTokens:          rec["output_tokens"].Int64(),
		ImageCount:            rec["image_count"].Int64(),
		DurationSeconds:       rec["duration_seconds"].Int64(),
		Currency:              currency,
		InputCost:             parseRecordDecimal(rec, "input_cost"),
		OutputCost:            parseRecordDecimal(rec, "output_cost"),
		CacheReadCost:         parseRecordDecimal(rec, "cache_read_cost"),
		CacheCreationCost:     parseRecordDecimal(rec, "cache_creation_cost"),
		ToolUsageText:         FormatToolUsageText(rec["tool_usage"].String()),
		ToolSurchargeCost:     parseRecordDecimal(rec, "tool_surcharge_cost"),
		RateMultiplier:        rateMul,
		TimeMultiplier:        timeMul,
		TimeRule:              rec["time_rule"].String(),
		ActualCost:            parseRecordDecimal(rec, "actual_cost"),
	}

	if scope == UsageExportScopeAdmin {
		row.UpstreamRequestID = rec["upstream_request_id"].String()
		row.TenantID = rec["tenant_id"].Int64()
		row.TenantName = rec["tenant_name"].String()
		row.APIKeyID = rec["api_key_id"].Int64()
		row.ChannelName = rec["channel_name"].String()
		row.UpstreamModel = rec["upstream_model"].String()
		row.StreamEndReason = rec["stream_end_reason"].String()
	}

	return row
}

// ToMap 将标准化行转换为 export 引擎消费的 map，严格按 scope 控制可见字段。
func (r UsageExportRow) ToMap(scope UsageExportScope) map[string]any {
	m := map[string]any{
		"created_at":               r.CreatedAt,
		"request_id":               r.RequestID,
		"task_id":                  r.TaskID,
		"username":                 r.Username,
		"project_name":             r.ProjectName,
		"api_key_name":             r.APIKeyName,
		"model_name":               r.ModelName,
		"request_type":             FormatRequestTypeLabel(r.Lang, r.RequestType),
		"status":                   FormatUsageStatusLabel(r.Lang, r.Status),
		"billing_mode":             FormatBillingModeLabel(r.Lang, r.BillingMode),
		"base_input_tokens":        r.BaseInputTokens,
		"cache_read_tokens":        r.CacheReadTokens,
		"cache_creation_5m_tokens": r.CacheCreation5mTokens,
		"cache_creation_1h_tokens": r.CacheCreation1hTokens,
		"output_tokens":            r.OutputTokens,
		"image_count":              r.ImageCount,
		"duration_seconds":         r.DurationSeconds,
		"currency":                 r.Currency,
		"input_cost":               r.InputCost,
		"output_cost":              r.OutputCost,
		"cache_read_cost":          r.CacheReadCost,
		"cache_creation_cost":      r.CacheCreationCost,
		"tool_usage":               r.ToolUsageText,
		"tool_surcharge_cost":      r.ToolSurchargeCost,
		"rate_multiplier":          r.RateMultiplier,
		"time_multiplier":          r.TimeMultiplier,
		"time_rule":                r.TimeRule,
		"actual_cost":              r.ActualCost,
	}

	if scope == UsageExportScopeAdmin {
		m["upstream_request_id"] = r.UpstreamRequestID
		m["tenant_id"] = fmt.Sprintf("%d", r.TenantID)
		m["tenant_name"] = r.TenantName
		if r.APIKeyID > 0 {
			m["api_key_id"] = fmt.Sprintf("%d", r.APIKeyID)
		} else {
			m["api_key_id"] = ""
		}
		m["channel_name"] = r.ChannelName
		m["upstream_model"] = r.UpstreamModel
		m["stream_end_reason"] = r.StreamEndReason
	}
	return m
}

// usageExportGroupAgg 汇总页分组累加器（金额全程使用 decimal.Decimal 杜绝浮点漂移）。
type usageExportGroupAgg struct {
	Key                   string
	Requests              int64
	BaseInputTokens       int64
	CacheReadTokens       int64
	CacheCreation5mTokens int64
	CacheCreation1hTokens int64
	OutputTokens          int64
	ToolSurchargeCost     decimal.Decimal
	ActualCost            decimal.Decimal
}

// UsageExportSummaryAccumulator 对账汇总累加器：边导出明细边精确累计，
// 保证 Excel「对账汇总」Sheet 与「用量明细」Sheet 的每一分钱完全一致。
type UsageExportSummaryAccumulator struct {
	// Lang 汇总页固定标签与分组兜底键的输出语言；零值=中文。构造后赋值即可。
	Lang        i18n.Lang
	Scope       UsageExportScope
	Currency    string
	Meta        []export.SummaryKV
	TotalRows   int64
	SuccessRows int64
	OtherRows   int64

	BaseInputTokens       int64
	CacheReadTokens       int64
	CacheCreation5mTokens int64
	CacheCreation1hTokens int64
	OutputTokens          int64

	InputCost         decimal.Decimal
	OutputCost        decimal.Decimal
	CacheReadCost     decimal.Decimal
	CacheCreationCost decimal.Decimal
	ToolSurchargeCost decimal.Decimal
	ActualCost        decimal.Decimal

	byModel  map[string]*usageExportGroupAgg
	byAPIKey map[string]*usageExportGroupAgg
	byTenant map[string]*usageExportGroupAgg
}

// NewUsageExportSummaryAccumulator 初始化对账汇总累加器。
func NewUsageExportSummaryAccumulator(scope UsageExportScope, currency string, meta []export.SummaryKV) *UsageExportSummaryAccumulator {
	return &UsageExportSummaryAccumulator{
		Scope:    scope,
		Currency: currency,
		Meta:     meta,
		byModel:  make(map[string]*usageExportGroupAgg),
		byAPIKey: make(map[string]*usageExportGroupAgg),
		byTenant: make(map[string]*usageExportGroupAgg),
	}
}

// tr 按累加器语言翻译汇总页固定文案（零值语言=中文，中文导出逐字一致）。
func (a *UsageExportSummaryAccumulator) tr(text string) string {
	return i18n.TL(a.Lang, text)
}

// Add 累入一条导出记录。
func (a *UsageExportSummaryAccumulator) Add(r UsageExportRow) {
	a.TotalRows++
	if r.Status == "success" {
		a.SuccessRows++
	} else {
		a.OtherRows++
	}

	a.BaseInputTokens += r.BaseInputTokens
	a.CacheReadTokens += r.CacheReadTokens
	a.CacheCreation5mTokens += r.CacheCreation5mTokens
	a.CacheCreation1hTokens += r.CacheCreation1hTokens
	a.OutputTokens += r.OutputTokens

	a.InputCost = AddMoney(a.InputCost, r.InputCost)
	a.OutputCost = AddMoney(a.OutputCost, r.OutputCost)
	a.CacheReadCost = AddMoney(a.CacheReadCost, r.CacheReadCost)
	a.CacheCreationCost = AddMoney(a.CacheCreationCost, r.CacheCreationCost)
	a.ToolSurchargeCost = AddMoney(a.ToolSurchargeCost, r.ToolSurchargeCost)
	a.ActualCost = AddMoney(a.ActualCost, r.ActualCost)

	modelKey := r.ModelName
	if modelKey == "" {
		modelKey = a.tr("未知模型")
	}
	addGroupAgg(a.byModel, modelKey, r)

	keyLabel := r.APIKeyName
	if keyLabel == "" {
		keyLabel = a.tr("未命名/已删除")
	}
	addGroupAgg(a.byAPIKey, keyLabel, r)

	if a.Scope == UsageExportScopeAdmin {
		tenantLabel := r.TenantName
		if tenantLabel == "" {
			tenantLabel = fmt.Sprintf(a.tr("租户#%d"), r.TenantID)
		}
		addGroupAgg(a.byTenant, tenantLabel, r)
	}
}

func addGroupAgg(m map[string]*usageExportGroupAgg, key string, r UsageExportRow) {
	g, ok := m[key]
	if !ok {
		g = &usageExportGroupAgg{Key: key}
		m[key] = g
	}
	g.Requests++
	g.BaseInputTokens += r.BaseInputTokens
	g.CacheReadTokens += r.CacheReadTokens
	g.CacheCreation5mTokens += r.CacheCreation5mTokens
	g.CacheCreation1hTokens += r.CacheCreation1hTokens
	g.OutputTokens += r.OutputTokens
	g.ToolSurchargeCost = AddMoney(g.ToolSurchargeCost, r.ToolSurchargeCost)
	g.ActualCost = AddMoney(g.ActualCost, r.ActualCost)
}

// BuildSummarySheet 生成 Excel「对账汇总」Sheet。
// 标签按累加器语言（a.Lang）翻译；调用方传入的 Meta（导出条件等）保持原样，
// 由导出引擎的汇总页本地化统一翻译。
func (a *UsageExportSummaryAccumulator) BuildSummarySheet() *export.SummarySheet {
	meta := make([]export.SummaryKV, 0, len(a.Meta)+3)
	meta = append(meta, export.SummaryKV{Label: a.tr("导出时间"), Value: gtime.Now().Format("Y-m-d H:i:s"), Type: export.ColString})
	meta = append(meta, a.Meta...)
	meta = append(meta,
		export.SummaryKV{Label: a.tr("计费币种"), Value: a.Currency, Type: export.ColString},
		export.SummaryKV{Label: a.tr("导出记录数"), Value: a.TotalRows, Type: export.ColInt},
	)

	metrics := []export.SummaryKV{
		{Label: a.tr("总请求数"), Value: a.TotalRows, Type: export.ColInt},
		{Label: a.tr("成功请求数"), Value: a.SuccessRows, Type: export.ColInt},
		{Label: a.tr("异常/非成功请求数"), Value: a.OtherRows, Type: export.ColInt},
		{Label: a.tr("输入Token(不含缓存)合计"), Value: a.BaseInputTokens, Type: export.ColInt},
		{Label: a.tr("缓存读取Token合计"), Value: a.CacheReadTokens, Type: export.ColInt},
		{Label: a.tr("缓存写入5m Token合计"), Value: a.CacheCreation5mTokens, Type: export.ColInt},
		{Label: a.tr("缓存写入1h Token合计"), Value: a.CacheCreation1hTokens, Type: export.ColInt},
		{Label: a.tr("输出Token合计"), Value: a.OutputTokens, Type: export.ColInt},
		{Label: fmt.Sprintf(a.tr("输入费用合计(%s)"), a.Currency), Value: a.InputCost, Type: export.ColMoney},
		{Label: fmt.Sprintf(a.tr("输出费用合计(%s)"), a.Currency), Value: a.OutputCost, Type: export.ColMoney},
		{Label: fmt.Sprintf(a.tr("缓存读取费用合计(%s)"), a.Currency), Value: a.CacheReadCost, Type: export.ColMoney},
		{Label: fmt.Sprintf(a.tr("缓存写入费用合计(%s)"), a.Currency), Value: a.CacheCreationCost, Type: export.ColMoney},
		{Label: fmt.Sprintf(a.tr("工具附加费合计(%s)"), a.Currency), Value: a.ToolSurchargeCost, Type: export.ColMoney},
		{Label: fmt.Sprintf(a.tr("实际费用合计(%s)"), a.Currency), Value: a.ActualCost, Type: export.ColMoney},
	}

	tables := []export.SummaryTable{
		a.buildGroupSummaryTable(a.tr("按模型汇总"), a.tr("模型标识"), a.byModel),
		a.buildGroupSummaryTable(a.tr("按 API Key 汇总"), a.tr("API Key名称"), a.byAPIKey),
	}
	if a.Scope == UsageExportScopeAdmin && len(a.byTenant) > 0 {
		tables = append(tables, a.buildGroupSummaryTable(a.tr("按租户汇总"), a.tr("租户名称"), a.byTenant))
	}

	title := a.tr("用量日志对账汇总")
	if a.Scope == UsageExportScopeCustomer {
		title = a.tr("用量日志对账汇总（客户对账版）")
	}

	return &export.SummarySheet{
		SheetName: a.tr("对账汇总"),
		Title:     title,
		Meta:      meta,
		Metrics:   metrics,
		Tables:    tables,
	}
}

// buildGroupSummaryTable 生成分组汇总表（标题与键列名已按语言传入）。
func (a *UsageExportSummaryAccumulator) buildGroupSummaryTable(title, keyHeader string, groups map[string]*usageExportGroupAgg) export.SummaryTable {
	items := make([]*usageExportGroupAgg, 0, len(groups))
	for _, g := range groups {
		items = append(items, g)
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].ActualCost.Equal(items[j].ActualCost) {
			return items[i].ActualCost.GreaterThan(items[j].ActualCost)
		}
		if items[i].Requests != items[j].Requests {
			return items[i].Requests > items[j].Requests
		}
		return items[i].Key < items[j].Key
	})

	rows := make([]map[string]any, 0, len(items))
	for _, item := range items {
		rows = append(rows, map[string]any{
			"key":                      item.Key,
			"requests":                 item.Requests,
			"base_input_tokens":        item.BaseInputTokens,
			"cache_read_tokens":        item.CacheReadTokens,
			"cache_creation_5m_tokens": item.CacheCreation5mTokens,
			"cache_creation_1h_tokens": item.CacheCreation1hTokens,
			"output_tokens":            item.OutputTokens,
			"tool_surcharge_cost":      item.ToolSurchargeCost,
			"actual_cost":              item.ActualCost,
		})
	}

	return export.SummaryTable{
		Title: title,
		Columns: []export.Column{
			{Field: "key", Header: keyHeader, Type: export.ColString, Width: 28},
			{Field: "requests", Header: a.tr("请求数"), Type: export.ColInt, Width: 12},
			{Field: "base_input_tokens", Header: a.tr("输入Token(不含缓存)"), Type: export.ColInt, Width: 20},
			{Field: "cache_read_tokens", Header: a.tr("缓存读取Token"), Type: export.ColInt, Width: 16},
			{Field: "cache_creation_5m_tokens", Header: a.tr("缓存写入5m Token"), Type: export.ColInt, Width: 18},
			{Field: "cache_creation_1h_tokens", Header: a.tr("缓存写入1h Token"), Type: export.ColInt, Width: 18},
			{Field: "output_tokens", Header: a.tr("输出Token"), Type: export.ColInt, Width: 14},
			{Field: "tool_surcharge_cost", Header: fmt.Sprintf(a.tr("工具附加费(%s)"), a.Currency), Type: export.ColMoney, Width: 18},
			{Field: "actual_cost", Header: fmt.Sprintf(a.tr("实际费用(%s)"), a.Currency), Type: export.ColMoney, Width: 18},
		},
		Rows: rows,
	}
}

// FormatToolUsageText 将 tool_usage JSONB（如 {"web_search":3}）格式化为可读字符串（web_search×3）。
func FormatToolUsageText(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "null" || s == "{}" {
		return ""
	}
	var m map[string]int
	if err := json.Unmarshal([]byte(s), &m); err != nil || len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k, v := range m {
		if v > 0 {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s×%d", k, m[k]))
	}
	return strings.Join(parts, ", ")
}

// FormatRequestTypeLabel 将请求类型枚举转换为展示文本（中文/按 lang 翻译）。
// 仅用于导出链路的枚举标签列；零值语言按中文输出。
func FormatRequestTypeLabel(lang i18n.Lang, requestType int) string {
	var label string
	switch requestType {
	case 1:
		label = "同步"
	case 2:
		label = "流式"
	case 3:
		label = "异步"
	case 4:
		label = "WebSocket"
	default:
		return ""
	}
	return i18n.TL(lang, label)
}

// FormatUsageStatusLabel 将用量状态转换为展示文本（中文/按 lang 翻译）。
func FormatUsageStatusLabel(lang i18n.Lang, status string) string {
	var label string
	switch status {
	case "success":
		label = "成功"
	case "error":
		label = "错误"
	case "timeout":
		label = "超时"
	case "cancelled":
		label = "取消"
	case "interrupted":
		label = "中断"
	default:
		return status
	}
	return i18n.TL(lang, label)
}

// FormatBillingModeLabel 将计费模式转换为展示文本（中文/按 lang 翻译）。
func FormatBillingModeLabel(lang i18n.Lang, mode string) string {
	var label string
	switch mode {
	case "token":
		label = "按Token"
	case "tiered":
		label = "阶梯计费"
	case "per_request":
		label = "按次"
	case "per_second":
		label = "按秒"
	case "formula":
		label = "公式计费"
	case "special":
		label = "特殊方案"
	default:
		return mode
	}
	return i18n.TL(lang, label)
}

func parseRecordDecimal(rec gdb.Record, key string) decimal.Decimal {
	v := rec[key]
	if v == nil {
		return Zero
	}
	s := strings.TrimSpace(v.String())
	if s == "" {
		return Zero
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return Zero
	}
	return d
}

func formatRecordTime(v gdb.Value) string {
	if v == nil {
		return ""
	}
	if t := v.GTime(); t != nil && !t.IsZero() {
		return t.Format("Y-m-d H:i:s")
	}
	return strings.TrimSpace(v.String())
}
