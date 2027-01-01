<script setup lang="ts">
import type { Component } from 'vue'
import { ref, reactive, watch, computed } from 'vue'
import { Message } from '@arco-design/web-vue'
import { I18nT } from 'vue-i18n'
import { IconCloudDownload, IconRefresh } from '@arco-design/web-vue/es/icon'
import request from '@/utils/request'
import { displayCurrency, currencySymbol, formatBilling, cnyToUsd } from '@/composables/useCurrency'
import PricingTimeSegmentsEditor, {
	type TimeSegmentRow,
	type SegmentPreviewBase,
	timeSegmentRowsFromAPI,
	timeSegmentPayloadFrom,
} from './PricingTimeSegmentsEditor.vue'
import PricingParamRulesEditor, { type ParamRuleRow, paramRuleRowsFromAPI, paramRulePayloadFrom } from './PricingParamRulesEditor.vue'
import PerSecondMatrixEditor, {
	type PerSecondRow,
	perSecondRowsFromAPI,
	perSecondPayloadFrom,
	perSecondBasePriceOf,
} from './PerSecondMatrixEditor.vue'
import FormulaPricingEditor from './FormulaPricingEditor.vue'
import { availableSchemeOptions, resolvePricingSchemeEditor } from './pricingSchemeEditors'
import { tr } from '@/i18n'

// 本位币符号：定价输入控件后缀跟随本位币，输入值仍为 bil 层存储原值不折算

const props = defineProps<{
	visible: boolean
	modelId: number | null
	modelIdStr: string
}>()

const emit = defineEmits<{
	'update:visible': [value: boolean]
	saved: []
}>()

// ============================================================
// Pricing Editor State
// ============================================================
const editorLoading = ref(false)
const editorSaving = ref(false)
const editorBillingMode = ref('token')
const editorItems = reactive<any[]>([])

// 计费面板模式：generic = 通用引擎表单；特殊方案名 = 专属编辑器（契约见 pricingSchemeEditors.ts）。
// 模式下拉位于 footer 左下角，特殊选项按模型编码前缀白名单过滤（仅特定模型可选）
const panelMode = ref<string>('generic')
const schemeConfigData = ref<any>(null)
const schemeEditorRef = ref<any>()

// 当前模型可用的特殊计费选项（模型名不命中任何前缀时为空，footer 不显示下拉）
const schemeOptions = computed(() => availableSchemeOptions(props.modelIdStr))

// 当前模式命中的特殊编辑器组件（generic 或未登记方案返回 null = 用通用表单）
const activeSchemeEditor = computed<Component | null>(() =>
	panelMode.value === 'generic' ? null : resolvePricingSchemeEditor(panelMode.value),
)

// 展示字段（挂锚点行：内部备注 + 对外营销文案）
const editorPriceNote = ref('')
const editorDiscountLabel = ref('')
const editorPriceChangeNote = ref('')

const billingModeOptions = [
	{ label: tr('ai.pricing.modeToken'), value: 'token' },
	{ label: tr('ai.pricing.modePerRequest'), value: 'per_request' },
	{ label: tr('ai.pricing.modeTiered'), value: 'tiered' },
	{ label: tr('ai.pricing.modePerSecond'), value: 'per_second' },
	{ label: tr('ai.pricing.modeFormula'), value: 'formula' },
]

// 表达式计费（formula）：公式文本与编辑器引用（保存前调编辑器自治校验）
const formulaText = ref('')
// 请求规则表达式（header()/param()/时间条件倍率，与基础公式正交相乘）
const formulaRulesText = ref('')
const formulaEditorRef = ref<InstanceType<typeof FormulaPricingEditor>>()

function createEmptyItem(mode: string) {
	return {
		billing_mode: mode,
		min_tokens: 0,
		max_tokens: null,
		input_price: 0,
		output_price: 0,
		per_request_price: null,
		cache_read_price: 0,
		cache_creation_price: 0,
		cache_creation_1h_price: 0,
		per_second_prices: null as Record<string, number> | null,
	}
}

// ============================================================
// Per-Second Mode（按秒计费：分辨率规格 × 每秒单价矩阵）
// 行编辑/校验/基准价逻辑在 PerSecondMatrixEditor 组件前置块（平台与租户覆盖共用）
// ============================================================
const perSecondRows = reactive<PerSecondRow[]>([])

// 回显：后端 map → 行编辑器（单价同样按价格精度归一）
function loadPerSecondPrices(prices: Record<string, number> | null | undefined) {
	perSecondRows.length = 0
	perSecondRows.push(...perSecondRowsFromAPI(prices).map((r) => ({ ...r, price: normPrice(r.price) })))
}

// 主定价按秒矩阵：校验失败 Message 提示并返回 null
function buildPerSecondPrices(): Record<string, number> | null {
	const result = perSecondPayloadFrom(perSecondRows, true)
	if (result.map === null) {
		if (result.error) Message.warning(result.error)
		return null
	}
	return result.map
}

// 时段预览基准价：优先 * 兜底价，否则矩阵最低正价
function perSecondBasePrice(): number {
	return perSecondBasePriceOf(perSecondRows)
}

function resetEditorDefaults() {
	editorBillingMode.value = 'token'
	editorItems.length = 0
	editorItems.push(createEmptyItem('token'))
	formulaText.value = ''
	formulaRulesText.value = ''
	perSecondRows.length = 0
	paramRules.length = 0
	editorTimeSegments.length = 0
	timePricingEnabled.value = false
	paramEditorRef.value?.resetParamRules()
	editorPriceNote.value = ''
	editorDiscountLabel.value = ''
	editorPriceChangeNote.value = ''
	resetOfficialPricing()
	officialDiscountPercent.value = 100
}

// ============================================================
// Official Pricing Fetch（数据源参考价：官方价二层弹窗内懒加载）
// ============================================================
const officialLoading = ref(false)
const officialData = ref<any>(null)
const officialError = ref('')
const officialModalVisible = ref(false)

const officialSourceMeta: Record<string, { label: string; color: string }> = {
	litellm: { label: 'LiteLLM', color: 'arcoblue' },
	'models.dev': { label: 'models.dev', color: 'green' },
	basellm: { label: 'BaseLLM', color: 'orange' },
	openrouter: { label: 'OpenRouter', color: 'purple' },
}

function getOfficialSourceMeta(source: string) {
	return officialSourceMeta[source] || { label: source, color: 'gray' }
}

// 官方数据源价格恒为美元；本位币=CNY 时按汇率倒数折算展示与填入（汇率恒为 CNY→USD 单向配置，USD→CNY 取倒数）
const usdToBaseRatio = computed(() => {
	if (displayCurrency.value !== 'CNY') return 1
	return 1 / cnyToUsd.value
})

// 价格精度：4 位小数（与租户覆盖价弹窗 TenantModelPricingModal 及定价输入控件精度一致）。
// 每 1M token 计价下 4 位已是 0.0001 ¥ 的分辨率，足够覆盖最便宜的缓存价；6 位只会让输入框显示一串无意义尾零
const PRICE_DECIMALS = 4
const PRICE_SCALE = 10 ** PRICE_DECIMALS

// USD 原值 → 本位币值（按价格精度取整，与输入控件、落库值对齐）
function toBasePrice(v: number | null | undefined): number {
	const usd = Number(v ?? 0)
	if (usd <= 0) return 0
	return Math.round(usd * usdToBaseRatio.value * PRICE_SCALE) / PRICE_SCALE
}

// 金额按价格精度取整（折扣计算结果落编辑器前的唯一取整点）
function round4(v: number): number {
	return Math.round(v * PRICE_SCALE) / PRICE_SCALE
}

// 回显归一：历史存量价按价格精度取整后再进编辑器。
// 输入控件只负责「显示」4 位，若不归一，未改动的档位提交时仍会把库里的 6 位原值写回，
// 出现「看到 0.0602、实际按 0.06025 计费」的隐形精度
function normPrice(v: number | string | null | undefined): number {
	return round4(Number(v) || 0)
}

// 官方参考价展示：折算为本位币直显；本位币=CNY 时括注美元原值便于核对
function formatOfficialPrice(v: number | null | undefined): string {
	const converted = formatBilling(toBasePrice(v), 2)
	if (displayCurrency.value !== 'CNY') return converted
	const usd = Number(Number(v ?? 0).toFixed(2))
	return usd > 0 ? `${converted} ($${usd})` : converted
}

function resetOfficialData() {
	officialData.value = null
	officialError.value = ''
	officialModalVisible.value = false
}

// 打开官方价二层弹窗：数据源不自动拉取，用户在弹窗内按需展开（后端串行请求 4 个源，冷缓存较慢）
function openOfficialModal() {
	officialModalVisible.value = true
}

// 数据源参考价浮窗（APopover 挂在标题行按钮上）：trigger=click 非受控，
// 首次弹出自动拉取；已拉取过则直接展示
function onSourcesVisibleChange(visible: boolean) {
	if (visible && !officialData.value && !officialLoading.value) {
		fetchOfficialPricing()
	}
}

async function fetchOfficialPricing() {
	if (!props.modelId) return
	officialLoading.value = true
	officialError.value = ''
	officialData.value = null
	try {
		const res: any = await request.get(`/admin/models/${props.modelId}/official-pricing`)
		officialData.value = res.data?.data
	} catch {
		officialError.value = tr('ai.pricing.officialFetchError')
	} finally {
		officialLoading.value = false
	}
}

// ============================================================
// 官方定价（official_pricing 落库参照：非计费依据，是折扣计算与几折展示的基准）。
// 存储结构与计费定价完全同构（official_items + 时段 + 参数倍率，支持全部四种计费模式）；
// 数据源拉取仅作平面价初值参考，人工核对修正后随保存落库，调折扣不再依赖远程数据源
// ============================================================
const officialBillingMode = ref('token')
const officialItems = reactive<any[]>([])
const officialPerSecondRows = reactive<PerSecondRow[]>([])
const officialTimeSegments = reactive<TimeSegmentRow[]>([])
const officialTimeEnabled = ref(false)
const officialParamRules = reactive<ParamRuleRow[]>([])
// 官方时段/倍率的回显与载荷一律走纯函数填充/构建行数组，不依赖编辑器组件挂载
// （编辑器在二层弹窗内，Arco Modal 关闭即卸载，ref 不可靠）

