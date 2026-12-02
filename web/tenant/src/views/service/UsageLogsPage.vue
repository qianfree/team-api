<script setup lang="ts">
import { ref, onMounted, computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NButton, NInput, NSelect, NDropdown } from 'naive-ui'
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

// 导出格式下拉选项（NDropdown 默认 teleport 到 body，避免被 .card 的 backdrop-filter
// stacking context 困住而被下方表格面板遮挡）
const exportDropdownOptions = [
	{ label: '导出 CSV', key: 'csv' },
	{ label: '导出 Excel', key: 'xlsx' },
]

function handleExport(format: string | number) {
	exportFile(format as 'csv' | 'xlsx')
}

const { exporting, exportFile } = useExport({
	url: '/tenant/usage-logs/export',
	getFilters: () => {
		const params: any = {
			username: filters.value.username,
			model: filters.value.model,
			status: filters.value.status,
			request_type: filters.value.requestType,
		}
		if (filters.value.start_date) {
			params.start_date = filters.value.start_date
		}
		if (filters.value.end_date) {
			params.end_date = filters.value.end_date
		}
		return params
	},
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
	cancelled: 'bg-gray-100 text-gray-800',
}

const statusLabel: Record<string, string> = {
	success: '成功',
	error: '失败',
	interrupted: '中断',
	timeout: '超时',
	cancelled: '已取消',
}

const requestTypeBadge: Record<number, string> = {
	1: 'bg-gray-100 text-gray-800',
	2: 'bg-blue-100 text-blue-800',
	3: 'bg-orange-100 text-orange-800',
		4: 'bg-violet-100 text-violet-800',
}

const requestTypeLabel: Record<number, string> = {
	1: '同步',
	2: '流式',
	3: '异步',
		4: 'WebSocket',
}

const billingModeBadge: Record<string, string> = {
	token: 'bg-gray-100 text-gray-800',
	per_request: 'bg-blue-100 text-blue-800',
	tiered: 'bg-indigo-100 text-indigo-800',
	per_second: 'bg-emerald-100 text-emerald-800',
	special: 'bg-amber-100 text-amber-800',
}

const billingModeLabel: Record<string, string> = {
	token: '按量',
	per_request: '按次',
	tiered: '阶梯',
	per_second: '按秒',
	special: '特殊计费',
}

const billingSourceLabel: Record<string, string> = {
	base: '基础定价',
	tenant_custom: '租户独立价',
	tenant: '租户定价',
	custom: '自定义',
	plan: '套餐价',
	// 历史值：2026-10 前失败/超时任务行曾写 "task"，现统一为定价来源语义；保留翻译供存量行展示，勿删
	task: '异步任务',
}

// 流结束原因：client_gone（流中途断开，客户端已收到部分输出）与 client_gone_no_response
//（首字节前断开，客户端未收到任何输出——多为客户端后台任务超时或用户提前取消）是两种
// 不同形态，前者红色值得关注，后者灰色属客户端自身行为
const streamEndReasonLabel: Record<string, string> = {
	done: '正常结束',
	client_gone: '客户端断开·流中途',
	client_gone_no_response: '客户端断开·未输出',
	timeout: '上游超时中断',
	upstream_truncated: '上游截断',
	handler_stop: '传输中止',
	scanner_err: '流解析错误',
	ping_fail: '保活失败',
	eof: '异常结束',
	panic: '处理异常',
	error: '错误',
}

const streamEndReasonClass: Record<string, string> = {
	done: 'bg-emerald-100 text-emerald-800',
	client_gone: 'bg-red-100 text-red-700',
	client_gone_no_response: 'bg-gray-100 text-gray-600',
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
		title: '时间',
		key: 'created_at',
		width: 170,
		render: (row) =>
			h('span', { class: 'text-sm text-gray-600 whitespace-nowrap' }, formatTime(row.created_at)),
	},
	{
		title: '用户/项目',
		key: 'user',
		width: 160,
		render: (row) =>
			row.project_name
				? h('span', { class: 'text-sm text-primary-600 font-medium' }, row.project_name)
				: h('span', { class: 'text-sm text-gray-700' }, row.username || '-'),
	},
	{
		title: 'API Key',
		key: 'api_key',
		width: 160,
		render: (row) => h('span', { class: 'text-sm text-gray-700' }, row.api_key_name || row.api_key_id || '-'),
	},
	{
		title: '模型',
		key: 'model',
		width: 170,
		render: (row) => h('span', { class: 'font-medium text-gray-900 break-all' }, row.model_name),
	},
	{
		title: '类型',
		key: 'type',
		width: 120,
		render: (row) => {
			const children: any[] = [
				h(
					'span',
					{
						class: [
							'inline-flex items-center rounded px-2 py-0.5 text-xs font-medium',
							requestTypeBadge[row.request_type] || 'bg-gray-100 text-gray-800',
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
								billingModeBadge[row.billing_mode] || 'bg-gray-100 text-gray-800',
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
		title: 'Token',
		key: 'token',
		width: 200,
		render: (row) =>
			h('div', { class: 'flex items-center gap-1.5' }, [
				// 两行网格排列（与管理后台用量日志页一致）：上行输入/输出，下行缓存读取/创建
				h('div', { class: 'grid flex-1 grid-cols-2 gap-x-3' }, [
					h('div', { class: 'inline-flex min-w-0 items-center gap-1' }, [
						h(Icon, { name: 'arrowUp', size: 'sm', class: 'h-3.5 w-3.5 shrink-0 text-violet-500' }),
						h('span', { class: 'min-w-0 truncate font-medium text-gray-900' }, (row.input_tokens || 0).toLocaleString()),
					]),
					h('div', { class: 'inline-flex min-w-0 items-center gap-1' }, [
						h(Icon, { name: 'arrowDown', size: 'sm', class: 'h-3.5 w-3.5 shrink-0 text-emerald-500' }),
						h('span', { class: 'min-w-0 truncate font-medium text-gray-900' }, (row.output_tokens || 0).toLocaleString()),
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
							{ class: 'flex h-4 w-4 cursor-help items-center justify-center rounded-full bg-gray-100 transition-colors group-hover:bg-blue-100' },
							[h(Icon, { name: 'infoCircle', size: 'xs', class: 'text-gray-400 group-hover:text-blue-500' })]
						),
					]
				),
			]),
	},
	{
		title: '费用',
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
							{ class: 'flex h-4 w-4 cursor-help items-center justify-center rounded-full bg-gray-100 transition-colors group-hover:bg-blue-100' },
							[h(Icon, { name: 'infoCircle', size: 'xs', class: 'text-gray-400 group-hover:text-blue-500' })]
						),
					]
				),
			]),
	},
	{
		title: '用时',
		key: 'latency',
		width: 110,
		render: (row) => {
			const children: any[] = [h('div', { class: 'text-sm text-gray-600' }, formatMs(row.latency_ms))]
			if (row.first_token_ms > 0) {
				children.push(h('div', { class: 'text-xs text-gray-400' }, 'TTFT ' + formatMs(row.first_token_ms)))
			}
			return h('div', { class: 'leading-tight' }, children)
		},
	},
	{
		title: '状态',
		key: 'status',
		width: 100,
		render: (row) => {
			const children: any[] = [
				h(
					'span',
					{
						class: [
							'inline-flex items-center rounded px-2 py-0.5 text-xs font-medium',
							statusBadgeClass[row.status] || 'bg-gray-100 text-gray-800',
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
							title: '重试 ' + row.retry_index + ' 次',
						},
						'R' + row.retry_index
					)
				)
			}
			return h('div', { class: 'flex items-center gap-1' }, children)
		},
	},
	{
		title: '操作',
		key: 'actions',
		width: 80,
		fixed: 'right',
		align: 'right',
		render: (row) =>
			h(NButton, { text: true, type: 'primary', size: 'small', onClick: () => openDetail(row) }, { default: () => '详情' }),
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
						<label class="text-sm text-gray-500 whitespace-nowrap">用户名</label>
						<n-input v-model:value="filters.username" placeholder="搜索用户" style="width:120px" @keydown.enter="applyFilters" />
					</div>
					<div class="flex items-center gap-2">
						<label class="text-sm text-gray-500 whitespace-nowrap">模型名称</label>
						<n-input v-model:value="filters.model" placeholder="例如：gpt-4o" style="width:160px" @keydown.enter="applyFilters" />
					</div>
					<div class="flex items-center gap-2">
						<label class="text-sm text-gray-500 whitespace-nowrap">状态</label>
						<n-select
							v-model:value="filters.status"
							:options="[
								{ value: '', label: '全部' },
								{ value: 'success', label: '成功' },
								{ value: 'error', label: '失败' },
								{ value: 'interrupted', label: '中断' },
								{ value: 'timeout', label: '超时' },
							]"
							style="width:100px"
						/>
					</div>
					<div class="flex items-center gap-2">
						<label class="text-sm text-gray-500 whitespace-nowrap">请求类型</label>
						<n-select
							v-model:value="filters.requestType"
							:options="[
								{ value: '', label: '全部' },
								{ value: '1', label: '同步' },
								{ value: '2', label: '流式' },
								{ value: '3', label: '异步' },
							]"
							style="width:100px"
						/>
					</div>
					<div class="ml-auto flex items-center gap-2">
						<button type="submit" class="btn btn-primary btn-sm">
							<Icon name="search" size="sm" />
							搜索
						</button>
						<button type="button" class="btn btn-secondary btn-sm" @click="resetFilters">重置</button>
						<span class="mx-1 h-6 w-px bg-gray-200" aria-hidden="true"></span>
						<n-dropdown trigger="click" :options="exportDropdownOptions" @select="handleExport">
							<button type="button" class="btn btn-secondary btn-sm" :disabled="exporting || loading">
								<Icon v-if="exporting" name="refresh" size="sm" class="animate-spin" />
								<Icon v-else name="download" size="sm" />
								导出
								<Icon name="chevronDown" size="xs" />
							</button>
						</n-dropdown>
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
						<p class="empty-state-title">暂无用量日志</p>
						<p class="empty-state-description">日志将在 API 调用后展示</p>
					</div>
				</template>
			</ResponsiveDataTable>

			<!-- 底部栏：左统计汇总、右分页（PC 同一行，窄屏自动换行；与列表共用筛选口径） -->
			<div class="flex flex-shrink-0 flex-wrap items-center justify-between gap-x-4 gap-y-1.5 border-t border-gray-100 px-4 py-1.5">
				<div v-if="summary" class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-gray-500">
					<span>总费用：<span class="font-semibold tabular-nums text-primary-600">{{ formatCost(summary.total_cost) }}</span></span>
					<span class="hidden h-3 w-px bg-gray-200 sm:block" />
					<span>总输出 Token：<span class="font-semibold tabular-nums text-emerald-600">{{ (summary.total_output_tokens || 0).toLocaleString() }}</span></span>
					<span class="hidden h-3 w-px bg-gray-200 sm:block" />
					<span>缓存读取占比：<span class="font-semibold tabular-nums text-amber-600">{{ (summary.cache_read_ratio || 0).toFixed(2) }}%</span></span>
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
							<div class="text-xs font-semibold text-gray-300 mb-1">Token 详情</div>
							<div class="flex items-center justify-between gap-4">
								<span class="text-gray-400">输入 Token</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.input_tokens || 0).toLocaleString() }}</span>
							</div>
							<div class="flex items-center justify-between gap-4">
								<span class="text-gray-400">输出 Token</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.output_tokens || 0).toLocaleString() }}</span>
							</div>
							<div  class="flex items-center justify-between gap-4">
								<span class="text-gray-400">缓存创建</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.cache_creation_tokens || 0).toLocaleString() }}</span>
							</div>
							<div  class="flex items-center justify-between gap-4">
								<span class="text-gray-400">缓存读取</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.cache_read_tokens || 0).toLocaleString() }}</span>
							</div>
							<div  class="flex items-center justify-between gap-4">
								<span class="text-gray-400">缓存创建(标准TTL)</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.cache_creation_5m_tokens || 0).toLocaleString() }}</span>
							</div>
							<div  class="flex items-center justify-between gap-4">
								<span class="text-gray-400">缓存创建(长时TTL)</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.cache_creation_1h_tokens || 0).toLocaleString() }}</span>
							</div>
							<div v-if="tokenTooltipData.reasoning_tokens > 0" class="flex items-center justify-between gap-4">
								<span class="text-gray-400">推理 Token</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.reasoning_tokens || 0).toLocaleString() }}</span>
							</div>
							<div v-if="tokenTooltipData.audio_input_tokens > 0" class="flex items-center justify-between gap-4">
								<span class="text-gray-400">音频输入</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.audio_input_tokens || 0).toLocaleString() }}</span>
							</div>
							<div v-if="tokenTooltipData.audio_output_tokens > 0" class="flex items-center justify-between gap-4">
								<span class="text-gray-400">音频输出</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.audio_output_tokens || 0).toLocaleString() }}</span>
							</div>
							<div v-if="tokenTooltipData.image_output_tokens > 0" class="flex items-center justify-between gap-4">
								<span class="text-gray-400">图像输出</span>
								<span class="font-medium text-white">{{ (tokenTooltipData.image_output_tokens || 0).toLocaleString() }}</span>
							</div>
						</div>
						<div class="flex items-center justify-between gap-6 border-t border-gray-700 pt-1.5">
							<span class="text-gray-400">合计</span>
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
							<div class="text-xs font-semibold text-gray-300 mb-1">费用明细</div>
							<div class="flex items-center justify-between gap-4">
								<span class="text-gray-400">输入费用</span>
								<span class="font-medium text-white">{{ formatCost(costTooltipData.input_cost || 0) }}</span>
							</div>
							<div class="flex items-center justify-between gap-4">
								<span class="text-gray-400">输出费用</span>
								<span class="font-medium text-white">{{ formatCost(costTooltipData.output_cost || 0) }}</span>
							</div>
							<div v-if="costTooltipData.cache_creation_cost > 0" class="flex items-center justify-between gap-4">
								<span class="text-gray-400">缓存创建费用</span>
								<span class="font-medium text-white">{{ formatCost(costTooltipData.cache_creation_cost) }}</span>
							</div>
							<div v-if="costTooltipData.cache_read_cost > 0" class="flex items-center justify-between gap-4">
								<span class="text-gray-400">缓存读取费用</span>
								<span class="font-medium text-white">{{ formatCost(costTooltipData.cache_read_cost) }}</span>
							</div>
						</div>
						<div v-if="costTooltipData.rate_multiplier && costTooltipData.rate_multiplier !== 1" class="flex items-center justify-between gap-6">
							<span class="text-gray-400">费率倍率</span>
							<span class="font-semibold text-blue-400">{{ Number(costTooltipData.rate_multiplier).toFixed(4) }}x</span>
						</div>
						<div class="flex items-center justify-between gap-6">
							<span class="text-gray-400">基础费用</span>
							<span class="font-medium text-white">{{ formatCost(costTooltipData.total_cost || 0) }}</span>
						</div>
						<div class="flex items-center justify-between gap-6">
							<span class="text-gray-400">实际费用</span>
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
			title="用量详情"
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
					<h4 class="text-sm font-semibold text-gray-700 mb-3 flex items-center gap-2">
						<Icon name="document" size="sm" class="text-primary-500" />
						基本信息
					</h4>
					<div class="grid grid-cols-2 gap-x-6 gap-y-2.5 text-sm">
						<div class="flex justify-between">
							<span class="text-gray-500">请求 ID</span>
							<span class="font-mono text-xs flex items-center gap-1">
								{{ detailLog.request_id }}
								<button class="text-gray-400 hover:text-primary-500" aria-label="复制请求 ID" @click.stop="copyText(detailLog.request_id)">
									<Icon name="copy" size="xs" />
								</button>
								<button class="text-xs text-primary-500 hover:text-primary-700 ml-1" @click.stop="viewAuditLog(detailLog.request_id, detailLog.task_id || undefined)">
									查看审计日志
								</button>
							</span>
						</div>
						<div v-if="detailLog.task_id" class="flex justify-between">
							<span class="text-gray-500">关联任务</span>
							<span class="font-mono text-xs flex items-center gap-1">
								{{ detailLog.task_id }}
								<button class="text-xs text-primary-500 hover:text-primary-700 ml-1" @click.stop="$router.push({ path: '/tenant/task-logs', query: { public_task_id: detailLog.task_id } })">查看任务</button>
							</span>
						</div>
						<div class="flex justify-between">
							<span class="text-gray-500">请求类型</span>
							<span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="requestTypeBadge[detailLog.request_type] || 'bg-gray-100 text-gray-800'">
								{{ requestTypeLabel[detailLog.request_type] || '-' }}
							</span>
						</div>
						<div class="flex justify-between">
							<span class="text-gray-500">计费模式</span>
							<span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="billingModeBadge[detailLog.billing_mode] || 'bg-gray-100 text-gray-800'">
								{{ billingModeLabel[detailLog.billing_mode] || '-' }}
							</span>
						</div>
						<div class="flex justify-between">
							<span class="text-gray-500">状态</span>
							<span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="statusBadgeClass[detailLog.status] || 'bg-gray-100 text-gray-800'">
								{{ statusLabel[detailLog.status] || detailLog.status }}
							</span>
						</div>
						<div v-if="detailLog.retry_index > 0" class="flex justify-between">
							<span class="text-gray-500">重试次数</span>
							<span class="inline-flex items-center rounded px-1.5 py-0.5 text-[10px] font-medium leading-tight bg-amber-100 text-amber-600">{{ detailLog.retry_index }}</span>
						</div>
						<div class="flex justify-between">
							<span class="text-gray-500">成员</span>
							<span class="text-gray-700">{{ detailLog.username || '-' }}</span>
						</div>
						<div class="flex justify-between">
							<span class="text-gray-500">API Key</span>
							<span class="text-gray-700">{{ detailLog.api_key_name || '-' }}</span>
						</div>
						<div v-if="detailLog.project_name" class="flex justify-between">
							<span class="text-gray-500">项目</span>
							<span class="inline-flex items-center rounded-full bg-primary-50 px-2.5 py-0.5 text-xs font-medium text-primary-700">{{ detailLog.project_name }}</span>
						</div>
						<div class="flex justify-between">
							<span class="text-gray-500">时间</span>
							<span>{{ formatTime(detailLog.created_at) }}</span>
						</div>
						<div class="flex justify-between">
							<span class="text-gray-500">首Token/总用时</span>
							<span>{{ formatMs(detailLog.first_token_ms) }} / {{ formatMs(detailLog.latency_ms) }}</span>
						</div>
						<div v-if="detailLog.stream_end_reason" class="flex justify-between">
							<span class="text-gray-500">流结束原因</span>
							<span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="streamEndReasonClass[detailLog.stream_end_reason] || 'bg-gray-100 text-gray-600'">
								{{ streamEndReasonLabel[detailLog.stream_end_reason] || detailLog.stream_end_reason }}
							</span>
						</div>
					</div>
				</div>

				<!-- 技术详情（默认折叠）：排查问题时展开查看 -->
				<details class="group rounded-lg border border-gray-200 px-4 py-2.5">
					<summary class="cursor-pointer list-none text-sm font-semibold text-gray-500 select-none flex items-center gap-2 hover:text-gray-700">
						<Icon name="chevronRight" size="xs" class="text-gray-400 transition-transform group-open:rotate-90" />
						技术详情
					</summary>
					<div class="mt-3 grid grid-cols-2 gap-x-6 gap-y-2.5 text-sm">
						<div class="flex justify-between">
							<span class="text-gray-500">代理模式</span>
							<span class="font-mono text-xs">{{ detailLog.relay_mode || '-' }}</span>
						</div>
						<div v-if="detailLog.inbound_endpoint" class="flex justify-between">
							<span class="text-gray-500">请求端点</span>
							<span class="font-mono text-xs">{{ detailLog.inbound_endpoint }}</span>
						</div>
						<div v-if="detailLog.client_ip" class="flex justify-between">
							<span class="text-gray-500">客户端 IP</span>
							<span class="font-mono text-xs">{{ detailLog.client_ip }}</span>
						</div>
						<div v-if="detailLog.user_agent" class="col-span-2 flex justify-between">
							<span class="text-gray-500 shrink-0">User-Agent</span>
							<span class="text-xs text-gray-600 truncate ml-4 max-w-[360px]" :title="detailLog.user_agent">{{ detailLog.user_agent }}</span>
						</div>
						<div v-if="detailLog.service_tier" class="flex justify-between">
							<span class="text-gray-500">Service Tier</span>
							<span class="font-medium text-cyan-600">{{ detailLog.service_tier }}</span>
						</div>
						<div v-if="detailLog.reasoning_effort" class="flex justify-between">
							<span class="text-gray-500">Reasoning Effort</span>
							<span>{{ detailLog.reasoning_effort }}</span>
						</div>
					</div>
				</details>

				<!-- Token 使用量 -->
				<div>
					<h4 class="text-sm font-semibold text-gray-700 mb-3 flex items-center gap-2">
						<Icon name="chart" size="sm" class="text-primary-500" />
						Token 使用量
					</h4>
					<div class="grid grid-cols-2 gap-2 text-sm">
						<div class="flex items-center justify-between rounded-lg bg-emerald-50 px-3 py-1.5">
							<span class="text-emerald-700">输入</span>
							<span class="font-semibold text-emerald-800 tabular-nums">{{ (detailLog.input_tokens || 0).toLocaleString() }}</span>
						</div>
						<div class="flex items-center justify-between rounded-lg bg-violet-50 px-3 py-1.5">
							<span class="text-violet-700">输出</span>
							<span class="font-semibold text-violet-800 tabular-nums">{{ (detailLog.output_tokens || 0).toLocaleString() }}</span>
						</div>
						<div class="flex items-center justify-between rounded-lg bg-sky-50 px-3 py-1.5">
							<span class="text-sky-700">缓存读取</span>
							<span class="font-semibold text-sky-800 tabular-nums">{{ (detailLog.cache_read_tokens || 0).toLocaleString() }}</span>
						</div>
						<div class="flex items-center justify-between rounded-lg bg-amber-50 px-3 py-1.5">
							<span class="text-amber-700">缓存创建</span>
							<span class="font-semibold text-amber-800 tabular-nums">{{ (detailLog.cache_creation_tokens || 0).toLocaleString() }}</span>
						</div>
						<div class="flex items-center justify-between rounded-lg bg-orange-50 px-3 py-1.5">
							<span class="text-orange-700">缓存创建(标准TTL)</span>
							<span class="font-semibold text-orange-800 tabular-nums">{{ (detailLog.cache_creation_5m_tokens || 0).toLocaleString() }}</span>
						</div>
						<div class="flex items-center justify-between rounded-lg bg-pink-50 px-3 py-1.5">
							<span class="text-pink-700">缓存创建(长时TTL)</span>
							<span class="font-semibold text-pink-800 tabular-nums">{{ (detailLog.cache_creation_1h_tokens || 0).toLocaleString() }}</span>
						</div>
						<div v-if="detailLog.reasoning_tokens > 0" class="flex items-center justify-between rounded-lg bg-violet-50 px-3 py-1.5">
							<span class="text-violet-700">推理</span>
							<span class="font-semibold text-violet-800 tabular-nums">{{ (detailLog.reasoning_tokens || 0).toLocaleString() }}</span>
						</div>
						<div v-if="detailLog.audio_input_tokens > 0" class="flex items-center justify-between rounded-lg bg-blue-50 px-3 py-1.5">
							<span class="text-blue-700">音频输入</span>
							<span class="font-semibold text-blue-800 tabular-nums">{{ (detailLog.audio_input_tokens || 0).toLocaleString() }}</span>
						</div>
						<div v-if="detailLog.audio_output_tokens > 0" class="flex items-center justify-between rounded-lg bg-blue-50 px-3 py-1.5">
							<span class="text-blue-700">音频输出</span>
							<span class="font-semibold text-blue-800 tabular-nums">{{ (detailLog.audio_output_tokens || 0).toLocaleString() }}</span>
						</div>
						<div v-if="detailLog.image_output_tokens > 0" class="flex items-center justify-between rounded-lg bg-red-50 px-3 py-1.5">
							<span class="text-red-700">图像输出</span>
							<span class="font-semibold text-red-800 tabular-nums">{{ (detailLog.image_output_tokens || 0).toLocaleString() }}</span>
						</div>
						<div v-if="detailLog.image_count > 0" class="flex items-center justify-between rounded-lg bg-gray-50 px-3 py-1.5">
							<span class="text-gray-700">生成图片</span>
							<span class="font-semibold text-gray-800">{{ detailLog.image_count }} 张<span v-if="detailLog.image_size" class="text-xs text-gray-400 ml-1">{{ detailLog.image_size }}</span></span>
						</div>
					</div>
				</div>

				<!-- 费用明细 -->
				<div>
					<h4 class="text-sm font-semibold text-gray-700 mb-3 flex items-center gap-2">
						<Icon name="creditCard" size="sm" class="text-primary-500" />
						费用明细
					</h4>
					<div class="space-y-2 text-sm">
						<div class="flex items-center justify-between">
							<span class="text-gray-500">输入费用</span>
							<span>{{ formatCost(detailLog.input_cost || 0) }}</span>
						</div>
						<div class="flex items-center justify-between">
							<span class="text-gray-500">输出费用</span>
							<span>{{ formatCost(detailLog.output_cost || 0) }}</span>
						</div>
						<div v-if="detailLog.cache_creation_cost > 0" class="flex items-center justify-between">
							<span class="text-gray-500">缓存创建费用</span>
							<span>{{ formatCost(detailLog.cache_creation_cost) }}</span>
						</div>
						<div v-if="detailLog.cache_read_cost > 0" class="flex items-center justify-between">
							<span class="text-gray-500">缓存读取费用</span>
							<span>{{ formatCost(detailLog.cache_read_cost) }}</span>
						</div>
						<!-- 工具调用附加费（联网搜索/云端工具按次计费，已含在实际费用中）：小字展示各工具调用次数 -->
						<div v-if="detailLog.tool_surcharge_cost > 0" class="flex items-center justify-between">
							<span class="text-gray-500">工具附加费</span>
							<span>
								{{ formatCost(detailLog.tool_surcharge_cost) }}
								<span v-if="toolUsageText(detailLog.tool_usage)" class="text-xs text-gray-400 ml-1">{{ toolUsageText(detailLog.tool_usage) }}</span>
							</span>
						</div>
						<div class="flex items-center justify-between border-t border-gray-200 pt-2 font-semibold">
							<span class="text-gray-700">实际费用</span>
							<span class="text-emerald-600">{{ formatCost(detailLog.actual_cost || 0) }}</span>
						</div>
						<div class="flex items-center justify-between">
							<span class="text-gray-500">定价来源</span>
							<span>{{ billingSourceLabel[detailLog.billing_source] || detailLog.billing_source || '-' }}</span>
						</div>
					</div>
				</div>

				<!-- 计费过程：billing_summary 文本摘要（默认折叠，点击展开） -->
				<details v-if="detailLog.billing_summary" class="group rounded-lg border border-gray-200 px-4 py-2.5">
					<summary class="cursor-pointer list-none text-sm font-semibold text-gray-500 select-none flex items-center gap-2 hover:text-gray-700">
						<Icon name="chevronRight" size="xs" class="text-gray-400 transition-transform group-open:rotate-90" />
						计费过程
					</summary>
					<pre class="mt-3 whitespace-pre-wrap rounded-lg bg-gray-900 px-4 py-3 text-xs leading-relaxed text-gray-100">{{ detailLog.billing_summary }}</pre>
				</details>

				<!-- 错误信息 -->
				<div v-if="detailLog.error_message">
					<h4 class="text-sm font-semibold text-red-600 mb-3 flex items-center gap-2">
						<Icon name="xCircle" size="sm" />
						错误信息
					</h4>
					<div class="rounded-lg bg-red-50 border border-red-100 px-4 py-3 text-sm text-red-700 font-mono text-xs break-all">
						{{ detailLog.error_message }}
					</div>
				</div>
			</div>
		</BaseModal>
	</div>
</template>

