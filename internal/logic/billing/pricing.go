package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/shopspring/decimal"

	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/logic/billing/formula"
	lcommon "github.com/qianfree/team-api/internal/logic/common"
	rcommon "github.com/qianfree/team-api/relay/common"
)

// modelPriceCache 模型价格缓存（TTL 600s）
var modelPriceCache = lcommon.NewCache("model_price", 600*time.Second)

// ModelPrice 模型计费价格（含快照）
type ModelPrice struct {
	InputPrice      float64 // 每 1M input token 价格 (USD)
	OutputPrice     float64 // 每 1M output token 价格 (USD)
	BillingMode     string  // token / per_request / tiered
	PerRequestPrice float64 // 按次单价
	DiscountRatio   float64 // 折扣比例（优先于 TenantMultiplier）
	Currency        string  // USD
}

// PricingResult 定价计算结果
type PricingResult struct {
	InputPrice       float64 // 最终输入单价（每 1M token）
	OutputPrice      float64 // 最终输出单价（每 1M token）
	BaseInputPrice   float64 // 基础模型输入单价（应用倍率前）
	BaseOutputPrice  float64 // 基础模型输出单价（应用倍率前）
	BillingMode      string  // token / per_request / tiered
	BillingSource    string  // base / tenant_custom / plan
	PerRequestPrice  float64 // 按次单价
	DiscountRatio    float64 // 折扣比例
	InputMultiplier  float64 // 输入价格倍率（兼容旧快照）
	OutputMultiplier float64 // 输出价格倍率（兼容旧快照）
	TenantMultiplier float64 // 租户倍率
	ModelMultiplier  float64 // 模型倍率
	Currency         string

	// Cache 直接定价（双桶按 TTL 归一：短桶 = Claude 5m / GPT 30m，长桶 = Claude 1h / GPT 12h）
	CacheReadPrice       float64 // 缓存读取每 1M token 价格
	CacheCreationPrice   float64 // 缓存创建/写入每 1M token 价格（短 TTL 基准价；Claude 创建与 OpenAI 写入共用，同一物理事件）
	CacheCreation5mPrice float64 // 短 TTL 写入价格（Claude 5m ≈1.25× 输入价 / GPT 30m 1.25× 输入价）
	CacheCreation1hPrice float64 // 长 TTL 写入价格（Claude 1h 2× / GPT 12h 2.5× 输入价；缺省按短桶 ×1.6 推导）

	// 模型最大输出 token 数（随定价一起缓存，供预扣估算使用，
	// 避免 EstimatePreDeductAmount 每请求单独查一次 mdl_models）。
	// 0 表示未设置（含旧缓存条目），使用方需自带默认值兜底。
	MaxOutputTokens int

	// 租户自定义阶梯定价（JSONB 解析后的原始数据，供 CalculateCost 使用）
	// 租户未自定义时回落为平台阶梯（pricing JSONB 的 tiers 数组）
	CustomTiers []PricingTierRow `json:"CustomTiers"`

	// 时段定价配置（pricing JSONB 顶层 time_segments，随定价缓存存储）
	TimeSegments []TimeSegment `json:"time_segments,omitempty"`
	// 时段乘数（读取时按定价时刻评估；缓存条目中的值是写入时刻的结果，仅作参考）
	TimeMultiplier float64 `json:"time_multiplier"`
	// 命中的时段名（写入计费快照，供账单解释；未命中为空）
	TimeRuleName string `json:"time_rule_name"`

	// 按秒计费矩阵（billing_mode=per_second，mdl_pricing.pricing JSONB 的 prices 键）：
	// 分辨率/规格 → 每秒单价（本位币）。"*" 为兜底价，规格未命中时使用。
	// 旧缓存条目无此字段（zero value = 空 map），token/per_request 模式不受影响。
	PerSecondPrices map[string]float64 `json:"per_second_prices,omitempty"`

	// 参数倍率规则（pricing JSONB 顶层 param_multipliers，横切所有模式）：
	// 按归一化任务体参数匹配，命中规则连乘（EvalParamMultipliers）。
	// 旧缓存条目无此字段（zero value），不受影响。
	ParamMultipliers []ParamRule `json:"param_multipliers,omitempty"`

	// 计费方案（pricing JSONB 顶层 scheme）：空 = generic 通用引擎；
	// 特殊方案的估算分发见 estimateTaskCost / LookupScheme。
	// 旧缓存条目无此字段（空串），不受影响
	Scheme string `json:"scheme,omitempty"`
	// 方案私有配置（不透明容器，方案自行解析）。旧缓存条目无此字段（nil）
	SchemeConfig json.RawMessage `json:"scheme_config,omitempty"`

	// 计费公式（billing_mode=formula）：从 usage 归集的变量环境求出
	// 「每 1M token 口径的价格系数」，金额 = 系数 / 1e6 × 租户乘数 × 时段乘数。
	// 公式只表达模型基础成本，与折扣/时段乘数正交。旧缓存条目无此字段（空串），
	// 仅 formula 模式消费，不受影响。变量表与语法见 billing/formula 包。
	// Formula 为「基础公式 × 请求规则」的组合式（FormulaBase × FormulaRules，
	// 组合见 EffectiveFormula；无规则时等于基础公式原文）
	Formula string `json:"formula,omitempty"`
	// FormulaBase 基础公式原文（不含请求规则，快照留痕/管理端回显用）
	FormulaBase string `json:"formula_base,omitempty"`
	// FormulaRules 请求规则表达式（header()/param()/时间函数条件倍率，与基础公式
	// 正交相乘）。空 = 无请求规则。旧缓存条目无此字段
	FormulaRules string `json:"formula_rules,omitempty"`
}

// perSecondWildcard 矩阵兜底价键：规格未命中时使用
const perSecondWildcard = "*"

// tenantModelRow mdl_tenant_models 的计费相关列（GetModelPriceAt 查询用）。
// 价格覆盖统一走 custom_pricing blob（000030 已删扁平列），此处仅剩折扣与开关
type tenantModelRow struct {
	CustomPricing string   `json:"custom_pricing"` // 定价覆盖 blob（PricingBlob 形状）
	Multiplier    *float64 `json:"multiplier"`
	DiscountRatio *float64 `json:"discount_ratio"`
	Enabled       bool     `json:"enabled"`
}

// TenantPricingPatch custom_pricing 三键（按秒矩阵/时段/参数倍率）的内存形态。
// 000030 后价格覆盖也统一在 custom_pricing blob（PricingBlob 形状），本结构仅作
// 三键读取的便捷形态（租户端展示链路消费）。覆盖语义：非空即整体替换平台对应
// 配置，未出现的键继承平台。指针切片编码三态：nil 指针（省键）= 继承；
// 非 nil 指向空切片 = 显式关闭平台配置（[]）；非空切片 = 整体替换
type TenantPricingPatch struct {
	Prices           map[string]float64 `json:"prices,omitempty"`            // 按秒矩阵：非空=整体替换（仅最终计费模式 per_second/special 时被消费）
	TimeSegments     *[]TimeSegment     `json:"time_segments,omitempty"`     // 时段定价：nil=继承；非nil=替换（空切片=显式关闭平台时段）
	ParamMultipliers *[]ParamRule       `json:"param_multipliers,omitempty"` // 参数倍率：nil=继承；非nil=替换（空切片=显式关闭）
}

// ParseTenantPricingPatch 解析 custom_pricing JSONB 为覆盖补丁。
// 空串/null/解析失败返回 nil（读侧容错：坏数据不阻断计费，按全继承处理）
func ParseTenantPricingPatch(raw string) *TenantPricingPatch {
	if raw == "" || raw == "null" {
		return nil
	}
	patch := &TenantPricingPatch{}
	if err := json.Unmarshal([]byte(raw), patch); err != nil {
		return nil
	}
	// 全空补丁视为无补丁（prices 空 map 也归一为 nil，避免 len(patch.Prices)>0 判定歧义）
	if len(patch.Prices) == 0 && patch.TimeSegments == nil && patch.ParamMultipliers == nil {
		return nil
	}
	if len(patch.Prices) == 0 {
		patch.Prices = nil
	}
	return patch
}

// ApplyTenantPricingPatch 应用租户覆盖补丁：键存在的维度用租户值整体替换平台值，
// 键缺失的维度平台值直通（继承）。GetModelPriceAt 计费读取与租户端展示链路共用，
// 保证两侧口径一致。patch 为 nil 时三值原样返回（存量行为不变）
func ApplyTenantPricingPatch(patch *TenantPricingPatch, prices map[string]float64,
	segments []TimeSegment, rules []ParamRule) (map[string]float64, []TimeSegment, []ParamRule) {
	if patch == nil {
		return prices, segments, rules
	}
	if len(patch.Prices) > 0 {
		prices = patch.Prices
	}
	if patch.TimeSegments != nil {
		segments = *patch.TimeSegments
	}
	if patch.ParamMultipliers != nil {
		rules = *patch.ParamMultipliers
	}
	return prices, segments, rules
}

// tenantOverrideView 租户定价覆盖的归一视图（GetModelPriceAt 消费）：
// custom_pricing blob（PricingBlob 形状）为唯一权威源；blob 无任何覆盖键时
// 整源回退旧扁平列链（单版本原子收口（回填+删列同迁移完成））。
// 提为包级类型供 hasTenantCustomPrice / applyTenantModelDiscount 纯函数复用
type tenantOverrideView struct {
	BillingMode          *string
	InputPrice           *float64
	OutputPrice          *float64
	CacheReadPrice       *float64
	CacheCreationPrice   *float64
	CacheCreation1hPrice *float64
	PerRequestPrice      *float64
	Tiers                []PricingTierRow
	PerSecondPrices      map[string]float64
	TimeSegments         *[]TimeSegment // nil=继承；空切片=显式关闭平台配置；非空=整体替换
	ParamMultipliers     *[]ParamRule
}

// buildTenantOverrideView 从租户行构造覆盖视图（blob-only：000030 已删扁平价格列，
// custom_pricing JSONB 是唯一覆盖源；旧 TenantPricingPatch 三键 prices/time_segments/
// param_multipliers 与 PricingBlob 键名同形，直接兼容）
func buildTenantOverrideView(tm *tenantModelRow) *tenantOverrideView {
	if tm == nil {
		return nil
	}
	blob := ParsePricingBlob(tm.CustomPricing)
	if blob == nil {
		return &tenantOverrideView{}
	}
	return &tenantOverrideView{
		BillingMode:          blob.BillingMode,
		InputPrice:           blob.InputPrice,
		OutputPrice:          blob.OutputPrice,
		CacheReadPrice:       blob.CacheReadPrice,
		CacheCreationPrice:   blob.CacheCreationPrice,
		CacheCreation1hPrice: blob.CacheCreation1hPrice,
		PerRequestPrice:      blob.Price,
		Tiers:                blob.Tiers,
		PerSecondPrices:      blob.Prices,
		TimeSegments:         blob.TimeSegments,
		ParamMultipliers:     blob.ParamMultipliers,
	}
}

