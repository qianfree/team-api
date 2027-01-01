<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch, computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NButton, NInput, NSelect } from 'naive-ui'
import { useRouter } from 'vue-router'
import Icon from '@/components/common/Icon.vue'
import BaseModal from '@/components/common/BaseModal.vue'
import DateTimeRangePicker from '@/components/common/DateTimeRangePicker.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import BasePagination from '@/components/common/BasePagination.vue'
import request from '@/utils/request'
import { tableScrollX } from '@/utils/renderUtils'
import { useExport } from '@/composables/useExport'
import { formatBilling } from '@/composables/useCurrency'
import { toast } from '@/utils/toast'
import { renderRequestMetaCell, requestMetaEntries } from '@/utils/requestMeta'
import { tr } from '@/i18n'

// timestamp(ms) ↔ 后端字符串 YYYY-MM-DD HH:mm:ss
function tsToStr(ts: number): string {
	const d = new Date(ts)
	const pad = (n: number) => String(n).padStart(2, '0')
	return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}
// 默认查询当天：开始 = 当天 0 点，结束 = 当天 23:59:59
function todayStart(): string {
	const d = new Date()
	d.setHours(0, 0, 0, 0)
	return tsToStr(d.getTime())
}
function todayEnd(): string {
	const d = new Date()
	d.setHours(23, 59, 59, 999)
	return tsToStr(d.getTime())
}

const loading = ref(false)
const logs = ref<any[]>([])
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

// 查询表单数据
const filters = ref({
	start_date: todayStart(),
	end_date: todayEnd(),
	username: '',
	model: '',
	status: '',
	requestType: '',
})

// 导出配置弹窗：自动分流（时间跨度 < 10 天且数量 < 30 万条 → 同步直下；否则自动转为后台异步导出，最高 5000 万条）
const SYNC_EXPORT_MAX_DAYS = 10
const SYNC_EXPORT_MAX_ROWS = 300000

const exportModalVisible = ref(false)
const exportFormat = ref<'csv' | 'xlsx'>('xlsx')

