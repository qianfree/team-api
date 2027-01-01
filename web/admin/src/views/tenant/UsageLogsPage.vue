<script setup lang="ts">
import { ref, reactive, computed, onMounted, onActivated, onDeactivated, onUnmounted, watch, h } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import {
	Message, Tag, Tooltip, Space, Button,
} from '@arco-design/web-vue'
import { I18nT } from 'vue-i18n'
import { IconSave, IconFile, IconBarChart, IconCamera, IconExclamationCircle, IconSync, IconExport, IconDownload } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import TableStats from '@/components/TableStats.vue'
import request from '@/utils/request'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import FilterBar, { type FilterChip } from '@/components/FilterBar.vue'
import { FilterItem } from '@/components/filter-grid'
import TableColumnSetting from '@/components/TableColumnSetting.vue'
import { useTableColumns } from '@/composables/useTableColumns'
import { useExport } from '@/composables/useExport'
import { useDateRange } from '@/composables/useDateRange'
import { useTenantOptions } from '@/composables/useTenantOptions'
import { useIsMobile } from '@/composables/useIsMobile'
import { displayCurrency, formatBilling } from '@/composables/useCurrency'
import { hasPermission } from '@/utils/permission'
import { renderRequestMetaCell, requestMetaEntries } from '@/utils/requestMeta'
import { tr } from '@/i18n'

const { defaultEnd, defaultTodayRange, quickDateRanges } = useDateRange()
const isMobileView = useIsMobile()

const loading = ref(false)
const summaryLoading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({
	current: 1,
	pageSize: 20,
	total: 0,
	showPageSize: true,
	pageSizeOptions: [10, 20, 50, 100],
})
const summary = ref<{
	total_cost: number
	total_output_tokens: number
	cache_read_ratio: number
} | null>(null)

// 用于判断是否需要重新加载统计数据的筛选条件快照
let lastSummaryFilters = ''

const filterId = ref<number | undefined>(undefined)
const filterTenantId = ref<number | undefined>(undefined)
const filterUserId = ref<number | undefined>(undefined)
const filterModel = ref<string | undefined>(undefined)
const filterApiKeyId = ref<number | undefined>(undefined)
const filterRequestType = ref<string | undefined>(undefined)
const filterChannelId = ref<number | undefined>(undefined)
const filterStatus = ref<string | undefined>(undefined)
const filterUpstreamRequestId = ref<string | undefined>(undefined)
const filterDateRange = ref<string[]>(defaultTodayRange())

const modelOptions = ref<{ label: string; value: string }[]>([])
const channelOptions = ref<{ label: string; value: number }[]>([])

// 租户下拉：远程搜索 + 防抖（共享 composable）
const { tenantOptions, fetchTenantOptions, handleTenantSearch } = useTenantOptions()

const statusOptions = [
	{ label: tr('tenant.enum.usageSuccess'), value: 'success' },
	{ label: tr('tenant.enum.usageFailed'), value: 'error' },
	{ label: tr('tenant.enum.usageTimeout'), value: 'timeout' },
	{ label: tr('tenant.enum.usageCancelled'), value: 'cancelled' },
]

const requestTypeOptions = [
	{ label: tr('tenant.enum.reqSync'), value: '1' },
	{ label: tr('tenant.enum.reqStream'), value: '2' },
	{ label: tr('tenant.enum.reqAsync'), value: '3' },
	{ label: tr('tenant.enum.reqWebsocket'), value: '4' },
]

// 模型下拉数据：专用不分页接口 /admin/models/options，一次拉回全部 active 模型后本地过滤。
// 不用 /admin/models 列表接口——那是模型管理页的重接口（分页 + 定价 JSONB 展开 +
// 渠道能力联表），仅取 model_id / model_name 做下拉纯属浪费。
async function fetchModelOptions() {
	try {
		const res: any = await request.get('/admin/models/options')
		const list = res.data?.data?.list || []
		modelOptions.value = list.map((m: any) => ({
			label: m.model_name || m.model_id,
			value: m.model_id,
		}))
	} catch {
		modelOptions.value = []
	}
}

// 模型下拉本地过滤：候选是全量模型，label 用的是 model_name、value 是 model_id，
// 只在 label 上匹配会让「显示名不含 model_id」的模型（如中文显示名）搜不到。
// 这里对齐原先服务端 model_id LIKE ? OR model_name LIKE ? 的口径，name 与 id 任一命中即可。
function filterModelOption(input: string, option: any): boolean {
	const keyword = input.toLowerCase()
	return String(option?.label ?? '').toLowerCase().includes(keyword)
		|| String(option?.value ?? '').toLowerCase().includes(keyword)
}

// 渠道下拉数据：专用不分页接口 /admin/channels/options，返回全部渠道（含已停用，
// 历史日志要能按停用渠道筛选），一次拉全量后本地过滤。
// 不用 /admin/channels——那是渠道管理列表（分页 + 健康度联表 + 运行态 + 上限 100 条）。
async function fetchChannelOptions() {
	try {
		const res: any = await request.get('/admin/channels/options')
		const list = res.data?.data?.list || []
		channelOptions.value = list.map((c: any) => ({
			label: c.name ? `${c.name} (#${c.id})` : `#${c.id}`,
			value: c.id,
		}))
	} catch {
		channelOptions.value = []
	}
}

const statusTagColor: Record<string, string> = {
	success: 'green',
	failed: 'red',
	error: 'red',
	interrupted: 'orangered',
	timeout: 'orangered',
	cancelled: 'gray',
}

const statusLabel: Record<string, string> = {
	success: tr('tenant.enum.usageSuccess'),
	failed: tr('tenant.enum.usageFailed'),
	error: tr('tenant.enum.usageFailed'),
	interrupted: tr('tenant.enum.usageInterrupted'),
	timeout: tr('tenant.enum.usageTimeout'),
	cancelled: tr('tenant.enum.usageCancelled'),
}

const requestTypeLabel: Record<string, string> = {
	'1': tr('tenant.enum.reqSync'),
	'2': tr('tenant.enum.reqStream'),
	'3': tr('tenant.enum.reqAsync'),
	'4': tr('tenant.enum.reqWebsocket'),
}

const requestTypeColor: Record<string, string> = {
	'1': 'gray',
	'2': 'blue',
	'3': 'orange',
	'4': 'purple',
}

const billingModeLabel: Record<string, string> = {
	token: tr('tenant.enum.billingToken'),
	per_request: tr('tenant.enum.billingPerRequest'),
	tiered: tr('tenant.enum.billingTiered'),
	per_second: tr('tenant.enum.billingPerSecond'),
	special: tr('tenant.enum.billingSpecial'),
	formula: tr('tenant.enum.billingFormula'),
}

// 流结束原因：client_gone（流中途断开，客户端已收到部分输出，需排查网关/网络）与
// client_gone_no_resp（首字节前断开，客户端未收到任何输出——多为客户端后台任务
// 超时或用户提前取消，排障方向在客户端）是两种不同形态，前者才值得告警
const streamEndReasonLabel: Record<string, string> = {
	done: tr('tenant.enum.streamDone'),
	client_gone: tr('tenant.enum.streamClientGone'),
	client_gone_no_resp: tr('tenant.enum.streamClientGoneNoResp'),
	timeout: tr('tenant.enum.streamTimeout'),
	upstream_truncated: tr('tenant.enum.streamUpstreamTruncated'),
	handler_stop: tr('tenant.enum.streamHandlerStop'),
	scanner_err: tr('tenant.enum.streamScannerErr'),
	ping_fail: tr('tenant.enum.streamPingFail'),
	eof: tr('tenant.enum.streamEof'),
	panic: tr('tenant.enum.streamPanic'),
	error: tr('tenant.enum.streamError'),
}

const streamEndReasonColor: Record<string, string> = {
	done: 'green',
	client_gone: 'red',
	client_gone_no_resp: 'gray',
	timeout: 'orange',
	upstream_truncated: 'red',
	handler_stop: 'orange',
	scanner_err: 'red',
	ping_fail: 'orange',
	eof: 'orange',
	panic: 'red',
	error: 'red',
}

const billingModeColor: Record<string, string> = {
	token: 'gray',
	per_request: 'blue',
	tiered: 'arcoblue',
	per_second: 'green',
	special: 'orange',
	formula: 'purple',
}

const billingSourceLabel: Record<string, string> = {
	base: tr('tenant.enum.sourceBase'),
	tenant_custom: tr('tenant.enum.sourceTenantCustom'),
	tenant: tr('tenant.enum.sourceTenant'),
	custom: tr('tenant.enum.sourceCustom'),
	plan: tr('tenant.enum.sourcePlan'),
	// 历史值：2026-10 前失败/超时任务行曾写 "task"，现统一为定价来源语义；保留翻译供存量行展示，勿删
	task: tr('tenant.enum.sourceTask'),
}

const detailVisible = ref(false)
// 计费快照默认折叠，需要时展开查看定价/倍率等审计细节
const snapshotCollapsed = ref(true)
const detailLog = ref<any>(null)
const router = useRouter()

// 费用格式化：bil 层本位币直显，符号跟随 displayCurrency
// toolUsageText 工具调用计数 JSON（如 {"web_search": 3}）转展示文本（"web_search×3"），
// 解析失败或为空返回空串（费用行只展示金额，sub 留空）
function toolUsageText(raw: unknown): string {
	if (!raw || typeof raw !== 'string') return ''
	try {
		const obj = JSON.parse(raw)
		if (!obj || typeof obj !== 'object' || Array.isArray(obj)) return ''
		const parts = Object.entries(obj as Record<string, unknown>)
			.filter(([, n]) => Number(n) > 0)
			.map(([tool, n]) => `${tool}×${Number(n)}`)
		return parts.join('，')
	} catch {
		return ''
	}
}

function formatCost(n: number): string {
	if (n == null || isNaN(n)) return formatBilling(0, 6)
	return formatBilling(n, 6)
}

function formatMs(n: number): string {
	if (n == null || n <= 0) return '-'
	return n < 1000 ? `${n}ms` : `${(n / 1000).toFixed(2)}s`
}

// 耗时分级着色：按三档阈值返回 绿/蓝/橙，超出最大档返回红色（输入毫秒）
function durationColor(ms: number, thresholds: [number, number, number]): string {
	if (ms == null || ms <= 0) return 'inherit'
	if (ms < thresholds[0]) return '#00b42a' // 绿色：优
	if (ms < thresholds[1]) return '#165dff' // 蓝色：良
	if (ms < thresholds[2]) return '#ff7d00' // 橙色：中
	return '#f53f3f' // 红色：差
}

// 延迟分级：<30s 绿 / <60s 蓝 / <180s 橙 / ≥180s 红
function latencyColor(ms: number): string {
	return durationColor(ms, [30000, 60000, 180000])
}

// TTFT 分级：<3s 绿 / <10s 蓝 / <30s 橙 / ≥30s 红
function ttftColor(ms: number): string {
	return durationColor(ms, [3000, 10000, 30000])
}

function formatTime(s: string): string {
	if (!s) return '-'
	return s.replace('T', ' ').substring(0, 19)
}

// 格式化金额（bil 层本位币，保留2位小数）
function formatMoney(amount: number): string {
	if (amount == null || isNaN(amount)) return formatBilling(0, 2)
	return formatBilling(amount, 2)
}

// 格式化数字（添加千分位）
function formatNumber(num: number): string {
	if (num == null || isNaN(num)) return '0'
	return num.toLocaleString()
}

function hasUpstreamModel(log: any): boolean {
	return log.upstream_model && log.upstream_model !== log.model_name && log.upstream_model !== ''
}

function totalTokens(log: any): number {
	return (log.input_tokens || 0) + (log.output_tokens || 0) +
		(log.cache_creation_tokens || 0) + (log.cache_read_tokens || 0) +
		(log.cache_creation_5m_tokens || 0) + (log.cache_creation_1h_tokens || 0) +
		(log.reasoning_tokens || 0) + (log.audio_input_tokens || 0) +
		(log.audio_output_tokens || 0) + (log.image_output_tokens || 0)
}

function parseSnapshot(log: any): any {
	if (!log?.billing_snapshot) return null
	try {
		return typeof log.billing_snapshot === 'string' ? JSON.parse(log.billing_snapshot) : log.billing_snapshot
	} catch {
		return null
	}
}

// 计费快照解析结果：computed 只解析一次，避免模板里几十处调用反复 JSON.parse
const snapshot = computed(() => parseSnapshot(detailLog.value))

// 快照 token_costs 的 key → 中文标签（TTL 桶按语义命名：标准 = 5m/30m，长时 = 1h/12h）
const tokenCostLabels: Record<string, string> = {
	input: tr('tenant.usage.tcInput'),
	output: tr('tenant.usage.tcOutput'),
	cache_read: tr('tenant.usage.rCacheRead'),
	cache_creation: tr('tenant.usage.rCacheCreate'),
	cache_creation_5m: tr('tenant.usage.rCacheCreate5m'),
	cache_creation_1h: tr('tenant.usage.rCacheCreate1h'),
}