// hasTenantCustomPrice 判断租户×模型行是否配置了「实际生效」的自定义绝对价（按计费模式判定）。
// 存在时该行视为一口价：折扣乘数（discount_ratio / multiplier / 等级折扣）不再叠加，
// 防止谈定价再被打折（折上折）。判定必须按模式收窄——惰性字段不构成跳过条件：
//   - token：自定义输入/输出/缓存价（缓存组件在 token 模式计费）
//   - tiered：自定义阶梯（阶梯价即绝对价）或自定义缓存价
//   - per_request：自定义按次单价
//   - per_second / special：覆盖了按秒矩阵（prices 键）即一口价——
//     矩阵整体替换平台价后是最终价，折扣不得再叠加；未覆盖矩阵时 false，
//     multiplier/discount_ratio 仍是该模式下租户折扣的唯一手段，必须保留
func hasTenantCustomPrice(v *tenantOverrideView, mode string) bool {
	if v == nil {
		return false
	}
	switch mode {
	case "per_second", BillingModeSpecial:
		return len(v.PerSecondPrices) > 0
	case BillingModeFormula:
		// 公式是平台运营能力，租户侧无自定义公式入口：价格键
		// 不构成公式模型的「一口价」（GetModelPriceAt 也不消费），折扣乘数是唯一手段
		return false
	case "tiered":
		if len(v.Tiers) > 0 {
			return true
		}
	case "per_request":
		return v.PerRequestPrice != nil && *v.PerRequestPrice > 0
	}
	if v.InputPrice != nil && *v.InputPrice > 0 {
		return true
	}
	if v.OutputPrice != nil && *v.OutputPrice > 0 {
		return true
	}
	if v.CacheReadPrice != nil && *v.CacheReadPrice > 0 {
		return true
	}
	if v.CacheCreationPrice != nil && *v.CacheCreationPrice > 0 {
		return true
	}
	if v.CacheCreation1hPrice != nil && *v.CacheCreation1hPrice > 0 {
		return true
	}
	return false
}

// applyTenantModelDiscount 租户×模型行折扣解析（纯函数，GetModelPriceAt 调用，便于单测）。
// 返回 (tenantMultiplier, discountRatio, customPriced, ratioExplicit)：
//   - 一口价行（hasTenantCustomPrice）整体跳过折扣，customPriced=true 供等级 fallback 屏蔽
//   - discount_ratio 优先于 multiplier
//   - ratioExplicit 标记显式配置过 discount_ratio（含 =1.0——可空列，nil 才是「未设置」），
//     供等级 fallback 屏蔽：明确表达「不打折」的行不得被等级折扣渗入
func applyTenantModelDiscount(tm *tenantModelRow, mode string, ov *tenantOverrideView) (tenantMultiplier, discountRatio float64, customPriced, ratioExplicit bool) {
	tenantMultiplier, discountRatio = 1.0, 1.0
	if tm == nil || !tm.Enabled {
		return
	}
	customPriced = hasTenantCustomPrice(ov, mode)
	if customPriced {
		return
	}
	if tm.DiscountRatio != nil {
		ratioExplicit = true
		if *tm.DiscountRatio > 0 {
			discountRatio = *tm.DiscountRatio
			tenantMultiplier = *tm.DiscountRatio
		}
	} else if tm.Multiplier != nil && *tm.Multiplier > 0 {
		tenantMultiplier = *tm.Multiplier
		discountRatio = *tm.Multiplier
	}
	return
}

// levelFallbackApplies 等级折扣 fallback 适用判定（纯函数）：
// 仅当租户×模型维度完全未配置折扣——乘数仍为 1.0、非一口价、未显式配置 discount_ratio——
// 等级折扣才作为兜底生效。等级乘数的取值过滤见 GetLevelPriceMultiplier（仅 (0,1)）。
func levelFallbackApplies(tenantMultiplier float64, customPriced, ratioExplicit bool) bool {
	return tenantMultiplier == 1.0 && !customPriced && !ratioExplicit
}

// BillingModeSpecial 特殊计费模式（与 per_second 平级）：仅由特殊计费方案使用，
// pricing JSONB 顶层必须同时声明 scheme 键（写侧双向配对校验）。计费分发只看
// Scheme 不看此值，它用于展示层区分「按秒计费」与「特殊方案组合计费」，
// 不出现在通用计费模式下拉中（只由方案专属编辑器提交）。
const BillingModeSpecial = "special"

// BillingModeFormula 表达式计费模式（与 token/per_request/tiered/per_second 平级的通用模式）：
// 公式从 usage 变量环境取值求出每 1M token 口径系数（变量表见 billing/formula 包），
// 用于多模态细分/缓存 TTL 差价/长上下文档位等表单模式难以表达的复杂定价。
// 暂不支持：任务模型（EstimateTaskCost 守卫拒绝）、官方参考价、租户自定义价覆盖
const BillingModeFormula = "formula"

// maxTaskDurationSeconds per_second 计费的时长上限（秒）。
// 时长来自用户请求（spec.duration 经 ratios 流入，metadata 路径绕过请求层校验），
// 钳制防「天价 duration 刷预扣漏洞/恶意配错」；正常视频模型上限远低于此值。
const maxTaskDurationSeconds = 120.0

// defaultTaskDurationSeconds per_second 计费缺省时长（秒）：请求未携带时长信号时的估算基准
const defaultTaskDurationSeconds = 5.0

// LookupPerSecondPrice 按秒计费矩阵查价：spec 未命中依次回退 "*" 兜底价、矩阵最低价。
// 返回 0 表示矩阵为空/全零（调用方按未配价兜底处理）。
func LookupPerSecondPrice(prices map[string]float64, spec string) float64 {
	if len(prices) == 0 {
		return 0
	}
	if p, ok := prices[spec]; ok && p > 0 {
		return p
	}
	// 大小写不敏感兜底：配置键形态因供应商词汇而异（"720p" vs "720P"），
	// 语义同档应优先于 "*" 通配回退，防止大写上报查不中而按兜底价计费
	if lower := strings.ToLower(spec); lower != "" {
		for k, p := range prices {
			if strings.ToLower(k) == lower && p > 0 {
				return p
			}
		}
	}
	if p, ok := prices[perSecondWildcard]; ok && p > 0 {
		return p
	}
	// 无 "*" 且未命中：取矩阵最低价兜底，保证新规格上线未配价不 fail
	min := 0.0
	for _, p := range prices {
		if p > 0 && (min == 0 || p < min) {
			min = p
		}
	}
	return min
}

// ClearTenantPriceCache 清除租户的所有模型价格缓存
func ClearTenantPriceCache(ctx context.Context, tenantID int64) {
	var models []struct {
		ModelId string `json:"model_id"`
	}
	dao.MdlTenantModels.Ctx(ctx).
		As("tm").
		LeftJoin("mdl_models m ON tm.model_id = m.id").
		Where("tm.tenant_id", tenantID).
		Fields("m.model_id").
		Scan(&models)

	for _, m := range models {
		cacheKey := fmt.Sprintf("%d:%s", tenantID, m.ModelId)
		modelPriceCache.Delete(ctx, cacheKey)
	}
}

// ClearModelPriceCache 清除指定模型在所有租户下的价格缓存。
// 管理后台修改模型基础定价（SetModelPricing / ImportModels 更新 / DeleteModel）后必须调用，
// 否则各租户缓存中的旧价格最多残留 600s，出现「已设价但调用仍报未配置定价/按旧价计费」。
// 缓存键格式为 {tenantID}:{modelName}，此处按模型名匹配所有租户的条目。
func ClearModelPriceCache(ctx context.Context, modelName string) {
	modelPriceCache.DeleteByPattern(ctx, fmt.Sprintf("*:%s", modelName))
}

// ClearTenantPriceCacheAll 清除租户的全部模型价格缓存（{tenantID}:* 模式匹配，含分组来源模型）。
// ClearTenantPriceCache 只清显式分配的模型（按 mdl_tenant_models 逐个删键）；
// 等级/折扣类变更影响该租户的全部模型（分组模型定价同样烘焙了租户乘数），必须全量清除。
func ClearTenantPriceCacheAll(ctx context.Context, tenantID int64) {
	modelPriceCache.DeleteByPattern(ctx, fmt.Sprintf("%d:*", tenantID))
}

// ClearLevelPriceCache 清除指定等级下所有租户的价格缓存（等级折扣配置变更后调用，
// 含 create/delete：等级号可能被存量租户持有——删配置不清租户级别值，重建配置后
// 折扣恢复/消失需即时反映）。不清除则旧折扣在 600s 定价缓存 TTL 内继续生效。
func ClearLevelPriceCache(ctx context.Context, level int) {
	var tenants []struct {
		Id int64 `json:"id"`
	}
	if err := dao.TntTenants.Ctx(ctx).Where("level", level).Fields("id").Scan(&tenants); err != nil {
		g.Log().Warningf(ctx, "[Billing] clear level price cache: query tenants of level %d failed: %v", level, err)
		return
	}
	for _, t := range tenants {
		modelPriceCache.DeleteByPattern(ctx, fmt.Sprintf("%d:*", t.Id))
	}
}

// InvalidateTenantLevelCaches 租户等级变化后的缓存失效：价格缓存（等级折扣随之变化）
// + 并发限制缓存（未自定义时并发上限跟随等级配置）。自动升级（CheckAndUpgradeLevel）
// 与管理员手动调级（admin UpdateTenant）共用，保证两条路径行为一致。
func InvalidateTenantLevelCaches(ctx context.Context, tenantID int64) {
	ClearTenantPriceCacheAll(ctx, tenantID)
	_, _ = g.Redis().Do(ctx, "DEL", fmt.Sprintf("tenant:conc_limit:%d", tenantID))
}

// GetModelPrice 获取模型价格（时段乘数按当前时刻评估）。
// 预扣等「调用时刻≈受理时刻」的路径使用本函数。
func GetModelPrice(ctx context.Context, tenantID int64, modelName string) (*PricingResult, error) {
	return GetModelPriceAt(ctx, tenantID, modelName, time.Time{})
}