const officialBillingModeOptions = [
	{ label: tr('ai.pricing.officialModeToken'), value: 'token' },
	{ label: tr('ai.pricing.officialModePerRequest'), value: 'per_request' },
	{ label: tr('ai.pricing.modeTiered'), value: 'tiered' },
	{ label: tr('ai.pricing.officialModePerSecond'), value: 'per_second' },
]

// 官方定价首行（单行模式取价用；tiered 的档位价在 officialItems 各行）
function officialFirst(): any {
	return officialItems[0] || {}
}

// 官方定价是否已配置（价格维度或时段/倍率任一非空；阶梯看任一档——首档可能是 0 价免费档）
const hasOfficialPricing = computed(() => {
	if (officialTimeSegments.length > 0 || officialParamRules.length > 0) return true
	if (officialBillingMode.value === 'tiered') {
		return officialItems.some(
			(t) =>
				(Number(t.input_price) || 0) > 0 ||
				(Number(t.output_price) || 0) > 0 ||
				(Number(t.cache_read_price) || 0) > 0 ||
				(Number(t.cache_creation_price) || 0) > 0,
		)
	}
	const first = officialFirst()
	return (
		Number(first.input_price) > 0 ||
		Number(first.output_price) > 0 ||
		Number(first.cache_read_price) > 0 ||
		Number(first.cache_creation_price) > 0 ||
		(Number(first.per_request_price) || 0) > 0 ||
		officialPerSecondRows.some((r) => (Number(r.price) || 0) > 0)
	)
})

// 官方价快捷区提示：表达式计费金额由公式决定，折扣换算不适用（切回其他模式才可用）
const officialQuickTitle = computed(() => {
	if (editorBillingMode.value === 'formula') {
		return hasOfficialPricing.value
			? tr('ai.pricing.officialQuickFormulaSet')
			: tr('ai.pricing.officialQuickFormulaUnset')
	}
	if (hasOfficialPricing.value) {
		const summary = officialFoldSummary()
		return summary
			? tr('ai.pricing.officialQuickSetWithSummary', { summary })
			: tr('ai.pricing.officialQuickSetBase')
	}
	return tr('ai.pricing.officialQuickUnset')
})

function addOfficialPerSecondRow(spec = '') {
	officialPerSecondRows.push({ spec, price: 0 })
}

// 保证官方定价首行存在：模板直接绑定 officialItems[0]，空数组会渲染报错；
// 空行（价格全 0）不视为已配置，提交时后端按全空清除，无害
function ensureOfficialFirstRow(mode = officialBillingMode.value) {
	if (officialItems.length === 0) {
		officialItems.push({ billing_mode: mode, min_tokens: 0, max_tokens: null, input_price: 0, output_price: 0, per_request_price: null, cache_read_price: 0, cache_creation_price: 0, cache_creation_1h_price: 0, per_second_prices: null })
	}
}

// 切换官方计费模式时保证首行存在且行数合法（保留原首行价格，tiered 之外不保留多余档位行）
watch(officialBillingMode, (mode) => {
	ensureOfficialFirstRow(mode)
	if (mode !== 'tiered' && officialItems.length > 1) {
		officialItems.splice(1)
	}
	officialItems[0].billing_mode = mode
	// 切到按秒模式时给常见起始模板（与主编辑器一致，已手动填写则不覆盖）
	if (mode === 'per_second' && officialPerSecondRows.length === 0) {
		addOfficialPerSecondRow('720p')
		addOfficialPerSecondRow('*')
	}
})

// 组件创建即补首行（定价弹窗在模型列表页常驻渲染，此时 loadPricing 尚未执行）
ensureOfficialFirstRow()

function addOfficialTier() {
	// 阶梯档位行：上一档 max_tokens 收口为新增档的 min_tokens（与主弹窗阶梯语义一致）
	const last = officialItems[officialItems.length - 1]
	if (last && last.max_tokens != null) {
		const nextMin = Number(last.max_tokens) + 1
		last.max_tokens = nextMin - 1
		officialItems.push({ billing_mode: 'tiered', min_tokens: nextMin, max_tokens: null, input_price: 0, output_price: 0, per_request_price: null, cache_read_price: 0, cache_creation_price: 0, cache_creation_1h_price: 0, per_second_prices: null })
	} else {
		officialItems.push({ billing_mode: 'tiered', min_tokens: 0, max_tokens: null, input_price: 0, output_price: 0, per_request_price: null, cache_read_price: 0, cache_creation_price: 0, cache_creation_1h_price: 0, per_second_prices: null })
	}
}

function removeOfficialTier(index: number) {
	if (officialItems.length <= 1) return
	officialItems.splice(index, 1)
	// 末档保持无上限
	if (officialItems.length > 0) officialItems[officialItems.length - 1].max_tokens = null
}

// 回显：GET pricing 响应 → 官方定价编辑器（official_items + 时段 + 倍率，同构结构）。
// 时段/倍率用纯函数直接填充行数组——二层弹窗未打开时编辑器组件未挂载，ref 加载不生效
function loadOfficialPricing(data: any) {
	officialBillingMode.value = 'token'
	officialItems.length = 0
	officialPerSecondRows.length = 0
	const list: any[] = data?.official_items || []
	if (list.length > 0) {
		officialBillingMode.value = list[0].billing_mode || 'token'
		for (const item of list) {
			officialItems.push({
				billing_mode: item.billing_mode,
				min_tokens: item.min_tokens || 0,
				max_tokens: item.max_tokens ?? null,
				input_price: normPrice(item.input_price),
				output_price: normPrice(item.output_price),
				per_request_price: item.per_request_price == null ? null : normPrice(item.per_request_price),
				cache_read_price: normPrice(item.cache_read_price),
				cache_creation_price: normPrice(item.cache_creation_price),
				cache_creation_1h_price: normPrice(item.cache_creation_1h_price),
				per_second_prices: item.per_second_prices ?? null,
			})
		}
		const perSecond: Record<string, number> = list[0].per_second_prices || {}
		for (const [spec, price] of Object.entries(perSecond)) {
			officialPerSecondRows.push({ spec, price: normPrice(price) })
		}
	} else {
		// 无官方价：补一行空 token 行，保证官方编辑器模板绑定 officialItems[0] 安全
		ensureOfficialFirstRow()
	}
	const segConv = timeSegmentRowsFromAPI(data?.official_time_segments)
	officialTimeSegments.length = 0
	officialTimeSegments.push(...segConv.rows)
	officialTimeEnabled.value = segConv.enabled
	const ruleRows = paramRuleRowsFromAPI(data?.official_param_multipliers)
	officialParamRules.length = 0
	officialParamRules.push(...ruleRows)
}

function resetOfficialPricing() {
	officialBillingMode.value = 'token'
	officialItems.length = 0
	officialPerSecondRows.length = 0
	officialTimeSegments.length = 0
	officialTimeEnabled.value = false
	officialParamRules.length = 0
	ensureOfficialFirstRow()
}

// 保存载荷：官方定价 → official_items / official_time_segments / official_param_multipliers
// 三个数组恒传（后端 OfficialItems nil 才是「不动」），与主定价同为全量替换语义
function officialItemsPayload(): any[] {
	return officialItems.map((item, index) => ({
		billing_mode: officialBillingMode.value,
		min_tokens: officialBillingMode.value === 'tiered' ? item.min_tokens : 0,
		max_tokens: officialBillingMode.value === 'tiered' ? (index < officialItems.length - 1 ? item.max_tokens : null) : null,
		input_price: item.input_price,
		output_price: item.output_price,
		per_request_price: officialBillingMode.value === 'per_request' ? (item.per_request_price ?? null) : null,
		cache_read_price: item.cache_read_price,
		cache_creation_price: item.cache_creation_price,
		cache_creation_1h_price: item.cache_creation_1h_price ?? 0,
		per_second_prices: officialBillingMode.value === 'per_second' ? officialPerSecondPayload() : null,
	}))
}

function officialPerSecondPayload(): Record<string, number> {
	const prices: Record<string, number> = {}
	for (const row of officialPerSecondRows) {
		const spec = row.spec.trim()
		if (spec) prices[spec] = Number(row.price) || 0
	}
	return prices
}

// 官方时段载荷：从行数组纯函数构建（不依赖编辑器挂载）；null=校验失败，调用方中止保存
function officialTimeSegmentsPayload(): any[] | null {
	const result = timeSegmentPayloadFrom(officialTimeSegments, officialTimeEnabled.value)
	if (result.error) {
		Message.warning(result.error)
		return null
	}
	return result.payload ?? []
}

// 官方参数倍率载荷：同官方时段，null=校验失败
function officialParamRulesPayload(): any[] | null {
	const result = paramRulePayloadFrom(officialParamRules)
	if (result.error) {
		Message.warning(result.error)
		return null
	}
	return result.payload ?? []
}

// 数据源源价 → 官方定价编辑器（100% 填入，USD 折算本位币后按价格精度取整；数据源只有平面价，
// 填入后仅改价格初值，人工核对修正并保存才落库）
function applySourceToOfficial(pricing: any) {
	if (!pricing) return
	if (officialBillingMode.value === 'per_second') {
		Message.warning(tr('ai.pricing.officialSourcePerSecondSkip'))
		return
	}
	if (officialBillingMode.value === 'tiered') {
		Message.warning(tr('ai.pricing.officialSourceTieredSkip'))
		return
	}
	if (officialItems.length === 0) {
		officialItems.push({ billing_mode: officialBillingMode.value, min_tokens: 0, max_tokens: null, input_price: 0, output_price: 0, per_request_price: null, cache_read_price: 0, cache_creation_price: 0, cache_creation_1h_price: 0, per_second_prices: null })
	}
	const first = officialItems[0]
	if (pricing.billing_mode === 'per_request') {
		officialBillingMode.value = 'per_request'
		first.per_request_price = toBasePrice(pricing.output_price)
	} else {
		if (officialBillingMode.value === 'per_request') {
			officialBillingMode.value = 'token'
		}
		first.input_price = toBasePrice(pricing.input_price)
		first.output_price = toBasePrice(pricing.output_price)
		first.cache_read_price = toBasePrice(pricing.cache_read_price)
		first.cache_creation_price = toBasePrice(pricing.cache_creation_price)
	}
	Message.success(tr('ai.pricing.officialSourceApplied'))
}