interface TenantAsyncExportTask {
	id: number
	name: string
	status: string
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

const exportSpanDays = computed(() => {
	const startMs = parseDateTimeMs(filters.value.start_date, false)
	if (startMs === null) return null
	const endMs = filters.value.end_date ? parseDateTimeMs(filters.value.end_date, true) : Date.now()
	if (endMs === null || endMs < startMs) return null
	return (endMs - startMs) / (24 * 60 * 60 * 1000)
})

const shouldUseAsyncExport = computed(() => {
	if (exportSpanDays.value !== null && exportSpanDays.value >= SYNC_EXPORT_MAX_DAYS) return true
	if (total.value >= SYNC_EXPORT_MAX_ROWS) return true
	return false
})

const asyncExportReason = computed(() => {
	const reasons: string[] = []
	if (exportSpanDays.value !== null && exportSpanDays.value >= SYNC_EXPORT_MAX_DAYS) {
		reasons.push(tr('service.usage.reasonTimeSpan', { days: exportSpanDays.value.toFixed(1) }))
	}
	if (total.value >= SYNC_EXPORT_MAX_ROWS) {
		reasons.push(tr('service.usage.reasonRowCount', { count: total.value.toLocaleString() }))
	}
	return reasons.join(tr('service.usage.reasonJoiner'))
})

const asyncExportTasks = ref<TenantAsyncExportTask[]>([])
const asyncTasksLoading = ref(false)
const asyncSubmitting = ref(false)
const asyncDownloadingId = ref<number | null>(null)
let asyncPollTimer: ReturnType<typeof setTimeout> | null = null
// 连续失败计数：达到上限自动停止轮询，网络/服务异常时不反复触发全局错误提示
let asyncPollFailures = 0

// 导出任务状态枚举显示名：键保持原值，未知值回退原值
const exportTaskStatusLabel: Record<string, string> = {
	pending: tr('service.usage.taskStatusPending'),
	running: tr('service.usage.taskStatusRunning'),
	succeeded: tr('service.usage.taskStatusSucceeded'),
	failed: tr('service.usage.taskStatusFailed'),
	cancelled: tr('service.usage.taskStatusCancelled'),
}

const exportTaskStatusClass: Record<string, string> = {
	pending: 'bg-blue-100 text-blue-700',
	running: 'bg-amber-100 text-amber-800',
	succeeded: 'bg-emerald-100 text-emerald-700',
	failed: 'bg-red-100 text-red-700',
	cancelled: 'bg-surface-3 text-ink-2',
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
		const res: any = await request.get('/tenant/usage-logs/export-tasks', { params: { page: 1, page_size: 10 } })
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
	const params: any = {
		username: filters.value.username,
		model: filters.value.model,
		status: filters.value.status,
		request_type: filters.value.requestType ? Number(filters.value.requestType) : undefined,
	}
	if (filters.value.start_date) {
		params.start_date = filters.value.start_date
	}
	if (filters.value.end_date) {
		params.end_date = filters.value.end_date
	}
	return params
}

function openExportModal() {
	exportModalVisible.value = true
	fetchAsyncExportTasks()
}

async function submitAsyncExport() {
	if (!filters.value.start_date) {
		toast.error(tr('service.usage.errStartTimeAsync'))
		return
	}
	asyncSubmitting.value = true
	try {
		await request.post('/tenant/usage-logs/export-tasks', {
			...buildExportFilterParams(),
			format: exportFormat.value,
		})
		toast.success(tr('service.usage.asyncExportCreated'))
		await fetchAsyncExportTasks()
	} catch {
		// 统一由拦截器提示
	} finally {
		asyncSubmitting.value = false
	}
}

async function handleUnifiedExport() {
	if (!filters.value.start_date) {
		toast.error(tr('service.usage.errStartTime'))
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
		toast.info(tr('service.usage.exportFallbackAsync'))
		await submitAsyncExport()
	}
}

async function cancelAsyncExportTask(taskId: number) {
	try {
		await request.post(`/tenant/usage-logs/export-tasks/${taskId}/cancel`)
		toast.success(tr('service.usage.exportCancelled'))
		await fetchAsyncExportTasks()
	} catch {
		// 统一由拦截器提示
	}
}

async function downloadAsyncExportTask(task: TenantAsyncExportTask) {
	asyncDownloadingId.value = task.id
	try {
		const res: any = await request.get(`/tenant/usage-logs/export-tasks/${task.id}/download`)
		const info = res.data?.data
		if (!info?.download_url) {
			toast.error(tr('service.usage.downloadUrlFailed'))
			return
		}
		if (info.direct) {
			const a = document.createElement('a')
			a.href = info.download_url
			a.download = info.filename || task.filename || `usage_export_${task.id}.zip`
			a.rel = 'noopener'
			document.body.appendChild(a)
			a.click()
			document.body.removeChild(a)
			toast.success(tr('service.usage.downloadStarted'))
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
		toast.success(tr('service.usage.downloadSuccess'))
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

const { exporting, exportFile } = useExport({
	url: '/tenant/usage-logs/export',
	getFilters: () => buildExportFilterParams(),
})

// 详情弹窗：列表接口只返回表格展示字段，billing_summary / error_message /
// user_agent / request_id 等大字段经详情接口按 id 按需加载
const detailModal = ref(false)
const detailLoading = ref(false)
const detailLog = ref<any>(null)
const router = useRouter()

// 成本 Tooltip
const costTooltipVisible = ref(false)
const costTooltipPos = ref({ x: 0, y: 0 })
const costTooltipData = ref<any>(null)

// Token Tooltip
const tokenTooltipVisible = ref(false)
const tokenTooltipPos = ref({ x: 0, y: 0 })
const tokenTooltipData = ref<any>(null)

const statusBadgeClass: Record<string, string> = {
	success: 'bg-emerald-100 text-emerald-800',
	error: 'bg-red-100 text-red-800',
	interrupted: 'bg-amber-100 text-amber-800',
	timeout: 'bg-amber-100 text-amber-800',
	cancelled: 'bg-surface-3 text-ink',
}

// 状态枚举显示名：键保持原值，未知值回退原值
const statusLabel: Record<string, string> = {
	success: tr('service.usage.statusSuccess'),
	error: tr('service.usage.statusError'),
	interrupted: tr('service.usage.statusInterrupted'),
	timeout: tr('service.usage.statusTimeout'),
	cancelled: tr('service.usage.statusCancelled'),
}

const requestTypeBadge: Record<number, string> = {
	1: 'bg-surface-3 text-ink',
	2: 'bg-blue-100 text-blue-800',
	3: 'bg-orange-100 text-orange-800',
		4: 'bg-violet-100 text-violet-800',
}

const requestTypeLabel: Record<number, string> = {
	1: tr('service.usage.typeSync'),
	2: tr('service.usage.typeStream'),
	3: tr('service.usage.typeAsync'),
		4: 'WebSocket',
}

const billingModeBadge: Record<string, string> = {
	token: 'bg-surface-3 text-ink',
	per_request: 'bg-blue-100 text-blue-800',
	tiered: 'bg-indigo-100 text-indigo-800',
	per_second: 'bg-emerald-100 text-emerald-800',
	special: 'bg-amber-100 text-amber-800',
}

// 思考强度 badge 着色：枚举按强度渐进（xhigh/max/ultra 为各家厂商的超高档），
// budget:N 等其他值统一绿色
const reasoningEffortBadge: Record<string, string> = {
	none: 'bg-surface-3 text-ink',
	minimal: 'bg-surface-3 text-ink',
	low: 'bg-cyan-100 text-cyan-700',
	medium: 'bg-blue-100 text-blue-700',
	high: 'bg-violet-100 text-violet-700',
	enabled: 'bg-violet-100 text-violet-700',
	adaptive: 'bg-indigo-100 text-indigo-700',
	dynamic: 'bg-indigo-100 text-indigo-700',
	xhigh: 'bg-rose-100 text-rose-700',
	max: 'bg-rose-100 text-rose-700',
	ultra: 'bg-rose-100 text-rose-700',
}

const billingModeLabel: Record<string, string> = {
	token: tr('service.usage.billingToken'),
	per_request: tr('service.usage.billingPerRequest'),
	tiered: tr('service.usage.billingTiered'),
	per_second: tr('service.usage.billingPerSecond'),
	special: tr('service.usage.billingSpecial'),
}

const billingSourceLabel: Record<string, string> = {
	base: tr('service.usage.srcBase'),
	tenant_custom: tr('service.usage.srcTenantCustom'),
	tenant: tr('service.usage.srcTenant'),
	custom: tr('service.usage.srcCustom'),
	plan: tr('service.usage.srcPlan'),
	// 历史值：2026-10 前失败/超时任务行曾写 "task"，现统一为定价来源语义；保留翻译供存量行展示，勿删
	task: tr('service.usage.srcTask'),
}

// 流结束原因：client_gone（流中途断开，客户端已收到部分输出）与 client_gone_no_resp
//（首字节前断开，客户端未收到任何输出——多为客户端后台任务超时或用户提前取消）是两种
// 不同形态，前者红色值得关注，后者灰色属客户端自身行为
const streamEndReasonLabel: Record<string, string> = {
	done: tr('service.usage.streamDone'),
	client_gone: tr('service.usage.streamClientGone'),
	client_gone_no_resp: tr('service.usage.streamClientGoneNoResp'),
	timeout: tr('service.usage.streamTimeout'),
	upstream_truncated: tr('service.usage.streamUpstreamTruncated'),
	handler_stop: tr('service.usage.streamHandlerStop'),
	scanner_err: tr('service.usage.streamScannerErr'),
	ping_fail: tr('service.usage.streamPingFail'),
	eof: tr('service.usage.streamEof'),
	panic: tr('service.usage.streamPanic'),
	error: tr('service.usage.streamError'),
}

const streamEndReasonClass: Record<string, string> = {
	done: 'bg-emerald-100 text-emerald-800',
	client_gone: 'bg-red-100 text-red-700',
	client_gone_no_resp: 'bg-surface-3 text-ink-2',
	timeout: 'bg-amber-100 text-amber-700',
	upstream_truncated: 'bg-red-100 text-red-700',
	handler_stop: 'bg-amber-100 text-amber-700',
	scanner_err: 'bg-red-100 text-red-700',
	ping_fail: 'bg-amber-100 text-amber-700',
	eof: 'bg-amber-100 text-amber-700',
	panic: 'bg-red-100 text-red-700',
	error: 'bg-red-100 text-red-700',
}

// 统计汇总（表格左下角）：与列表共用筛选条件；筛选未变化时不重复请求
const summary = ref<{ total_cost: number; total_output_tokens: number; cache_read_ratio: number } | null>(null)
let lastSummaryFilters = ''

async function fetchSummary() {
	const params: any = {}
	if (filters.value.username) params.username = filters.value.username
	if (filters.value.model) params.model = filters.value.model
	if (filters.value.status) params.status = filters.value.status
	if (filters.value.requestType) params.request_type = filters.value.requestType
	if (filters.value.start_date) params.start_date = filters.value.start_date
	if (filters.value.end_date) params.end_date = filters.value.end_date

	// 筛选条件没变就不重复拉统计（翻页刷新列表但统计不变）
	const currentFilters = JSON.stringify(params)
	if (currentFilters === lastSummaryFilters && summary.value !== null) return

	try {
		const res: any = await request.get('/tenant/usage-logs/summary', { params })
		summary.value = res.data?.data || null
		lastSummaryFilters = currentFilters
	} catch {
		summary.value = null
	}
}

async function fetchLogs() {
	// 统计与列表并行拉取，不阻塞列表渲染
	fetchSummary()
	loading.value = true
	try {
		const params: any = { page: page.value, page_size: pageSize.value }
		if (filters.value.username) params.username = filters.value.username
		if (filters.value.model) params.model = filters.value.model
		if (filters.value.status) params.status = filters.value.status
		if (filters.value.requestType) params.request_type = filters.value.requestType
		if (filters.value.start_date) params.start_date = filters.value.start_date
		if (filters.value.end_date) params.end_date = filters.value.end_date

		const res: any = await request.get('/tenant/usage-logs', { params })
		const raw = res.data?.data
		logs.value = Array.isArray(raw) ? raw : (raw?.data || raw?.list || [])
		total.value = raw?.total || 0
	} catch {
		logs.value = []
	} finally {
		loading.value = false
	}
}

function applyFilters() {
	page.value = 1
	fetchLogs()
}

function resetFilters() {
	filters.value = {
		start_date: todayStart(),
		end_date: todayEnd(),
		username: '',
		model: '',
		status: '',
		requestType: '',
	}
	page.value = 1
	fetchLogs()
}

async function openDetail(log: any) {
	detailModal.value = true
	detailLoading.value = true
	detailLog.value = null
	try {
		const res: any = await request.get(`/tenant/usage-logs/${log.id}`)
		detailLog.value = res.data?.data || null
	} catch {
		detailLog.value = null
	} finally {
		detailLoading.value = false
	}
}

// 金额格式化统一走本位币（formatBilling 内部读取响应式 displayCurrency，配置变化自动重渲染）
function formatCost(n: any): string {
	const v = Number(n)
	if (n == null || isNaN(v)) return formatBilling(0, 6)
	return formatBilling(v, 6)
}

// toolUsageText 工具调用计数 JSON（如 {"web_search": 3}）转展示文本（"web_search×3"），
// 解析失败或为空返回空串（费用行只展示金额，明细小字留空）
function toolUsageText(raw: unknown): string {
	if (!raw || typeof raw !== 'string') return ''
	try {
		const obj = JSON.parse(raw)
		if (!obj || typeof obj !== 'object' || Array.isArray(obj)) return ''
		return Object.entries(obj as Record<string, unknown>)
			.filter(([, n]) => Number(n) > 0)
			.map(([tool, n]) => `${tool}×${Number(n)}`)
			.join('，')
	} catch {
		return ''
	}
}

function formatMs(n: any): string {
	const v = Number(n)
	if (n == null || isNaN(v) || v <= 0) return '-'
	return v < 1000 ? `${v}ms` : `${(v / 1000).toFixed(2)}s`
}

function formatTime(s: string): string {
	if (!s) return '-'
	return s.replace('T', ' ').substring(0, 19)
}

function copyText(text: string) {
	navigator.clipboard.writeText(text).then(() => {}).catch(() => {})
}

function viewAuditLog(requestId: string, taskId?: string) {
	const query: Record<string, string> = {}
	if (taskId) query.task_id = taskId
	else query.request_id = requestId
	router.push({ name: 'TenantRequestAuditLogs', query })
}

// Tooltip helpers
function showCostTooltip(event: MouseEvent, row: any) {
	const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
	costTooltipData.value = row
	costTooltipPos.value = { x: rect.right + 8, y: rect.top + rect.height / 2 }
	costTooltipVisible.value = true
}

function hideCostTooltip() {
	costTooltipVisible.value = false
	costTooltipData.value = null
}

function showTokenTooltip(event: MouseEvent, row: any) {
	const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
	tokenTooltipData.value = row
	tokenTooltipPos.value = { x: rect.right + 8, y: rect.top + rect.height / 2 }
	tokenTooltipVisible.value = true
}

function hideTokenTooltip() {
	tokenTooltipVisible.value = false
	tokenTooltipData.value = null
}

// NDataTable 列定义
const columns = computed<DataTableColumns<any>>(() => [
	// 时间列置于首列，便于按时间快速浏览
	{
		title: tr('service.common.colTime'),
		key: 'created_at',
		width: 170,
		render: (row) =>
			h('span', { class: 'text-sm text-ink-2 whitespace-nowrap' }, formatTime(row.created_at)),
	},
	{
		title: tr('service.common.colUserProject'),
		key: 'user',
		width: 160,
		render: (row) =>
			row.project_name
				? h('span', { class: 'text-sm text-primary-600 font-medium' }, row.project_name)
				: h('span', { class: 'text-sm text-ink-2' }, row.username || '-'),
	},
	{
		title: 'API Key',
		key: 'api_key',
		width: 160,
		render: (row) => h('span', { class: 'text-sm text-ink-2' }, row.api_key_name || row.api_key_id || '-'),
	},
	{
		title: tr('service.common.colModel'),
		key: 'model',
		width: 170,
		render: (row) => h('span', { class: 'font-medium text-ink break-all' }, row.model_name),
	},
	{
		title: tr('service.common.colType'),
		key: 'type',
		width: 120,
		render: (row) => {
			const children: any[] = [
				h(
					'span',
					{
						class: [
							'inline-flex items-center rounded px-2 py-0.5 text-xs font-medium',
							requestTypeBadge[row.request_type] || 'bg-surface-3 text-ink',
						],
					},
					requestTypeLabel[row.request_type] || '-'
				),
			]
			if (row.billing_mode) {
				children.push(
					h(
						'span',
						{
							class: [
								'ml-1 inline-flex items-center rounded px-2 py-0.5 text-xs font-medium',
								billingModeBadge[row.billing_mode] || 'bg-surface-3 text-ink',
							],
						},
						billingModeLabel[row.billing_mode] || row.billing_mode
					)
				)
			}
			return h('div', { class: 'flex items-center gap-1' }, children)
		},
	},
	{
		title: tr('service.usage.reasoningEffort'),
		key: 'reasoning_effort',
		width: 110,
		render: (row) => {
			if (!row.reasoning_effort) return h('span', { class: 'text-sm text-ink-3' }, '-')
			return h(
				'span',
				{
					class: [
						'inline-flex items-center rounded px-2 py-0.5 text-xs font-medium',
						reasoningEffortBadge[row.reasoning_effort] || 'bg-emerald-100 text-emerald-700',
					],
				},
				row.reasoning_effort
			)
		},
	},
	{
		title: tr('service.common.colSpec'),
		key: 'request_meta',
		width: 170,
		render: (row) => renderRequestMetaCell(row.request_meta),
	},
	{
		title: 'Token',
		key: 'token',
		width: 200,
		render: (row) =>
			h('div', { class: 'flex items-center gap-1.5' }, [
				// 两行网格排列（与管理后台用量日志页一致）：上行输入/输出，下行缓存读取/创建
				h('div', { class: 'grid flex-1 grid-cols-2 gap-x-3' }, [
					h('div', { class: 'inline-flex min-w-0 items-center gap-1' }, [
						h(Icon, { name: 'arrowUp', size: 'sm', class: 'h-3.5 w-3.5 shrink-0 text-violet-500' }),
						h('span', { class: 'min-w-0 truncate font-medium text-ink' }, (row.input_tokens || 0).toLocaleString()),
					]),
					h('div', { class: 'inline-flex min-w-0 items-center gap-1' }, [
						h(Icon, { name: 'arrowDown', size: 'sm', class: 'h-3.5 w-3.5 shrink-0 text-emerald-500' }),
						h('span', { class: 'min-w-0 truncate font-medium text-ink' }, (row.output_tokens || 0).toLocaleString()),
					]),
					h('div', { class: 'inline-flex min-w-0 items-center gap-1' }, [
						h(Icon, { name: 'bookOpen', size: 'xs', class: 'h-3.5 w-3.5 shrink-0 text-sky-500' }),
						h('span', { class: 'min-w-0 truncate text-xs font-medium text-sky-600' }, (row.cache_read_tokens || 0).toLocaleString()),
					]),
					h('div', { class: 'inline-flex min-w-0 items-center gap-1' }, [
						h(Icon, { name: 'edit', size: 'xs', class: 'h-3.5 w-3.5 shrink-0 text-amber-500' }),
						h('span', { class: 'min-w-0 truncate text-xs font-medium text-amber-600' }, (row.cache_creation_tokens || 0).toLocaleString()),
					]),
				]),
				h(
					'div',
					{
						class: 'group relative',
						onClick: (e: Event) => e.stopPropagation(),
						onMouseenter: (e: MouseEvent) => showTokenTooltip(e, row),
						onMouseleave: hideTokenTooltip,
					},
					[
						h(
							'div',
							{ class: 'flex h-4 w-4 cursor-help items-center justify-center rounded-full bg-surface-3 transition-colors group-hover:bg-blue-100' },
							[h(Icon, { name: 'infoCircle', size: 'xs', class: 'text-ink-3 group-hover:text-blue-500' })]
						),
					]
				),
			]),
	},
	{
		title: tr('service.common.colCost'),
		key: 'cost',
		width: 120,
		render: (row) =>
			h('div', { class: 'flex items-center gap-1.5' }, [
				h('span', { class: 'font-medium text-emerald-600' }, formatCost(row.actual_cost || row.total_cost)),
				h(
					'div',
					{
						class: 'group relative',
						onClick: (e: Event) => e.stopPropagation(),
						onMouseenter: (e: MouseEvent) => showCostTooltip(e, row),
						onMouseleave: hideCostTooltip,
					},
					[
						h(
							'div',
							{ class: 'flex h-4 w-4 cursor-help items-center justify-center rounded-full bg-surface-3 transition-colors group-hover:bg-blue-100' },
							[h(Icon, { name: 'infoCircle', size: 'xs', class: 'text-ink-3 group-hover:text-blue-500' })]
						),
					]
				),
			]),
	},
	{
		title: tr('service.usage.colDuration'),
		key: 'latency',
		width: 110,
		render: (row) => {
			const children: any[] = [h('div', { class: 'text-sm text-ink-2' }, formatMs(row.latency_ms))]
			if (row.first_token_ms > 0) {
				children.push(h('div', { class: 'text-xs text-ink-3' }, 'TTFT ' + formatMs(row.first_token_ms)))
			}
			return h('div', { class: 'leading-tight' }, children)
		},
	},
	{
		title: tr('service.common.colStatus'),
		key: 'status',
		width: 100,
		render: (row) => {
			const children: any[] = [
				h(
					'span',
					{
						class: [
							'inline-flex items-center rounded px-2 py-0.5 text-xs font-medium',
							statusBadgeClass[row.status] || 'bg-surface-3 text-ink',
						],
					},
					statusLabel[row.status] || row.status
				),
			]
			if (row.retry_index > 0) {
				children.push(
					h(
						'span',
						{
							class: 'inline-flex items-center rounded px-1.5 py-0.5 text-[10px] font-medium leading-tight bg-amber-100 text-amber-600',
							title: tr('service.usage.retryTitle', { n: row.retry_index }),
						},
						'R' + row.retry_index
					)
				)
			}
			return h('div', { class: 'flex items-center gap-1' }, children)
		},
	},
	{
		title: tr('service.common.colActions'),
		key: 'actions',
		width: 80,
		fixed: 'right',
		align: 'right',
		render: (row) =>
			h(NButton, { text: true, type: 'primary', size: 'small', onClick: () => openDetail(row) }, { default: () => tr('service.common.detail') }),
	},
])

// pageSize 变化回第 1 页并刷新
function handlePageChange(p: number) {
	// pageSize 变化时 BasePagination 会先发 update:page-size 再补发 update:model-value(1)，避免重复请求
	if (page.value === p) return
	page.value = p
	fetchLogs()
}

function handlePageSizeChange() {
	page.value = 1
	fetchLogs()
}

onMounted(() => {
	fetchLogs()
})
</script>

<template>
	<div class="viewport-table-page space-y-6">
		<!-- Filters -->
		<div class="card">
			<div class="card-body !p-4">
				<form class="flex flex-wrap items-center gap-x-3 gap-y-3" @submit.prevent="applyFilters">
					<DateTimeRangePicker
						v-model:start="filters.start_date"
						v-model:end="filters.end_date"
						@change="applyFilters"
					/>
					<div class="flex items-center gap-2">
						<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('finance.tx.username') }}</label>
						<n-input v-model:value="filters.username" :placeholder="$t('finance.tx.searchUserPlaceholder')" style="width:120px" @keydown.enter="applyFilters" />
					</div>
					<div class="flex items-center gap-2">
						<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('service.usage.modelNameLabel') }}</label>
						<n-input v-model:value="filters.model" :placeholder="$t('finance.tx.modelPlaceholder')" style="width:160px" @keydown.enter="applyFilters" />
					</div>
					<div class="flex items-center gap-2">
						<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('service.common.colStatus') }}</label>
						<n-select
							v-model:value="filters.status"
							:options="[
								{ value: '', label: $t('service.common.all') },
								{ value: 'success', label: $t('service.usage.statusSuccess') },
								{ value: 'error', label: $t('service.usage.statusError') },
								{ value: 'interrupted', label: $t('service.usage.statusInterrupted') },
								{ value: 'timeout', label: $t('service.usage.statusTimeout') },
							]"
							style="width:100px"
						/>
					</div>
					<div class="flex items-center gap-2">
						<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('service.usage.requestTypeLabel') }}</label>
						<n-select
							v-model:value="filters.requestType"
							:options="[
								{ value: '', label: $t('service.common.all') },
								{ value: '1', label: $t('service.usage.typeSync') },
								{ value: '2', label: $t('service.usage.typeStream') },
								{ value: '3', label: $t('service.usage.typeAsync') },
							]"
							style="width:100px"
						/>
					</div>
					<div class="ml-auto flex items-center gap-2">
						<button type="submit" class="btn btn-primary btn-sm">
							<Icon name="search" size="sm" />
							{{ $t('layout.filter.search') }}
						</button>
						<button type="button" class="btn btn-secondary btn-sm" @click="resetFilters">{{ $t('layout.filter.reset') }}</button>
						<span class="mx-1 h-6 w-px bg-surface-3" aria-hidden="true" />
						<button type="button" class="btn btn-secondary btn-sm" :disabled="exporting || loading" @click="openExportModal">
							<Icon v-if="exporting" name="refresh" size="sm" class="animate-spin" />
							<Icon v-else name="download" size="sm" />
							{{ $t('service.usage.exportStatement') }}
						</button>
					</div>
				</form>
			</div>
		</div>

		<!-- Logs Table / 移动端卡片 -->
		<div class="viewport-table-panel relative z-0 overflow-hidden">
			<ResponsiveDataTable
				remote
				fill-height
				:item-count="total"
				:page-sizes="[10, 20, 50, 100]"
				show-size-picker
				:show-pagination="false"
				:loading="loading"
				:columns="columns"
				:scroll-x="tableScrollX(columns)"
				:data="logs"
				:row-key="(row: any) => row.id"
				card-title-key="model"
				card-badge-key="status"
				card-subtitle-key="created_at"
				:card-fields="[
					{ key: 'user' },
					{ key: 'api_key' },
					{ key: 'type' },
					{ key: 'token', full: true },
					{ key: 'cost' },
					{ key: 'latency' },
				]"
				card-actions-key="actions"
				:row-click="openDetail"
			>
				<template #empty>
					<div class="empty-state">
						<Icon name="document" size="xl" class="empty-state-icon" />
						<p class="empty-state-title">{{ $t('service.usage.emptyTitle') }}</p>
						<p class="empty-state-description">{{ $t('service.usage.emptyHint') }}</p>
					</div>
				</template>
			</ResponsiveDataTable>

			<!-- 底部栏：左统计汇总、右分页（PC 同一行，窄屏自动换行；与列表共用筛选口径） -->
			<div class="flex flex-shrink-0 flex-wrap items-center justify-between gap-x-4 gap-y-1.5 border-t border-line-soft px-4 py-1.5">
				<div v-if="summary" class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-ink-3">
					<span>{{ $t('service.usage.totalCostLabel') }}<span class="font-semibold tabular-nums text-primary-600">{{ formatCost(summary.total_cost) }}</span></span>
					<span class="hidden h-3 w-px bg-surface-3 sm:block" />
					<span>{{ $t('service.usage.totalOutputTokensLabel') }}<span class="font-semibold tabular-nums text-emerald-600">{{ (summary.total_output_tokens || 0).toLocaleString() }}</span></span>
					<span class="hidden h-3 w-px bg-surface-3 sm:block" />
					<span>{{ $t('service.usage.cacheReadRatioLabel') }}<span class="font-semibold tabular-nums text-amber-600">{{ (summary.cache_read_ratio || 0).toFixed(2) }}%</span></span>
				</div>
				<BasePagination
					:model-value="page"
					:page-size="pageSize"
					:total="total"
					:page-size-options="[10, 20, 50, 100]"
					show-size-changer
					class="mx-auto sm:mx-0 sm:ml-auto"
					style="width: auto"
					@update:model-value="handlePageChange"
					@update:page-size="handlePageSizeChange"
				/>
			</div>
		</div>

		<!-- 导出对账单弹窗：选择导出格式，系统按时间跨度(<10天)与记录数(<30万条)自动分流同步直下或后台异步导出 -->
		<n-modal v-model:show="exportModalVisible" preset="card" :title="$t('service.usage.exportTitle')" class="max-w-2xl" :bordered="false">
			<div class="space-y-4">
				<div
					class="rounded-lg p-3 text-xs leading-relaxed"
					:class="shouldUseAsyncExport ? 'bg-amber-50 text-amber-800' : 'bg-surface-2 text-ink-2'"
				>
					<p class="font-medium" :class="shouldUseAsyncExport ? 'text-amber-900' : 'text-ink-2'">
						{{ $t('service.usage.exportRange', { start: filters.start_date || $t('service.usage.noStartTime'), end: filters.end_date || $t('service.usage.untilNow'), count: total.toLocaleString() }) }}
					</p>
					<p v-if="shouldUseAsyncExport" class="mt-1">
						{{ $t('service.usage.exportAsyncLead', { reason: asyncExportReason }) }}<strong class="font-semibold">{{ $t('service.usage.exportAsyncMode') }}</strong>{{ $t('service.usage.exportAsyncTail') }}
					</p>
					<p v-else class="mt-1">
						{{ $t('service.usage.exportSyncLead') }}<strong class="font-semibold">{{ $t('service.usage.exportSyncMode') }}</strong>{{ $t('service.usage.exportSyncTail') }}
					</p>
				</div>

				<div>
					<p class="mb-2 text-sm font-medium">{{ $t('service.usage.exportFormatLabel') }}</p>
					<div class="grid grid-cols-2 gap-2">
						<button
							type="button"
							class="rounded-lg border p-3 text-left transition-colors"
							:class="exportFormat === 'xlsx' ? 'border-primary-500 bg-primary-50' : 'border-line hover:border-line-strong'"
							@click="exportFormat = 'xlsx'"
						>
							<span class="block text-sm font-medium">Excel (.xlsx)</span>
							<span class="mt-0.5 block text-xs text-ink-3">
								{{ shouldUseAsyncExport ? $t('service.usage.exportExcelAsyncDesc') : $t('service.usage.exportExcelSyncDesc') }}
							</span>
						</button>
						<button
							type="button"
							class="rounded-lg border p-3 text-left transition-colors"
							:class="exportFormat === 'csv' ? 'border-primary-500 bg-primary-50' : 'border-line hover:border-line-strong'"
							@click="exportFormat = 'csv'"
						>
							<span class="block text-sm font-medium">CSV (.csv)</span>
							<span class="mt-0.5 block text-xs text-ink-3">
								{{ shouldUseAsyncExport ? $t('service.usage.exportCsvAsyncDesc') : $t('service.usage.exportCsvSyncDesc') }}
							</span>
						</button>
					</div>
				</div>

				<div class="flex justify-end gap-2">
					<button type="button" class="btn btn-secondary btn-sm" @click="exportModalVisible = false">{{ $t('layout.common.close') }}</button>
					<button type="button" class="btn btn-primary btn-sm" :disabled="exporting || asyncSubmitting" @click="handleUnifiedExport">
						<Icon v-if="exporting || asyncSubmitting" name="refresh" size="sm" class="animate-spin" />
						<Icon v-else name="download" size="sm" />
						{{ shouldUseAsyncExport ? $t('service.usage.submitAsyncExport') : $t('service.usage.exportNow') }}
					</button>
				</div>

				<div class="border-t border-line pt-3">
					<div class="mb-2 flex items-center justify-between">
						<span class="text-xs font-semibold text-ink-2">{{ $t('service.usage.asyncTaskRecords') }}</span>
						<button type="button" class="btn btn-secondary btn-xs" :disabled="asyncTasksLoading" @click="fetchAsyncExportTasks()">
							{{ $t('finance.common.refresh') }}
						</button>
					</div>

					<div class="max-h-60 overflow-y-auto rounded-lg border border-line divide-y divide-line">
						<div v-if="asyncTasksLoading && asyncExportTasks.length === 0" class="py-6 text-center text-xs text-ink-3">
							{{ $t('layout.common.loading') }}
						</div>
						<div v-else-if="asyncExportTasks.length === 0" class="py-5 text-center text-xs text-ink-3">
							{{ $t('service.usage.noAsyncTasks') }}
						</div>
						<div v-for="t in asyncExportTasks" :key="t.id" class="p-3 text-xs">
							<div class="flex items-center justify-between gap-2">
								<span class="font-medium text-ink">{{ t.name }}</span>
								<div class="flex items-center gap-1.5">
									<span class="rounded bg-surface-3 px-1.5 py-0.5 text-[10px] font-medium uppercase text-ink-2">
										{{ t.format || 'csv' }}
									</span>
									<span class="rounded px-2 py-0.5 text-[11px] font-medium" :class="exportTaskStatusClass[t.status] || 'bg-surface-3 text-ink-2'">
										{{ exportTaskStatusLabel[t.status] || t.status }}
									</span>
								</div>
							</div>
							<div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-ink-3">
								<span>{{ $t('service.usage.exportedRows', { count: (t.exported_rows || 0).toLocaleString() }) }}</span>
								<span v-if="t.part_count > 0">{{ $t('service.usage.partCount', { count: t.part_count }) }}</span>
								<span v-if="t.file_size > 0">· {{ formatFileSize(t.file_size) }}</span>
								<span v-if="t.stage === 'uploading' && t.status === 'running'" class="text-primary-600">{{ $t('service.usage.uploadingZip') }}</span>
								<span v-if="t.truncated" class="text-amber-600">{{ $t('service.usage.truncatedAtLimit') }}</span>
							</div>
							<p v-if="t.error_message" class="mt-1 text-red-600">{{ t.error_message }}</p>
							<div class="mt-2 flex items-center justify-between">
								<span class="text-[11px] text-ink-3">{{ t.created_at }}</span>
								<div class="flex items-center gap-2">
									<button
										v-if="t.status === 'pending' || t.status === 'running'"
										type="button"
										class="btn btn-secondary btn-xs"
										@click="cancelAsyncExportTask(t.id)"
									>
										{{ $t('common.action.cancel') }}
									</button>
									<button
										v-if="t.status === 'succeeded'"
										type="button"
										class="btn btn-primary btn-xs"
										:disabled="asyncDownloadingId === t.id"
										@click="downloadAsyncExportTask(t)"
									>
										{{ asyncDownloadingId === t.id ? $t('service.usage.downloadPreparing') : $t('service.usage.downloadZip') }}
									</button>
								</div>
							</div>
						</div>
					</div>
				</div>
			</div>
		</n-modal>

		<!-- Token Tooltip -->
		<Teleport to="body">
			<div
				v-if="tokenTooltipVisible && tokenTooltipData"
				class="fixed z-[9999] pointer-events-none -translate-y-1/2"
				:style="{ left: tokenTooltipPos.x + 'px', top: tokenTooltipPos.y + 'px' }"
			>
				<div class="whitespace-nowrap rounded-lg border border-gray-700 bg-gray-900 px-3 py-2.5 text-xs text-white shadow-xl">
					<div class="space-y-1.5">
						<div>
							<div class="text-xs font-semibold text-ink-weak mb-1">{{ $t('service.usage.tokenDetailTitle') }}</div>
							<div class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.inputTokens') }}</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.input_tokens || 0).toLocaleString() }}</span>
							</div>
							<div class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.outputTokens') }}</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.output_tokens || 0).toLocaleString() }}</span>
							</div>
							<div  class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.common.cacheCreation') }}</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.cache_creation_tokens || 0).toLocaleString() }}</span>
							</div>
							<div  class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.common.cacheRead') }}</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.cache_read_tokens || 0).toLocaleString() }}</span>
							</div>
							<div  class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.cacheCreation5m') }}</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.cache_creation_5m_tokens || 0).toLocaleString() }}</span>
							</div>
							<div  class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.cacheCreation1h') }}</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.cache_creation_1h_tokens || 0).toLocaleString() }}</span>
							</div>
							<div v-if="tokenTooltipData.reasoning_tokens > 0" class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.reasoningTokens') }}</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.reasoning_tokens || 0).toLocaleString() }}</span>
							</div>
							<div v-if="tokenTooltipData.audio_input_tokens > 0" class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.audioInput') }}</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.audio_input_tokens || 0).toLocaleString() }}</span>
							</div>
							<div v-if="tokenTooltipData.audio_output_tokens > 0" class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.audioOutput') }}</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.audio_output_tokens || 0).toLocaleString() }}</span>
							</div>
							<div v-if="tokenTooltipData.image_output_tokens > 0" class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.imageOutput') }}</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.image_output_tokens || 0).toLocaleString() }}</span>
							</div>
						</div>
						<div class="flex items-center justify-between gap-6 border-t border-gray-700 pt-1.5">
							<span class="text-ink-3">{{ $t('service.usage.totalLabel') }}</span>
							<span class="font-semibold text-blue-400">{{ ((tokenTooltipData.input_tokens || 0) + (tokenTooltipData.output_tokens || 0) + (tokenTooltipData.cache_creation_tokens || 0) + (tokenTooltipData.cache_read_tokens || 0) + (tokenTooltipData.cache_creation_5m_tokens || 0) + (tokenTooltipData.cache_creation_1h_tokens || 0) + (tokenTooltipData.reasoning_tokens || 0) + (tokenTooltipData.audio_input_tokens || 0) + (tokenTooltipData.audio_output_tokens || 0) + (tokenTooltipData.image_output_tokens || 0)).toLocaleString() }}</span>
						</div>
					</div>
					<div class="absolute right-full top-1/2 h-0 w-0 -translate-y-1/2 border-b-[6px] border-r-[6px] border-t-[6px] border-b-transparent border-r-gray-900 border-t-transparent" />
				</div>
			</div>
		</Teleport>

		<!-- Cost Tooltip -->
		<Teleport to="body">
			<div
				v-if="costTooltipVisible && costTooltipData"
				class="fixed z-[9999] pointer-events-none -translate-y-1/2"
				:style="{ left: costTooltipPos.x + 'px', top: costTooltipPos.y + 'px' }"
			>
				<div class="whitespace-nowrap rounded-lg border border-gray-700 bg-gray-900 px-3 py-2.5 text-xs text-white shadow-xl">
					<div class="space-y-1.5">
						<div class="mb-2 border-b border-gray-700 pb-1.5">
							<div class="text-xs font-semibold text-ink-weak mb-1">{{ $t('service.usage.costDetailTitle') }}</div>
							<div class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.inputCost') }}</span>
								<span class="font-medium text-white">{{ formatCost(costTooltipData.input_cost || 0) }}</span>
							</div>
							<div class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.outputCost') }}</span>
								<span class="font-medium text-white">{{ formatCost(costTooltipData.output_cost || 0) }}</span>
							</div>
							<div v-if="costTooltipData.cache_creation_cost > 0" class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.cacheCreationCost') }}</span>
								<span class="font-medium text-white">{{ formatCost(costTooltipData.cache_creation_cost) }}</span>
							</div>
							<div v-if="costTooltipData.cache_read_cost > 0" class="flex items-center justify-between gap-4">
								<span class="text-ink-3">{{ $t('service.usage.cacheReadCost') }}</span>
								<span class="font-medium text-white">{{ formatCost(costTooltipData.cache_read_cost) }}</span>
							</div>
						</div>
						<div v-if="costTooltipData.rate_multiplier && costTooltipData.rate_multiplier !== 1" class="flex items-center justify-between gap-6">
							<span class="text-ink-3">{{ $t('service.usage.rateMultiplier') }}</span>
							<span class="font-semibold text-blue-400">{{ Number(costTooltipData.rate_multiplier).toFixed(4) }}x</span>
						</div>
						<div class="flex items-center justify-between gap-6">
							<span class="text-ink-3">{{ $t('service.usage.baseCost') }}</span>
							<span class="font-medium text-white">{{ formatCost(costTooltipData.total_cost || 0) }}</span>
						</div>
						<div class="flex items-center justify-between gap-6">
							<span class="text-ink-3">{{ $t('service.common.actualCost') }}</span>
							<span class="font-semibold text-emerald-400">{{ formatCost(costTooltipData.actual_cost || 0) }}</span>
						</div>
					</div>
					<div class="absolute right-full top-1/2 h-0 w-0 -translate-y-1/2 border-b-[6px] border-r-[6px] border-t-[6px] border-b-transparent border-r-gray-900 border-t-transparent" />
				</div>
			</div>
		</Teleport>

		<!-- Detail Modal -->
		<BaseModal
			:show="detailModal"
			:title="$t('service.usage.detailTitle')"
			width="extra-wide"
			@close="detailModal = false"
		>
			<!-- 详情按 id 懒加载：加载中显示 spinner -->
			<div v-if="detailLoading" class="flex justify-center py-12">
				<div class="spinner h-5 w-5 text-primary-500"></div>
			</div>
			<div v-else-if="detailLog" class="space-y-5">
				<!-- 基本信息 -->
				<div>
					<h4 class="text-sm font-semibold text-ink-2 mb-3 flex items-center gap-2">
						<Icon name="document" size="sm" class="text-primary-500" />
						{{ $t('service.common.basicInfo') }}
					</h4>
					<div class="grid grid-cols-2 gap-x-6 gap-y-2.5 text-sm">
						<div class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.requestId') }}</span>
							<span class="font-mono text-xs flex items-center gap-1">
								{{ detailLog.request_id }}
								<button class="text-ink-3 hover:text-primary-500" :aria-label="$t('service.usage.copyRequestIdAria')" @click.stop="copyText(detailLog.request_id)">
									<Icon name="copy" size="xs" />
								</button>
								<button class="text-xs text-primary-500 hover:text-primary-700 ml-1" @click.stop="viewAuditLog(detailLog.request_id, detailLog.task_id || undefined)">
									{{ $t('service.usage.viewAuditLog') }}
								</button>
							</span>
						</div>
						<div v-if="detailLog.task_id" class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.relatedTask') }}</span>
							<span class="font-mono text-xs flex items-center gap-1">
								{{ detailLog.task_id }}
								<button class="text-xs text-primary-500 hover:text-primary-700 ml-1" @click.stop="$router.push({ path: '/tenant/task-logs', query: { public_task_id: detailLog.task_id } })">{{ $t('service.usage.viewTask') }}</button>
							</span>
						</div>
						<div class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.requestTypeLabel') }}</span>
							<span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="requestTypeBadge[detailLog.request_type] || 'bg-surface-3 text-ink'">
								{{ requestTypeLabel[detailLog.request_type] || '-' }}
							</span>
						</div>
						<div class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.billingModeLabel') }}</span>
							<span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="billingModeBadge[detailLog.billing_mode] || 'bg-surface-3 text-ink'">
								{{ billingModeLabel[detailLog.billing_mode] || '-' }}
							</span>
						</div>
						<div v-if="detailLog.reasoning_effort" class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.reasoningEffort') }}</span>
							<span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="reasoningEffortBadge[detailLog.reasoning_effort] || 'bg-emerald-100 text-emerald-700'">
								{{ detailLog.reasoning_effort }}
							</span>
						</div>
						<div class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.common.colStatus') }}</span>
							<span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="statusBadgeClass[detailLog.status] || 'bg-surface-3 text-ink'">
								{{ statusLabel[detailLog.status] || detailLog.status }}
							</span>
						</div>
						<div v-if="detailLog.retry_index > 0" class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.retryCount') }}</span>
							<span class="inline-flex items-center rounded px-1.5 py-0.5 text-[10px] font-medium leading-tight bg-amber-100 text-amber-600">{{ detailLog.retry_index }}</span>
						</div>
						<div class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.common.member') }}</span>
							<span class="text-ink-2">{{ detailLog.username || '-' }}</span>
						</div>
						<div class="flex justify-between">
							<span class="text-ink-3">API Key</span>
							<span class="text-ink-2">{{ detailLog.api_key_name || '-' }}</span>
						</div>
						<div v-if="detailLog.project_name" class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.project') }}</span>
							<span class="inline-flex items-center rounded-full bg-primary-50 px-2.5 py-0.5 text-xs font-medium text-primary-700">{{ detailLog.project_name }}</span>
						</div>
						<div class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.common.colTime') }}</span>
							<span>{{ formatTime(detailLog.created_at) }}</span>
						</div>
						<div class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.firstTokenAndTotal') }}</span>
							<span>{{ formatMs(detailLog.first_token_ms) }} / {{ formatMs(detailLog.latency_ms) }}</span>
						</div>
						<div v-if="detailLog.stream_end_reason" class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.streamEndReason') }}</span>
							<span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="streamEndReasonClass[detailLog.stream_end_reason] || 'bg-surface-3 text-ink-2'">
								{{ streamEndReasonLabel[detailLog.stream_end_reason] || detailLog.stream_end_reason }}
							</span>
						</div>
					</div>
				</div>

				<!-- 请求规格 -->
				<div v-if="requestMetaEntries(detailLog.request_meta).length">
					<h4 class="text-sm font-semibold text-ink-2 mb-3 flex items-center gap-2">
						<Icon name="document" size="sm" class="text-primary-500" />
						{{ $t('service.common.requestSpec') }}
					</h4>
					<div class="grid grid-cols-2 gap-x-6 gap-y-2.5 text-sm">
						<div v-for="entry in requestMetaEntries(detailLog.request_meta)" :key="entry.label" class="flex justify-between">
							<span class="text-ink-3">{{ entry.label }}</span>
							<span class="font-mono text-xs text-ink-2">{{ entry.value }}</span>
						</div>
					</div>
				</div>

				<!-- 技术详情（默认折叠）：排查问题时展开查看 -->
				<details class="group rounded-lg border border-line px-4 py-2.5">
					<summary class="cursor-pointer list-none text-sm font-semibold text-ink-3 select-none flex items-center gap-2 hover:text-ink-2">
						<Icon name="chevronRight" size="xs" class="text-ink-3 transition-transform group-open:rotate-90" />
						{{ $t('service.usage.techDetails') }}
					</summary>
					<div class="mt-3 grid grid-cols-2 gap-x-6 gap-y-2.5 text-sm">
						<div class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.relayMode') }}</span>
							<span class="font-mono text-xs">{{ detailLog.relay_mode || '-' }}</span>
						</div>
						<div v-if="detailLog.inbound_endpoint" class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.usage.inboundEndpoint') }}</span>
							<span class="font-mono text-xs">{{ detailLog.inbound_endpoint }}</span>
						</div>
						<div v-if="detailLog.client_ip" class="flex justify-between">
							<span class="text-ink-3">{{ $t('service.common.clientIp') }}</span>
							<span class="font-mono text-xs">{{ detailLog.client_ip }}</span>
						</div>
						<div v-if="detailLog.user_agent" class="col-span-2 flex justify-between">
							<span class="text-ink-3 shrink-0">User-Agent</span>
							<span class="text-xs text-ink-2 truncate ml-4 max-w-[360px]" :title="detailLog.user_agent">{{ detailLog.user_agent }}</span>
						</div>
						<div v-if="detailLog.service_tier" class="flex justify-between">
							<span class="text-ink-3">Service Tier</span>
							<span class="font-medium text-cyan-600">{{ detailLog.service_tier }}</span>
						</div>
					</div>
				</details>

				<!-- Token 使用量 -->
				<div>
					<h4 class="text-sm font-semibold text-ink-2 mb-3 flex items-center gap-2">
						<Icon name="chart" size="sm" class="text-primary-500" />
						{{ $t('service.usage.tokenUsage') }}
					</h4>
					<div class="grid grid-cols-2 gap-2 text-sm">
						<div class="flex items-center justify-between rounded-lg bg-emerald-50 px-3 py-1.5">
							<span class="text-emerald-700">{{ $t('service.common.input') }}</span>
							<span class="font-semibold text-emerald-800 tabular-nums">{{ (detailLog.input_tokens || 0).toLocaleString() }}</span>
						</div>
						<div class="flex items-center justify-between rounded-lg bg-violet-50 px-3 py-1.5">
							<span class="text-violet-700">{{ $t('service.common.output') }}</span>
							<span class="font-semibold text-violet-800 tabular-nums">{{ (detailLog.output_tokens || 0).toLocaleString() }}</span>
						</div>
						<div class="flex items-center justify-between rounded-lg bg-sky-50 px-3 py-1.5">
							<span class="text-sky-700">{{ $t('service.common.cacheRead') }}</span>
							<span class="font-semibold text-sky-800 tabular-nums">{{ (detailLog.cache_read_tokens || 0).toLocaleString() }}</span>
						</div>
						<div class="flex items-center justify-between rounded-lg bg-amber-50 px-3 py-1.5">
							<span class="text-amber-700">{{ $t('service.common.cacheCreation') }}</span>
							<span class="font-semibold text-amber-800 tabular-nums">{{ (detailLog.cache_creation_tokens || 0).toLocaleString() }}</span>
						</div>
						<div class="flex items-center justify-between rounded-lg bg-orange-50 px-3 py-1.5">
							<span class="text-orange-700">{{ $t('service.usage.cacheCreation5m') }}</span>
							<span class="font-semibold text-orange-800 tabular-nums">{{ (detailLog.cache_creation_5m_tokens || 0).toLocaleString() }}</span>
						</div>
						<div class="flex items-center justify-between rounded-lg bg-pink-50 px-3 py-1.5">
							<span class="text-pink-700">{{ $t('service.usage.cacheCreation1h') }}</span>
							<span class="font-semibold text-pink-800 tabular-nums">{{ (detailLog.cache_creation_1h_tokens || 0).toLocaleString() }}</span>
						</div>
						<div v-if="detailLog.reasoning_tokens > 0" class="flex items-center justify-between rounded-lg bg-violet-50 px-3 py-1.5">
							<span class="text-violet-700">{{ $t('service.usage.reasoning') }}</span>
							<span class="font-semibold text-violet-800 tabular-nums">{{ (detailLog.reasoning_tokens || 0).toLocaleString() }}</span>
						</div>
						<div v-if="detailLog.audio_input_tokens > 0" class="flex items-center justify-between rounded-lg bg-blue-50 px-3 py-1.5">
							<span class="text-blue-700">{{ $t('service.usage.audioInput') }}</span>
							<span class="font-semibold text-blue-800 tabular-nums">{{ (detailLog.audio_input_tokens || 0).toLocaleString() }}</span>
						</div>
						<div v-if="detailLog.audio_output_tokens > 0" class="flex items-center justify-between rounded-lg bg-blue-50 px-3 py-1.5">
							<span class="text-blue-700">{{ $t('service.usage.audioOutput') }}</span>
							<span class="font-semibold text-blue-800 tabular-nums">{{ (detailLog.audio_output_tokens || 0).toLocaleString() }}</span>
						</div>
						<div v-if="detailLog.image_output_tokens > 0" class="flex items-center justify-between rounded-lg bg-red-50 px-3 py-1.5">
							<span class="text-red-700">{{ $t('service.usage.imageOutput') }}</span>
							<span class="font-semibold text-red-800 tabular-nums">{{ (detailLog.image_output_tokens || 0).toLocaleString() }}</span>
						</div>
						<div v-if="detailLog.image_count > 0" class="flex items-center justify-between rounded-lg bg-surface-2 px-3 py-1.5">
							<span class="text-ink-2">{{ $t('service.usage.generatedImages') }}</span>
							<span class="font-semibold text-ink">{{ $t('service.usage.generatedImagesCount', { n: detailLog.image_count }) }}<span v-if="detailLog.image_size" class="text-xs text-ink-3 ml-1">{{ detailLog.image_size }}</span></span>
						</div>
					</div>
				</div>

				<!-- 费用明细 -->
				<div>
					<h4 class="text-sm font-semibold text-ink-2 mb-3 flex items-center gap-2">
						<Icon name="creditCard" size="sm" class="text-primary-500" />
						{{ $t('service.usage.costDetailTitle') }}
					</h4>
					<div class="space-y-2 text-sm">
						<div class="flex items-center justify-between">
							<span class="text-ink-3">{{ $t('service.usage.inputCost') }}</span>
							<span>{{ formatCost(detailLog.input_cost || 0) }}</span>
						</div>
						<div class="flex items-center justify-between">
							<span class="text-ink-3">{{ $t('service.usage.outputCost') }}</span>
							<span>{{ formatCost(detailLog.output_cost || 0) }}</span>
						</div>
						<div v-if="detailLog.cache_creation_cost > 0" class="flex items-center justify-between">
							<span class="text-ink-3">{{ $t('service.usage.cacheCreationCost') }}</span>
							<span>{{ formatCost(detailLog.cache_creation_cost) }}</span>
						</div>
						<div v-if="detailLog.cache_read_cost > 0" class="flex items-center justify-between">
							<span class="text-ink-3">{{ $t('service.usage.cacheReadCost') }}</span>
							<span>{{ formatCost(detailLog.cache_read_cost) }}</span>
						</div>
						<!-- 工具调用附加费（联网搜索/云端工具按次计费，已含在实际费用中）：小字展示各工具调用次数 -->
						<div v-if="detailLog.tool_surcharge_cost > 0" class="flex items-center justify-between">
							<span class="text-ink-3">{{ $t('service.usage.toolSurcharge') }}</span>
							<span>
								{{ formatCost(detailLog.tool_surcharge_cost) }}
								<span v-if="toolUsageText(detailLog.tool_usage)" class="text-xs text-ink-3 ml-1">{{ toolUsageText(detailLog.tool_usage) }}</span>
							</span>
						</div>
						<div class="flex items-center justify-between border-t border-line pt-2 font-semibold">
							<span class="text-ink-2">{{ $t('service.common.actualCost') }}</span>
							<span class="text-emerald-600">{{ formatCost(detailLog.actual_cost || 0) }}</span>
						</div>
						<div class="flex items-center justify-between">
							<span class="text-ink-3">{{ $t('service.usage.pricingSource') }}</span>
							<span>{{ billingSourceLabel[detailLog.billing_source] || detailLog.billing_source || '-' }}</span>
						</div>
					</div>
				</div>

				<!-- 计费过程：billing_summary 文本摘要（默认折叠，点击展开） -->
				<details v-if="detailLog.billing_summary" class="group rounded-lg border border-line px-4 py-2.5">
					<summary class="cursor-pointer list-none text-sm font-semibold text-ink-3 select-none flex items-center gap-2 hover:text-ink-2">
						<Icon name="chevronRight" size="xs" class="text-ink-3 transition-transform group-open:rotate-90" />
						{{ $t('service.usage.billingProcess') }}
					</summary>
					<pre class="mt-3 whitespace-pre-wrap rounded-lg bg-gray-900 px-4 py-3 text-xs leading-relaxed text-gray-100">{{ detailLog.billing_summary }}</pre>
				</details>

				<!-- 错误信息 -->
				<div v-if="detailLog.error_message">
					<h4 class="text-sm font-semibold text-red-600 mb-3 flex items-center gap-2">
						<Icon name="xCircle" size="sm" />
						{{ $t('service.usage.errorMessage') }}
					</h4>
					<div class="rounded-lg bg-red-50 border border-red-100 px-4 py-3 text-sm text-red-700 font-mono text-xs break-all">
						{{ detailLog.error_message }}
					</div>
				</div>
			</div>
		</BaseModal>
	</div>
</template>