// GetModelPriceAt 获取模型价格，时段乘数按 billAt（定价时刻）评估。
// 优先级：租户独立价 > 套餐价 > 模型基础价 > 硬编码默认。
// 定价时刻语义：结算/异步任务路径必须传「请求（任务）受理时刻」，保证 07:59 发出的请求
// 即使 08:05 结算也按 07:59 的时段价计费，预扣与结算口径一致；billAt 零值按当前时刻。
func GetModelPriceAt(ctx context.Context, tenantID int64, modelName string, billAt time.Time) (*PricingResult, error) {
	if billAt.IsZero() {
		billAt = time.Now()
	}
	cacheKey := fmt.Sprintf("%d:%s", tenantID, modelName)
	var cached PricingResult
	if modelPriceCache.GetJSON(ctx, cacheKey, &cached) {
		// 缓存条目中的时段乘数是写入时刻的评估结果，必须按 billAt 重评估
		// （GetJSON 的 target 为调用方独有副本，L1 回填存的也是反序列化副本，
		// 就地改写不会波及缓存内对象、无数据竞争）
		return reapplyTimeMultiplier(ctx, &cached, billAt), nil
	}

	// 1. 查模型基础信息（max_output_tokens 一并取出，随定价缓存供预扣估算复用）
	type modelRow struct {
		ID              int64  `json:"id"`
		ModelId         string `json:"model_id"`
		Status          string `json:"status"`
		MaxOutputTokens int    `json:"max_output_tokens"`
	}

	var model *modelRow
	err := dao.MdlModels.Ctx(ctx).
		Where("model_id", modelName).
		Where("status", "active").
		Fields("id, model_id, status, max_output_tokens").
		Scan(&model)
	if err != nil {
		return nil, gerror.Wrapf(err, "query model price")
	}
	if model == nil {
		return nil, gerror.Newf("model not found: %s", modelName)
	}

	// 2. 从 mdl_pricing 获取定价：每模型一行（uk_mdl_pricing_model），pricing JSONB 为唯一真相
	type pricingRow struct {
		BillingMode string `json:"billing_mode"`
		Pricing     string `json:"pricing"` // JSONB 计费详情（按 billing_mode 单模式存储）
	}

	var pricing *pricingRow
	err = dao.MdlPricing.Ctx(ctx).
		Where("model_id", model.ID).
		Scan(&pricing)
	if err != nil {
		return nil, gerror.Wrapf(err, "query model pricing")
	}

	billingMode := "token"
	inputPrice := 0.0
	outputPrice := 0.0
	baseInputPrice := 0.0
	baseOutputPrice := 0.0
	var perRequestPrice float64
	cacheReadPrice := 0.0
	cacheCreationPrice := 0.0
	var cacheCreation1hPrice *float64
	var platformTiers []PricingTierRow
	var perSecondPrices map[string]float64
	var timeSegments []TimeSegment
	var paramMultipliers []ParamRule
	var schemeName string
	var schemeConfig json.RawMessage
	var formulaSrc, formulaRulesSrc string

	if pricing != nil {
		if pricing.BillingMode != "" {
			billingMode = pricing.BillingMode
		}
		// pricing JSONB 解析（唯一真相；空/解析失败按未配价处理，validatePricingConfigured fail-closed 拦截）
		if pricing.Pricing != "" && pricing.Pricing != "null" {
			blob := &PricingBlob{}
			if err := json.Unmarshal([]byte(pricing.Pricing), blob); err != nil {
				g.Log().Warningf(ctx, "billing: 模型 %s 定价 JSON 解析失败，按未配价处理: %v", modelName, err)
			} else {
				if blob.InputPrice != nil {
					inputPrice = *blob.InputPrice
					baseInputPrice = *blob.InputPrice
				}
				if blob.OutputPrice != nil {
					outputPrice = *blob.OutputPrice
					baseOutputPrice = *blob.OutputPrice
				}
				if blob.CacheReadPrice != nil {
					cacheReadPrice = *blob.CacheReadPrice
				}
				if blob.CacheCreationPrice != nil {
					cacheCreationPrice = *blob.CacheCreationPrice
				}
				cacheCreation1hPrice = blob.CacheCreation1hPrice
				if blob.Price != nil {
					perRequestPrice = *blob.Price
				}
				platformTiers = blob.Tiers
				perSecondPrices = blob.Prices
				if blob.TimeSegments != nil {
					timeSegments = *blob.TimeSegments
				}
				if blob.ParamMultipliers != nil {
					paramMultipliers = *blob.ParamMultipliers
				}
				schemeName = blob.Scheme
				schemeConfig = blob.SchemeConfig
				if blob.Formula != nil {
					formulaSrc = *blob.Formula
				}
				if blob.FormulaRules != nil {
					formulaRulesSrc = *blob.FormulaRules
				}
			}
		}
	}

	// 3. 查租户独立价格（mdl_tenant_models）
	var tm *tenantModelRow
	err = dao.MdlTenantModels.Ctx(ctx).
		Where("tenant_id", tenantID).
		Where("model_id", model.ID).
		Fields("custom_pricing, multiplier, discount_ratio, enabled").
		Scan(&tm)
	if err != nil {
		return nil, gerror.Wrapf(err, "query tenant model price")
	}

	billingSource := "base"
	var customTiers []PricingTierRow
	var tenantMultiplier, discountRatio float64
	var customPriced, ratioExplicit bool
	// 租户重定缓存价锚点标记：平台阶梯兜底时对应档内缓存价失效（见 2.5 兜底处剥离）
	var tenantAnchoredCacheRead, tenantAnchoredCacheWrite bool

	if tm != nil && tm.Enabled {
		billingSource = "tenant_custom"
		// 覆盖归一视图：custom_pricing blob 优先，扁平列整源兜底（迁移过渡期）
		ov := buildTenantOverrideView(tm)

		// 特殊计费方案模型的 billing_mode 由平台方案决定（special），租户级模式覆盖无效：
		// 方案的输出生成组件消费平台 per_second 矩阵，租户改模式只会造成日志标签与计费口径错位
		// formula 模式同理：公式是平台运营能力，租户行改模式会导致公式被弃用而落入零价 token 分支
		if schemeName == "" && billingMode != BillingModeFormula && ov.BillingMode != nil && *ov.BillingMode != "" {
			billingMode = *ov.BillingMode
		}

		// 价格键级覆盖（键存在正值=覆盖，缺失=继承平台）
		if ov.InputPrice != nil && *ov.InputPrice > 0 {
			inputPrice = *ov.InputPrice
		}
		if ov.OutputPrice != nil && *ov.OutputPrice > 0 {
			outputPrice = *ov.OutputPrice
		}
		if ov.CacheReadPrice != nil && *ov.CacheReadPrice > 0 {
			cacheReadPrice = *ov.CacheReadPrice
			tenantAnchoredCacheRead = true
		}
		if ov.CacheCreationPrice != nil && *ov.CacheCreationPrice > 0 {
			cacheCreationPrice = *ov.CacheCreationPrice
			// 租户重定缓存创建基准价 = 重定整套缓存创建价格体系：平台的显式 1h 价
			// 不再适用（锚点已换，旧 1h 价相对新基准无意义），回落按租户基准 ×1.6 推导
			cacheCreation1hPrice = nil
			tenantAnchoredCacheWrite = true
		}
		// 租户显式覆盖长时缓存创建价（长 TTL 桶：Claude 1h / GPT 12h）：
		// 在基准重定（推导兜底）之上优先生效——官方长 TTL 写入价为输入价 2~2.5×，
		// 推导 ×1.6 会低估，需要精确覆盖能力的租户显式配置
		if ov.CacheCreation1hPrice != nil && *ov.CacheCreation1hPrice > 0 {
			cacheCreation1hPrice = ov.CacheCreation1hPrice
			tenantAnchoredCacheWrite = true
		}

		// 阶梯整体替换（空=走平台阶梯兜底）
		customTiers = ov.Tiers

		// 按次单价覆盖
		if ov.PerRequestPrice != nil && *ov.PerRequestPrice > 0 {
			perRequestPrice = *ov.PerRequestPrice
		}

		// 扩展计费覆盖（在价格覆盖后、折扣解析前应用——hasTenantCustomPrice 的
		// 一口价判定要消费矩阵覆盖状态）。覆盖后的局部变量进入 PricingResult 组装，
		// 下游计费引擎/快照/时段评估自动生效
		if len(ov.PerSecondPrices) > 0 {
			perSecondPrices = ov.PerSecondPrices
		}
		if ov.TimeSegments != nil {
			timeSegments = *ov.TimeSegments // 空切片=显式关闭平台时段
		}
		if ov.ParamMultipliers != nil {
			paramMultipliers = *ov.ParamMultipliers
		}

		// 折扣解析改用归一视图（覆盖后、时段评估前）
		tenantMultiplier, discountRatio, customPriced, ratioExplicit = applyTenantModelDiscount(tm, billingMode, ov)
	} else {
		tenantMultiplier, discountRatio, customPriced, ratioExplicit = applyTenantModelDiscount(tm, billingMode, nil)
	}

	// formula 模式不叠加时段定价与参数倍率：时段/参数条件只能在公式内用 hour()/param()
	// 表达。平台写侧已拒绝，此处读侧兜底存量租户补丁、导入数据与模式切换前遗留配置，
	// 防止乘数与公式叠加错价（任务路径参数倍率经 ratios 连乘，时段乘数两条路径都作用）
	if billingMode == BillingModeFormula {
		timeSegments = nil
		paramMultipliers = nil
	}

	// 2.5 平台阶梯兜底：租户未自定义阶梯时使用平台阶梯（pricing JSONB tiers 数组）。
	// 计费模式非 tiered 时 computeCost 不会读取 CustomTiers，无副作用。
	// 租户重定缓存价锚点时剥离平台档内缓存价——档内值是相对旧锚点的差异化配置，
	// 新锚点下无意义，剥离后档内键缺失回退（已含租户覆盖的）锚点价；不剥离则
	// 平台档内价盖掉租户覆盖、租户被按平台价多收。租户自有阶梯不剥离（档内值
	// 是租户自己的绝对价体系，最具体者胜）
	if len(customTiers) == 0 {
		customTiers = stripTierCacheAnchors(platformTiers, tenantAnchoredCacheRead, tenantAnchoredCacheWrite)
	}

	// 3.5 级别折扣 fallback：仅当租户×模型维度完全未配置折扣时使用租户级别的
	// price_multiplier（适用判定见 levelFallbackApplies，等级值过滤见 GetLevelPriceMultiplier）
	if levelFallbackApplies(tenantMultiplier, customPriced, ratioExplicit) {
		levelMultiplier := GetLevelPriceMultiplier(ctx, tenantID)
		levelMultiplierFloat := InexactFloat64(levelMultiplier)
		if levelMultiplierFloat > 0 && levelMultiplierFloat < 1.0 {
			tenantMultiplier = levelMultiplierFloat
			discountRatio = levelMultiplierFloat
		}
	}

	// 4. 套餐价（待实现）
	// 前置条件：需新增 pln_plan_model_pricing 表存储每个套餐的每个模型定价，
	// 或为 pln_plans 增加 billing_discount_ratio 全局折扣字段。
	// 查询链路：pln_tenant_plans → pln_plans → pln_plan_model_pricing
	// 定价优先级：租户独立价 > 套餐价 > 模型基础价 > 硬编码默认

	// 4.5 模型倍率（预留，当前恒为 1.0 且不参与费用计算）
	// 设计文档规定最终价格 = 基础价格 × 模型乘数 × 租户乘数，但模型乘数这一环尚未启用：
	//   1) 无数据源：mdl_models 暂无 multiplier 字段，无法读取；
	//   2) computeCost 实际费用计算只乘 TenantMultiplier，不纳入 ModelMultiplier。
	// 因此当前实际生效的公式是「基础价格 × 租户乘数」，bil_records.model_multiplier 快照恒为 1.0。
	// 若要启用模型乘数，需三步：mdl_models 增设 multiplier 字段 → 此处读取 → computeCost 接入乘法。
	modelMultiplier := 1.0

	result := &PricingResult{
		InputPrice:           inputPrice,
		OutputPrice:          outputPrice,
		BaseInputPrice:       baseInputPrice,
		BaseOutputPrice:      baseOutputPrice,
		BillingMode:          billingMode,
		BillingSource:        billingSource,
		PerRequestPrice:      perRequestPrice,
		DiscountRatio:        discountRatio,
		TenantMultiplier:     tenantMultiplier,
		ModelMultiplier:      modelMultiplier,
		Currency:             Currency(ctx),
		CacheReadPrice:       cacheReadPrice,
		CacheCreationPrice:   cacheCreationPrice,
		CacheCreation5mPrice: cacheCreationPrice, // 5m TTL = cache_creation_price 基础价（对应官方 1.25× 输入价）
		CacheCreation1hPrice: resolveCacheCreation1hPrice(cacheCreationPrice, cacheCreation1hPrice),
		MaxOutputTokens:      model.MaxOutputTokens,
		CustomTiers:          customTiers,
		TimeSegments:         timeSegments,
		PerSecondPrices:      perSecondPrices,
		ParamMultipliers:     paramMultipliers,
		Scheme:               schemeName,
		SchemeConfig:         schemeConfig,
		Formula:              EffectiveFormula(formulaSrc, formulaRulesSrc),
		FormulaBase:          formulaSrc,
		FormulaRules:         formulaRulesSrc,
	}

	// 时段乘数按定价时刻评估后随缓存存储（缓存命中路径会按 billAt 重评估，存储值仅参考）
	if len(timeSegments) > 0 {
		loc := pricingTimeLocation(ctx)
		result.TimeMultiplier, result.TimeRuleName = resolveTimeMultiplier(timeSegments, billAt, loc)
	} else {
		result.TimeMultiplier = 1.0
	}

	modelPriceCache.Set(ctx, cacheKey, result)
	return result, nil
}