// 派生比较：数据源价（USD）折本位币后与当前基准完全一致 → 该源即当前基准的来源
// （official_pricing 落库不存来源字段，只能前端比对推导；仅平面价模式可比）
function isCurrentBaseline(src: any): boolean {
	const p = src?.pricing
	if (!src?.found || !p) return false
	const first = officialFirst()
	if (p.billing_mode === 'per_request') {
		return (
			officialBillingMode.value === 'per_request' &&
			(Number(first.per_request_price) || 0) > 0 &&
			round4(toBasePrice(p.output_price)) === round4(Number(first.per_request_price) || 0)
		)
	}
	if (officialBillingMode.value !== 'token') return false
	return (
		round4(toBasePrice(p.input_price)) === round4(Number(first.input_price) || 0) &&
		round4(toBasePrice(p.output_price)) === round4(Number(first.output_price) || 0) &&
		round4(toBasePrice(p.cache_read_price)) === round4(Number(first.cache_read_price) || 0) &&
		round4(toBasePrice(p.cache_creation_price)) === round4(Number(first.cache_creation_price) || 0)
	)
}

// 按折扣换算（百分比）：官方定价 × 折扣 → 整体替换我方定价（价格维度 ×折扣，
// 时段与参数倍率原样复制——乘数是相对结构，不随折扣缩放）。纯前端计算，保留 4 位小数
const officialDiscountPercent = ref(100)

// 折扣显示文案：88.5% → "8.85 折"、50% → "5 折"
function foldLabel(percent: number | null | undefined): string {
	const p = Number(percent) || 0
	return String(+(p / 10).toFixed(2))
}

interface OfficialApplyRow {
	label: string
	official: number
	applied: number
	current: number
}

interface OfficialApplyPlan {
	ok: boolean
	reason: string // 不满足时的中文原因（预览区展示 + 按钮 disabled）
	hint: string // 可换算时的作用范围提示
	rows: OfficialApplyRow[]
	timeSegmentCount: number // 将原样复制的时段条数
	paramRuleCount: number // 将原样复制的参数倍率条数
	target: 'token' | 'per_request' | 'tiered' | 'per_second' // 将写入的我方计费模式
	tiers: Array<{ min_tokens: number; max_tokens: number | null; input_price: number; output_price: number; cache_read_price: number; cache_creation_price: number; cache_creation_1h_price: number }> // tiered 换算结果
}

// 换算计划：预览表与执行动作共用同一套判断与计算，避免两份逻辑漂移
function officialApplyPlan(): OfficialApplyPlan {
	const plan: OfficialApplyPlan = { ok: false, reason: '', hint: '', rows: [], timeSegmentCount: 0, paramRuleCount: 0, target: 'token', tiers: [] }
	if (!hasOfficialPricing.value) {
		plan.reason = tr('ai.pricing.planNoOfficial')
		return plan
	}
	const percent = Number(officialDiscountPercent.value)
	if (!percent || percent <= 0) {
		plan.reason = tr('ai.pricing.planInvalidDiscount')
		return plan
	}
	const d = percent / 100
	const mode = officialBillingMode.value
	plan.target = mode as OfficialApplyPlan['target']
	if (editorBillingMode.value === 'per_second' && mode !== 'per_second') {
		plan.reason = tr('ai.pricing.planModeMismatchPerSecond')
		return plan
	}
	const first: any = editorItems[0] || {}
	const offFirst: any = officialFirst()
	if (mode === 'per_second') {
		// 官方按秒矩阵 × 折扣 → 整体替换我方矩阵（规格随官方定价）
		for (const r of officialPerSecondRows) {
			const spec = r.spec.trim()
			if (!spec) continue
			const official = Number(r.price) || 0
			plan.rows.push({
				label: spec,
				official,
				applied: round4(official * d),
				current: perSecondRows.find((c) => c.spec.trim() === spec)?.price || 0,
			})
		}
		if (!plan.rows.some((r) => r.applied > 0)) {
			plan.reason = tr('ai.pricing.planNoPositivePerSecond')
			return plan
		}
		plan.hint = tr('ai.pricing.hintReplacePerSecond')
	} else if (mode === 'per_request') {
		const official = Number(offFirst.per_request_price) || 0
		plan.rows.push({
			label: tr('ai.pricing.labelPerRequestPrice'),
			official,
			applied: round4(official * d),
			current: Number(first.per_request_price) || 0,
		})
		if (plan.rows[0].applied <= 0) {
			plan.reason = tr('ai.pricing.planNoPerRequestPrice')
			return plan
		}
		plan.hint = tr('ai.pricing.hintReplacePerRequest')
	} else if (mode === 'tiered') {
		// 阶梯：逐档 input/output/缓存价 ×折扣，整体重建我方阶梯
		for (const [i, t] of officialItems.entries()) {
			const officialIn = Number(t.input_price) || 0
			const officialOut = Number(t.output_price) || 0
			const officialCacheRead = Number(t.cache_read_price) || 0
			const officialCacheCreation = Number(t.cache_creation_price) || 0
			// 1h TTL 价逐档参与换算：与计费按命中档取档内价的口径一致（档内为空则回退首档锚点）
			const officialCacheCreation1h = Number(t.cache_creation_1h_price) || 0
			plan.rows.push({
				label: tr('ai.pricing.rowTierInput', { index: i + 1, min: Number(t.min_tokens) || 0 }),
				official: officialIn,
				applied: round4(officialIn * d),
				current: Number(editorItems[i]?.input_price) || 0,
			})
			plan.rows.push({
				label: tr('ai.pricing.rowTierOutput', { index: i + 1 }),
				official: officialOut,
				applied: round4(officialOut * d),
				current: Number(editorItems[i]?.output_price) || 0,
			})
			if (officialCacheRead > 0) {
				plan.rows.push({
					label: tr('ai.pricing.rowTierCacheRead', { index: i + 1 }),
					official: officialCacheRead,
					applied: round4(officialCacheRead * d),
					current: Number(editorItems[i]?.cache_read_price) || 0,
				})
			}
			if (officialCacheCreation > 0) {
				plan.rows.push({
					label: tr('ai.pricing.rowTierCacheCreate', { index: i + 1 }),
					official: officialCacheCreation,
					applied: round4(officialCacheCreation * d),
					current: Number(editorItems[i]?.cache_creation_price) || 0,
				})
			}
			if (officialCacheCreation1h > 0) {
				plan.rows.push({
					label: tr('ai.pricing.rowTierCache1h', { index: i + 1 }),
					official: officialCacheCreation1h,
					applied: round4(officialCacheCreation1h * d),
					current: Number(editorItems[i]?.cache_creation_1h_price) || 0,
				})
			}
			plan.tiers.push({
				min_tokens: Number(t.min_tokens) || 0,
				max_tokens: i < officialItems.length - 1 ? (t.max_tokens ?? null) : null,
				input_price: round4(officialIn * d),
				output_price: round4(officialOut * d),
				cache_read_price: round4(officialCacheRead * d),
				cache_creation_price: round4(officialCacheCreation * d),
				cache_creation_1h_price: round4(officialCacheCreation1h * d),
			})
		}
		if (!plan.tiers.some((t) => t.input_price > 0 || t.output_price > 0)) {
			plan.reason = tr('ai.pricing.planNoPositiveTier')
			return plan
		}
		plan.hint = tr('ai.pricing.hintRebuildTiered')
	} else {
		plan.target = 'token'
		const dims: Array<[string, number, number]> = [
			[tr('ai.pricing.labelInputPrice'), Number(offFirst.input_price) || 0, Number(first.input_price) || 0],
			[tr('ai.pricing.labelOutputPrice'), Number(offFirst.output_price) || 0, Number(first.output_price) || 0],
			[tr('ai.pricing.labelCacheRead'), Number(offFirst.cache_read_price) || 0, Number(first.cache_read_price) || 0],
			[tr('ai.pricing.labelCacheCreate'), Number(offFirst.cache_creation_price) || 0, Number(first.cache_creation_price) || 0],
			[tr('ai.pricing.rowCache1hLong'), Number(offFirst.cache_creation_1h_price) || 0, Number(first.cache_creation_1h_price) || 0],
		]
		for (const [label, official, current] of dims) {
			plan.rows.push({ label, official, applied: round4(official * d), current })
		}
		if (!plan.rows.some((r) => r.applied > 0)) {
			plan.reason = tr('ai.pricing.planNoPrice')
			return plan
		}
		plan.hint = tr('ai.pricing.hintReplaceToken')
	}
	// 时段与参数倍率原样复制（乘数是相对结构，不随折扣缩放）
	plan.timeSegmentCount = officialTimeEnabled.value ? officialTimeSegments.length : 0
	plan.paramRuleCount = officialParamRules.length
	if (plan.timeSegmentCount > 0 || plan.paramRuleCount > 0) {
		plan.hint += tr('ai.pricing.hintCopyStructures', { segments: plan.timeSegmentCount, rules: plan.paramRuleCount })
	}
	plan.ok = true
	return plan
}