// 快照 ratio_multipliers 的 key → 中文标签（任务路径附加乘数：视频输入折扣、
// 画质/时长倍率、参数倍率等；未收录的 key 原样展示）
const ratioMultiplierLabels: Record<string, string> = {
	video_input: tr('tenant.usage.rmVideoInput'),
	quality: tr('tenant.usage.rmQuality'),
	duration_multiplier: tr('tenant.usage.rmDuration'),
	param_multiplier: tr('tenant.usage.rmParam'),
}

// 快照附加乘数 → 排序后的键值列表：=1 不展示（后端如实记录乘数=1 的项），
// 历史快照无 ratio_multipliers 字段时返回空。键排序保证展示顺序稳定（后端 map 无序）
function snapshotExtraRatios(sp: any): Array<[string, number]> {
	const ratios = sp?.multipliers?.ratio_multipliers
	if (!ratios) return []
	return Object.entries(ratios)
		.filter(([, v]) => typeof v === 'number' && v > 0 && v !== 1)
		.sort((a, b) => a[0].localeCompare(b[0]))
}

// 综合倍率：租户 × 时段 × 附加乘数连乘，与后端 buildTokenCosts 的乘数链一致
// （Token 费用行算式中的 multiplier 即该值）。历史快照缺失的字段按 1 跳过
function snapshotCombinedMultiplier(sp: any): number {
	const m = sp?.multipliers
	if (!m) return 1
	let combined = m.tenant_multiplier || 1
	if (m.time_multiplier && m.time_multiplier > 0) combined *= m.time_multiplier
	for (const [, v] of snapshotExtraRatios(sp)) combined *= v
	// 表达式计费分项的行乘数含请求规则倍率（仅可拆分明细时后端填充 rule_multiplier）
	if (sp?.formula?.items?.length && sp.formula.rule_multiplier > 0) combined *= sp.formula.rule_multiplier
	return combined
}

// 表达式计费变量 → 展示名（与后端 formula.VarLabel 同步；u:/header:/param: 带来源前缀）
const formulaVarLabels: Record<string, string> = {
	p: tr('tenant.usage.tcInput'),
	c: tr('tenant.usage.tcOutput'),
	ctx: tr('tenant.usage.fvCtx'),
	cr: tr('tenant.usage.rCacheRead'),
	cc: tr('tenant.usage.rCacheCreate5m'),
	cc1h: tr('tenant.usage.rCacheCreate1h'),
	img: tr('tenant.usage.fvImg'),
	img_o: tr('tenant.usage.fvImgO'),
	ai: tr('tenant.usage.rAudioIn'),
	ao: tr('tenant.usage.rAudioOut'),
	rt: tr('tenant.usage.fvRt'),
	image_count: tr('tenant.usage.fvImageCount'),
	seconds: tr('tenant.usage.fvSeconds'),
}

function formulaVarLabel(key: string): string {
	if (formulaVarLabels[key]) return `${formulaVarLabels[key]} (${key})`
	if (key.startsWith('u:')) return tr('tenant.usage.varMetered', { name: key.slice(2) })
	if (key.startsWith('header:')) return tr('tenant.usage.varHeader', { name: key.slice(7) })
	if (key.startsWith('param:')) return tr('tenant.usage.varParam', { name: key.slice(6) })
	return key
}

// 表达式计费变量取值 → 排序后的展示列表（数值千分位，空值标注）
function formulaVarEntries(sp: any): Array<[string, string]> {
	const vars = sp?.formula?.vars
	if (!vars) return []
	return Object.keys(vars)
		.sort()
		.map((k) => {
			const v = vars[k]
			if (v === null || v === undefined || v === '') return [k, tr('tenant.usage.varEmpty')]
			return [k, typeof v === 'number' ? v.toLocaleString() : String(v)]
		})
}

// 表达式计费分项算式：token 类按每 1M 单价，其余按每单位单价；乘数 ≠1 时显式进入算式
function formulaItemText(item: any): string {
	const mult = item.multiplier && item.multiplier !== 1 ? ` × ${item.multiplier}` : ''
	const qty = (item.quantity || 0).toLocaleString()
	if (item.per_million) {
		return `${qty} tokens × ${formatBilling(item.unit_price || 0, 6)}/1M${mult}`
	}
	const unit = item.unit || ''
	return `${qty}${unit ? ' ' + unit : ''} × ${formatBilling(item.unit_price || 0, 6)}${unit ? '/' + unit : ''}${mult}`
}

// 快照计费模式是否为 token 语义（token/tiered 展示每 1M 单价行；
// per_request/per_second/special 的输入输出价恒 0，展示会误导）
function snapshotIsTokenPricing(sp: any): boolean {
	const mode = sp?.pricing?.billing_mode
	return mode === 'token' || mode === 'tiered' || !mode
}

// 快照按秒矩阵 → 排序后的规格列表（数字序，"*" 兜底档排最后；仅 per_second/special 携带）
function snapshotPerSecondEntries(sp: any): Array<[string, number]> {
	const prices = sp?.pricing?.per_second_prices
	if (!prices) return []
	return Object.entries(prices)
		.filter(([, v]) => Number(v) > 0)
		.sort(([a], [b]) => {
			if (a === '*') return 1
			if (b === '*') return -1
			return a.localeCompare(b, undefined, { numeric: true })
		})
}

// 快照是否有 token 费用明细（视频等按秒/特殊任务 token 恒 0，隐藏空块）
function snapshotHasTokenCosts(sp: any): boolean {
	// 表达式计费没有逐类 token 单价，分项见「表达式费用计算」块
	if (sp?.pricing?.billing_mode === 'formula') return false
	return Object.values(sp?.token_costs || {}).some((tc: any) => (tc?.tokens || 0) > 0)
}

// 消费明细小票行：divider=true 渲染分隔线，strong=true 渲染小计行，total=true 渲染合计行
interface ReceiptRow {
	label?: string
	value?: string
	sub?: string
	valueClass?: string
	strong?: boolean
	total?: boolean
	divider?: boolean
}

function tokenRow(label: string, tokens: number | null | undefined): ReceiptRow {
	return { label, value: (tokens || 0).toLocaleString() }
}

// 小票行数据驱动生成，替代手写重复模板
const receiptRows = computed<ReceiptRow[]>(() => {
	const d = detailLog.value
	if (!d) return []
	const rows: ReceiptRow[] = [
		tokenRow(tr('tenant.usage.rInTokens'), d.input_tokens),
		tokenRow(tr('tenant.usage.rOutTokens'), d.output_tokens),
	]
	if ((d.cache_read_tokens || 0) > 0) rows.push(tokenRow(tr('tenant.usage.rCacheRead'), d.cache_read_tokens))
	if ((d.cache_creation_tokens || 0) > 0) rows.push(tokenRow(tr('tenant.usage.rCacheCreate'), d.cache_creation_tokens))
	if ((d.cache_creation_5m_tokens || 0) > 0) rows.push(tokenRow(tr('tenant.usage.rCacheCreate5m'), d.cache_creation_5m_tokens))
	if ((d.cache_creation_1h_tokens || 0) > 0) rows.push(tokenRow(tr('tenant.usage.rCacheCreate1h'), d.cache_creation_1h_tokens))
	if ((d.reasoning_tokens || 0) > 0) rows.push(tokenRow(tr('tenant.usage.rReasoning'), d.reasoning_tokens))
	if ((d.audio_input_tokens || 0) > 0) rows.push(tokenRow(tr('tenant.usage.rAudioIn'), d.audio_input_tokens))
	if ((d.audio_output_tokens || 0) > 0) rows.push(tokenRow(tr('tenant.usage.rAudioOut'), d.audio_output_tokens))
	if ((d.image_output_tokens || 0) > 0) rows.push(tokenRow(tr('tenant.usage.rImageOut'), d.image_output_tokens))
	if ((d.image_count || 0) > 0) rows.push({ label: tr('tenant.usage.rImages'), value: tr('tenant.usage.rImagesValue', { count: d.image_count }), sub: d.image_size ? tr('tenant.usage.rImagesSub', { size: d.image_size }) : '' })
	// Token 合计行
	rows.push({ label: tr('tenant.usage.rTokensTotal'), value: totalTokens(d).toLocaleString(), strong: true })
	rows.push({ divider: true })
	rows.push({ label: tr('tenant.usage.rInputCost'), value: formatCost(d.input_cost || 0) })
	rows.push({ label: tr('tenant.usage.rOutputCost'), value: formatCost(d.output_cost || 0) })
	if ((d.cache_creation_cost || 0) > 0) rows.push({ label: tr('tenant.usage.rCacheCreateCost'), value: formatCost(d.cache_creation_cost) })
	if ((d.cache_read_cost || 0) > 0) rows.push({ label: tr('tenant.usage.rCacheReadCost'), value: formatCost(d.cache_read_cost) })
	// 工具调用附加费（联网搜索/云端工具按次计费，已含在基础/实际费用中）：sub 展示各工具调用次数
	if ((d.tool_surcharge_cost || 0) > 0) {
		rows.push({ label: tr('tenant.usage.rToolSurcharge'), value: formatCost(d.tool_surcharge_cost), sub: toolUsageText(d.tool_usage) })
	}
	const rm = d.rate_multiplier
	rows.push({
		label: tr('tenant.usage.rRateMultiplier'),
		value: rm && rm !== 1 ? `${rm.toFixed(4)}x` : '-',
		valueClass: rm && rm !== 1 ? (rm < 1 ? 'text-success' : 'text-warning') : undefined,
	})
	rows.push({ label: tr('tenant.usage.rBaseCost'), value: formatCost(d.total_cost || 0) })
	rows.push({ label: tr('tenant.usage.rPricingSource'), value: billingSourceLabel[d.billing_source] || d.billing_source || '-' })
	if ((d.pre_deduct_amount || 0) > 0 || (d.refund_amount || 0) > 0 || (d.supplement_amount || 0) > 0) {
		rows.push({ divider: true })
		rows.push({ label: tr('tenant.usage.rPreDeduct'), value: formatCost(d.pre_deduct_amount) })
		if ((d.refund_amount || 0) > 0) rows.push({ label: tr('tenant.usage.rRefunded'), value: formatCost(d.refund_amount), valueClass: 'text-success' })
		if ((d.supplement_amount || 0) > 0) rows.push({ label: tr('tenant.usage.rSupplement'), value: formatCost(d.supplement_amount), valueClass: 'text-warning' })
	}
	rows.push({ divider: true })
	rows.push({ label: tr('tenant.usage.rActualCost'), value: formatCost(d.actual_cost || 0), total: true })
	return rows
})

function copyText(text: string) {
	navigator.clipboard.writeText(text).then(() => {
		Message.success(tr('layout.update.copied'))
	}).catch(() => {})
}

function viewAuditLog(requestId: string, taskId?: string) {
	const query: Record<string, string> = {}
	if (taskId) query.task_id = taskId
	else query.request_id = requestId
	router.push({ name: 'AdminRequestAuditLogs', query })
}

// 详情弹窗改为按 id 拉取：列表接口只返回表格展示字段，
// billing_snapshot / billing_summary / user_agent / error_message 等大字段经详情接口按需加载
const detailLoading = ref(false)

async function openDetail(record: any) {
	// 每次打开重置为折叠，避免上一条记录的快照展开状态带入
	snapshotCollapsed.value = true
	detailVisible.value = true
	detailLoading.value = true
	detailLog.value = null
	try {
		const res: any = await request.get(`/admin/usage-logs/${record.id}`)
		detailLog.value = res.data?.data || null
	} catch {
		detailLog.value = null
	} finally {
		detailLoading.value = false
	}
}

function tooltipRow(label: string, value: string, valueClass = 'dark-tooltip-value') {
	return h('div', { class: 'dark-tooltip-row' }, [
		h('span', { class: 'dark-tooltip-label' }, label),
		h('span', { class: valueClass }, value),
	])
}

