<script setup lang="ts">
import { ref, reactive, onMounted, computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NButton, NInput } from 'naive-ui'
import { useRoute } from 'vue-router'
import Icon from '@/components/common/Icon.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import request from '@/utils/request'
import { tableScrollX } from '@/utils/renderUtils'
import DateTimeRangePicker from '@/components/common/DateTimeRangePicker.vue'
import { renderRequestMetaCell, requestMetaEntries, type RequestMeta } from '@/utils/requestMeta'
import { tr } from '@/i18n'

// 日期辅助（native，避免引入 dayjs 依赖）
function pad2(n: number): string {
	return String(n).padStart(2, '0')
}
// 默认查询当天：开始 = 当天 0 点，结束 = 当天 23:59:59
function todayStart(): string {
	const d = new Date()
	return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} 00:00:00`
}
function todayEnd(): string {
	const d = new Date()
	return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} 23:59:59`
}

// 时间列统一显示为 `YYYY-MM-DD HH:mm:ss`（用 - 连接，不再用 toLocaleString 的斜杠/逗号格式）。
// 后端存的是 Asia/Shanghai 墙钟时间，序列化后为 "YYYY-MM-DD HH:mm:ss" 或 "YYYY-MM-DDTHH:mm:ss"，
// 这类不带时区标记的字符串直接截取前 19 位替换分隔符，避免 new Date() 解析后按浏览器时区二次换算；
// 若字符串带 Z / ±HH:MM 时区标记，则仍按本地时区换算显示。
const TZ_SUFFIX = /(Z|[+-]\d{2}:?\d{2})$/