function applyOfficialToPricing() {
	const plan = officialApplyPlan()
	if (!plan.ok) {
		Message.warning(plan.reason)
		return
	}
	if (plan.target === 'per_second') {
		editorBillingMode.value = 'per_second'
		perSecondRows.length = 0
		perSecondRows.push(...plan.rows.map((r) => ({ spec: r.label, price: r.applied })))
	} else if (plan.target === 'per_request') {
		editorBillingMode.value = 'per_request'
		if (editorItems.length === 0) {
			editorItems.push(createEmptyItem('per_request'))
		}
		editorItems.splice(1)
		editorItems[0].per_request_price = plan.rows[0].applied
	} else if (plan.target === 'tiered') {
		editorBillingMode.value = 'tiered'
		editorItems.length = 0
		for (const t of plan.tiers) {
			editorItems.push({
				billing_mode: 'tiered',
				min_tokens: t.min_tokens,
				max_tokens: t.max_tokens,
				input_price: t.input_price,
				output_price: t.output_price,
				per_request_price: null,
				cache_read_price: t.cache_read_price,
				cache_creation_price: t.cache_creation_price,
				cache_creation_1h_price: t.cache_creation_1h_price,
				per_second_prices: null,
			})
		}
	} else {
		if (editorBillingMode.value === 'per_request') {
			editorBillingMode.value = 'token'
		}
		if (editorItems.length === 0) {
			editorItems.push(createEmptyItem('token'))
		}
		editorItems.splice(1)
		editorItems[0].input_price = plan.rows[0].applied
		editorItems[0].output_price = plan.rows[1].applied
		editorItems[0].cache_read_price = plan.rows[2].applied
		editorItems[0].cache_creation_price = plan.rows[3].applied
		editorItems[0].cache_creation_1h_price = plan.rows[4].applied
	}
	// 时段与参数倍率整体复制（直接克隆行数据，不经载荷往返；乘数是相对结构，不随折扣缩放）
	if (plan.timeSegmentCount > 0) {
		editorTimeSegments.length = 0
		editorTimeSegments.push(
			...officialTimeSegments.map((s) => ({
				...s,
				days: [...s.days],
				validRange: s.validRange ? [...s.validRange] : undefined,
			})),
		)
		timePricingEnabled.value = true
	}
	if (plan.paramRuleCount > 0) {
		paramRules.length = 0
		paramRules.push(...officialParamRules.map((r) => ({ ...r, conditions: r.conditions.map((c) => ({ ...c })) })))
	}
	Message.success(tr('ai.pricing.appliedWithDiscount', { fold: foldLabel(Number(officialDiscountPercent.value)) }))
}

// 现价相对库内官方价的折扣摘要（营销口径自动计算，替代手算几折）。
// 官方与计费模式需同维可比（token↔token/tiered 取输入输出、按次↔按次、按秒↔按秒取基准价）
function foldText(officialVal: number, currentVal: number): string | null {
	if (officialVal <= 0 || currentVal <= 0) return null
	return String(+((currentVal / officialVal) * 10).toFixed(2))
}

function officialPerSecondBasePrice(): number {
	const prices = officialPerSecondRows.map((r) => Number(r.price) || 0).filter((p) => p > 0)
	if (prices.length === 0) return 0
	const wildcard = officialPerSecondRows.find((r) => r.spec.trim() === '*')
	return wildcard && wildcard.price > 0 ? wildcard.price : Math.min(...prices)
}

function officialFoldSummary(): string | null {
	const first: any = editorItems[0] || {}
	const offFirst: any = officialFirst()
	const parts: string[] = []
	if (officialBillingMode.value === 'per_second' && editorBillingMode.value === 'per_second') {
		const fold = foldText(officialPerSecondBasePrice(), perSecondBasePrice())
		if (fold) parts.push(tr('ai.pricing.foldUnitPrice', { fold }))
	} else if (officialBillingMode.value === 'per_request' && editorBillingMode.value === 'per_request') {
		const fold = foldText(Number(offFirst.per_request_price) || 0, Number(first.per_request_price) || 0)
		if (fold) parts.push(tr('ai.pricing.foldUnitPrice', { fold }))
	} else if (officialBillingMode.value === 'tiered' && editorBillingMode.value === 'tiered') {
		// 阶梯对阶梯：取首档（min_tokens=0）输入价比较
		const offEntry = officialItems.find((t: any) => (Number(t.min_tokens) || 0) === 0) || officialItems[0] || {}
		const fold = foldText(Number(offEntry.input_price) || 0, Number(first.input_price) || 0)
		if (fold) parts.push(tr('ai.pricing.foldFirstTier', { fold }))
	} else if (officialBillingMode.value === 'token' && (editorBillingMode.value === 'token' || editorBillingMode.value === 'tiered')) {
		const fi = foldText(Number(offFirst.input_price) || 0, Number(first.input_price) || 0)
		const fo = foldText(Number(offFirst.output_price) || 0, Number(first.output_price) || 0)
		if (fi) parts.push(tr('ai.pricing.foldInput', { fold: fi }))
		if (fo) parts.push(tr('ai.pricing.foldOutput', { fold: fo }))
	}
	return parts.length ? parts.join(' · ') : null
}

// ============================================================
// Param Multipliers（参数倍率：行数据父级持有，编辑/校验/载荷在 PricingParamRulesEditor 组件）
// ============================================================
const paramRules = reactive<ParamRuleRow[]>([])
const paramEditorRef = ref<InstanceType<typeof PricingParamRulesEditor>>()

// ============================================================
// Load Pricing Data
// ============================================================
async function loadPricing() {
	if (!props.modelId) return
	// 模型切换时先清除上一模型的方案分发状态
	panelMode.value = 'generic'
	schemeConfigData.value = null
	editorItems.length = 0
	editorBillingMode.value = 'token'
	paramRules.length = 0
	resetOfficialData()
	editorLoading.value = true

	try {
		const res: any = await request.get(`/admin/models/${props.modelId}/pricing`)
		// 面板初始模式跟随库内 scheme（已配置、前端已登记且该模型名在方案白名单内 → 直达专属表单）
		const scheme = res.data?.data?.scheme
		schemeConfigData.value = res.data?.data?.scheme_config ?? null
		if (scheme && schemeOptions.value.some((o) => o.value === scheme)) {
			panelMode.value = scheme
		}
		// 通用表单数据照常加载（供切回通用模式时使用）
		const list: any[] = res.data?.data?.list || []
		editorPriceNote.value = res.data?.data?.price_note || ''
		editorDiscountLabel.value = res.data?.data?.discount_label || ''
		editorPriceChangeNote.value = res.data?.data?.price_change_note || ''
		if (list.length > 0) {
			// special 映射为 per_second：通用表单按等价的按秒矩阵形态编辑
			// （special 不进通用模式下拉；保存通用形态 = per_second + 清除 scheme，配对约束放行）
			const editorMode = list[0].billing_mode === 'special' ? 'per_second' : (list[0].billing_mode || 'token')
			editorBillingMode.value = editorMode
			editorItems.length = 0
			for (const item of list) {
				editorItems.push({
					billing_mode: item.billing_mode === 'special' ? 'per_second' : item.billing_mode,
					min_tokens: item.min_tokens || 0,
					max_tokens: item.max_tokens ?? null,
					input_price: normPrice(item.input_price),
					output_price: normPrice(item.output_price),
					per_request_price: item.per_request_price == null ? null : normPrice(item.per_request_price),
					cache_read_price: normPrice(item.cache_read_price),
					cache_creation_price: normPrice(item.cache_creation_price),
					cache_creation_1h_price: normPrice(item.cache_creation_1h_price),
					per_second_prices: item.per_second_prices ?? null,
					formula: item.formula || '',
				})
			}
			// 表达式计费回显：公式原文与请求规则进编辑器（切其他模式再切回不丢失）
			formulaText.value = list[0].formula || ''
			formulaRulesText.value = list[0].formula_rules || ''
			loadPerSecondPrices(list[0].per_second_prices)
		} else {
			resetEditorDefaults()
		}
		timeSegEditorRef.value?.loadTimeSegments(res.data?.data?.time_segments)
		paramEditorRef.value?.loadParamMultipliers(res.data?.data?.param_multipliers)
		loadOfficialPricing(res.data?.data)
	} catch {
		resetEditorDefaults()
	} finally {
		editorLoading.value = false
	}
}

// ============================================================
// Time Segment Pricing Editor（时段定价：行数据父级持有，编辑/校验/载荷在 PricingTimeSegmentsEditor 组件）
// ============================================================
const timePricingEnabled = ref(false)
const editorTimeSegments = reactive<TimeSegmentRow[]>([])
const timeSegEditorRef = ref<InstanceType<typeof PricingTimeSegmentsEditor>>()

// 组合预览基础价：随计费模式取当前编辑中的价格（tiered 用首档价）；
// formula 模式无单一基准价（公式输出整体系数），时段组合预览不展示
const previewBase = computed<SegmentPreviewBase | null>(() => {
	const first: any = editorItems[0] || {}
	if (editorBillingMode.value === 'per_second') {
		return { kind: 'per_second', perSecond: perSecondBasePrice() }
	}
	if (editorBillingMode.value === 'per_request') {
		return { kind: 'per_request', perRequest: Number(first.per_request_price) || 0 }
	}
	if (editorBillingMode.value === 'formula') {
		return null
	}
	const kind = editorBillingMode.value === 'tiered' ? 'tiered' : 'token'
	return { kind, input: Number(first.input_price) || 0, output: Number(first.output_price) || 0 }
})

// 官方时段组合预览基准价：随官方计费模式取官方编辑中的价格（与 previewBase 同构）
const officialPreviewBase = computed<SegmentPreviewBase>(() => {
	const first: any = officialFirst()
	if (officialBillingMode.value === 'per_second') {
		return { kind: 'per_second', perSecond: officialPerSecondBasePrice() }
	}
	if (officialBillingMode.value === 'per_request') {
		return { kind: 'per_request', perRequest: Number(first.per_request_price) || 0 }
	}
	const kind = officialBillingMode.value === 'tiered' ? 'tiered' : 'token'
	return { kind, input: Number(first.input_price) || 0, output: Number(first.output_price) || 0 }
})

// ============================================================
// Tiered Mode Helpers
// ============================================================
watch(editorBillingMode, (mode) => {
	if (mode === 'tiered') {
		if (editorItems.length === 0) {
			editorItems.push(createEmptyItem('tiered'))
		}
	} else {
		if (editorItems.length === 0) {
			editorItems.push(createEmptyItem(mode))
		} else {
			editorItems[0].billing_mode = mode
		}
	}
	// 切到按秒模式时给一个常见起始模板（已手动编辑过则不覆盖）
	if (mode === 'per_second' && perSecondRows.length === 0) {
		perSecondRows.push({ spec: '720p', price: 0 }, { spec: '*', price: 0 })
	}
})

function addTier() {
	const last = editorItems[editorItems.length - 1]
	const newMin = last?.max_tokens ?? 0
	editorItems.push(createEmptyItem('tiered'))
	const newItem = editorItems[editorItems.length - 1]
	newItem.min_tokens = newMin
	if (last && last.max_tokens === null) {
		last.max_tokens = newMin
	}
}