// reapplyTimeMultiplier 缓存命中路径：按 billAt 重评估时段乘数后就地改写并返回。
// 入参必须是本调用新建/反序列化的独有副本，不得传入共享指针：
// GetJSON 保证 target 归调用方所有（L1 回填存反序列化副本），
// DB 加载路径的 result 在 Set 之后不再改写。
func reapplyTimeMultiplier(ctx context.Context, p *PricingResult, billAt time.Time) *PricingResult {
	if len(p.TimeSegments) == 0 {
		p.TimeMultiplier = 1.0
		p.TimeRuleName = ""
		return p
	}
	loc := pricingTimeLocation(ctx)
	p.TimeMultiplier, p.TimeRuleName = resolveTimeMultiplier(p.TimeSegments, billAt, loc)
	return p
}

// CalculateCost 计算实际费用（含阶梯定价）
// inputTokens / outputTokens 为实际使用的 token 数
func CalculateCost(ctx context.Context, tenantID int64, modelName string, inputTokens, outputTokens int) (*CostBreakdown, error) {
	pricing, err := GetModelPrice(ctx, tenantID, modelName)
	if err != nil {
		return nil, err
	}

	return computeCost(pricing, inputTokens, outputTokens, nil, 1), nil
}

// computeCost 纯计算：根据定价结果和 token 用量计算费用明细。
// 提取为独立函数以便单元测试，不依赖数据库或缓存。
// count 为按次计费放大倍数（图片协议顶层 n），<=1 不放大；token/tiered 计费不受其影响。
func computeCost(pricing *PricingResult, inputTokens, outputTokens int, usage *rcommon.Usage, count int) *CostBreakdown {
	return computeCostWithEval(pricing, inputTokens, outputTokens, usage, count, nil, nil)
}

// ToolPriceResolver 工具单价查找器（tool_pricing.go 的索引按计费模型名闭包封装；
// nil = 无工具计费——legacy 调用路径与无工具计数的请求直通）
type ToolPriceResolver func(tool string) float64

// computeCostWithEval 带公式求值上下文的 computeCost。ec 携带请求探测值与时间基准
// （formula 模式消费；nil → 探针取空值、时间取当前时刻，legacy/无请求路径的兜底口径）。
// toolPrice 为工具调用单价查找器（联网搜索/云端工具按次附加费，见 tool_pricing.go），
// 附加费在任何计费模式的 TotalCost 之上叠加，与折扣/时段乘数同链
func computeCostWithEval(pricing *PricingResult, inputTokens, outputTokens int, usage *rcommon.Usage, count int, ec *formula.EvalContext, toolPrice ToolPriceResolver) *CostBreakdown {
	bd := computeCostByMode(pricing, inputTokens, outputTokens, usage, count, ec)
	if bd == nil {
		return nil
	}
	// 工具调用附加费：叠加在任何计费模式之上（含 formula 求值失败的 fail-safe 路径——
	// 工具计数独立于公式可信，SettleWithUsage 兜底时保留 ToolSurcharge）
	applyToolSurcharge(bd, pricing, usage, toolPrice)
	return bd
}

// computeCostByMode 各计费模式（token/per_request/tiered/formula）的原有费用计算
func computeCostByMode(pricing *PricingResult, inputTokens, outputTokens int, usage *rcommon.Usage, count int, ec *formula.EvalContext) *CostBreakdown {
	baseInputTokens, outputTokens, cacheReadTokens, cacheCreation5mTokens, cacheCreation1hTokens := resolveTokenCounts(pricing, inputTokens, outputTokens, usage)
	if count < 1 {
		count = 1
	}

	// 按次计费：单价 × 张数 × 租户乘数 × 时段乘数。
	// 此前未乘租户乘数（按次模型对租户折扣免疫，疑似遗漏），本次与 token/tiered 口径对齐
	if pricing.BillingMode == "per_request" {
		mulD := NewFromFloat(float64(count)).Mul(NewFromFloat(pricing.TenantMultiplier)).Mul(NewFromFloat(effectiveTimeMultiplier(pricing)))
		bd := &CostBreakdown{
			BaseCost:            pricing.PerRequestPrice,
			TotalCost:           InexactFloat64(RoundMoney(NewFromFloat(pricing.PerRequestPrice).Mul(mulD))),
			InputTokens:         baseInputTokens,
			OutputTokens:        outputTokens,
			BillingMode:         pricing.BillingMode,
			PerRequestPrice:     pricing.PerRequestPrice,
			PerRequestCount:     count,
			DiscountRatio:       pricing.DiscountRatio,
			TenantMultiplier:    pricing.TenantMultiplier,
			Currency:            pricing.Currency,
			CacheCreationTokens: cacheCreation5mTokens + cacheCreation1hTokens,
			CacheReadTokens:     cacheReadTokens,
		}
		// per_request 分支同样透出 TTL 分桶 token（观测快照用；按次计价本身不作用）
		fillCacheCreationBuckets(bd, cacheCreation5mTokens, cacheCreation1hTokens, 0, 0)
		return bd
	}

	// 表达式计费：公式从 usage 变量环境求出「每 1M token 口径系数」，
	// 金额 = 系数 / 1e6 × 租户乘数 × 时段乘数（乘数与公式正交，外挂不变）。
	// 分项费用不可拆（公式输出是整体系数），InputCost/OutputCost 等明细列置 0，
	// 完整变量值随快照留痕。求值失败 fail-safe：TotalCost 无效 + FormulaError 非空，
	// 调用方（SettleWithUsage）按预扣额兜底结算；公式保存时已烟测，运行时失败仅剩
	// 环境异常一类（防御性兜底）
	if pricing.BillingMode == BillingModeFormula {
		bd := &CostBreakdown{
			InputTokens:         baseInputTokens,
			OutputTokens:        outputTokens,
			BillingMode:         pricing.BillingMode,
			PerRequestCount:     count,
			DiscountRatio:       pricing.DiscountRatio,
			TenantMultiplier:    pricing.TenantMultiplier,
			Currency:            pricing.Currency,
			CacheCreationTokens: cacheCreation5mTokens + cacheCreation1hTokens,
			CacheReadTokens:     cacheReadTokens,
		}
		fillCacheCreationBuckets(bd, cacheCreation5mTokens, cacheCreation1hTokens, 0, 0)
		compiled, err := formula.Compile(pricing.Formula)
		if err != nil {
			bd.FormulaError = err.Error()
			return bd
		}
		in := formula.FromUsage(baseInputTokens, outputTokens, cacheReadTokens, cacheCreation5mTokens, cacheCreation1hTokens, usage)
		in.ImageCount = count
		in.Eval = ec
		detail, err := formula.RunDetail(compiled, in)
		if err != nil {
			bd.FormulaError = err.Error()
			return bd
		}
		factor := detail.Factor
		bd.FormulaFactor = factor
		bd.RequestRules = detail.Rules
		bd.FormulaDetail = detail
		mul := NewFromFloat(pricing.TenantMultiplier).Mul(NewFromFloat(effectiveTimeMultiplier(pricing)))
		totalD := NewFromFloat(factor).Div(decimal.NewFromInt(1_000_000)).Mul(mul)
		bd.BaseCost = InexactFloat64(RoundMoney(NewFromFloat(factor).Div(decimal.NewFromInt(1_000_000))))
		bd.TotalCost = InexactFloat64(RoundMoney(totalD))
		return bd
	}

	// 基础输入费用（已改为 decimal）
	// 阶梯档位由完整输入长度决定，包括单独计价的缓存 token。
	tierInputTokens := baseInputTokens + cacheReadTokens + cacheCreation5mTokens + cacheCreation1hTokens
	baseInputCostD := computeInputCost(pricing, baseInputTokens, tierInputTokens)

	// 输出费用（已改为 decimal）
	outputCostD := computeOutputCost(pricing, outputTokens, tierInputTokens)

	// A8：token 成本链式计算（÷1e6 × 单价 × 租户倍率 × 时段乘数 + 各项求和）改用 decimal 精确运算，
	// 最终四舍五入到 10 位（NUMERIC(20,10)）再返回 float64，消除 float64 累计误差。
	million := decimal.NewFromInt(1_000_000)
	mul := NewFromFloat(pricing.TenantMultiplier).Mul(NewFromFloat(effectiveTimeMultiplier(pricing)))

	// 缓存价阶梯化：tiered 模式下三项缓存价均按命中档取价（档内未配置回退锚点），
	// 与输入/输出选档同一依据（tierInputTokens）；OpenAI cache_write 也随档计价
	cacheReadPrice, cacheCreation5mPrice, cacheCreation1hPrice := effectiveCachePrices(pricing, tierInputTokens)
	cacheReadCostD := decimal.NewFromInt(int64(cacheReadTokens)).Div(million).Mul(NewFromFloat(cacheReadPrice))

	// 缓存创建按 TTL 双桶分别计价：短桶（Claude 5m / GPT 30m）按基础价（≈1.25× 输入价），
	// 长桶（Claude 1h / GPT 12h）按命中档/锚点价（≈2~2.5×）。
	// 无 TTL 细分的 OpenAI cache_write 并入短桶（resolveTokenCounts 合并）
	cacheCreation5mCostD := decimal.NewFromInt(int64(cacheCreation5mTokens)).Div(million).Mul(NewFromFloat(cacheCreation5mPrice))
	cacheCreation1hCostD := decimal.NewFromInt(int64(cacheCreation1hTokens)).Div(million).Mul(NewFromFloat(cacheCreation1hPrice))
	cacheCreationCostD := cacheCreation5mCostD.Add(cacheCreation1hCostD)

	// 总费用 = (基础输入 + 输出 + cache各项) × 租户倍率
	subtotalD := baseInputCostD.Add(outputCostD).Add(cacheReadCostD).Add(cacheCreationCostD)
	totalCostD := subtotalD.Mul(mul)

	return &CostBreakdown{
		BaseCost:            InexactFloat64(RoundMoney(subtotalD)),
		InputCost:           InexactFloat64(RoundMoney(baseInputCostD.Mul(mul))),
		OutputCost:          InexactFloat64(RoundMoney(outputCostD.Mul(mul))),
		TotalCost:           InexactFloat64(RoundMoney(totalCostD)),
		InputTokens:         baseInputTokens,
		OutputTokens:        outputTokens,
		BillingMode:         pricing.BillingMode,
		PerRequestPrice:     pricing.PerRequestPrice,
		DiscountRatio:       pricing.DiscountRatio,
		TenantMultiplier:    pricing.TenantMultiplier,
		Currency:            pricing.Currency,
		CacheCreationTokens: cacheCreation5mTokens + cacheCreation1hTokens,
		CacheReadTokens:     cacheReadTokens,
		CacheCreationCost:   InexactFloat64(RoundMoney(cacheCreationCostD.Mul(mul))),
		CacheReadCost:       InexactFloat64(RoundMoney(cacheReadCostD.Mul(mul))),
		// TTL 分桶费用（已乘综合倍率，与 CacheCreationCost 口径一致；快照按桶展示）
		CacheCreation5mTokens: cacheCreation5mTokens,
		CacheCreation1hTokens: cacheCreation1hTokens,
		CacheCreation5mCost:   InexactFloat64(RoundMoney(cacheCreation5mCostD.Mul(mul))),
		CacheCreation1hCost:   InexactFloat64(RoundMoney(cacheCreation1hCostD.Mul(mul))),
	}
}