function formatDateTime(s?: string | number | null): string {
	if (s == null || s === '') return '-'
	const raw = String(s)
	const m = raw.match(/^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2}):(\d{2})/)
	if (m && !TZ_SUFFIX.test(raw)) {
		if (m[1] === '0000') return '-'
		return `${m[1]}-${m[2]}-${m[3]} ${m[4]}:${m[5]}:${m[6]}`
	}
	// 兜底：带时区标记的字符串、秒/毫秒时间戳或其它可解析格式，统一解析后按本地时区格式化
	const n = Number(raw)
	const d = /^\d{10,13}$/.test(raw) ? new Date(raw.length <= 10 ? n * 1000 : n) : new Date(raw)
	if (isNaN(d.getTime())) return raw
	return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`
}

interface RequestLog {
	id: number
	request_id: string
	method: string
	path: string
	model_name?: string
	status_code: number
	client_ip: string
	user_agent: string
	latency_ms: number
	first_token_ms: number
	audit_level: string
	task_id?: string
	task_status?: string
	task_completed_at?: string
	username?: string
	project_name?: string
	created_at: string
	request_meta?: RequestMeta
}

const logs = ref<RequestLog[]>([])
const logsLoading = ref(false)
const logPage = ref(1)
const logPageSize = ref(20)
const logTotal = ref(0)

const logFilter = reactive({
	username: '',
	request_id: '',
	task_id: '',
	path: '',
	model: '',
	status_code: '',
	start_date: todayStart(),
	end_date: todayEnd(),
})

const showDetail = ref(false)
const detailLoading = ref(false)
const detailRecord = ref<any>(null)

// 审计级别枚举显示名：键保持原值，未知值回退原值
const auditLevelLabel: Record<string, string> = {
	full: tr('service.audit.levelFull'),
	full_text: tr('service.audit.levelFullText'),
	masked: tr('service.audit.levelMasked'),
	question_only: tr('service.audit.levelQuestionOnly'),
	meta_only: tr('service.audit.levelMetaOnly'),
	none: tr('service.audit.levelNone'),
}

// 异步任务状态枚举显示名：键保持原值，未知值回退原值
const taskStatusLabel: Record<string, string> = {
	SUBMITTED: tr('service.audit.taskSubmitted'),
	QUEUED: tr('service.audit.taskQueued'),
	IN_PROGRESS: tr('service.audit.taskInProgress'),
	SUCCESS: tr('service.audit.taskSuccess'),
	FAILURE: tr('service.audit.taskFailure'),
	TIMEOUT: tr('service.audit.taskTimeout'),
}

const taskStatusBadge: Record<string, string> = {
	SUBMITTED: 'bg-blue-100 text-blue-800',
	QUEUED: 'bg-cyan-100 text-cyan-800',
	IN_PROGRESS: 'bg-amber-100 text-amber-800',
	SUCCESS: 'bg-emerald-100 text-emerald-800',
	FAILURE: 'bg-red-100 text-red-800',
	TIMEOUT: 'bg-orange-100 text-orange-800',
}

function formatMs(ms: number): string {
	if (!ms && ms !== 0) return '-'
	if (ms < 1000) return `${ms}ms`
	return `${(ms / 1000).toFixed(2)}s`
}

function formatJson(str: string): string {
	if (!str) return ''
	try {
		return JSON.stringify(JSON.parse(str), null, 2)
	} catch {
		return str
	}
}

function parseUA(ua: string): string {
	if (!ua) return '-'
	let browser = ''
	let os = ''
	// Browser detection (order matters — Edg/OPR contain Chrome)
	if (ua.includes('OPR/') || ua.includes('Opera')) browser = 'Opera'
	else if (ua.includes('Edg/')) browser = 'Edge'
	else if (ua.includes('Firefox/')) browser = 'Firefox'
	else if (ua.includes('Chrome/')) browser = 'Chrome'
	else if (ua.includes('Safari/') && !ua.includes('Chrome')) browser = 'Safari'
	// Extract version
	const bv = ua.match(/(?:Chrome|Firefox|Edg|OPR|Safari)\/(\d+)/)
	if (bv) browser += ' ' + bv[1]
	// OS detection
	if (/iPhone|iPad/.test(ua)) { const m = ua.match(/(iPhone )?OS ([\d_]+)/); os = m ? 'iOS ' + m[2].replace(/_/g, '.') : 'iOS' }
	else if (ua.includes('Android')) { const m = ua.match(/Android ([\d.]+)/); os = m ? 'Android ' + m[1] : 'Android' }
	else if (ua.includes('Mac OS X')) { const m = ua.match(/Mac OS X ([\d_.]+)/); os = m ? 'macOS ' + m[1].replace(/_/g, '.') : 'macOS' }
	else if (ua.includes('Windows')) { const m = ua.match(/Windows NT ([\d.]+)/); os = m ? 'Win ' + ({ '10.0': '10/11', '6.3': '8.1', '6.2': '8', '6.1': '7' }[m[1]] || m[1]) : 'Windows' }
	else if (ua.includes('Linux')) os = 'Linux'
	if (!browser && !os) return ua.length > 30 ? ua.slice(0, 30) + '...' : ua
	if (browser && os) return browser + ' / ' + os
	return browser || os
}

function statusBadgeClass(code: number): string {
	if (code >= 200 && code < 300) return 'badge-success'
	if (code >= 400 && code < 500) return 'badge-warning'
	return 'badge-danger'
}

async function fetchRequestLogs() {
	logsLoading.value = true
	try {
		const params: Record<string, any> = {
			page: logPage.value,
			page_size: logPageSize.value,
		}
		if (logFilter.username) params.username = logFilter.username
		if (logFilter.request_id) params.request_id = logFilter.request_id
		if (logFilter.task_id) params.task_id = logFilter.task_id
		if (logFilter.path) params.path = logFilter.path
		if (logFilter.model) params.model = logFilter.model
		if (logFilter.status_code) params.status_code = parseInt(logFilter.status_code)
		if (logFilter.start_date) params.start_date = logFilter.start_date
		if (logFilter.end_date) params.end_date = logFilter.end_date

		const res: any = await request.get('/tenant/audit/request-logs', { params })
		const raw = res.data?.data
		logs.value = Array.isArray(raw?.list) ? raw.list : []
		logTotal.value = raw?.total || 0
	} catch {
		logs.value = []
		logTotal.value = 0
	} finally {
		logsLoading.value = false
	}
}

async function fetchDetail(id: number) {
	showDetail.value = true
	detailLoading.value = true
	detailRecord.value = null
	try {
		const res: any = await request.get(`/tenant/audit/request-logs/${id}`)
		detailRecord.value = res.data?.data || null
	} catch {
		detailRecord.value = null
	} finally {
		detailLoading.value = false
	}
}

function handleFilter() {
	logPage.value = 1
	fetchRequestLogs()
}

function handleReset() {
	logFilter.username = ''
	logFilter.request_id = ''
	logFilter.task_id = ''
	logFilter.path = ''
	logFilter.model = ''
	logFilter.status_code = ''
	logFilter.start_date = todayStart()
	logFilter.end_date = todayEnd()
	logPage.value = 1
	fetchRequestLogs()
}

// NDataTable 列定义
const columns = computed<DataTableColumns<RequestLog>>(() => [
	// 时间列置于首列，便于按时间快速浏览
	{
		title: tr('service.common.colTime'),
		key: 'created_at',
		width: 170,
		render: (row) => h('span', { class: 'text-xs text-ink-3 whitespace-nowrap' }, formatDateTime(row.created_at)),
	},
	// Request ID 不在表格展示（体积长、噪声大），需要时可通过「详情」弹窗或上方筛选框查看
	{
		title: tr('service.common.colUserProject'),
		key: 'user',
		width: 130,
		render: (row) =>
			row.project_name
				? h('span', { class: 'text-sm text-primary-600 font-medium' }, row.project_name)
				: h('span', { class: 'text-sm text-ink-2' }, row.username || '-'),
	},
	{
		title: tr('service.audit.colMethod'),
		key: 'method',
		width: 90,
		render: (row) => h('span', { class: 'badge badge-gray text-xs' }, row.method),
	},
	{
		title: tr('service.audit.colPath'),
		key: 'path',
		width: 240,
		render: (row) => h('span', { class: 'font-mono text-xs text-ink-2' }, row.path),
	},
	{
		title: tr('service.common.colModel'),
		key: 'model_name',
		width: 160,
		render: (row) =>
			row.model_name
				? h('span', { class: 'font-mono text-xs text-ink-2' }, row.model_name)
				: h('span', { class: 'text-xs text-ink-weak' }, '-'),
	},
	{
		title: tr('service.common.colSpec'),
		key: 'request_meta',
		width: 170,
		render: (row) => renderRequestMetaCell(row.request_meta),
	},
	{
		title: tr('service.audit.colStatusCode'),
		key: 'status_code',
		width: 110,
		render: (row) => h('span', { class: ['badge text-xs', statusBadgeClass(row.status_code)] }, String(row.status_code)),
	},
	{
		title: tr('service.audit.colIp'),
		key: 'client_ip',
		width: 150,
		render: (row) => h('span', { class: 'font-mono text-xs text-ink-2' }, row.client_ip || '-'),
	},
	{
		title: tr('service.audit.colClient'),
		key: 'user_agent',
		width: 220,
		render: (row) => h('span', { class: 'text-xs text-ink-3', title: row.user_agent }, parseUA(row.user_agent)),
	},
	{
		title: tr('service.audit.colLatency'),
		key: 'latency_ms',
		width: 110,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, formatMs(row.latency_ms)),
	},
	{
		title: tr('service.audit.colFirstToken'),
		key: 'first_token_ms',
		width: 120,
		render: (row) =>
			row.first_token_ms
				? h(
						'span',
						{
							class: [
								'text-xs',
								row.first_token_ms < 500
									? 'text-emerald-600'
									: row.first_token_ms < 1500
									? 'text-amber-600'
									: 'text-red-500',
							],
						},
						formatMs(row.first_token_ms)
				  )
				: h('span', { class: 'text-xs text-ink-weak' }, '-'),
	},
	{
		title: tr('service.audit.colAuditLevel'),
		key: 'audit_level',
		width: 110,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, auditLevelLabel[row.audit_level] || row.audit_level),
	},
	{
		title: tr('service.audit.colTask'),
		key: 'task_id',
		width: 150,
		render: (row) =>
			row.task_id
				? h(
						'span',
						{
							class: ['inline-flex items-center rounded px-2 py-0.5 text-xs font-medium', taskStatusBadge[row.task_status] || 'bg-surface-3 text-ink'],
						},
						taskStatusLabel[row.task_status] || row.task_status || '-'
				  )
				: h('span', { class: 'text-xs text-ink-weak' }, '-'),
	},
	{
		title: tr('service.common.colActions'),
		key: 'actions',
		width: 60,
		fixed: 'right',
		align: 'right',
		render: (row) =>
			h(
				NButton,
				{ text: true, type: 'primary', size: 'small', onClick: () => fetchDetail(row.id) },
				{ default: () => tr('service.common.detail') }
			),
	},
])

// pageSize 变化回第 1 页并刷新
function handlePageSizeChange() {
	logPage.value = 1
	fetchRequestLogs()
}

onMounted(() => {
	const route = useRoute()
	if (route.query.request_id) {
		logFilter.request_id = String(route.query.request_id)
	}
	if (route.query.task_id) {
		logFilter.task_id = String(route.query.task_id)
	}
	fetchRequestLogs()
})
</script>

<template>
	<div class="viewport-table-page space-y-6">
		<!-- Filter -->
		<div class="card">
			<div class="card-body !p-4">
				<form class="flex flex-wrap items-center gap-x-3 gap-y-3" @submit.prevent="handleFilter">
						<DateTimeRangePicker
							v-model:start="logFilter.start_date"
							v-model:end="logFilter.end_date"
							@change="handleFilter"
						/>
						<div class="flex items-center gap-2">
							<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('finance.tx.username') }}</label>
							<n-input v-model:value="logFilter.username" :placeholder="$t('finance.tx.searchUserPlaceholder')" style="width:120px" @keydown.enter="handleFilter" />
						</div>
						<div class="flex items-center gap-2">
							<label class="text-sm text-ink-3 whitespace-nowrap">Request ID</label>
							<n-input v-model:value="logFilter.request_id" :placeholder="$t('service.usage.requestId')" style="width:180px" @keydown.enter="handleFilter" />
						</div>
						<div class="flex items-center gap-2">
							<label class="text-sm text-ink-3 whitespace-nowrap">Task ID</label>
							<n-input v-model:value="logFilter.task_id" :placeholder="$t('service.tasks.taskId')" style="width:180px" @keydown.enter="handleFilter" />
						</div>
						<div class="flex items-center gap-2">
							<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('service.audit.pathLabel') }}</label>
							<n-input v-model:value="logFilter.path" :placeholder="$t('service.audit.pathPlaceholder')" style="width:160px" @keydown.enter="handleFilter" />
						</div>
						<div class="flex items-center gap-2">
							<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('service.common.colModel') }}</label>
							<n-input v-model:value="logFilter.model" :placeholder="$t('service.audit.exactMatchPlaceholder')" style="width:140px" @keydown.enter="handleFilter" />
						</div>
						<div class="flex items-center gap-2">
							<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('service.audit.colStatusCode') }}</label>
							<n-input v-model:value="logFilter.status_code" placeholder="200" style="width:80px" @keydown.enter="handleFilter" />
						</div>
						<div class="ml-auto flex items-center gap-2">
							<button type="submit" class="btn btn-primary btn-sm">
								<Icon name="search" size="sm" />
								{{ $t('layout.filter.search') }}
							</button>
							<button type="button" class="btn btn-secondary btn-sm" @click="handleReset">{{ $t('layout.filter.reset') }}</button>
						</div>
					</form>
			</div>
		</div>
		<!-- Table -->
		<div class="viewport-table-panel p-0 overflow-hidden">
			<ResponsiveDataTable
				remote
				fill-height
				v-model:page="logPage"
				v-model:page-size="logPageSize"
				:item-count="logTotal"
				:page-sizes="[10, 20, 50, 100]"
				show-size-picker
				:loading="logsLoading"
				:columns="columns"
				:scroll-x="tableScrollX(columns)"
				:data="logs"
				:row-key="(row: RequestLog) => row.id"
				card-title-key="path"
				card-badge-key="status_code"
				card-subtitle-key="created_at"
				:card-fields="['user', 'method', 'model_name', 'client_ip', 'latency_ms', 'first_token_ms', 'audit_level', 'task_id']"
				card-actions-key="actions"
				:row-click="(row: RequestLog) => fetchDetail(row.id)"
				@update:page="fetchRequestLogs"
				@update:page-size="handlePageSizeChange"
			>
				<template #empty>
					<div class="empty-state">
						<Icon name="clipboard" size="xl" class="empty-state-icon text-ink-weak" />
						<p class="empty-state-title">{{ $t('service.audit.emptyTitle') }}</p>
						<p class="empty-state-description">{{ $t('service.audit.emptyHint') }}</p>
					</div>
				</template>
			</ResponsiveDataTable>
		</div>

		<!-- Detail Modal -->
		<Teleport to="body">
			<Transition name="modal">
				<div v-if="showDetail" class="modal-overlay" @click.self="showDetail = false">
					<div class="modal-content bg-surface w-full max-w-2xl">
						<div class="modal-header">
							<h3 class="modal-title">{{ $t('service.audit.detailTitle') }}</h3>
							<button class="btn btn-ghost btn-sm p-1" :aria-label="$t('service.audit.closeDetailAria')" @click="showDetail = false">
								<Icon name="x" size="md" />
							</button>
						</div>
						<div class="modal-body">
							<!-- Loading -->
							<div v-if="detailLoading" class="p-8 text-center">
								<div class="spinner mx-auto mb-3"></div>
								<p class="text-sm text-ink-3">{{ $t('layout.common.loading') }}</p>
							</div>

							<template v-else-if="detailRecord">
								<!-- Meta info -->
								<div class="space-y-3 mb-6">
									<div class="grid grid-cols-2 gap-3 text-sm">
										<div>
											<span class="text-ink-3">Request ID</span>
											<p class="font-mono text-xs text-ink-2 mt-0.5 break-all">{{ detailRecord.request_id }}</p>
										</div>
										<div>
											<span class="text-ink-3">{{ $t('service.common.colTime') }}</span>
											<p class="text-ink-2 mt-0.5">{{ formatDateTime(detailRecord.created_at) }}</p>
										</div>
										<div>
											<span class="text-ink-3">{{ $t('service.audit.methodPath') }}</span>
											<p class="font-mono text-xs text-ink-2 mt-0.5">{{ detailRecord.method }} {{ detailRecord.path }}</p>
										</div>
										<div>
											<span class="text-ink-3">{{ $t('service.common.colModel') }}</span>
											<p class="font-mono text-xs text-ink-2 mt-0.5">{{ detailRecord.model_name || '-' }}</p>
										</div>
										<div>
											<span class="text-ink-3">{{ $t('service.audit.colStatusCode') }}</span>
											<p class="mt-0.5">
												<span class="badge text-xs" :class="statusBadgeClass(detailRecord.status_code)">{{ detailRecord.status_code }}</span>
											</p>
										</div>
										<div>
											<span class="text-ink-3">{{ $t('service.audit.colLatency') }}</span>
											<p class="text-ink-2 mt-0.5">{{ formatMs(detailRecord.latency_ms) }}</p>
										</div>
								<div>
									<span class="text-ink-3">{{ $t('service.audit.firstTokenTime') }}</span>
									<p v-if="detailRecord.first_token_ms" class="mt-0.5" :class="detailRecord.first_token_ms < 500 ? 'text-emerald-600' : detailRecord.first_token_ms < 1500 ? 'text-amber-600' : 'text-red-500'">{{ formatMs(detailRecord.first_token_ms) }}</p>
									<p v-else class="text-ink-weak mt-0.5">-</p>
								</div>
										<div>
											<span class="text-ink-3">{{ $t('service.common.clientIp') }}</span>
											<p class="font-mono text-xs text-ink-2 mt-0.5">{{ detailRecord.client_ip }}</p>
										</div>
										<div>
											<span class="text-ink-3">{{ $t('service.audit.colAuditLevel') }}</span>
											<p class="text-ink-2 mt-0.5">{{ auditLevelLabel[detailRecord.audit_level] || detailRecord.audit_level }}</p>
										</div>
										<div>
											<span class="text-ink-3">User-Agent</span>
											<p class="text-xs text-ink-2 mt-0.5 break-all">{{ detailRecord.user_agent || '-' }}</p>
										</div>
									</div>
								</div>

								<!-- Request Meta -->
								<div v-if="requestMetaEntries(detailRecord.request_meta).length" class="mb-6">
									<h4 class="text-sm font-medium text-ink-2 mb-3">{{ $t('service.common.requestSpec') }}</h4>
									<div class="bg-surface-2 rounded-xl p-4 grid grid-cols-2 gap-3 text-sm">
										<div v-for="entry in requestMetaEntries(detailRecord.request_meta)" :key="entry.label">
											<span class="text-ink-3">{{ entry.label }}</span>
											<p class="font-mono text-xs text-ink-2 mt-0.5">{{ entry.value }}</p>
										</div>
									</div>
								</div>

								<!-- Async Task Info -->
								<div v-if="detailRecord.task_id" class="mb-6">
									<h4 class="text-sm font-medium text-ink-2 mb-3 flex items-center gap-1.5">
										<svg class="h-4 w-4 text-primary-500" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.5"><path stroke-linecap="round" stroke-linejoin="round" d="M12 6v6h4.5m4.5 0a9 9 0 11-18 0 9 9 0 0118 0z"/></svg>
										{{ $t('service.audit.asyncTask') }}
									</h4>
									<div class="bg-surface-2 rounded-xl p-4 space-y-2 text-sm">
										<div class="flex items-center justify-between">
											<span class="text-ink-3">{{ $t('service.tasks.taskId') }}</span>
											<span class="font-mono text-xs">{{ detailRecord.task_id }}</span>
										</div>
										<div class="flex items-center justify-between">
											<span class="text-ink-3">{{ $t('service.audit.taskStatus') }}</span>
											<span class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium" :class="taskStatusBadge[detailRecord.task_status] || 'bg-surface-3 text-ink'">{{ taskStatusLabel[detailRecord.task_status] || detailRecord.task_status || '-' }}</span>
										</div>
										<div v-if="detailRecord.task_completed_at" class="flex items-center justify-between">
											<span class="text-ink-3">{{ $t('service.tasks.colFinishTime') }}</span>
											<span class="text-xs text-ink-2">{{ formatDateTime(detailRecord.task_completed_at) }}</span>
										</div>
									</div>
									<div v-if="detailRecord.task_result" class="mt-3">
										<h5 class="text-xs font-medium text-ink-3 mb-1">{{ $t('service.audit.upstreamResponse') }}</h5>
										<pre class="code-block text-xs max-h-[300px] overflow-auto whitespace-pre-wrap break-all">{{ formatJson(detailRecord.task_result) }}</pre>
									</div>
								</div>

								<!-- Request Body -->
								<div v-if="detailRecord.request_body" class="mb-4">
									<h4 class="text-sm font-medium text-ink-2 mb-2">{{ $t('service.audit.requestBody') }}</h4>
									<pre class="code-block text-xs max-h-[300px] overflow-auto whitespace-pre-wrap break-all">{{ formatJson(detailRecord.request_body) }}</pre>
								</div>

								<!-- Response Body -->
								<div v-if="detailRecord.response_body" class="mb-4">
									<h4 class="text-sm font-medium text-ink-2 mb-2">{{ $t('service.audit.responseBody') }}</h4>
									<pre class="code-block text-xs max-h-[300px] overflow-auto whitespace-pre-wrap break-all">{{ formatJson(detailRecord.response_body) }}</pre>
								</div>

								<!-- No body hint -->
								<div v-if="!detailRecord.request_body && !detailRecord.response_body" class="p-4 bg-surface-2 rounded-xl text-sm text-ink-3 text-center">
									{{ $t('service.audit.noBodyHint') }}
								</div>
							</template>
						</div>
					</div>
				</div>
			</Transition>
		</Teleport>
	</div>
</template>