function removeTier(index: number) {
	editorItems.splice(index, 1)
	if (editorItems.length > 0) {
		editorItems[editorItems.length - 1].max_tokens = null
	}
}

// ============================================================
// Save
// ============================================================
async function savePricing() {
	if (!props.modelId) return
	editorSaving.value = true
	try {
		// 按秒模式：行编辑器 → 矩阵（校验失败中止保存）
		let perSecondPrices: Record<string, number> | null = null
		if (editorBillingMode.value === 'per_second') {
			perSecondPrices = buildPerSecondPrices()
			if (!perSecondPrices) {
				editorSaving.value = false
				return
			}
		}
		// 表达式模式：公式编辑器自治校验（编译 + 试算，未通过中止保存；后端保存链路同口径烟测兜底）
		if (editorBillingMode.value === 'formula') {
			const formulaOk = await formulaEditorRef.value?.validate()
			if (!formulaOk) {
				editorSaving.value = false
				return
			}
		}
		// 时段定价：编辑器组件校验并生成载荷（校验失败中止保存）。
		// formula 模式编辑器未挂载且不展示——价格完全由公式决定，传空数组显式清除
		// （存量时段/参数配置若不清除会与公式叠加错价）
		const isFormulaMode = editorBillingMode.value === 'formula'
		const timeSegments = isFormulaMode ? [] : timeSegEditorRef.value?.buildTimeSegmentsPayload()
		if (!isFormulaMode && (timeSegments === null || timeSegments === undefined)) {
			editorSaving.value = false
			return
		}
		// 参数倍率：同上（formula 模式显式清除）
		const paramMultipliers = isFormulaMode ? [] : paramEditorRef.value?.buildParamMultipliersPayload()
		if (!isFormulaMode && (paramMultipliers === null || paramMultipliers === undefined)) {
			editorSaving.value = false
			return
		}
		// 官方时段/参数倍率：行数组纯函数构建（编辑器未挂载也可用）；校验失败中止保存，与主定价一致
		const officialSegsPayload = officialTimeSegmentsPayload()
		if (officialSegsPayload === null) {
			editorSaving.value = false
			return
		}
		const officialRulesPayload = officialParamRulesPayload()
		if (officialRulesPayload === null) {
			editorSaving.value = false
			return
		}
		// 官方按秒矩阵：重复规格/负价校验（官方价为可选参照，空矩阵=未配置交后端清除，不强制正价）
		if (officialBillingMode.value === 'per_second') {
			const officialPerSecond = perSecondPayloadFrom(officialPerSecondRows, false)
			if (officialPerSecond.map === null) {
				if (officialPerSecond.error) Message.warning(officialPerSecond.error)
				editorSaving.value = false
				return
			}
		}
		const items = editorItems.map((item, index) => ({
			billing_mode: editorBillingMode.value,
			min_tokens: editorBillingMode.value === 'tiered' ? item.min_tokens : 0,
			max_tokens: editorBillingMode.value === 'tiered' ? (index < editorItems.length - 1 ? item.max_tokens : null) : null,
			input_price: editorBillingMode.value === 'formula' ? 0 : item.input_price,
			output_price: editorBillingMode.value === 'formula' ? 0 : item.output_price,
			per_request_price: editorBillingMode.value === 'per_request' ? (item.per_request_price ?? null) : null,
			cache_read_price: editorBillingMode.value === 'formula' ? 0 : item.cache_read_price,
			cache_creation_price: editorBillingMode.value === 'formula' ? 0 : item.cache_creation_price,
			// 1h TTL 价：0=未配置（后端按 5m 基准 ×1.6 推导）；tiered 仅首档生效（后端取锚点）
			cache_creation_1h_price: editorBillingMode.value === 'formula' ? 0 : (item.cache_creation_1h_price ?? 0),
			per_second_prices: editorBillingMode.value === 'per_second' ? perSecondPrices : null,
			// 表达式计费：公式原文与请求规则（仅 formula 模式提交，其余模式置空清除）
			formula: editorBillingMode.value === 'formula' ? formulaText.value.trim() : '',
			formula_rules: editorBillingMode.value === 'formula' ? formulaRulesText.value.trim() : '',
		}))
		await request.put(`/admin/models/${props.modelId}/pricing`, {
			items,
			// 通用模式保存 = 全量替换语义：显式清除特殊计费方案声明（scheme 空串回落通用引擎并清 scheme_config）
			scheme: '',
			time_segments: timeSegments,
			param_multipliers: paramMultipliers,
			// 官方定价：三数组恒传（后端 OfficialItems nil 才是「不动」），全量替换语义；上方已校验
			official_items: officialItemsPayload(),
			official_time_segments: officialSegsPayload,
			official_param_multipliers: officialRulesPayload,
			price_note: editorPriceNote.value.trim(),
			discount_label: editorDiscountLabel.value.trim(),
			price_change_note: editorPriceChangeNote.value.trim(),
		})
		Message.success(tr('ai.pricing.saved'))
		emit('update:visible', false)
		emit('saved')
	} catch {
		// error handled by interceptor
	} finally {
		editorSaving.value = false
	}
}

// 保存统一入口：特殊计费模式交给方案编辑器（自治校验与保存，失败自行提示），
// 成功提示与关弹窗由本外壳统一处理；通用模式走通用表单保存（全量替换语义清除 scheme）
async function onSave() {
	if (activeSchemeEditor.value) {
		editorSaving.value = true
		try {
			const ok = await schemeEditorRef.value?.save()
			if (ok) {
				Message.success(tr('ai.pricing.saved'))
				emit('update:visible', false)
				emit('saved')
			}
		} catch {
			// 方案编辑器内部已提示，此处不重复弹错
		} finally {
			editorSaving.value = false
		}
		return
	}
	if (panelMode.value !== 'generic' && !activeSchemeEditor.value) {
		Message.warning(tr('ai.pricing.schemeNoEditor'))
		return
	}
	await savePricing()
}

// ============================================================
// Watchers
// ============================================================
// 打开时自动加载定价数据
watch(() => props.visible, (val) => {
	if (val && props.modelId) {
		loadPricing()
	}
})

// 关闭时重置状态
watch(() => props.visible, (val) => {
	if (!val) {
		panelMode.value = 'generic'
		schemeConfigData.value = null
		resetEditorDefaults()
		resetOfficialData()
	}
})
</script>