// applyToolSurcharge 计算工具调用附加费并叠加到费用明细（任何计费模式通用）。
//
// 计费规则（全额本位币口径，无积分/QuotaPerUnit 换算）：
//   - 逐工具取 usage.ToolCalls 次数，按 MaxBillableToolCallCount 钳制（防上游异常值天价账单）
//   - 单价经 ToolPriceResolver 查全局工具价格表（tool_pricing.go，支持模型前缀覆盖；
//     管理端配置值与种子折算后均为本位币），
//     price <= 0 / 非法值跳过（未配价 = 免费放行，非 fail-closed——与模型未配价语义不同）
//   - 分项费用独立计算：固定单价 × 次数（decimal 精算），任何乘数（租户/时段/参数倍率）
//     均不作用于工具费——上游对工具调用按次固定计费，平台按固定价原价收取，
//     倍率（折扣/促销）只作用于模型费用
//   - TotalCost += 附加费合计；BaseCost += 附加费小计（同额，无倍率差异）
//   - 明细按工具名排序写入 ToolItems（快照/摘要可复算：次数 × 单价 = 费用）
func applyToolSurcharge(bd *CostBreakdown, pricing *PricingResult, usage *rcommon.Usage, resolve ToolPriceResolver) {
	if bd == nil || pricing == nil || resolve == nil || usage == nil || len(usage.ToolCalls) == 0 {
		return
	}

	names := make([]string, 0, len(usage.ToolCalls))
	for name := range usage.ToolCalls {
		names = append(names, name)
	}
	sort.Strings(names) // map 迭代序不确定，排序保证明细与费用跨次一致

	var totalD decimal.Decimal
	for _, name := range names {
		count := usage.ToolCalls[name]
		if count <= 0 {
			continue
		}
		if count > MaxBillableToolCallCount {
			count = MaxBillableToolCallCount
		}
		price := resolve(name)
		if price <= 0 || math.IsNaN(price) || math.IsInf(price, 0) {
			continue
		}
		itemCostD := RoundMoney(NewFromFloat(price).Mul(NewFromFloat(float64(count))))
		bd.ToolItems = append(bd.ToolItems, ToolSurchargeItem{
			Name:      name,
			Count:     count,
			UnitPrice: price,
			Cost:      InexactFloat64(itemCostD),
		})
		totalD = totalD.Add(itemCostD)
	}
	if len(bd.ToolItems) == 0 {
		return
	}

	bd.ToolSurcharge = InexactFloat64(RoundMoney(totalD))
	bd.BaseCost = InexactFloat64(RoundMoney(NewFromFloat(bd.BaseCost).Add(totalD)))
	bd.TotalCost = InexactFloat64(RoundMoney(NewFromFloat(bd.TotalCost).Add(NewFromFloat(bd.ToolSurcharge))))
}

// fillCacheCreationBuckets 填充 CostBreakdown 的缓存创建 TTL 分桶字段（per_request 等
// 不经 token 计价路径的分支复用；cost5m/cost1h 传入已乘倍率的费用或 0）
func fillCacheCreationBuckets(bd *CostBreakdown, tokens5m, tokens1h int, cost5m, cost1h float64) {
	bd.CacheCreation5mTokens = tokens5m
	bd.CacheCreation1hTokens = tokens1h
	bd.CacheCreation5mCost = cost5m
	bd.CacheCreation1hCost = cost1h
}

// resolveTokenCounts 根据 usage 信息解析最终的 token 计数。
// 处理 cacheIncludedInPrompt 逻辑：如果 PromptTokens 包含 cache tokens，则扣减以避免重复计费。
// 缓存写入双桶（短 TTL = CachedCreation5mTokens / 长 TTL = CachedCreation1hTokens）：
// Claude 5m/1h 与 GPT 30m/12h 写入同构归一（OpenAI TTL 细分在 relay/common.NormalizeCacheWriteTTL
// 前置归一，此处无感知）；有细分时按桶分别计价，无细分时 Claude 旧协议 cached_creation 与
// OpenAI cache_write 合并取大（互斥协议报法，max 防御异常双报），全部按短桶基础价兜底（保守计费）。
// 返回：baseInput, output, cacheRead, cacheCreation5m, cacheCreation1h
func resolveTokenCounts(pricing *PricingResult, inputTokens, outputTokens int, usage *rcommon.Usage) (baseInput, output, cacheRead, cacheCreation5m, cacheCreation1h int) {
	baseInput = inputTokens
	output = outputTokens

	if usage != nil {
		if usage.PromptTokensDetails != nil {
			cacheRead = usage.PromptTokensDetails.CachedTokens
			// 优先使用 TTL 细分双桶（Claude 原生 / GPT 归一后）
			if usage.PromptTokensDetails.CachedCreation5mTokens > 0 || usage.PromptTokensDetails.CachedCreation1hTokens > 0 {
				cacheCreation5m = usage.PromptTokensDetails.CachedCreation5mTokens
				cacheCreation1h = usage.PromptTokensDetails.CachedCreation1hTokens
			} else {
				// 无 TTL 细分：Claude 旧协议 cached_creation 与 OpenAI cache_write 合并取大，
				// 全部按短桶基础价兜底（保守计费）
				cacheCreation5m = max(usage.PromptTokensDetails.CachedCreationTokens, usage.PromptTokensDetails.CacheWriteTokens)
			}
		}
		if usage.CacheIncludedInPrompt {
			baseInput = inputTokens - cacheRead - cacheCreation5m - cacheCreation1h
			if baseInput < 0 {
				baseInput = 0
			}
		}
	}
	return
}

// computeInputCost 计算输入费用（token 或 tiered 模式）
// 返回 decimal.Decimal 避免 float64 链式运算误差
func computeInputCost(pricing *PricingResult, tokens, tierInputTokens int) decimal.Decimal {
	if pricing.BillingMode == "tiered" && len(pricing.CustomTiers) > 0 {
		// 阶梯定价仍返回 float64，需要转换
		return NewFromFloat(calculateTieredCostFromTiersByInput(pricing.CustomTiers, tokens, tierInputTokens, true))
	}
	// token / 1M × 单价，全程 decimal 精确运算
	million := decimal.NewFromInt(1_000_000)
	return decimal.NewFromInt(int64(tokens)).Div(million).Mul(NewFromFloat(pricing.InputPrice))
}

// computeOutputCost 计算输出费用（token 或 tiered 模式）
// 返回 decimal.Decimal 避免 float64 链式运算误差
func computeOutputCost(pricing *PricingResult, tokens, tierInputTokens int) decimal.Decimal {
	if pricing.BillingMode == "tiered" && len(pricing.CustomTiers) > 0 {
		// 阶梯定价仍返回 float64，需要转换
		return NewFromFloat(calculateTieredCostFromTiersByInput(pricing.CustomTiers, tokens, tierInputTokens, false))
	}
	// token / 1M × 单价，全程 decimal 精确运算
	million := decimal.NewFromInt(1_000_000)
	return decimal.NewFromInt(int64(tokens)).Div(million).Mul(NewFromFloat(pricing.OutputPrice))
}

// CalculateCostWithUsage 计算实际费用（含 cache token 计费）
// 传入完整的 Usage 结构，支持 cache_creation / cache_read 等 token 的费用计算
func CalculateCostWithUsage(ctx context.Context, tenantID int64, modelName string, usage *rcommon.Usage) (*CostBreakdown, error) {
	if usage == nil {
		return nil, gerror.New("usage is nil")
	}

	pricing, err := GetModelPrice(ctx, tenantID, modelName)
	if err != nil {
		return nil, err
	}

	return computeCost(pricing, usage.PromptTokens, usage.CompletionTokens, usage, 1), nil
}

// CostBreakdown 费用明细
type CostBreakdown struct {
	BaseCost         float64 // 基础费用（应用租户折扣前）
	InputCost        float64
	OutputCost       float64
	TotalCost        float64 // 含折扣后的总费用
	InputTokens      int
	OutputTokens     int
	BillingMode      string
	PerRequestPrice  float64
	PerRequestCount  int // 按次计费张数（图片协议顶层 n），>1 时费用 = 单价 × 张数
	DiscountRatio    float64
	InputMultiplier  float64
	OutputMultiplier float64
	TenantMultiplier float64
	Currency         string

	// Cache token 费用
	CacheCreationTokens int
	CacheReadTokens     int
	CacheCreationCost   float64
	CacheReadCost       float64
	// 缓存创建 TTL 分桶（计费口径与观测快照共用；OpenAI cache_write 并入 5m 桶，
	// 无 TTL 细分的 Claude 旧协议报文同样全落 5m 桶，1h 恒 0）
	CacheCreation5mTokens int
	CacheCreation1hTokens int
	CacheCreation5mCost   float64
	CacheCreation1hCost   float64

	// TaskFacts 任务计费要素明细（仅任务结算路径填充：附加乘数清单、参数倍率命中、
	// 按秒命中明细），随快照留痕供账单复算；同步对话路径恒为 nil
	TaskFacts *TaskBillingFacts

	// 公式命中的价格系数（每 1M token 口径；billing_mode=formula 专用，快照展示用）
	FormulaFactor float64
	// 公式求值失败原因（非空 = TotalCost 无效，调用方须 fail-safe 按预扣额结算）
	FormulaError string
	// 请求规则命中表（formula 模式：header()/param()/时间条件倍率的埋点结果，
	// 随快照留痕供账单解释「本次请求命中了哪些倍率规则」）
	RequestRules []formula.RequestRuleTrace
	// FormulaDetail 公式求值完整结果（命中档位、变量取值、分项明细），与 FormulaFactor
	// 出自同一次求值——快照直接消费，不再事后重建变量环境
	FormulaDetail *formula.Result

	// 工具调用附加费（联网搜索/云端工具按次收费，叠加在任何计费模式之上）。
	// ToolItems 为逐工具明细（次数/单价/费用，随快照留痕），ToolSurcharge 为
	// 固定单价 × 次数的合计——独立计算，任何乘数（租户/时段/参数倍率）均不作用；
	// TotalCost 已含该值。渠道采集侧只如实计数（relay Usage.ToolCalls），
	// 未配价的工具不计费（免费，非 fail-closed）
	ToolSurcharge float64
	// ToolItems 工具附加费明细（按工具名排序，快照与摘要的计费解释依据）
	ToolItems []ToolSurchargeItem
}