const baseColumns: TableColumnData[] = [
	{
		title: tr('monitor.col.time'), dataIndex: 'created_at', width: 160,
		render({ record }) {
			return h('span', { style: 'white-space: nowrap' }, formatTime(record.created_at))
		},
	},
	{
		title: tr('tenant.usage.fpTenant'), dataIndex: 'tenant_name', width: 120, ellipsis: true,
		render({ record }) { return record.tenant_name || record.tenant_id },
	},
	{
		title: tr('tenant.usage.colUserProject'), dataIndex: 'username', minWidth: 120, ellipsis: true,
		render({ record }) {
			if (record.project_name) return h('span', { style: 'color: #165dff' }, record.project_name)
			return record.username || '-'
		},
	},
	{
		title: tr('tenant.usage.fpApiKey'), dataIndex: 'api_key_name', minWidth: 120, ellipsis: true,
		render({ record }) { return record.api_key_name || record.api_key_id || '-' },
	},
	{
		title: tr('monitor.col.model'), dataIndex: 'model_name', width: 200,
		render({ record }) {
			// 思考强度并入模型列：模型名下方小字展示，有值才渲染
			const lines = [h('div', { style: 'font-weight: 500' }, record.model_name)]
			if (hasUpstreamModel(record)) lines.push(h('div', { class: 'upstream-model' }, `↳ ${record.upstream_model}`))
			if (record.reasoning_effort) {
				lines.push(h('div', { class: 'reasoning-effort-line' }, tr('tenant.usage.reasoningEffortPrefix', { effort: record.reasoning_effort })))
			}
			return h('div', lines)
		},
	},
	{ title: tr('monitor.col.channel'), dataIndex: 'channel_name', minWidth: 160, ellipsis: true },
	{
		title: tr('tenant.usage.fpType'), dataIndex: 'request_type', width: 130,
		render({ record }) {
			const tags = [
				h(Tag, { color: requestTypeColor[record.request_type], size: 'small' }, () => requestTypeLabel[record.request_type] || '-'),
			]
			if (record.billing_mode) {
				tags.push(h(Tag, { color: billingModeColor[record.billing_mode], size: 'small' }, () => billingModeLabel[record.billing_mode] || record.billing_mode))
			}
			return h(Space, { size: 4 }, () => tags)
		},
	},
	{
		title: tr('tenant.usage.sectionSpec'), dataIndex: 'request_meta', width: 170,
		render({ record }) {
			return renderRequestMetaCell(record.request_meta)
		},
	},
	{
		title: 'Token', dataIndex: 'tokens', width: 180,
		render({ record }) {
			const tooltipContent = [
				h('div', { class: 'dark-tooltip-title' }, tr('tenant.usage.tooltipTokens')),
				tooltipRow(tr('tenant.usage.rInTokens'), (record.input_tokens || 0).toLocaleString()),
				tooltipRow(tr('tenant.usage.rOutTokens'), (record.output_tokens || 0).toLocaleString()),
				tooltipRow(tr('tenant.usage.rCacheCreate'), (record.cache_creation_tokens || 0).toLocaleString()),
				tooltipRow(tr('tenant.usage.rCacheRead'), (record.cache_read_tokens || 0).toLocaleString()),
				tooltipRow(tr('tenant.usage.rCacheCreate5m'), (record.cache_creation_5m_tokens || 0).toLocaleString()),
				tooltipRow(tr('tenant.usage.rCacheCreate1h'), (record.cache_creation_1h_tokens || 0).toLocaleString()),
				record.reasoning_tokens > 0 ? tooltipRow(tr('tenant.usage.rReasoning'), record.reasoning_tokens.toLocaleString()) : null,
				record.audio_input_tokens > 0 ? tooltipRow(tr('tenant.usage.rAudioIn'), record.audio_input_tokens.toLocaleString()) : null,
				record.audio_output_tokens > 0 ? tooltipRow(tr('tenant.usage.rAudioOut'), record.audio_output_tokens.toLocaleString()) : null,
				record.image_output_tokens > 0 ? tooltipRow(tr('tenant.usage.rImageOut'), record.image_output_tokens.toLocaleString()) : null,
				h('div', { class: 'dark-tooltip-divider' }),
				h('div', { class: 'dark-tooltip-row' }, [
					h('span', { class: 'dark-tooltip-label' }, tr('tenant.usage.tooltipTotal')),
					h('span', { class: 'dark-tooltip-total' }, totalTokens(record).toLocaleString()),
				]),
			].filter(Boolean)

			return h(Tooltip, {
				backgroundColor: '#1e293b',
				popupStyle: { padding: 0, borderRadius: '8px' },
				position: 'right',
			}, {
				default: () => h('div', { class: 'token-cell' }, [
					h('div', { class: 'token-row' }, [
						h('span', { class: 'token-item', style: 'color: #18a058', 'aria-label': tr('tenant.usage.ariaIn', { count: (record.input_tokens || 0).toLocaleString() }) }, [
							h('span', { class: 'token-symbol', 'aria-hidden': 'true' }, '↑'),
							h('span', { class: 'token-value' }, (record.input_tokens || 0).toLocaleString()),
						]),
						h('span', { class: 'token-item', style: 'color: #722ed1', 'aria-label': tr('tenant.usage.ariaOut', { count: (record.output_tokens || 0).toLocaleString() }) }, [
							h('span', { class: 'token-symbol', 'aria-hidden': 'true' }, '↓'),
							h('span', { class: 'token-value' }, (record.output_tokens || 0).toLocaleString()),
						]),
            h('span', { class: 'token-item', style: 'color: #0fc6c2', 'aria-label': tr('tenant.usage.ariaCacheRead', { count: (record.cache_read_tokens || 0).toLocaleString() }) }, [
              h('span', { class: 'token-symbol', 'aria-hidden': 'true' }, '⚡'),
              h('span', { class: 'token-value' }, (record.cache_read_tokens || 0).toLocaleString()),
            ]),
						h('span', { class: 'token-item', style: 'color: #ff7d00', 'aria-label': tr('tenant.usage.ariaCacheWrite', { count: (record.cache_creation_tokens || 0).toLocaleString() }) }, [
							h(IconSave, { size: 13, 'aria-hidden': 'true' }),
							h('span', { class: 'token-value' }, (record.cache_creation_tokens || 0).toLocaleString()),
						]),

					]),
				]),
				content: () => h('div', { class: 'dark-tooltip' }, tooltipContent),
			})
		},
	},
	{
		title: tr('tenant.recent.colCost'), dataIndex: 'cost', width: 100,
		render({ record }) {
			const tooltipContent = [
				h('div', { class: 'dark-tooltip-title' }, tr('tenant.usage.tooltipCost')),
				tooltipRow(tr('tenant.usage.rInputCost'), formatCost(record.input_cost || 0)),
				tooltipRow(tr('tenant.usage.rOutputCost'), formatCost(record.output_cost || 0)),
				record.cache_creation_cost > 0 ? tooltipRow(tr('tenant.usage.rCacheCreateCost'), formatCost(record.cache_creation_cost)) : null,
				record.cache_read_cost > 0 ? tooltipRow(tr('tenant.usage.rCacheReadCost'), formatCost(record.cache_read_cost)) : null,
				record.rate_multiplier && record.rate_multiplier !== 1
					? h('div', { class: 'dark-tooltip-row' }, [
						h('span', { class: 'dark-tooltip-label' }, tr('tenant.usage.rRateMultiplier')),
						h('span', { class: 'dark-tooltip-highlight' }, `${record.rate_multiplier.toFixed(4)}x`),
					])
					: null,
				h('div', { class: 'dark-tooltip-divider' }),
				tooltipRow(tr('tenant.usage.rBaseCost'), formatCost(record.total_cost || 0)),
				h('div', { class: 'dark-tooltip-row' }, [
					h('span', { class: 'dark-tooltip-label' }, tr('tenant.usage.rActualCost')),
					h('span', { class: 'dark-tooltip-success' }, formatCost(record.actual_cost || 0)),
				]),
			].filter(Boolean)

			return h(Tooltip, {
				backgroundColor: '#1e293b',
				popupStyle: { padding: 0, borderRadius: '8px' },
				position: 'right',
			}, {
				default: () => h('div', { class: 'cost-cell' }, [
					h('span', { class: 'cost-value' }, formatCost(record.actual_cost || record.total_cost)),
				]),
				content: () => h('div', { class: 'dark-tooltip' }, tooltipContent),
			})
		},
	},
	{
		title: tr('tenant.usage.colLatency'), dataIndex: 'latency_ms', width: 100,
		render({ record }) {
			const items: any[] = [
				h('div', { class: 'time-text', style: { color: latencyColor(record.latency_ms) } }, formatMs(record.latency_ms)),
			]
			if (record.first_token_ms > 0) {
				items.push(h('div', { class: 'sub-text', style: { fontSize: '11px', color: ttftColor(record.first_token_ms) } }, `TTFT ${formatMs(record.first_token_ms)}`))
			}
			return h('div', { style: 'line-height: 1.4' }, items)
		},
	},
	{
		title: tr('monitor.col.status'), dataIndex: 'status', width: 130,
		render({ record }) {
			const items: any[] = [
				h(Tag, { color: statusTagColor[record.status], size: 'small' }, () => statusLabel[record.status] || record.status),
			]
			if (record.retry_index > 0) {
				items.push(h('span', { class: 'retry-badge' }, `R${record.retry_index}`))
			}
			return h(Space, { size: 4 }, () => items)
		},
	},
	{
		title: tr('monitor.col.actions'), dataIndex: 'actions', width: 80, fixed: 'right',
		render({ record }) {
			return h(Button, { type: 'text', size: 'mini', onClick: () => openDetail(record) }, () => tr('channel.action.detail'))
		},
	},
]

// 表格设置（列显隐/顺序/宽度/密度）：与模型列表页同一模式，操作列锁定
const {
	columns,
	scrollX,
	tableSize,
	columnResizable,
	columnSettings,
	isCustomized,
	setTableSize,
	setColumnResizable,
	setColumnVisible,
	setAllVisible,
	reorderColumns,
	setColumnWidth,
	setColumnFixed,
	resetColumns,
} = useTableColumns('admin_usage_logs', baseColumns, {
	lockedKeys: ['actions'],
	defaultSize: 'small',
})

async function fetchData() {
	loading.value = true
	try {
		const params: Record<string, any> = {
			page: pagination.current,
			page_size: pagination.pageSize,
		}
		if (filterId.value) params.id = filterId.value
		if (filterTenantId.value) params.tenant_id = filterTenantId.value
		if (filterUserId.value) params.user_id = filterUserId.value
		if (filterModel.value) params.model = filterModel.value
		if (filterApiKeyId.value) params.api_key_id = filterApiKeyId.value
		if (filterRequestType.value) params.request_type = filterRequestType.value
		if (filterChannelId.value) params.channel_id = filterChannelId.value
		if (filterStatus.value) params.status = filterStatus.value
		if (filterUpstreamRequestId.value) params.upstream_request_id = filterUpstreamRequestId.value
		if (filterDateRange.value && filterDateRange.value.length === 2) {
			params.start_date = filterDateRange.value[0]
			// 截止时间为默认「现在」时不传 end_date（后端按「到现在」实时处理），仅手动选择后才显式下发
			if (filterDateRange.value[1] && filterDateRange.value[1] !== defaultEnd) {
				params.end_date = filterDateRange.value[1]
			}
		}

		const res: any = await request.get('/admin/usage-logs', { params })
		const raw = res.data?.data
		data.value = raw?.list || []
		pagination.total = raw?.total || 0
	} catch {
		data.value = []
		pagination.total = 0
	} finally {
		loading.value = false
	}
}

// 获取统计数据（独立接口异步加载）
async function fetchSummary() {
	// 构建筛选条件参数（不包含分页）
	const params: Record<string, any> = {}
	if (filterId.value) params.id = filterId.value
	if (filterTenantId.value) params.tenant_id = filterTenantId.value
	if (filterUserId.value) params.user_id = filterUserId.value
	if (filterModel.value) params.model = filterModel.value
	if (filterApiKeyId.value) params.api_key_id = filterApiKeyId.value
	if (filterRequestType.value) params.request_type = filterRequestType.value
	if (filterChannelId.value) params.channel_id = filterChannelId.value
	if (filterStatus.value) params.status = filterStatus.value
	if (filterDateRange.value && filterDateRange.value.length === 2) {
		params.start_date = filterDateRange.value[0]
		if (filterDateRange.value[1] && filterDateRange.value[1] !== defaultEnd) {
			params.end_date = filterDateRange.value[1]
		}
	}

	// 生成筛选条件的唯一标识
	const currentFilters = JSON.stringify(params)

	// 如果筛选条件没有变化，不重新加载统计数据
	if (currentFilters === lastSummaryFilters && summary.value !== null) {
		return
	}

	summaryLoading.value = true
	try {
		const res: any = await request.get('/admin/usage-logs/summary', { params })
		summary.value = res.data?.data || null
		lastSummaryFilters = currentFilters
	} catch {
		summary.value = null
	} finally {
		summaryLoading.value = false
	}
}

function handleFilter() {
	pagination.current = 1
	// 表格数据加载完成后再刷新统计：summary 是对明细表的全量聚合，
	// 与列表查询并发会争抽数据库资源、拖慢表格首屏
	fetchData().then(() => fetchSummary())
}

function handleReset() {
	filterId.value = undefined
	filterTenantId.value = undefined
	filterUserId.value = undefined
	filterModel.value = undefined
	filterApiKeyId.value = undefined
	filterRequestType.value = undefined
	filterChannelId.value = undefined
	filterStatus.value = undefined
	filterUpstreamRequestId.value = undefined
	filterDateRange.value = defaultTodayRange()
	pagination.current = 1
	// 与 handleFilter 同口径：先加载表格数据，完成后再刷新统计
	fetchData().then(() => fetchSummary())
}