<template>
	<AModal
		:visible="visible"
		:title="modelId ? $t('ai.pricing.titleWithModel', { model: modelIdStr }) : $t('ai.pricing.title')"
		:width="'min(880px, 96vw)'"
		:mask-closable="false"
		:esc-to-close="false"
		:footer="true"
		:body-style="{ maxHeight: '72vh', overflowY: 'auto' }"
		@cancel="emit('update:visible', false)"
	>
		<template #footer>
			<div class="pricing-footer">
				<!-- 计费模式下拉（左下角）：仅模型名命中方案白名单时显示，其余模型只有通用计费 -->
				<ASelect
					v-if="schemeOptions.length > 0"
					v-model="panelMode"
					size="small"
					class="pricing-mode-select"
					:style="{ width: '150px', flexShrink: 0 }"
				>
					<AOption value="generic">{{ $t('ai.pricing.schemeGeneric') }}</AOption>
					<AOption v-for="opt in schemeOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</AOption>
				</ASelect>
				<span v-else class="pricing-footer-placeholder" />
				<div class="pricing-footer-actions">
					<AButton @click="emit('update:visible', false)">{{ $t('common.action.cancel') }}</AButton>
					<AButton type="primary" :loading="editorSaving" @click="onSave">{{ $t('ai.pricing.saveButton') }}</AButton>
				</div>
			</div>
		</template>
		<ASpin :loading="editorLoading" style="width: 100%">
		<!-- 特殊计费方案：内容区整体交给方案专属编辑器（契约见 pricingSchemeEditors.ts） -->
		<component
			:is="activeSchemeEditor"
			v-if="activeSchemeEditor"
			:key="panelMode"
			ref="schemeEditorRef"
			:model-id="props.modelId"
			:scheme-config="schemeConfigData"
		/>
		<AForm v-else :model="{}" layout="vertical">
			<div class="pricing-editor">
				<!-- Billing Mode：标题行右挂官方价工具，模式单选独占一行（5 个选项 + 工具挤一行会顶到换行） -->
				<div class="editor-section">
					<div class="editor-section-header">
						<h3>{{ $t('ai.pricing.sectionMode') }}</h3>
						<div class="billing-mode-tools">
							<!-- 官方价状态：颜色区分是否配置；点击标签进二层弹窗设置。已配置时右侧直接给快速折扣录入 -->
							<div class="official-quick" :title="officialQuickTitle">
								<ATag :color="hasOfficialPricing ? 'green' : 'gray'" class="official-quick-tag" @click="openOfficialModal">
									{{ hasOfficialPricing ? $t('ai.pricing.officialTagSet') : $t('ai.pricing.officialTagUnset') }}
								</ATag>
								<!-- 表达式计费的价格由公式决定，折扣换算无意义：只留状态标签，避免按官方价填入把模式改走 -->
								<template v-if="hasOfficialPricing && editorBillingMode !== 'formula'">
									<AInputNumber
										v-model="officialDiscountPercent"
										:min="1"
										:max="1000"
										:step="5"
										:precision="1"
										size="small"
										class="official-quick-input"
										:title="$t('ai.pricing.officialQuickInputTitle')"
									>
										<template #suffix>%</template>
									</AInputNumber>
									<AButton size="small" type="primary" @click="applyOfficialToPricing">{{ $t('ai.pricing.officialApplyButton') }}</AButton>
								</template>
								<span v-else-if="hasOfficialPricing" class="official-quick-note">{{ $t('ai.pricing.officialNoteOnlyBaseline') }}</span>
							</div>
						</div>
					</div>
					<ARadioGroup v-model="editorBillingMode" type="button" class="billing-mode-group">
						<ARadio v-for="opt in billingModeOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</ARadio>
					</ARadioGroup>
				</div>

				<!-- Per-request Mode -->
				<template v-if="editorBillingMode === 'per_request' && editorItems.length > 0">
					<div class="editor-section">
						<div class="editor-section-header">
							<h3>{{ $t('ai.pricing.sectionPerRequest') }}</h3>
						</div>
						<div class="grid grid-cols-2 gap-x-4">
							<AFormItem :label="$t('ai.pricing.labelPerRequestPrice')">
								<AInputNumber
									v-model="editorItems[0].per_request_price"
									:min="0"
									:precision="4"
									:placeholder="$t('ai.pricing.perRequestPlaceholder')"
									class="w-full"
								>
									<template #suffix>{{ $t('ai.pricing.suffixPerRequest', { symbol: currencySymbol }) }}</template>
								</AInputNumber>
							</AFormItem>
						</div>
					</div>
				</template>

				<!-- Per-second Mode（视频按秒计费：分辨率 × 每秒单价矩阵，单卡片行式紧凑布局） -->
				<template v-else-if="editorBillingMode === 'per_second'">
					<div class="editor-section">
						<div class="editor-section-header">
							<h3>{{ $t('ai.pricing.sectionPerSecond') }}</h3>
							<span class="section-hint">
								<I18nT keypath="ai.pricing.perSecondHint" tag="span" scope="global">
									<template #code><code>*</code></template>
								</I18nT>
							</span>
						</div>
						<PerSecondMatrixEditor :rows="perSecondRows" />
					</div>
				</template>

				<!-- Formula Mode（表达式计费：公式从 usage 变量取值，适配表单模式难以表达的复杂定价） -->
				<template v-else-if="editorBillingMode === 'formula'">
					<div class="editor-section">
						<FormulaPricingEditor ref="formulaEditorRef" v-model="formulaText" v-model:model-value-rules="formulaRulesText" />
					</div>
				</template>

				<!-- Token Mode -->
				<template v-else-if="editorBillingMode === 'token' && editorItems.length > 0">
					<div class="editor-section">
						<div class="editor-section-header">
							<h3>{{ $t('ai.pricing.sectionToken') }}</h3>
							<span class="section-hint">{{ $t('ai.pricing.tokenUnitHint', { symbol: currencySymbol }) }}</span>
						</div>
						<!-- 价格按 6 列栅格等分（每项占 2 列）：列宽随弹窗自适应，各输入框严格等宽对齐 -->
						<div class="price-grid">
							<AFormItem :label="$t('ai.pricing.labelInputPrice')">
								<AInputNumber
									v-model="editorItems[0].input_price"
									:min="0"
									:precision="4"
									placeholder="0"
									class="w-full"
								>
									<template #suffix>{{ currencySymbol }}/1M</template>
								</AInputNumber>
							</AFormItem>
							<AFormItem :label="$t('ai.pricing.labelOutputPrice')">
								<AInputNumber
									v-model="editorItems[0].output_price"
									:min="0"
									:precision="4"
									placeholder="0"
									class="w-full"
								>
									<template #suffix>{{ currencySymbol }}/1M</template>
								</AInputNumber>
							</AFormItem>
						</div>
						<div class="price-grid">
							<AFormItem :label="$t('ai.pricing.labelCacheRead')">
								<AInputNumber
									v-model="editorItems[0].cache_read_price"
									:min="0"
									:precision="4"
									placeholder="0"
									class="w-full"
								>
									<template #suffix>{{ currencySymbol }}/1M</template>
								</AInputNumber>
							</AFormItem>
							<AFormItem :label="$t('ai.pricing.labelCacheCreate')">
								<AInputNumber
									v-model="editorItems[0].cache_creation_price"
									:min="0"
									:precision="4"
									placeholder="0"
									class="w-full"
								>
									<template #suffix>{{ currencySymbol }}/1M</template>
								</AInputNumber>
							</AFormItem>
							<AFormItem :label="$t('ai.pricing.labelCache1h')">
								<AInputNumber
									v-model="editorItems[0].cache_creation_1h_price"
									:min="0"
									:precision="4"
									:placeholder="$t('ai.pricing.cache1hPlaceholder')"
									class="w-full"
								>
									<template #suffix>{{ currencySymbol }}/1M</template>
								</AInputNumber>
							</AFormItem>
						</div>
						<p class="section-footnote">{{ $t('ai.pricing.tokenFootnote') }}</p>
					</div>
				</template>

				<!-- Tiered Mode -->
				<template v-else>
					<div class="editor-section">
						<div class="editor-section-header">
							<h3>{{ $t('ai.pricing.sectionTiered') }}</h3>
							<span class="section-hint">{{ $t('ai.pricing.tieredHint') }}</span>
						</div>
						<div v-for="(tier, index) in editorItems" :key="index" class="tier-card">
							<!-- Token 区间内联在档位标题行：标题行管区间划分，下方网格只管本档价格 -->
							<div class="tier-header">
								<div class="tier-range">
									<span class="tier-label">{{ $t('ai.pricing.tierLabel', { index: index + 1 }) }}</span>
									<AInputNumber
										v-model="tier.min_tokens"
										:min="0"
										:step="1000"
										:placeholder="$t('ai.pricing.tierStart')"
										size="small"
										class="tier-range-input"
									/>
									<span class="tier-range-sep">~</span>
									<AInputNumber
										v-if="index < editorItems.length - 1"
										v-model="tier.max_tokens"
										:min="0"
										:step="1000"
										:placeholder="$t('ai.pricing.tierMax')"
										size="small"
										class="tier-range-input"
									/>
									<span v-else class="tier-range-unlimited" :title="$t('ai.pricing.tierUnlimitedTitle')">{{ $t('ai.pricing.tierUnlimited') }}</span>
									<span class="tier-range-unit">tokens</span>
								</div>
								<AButton
									v-if="editorItems.length > 1"
									size="mini"
									status="danger"
									@click="removeTier(index)"
								>{{ $t('monitor.action.del') }}</AButton>
							</div>
							<!-- 价格字段按 6 列栅格排布（每项占 2 列）：跨档、跨行严格等宽，留空语义统一走区块脚注，
							     不再逐字段挂 extra 长文案（长短不一的灰字会把网格撑得参差） -->
							<div class="price-grid">
								<AFormItem :label="$t('ai.pricing.labelInputPrice')">
									<AInputNumber v-model="tier.input_price" :min="0" :precision="4" class="w-full">
										<template #suffix>{{ currencySymbol }}/1M</template>
									</AInputNumber>
								</AFormItem>
								<AFormItem :label="$t('ai.pricing.labelOutputPrice')">
									<AInputNumber v-model="tier.output_price" :min="0" :precision="4" class="w-full">
										<template #suffix>{{ currencySymbol }}/1M</template>
									</AInputNumber>
								</AFormItem>
							</div>
							<div class="price-grid">
								<AFormItem :label="$t('ai.pricing.labelCacheRead')">
									<AInputNumber v-model="tier.cache_read_price" :min="0" :precision="4" class="w-full">
										<template #suffix>{{ currencySymbol }}/1M</template>
									</AInputNumber>
								</AFormItem>
								<AFormItem :label="$t('ai.pricing.labelCacheCreate')">
									<AInputNumber v-model="tier.cache_creation_price" :min="0" :precision="4" class="w-full">
										<template #suffix>{{ currencySymbol }}/1M</template>
									</AInputNumber>
								</AFormItem>
								<!-- 缓存价逐档配置：档内填了按命中档生效，留空回退首档锚点价（与计费侧 effectiveCachePrices 同口径） -->
								<AFormItem :label="$t('ai.pricing.labelCache1h')">
									<AInputNumber
										v-model="tier.cache_creation_1h_price"
										:min="0"
										:precision="4"
										:placeholder="$t('ai.pricing.cache1hPlaceholder')"
										class="w-full"
									>
										<template #suffix>{{ currencySymbol }}/1M</template>
									</AInputNumber>
								</AFormItem>
							</div>
					</div>
					<AButton type="dashed" long @click="addTier" class="mt-3">{{ $t('ai.pricing.addTier') }}</AButton>
					<p class="section-footnote">{{ $t('ai.pricing.tieredFootnote') }}</p>
				</div>
			</template>

				<!-- Time Segment Pricing（时段定价）——formula 模式不展示：价格完全由公式
				     （含请求规则）决定，时段/参数条件改用 hour()/param() 表达，防正交叠加错价；
				     保存时对二者显式传空数组清除（见 savePricing 的 isFormula 分支） -->
				<PricingTimeSegmentsEditor
					v-if="editorBillingMode !== 'formula'"
					ref="timeSegEditorRef"
					v-model:enabled="timePricingEnabled"
					:segments="editorTimeSegments"
					:preview-base="previewBase"
				/>

				<!-- Param Multipliers（参数倍率）——同上，formula 模式不展示 -->
				<PricingParamRulesEditor v-if="editorBillingMode !== 'formula'" ref="paramEditorRef" :rules="paramRules" />

				<!-- 展示信息（折扣标签 / 价格调整说明对外展示，价格说明仅内部可见） -->
				<div class="editor-section">
					<div class="editor-section-header">
						<h3>{{ $t('ai.pricing.sectionDisplay') }}</h3>
						<span class="section-hint">{{ $t('ai.pricing.displayHint') }}</span>
					</div>
					<div class="grid grid-cols-1 md:grid-cols-2 gap-x-4">
						<AFormItem :label="$t('ai.pricing.labelDiscountLabel')">
							<AInput v-model="editorDiscountLabel" :maxlength="50" :placeholder="$t('ai.pricing.discountLabelPlaceholder')" allow-clear />
						</AFormItem>
						<AFormItem :label="$t('ai.pricing.labelPriceChangeNote')">
							<AInput v-model="editorPriceChangeNote" :maxlength="200" :placeholder="$t('ai.pricing.priceChangeNotePlaceholder')" allow-clear />
						</AFormItem>
					</div>
					<AFormItem :label="$t('ai.pricing.labelPriceNote')">
						<ATextarea
							v-model="editorPriceNote"
							:max-length="500"
							:auto-size="{ minRows: 2, maxRows: 4 }"
							:placeholder="$t('ai.pricing.priceNotePlaceholder')"
						/>
					</AFormItem>
				</div>

			</div>
		</AForm>
		</ASpin>
	</AModal>

	<!-- 官方定价基准：二层弹窗（数据源参考价 → 官方价编辑 → 折扣换算填入），与我方定价解耦。
	     误关无损失：官方价改动留在组件 reactive 里，随主弹窗「保存定价」落库才生效 -->
	<AModal
		:visible="officialModalVisible"
		:title="$t('ai.pricing.officialTitle', { model: modelIdStr })"
		:width="'min(880px, 96vw)'"
		:body-style="{ maxHeight: '72vh', overflowY: 'auto' }"
		@cancel="officialModalVisible = false"
		@close="officialModalVisible = false"
	>
		<!-- 官方定价（基准，可人工核对修正；结构与主定价同构，支持全部四种计费模式）。
		     数据源参考价为浮窗（APopover 挂在标题行按钮上），不混入页面内容 -->
		<div class="official-modal-section">
			<div class="official-modal-section-head">
				<h4>{{ $t('ai.pricing.officialSectionTitle') }}</h4>
				<span class="official-modal-section-hint">{{ $t('ai.pricing.officialUnitHint', { symbol: currencySymbol }) }}</span>
				<APopover
					trigger="click"
					position="bottom"
					:content-style="{ padding: '12px', width: 'min(680px, 90vw)' }"
					@popup-visible-change="onSourcesVisibleChange"
				>
					<AButton size="mini" class="official-sources-trigger">
						<template #icon><IconCloudDownload /></template>
						{{ $t('ai.pricing.officialSources') }}
					</AButton>
					<template #content>
						<div class="official-sources-panel">
							<div class="official-sources-panel-head">
								<span class="official-sources-panel-title">{{ $t('ai.pricing.officialSources') }}</span>
								<AButton size="mini" :loading="officialLoading" @click="fetchOfficialPricing">
									<template #icon><IconRefresh /></template>
									{{ $t('ai.pricing.officialRefetch') }}
								</AButton>
							</div>
							<div v-if="officialLoading && !officialData" class="official-reference-state">
								<ASpin />
								<span class="official-loading-text">{{ $t('ai.pricing.officialLoading') }}</span>
							</div>
							<AAlert v-else-if="officialError" type="error" :title="officialError" />
							<div v-else-if="officialData" class="official-source-grid">
								<div v-for="src in officialData.sources" :key="src.source" class="official-source-card">
									<div class="official-source-header">
										<ATag size="small" :color="getOfficialSourceMeta(src.source).color">
											{{ getOfficialSourceMeta(src.source).label }}
										</ATag>
										<template v-if="src.found && src.pricing">
											<ATag v-if="src.provider" size="small" color="orangered">{{ src.provider }}</ATag>
											<ATag v-if="src.mode" size="small">{{ src.mode }}</ATag>
											<ATag v-if="isCurrentBaseline(src)" size="small" color="green">{{ $t('ai.pricing.officialIsBaseline') }}</ATag>
										</template>
									</div>
									<template v-if="src.found && src.pricing">
										<div v-if="src.max_context_tokens || src.max_output_tokens" class="official-source-meta">
											<span v-if="src.max_context_tokens">{{ $t('ai.pricing.officialContextK', { k: (src.max_context_tokens / 1000).toFixed(0) }) }}</span>
											<span v-if="src.max_output_tokens">{{ $t('ai.pricing.officialOutputK', { k: (src.max_output_tokens / 1000).toFixed(0) }) }}</span>
										</div>
										<div class="official-prices">
											<div class="official-price-row">
												<span class="official-price-label">{{ $t('ai.pricing.labelInputPrice') }}</span>
												<span class="official-price-value">{{ formatOfficialPrice(src.pricing.input_price) }} / 1M</span>
											</div>
											<div class="official-price-row">
												<span class="official-price-label">{{ $t('ai.pricing.labelOutputPrice') }}</span>
												<span class="official-price-value">{{ formatOfficialPrice(src.pricing.output_price) }} / 1M</span>
											</div>
											<div class="official-price-row">
												<span class="official-price-label">{{ $t('ai.pricing.labelCacheRead') }}</span>
												<span class="official-price-value">{{ src.pricing.cache_read_price ? formatOfficialPrice(src.pricing.cache_read_price) + ' / 1M' : '—' }}</span>
											</div>
											<div class="official-price-row">
												<span class="official-price-label">{{ $t('ai.pricing.labelCacheCreate') }}</span>
												<span class="official-price-value">{{ src.pricing.cache_creation_price ? formatOfficialPrice(src.pricing.cache_creation_price) + ' / 1M' : '—' }}</span>
											</div>
										</div>
										<AButton
											type="primary"
											size="small"
											long
											:disabled="officialBillingMode === 'per_second'"
											:title="officialBillingMode === 'per_second' ? $t('ai.pricing.officialSourcePerSecondMode') : ''"
											@click="applySourceToOfficial(src.pricing)"
										>{{ $t('ai.pricing.officialAdopt') }}</AButton>
									</template>
									<div v-else class="official-not-found" :class="{ 'official-not-found--error': src.error }">
										{{ src.error ? $t('ai.pricing.sourceUnavailable') : $t('ai.pricing.sourceNotFound') }}
									</div>
								</div>
							</div>
						</div>
					</template>
				</APopover>
			</div>
			<div class="official-mode-row">
				<ARadioGroup v-model="officialBillingMode" type="button" size="small">
					<ARadio v-for="opt in officialBillingModeOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</ARadio>
				</ARadioGroup>
			</div>

			<!-- 四种模式分支：officialItems 保证至少一行（首行由 ensureOfficialFirstRow 兜底），
			     v-if 再防御一次空数组渲染 -->
			<template v-if="officialItems.length > 0">
			<!-- 官方按次定价 -->
			<template v-if="officialBillingMode === 'per_request'">
				<div class="grid grid-cols-2 gap-x-4">
					<AFormItem :label="$t('ai.pricing.officialPerRequestPrice')">
						<AInputNumber
							v-model="officialItems[0].per_request_price"
							:min="0"
							:precision="4"
							:placeholder="$t('ai.pricing.officialPerRequestPlaceholder')"
							class="w-full"
						>
							<template #suffix>{{ $t('ai.pricing.suffixPerRequest', { symbol: currencySymbol }) }}</template>
						</AInputNumber>
					</AFormItem>
				</div>
			</template>

			<!-- 官方按秒定价（数据源无按秒价，按官方公布价格手动填写） -->
			<template v-else-if="officialBillingMode === 'per_second'">
				<PerSecondMatrixEditor :rows="officialPerSecondRows" />
			</template>

			<!-- 官方阶梯定价（与我方阶梯同构：逐档 min/max/输入/输出/缓存价） -->
			<template v-else-if="officialBillingMode === 'tiered'">
				<!-- 必须包在 vertical 表单内：AFormItem 脱离 AForm 时走默认 horizontal 布局，
				     label 与输入框同行会把每列宽度撑成「label+控件」，各档位列宽参差 -->
				<AForm :model="{}" layout="vertical">
					<div v-for="(tier, index) in officialItems" :key="index" class="tier-card">
						<div class="tier-header">
							<div class="tier-range">
								<span class="tier-label">{{ $t('ai.pricing.officialTierLabel', { index: index + 1 }) }}</span>
								<AInputNumber v-model="tier.min_tokens" :min="0" :precision="0" :placeholder="$t('ai.pricing.tierStart')" size="small" class="tier-range-input" />
								<span class="tier-range-sep">~</span>
								<AInputNumber v-if="index < officialItems.length - 1" v-model="tier.max_tokens" :min="0" :precision="0" :placeholder="$t('ai.pricing.tierMax')" size="small" class="tier-range-input" />
								<span v-else class="tier-range-unlimited" :title="$t('ai.pricing.tierUnlimitedTitle')">{{ $t('ai.pricing.tierUnlimited') }}</span>
								<span class="tier-range-unit">tokens</span>
							</div>
							<AButton
								size="mini"
								status="danger"
								:disabled="officialItems.length <= 1"
								@click="removeOfficialTier(index)"
							>{{ $t('monitor.action.del') }}</AButton>
						</div>
						<div class="price-grid">
							<AFormItem :label="$t('ai.pricing.labelInputPrice')">
								<AInputNumber
									v-model="tier.input_price"
									:min="0"
									:precision="4"
									placeholder="0"
									class="w-full"
								>
									<template #suffix>{{ currencySymbol }}/1M</template>
								</AInputNumber>
							</AFormItem>
							<AFormItem :label="$t('ai.pricing.labelOutputPrice')">
								<AInputNumber
									v-model="tier.output_price"
									:min="0"
									:precision="4"
									placeholder="0"
									class="w-full"
								>
									<template #suffix>{{ currencySymbol }}/1M</template>
								</AInputNumber>
							</AFormItem>
						</div>
						<div class="price-grid">
							<AFormItem :label="$t('ai.pricing.officialLabelCacheReadPrice')">
								<AInputNumber
									v-model="tier.cache_read_price"
									:min="0"
									:precision="4"
									class="w-full"
								>
									<template #suffix>{{ currencySymbol }}/1M</template>
								</AInputNumber>
							</AFormItem>
							<AFormItem :label="$t('ai.pricing.officialLabelCacheCreatePrice')">
								<AInputNumber
									v-model="tier.cache_creation_price"
									:min="0"
									:precision="4"
									class="w-full"
								>
									<template #suffix>{{ currencySymbol }}/1M</template>
								</AInputNumber>
							</AFormItem>
							<AFormItem :label="$t('ai.pricing.labelCache1h')" :extra="$t('ai.pricing.officialCache1hExtra')">
								<AInputNumber
									v-model="tier.cache_creation_1h_price"
									:min="0"
									:precision="4"
									:placeholder="$t('ai.pricing.cache1hPlaceholder')"
									class="w-full"
								>
									<template #suffix>{{ currencySymbol }}/1M</template>
								</AInputNumber>
							</AFormItem>
						</div>
					</div>
				</AForm>
				<AButton type="dashed" long class="mt-1" @click="addOfficialTier">{{ $t('ai.pricing.officialAddTier') }}</AButton>
			</template>

			<!-- 官方按量定价 -->
			<template v-else>
				<AForm :model="{}" layout="vertical" class="official-token-pricing-form">
					<div class="price-grid">
						<AFormItem :label="$t('ai.pricing.labelInputPrice')">
							<AInputNumber
								v-model="officialItems[0].input_price"
								:min="0"
								:precision="4"
								placeholder="0"
								class="w-full"
							>
								<template #suffix>{{ currencySymbol }}/1M</template>
							</AInputNumber>
						</AFormItem>
						<AFormItem :label="$t('ai.pricing.labelOutputPrice')">
							<AInputNumber
								v-model="officialItems[0].output_price"
								:min="0"
								:precision="4"
								placeholder="0"
								class="w-full"
							>
								<template #suffix>{{ currencySymbol }}/1M</template>
							</AInputNumber>
						</AFormItem>
					</div>
					<div class="price-grid">
						<AFormItem :label="$t('ai.pricing.labelCacheRead')">
							<AInputNumber
								v-model="officialItems[0].cache_read_price"
								:min="0"
								:precision="4"
								placeholder="0"
								class="w-full"
							>
								<template #suffix>{{ currencySymbol }}/1M</template>
							</AInputNumber>
						</AFormItem>
						<AFormItem :label="$t('ai.pricing.labelCacheCreate')">
							<AInputNumber
								v-model="officialItems[0].cache_creation_price"
								:min="0"
								:precision="4"
								placeholder="0"
								class="w-full"
							>
								<template #suffix>{{ currencySymbol }}/1M</template>
							</AInputNumber>
						</AFormItem>
						<AFormItem :label="$t('ai.pricing.labelCache1h')" :extra="$t('ai.pricing.officialCache1hExtraAll')">
							<AInputNumber
								v-model="officialItems[0].cache_creation_1h_price"
								:min="0"
								:precision="4"
								:placeholder="$t('ai.pricing.cache1hPlaceholder')"
								class="w-full"
							>
								<template #suffix>{{ currencySymbol }}/1M</template>
							</AInputNumber>
						</AFormItem>
					</div>
				</AForm>
			</template>
			</template>

			<!-- 官方的时段定价与参数倍率（与主定价一致：始终展示，不做折叠开关） -->
			<PricingTimeSegmentsEditor
				v-model:enabled="officialTimeEnabled"
				:segments="officialTimeSegments"
				:preview-base="officialPreviewBase"
				:title="$t('ai.pricing.officialSegTitle')"
				:hint="$t('ai.pricing.officialCopyHint')"
			/>
			<PricingParamRulesEditor
				:rules="officialParamRules"
				:title="$t('ai.pricing.officialRulesTitle')"
				:hint="$t('ai.pricing.officialCopyHint')"
			/>
		</div>

		<template #footer>
			<!-- 底部提示占用现有 footer 插槽：左下角说明文字 + 右侧完成按钮 -->
			<div class="official-modal-footer">
				<span class="official-modal-footer-hint">
					{{ $t('ai.pricing.officialFooterHint') }}
				</span>
				<AButton type="primary" @click="officialModalVisible = false">{{ $t('ai.pricing.officialDone') }}</AButton>
			</div>
		</template>
	</AModal>