// ToolSurchargeItem 单个工具的按次附加费明细（快照与账单解释的最小单元）
type ToolSurchargeItem struct {
	Name      string  `json:"name"`       // 工具计费 key（web_search / google_search / file_search ...）
	Count     int     `json:"count"`      // 计费次数（已按 MaxBillableToolCallCount 钳制）
	UnitPrice float64 `json:"unit_price"` // 每次调用单价（本位币，固定价不乘任何倍率）
	Cost      float64 `json:"cost"`       // 实际费用 = UnitPrice × Count
}

// EstimatePreDeductAmount 估算预扣金额
// 输出 token 估算：用户指定 max_tokens 时按其值（截断到模型上限）；未指定时按模型 max_output_tokens 上限。
// token/tiered 计费按「输入侧全额 + 输出侧最大输出费用 × preDeductOutputRatio」冻结（输出侧结算多退少补）；
// per_request/formula 仍按估算全额冻结（按次定价精确、公式无法拆分输入/输出侧）。
// 下限 0.001 本位币；未配置定价的模型 fail-closed 返回错误拒绝请求。
// count 为按次计费放大倍数（图片协议顶层 n），<=1 不放大；token 计费不受其影响（usage 已随 n 放大）。
// headers/body 为客户端原始请求（formula 模式请求规则探测用；时间函数基准取当前时刻，
// 与结算的 billAt≈受理时刻几乎重合，跨小时边界以结算为准不漂移）。
func EstimatePreDeductAmount(ctx context.Context, tenantID int64, modelName string, count, inputTokens, requestedMaxTokens int, isStream bool, headers http.Header, body []byte) (float64, error) {
	_ = isStream // 预留参数：估算逻辑不再区分流式/非流式，接口签名保持兼容
	if count < 1 {
		count = 1
	}
	pricing, err := GetModelPrice(ctx, tenantID, modelName)
	if err != nil {
		return 0, gerror.Wrapf(err, "estimate pre-deduct: get model price")
	}

	// fail-closed：未配置定价的模型直接拒绝，防止零价计费变成免费放行
	if err := validatePricingConfigured(pricing, modelName); err != nil {
		return 0, err
	}

	// 按次计费：单价 × 张数 × 租户乘数 × 时段乘数（与 computeCost 结算口径一致）
	if pricing.BillingMode == "per_request" {
		mult := NewFromFloat(pricing.TenantMultiplier).Mul(NewFromFloat(effectiveTimeMultiplier(pricing)))
		return InexactFloat64(NewFromFloat(pricing.PerRequestPrice).Mul(NewFromFloat(float64(count))).Mul(mult)), nil
	}

	// 表达式计费：p=请求估算输入、c=估算输出上限（口径与 token 模式一致），其余变量按 0。
	// 求值失败 fail-closed 拒绝请求（公式保存时已烟测，此处失败属环境异常）
	if pricing.BillingMode == BillingModeFormula {
		compiled, err := formula.Compile(pricing.Formula)
		if err != nil {
			return 0, gerror.Wrapf(err, "estimate pre-deduct: compile formula (model=%s)", modelName)
		}
		maxOutput := 4096
		if pricing.MaxOutputTokens > 0 {
			maxOutput = pricing.MaxOutputTokens
		}
		estimatedOutput := requestedMaxTokens
		if estimatedOutput <= 0 {
			estimatedOutput = int(float64(maxOutput) * 0.8)
			if estimatedOutput <= 0 {
				estimatedOutput = 4096
			}
		} else if estimatedOutput > maxOutput {
			estimatedOutput = maxOutput
		}
		in := formula.FormulaInput{
			BaseInputTokens: inputTokens,
			OutputTokens:    estimatedOutput,
			ImageCount:      count,
			Eval: &formula.EvalContext{
				At:       time.Now(),
				Location: pricingTimeLocation(ctx),
				Request:  ResolveFormulaRequest(compiled, headers, body),
			},
		}
		factor, _, err := formula.Run(compiled, in)
		if err != nil {
			return 0, gerror.Wrapf(rcommon.ErrBillingFormulaEval, "estimate pre-deduct: run formula (model=%s): %v", modelName, err)
		}
		mul := NewFromFloat(pricing.TenantMultiplier).Mul(NewFromFloat(effectiveTimeMultiplier(pricing)))
		total := InexactFloat64(RoundMoney(NewFromFloat(factor).Div(decimal.NewFromInt(1_000_000)).Mul(mul)))
		if total < 0.001 {
			return 0.001, nil
		}
		return math.Ceil(total*1000000) / 1000000, nil
	}

	// Token 计费：估算输出上限。
	// max_output_tokens 已随 GetModelPrice 的 600s 定价缓存一起取出，
	// 不再单独查 mdl_models（原实现每请求一条无缓存 SQL，高并发下是纯浪费）。
	// 为 0（模型未设置，或旧缓存条目缺此字段）时按 4096 兜底。
	maxOutput := 4096
	if pricing.MaxOutputTokens > 0 {
		maxOutput = pricing.MaxOutputTokens
	}

	estimatedOutput := requestedMaxTokens
	if estimatedOutput <= 0 {
		// 未传 max_tokens：按模型上限估最大输出费用，冻结比例见 preDeductOutputRatio
		estimatedOutput = maxOutput
		if estimatedOutput <= 0 {
			estimatedOutput = 4096
		}
	} else if estimatedOutput > maxOutput {
		// 用户传入超模型上限的 max_tokens：按模型上限截断，避免过度冻结
		estimatedOutput = maxOutput
	}

	breakdown, err := CalculateCost(ctx, tenantID, modelName, inputTokens, estimatedOutput)
	if err != nil {
		return 0, gerror.Wrapf(err, "estimate pre-deduct: calculate cost")
	}

	total := estimateTokenModePreDeduct(breakdown)
	if total < 0.001 {
		return 0.001, nil
	}

	return math.Ceil(total*1000000) / 1000000, nil
}

// preDeductOutputRatio token/tiered 计费预扣的输出侧冻结比例。
// 预扣只需覆盖输入侧全额 + 输出侧最大输出费用的 20%：输入侧在受理时已确定、全额冻结无争议；
// 输出侧实际用量远低于上限是常态，全额冻结会把高输出价/大 max_output_tokens 模型的单笔
// 预扣推高到余额量级，误报「余额不足」。输出侧差额由结算多退少补；余额充足的文本请求
// 另有信任旁路（PreDeductWithTrust）完全不冻结。
const preDeductOutputRatio = 0.2

// estimateTokenModePreDeduct token/tiered 模式的预扣组合：输入侧全额 + 输出侧 × preDeductOutputRatio。
// breakdown.InputCost / OutputCost 均已含租户×时段乘数（computeCost 链路）；
// 估算场景 usage=nil，缓存项恒为 0，Input+Output 即全部费用项。纯函数便于单测。
func estimateTokenModePreDeduct(breakdown *CostBreakdown) float64 {
	return InexactFloat64(RoundMoney(
		NewFromFloat(breakdown.InputCost).
			Add(NewFromFloat(breakdown.OutputCost).Mul(NewFromFloat(preDeductOutputRatio)))))
}

// validatePricingConfigured 校验模型定价有效性（fail-closed）。
// 未配置定价的模型不得放行：零价会让预扣/结算全部为 0，等同免费使用。
// 允许只配 OutputPrice（输入免费）或只配含正价的自定义/平台阶梯（CustomTiers）的合法场景。
func validatePricingConfigured(pricing *PricingResult, modelName string) error {
	switch pricing.BillingMode {
	case "per_request":
		if pricing.PerRequestPrice <= 0 {
			return gerror.Wrapf(rcommon.ErrModelPricingNotConfigured, "model=%s (per_request price not set)", modelName)
		}
	case BillingModeSpecial, "per_second":
		if LookupPerSecondPrice(pricing.PerSecondPrices, perSecondWildcard) <= 0 {
			return gerror.Wrapf(rcommon.ErrModelPricingNotConfigured, "model=%s (%s prices not set)", modelName, pricing.BillingMode)
		}
	case BillingModeFormula:
		// 公式可编译即视为已配置（合法公式烟测保证至少一组向量产出非负系数；
		// 免费公式如 "0" 是管理员的显式意图，不视为未配价）
		if pricing.Formula == "" {
			return gerror.Wrapf(rcommon.ErrModelPricingNotConfigured, "model=%s (formula not set)", modelName)
		}
		if _, err := formula.Compile(pricing.Formula); err != nil {
			return gerror.Wrapf(rcommon.ErrModelPricingNotConfigured, "model=%s (formula invalid: %v)", modelName, err)
		}
	default: // token / tiered
		if pricing.InputPrice <= 0 && pricing.OutputPrice <= 0 && !tiersHavePrice(pricing.CustomTiers) {
			return gerror.Wrapf(rcommon.ErrModelPricingNotConfigured, "model=%s", modelName)
		}
	}
	return nil
}

// PricingItemInput BuildPricingBlob 的输入项（管理端 SetModelPricing / 模型导入共用，
// 与 api/admin/v1.PricingItem 字段一一对应但避免 billing 反向依赖 api 层）
type PricingItemInput struct {
	BillingMode          string
	MinTokens            int64
	MaxTokens            *int64
	InputPrice           float64
	OutputPrice          float64
	PerRequestPrice      *float64
	CacheReadPrice       float64
	CacheCreationPrice   float64
	CacheCreation1hPrice float64 // 1h TTL 缓存创建价；0=未配置（计费按基准价 ×1.6 推导）
	PerSecondPrices      map[string]float64
	Formula              string // 计费公式原文（仅 formula 模式；保存时强制烟测）
	FormulaRules         string // 请求规则表达式（仅 formula 模式；与基础公式正交相乘）
}