// 已生效的筛选条件胶囊（桌面端收起时只显示被折叠的条件，按 FilterItem name 关联；移动端显示全部非时间项）
const filterChips = computed<FilterChip[]>(() => {
	const chips: FilterChip[] = []
	if (filterTenantId.value !== undefined && filterTenantId.value !== null) {
		const opt = tenantOptions.value.find(o => o.value === filterTenantId.value)
		chips.push({
			key: 'tenant',
			label: tr('tenant.usage.chipTenant'),
			value: opt?.label || `#${filterTenantId.value}`,
			onRemove: () => { filterTenantId.value = undefined; handleFilter() },
		})
	}
	if (filterModel.value) {
		const opt = modelOptions.value.find(o => o.value === filterModel.value)
		chips.push({
			key: 'model',
			label: tr('tenant.usage.chipModel'),
			value: opt?.label || filterModel.value,
			onRemove: () => { filterModel.value = undefined; handleFilter() },
		})
	}
	if (filterChannelId.value !== undefined && filterChannelId.value !== null) {
		const opt = channelOptions.value.find(o => o.value === filterChannelId.value)
		chips.push({
			key: 'channel',
			label: tr('tenant.usage.chipChannel'),
			value: opt?.label || `#${filterChannelId.value}`,
			onRemove: () => { filterChannelId.value = undefined; handleFilter() },
		})
	}
	if (filterStatus.value) {
		const opt = statusOptions.find(o => o.value === filterStatus.value)
		chips.push({
			key: 'status',
			label: tr('tenant.usage.chipStatus'),
			value: opt?.label || filterStatus.value,
			onRemove: () => { filterStatus.value = undefined; handleFilter() },
		})
	}
	if (filterRequestType.value) {
		const opt = requestTypeOptions.find(o => o.value === filterRequestType.value)
		chips.push({
			key: 'request_type',
			label: tr('tenant.usage.chipRequestType'),
			value: opt?.label || filterRequestType.value,
			onRemove: () => { filterRequestType.value = undefined; handleFilter() },
		})
	}
	if (filterId.value) {
		chips.push({
			key: 'id',
			label: tr('tenant.usage.chipId'),
			value: String(filterId.value),
			onRemove: () => { filterId.value = undefined; handleFilter() },
		})
	}
	if (filterUserId.value) {
		chips.push({
			key: 'user_id',
			label: tr('tenant.usage.chipUserId'),
			value: String(filterUserId.value),
			onRemove: () => { filterUserId.value = undefined; handleFilter() },
		})
	}
	if (filterApiKeyId.value) {
		chips.push({
			key: 'api_key_id',
			label: tr('tenant.usage.chipApiKeyId'),
			value: String(filterApiKeyId.value),
			onRemove: () => { filterApiKeyId.value = undefined; handleFilter() },
		})
	}
	if (filterUpstreamRequestId.value) {
		chips.push({
			key: 'upstream_request_id',
			label: tr('tenant.usage.chipUpstreamRequestId'),
			value: filterUpstreamRequestId.value,
			onRemove: () => { filterUpstreamRequestId.value = undefined; handleFilter() },
		})
	}
	return chips
})

// 浮层/移动端抽屉草稿：打开时快照，取消或点击外部时回滚
function snapshotFilters() {
	return {
		id: filterId.value, tenantId: filterTenantId.value, userId: filterUserId.value,
		model: filterModel.value, apiKeyId: filterApiKeyId.value, requestType: filterRequestType.value,
		channelId: filterChannelId.value, status: filterStatus.value, upstreamRequestId: filterUpstreamRequestId.value,
	}
}
function restoreFilters(s: ReturnType<typeof snapshotFilters>) {
	filterId.value = s.id
	filterTenantId.value = s.tenantId
	filterUserId.value = s.userId
	filterModel.value = s.model
	filterApiKeyId.value = s.apiKeyId
	filterRequestType.value = s.requestType
	filterChannelId.value = s.channelId
	filterStatus.value = s.status
	filterUpstreamRequestId.value = s.upstreamRequestId
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminUsageLogs' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
	if (skipFirstActivate) {
		skipFirstActivate = false
		return
	}
	fetchData()
	ensureAsyncPoll()
})

onMounted(() => {
	const route = useRoute()
	if (route.query.user_id) {
		const uid = Number(route.query.user_id)
		if (!Number.isNaN(uid) && uid > 0) filterUserId.value = uid
	}
	if (route.query.api_key_id) {
		const kid = Number(route.query.api_key_id)
		if (!Number.isNaN(kid) && kid > 0) filterApiKeyId.value = kid
	}
	fetchTenantOptions()
	fetchModelOptions()
	fetchChannelOptions()
	// 表格数据加载完成后再拉统计汇总，避免 summary 的全量聚合
	// 与列表首查并发争抽数据库资源（fetchData 内部已捕获异常，必 resolve）
	fetchData().then(() => fetchSummary())
})

// 导出配置弹窗：自动分流（时间跨度 < 10 天且数量 < 30 万条 → 同步直下；否则自动转为后台异步导出，最高 5000 万条）
// 客户对账版不含渠道/上游模型/上游请求ID等平台内部信息，可直接发给客户核对
const SYNC_EXPORT_MAX_DAYS = 10
const SYNC_EXPORT_MAX_ROWS = 300000

const exportModalVisible = ref(false)
const exportFormat = ref<'csv' | 'xlsx'>('xlsx')
const exportScope = ref<'admin' | 'customer'>('admin')
const canExport = hasPermission('billing:export')

interface AsyncExportTask {
	id: number
	name: string
	status: string
	scope: string
	format: string
	start_date: string
	end_date: string
	stage: string
	exported_rows: number
	part_count: number
	truncated: boolean
	currency: string
	total_actual_cost: string
	filename: string
	file_size: number
	error_message: string
	created_at: string
}

function parseDateTimeMs(str?: string, isEnd = false): number | null {
	if (!str) return null
	const normalized = str.length === 10
		? `${str}T${isEnd ? '23:59:59' : '00:00:00'}`
		: str.replace(' ', 'T')
	const ms = Date.parse(normalized)
	return Number.isNaN(ms) ? null : ms
}

const exportEndDisplay = computed(() => (
	filterDateRange.value?.[1] && filterDateRange.value[1] !== defaultEnd ? filterDateRange.value[1] : undefined
))

const exportSpanDays = computed(() => {
	const startMs = parseDateTimeMs(filterDateRange.value?.[0], false)
	if (startMs === null) return null
	const endMs = exportEndDisplay.value ? parseDateTimeMs(exportEndDisplay.value, true) : Date.now()
	if (endMs === null || endMs < startMs) return null
	return (endMs - startMs) / (24 * 60 * 60 * 1000)
})

const shouldUseAsyncExport = computed(() => {
	if (exportSpanDays.value !== null && exportSpanDays.value >= SYNC_EXPORT_MAX_DAYS) return true
	if (pagination.total >= SYNC_EXPORT_MAX_ROWS) return true
	return false
})

const asyncExportReason = computed(() => {
	const reasons: string[] = []
	if (exportSpanDays.value !== null && exportSpanDays.value >= SYNC_EXPORT_MAX_DAYS) {
		reasons.push(tr('tenant.usage.reasonSpan', { days: exportSpanDays.value.toFixed(1) }))
	}
	if (pagination.total >= SYNC_EXPORT_MAX_ROWS) {
		reasons.push(tr('tenant.usage.reasonRows', { count: pagination.total.toLocaleString() }))
	}
	return reasons.join(tr('tenant.usage.reasonJoin'))
})

const asyncExportTasks = ref<AsyncExportTask[]>([])
const asyncTasksLoading = ref(false)
const asyncSubmitting = ref(false)
const asyncDownloadingId = ref<number | null>(null)
let asyncPollTimer: ReturnType<typeof setTimeout> | null = null
// 连续失败计数：达到上限自动停止轮询，网络/服务异常时不反复触发全局错误提示
let asyncPollFailures = 0

const exportTaskStatusLabel: Record<string, string> = {
	pending: tr('tenant.enum.exportPending'),
	running: tr('tenant.enum.exportRunning'),
	succeeded: tr('tenant.enum.exportSucceeded'),
	failed: tr('tenant.enum.exportFailed'),
	cancelled: tr('tenant.enum.exportCancelled'),
}

const exportTaskStatusColor: Record<string, string> = {
	pending: 'arcoblue',
	running: 'orange',
	succeeded: 'green',
	failed: 'red',
	cancelled: 'gray',
}

function formatFileSize(bytes: number): string {
	if (!bytes || bytes <= 0) return '—'
	if (bytes < 1024) return `${bytes} B`
	if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
	if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(2)} MB`
	return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`
}

function stopAsyncPoll() {
	if (asyncPollTimer) {
		clearTimeout(asyncPollTimer)
		asyncPollTimer = null
	}
	asyncPollFailures = 0
}

function ensureAsyncPoll() {
	const hasActive = asyncExportTasks.value.some((t) => t.status === 'pending' || t.status === 'running')
	if (hasActive && exportModalVisible.value) {
		scheduleAsyncPoll()
	} else {
		stopAsyncPoll()
	}
}

// 链式 setTimeout 而非 setInterval：单次请求慢于轮询间隔时不会叠加并发请求
function scheduleAsyncPoll() {
	if (asyncPollTimer) return
	asyncPollTimer = setTimeout(async () => {
		asyncPollTimer = null
		if (await fetchAsyncExportTasks(true)) {
			asyncPollFailures = 0
		} else {
			asyncPollFailures++
		}
		const hasActive = asyncExportTasks.value.some((t) => t.status === 'pending' || t.status === 'running')
		if (hasActive && exportModalVisible.value && asyncPollFailures < 3) {
			scheduleAsyncPoll()
		}
	}, 5000)
}

async function fetchAsyncExportTasks(silent = false): Promise<boolean> {
	if (!silent) asyncTasksLoading.value = true
	try {
		const res: any = await request.get('/admin/usage-logs/export-tasks', { params: { page: 1, page_size: 10 } })
		asyncExportTasks.value = res.data?.data?.list || []
		ensureAsyncPoll()
		return true
	} catch {
		// 统一由拦截器提示
		return false
	} finally {
		if (!silent) asyncTasksLoading.value = false
	}
}

function buildExportFilterParams() {
	return {
		scope: exportScope.value,
		id: filterId.value,
		tenant_id: filterTenantId.value,
		user_id: filterUserId.value,
		model: filterModel.value,
		api_key_id: filterApiKeyId.value,
		request_type: filterRequestType.value ? Number(filterRequestType.value) : undefined,
		channel_id: filterChannelId.value,
		status: filterStatus.value,
		upstream_request_id: filterUpstreamRequestId.value,
		start_date: filterDateRange.value?.[0],
		// 与列表查询一致：默认截止「现在」不传截止时间，按「到现在」实时导出
		end_date: filterDateRange.value?.[1] && filterDateRange.value[1] !== defaultEnd ? filterDateRange.value[1] : undefined,
	}
}

function openExportModal() {
	exportModalVisible.value = true
	fetchAsyncExportTasks()
}

async function submitAsyncExport() {
	if (!filterDateRange.value?.[0]) {
		Message.warning(tr('tenant.usage.exportNeedStart'))
		return
	}
	asyncSubmitting.value = true
	try {
		await request.post('/admin/usage-logs/export-tasks', {
			...buildExportFilterParams(),
			format: exportFormat.value,
		})
		Message.success(tr('tenant.usage.asyncCreated'))
		await fetchAsyncExportTasks()
	} catch {
		// 统一由拦截器提示
	} finally {
		asyncSubmitting.value = false
	}
}

async function handleUnifiedExport() {
	if (!filterDateRange.value?.[0]) {
		Message.warning(tr('tenant.usage.exportNeedStartSync'))
		return
	}
	if (shouldUseAsyncExport.value) {
		await submitAsyncExport()
		return
	}
	// < 10 天且 < 30 万条：走同步直下；若服务端实际判定超限，自动无缝转交后台异步导出
	const result = await exportFile(exportFormat.value, true)
	if (result === 'ok') {
		exportModalVisible.value = false
	} else if (result === 'fallback_async') {
		Message.info(tr('tenant.usage.fallbackAsync'))
		await submitAsyncExport()
	}
}

async function cancelAsyncExportTask(taskId: number) {
	try {
		await request.post(`/admin/usage-logs/export-tasks/${taskId}/cancel`)
		Message.success(tr('tenant.usage.taskCancelled'))
		await fetchAsyncExportTasks()
	} catch {
		// 统一由拦截器提示
	}
}

async function downloadAsyncExportTask(task: AsyncExportTask) {
	asyncDownloadingId.value = task.id
	try {
		const res: any = await request.get(`/admin/usage-logs/export-tasks/${task.id}/download`)
		const info = res.data?.data
		if (!info?.download_url) {
			Message.error(tr('tenant.usage.downloadLinkFailed'))
			return
		}
		if (info.direct) {
			// 对象存储预签名直连：交由浏览器原生流式下载，不占用浏览器内存
			const a = document.createElement('a')
			a.href = info.download_url
			a.download = info.filename || task.filename || `usage_export_${task.id}.zip`
			a.rel = 'noopener'
			document.body.appendChild(a)
			a.click()
			document.body.removeChild(a)
			Message.success(tr('tenant.usage.downloadStarted'))
			return
		}
		const blobRes = await request.get(info.download_url, {
			responseType: 'blob',
			timeout: 600000,
		})
		const blob = blobRes.data instanceof Blob ? blobRes.data : new Blob([blobRes.data])
		const url = URL.createObjectURL(blob)
		const a = document.createElement('a')
		a.href = url
		a.download = info.filename || task.filename || `usage_export_${task.id}.zip`
		document.body.appendChild(a)
		a.click()
		document.body.removeChild(a)
		URL.revokeObjectURL(url)
		Message.success(tr('tenant.usage.downloadSuccess'))
	} catch {
		// 统一由拦截器提示
	} finally {
		asyncDownloadingId.value = null
	}
}