</template>

<style scoped>
/*
 * 价格输入网格：6 列等分，每个字段占 2 列（一行 3 个）。
 * 固定 11rem 旧方案在 880px 弹窗里右侧留大片空白、输入框偏窄；改 fr 等分后列宽随弹窗自适应，
 * 同时所有字段（含跨档位、跨两行）严格等宽对齐——不再依赖 label/extra 文案长短。
 */
.price-grid {
	display: grid;
	grid-template-columns: repeat(6, minmax(0, 1fr));
	column-gap: 12px;
}

.price-grid > * {
	grid-column: span 2;
	min-width: 0;
}

/* 网格内表单项收紧下间距：默认 16px 在「一行三字段」下会把卡片下半截撑得过空 */
.price-grid > :deep(.arco-form-item) {
	margin-bottom: 10px;
}

/* 窄屏（手机端管理后台）回落 2 列，每字段独占 1 列，避免横向溢出 */
@media (max-width: 767px) {
	.price-grid {
		grid-template-columns: repeat(2, minmax(0, 1fr));
	}

	.price-grid > * {
		grid-column: span 1;
	}
}

/* 区块级脚注：把原先分散在各字段下的留空语义收拢成一行，替代逐字段 extra 长文案 */
.section-footnote {
	margin: 10px 0 0;
	font-size: 12px;
	line-height: 1.7;
	color: var(--ta-text-tertiary);
}