// BuildPricingBlob 从全量替换语义的定价项列表构造 pricing JSONB（按 billing_mode 单模式存储）。
// 校验规则（设计文档 3.4）：金额非负；per_second 矩阵非空且至少一档正价（建议配 "*" 兜底），
// 仅允许单锚点行；tiered 阶梯按 min_tokens 升序整理。
func BuildPricingBlob(items []PricingItemInput) (*PricingBlob, error) {
	if len(items) == 0 {
		return &PricingBlob{}, nil
	}
	mode := items[0].BillingMode
	anchor := items[0]

	switch mode {
	case BillingModeFormula:
		// 表达式计费：单锚点行 + 公式烟测（编译 + 预置向量非负有限），
		// 防错配公式上线后全站该模型计费异常。基础公式与请求规则分别烟测后
		// 再组合烟测（组合后的乘法结构/三目嵌套是新语法形态，须独立验证）
		if len(items) > 1 {
			return nil, gerror.Newf("formula 计费模式只允许一行定价（公式）")
		}
		if anchor.MinTokens != 0 {
			return nil, gerror.Newf("formula 计费模式要求 min_tokens=0 的定价行")
		}
		if strings.TrimSpace(anchor.Formula) == "" {
			return nil, gerror.New("formula 计费模式要求填写计费公式")
		}
		if err := formula.SmokeTest(anchor.Formula); err != nil {
			return nil, gerror.Wrapf(err, "计费公式烟测未通过")
		}
		f := strings.TrimSpace(anchor.Formula)
		r := strings.TrimSpace(anchor.FormulaRules)
		if r != "" {
			// 请求规则单独烟测：空请求/任意时刻向量下非负（规则本身是完整可求值表达式）
			if err := formula.SmokeTest(r); err != nil {
				return nil, gerror.Wrapf(err, "请求规则烟测未通过")
			}
			if err := formula.SmokeTest(EffectiveFormula(f, r)); err != nil {
				return nil, gerror.Wrapf(err, "公式 × 请求规则组合烟测未通过")
			}
		}
		blob := &PricingBlob{Formula: &f}
		if r != "" {
			blob.FormulaRules = &r
		}
		return blob, nil

	case BillingModeSpecial, "per_second":
		if len(items) > 1 {
			return nil, gerror.Newf("%s 计费模式只允许一行定价（分辨率矩阵）", mode)
		}
		if anchor.MinTokens != 0 {
			return nil, gerror.Newf("%s 计费模式要求 min_tokens=0 的定价行", mode)
		}
		if len(anchor.PerSecondPrices) == 0 {
			return nil, gerror.Newf("%s 计费模式要求配置分辨率单价矩阵（per_second_prices）", mode)
		}
		hasPositive := false
		for spec, price := range anchor.PerSecondPrices {
			if spec == "" {
				return nil, gerror.New("per_second_prices 存在空规格键")
			}
			if price < 0 {
				return nil, gerror.Newf("per_second_prices[%s] 单价为负数", spec)
			}
			if price > 0 {
				hasPositive = true
			}
		}
		if !hasPositive {
			return nil, gerror.New("per_second_prices 至少需要一档正价（建议额外配置 \"*\" 兜底价）")
		}
		return &PricingBlob{Unit: "second", Prices: anchor.PerSecondPrices}, nil

	case "per_request":
		blob := &PricingBlob{}
		if anchor.PerRequestPrice != nil {
			blob.Price = anchor.PerRequestPrice
		}
		return blob, nil

	case "tiered":
		blob := &PricingBlob{
			Tiers:                make([]PricingTierRow, 0, len(items)),
			CacheReadPrice:       positivePtr(anchor.CacheReadPrice),
			CacheCreationPrice:   positivePtr(anchor.CacheCreationPrice),
			CacheCreation1hPrice: positivePtr(anchor.CacheCreation1hPrice),
		}
		for _, item := range items {
			blob.Tiers = append(blob.Tiers, PricingTierRow{
				MinTokens:            item.MinTokens,
				MaxTokens:            item.MaxTokens,
				InputPrice:           item.InputPrice,
				OutputPrice:          item.OutputPrice,
				CacheReadPrice:       positivePtr(item.CacheReadPrice),
				CacheCreationPrice:   positivePtr(item.CacheCreationPrice),
				CacheCreation1hPrice: positivePtr(item.CacheCreation1hPrice),
			})
		}
		return blob, nil

	default: // token
		return &PricingBlob{
			InputPrice:           positivePtr(anchor.InputPrice),
			OutputPrice:          positivePtr(anchor.OutputPrice),
			CacheReadPrice:       positivePtr(anchor.CacheReadPrice),
			CacheCreationPrice:   positivePtr(anchor.CacheCreationPrice),
			CacheCreation1hPrice: positivePtr(anchor.CacheCreation1hPrice),
		}, nil
	}
}

// positivePtr 正值取指针（0/负值返回 nil，JSONB 中省略该键由旧列兜底语义对齐）
func positivePtr(v float64) *float64 {
	if v > 0 {
		return &v
	}
	return nil
}

// resolveCacheCreation1hPrice 1h TTL 缓存创建价：显式配置优先（pricing JSONB
// cache_creation_1h_price，管理员自定义场景），缺省按 5m 基准价 ×1.6 推导
// （官方 1h=2× 输入价、5m=1.25×，2÷1.25=1.6；非 1.25× 定价的第三方渠道可显式配置覆盖）
func resolveCacheCreation1hPrice(base float64, explicit *float64) float64 {
	if explicit != nil && *explicit > 0 {
		return *explicit
	}
	return base * 1.6
}

// TimeSegmentsEmpty 时段配置是否为空（nil 或空切片——平台侧两者等价，均视为未配置）
func (b *PricingBlob) TimeSegmentsEmpty() bool {
	return b == nil || b.TimeSegments == nil || len(*b.TimeSegments) == 0
}

// ParamMultipliersEmpty 参数倍率配置是否为空（nil 或空切片）
func (b *PricingBlob) ParamMultipliersEmpty() bool {
	return b == nil || b.ParamMultipliers == nil || len(*b.ParamMultipliers) == 0
}

// HasAnyOverride blob 是否携带任一租户覆盖键（GetModelPriceAt 整源兜底判定：
// 无任何覆盖键时回退旧扁平列链）。注意 time_segments/param_multipliers 的
// 非-nil 空切片（显式关闭）也算覆盖
func (b *PricingBlob) HasAnyOverride() bool {
	if b == nil {
		return false
	}
	return b.InputPrice != nil || b.OutputPrice != nil || b.CacheReadPrice != nil ||
		b.CacheCreationPrice != nil || b.CacheCreation1hPrice != nil ||
		b.Price != nil || b.BillingMode != nil ||
		len(b.Tiers) > 0 || len(b.Prices) > 0 ||
		b.TimeSegments != nil || b.ParamMultipliers != nil
}

// HasPriceOverride blob 是否携带价格类覆盖键（五价/按次/阶梯/按秒矩阵，键存在即算，
// 与前端 blobHasPriceKey 同口径）。时段/参数倍率/模式键不算价格
func (b *PricingBlob) HasPriceOverride() bool {
	if b == nil {
		return false
	}
	return b.InputPrice != nil || b.OutputPrice != nil || b.CacheReadPrice != nil ||
		b.CacheCreationPrice != nil || b.CacheCreation1hPrice != nil || b.Price != nil ||
		len(b.Tiers) > 0 || len(b.Prices) > 0
}

// ValidateTenantPricingBlob 租户定价覆盖 blob 写侧校验（定价方式三态互斥的 API 层防线）。
// 规则：
//   - 白名单：scheme/scheme_config/formula/formula_rules/unit 为平台运营键，租户禁写
//   - 互斥：定价方式三态（继承/打折/专属价）——价格键与显式折扣并存拒绝
//     （防 API 直写绕过 UI 产生「专属价再打折」的歧义配置）
//   - 结构：价格键非负、billing_mode 仅 token/tiered/per_request、
//     per_second 矩阵非空时至少一档正价（对齐平台 BuildPricingBlob 规则）
func ValidateTenantPricingBlob(blob *PricingBlob, discountRatio *float64) error {
	if blob == nil {
		return nil
	}
	if blob.Scheme != "" || blob.SchemeConfig != nil {
		return gerror.New("租户定价不可覆盖计费方案（scheme）")
	}
	if blob.Formula != nil || blob.FormulaRules != nil {
		return gerror.New("租户定价不可覆盖计费公式（formula）")
	}
	if blob.Unit != "" {
		return gerror.New("租户定价不可覆盖计费单位（unit）")
	}
	if blob.BillingMode != nil && *blob.BillingMode != "" {
		switch *blob.BillingMode {
		case "token", "tiered", "per_request":
		default:
			return gerror.Newf("计费模式覆盖仅支持 token/tiered/per_request，不支持 %q", *blob.BillingMode)
		}
	}

	priceKeys := map[string]float64{}
	if blob.InputPrice != nil {
		priceKeys["input_price"] = *blob.InputPrice
	}
	if blob.OutputPrice != nil {
		priceKeys["output_price"] = *blob.OutputPrice
	}
	if blob.CacheReadPrice != nil {
		priceKeys["cache_read_price"] = *blob.CacheReadPrice
	}
	if blob.CacheCreationPrice != nil {
		priceKeys["cache_creation_price"] = *blob.CacheCreationPrice
	}
	if blob.CacheCreation1hPrice != nil {
		priceKeys["cache_creation_1h_price"] = *blob.CacheCreation1hPrice
	}
	if blob.Price != nil {
		priceKeys["price"] = *blob.Price
	}
	for key, v := range priceKeys {
		if v < 0 {
			return gerror.Newf("定价键 %s 为负数", key)
		}
	}
	hasPriceKey := len(priceKeys) > 0 || len(blob.Tiers) > 0
	if hasPriceKey && discountRatio != nil {
		return gerror.New("定价方式互斥：专属价（一口价）与折扣不可同时配置，请二选一")
	}

	if len(blob.Prices) > 0 {
		hasPositive := false
		for spec, price := range blob.Prices {
			if spec == "" {
				return gerror.New("按秒矩阵存在空规格键")
			}
			if price < 0 {
				return gerror.Newf("按秒矩阵[%s]单价为负数", spec)
			}
			if price > 0 {
				hasPositive = true
			}
		}
		if !hasPositive {
			return gerror.New("按秒矩阵至少需要一档正价（建议额外配置 \"*\" 兜底价）")
		}
	}
	for i, tier := range blob.Tiers {
		if tier.InputPrice < 0 || tier.OutputPrice < 0 {
			return gerror.Newf("阶梯第 %d 档价格为负数", i+1)
		}
		if tier.MinTokens < 0 {
			return gerror.Newf("阶梯第 %d 档 min_tokens 为负数", i+1)
		}
	}
	return nil
}

// ParsePricingBlob 解析 mdl_pricing.pricing JSONB（管理端/租户端展示路径复用）。
// 空串/null/解析失败返回 nil，调用方按未配价处理。
func ParsePricingBlob(raw string) *PricingBlob {
	if raw == "" || raw == "null" {
		return nil
	}
	blob := &PricingBlob{}
	if err := json.Unmarshal([]byte(raw), blob); err != nil {
		return nil
	}
	return blob
}