watch(exportModalVisible, (visible) => {
	if (!visible) stopAsyncPoll()
})

onUnmounted(() => {
	stopAsyncPoll()
})

// keep-alive 失活：停掉导出任务轮询（模态窗可能还开着），避免缓存在后台空跑；
// 激活时由 onActivated 里的 ensureAsyncPoll 按条件恢复
onDeactivated(stopAsyncPoll)

const { exporting, exportFile } = useExport({
	url: '/admin/usage-logs/export',
	getFilters: () => buildExportFilterParams(),
})
</script>

<template>
	<div class="page-table">
		<a-card :bordered="false" class="mb-3" :body-style="{ padding: '12px 16px' }">
		<FilterBar
			layout="grid"
			storage-key="admin-usage-logs"
			:chips="filterChips"
			:loading="loading"
			:snapshot="snapshotFilters"
			:restore="restoreFilters"
			@search="handleFilter"
			@reset="handleReset"
		>
			<!-- 统一栅格：短条件占 1 格，时间范围占 2 格；primary 为收起态保证可见的高频条件；
			     name 与 filterChips 的 key 对应（收起态可见的条件不出胶囊）；
			     mobile-span 控制移动端抽屉 2 列栅格的跨列（长条件占满整行） -->
			<template #default="{ apply }">
				<FilterItem :span="2" primary name="time">
						<ResponsiveRangePicker
							v-model="filterDateRange"
							show-time
							:shortcuts="quickDateRanges"
							shortcuts-position="bottom"
							@change="apply"
						>
							<template #prefix>
								<span class="fb-prefix">{{ $t('tenant.usage.fpTime') }}</span>
							</template>
						</ResponsiveRangePicker>
				</FilterItem>

				<FilterItem primary name="tenant" :mobile-span="2">
					<a-select
						v-model="filterTenantId"
						:options="tenantOptions"
						:placeholder="$t('tenant.usage.allPlaceholder')"
						allow-search
						allow-clear
						:filter-option="false"
						@search="handleTenantSearch"
						@change="apply"
						@clear="apply"
					>
						<template #prefix>
							<span
								class="fb-prefix"
								:class="{ 'fb-prefix--active': filterTenantId !== undefined && filterTenantId !== null }"
							>{{ $t('tenant.usage.fpTenant') }}</span>
						</template>
					</a-select>
				</FilterItem>

				<FilterItem primary name="model" :mobile-span="2">
					<a-select
						v-model="filterModel"
						:options="modelOptions"
						:placeholder="$t('tenant.usage.allPlaceholder')"
						allow-search
						allow-clear
						:filter-option="filterModelOption"
						@change="apply"
						@clear="apply"
					>
						<template #prefix>
							<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterModel }">{{ $t('tenant.usage.fpModel') }}</span>
						</template>
					</a-select>
				</FilterItem>

				<FilterItem primary name="channel">
					<a-select
						v-model="filterChannelId"
						:options="channelOptions"
						:placeholder="$t('tenant.usage.allPlaceholder')"
						allow-search
						allow-clear
						@change="apply"
						@clear="apply"
					>
						<template #prefix>
							<span
								class="fb-prefix"
								:class="{ 'fb-prefix--active': filterChannelId !== undefined && filterChannelId !== null }"
							>{{ $t('tenant.usage.fpChannel') }}</span>
						</template>
					</a-select>
				</FilterItem>

				<FilterItem name="status">
					<a-select
						v-model="filterStatus"
						:options="statusOptions"
						:placeholder="$t('tenant.usage.allPlaceholder')"
						allow-clear
						@change="apply"
						@clear="apply"
					>
						<template #prefix>
							<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterStatus }">{{ $t('tenant.usage.fpStatus') }}</span>
						</template>
					</a-select>
				</FilterItem>

				<FilterItem name="request_type">
					<a-select
						v-model="filterRequestType"
						:options="requestTypeOptions"
						:placeholder="$t('tenant.usage.allPlaceholder')"
						allow-clear
						@change="apply"
						@clear="apply"
					>
						<template #prefix>
							<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterRequestType }">{{ $t('tenant.usage.fpType') }}</span>
						</template>
					</a-select>
				</FilterItem>

				<FilterItem name="id">
					<a-input-number
						v-model="filterId"
						:placeholder="$t('tenant.usage.idPlaceholder')"
						:min="1"
						hide-button
						allow-clear
						@keydown.enter="apply"
						@change="apply"
						@clear="apply"
					>
						<template #prefix>
							<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterId }">{{ $t('tenant.usage.fpRecord') }}</span>
						</template>
					</a-input-number>
				</FilterItem>

				<FilterItem name="user_id">
					<a-input-number
						v-model="filterUserId"
						:placeholder="$t('tenant.usage.idPlaceholder')"
						:min="1"
						hide-button
						allow-clear
						@keydown.enter="apply"
						@change="apply"
						@clear="apply"
					>
						<template #prefix>
							<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterUserId }">{{ $t('tenant.usage.fpUser') }}</span>
						</template>
					</a-input-number>
				</FilterItem>

				<FilterItem name="api_key_id">
					<a-input-number
						v-model="filterApiKeyId"
						:placeholder="$t('tenant.usage.idPlaceholder')"
						:min="1"
						hide-button
						allow-clear
						@keydown.enter="apply"
						@change="apply"
						@clear="apply"
					>
						<template #prefix>
							<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterApiKeyId }">{{ $t('tenant.usage.fpApiKey') }}</span>
						</template>
					</a-input-number>
				</FilterItem>

				<FilterItem name="upstream_request_id" :mobile-span="2">
					<a-input
						v-model="filterUpstreamRequestId"
						:placeholder="$t('tenant.usage.pastePlaceholder')"
						allow-clear
						@keydown.enter="apply"
						@clear="apply"
					>
						<template #prefix>
							<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterUpstreamRequestId }">{{ $t('tenant.usage.fpUpstream') }}</span>
						</template>
					</a-input>
				</FilterItem>
			</template>
		</FilterBar>
		</a-card>

			<a-card :bordered="false" :body-style="{ padding: '8px 16px 14px' }">
				<div class="mb-2 flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-1)] pb-1.5">
					<span class="text-xs text-[var(--color-text-3)]">{{ $t('tenant.usage.listLabel') }}</span>
					<div class="flex items-center gap-0.5">
						<a-button
							type="text"
							size="small"
							class="!h-6 !px-2 !text-xs !text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]"
							:loading="loading"
							@click="handleFilter"
						>
							<template #icon><IconSync /></template>
							{{ $t('tenant.common.refresh') }}
						</a-button>
						<a-button
							v-if="canExport"
							type="text"
							size="small"
							class="!h-6 !px-2 !text-xs !text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]"
							:loading="exporting"
							@click="openExportModal"
						>
							<template #icon><IconExport /></template>
							{{ $t('tenant.usage.exportStatement') }}
						</a-button>
					<TableColumnSetting
						button-type="text"
						button-size="small"
						:items="columnSettings"
						:size="tableSize"
						:resizable="columnResizable"
						:customized="isCustomized"
						@update:size="setTableSize"
						@update:resizable="setColumnResizable"
						@toggle-visible="setColumnVisible"
						@toggle-all="setAllVisible"
						@toggle-fixed="setColumnFixed"
						@reorder="reorderColumns"
						@reset="resetColumns"
					/>
				</div>
			</div>
			<ResponsiveTable
				:columns="columns"
				:data="data"
				:loading="loading"
				:scroll="{ x: scrollX }"
				:stripe="true"
				:size="tableSize"
				:column-resizable="columnResizable"
				@column-resize="setColumnWidth"
				row-key="id"
				card-title-key="model_name"
				card-subtitle-key="tenant_name"
				card-badge-key="status"
				:card-fields="[{ key: 'username' }, { key: 'channel_name' }, { key: 'tokens', full: true }, { key: 'request_type' }, { key: 'cost' }, { key: 'latency_ms' }, { key: 'created_at' }]"
			/>

			<div class="table-footer">
					<div class="table-footer-left">
						<!-- 统计汇总 -->
						<a-space v-if="summary" :size="16" wrap>
							<div class="summary-item summary-cost">
								<span class="summary-label">{{ $t('tenant.usage.summaryCost') }}</span>
								<span class="summary-value">{{ formatMoney(summary.total_cost) }}</span>
							</div>

							<a-divider direction="vertical" style="height: 16px; margin: 0" />

							<div class="summary-item summary-tokens">
								<span class="summary-label">{{ $t('tenant.usage.summaryTokens') }}</span>
								<span class="summary-value">{{ formatNumber(summary.total_output_tokens) }}</span>
							</div>

							<a-divider direction="vertical" style="height: 16px; margin: 0" />

							<div class="summary-item summary-cache">
								<span class="summary-label">{{ $t('tenant.usage.summaryCacheRatio') }}</span>
								<span class="summary-value">{{ (summary.cache_read_ratio || 0).toFixed(2) }}%</span>
							</div>
						</a-space>
					</div>

				<div class="table-footer-right">
					<TableStats :total="pagination.total" />
					<a-pagination
						v-model:current="pagination.current"
						v-model:page-size="pagination.pageSize"
						:total="pagination.total"
						:page-size-options="pagination.pageSizeOptions"
						:simple="isMobileView"
						show-page-size
						@change="fetchData"
						@page-size-change="(size: number) => { pagination.pageSize = size; pagination.current = 1; fetchData() }"
					/>
				</div>
			</div>
		</a-card>

		<a-modal
			v-model:visible="detailVisible"
			:title="$t('tenant.usage.detailTitle')"
			:width="isMobileView ? '92%' : 720"
			:footer="false"
			:body-style="{ maxHeight: '65vh', overflowY: 'auto' }"
			unmount-on-close
		>
			<a-spin :loading="detailLoading" class="w-full">
			<template v-if="detailLog">
				<!-- 关键结果摘要：模型 / 状态 / 费用 / 耗时一眼可读 -->
				<div class="detail-summary">
					<div class="detail-summary-main">
						<span class="summary-model">{{ detailLog.model_name }}<span v-if="hasUpstreamModel(detailLog)" class="summary-upstream"> ↳ {{ detailLog.upstream_model }}</span></span>
						<a-tag :color="statusTagColor[detailLog.status]" size="small">{{ statusLabel[detailLog.status] || detailLog.status }}</a-tag>
						<span v-if="detailLog.retry_index > 0" class="retry-badge">{{ $t('tenant.usage.retryBadge', { count: detailLog.retry_index }) }}</span>
						<span class="summary-cost">{{ formatCost(detailLog.actual_cost || 0) }}</span>
					</div>
					<div class="detail-summary-sub">
						<span :style="{ color: latencyColor(detailLog.latency_ms) }">{{ $t('tenant.usage.totalLatency', { time: formatMs(detailLog.latency_ms) }) }}</span>
						<template v-if="detailLog.first_token_ms > 0">
							<span class="summary-dot">·</span>
							<span :style="{ color: ttftColor(detailLog.first_token_ms) }">{{ $t('tenant.usage.firstToken', { time: formatMs(detailLog.first_token_ms) }) }}</span>
						</template>
						<span class="summary-dot">·</span>
						<span>{{ formatTime(detailLog.created_at) }}</span>
						<a-tag v-if="detailLog.stream_end_reason" :color="streamEndReasonColor[detailLog.stream_end_reason] || 'gray'" size="small">{{ streamEndReasonLabel[detailLog.stream_end_reason] || detailLog.stream_end_reason }}</a-tag>
					</div>
				</div>

				<div v-if="detailLog.error_message" class="detail-section">
					<div class="detail-section-title error-title">
						<span class="detail-icon detail-icon-error"><IconExclamationCircle /></span>
						{{ $t('tenant.usage.sectionError') }}
					</div>
					<div class="error-message">{{ detailLog.error_message }}</div>
				</div>

				<div class="detail-section">
					<div class="detail-section-title">
						<span class="detail-icon"><IconFile /></span>
						{{ $t('tenant.usage.sectionBasic') }}
					</div>
					<div class="detail-grid">
						<div class="detail-item detail-item-full">
							<span class="detail-label">{{ $t('tenant.usage.requestId') }}</span>
							<span class="detail-value mono-text">
								{{ detailLog.request_id }}
								<a-link class="copy-btn" @click="copyText(detailLog.request_id)">{{ $t('tenant.usage.copy') }}</a-link>
								<a-link class="copy-btn" @click="viewAuditLog(detailLog.request_id, detailLog.task_id || undefined)">{{ $t('tenant.usage.viewAudit') }}</a-link>
							</span>
						</div>
						<div v-if="detailLog.task_id" class="detail-item detail-item-full">
							<span class="detail-label">{{ $t('tenant.usage.relatedTask') }}</span>
							<span class="detail-value mono-text">
								{{ detailLog.task_id }}
								<a-link class="copy-btn" @click="$router.push({ path: '/admin/task-logs', query: { public_task_id: detailLog.task_id } })">{{ $t('tenant.usage.viewTask') }}</a-link>
							</span>
						</div>
						<div v-if="detailLog.upstream_request_id" class="detail-item detail-item-full">
							<span class="detail-label">{{ $t('tenant.usage.upstreamRequestId') }}</span>
							<span class="detail-value mono-text">
								{{ detailLog.upstream_request_id }}
								<a-link class="copy-btn" @click="copyText(detailLog.upstream_request_id)">{{ $t('tenant.usage.copy') }}</a-link>
							</span>
						</div>
						<div class="detail-item">
							<span class="detail-label">{{ $t('monitor.col.channel') }}</span>
							<span class="detail-value">
								{{ detailLog.channel_name || '-' }}
								<span v-if="detailLog.channel_type" class="sub-text">({{ detailLog.channel_type }})</span>
							</span>
						</div>
						<div v-if="detailLog.relay_mode" class="detail-item">
							<span class="detail-label">{{ $t('tenant.usage.relayMode') }}</span>
							<span class="detail-value mono-text">{{ detailLog.relay_mode }}</span>
						</div>
						<div class="detail-item">
							<span class="detail-label">{{ $t('tenant.usage.requestType') }}</span>
							<span class="detail-value">
								<a-tag :color="requestTypeColor[detailLog.request_type]" size="small">
									{{ requestTypeLabel[detailLog.request_type] || '-' }}
								</a-tag>
							</span>
						</div>
						<div class="detail-item">
							<span class="detail-label">{{ $t('tenant.usage.billingMode') }}</span>
							<span class="detail-value">
								<a-tag :color="billingModeColor[detailLog.billing_mode]" size="small">
									{{ billingModeLabel[detailLog.billing_mode] || '-' }}
								</a-tag>
							</span>
						</div>
						<div class="detail-item">
							<span class="detail-label">{{ $t('tenant.usage.apiKey') }}</span>
							<span class="detail-value mono-text">
								{{ detailLog.api_key_name || detailLog.api_key_id || '-' }}<span v-if="detailLog.api_key_name && detailLog.api_key_id" class="sub-text">({{ detailLog.api_key_id }})</span>
							</span>
						</div>
						<div class="detail-item">
							<span class="detail-label">{{ $t('tenant.usage.clientIp') }}</span>
							<span class="detail-value mono-text">{{ detailLog.client_ip || '-' }}</span>
						</div>
						<div v-if="detailLog.inbound_endpoint" class="detail-item">
							<span class="detail-label">{{ $t('tenant.usage.endpoint') }}</span>
							<span class="detail-value mono-text">{{ detailLog.inbound_endpoint }}</span>
						</div>
						<div v-if="detailLog.service_tier" class="detail-item">
							<span class="detail-label">{{ $t('tenant.usage.serviceTier') }}</span>
							<span class="detail-value">{{ detailLog.service_tier }}</span>
						</div>
						<div v-if="detailLog.reasoning_effort" class="detail-item">
							<span class="detail-label">{{ $t('tenant.usage.reasoningEffort') }}</span>
							<span class="detail-value">{{ detailLog.reasoning_effort }}</span>
						</div>
						<div v-if="detailLog.user_agent" class="detail-item detail-item-full">
							<span class="detail-label">User-Agent</span>
							<span class="detail-value sub-text detail-ellipsis" :title="detailLog.user_agent">{{ detailLog.user_agent }}</span>
						</div>
					</div>
				</div>

				<div v-if="requestMetaEntries(detailLog.request_meta).length" class="detail-section">
					<div class="detail-section-title">
						<span class="detail-icon"><IconCamera /></span>
						{{ $t('tenant.usage.sectionSpec') }}
					</div>
					<div class="detail-grid">
						<div v-for="entry in requestMetaEntries(detailLog.request_meta)" :key="entry.label" class="detail-item">
							<span class="detail-label">{{ entry.label }}</span>
							<span class="detail-value mono-text">{{ entry.value }}</span>
						</div>
					</div>
				</div>

				<div class="detail-section">
					<div class="detail-section-title">
						<span class="detail-icon"><IconBarChart /></span>
						{{ $t('tenant.usage.sectionCost') }}
					</div>
					<div class="receipt">
						<div class="receipt-head">
							<span class="receipt-brand">{{ $t('tenant.usage.receiptBrand') }}</span>
							<span class="receipt-meta">{{ displayCurrency }}</span>
						</div>
						<!-- 小票行由 receiptRows 数据驱动生成 -->
						<template v-for="(row, index) in receiptRows" :key="index">
							<div v-if="row.divider" class="receipt-divider"></div>
							<div v-else class="receipt-row" :class="[row.strong ? 'receipt-strong' : '', row.total ? 'receipt-total' : '']">
								<span class="receipt-label">{{ row.label }}</span>
								<span class="receipt-value" :class="row.valueClass">
									{{ row.value }}<span v-if="row.sub" class="receipt-sub">{{ row.sub }}</span>
								</span>
							</div>
						</template>
					</div>
				</div>

				<div v-if="detailLog.billing_summary || snapshot" class="detail-section">
					<div class="detail-section-title">
						<span class="detail-icon"><IconCamera /></span>
						{{ $t('tenant.usage.sectionSnapshot') }}
						<a-link class="snapshot-toggle" @click="snapshotCollapsed = !snapshotCollapsed">{{ snapshotCollapsed ? $t('layout.filter.expand') : $t('layout.filter.collapse') }}</a-link>
					</div>

					<div v-if="snapshot && !snapshotCollapsed">
						<div class="snapshot-grid">
							<div class="snapshot-block">
								<div class="snapshot-block-title">{{ $t('tenant.usage.snapshotPricing') }}</div>
								<div class="snapshot-block-body">
									<div class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.pBillingMode') }}</span>
										<span class="snapshot-value">{{ billingModeLabel[snapshot.pricing.billing_mode] || snapshot.pricing.billing_mode || '-' }}</span>
									</div>
									<div v-if="snapshot.pricing.scheme" class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.pScheme') }}</span>
										<span class="snapshot-value">{{ snapshot.pricing.scheme }}</span>
									</div>
									<!-- token 语义模式：每 1M 单价行（per_request/per_second/special 的输入输出价恒 0，不展示） -->
									<template v-if="snapshotIsTokenPricing(snapshot)">
										<div class="snapshot-row">
											<span class="snapshot-label">{{ $t('tenant.usage.pBaseInput') }}</span>
											<span class="snapshot-value">{{ formatBilling(snapshot.pricing.base_input_price || 0, 6) }}/1M</span>
										</div>
										<div class="snapshot-row">
											<span class="snapshot-label">{{ $t('tenant.usage.pBaseOutput') }}</span>
											<span class="snapshot-value">{{ formatBilling(snapshot.pricing.base_output_price || 0, 6) }}/1M</span>
										</div>
										<div v-if="snapshot.pricing.effective_input_price !== snapshot.pricing.base_input_price" class="snapshot-row">
											<span class="snapshot-label">{{ $t('tenant.usage.pEffectiveInput') }}</span>
											<span class="snapshot-value text-success">{{ formatBilling(snapshot.pricing.effective_input_price || 0, 6) }}/1M</span>
										</div>
										<div v-if="snapshot.pricing.effective_output_price !== snapshot.pricing.base_output_price" class="snapshot-row">
											<span class="snapshot-label">{{ $t('tenant.usage.pEffectiveOutput') }}</span>
											<span class="snapshot-value text-success">{{ formatBilling(snapshot.pricing.effective_output_price || 0, 6) }}/1M</span>
										</div>
									</template>
									<!-- 按秒/特殊计费：输出每秒单价矩阵（special 的矩阵为输出生成组件单价） -->
									<template v-else-if="snapshotPerSecondEntries(snapshot).length > 0">
										<div v-for="([spec, price], idx) in snapshotPerSecondEntries(snapshot)" :key="idx" class="snapshot-row">
											<span class="snapshot-label">{{ $t('tenant.usage.perSecondPrice', { spec: spec === '*' ? $t('tenant.usage.otherSpec') : spec }) }}</span>
											<span class="snapshot-value">{{ formatBilling(price, 6) }}</span>
										</div>
									</template>
									<!-- 按次计费：单价存 effective_input_price（与摘要口径一致） -->
									<div v-else-if="snapshot.pricing.billing_mode === 'per_request' && snapshot.pricing.effective_input_price > 0" class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.pPerCallPrice') }}</span>
										<span class="snapshot-value">{{ formatBilling(snapshot.pricing.effective_input_price, 6) }}{{ $t('tenant.usage.pPerCallUnit') }}</span>
									</div>
									<!-- 表达式计费：命中档位 + 公式计价 + 请求规则（分项明细/变量取值见下方表达式费用块） -->
									<template v-else-if="snapshot.formula">
										<div v-if="snapshot.formula.tiers && snapshot.formula.tiers.length > 0" class="snapshot-row">
											<span class="snapshot-label">{{ $t('tenant.usage.pTiersHit') }}</span>
											<span class="snapshot-value">{{ snapshot.formula.tiers.join('、') }}</span>
										</div>
										<div v-if="snapshot.formula.error" class="snapshot-row">
											<span class="snapshot-label">{{ $t('tenant.usage.pEvalFailed') }}</span>
											<span class="snapshot-value text-danger">{{ $t('tenant.usage.pSettleByHold') }}</span>
										</div>
										<div v-else class="snapshot-row">
											<span class="snapshot-label">{{ $t('tenant.usage.pFormulaCost') }}</span>
											<span class="snapshot-value">{{ formatBilling(snapshot.formula.base_cost ?? (snapshot.formula.factor || 0) / 1e6, 6) }}</span>
										</div>
										<div v-if="snapshot.formula.rules && snapshot.formula.rules.length > 0" class="snapshot-formula-rules">
											<div v-for="(rule, i) in snapshot.formula.rules" :key="i" class="snapshot-rule-row">
												<ATag :color="rule.matched ? 'green' : 'gray'" size="small">{{ rule.matched ? `×${rule.multiplier}` : $t('tenant.usage.pRuleNotMatched') }}</ATag>
												<!-- 中文描述优先（旧快照/无法描述的条件回退表达式原文），原文悬浮可见 -->
												<span class="snapshot-rule-cond" :title="rule.cond">{{ rule.desc || rule.cond }}</span>
											</div>
										</div>
									</template>
									<div v-if="snapshot.cache_prices && snapshot.cache_prices.cache_creation_price > 0" class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.pCacheWrite5m') }}</span>
										<span class="snapshot-value">{{ formatBilling(snapshot.cache_prices.cache_creation_price || 0, 6) }}/1M</span>
									</div>
									<div v-if="snapshot.cache_prices && snapshot.cache_prices.cache_creation_1h_price > 0" class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.pCacheWrite1h') }}</span>
										<span class="snapshot-value">{{ formatBilling(snapshot.cache_prices.cache_creation_1h_price || 0, 6) }}/1M</span>
									</div>
									<div v-if="snapshot.cache_prices && snapshot.cache_prices.cache_read_price > 0" class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.pCacheReadPrice') }}</span>
										<span class="snapshot-value">{{ formatBilling(snapshot.cache_prices.cache_read_price || 0, 6) }}/1M</span>
									</div>
								</div>
							</div>

							<div class="snapshot-block">
								<div class="snapshot-block-title">{{ $t('tenant.usage.snapshotMultipliers') }}</div>
								<div class="snapshot-block-body">
									<div v-if="snapshot.multipliers.model_multiplier && snapshot.multipliers.model_multiplier !== 1" class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.mModel') }}</span>
										<span class="snapshot-value">{{ (snapshot.multipliers.model_multiplier).toFixed(4) }}x</span>
									</div>
									<div class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.mTenant') }}</span>
										<span class="snapshot-value" :class="(snapshot.multipliers.tenant_multiplier || 1) < 1 ? 'text-success' : ''">
											{{ (snapshot.multipliers.tenant_multiplier || 1).toFixed(4) }}x
										</span>
									</div>
									<!-- 时段倍率：历史快照无该字段或未命中时段（=1）不显示；命中的时段名作后缀 -->
									<div v-if="snapshot.multipliers.time_multiplier && snapshot.multipliers.time_multiplier !== 1" class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.mTime') }}</span>
										<span class="snapshot-value" :class="snapshot.multipliers.time_multiplier < 1 ? 'text-success' : ''">
											{{ snapshot.multipliers.time_multiplier.toFixed(4) }}x<span v-if="snapshot.multipliers.time_rule"> · {{ snapshot.multipliers.time_rule }}</span>
										</span>
									</div>
									<!-- 表达式计费请求规则倍率：命中规则乘数之积，已并入分项行乘数 -->
									<div v-if="snapshot.formula && snapshot.formula.rule_multiplier && snapshot.formula.rule_multiplier !== 1" class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.mRule') }}</span>
										<span class="snapshot-value" :class="snapshot.formula.rule_multiplier < 1 ? 'text-success' : ''">
											{{ snapshot.formula.rule_multiplier.toFixed(4) }}x
										</span>
									</div>
									<!-- 附加乘数清单（任务路径）：视频输入折扣、画质/时长倍率、参数倍率等，=1 不显示；参数倍率附命中规则说明 -->
									<div v-for="[key, ratio] in snapshotExtraRatios(snapshot)" :key="key" class="snapshot-row">
										<span class="snapshot-label">{{ ratioMultiplierLabels[key] || key }}</span>
										<span class="snapshot-value" :class="ratio < 1 ? 'text-success' : ''">
											{{ ratio.toFixed(4) }}x<span v-if="key === 'param_multiplier' && snapshot.multipliers.param_matched"> · {{ snapshot.multipliers.param_matched }}</span>
										</span>
									</div>
									<!-- 综合倍率：上方各倍率连乘的结果，与 Token 费用行算式中的乘数一致；=1 不显示 -->
									<div v-if="snapshotCombinedMultiplier(snapshot) !== 1" class="snapshot-row">
										<span class="snapshot-label">{{ $t('tenant.usage.mCombined') }}</span>
										<span class="snapshot-value" :class="snapshotCombinedMultiplier(snapshot) < 1 ? 'text-success' : ''">
											{{ snapshotCombinedMultiplier(snapshot).toFixed(4) }}x
										</span>
									</div>
								</div>
							</div>

							<!-- 表达式计费：分项明细（线性计价式）或变量取值 + 公式计价（非线性）；公式原文仅管理端可见 -->
							<div v-if="snapshot.formula && !snapshot.formula.error" class="snapshot-block snapshot-block-full">
								<div class="snapshot-block-title">{{ $t('tenant.usage.snapshotFormula') }}</div>
								<div class="snapshot-block-body">
									<template v-if="snapshot.formula.items && snapshot.formula.items.length > 0">
										<div v-for="(item, idx) in snapshot.formula.items" :key="idx" class="snapshot-row">
											<span class="snapshot-label">{{ item.label }}</span>
											<span class="snapshot-value">{{ formulaItemText(item) }} = <strong>{{ formatBilling(item.cost || 0, 6) }}</strong></span>
										</div>
									</template>
									<template v-else>
										<div v-for="[key, val] in formulaVarEntries(snapshot)" :key="key" class="snapshot-row">
											<span class="snapshot-label">{{ formulaVarLabel(key) }}</span>
											<span class="snapshot-value">{{ val }}</span>
										</div>
										<div class="snapshot-row">
											<span class="snapshot-label">{{ $t('tenant.usage.fFormulaCost') }}</span>
											<span class="snapshot-value">
												{{ formatBilling(snapshot.formula.base_cost || 0, 6) }}<span v-if="snapshot.formula.multiplier && snapshot.formula.multiplier !== 1">&nbsp;&times;&nbsp;{{ snapshot.formula.multiplier }}</span> = <strong>{{ formatBilling(snapshot.formula.cost || 0, 6) }}</strong>
											</span>
										</div>
									</template>
									<div class="snapshot-formula-expr">
										<div class="snapshot-label">{{ $t('tenant.usage.fBillingExpr') }}</div>
										<code class="snapshot-rule-cond">{{ snapshot.formula.base_expr || snapshot.formula.expr }}</code>
									</div>
								</div>
							</div>

							<div v-if="snapshotHasTokenCosts(snapshot)" class="snapshot-block snapshot-block-full">
								<div class="snapshot-block-title">{{ $t('tenant.usage.snapshotTokenCost') }}</div>
								<div class="snapshot-block-body">
									<template v-for="(tc, key) in snapshot.token_costs" :key="key">
										<div v-if="(tc.tokens || 0) > 0" class="snapshot-row">
											<span class="snapshot-label">{{ tokenCostLabels[key] || key }}</span>
											<span class="snapshot-value">
												{{ (tc.tokens || 0).toLocaleString() }} tokens &times; {{ formatBilling(tc.unit_price || 0, 6) }}/1M<span v-if="tc.multiplier && tc.multiplier !== 1">&nbsp;&times;&nbsp;{{ tc.multiplier }}</span> = <strong>{{ formatBilling(tc.cost || 0, 6) }}</strong>
											</span>
										</div>
									</template>
								</div>
							</div>

						</div>
					</div>

					<div v-if="detailLog.billing_summary && !snapshotCollapsed" style="margin-top: 12px;">
						<div class="snapshot-text-title">{{ $t('tenant.usage.calcProcess') }}</div>
						<pre class="billing-snapshot">{{ detailLog.billing_summary }}</pre>
					</div>
				</div>

			</template>
			</a-spin>
			</a-modal>

		<!-- 导出对账单弹窗：选择导出格式，系统按时间跨度(<10天)与记录数(<30万条)自动分流同步直下或后台异步导出 -->
		<a-modal
			v-model:visible="exportModalVisible"
			:title="$t('tenant.usage.exportStatement')"
			:width="isMobileView ? '94%' : 660"
			:footer="false"
			unmount-on-close
		>
			<div class="export-modal-body">
				<a-alert :type="shouldUseAsyncExport ? 'warning' : 'info'" :margin="0" style="margin-bottom: 12px">
					<div>
						{{ $t('tenant.usage.exportRange', { start: filterDateRange?.[0] || $t('tenant.usage.noStartTime'), end: exportEndDisplay || $t('tenant.usage.untilNow'), count: pagination.total.toLocaleString() }) }}
					</div>
					<div style="margin-top: 4px; font-size: 12px">
						<template v-if="shouldUseAsyncExport">
							<I18nT keypath="tenant.usage.asyncExportHint" tag="span" scope="global">
								<template #reason>{{ asyncExportReason }}</template>
								<template #async><strong>{{ $t('tenant.usage.asyncExportLabel') }}</strong></template>
							</I18nT>
						</template>
						<template v-else>
							<I18nT keypath="tenant.usage.syncExportHint" tag="span" scope="global">
								<template #direct><strong>{{ $t('tenant.usage.syncExportLabel') }}</strong></template>
							</I18nT>
						</template>
					</div>
				</a-alert>

				<div class="export-section-title">{{ $t('tenant.usage.exportScopeTitle') }}</div>
				<div class="export-scope-grid">
					<div class="export-scope-card" :class="{ active: exportScope === 'admin' }" @click="exportScope = 'admin'">
						<div class="export-scope-name">{{ $t('tenant.usage.scopeAdminName') }}</div>
						<div class="export-scope-desc">{{ $t('tenant.usage.scopeAdminDesc') }}</div>
					</div>
					<div class="export-scope-card" :class="{ active: exportScope === 'customer' }" @click="exportScope = 'customer'">
						<div class="export-scope-name">{{ $t('tenant.usage.scopeCustomerName') }}</div>
						<div class="export-scope-desc">{{ $t('tenant.usage.scopeCustomerDesc') }}</div>
					</div>
				</div>

				<div class="export-section-title">{{ $t('tenant.usage.exportFormatTitle') }}</div>
				<div class="export-scope-grid">
					<div class="export-scope-card" :class="{ active: exportFormat === 'xlsx' }" @click="exportFormat = 'xlsx'">
						<div class="export-scope-name">Excel (.xlsx)</div>
						<div class="export-scope-desc">
							{{ shouldUseAsyncExport ? $t('tenant.usage.xlsxDescAsync') : $t('tenant.usage.xlsxDescSync') }}
						</div>
					</div>
					<div class="export-scope-card" :class="{ active: exportFormat === 'csv' }" @click="exportFormat = 'csv'">
						<div class="export-scope-name">CSV (.csv)</div>
						<div class="export-scope-desc">
							{{ shouldUseAsyncExport ? $t('tenant.usage.csvDescAsync') : $t('tenant.usage.csvDescSync') }}
						</div>
					</div>
				</div>

				<div class="export-modal-footer">
					<a-button @click="exportModalVisible = false">{{ $t('tenant.usage.close') }}</a-button>
					<a-button
						type="primary"
						:loading="exporting || asyncSubmitting"
						@click="handleUnifiedExport"
					>
						<template #icon><IconExport /></template>
						{{ shouldUseAsyncExport ? $t('tenant.usage.submitAsync') : $t('tenant.usage.exportNow') }}
					</a-button>
				</div>

				<div class="export-task-header-bar">
					<span class="export-section-title" style="margin: 0">{{ $t('tenant.usage.taskRecordsTitle') }}</span>
					<a-button size="mini" :loading="asyncTasksLoading" @click="fetchAsyncExportTasks()"><template #icon><IconSync /></template>{{ $t('tenant.common.refresh') }}</a-button>
				</div>
				<div class="export-task-list">
					<a-spin :loading="asyncTasksLoading" style="width: 100%">
						<div v-if="asyncExportTasks.length === 0" class="export-task-empty">{{ $t('tenant.usage.noTasks') }}</div>
						<div v-for="t in asyncExportTasks" :key="t.id" class="export-task-item">
							<div class="export-task-head">
								<span class="export-task-name">{{ t.name }}</span>
								<a-space :size="6">
									<a-tag size="small">{{ (t.format || 'csv').toUpperCase() }}</a-tag>
									<a-tag v-if="t.scope === 'customer'" size="small" color="cyan">{{ $t('tenant.usage.customerTag') }}</a-tag>
									<a-tag :color="exportTaskStatusColor[t.status] || 'gray'" size="small">
										{{ exportTaskStatusLabel[t.status] || t.status }}
									</a-tag>
								</a-space>
							</div>
							<div class="export-task-meta">
								<span>{{ $t('tenant.usage.exportedCount', { count: (t.exported_rows || 0).toLocaleString() }) }}</span>
								<span v-if="t.part_count > 0">· {{ $t('tenant.usage.partCount', { count: t.part_count }) }}</span>
								<span v-if="t.file_size > 0">· {{ formatFileSize(t.file_size) }}</span>
								<span v-if="t.stage === 'uploading' && t.status === 'running'">· {{ $t('tenant.usage.uploading') }}</span>
								<span v-if="t.truncated" style="color: rgb(var(--warning-6))">· {{ $t('tenant.usage.truncatedTip') }}</span>
							</div>
							<div v-if="t.error_message" class="export-task-error">{{ t.error_message }}</div>
							<div class="export-task-ops">
								<span class="export-task-time">{{ formatTime(t.created_at) }}</span>
								<a-space :size="8">
									<a-button
										v-if="t.status === 'pending' || t.status === 'running'"
										size="mini"
										status="warning"
										@click="cancelAsyncExportTask(t.id)"
									>{{ $t('common.action.cancel') }}</a-button>
									<a-button
										v-if="t.status === 'succeeded'"
										size="mini"
										type="primary"
										:loading="asyncDownloadingId === t.id"
										@click="downloadAsyncExportTask(t)"
									><template #icon><IconDownload /></template>{{ $t('tenant.usage.downloadZip') }}</a-button>
								</a-space>
							</div>
						</div>
					</a-spin>
				</div>
			</div>
		</a-modal>
		</div>