/* 定价面板 footer：左下角计费模式下拉 + 右侧操作按钮（窄屏自动换行） */
.pricing-footer {
	display: flex;
	justify-content: space-between;
	align-items: center;
	gap: 12px;
	flex-wrap: wrap;
}

.pricing-mode-select {
	width: 150px;
	max-width: 150px;
}

.pricing-footer-placeholder {
	flex: 1;
}

.pricing-footer-actions {
	display: flex;
	gap: 8px;
}

.editor-section {
	margin-bottom: 24px;
}

.editor-section-header {
	display: flex;
	align-items: center;
	gap: 12px;
	margin-bottom: 12px;
}

.editor-section-header h3 {
	font-size: 14px;
	font-weight: 600;
	color: var(--ta-text-primary);
	margin: 0;
}

.section-hint {
	font-size: 12px;
	color: var(--ta-text-tertiary);
}

/* 计费模式单选：独占一行；选项多时整体换行，不与右侧官方价工具抢空间 */
.billing-mode-group {
	flex-wrap: wrap;
	row-gap: 4px;
}

.tier-card {
	padding: 12px 16px 4px;
	background: var(--color-fill-1);
	border-radius: 8px;
	margin-bottom: 10px;
}

.tier-header {
	display: flex;
	justify-content: space-between;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
	margin-bottom: 10px;
}

/* 档位标题行内联 Token 区间：序号 + 起止输入，末档无上限为只读文案 */
.tier-range {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
}

.tier-range-input {
	width: 140px;
}

.tier-range-sep,
.tier-range-unit {
	font-size: 12px;
	color: var(--ta-text-tertiary);
}

.tier-range-unlimited {
	font-size: 13px;
	color: var(--ta-text-tertiary);
}

/* 档位序号：加粗深色文字即可承担「档位标识」，不再加底色块（浅灰卡片上白色底块几乎看不出边界，反成瑕疵） */
.tier-label {
	font-size: 13px;
	font-weight: 600;
	color: var(--ta-text-primary);
	white-space: nowrap;
}

/* 计费模式行右上角工具组：官方价状态 + 快速折扣录入 + 折扣重算（靠右对齐，标题行内换行不塌） */
.billing-mode-tools {
	display: flex;
	align-items: center;
	gap: 16px;
	flex-wrap: wrap;
	margin-left: auto;
}

/* 表达式计费下的官方价说明：折扣换算不可用，仅保留折数基准语义 */
.official-quick-note {
	font-size: 12px;
	color: var(--ta-text-tertiary);
	white-space: nowrap;
}

/* 官方价状态标签：颜色区分是否配置；可点击进二层弹窗设置 */
.official-quick {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
}

.official-quick-tag {
	cursor: pointer;
}

.official-quick-input {
	width: 88px;
}

/* 官方价二层弹窗 footer：左下角提示说明 + 右侧完成按钮（复用 footer 插槽，非新增插槽） */
.official-modal-footer {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
}

.official-modal-footer-hint {
	min-width: 0;
	font-size: 12px;
	color: var(--ta-text-tertiary);
	text-align: left;
}

@media (max-width: 639px) {
	.official-modal-footer {
		flex-direction: column-reverse;
		align-items: stretch;
	}

	.official-modal-footer-hint {
		text-align: center;
	}
}

.official-modal-section {
	margin-bottom: 20px;
}

.official-modal-section-head {
	display: flex;
	align-items: center;
	gap: 10px;
	margin-bottom: 10px;
}

.official-modal-section-head h4 {
	margin: 0;
	font-size: 13px;
	font-weight: 600;
	color: var(--ta-text-primary);
}

.official-modal-section-hint {
	font-size: 12px;
	color: var(--ta-text-tertiary);
}

/* 官方价数据源参考价：浮窗触发按钮推到标题行右侧 */
.official-sources-trigger {
	margin-left: auto;
}

/* 数据源参考价浮窗面板（宽度经 APopover content-style 设定，内容随触发元素渲染） */
.official-sources-panel {
	max-height: 56vh;
	overflow-y: auto;
}

.official-sources-panel-head {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	margin-bottom: 10px;
}

.official-sources-panel-title {
	font-size: 13px;
	font-weight: 600;
	color: var(--ta-text-primary);
}

.official-reference-state {
	display: flex;
	align-items: center;
	justify-content: center;
	gap: 12px;
	min-height: 120px;
}

.official-loading-text {
	font-size: 12px;
	color: var(--ta-text-tertiary);
}

/* 官方价二层弹窗：模式切换行 */
.official-mode-row {
	margin-bottom: 12px;
}

.official-source-grid {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	gap: 10px;
}

.official-source-card {
	display: flex;
	flex-direction: column;
	min-width: 0;
	padding: 12px;
	border: 1px solid var(--color-border);
	border-radius: 6px;
	background: var(--color-bg-1);
	box-shadow: var(--ta-shadow-card);
	transition: border-color var(--ta-duration-fast), box-shadow var(--ta-duration-fast);
}

.official-source-card:hover {
	border-color: var(--color-primary-4);
	box-shadow: var(--ta-shadow-hover);
}

.official-source-header {
	display: flex;
	align-items: center;
	gap: 6px;
	flex-wrap: wrap;
	min-height: 24px;
}

.official-source-meta {
	display: flex;
	gap: 12px;
	margin-top: 6px;
	font-size: 12px;
	color: var(--ta-text-tertiary);
}

.official-prices {
	margin: 8px 0 10px;
}

.official-price-row {
	display: flex;
	justify-content: space-between;
	align-items: center;
	padding: 4px 0;
}

.official-price-label {
	font-size: 13px;
	color: var(--ta-text-secondary);
}

.official-price-value {
	font-size: 13px;
	font-weight: 500;
	color: var(--ta-text-primary);
	font-family: monospace;
}

.official-not-found {
	display: flex;
	align-items: center;
	min-height: 76px;
	font-size: 13px;
	color: var(--ta-text-tertiary);
}

.official-not-found--error {
	color: rgb(var(--danger-6));
}

@media (max-width: 639px) {
	.official-source-grid {
		grid-template-columns: 1fr;
	}
}
</style>