// PricingBlob mdl_pricing.pricing JSONB 的内存形态（按 billing_mode 单模式存储，单一真相）。
// 设计约束（docs/模型定价存储JSON化与按秒计费设计.md）：
//   - 数值一律 float64 number（禁止 decimal 直接 marshal 进 JSONB——会变带引号字符串）；
//   - time_segments 并入顶层（横切所有模式）；
//   - 租户覆盖分两层：价格类走 mdl_tenant_models 扁平列；按秒矩阵/时段/参数倍率走
//     custom_pricing 覆盖补丁（见 TenantPricingPatch），覆盖矩阵后折扣不再叠加（一口价）。
type PricingBlob struct {
	// token 模式
	InputPrice           *float64 `json:"input_price,omitempty"`
	OutputPrice          *float64 `json:"output_price,omitempty"`
	CacheReadPrice       *float64 `json:"cache_read_price,omitempty"`
	CacheCreationPrice   *float64 `json:"cache_creation_price,omitempty"`
	CacheCreation1hPrice *float64 `json:"cache_creation_1h_price,omitempty"` // 1h TTL 缓存创建价；缺省按基准价 ×1.6 推导（官方 2×÷1.25×）
	// tiered 模式：档位数组（min_tokens 升序，最后一档 max_tokens 可为 null）
	Tiers []PricingTierRow `json:"tiers,omitempty"`
	// per_request 模式
	Price *float64 `json:"price,omitempty"`
	// per_second 模式：规格 → 每秒单价矩阵，"*" 为兜底价
	Unit   string             `json:"unit,omitempty"`
	Prices map[string]float64 `json:"prices,omitempty"`
	// 横切：时段定价（指针形态表达三态：nil/缺失=未配置（继承平台）；空切片=显式关闭
	// 平台配置（仅租户覆盖语义）；非空=生效配置。平台侧空与未配置等价，len 判断不变）
	TimeSegments *[]TimeSegment `json:"time_segments,omitempty"`
	// 横切：参数倍率（按归一化任务体参数匹配，命中规则连乘；所有计费模式共享）。
	// 指针形态同 TimeSegments
	ParamMultipliers *[]ParamRule `json:"param_multipliers,omitempty"`
	// 租户覆盖专用键：覆盖计费模式（平台写侧禁写——平台模式在 mdl_pricing.billing_mode
	// 列；平台 pricing JSONB 恒不含此键）。读侧守卫：平台 formula/special 模式下忽略
	BillingMode *string `json:"billing_mode,omitempty"`
	// 计费方案：特殊计费模型声明引用的方案名（空 = generic 通用引擎），
	// 前端按此字段分发定价编辑器。导出格式不含该字段（特殊方案定价不随导入导出迁移）
	Scheme string `json:"scheme,omitempty"`
	// 方案私有配置（不透明容器）：schema 由方案实现自定义并自行解析校验，
	// 引擎与通用编辑器不理解其内容，防止主干结构随方案膨胀
	SchemeConfig json.RawMessage `json:"scheme_config,omitempty"`
	// formula 模式：计费公式原文（billing/formula 包语法）。保存时强制烟测
	Formula *string `json:"formula,omitempty"`
	// formula 模式：请求规则表达式（header()/param()/时间条件倍率，与基础公式
	// 正交相乘，组合见 EffectiveFormula）。保存时与基础公式分别烟测后再组合烟测
	FormulaRules *string `json:"formula_rules,omitempty"`
}

// tiersHavePrice 阶梯数组中是否存在任一档正价（输入或输出）。
// 平台阶梯兜底后 CustomTiers 可能恒非空，全 0 价阶梯不得视为「已配置定价」放行
func tiersHavePrice(tiers []PricingTierRow) bool {
	for _, tier := range tiers {
		if tier.InputPrice > 0 || tier.OutputPrice > 0 {
			return true
		}
	}
	return false
}

// PricingTierRow 定价阶梯行（绝对价格）。
// 逐档缓存价为可选键（omitempty，旧数据缺键 unmarshal 为 nil，无需迁移）：
// 编辑器逐档缓存价落库于此，tiered 模式下三项缓存价均按命中档生效（见 effectiveCachePrices），
// 档内未配置回退 blob 顶层锚点缓存价（锚点 = BuildPricingBlob 的首档）
type PricingTierRow struct {
	MinTokens            int64    `json:"min_tokens"`
	MaxTokens            *int64   `json:"max_tokens"`
	InputPrice           float64  `json:"input_price"`
	OutputPrice          float64  `json:"output_price"`
	CacheReadPrice       *float64 `json:"cache_read_price,omitempty"`
	CacheCreationPrice   *float64 `json:"cache_creation_price,omitempty"`
	CacheCreation1hPrice *float64 `json:"cache_creation_1h_price,omitempty"`
}

// effectiveTimeMultiplier 时段乘数归一化：0/负值视为 1.0。
// 兜底两类场景：升级部署后 Redis L2 缓存中的旧定价条目（无该字段）、手工构造的零值 PricingResult。
// 计费系统 fail-safe 原则：时段字段缺失不得把费用清零。
func effectiveTimeMultiplier(p *PricingResult) float64 {
	if p.TimeMultiplier <= 0 {
		return 1.0
	}
	return p.TimeMultiplier
}

// hitTierFor 按完整输入长度命中阶梯档位，命中规则与 calculateTieredCostFromTiersByInput 一致：
// min_tokens <= tierInputTokens 的档中 min_tokens 最大者，同 min_tokens 时数组靠后者胜。
// 无任何匹配档（空数组）返回 nil。
func hitTierFor(tiers []PricingTierRow, tierInputTokens int) *PricingTierRow {
	var hit *PricingTierRow
	hitMin := int64(-1)
	for i := range tiers {
		tier := &tiers[i]
		if int64(tierInputTokens) >= tier.MinTokens && tier.MinTokens >= hitMin {
			hitMin = tier.MinTokens
			hit = tier
		}
	}
	return hit
}

// stripTierCacheAnchors 平台阶梯兜底时的档内缓存价剥离（租户重定缓存价锚点语义）：
// 租户覆盖了缓存读价 / 创建价任一键 = 重定该价格体系锚点，平台档内的对应缓存价
// 相对旧锚点配置，新锚点下无意义——剥离后 effectiveCachePrices 档内键缺失回退到
// （已含租户覆盖的）锚点价。创建体系 5m 基准与显式 1h 任一覆盖即整体系重定（与
// 锚点级「重定 5m 基准价丢弃平台显式 1h 价」同构）。返回新切片，不改入参
func stripTierCacheAnchors(tiers []PricingTierRow, read, write bool) []PricingTierRow {
	if len(tiers) == 0 || (!read && !write) {
		return tiers
	}
	stripped := make([]PricingTierRow, len(tiers))
	copy(stripped, tiers)
	for i := range stripped {
		if read {
			stripped[i].CacheReadPrice = nil
		}
		if write {
			stripped[i].CacheCreationPrice = nil
			stripped[i].CacheCreation1hPrice = nil
		}
	}
	return stripped
}

// effectiveCachePrices 结算用缓存价三元组（读取 / 5m 创建 / 1h 创建）：
// tiered 且配置了档位时，三项缓存价均按命中档取价（tierInputTokens 与输入/输出选档同一依据），
// 档内未配置（nil/0）回退锚点，保证存量阶梯数据（档内无缓存键）价格口径不变、
// 缓存费用不会静默变免费。其余计费模式直接返回锚点价。
func effectiveCachePrices(pricing *PricingResult, tierInputTokens int) (read, creation5m, creation1h float64) {
	read = pricing.CacheReadPrice
	creation5m = pricing.CacheCreation5mPrice
	creation1h = pricing.CacheCreation1hPrice
	if pricing.BillingMode != "tiered" || len(pricing.CustomTiers) == 0 {
		return
	}
	if tier := hitTierFor(pricing.CustomTiers, tierInputTokens); tier != nil {
		if tier.CacheReadPrice != nil && *tier.CacheReadPrice > 0 {
			read = *tier.CacheReadPrice
		}
		if tier.CacheCreationPrice != nil && *tier.CacheCreationPrice > 0 {
			creation5m = *tier.CacheCreationPrice
			// 档内重定 5m 基准价 = 重定本档整套创建价格体系：1h 未显式配置时按本档
			// 5m ×1.6 推导（锚点 1h 价相对新档基准无意义，与租户重定基准价时丢弃
			// 平台显式 1h 价的语义同构），否则长桶写入按锚点价计费会低估
			creation1h = resolveCacheCreation1hPrice(*tier.CacheCreationPrice, tier.CacheCreation1hPrice)
		}
		if tier.CacheCreation1hPrice != nil && *tier.CacheCreation1hPrice > 0 {
			creation1h = *tier.CacheCreation1hPrice
		}
	}
	return
}

// calculateTieredCostFromTiers 兼容包装：选档依据 = 计费数量自身（tokens 双写）。
// 生产路径已全部改走 calculateTieredCostFromTiersByInput（按完整输入长度选档），本函数仅存量单测使用。
func calculateTieredCostFromTiers(tiers []PricingTierRow, tokens int, isInput bool) float64 {
	return calculateTieredCostFromTiersByInput(tiers, tokens, tokens, isInput)
}

// calculateTieredCostFromTiersByInput 按「选档依据与计费数量分离」计算阶梯费用
// （租户自定义阶梯或平台阶梯共用；平台阶梯随 GetModelPrice 加载进 PricingResult.CustomTiers，走 600s 定价缓存）：
// 用完整输入长度（tierInputTokens，含单独计价的缓存 token）命中唯一档位，
// 输入与输出费用各自按实际计费 token 数（tokens）× 命中档单价计算。
//
// 计费语义：全量按命中档单价（对齐上游长上下文定价口径，如 Gemini >200K / gpt-4.1 >32K 时
// 输入输出单价都随 prompt 总长度跳档，与输出长度无关），而非分段累进
// （分段累进只有超出部分按新档价，长上下文场景会显著少收费）。
// 命中规则：min_tokens <= tierInputTokens 的档中 min_tokens 最大者（区间语义 [min_tokens, max_tokens)，
// tierInputTokens 恰好等于某档 min_tokens 时命中该档）；零价档同样参与命中（免费档语义）。
// 不依赖数组存储顺序（BuildPricingBlob 未排序），同 min_tokens 时数组靠后者胜（退化档被后档覆盖）
func calculateTieredCostFromTiersByInput(tiers []PricingTierRow, tokens, tierInputTokens int, isInput bool) float64 {
	if tokens <= 0 || len(tiers) == 0 {
		return 0
	}

	// 输入和输出价格都按完整输入长度选择档位。
	price := 0.0
	hitMin := int64(-1)
	for _, tier := range tiers {
		if int64(tierInputTokens) >= tier.MinTokens && tier.MinTokens >= hitMin {
			hitMin = tier.MinTokens
			if isInput {
				price = tier.InputPrice
			} else {
				price = tier.OutputPrice
			}
		}
	}

	// 全量 token × 命中档单价：tokens ÷ 1M × price，decimal 精确计算
	million := decimal.NewFromInt(1_000_000)
	totalCostD := decimal.NewFromInt(int64(tokens)).Div(million).Mul(NewFromFloat(price))
	return InexactFloat64(RoundMoney(totalCostD))
}