</template>

<style>
/* Token 单元格 */
.token-cell {
	cursor: pointer;
	border-radius: 4px;
	padding: 2px 4px;
	margin: -2px -4px;
	transition: background 0.15s;
}
.token-cell:hover {
	background: rgba(22, 93, 255, 0.06);
}
.token-row {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	align-items: center;
	column-gap: 12px;
	row-gap: 0;
	line-height: 1.4;
}
.token-item {
	min-width: 0;
	width: 100%;
	font-size: 12px;
	font-weight: 600;
	white-space: nowrap;
	display: inline-flex;
	align-items: center;
	gap: 4px;
}
.token-item > svg,
.token-symbol {
	flex-shrink: 0;
  width: 16px;
  text-align: center;
}
.token-value {
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	font-variant-numeric: tabular-nums;
}
.token-in { color: #18a058; }
.token-out { color: #722ed1; }
.token-cache-read { color: #0fc6c2; }
.token-cache-create { color: #ff7d00; }
.token-cache-5m { color: #f77234; }
.token-cache-1h { color: #eb2f96; }
.token-reasoning { color: #7b61ff; }
.token-audio { color: #3491fa; }
.token-image { color: #f53f3f; }

/* 彩色圆点指示器 */
.token-dot {
	display: inline-block;
	width: 6px;
	height: 6px;
	border-radius: 50%;
	flex-shrink: 0;
}
.token-dot-in { background: #18a058; }
.token-dot-out { background: #722ed1; }
.token-dot-cache-read { background: #0fc6c2; }
.token-dot-cache-create { background: #ff7d00; }
.token-dot-cache-5m { background: #f77234; }
.token-dot-cache-1h { background: #eb2f96; }
.token-dot-reasoning { background: #7b61ff; }
.token-dot-audio { background: #3491fa; }
.token-dot-image { background: #f53f3f; }

/* 费用单元格 */
.cost-cell {
	cursor: pointer;
	border-radius: 4px;
	padding: 2px 4px;
	margin: -2px -4px;
	transition: background 0.15s;
}
.cost-cell:hover {
	background: rgba(22, 93, 255, 0.06);
}
.cost-value {
	font-weight: 600;
	font-size: 13px;
}
.dark-tooltip {
	min-width: 180px;
	font-size: 12px;
	background: #1e293b;
	color: #f1f5f9;
	padding: 10px 14px;
	border-radius: 8px;
	line-height: 1.8;
}
.dark-tooltip-title {
	font-weight: 600;
	color: var(--ta-text-tertiary);
	margin-bottom: 4px;
	font-size: 11px;
	text-transform: uppercase;
	letter-spacing: 0.5px;
}
.dark-tooltip-row {
	display: flex;
	justify-content: space-between;
	align-items: center;
	gap: 20px;
	padding: 1px 0;
}
.dark-tooltip-label {
	color: var(--ta-text-tertiary);
}
.dark-tooltip-value {
	font-weight: 500;
	color: #f1f5f9;
}
.dark-tooltip-divider {
	height: 1px;
	background: #334155;
	margin: 6px 0;
}
.dark-tooltip-total {
	color: #38bdf8;
	font-weight: 700;
}
.dark-tooltip-highlight {
	color: #38bdf8;
	font-weight: 600;
}
.dark-tooltip-success {
	color: #34d399;
	font-weight: 700;
}

/* 模型上游 */
.upstream-model {
	font-size: 11px;
	color: var(--ta-text-tertiary);
}

/* 模型列思考强度小字行 */
.reasoning-effort-line {
	font-size: 11px;
	color: var(--ta-text-tertiary);
}

/* 重试徽章 */
.retry-badge {
	display: inline-flex;
	align-items: center;
	padding: 1px 5px;
	font-size: 10px;
	font-weight: 600;
	line-height: 1.5;
	border-radius: 4px;
	background: #fff7e6;
	color: #d48806;
}

/* 时间 */
.time-text {
	font-size: 12px;
	color: var(--ta-text-secondary);
	white-space: nowrap;
}

</style>

<style scoped>
/* 详情弹窗 */
.detail-section {
	margin-top: 16px;
}
.detail-section-title {
	font-size: 13px;
	font-weight: 600;
	color: var(--ta-text-primary);
	margin-bottom: 8px;
	padding-left: 8px;
	border-left: 3px solid #165dff;
	display: flex;
	align-items: center;
	gap: 6px;
}
.snapshot-toggle {
	margin-left: auto;
	font-size: 12px;
}
.detail-icon {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	color: #165dff;
	font-size: 14px;
}
.detail-icon-error {
	color: #f53f3f;
}
.detail-grid {
	display: grid;
	grid-template-columns: 1fr 1fr;
	gap: 6px 24px;
}
.detail-item {
	display: flex;
	justify-content: space-between;
	align-items: center;
	padding: 4px 0;
	font-size: 13px;
}
.detail-item-full {
	grid-column: 1 / -1;
}
.detail-label {
	color: var(--ta-text-tertiary);
	flex-shrink: 0;
	display: flex;
	align-items: center;
	gap: 6px;
}
.detail-value {
	font-weight: 500;
	color: var(--ta-text-primary);
	text-align: right;
	word-break: break-all;
}
/* 消费明细小票风格 */
.receipt {
	margin-top: 8px;
	padding: 12px 14px;
	background: #fafafa;
	border: 1px dashed var(--ta-border);
	border-radius: 8px;
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
	font-size: 12.5px;
}
.receipt-head {
	display: flex;
	justify-content: space-between;
	align-items: center;
	padding-bottom: 8px;
	border-bottom: 1px dashed var(--ta-border);
	margin-bottom: 4px;
}
.receipt-brand {
	font-weight: 600;
	color: var(--ta-text-primary);
	letter-spacing: 0.5px;
}
.receipt-meta {
	color: var(--ta-text-tertiary);
	font-size: 11px;
}
.receipt-row {
	display: flex;
	justify-content: space-between;
	align-items: baseline;
	gap: 16px;
	padding: 3.5px 0;
	line-height: 1.5;
}
.receipt-label {
	color: var(--ta-text-tertiary);
	flex-shrink: 0;
}
.receipt-value {
	font-weight: 600;
	color: var(--ta-text-primary);
	text-align: right;
	white-space: nowrap;
	font-variant-numeric: tabular-nums;
}
.receipt-divider {
	margin: 6px 0;
	border-top: 1px dashed var(--ta-border);
}
.receipt-total {
	margin-top: 2px;
	font-size: 14px;
}
.receipt-total .receipt-label {
	color: var(--ta-text-primary);
	font-weight: 600;
}
.receipt-total .receipt-value {
	font-size: 15px;
}
/* 小票小计行（Token 合计） */
.receipt-strong .receipt-label {
	color: var(--ta-text-primary);
	font-weight: 600;
}
/* 小票值的灰色补充说明（如图片尺寸） */
.receipt-sub {
	margin-left: 4px;
	color: var(--ta-text-tertiary);
	font-weight: 400;
	font-size: 11px;
}
/* 关键结果摘要条 */
.detail-summary {
	display: flex;
	flex-direction: column;
	gap: 6px;
	padding: 12px 14px;
	background: var(--color-fill-2);
	border-radius: 8px;
}
.detail-summary-main {
	display: flex;
	align-items: center;
	gap: 8px;
	min-width: 0;
}
.summary-model {
	font-size: 14px;
	font-weight: 600;
	color: var(--ta-text-primary);
	white-space: nowrap;
	overflow: hidden;
	text-overflow: ellipsis;
}
.summary-upstream {
	font-size: 12px;
	font-weight: 400;
	color: var(--ta-text-tertiary);
}
.summary-cost {
	margin-left: auto;
	flex-shrink: 0;
	font-size: 16px;
	font-weight: 700;
	color: var(--ta-text-primary);
	font-variant-numeric: tabular-nums;
}
.detail-summary-sub {
	display: flex;
	align-items: center;
	flex-wrap: wrap;
	gap: 4px 8px;
	font-size: 12px;
	color: var(--ta-text-secondary);
}
.summary-dot {
	color: #c9cdd4;
}
.detail-summary-main .retry-badge {
	flex-shrink: 0;
}
/* 超长值单行省略（配合 title 提示） */
.detail-ellipsis {
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}
.mono-text {
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
	font-size: 12px;
}
.sub-text {
	color: var(--ta-text-tertiary);
	font-size: 12px;
}
.copy-btn {
	margin-left: 6px;
	font-size: 12px;
}

/* 计费快照结构化展示 */
.snapshot-grid {
	display: grid;
	grid-template-columns: 1fr 1fr;
	gap: 10px;
}
.snapshot-block {
	background: var(--color-fill-2);
	border-radius: 6px;
	padding: 10px 12px;
}
.snapshot-block-full {
	grid-column: 1 / -1;
}
.snapshot-block-title {
	font-size: 12px;
	font-weight: 600;
	color: var(--ta-text-primary);
	margin-bottom: 6px;
}
.snapshot-block-body {
	font-size: 12px;
}
.snapshot-row {
	display: flex;
	justify-content: space-between;
	align-items: center;
	padding: 2px 0;
	gap: 12px;
}
.snapshot-label {
	color: var(--ta-text-tertiary);
	white-space: nowrap;
}
.snapshot-value {
	font-weight: 500;
	color: var(--ta-text-primary);
	text-align: right;
}
.snapshot-formula-rules {
	display: flex;
	flex-direction: column;
	gap: 4px;
	margin-top: 4px;
}

.snapshot-formula-expr {
	display: flex;
	flex-direction: column;
	gap: 4px;
	margin-top: 8px;
	padding-top: 8px;
	border-top: 1px dashed var(--color-border-2);
}

.snapshot-rule-row {
	display: flex;
	align-items: center;
	gap: 6px;
}

.snapshot-rule-cond {
	font-family: 'JetBrains Mono', Consolas, monospace;
	font-size: 12px;
	color: var(--color-text-2);
	word-break: break-all;
}

.snapshot-text-title {
	font-size: 12px;
	font-weight: 600;
	color: var(--ta-text-tertiary);
	margin-bottom: 4px;
}
.billing-snapshot {
	background: #1e293b;
	color: #c9d1d9;
	padding: 12px;
	border-radius: 6px;
	font-size: 12px;
	font-family: 'SFMono-Regular', Consolas, monospace;
	white-space: pre-wrap;
	word-break: break-all;
	margin: 0;
	line-height: 1.6;
}
.detail-section-title.error-title {
	border-left-color: #f53f3f;
	color: #f53f3f;
}
.error-message {
	background: #fff2f0;
	border: 1px solid #ffccc7;
	color: #cb2634;
	padding: 12px;
	border-radius: 6px;
	font-size: 12px;
	font-family: 'SFMono-Regular', Consolas, monospace;
	word-break: break-all;
}
.text-success { color: #00b42a !important; }
.text-danger { color: #f53f3f !important; }
.text-warning { color: #ff7d00 !important; }

/* 统计汇总样式 */
.summary-item {
	display: inline-flex;
	align-items: center;
	font-size: 13px;
}

.summary-label {
	color: var(--color-text-2);
	margin-right: 6px;
}

.summary-value {
	font-weight: 600;
	font-size: 14px;
}

/* 不同指标使用不同颜色 */
.summary-cost .summary-value {
	color: rgb(var(--primary-6)); /* 蓝色 - 总费用 */
}

.summary-tokens .summary-value {
	color: rgb(var(--success-6)); /* 绿色 - Token数 */
}

.summary-cache .summary-value {
	color: rgb(var(--warning-6)); /* 橙色 - 缓存占比 */
}

.table-footer {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 16px;
	padding-top: 16px;
}

.table-footer-left {
	flex: 1;
	min-width: 0;
}

.table-footer-right {
	display: flex;
	align-items: center;
	gap: 12px;
	flex-shrink: 0;
}

/* 移动端：统计栏和分页栏分两行显示 */
@media (max-width: 768px) {
	.table-footer {
		flex-direction: column;
		align-items: stretch;
		gap: 12px;
	}

	.table-footer-right {
		flex-direction: column;
		align-items: stretch;
		gap: 8px;
	}

	.summary-item {
		font-size: 12px;
	}

	.summary-item .summary-value {
		font-size: 13px;
	}
}

/* 统计栏移入底部后，去掉全局样式的下边距，与分页栏垂直居中 */
.table-footer :deep(.table-stats) {
	margin-bottom: 0;
}

/* 筛选区已由 FilterBar layout="grid" 统一栅格接管（列宽随容器自适应），
   不再需要旧的定宽日期 + 弹性下拉布局样式 */

/* 导出对账单弹窗 */
.export-modal-body {
	padding: 4px 0;
}
.export-section-title {
	font-weight: 600;
	font-size: 13px;
	margin: 12px 0 8px;
}
.export-scope-grid {
	display: grid;
	grid-template-columns: 1fr 1fr;
	gap: 8px;
}
.export-scope-card {
	border: 1px solid var(--color-border-2);
	border-radius: 6px;
	padding: 10px 12px;
	cursor: pointer;
	transition: all 0.2s;
}
.export-scope-card:hover {
	border-color: var(--color-border-3);
}
.export-scope-card.active {
	border-color: rgb(var(--primary-6));
	background: rgba(var(--primary-1), 0.6);
}
.export-scope-name {
	font-weight: 600;
	font-size: 13px;
	margin-bottom: 2px;
}
.export-scope-desc {
	font-size: 12px;
	color: var(--color-text-3);
	line-height: 1.5;
}
.export-modal-footer {
	display: flex;
	justify-content: flex-end;
	gap: 8px;
	margin-top: 16px;
}
.export-task-header-bar {
	display: flex;
	align-items: center;
	justify-content: space-between;
	margin: 16px 0 8px;
	padding-top: 12px;
	border-top: 1px solid var(--color-border-2);
}
.export-task-list {
	max-height: 280px;
	overflow-y: auto;
	border: 1px solid var(--color-border-2);
	border-radius: 6px;
	padding: 8px;
}
.export-task-empty {
	text-align: center;
	color: var(--color-text-3);
	font-size: 12px;
	padding: 24px 0;
}
.export-task-item {
	padding: 8px 10px;
	border-bottom: 1px solid var(--color-border-1);
}
.export-task-item:last-child {
	border-bottom: none;
}
.export-task-head {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
}
.export-task-name {
	font-weight: 500;
	font-size: 13px;
}
.export-task-meta {
	margin-top: 4px;
	font-size: 12px;
	color: var(--color-text-2);
	display: flex;
	flex-wrap: wrap;
	gap: 6px;
}
.export-task-error {
	margin-top: 4px;
	font-size: 12px;
	color: rgb(var(--danger-6));
}
.export-task-ops {
	margin-top: 6px;
	display: flex;
	align-items: center;
	justify-content: space-between;
}
.export-task-time {
	font-size: 11px;
	color: var(--color-text-3);
}
@media (max-width: 768px) {
	.export-scope-grid {
		grid-template-columns: 1fr;
	}
}
</style>
