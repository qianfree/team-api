<script setup lang="ts">
import { ref, onMounted, computed, watch, onUnmounted, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NButton, NTag, NInput, NDropdown } from 'naive-ui'
import { useRoute } from 'vue-router'
import Icon from '@/components/common/Icon.vue'
import BaseModal from '@/components/common/BaseModal.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import BaseSelect from '../../components/common/BaseSelect.vue'
import request from '@/utils/request'
import { tableScrollX } from '@/utils/renderUtils'
import { useExport } from '@/composables/useExport'
import { formatBilling } from '@/composables/useCurrency'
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

interface TaskItem {
	id: number
	public_task_id: string
	platform: string
	action: string
	status: string
	progress: string
	model_name: string
	fail_reason?: string
	pre_deduct_amount: number
	actual_cost: number
	billing_settled: boolean
	result_url?: string
	result_thumb_url?: string
	username?: string
	submit_time?: string
	finish_time?: string
	created_at: string
	request_meta?: RequestMeta
}

const loading = ref(false)
const tasks = ref<TaskItem[]>([])
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

const filterStatus = ref('')
const filterPlatform = ref('')
const filterTaskId = ref('')
const filterStartDate = ref(todayStart())
const filterEndDate = ref(todayEnd())
// 导出格式下拉选项（NDropdown 默认 teleport 到 body，避免被 .card 的 backdrop-filter
// stacking context 困住而被下方表格面板遮挡）
const exportDropdownOptions = [
	{ label: tr('layout.export.csv'), key: 'csv' },
	{ label: tr('layout.export.excel'), key: 'xlsx' },
]

function handleExport(format: string | number) {
	exportFile(format as 'csv' | 'xlsx')
}

const showDetail = ref(false)
const detailLoading = ref(false)
const detailTask = ref<TaskItem | null>(null)

const { exporting, exportFile } = useExport({
	url: '/tenant/tasks/export',
	getFilters: () => ({
		status: filterStatus.value || undefined,
		platform: filterPlatform.value || undefined,
		public_task_id: filterTaskId.value || undefined,
		start_date: filterStartDate.value || undefined,
		end_date: filterEndDate.value || undefined,
	}),
})

// 状态语义色：详情抬头区的状态点与进度条共用（列表徽章另走 taskStatusType 的 NTag）
const statusColor: Record<string, string> = {
	NOT_START: '#9ca3af',
	SUBMITTED: '#3b82f6',
	IN_PROGRESS: '#f59e0b',
	SUCCESS: '#10b981',
	FAILURE: '#ef4444',
	TIMEOUT: '#f97316',
}

// 状态枚举显示名：键保持原值，未知值回退原值
const statusLabel: Record<string, string> = {
	NOT_START: tr('service.tasks.statusNotStart'),
	SUBMITTED: tr('service.tasks.statusSubmitted'),
	IN_PROGRESS: tr('service.tasks.statusInProgress'),
	SUCCESS: tr('service.tasks.statusSuccess'),
	FAILURE: tr('service.tasks.statusFailure'),
	TIMEOUT: tr('service.tasks.statusTimeout'),
}

// 平台显示名：已知平台映射，未知值回退原值
const platformLabel: Record<string, string> = {
	js: tr('service.tasks.platformJs'),
	sora: 'Sora',
	kling: 'Kling',
	midjourney: 'Midjourney',
	suno: 'Suno',
	volcengine: tr('service.tasks.platformVolcengine'),
	ali: tr('service.tasks.platformAli'),
	minimax: 'MiniMax',
}

// 平台 → 任务类型，用于详情抬头区的类型标签（覆盖范围与筛选项一致）
const platformKind: Record<string, string> = {
	sora: tr('service.tasks.kindVideo'),
	kling: tr('service.tasks.kindVideo'),
	volcengine: tr('service.tasks.kindVideo'),
	ali: tr('service.tasks.kindVideo'),
	minimax: tr('service.tasks.kindVideo'),
	midjourney: tr('service.tasks.kindImage'),
	suno: tr('service.tasks.kindMusic'),
}

// 金额格式化统一走本位币（formatBilling 内部读取响应式 displayCurrency，配置变化自动重渲染）
function formatCost(n: number | undefined): string {
	return formatBilling(n, 6)
}

function formatTime(s: string | undefined): string {
	if (!s) return '-'
	return s.replace('T', ' ').substring(0, 19)
}

// 后端时间为 Asia/Shanghai 墙钟（YYYY-MM-DD HH:mm:ss），此处只用来算时间差，不做时区换算；
// 把 - 换成 / 以兼容 Safari 的 Date 解析
function parseTs(s: string | undefined): number | null {
	if (!s) return null
	const t = new Date(s.replace('T', ' ').substring(0, 19).replace(/-/g, '/')).getTime()
	return Number.isNaN(t) ? null : t
}

function diffMs(start?: string, end?: string): number | null {
	const a = parseTs(start)
	const b = parseTs(end)
	if (a === null || b === null) return null
	return b >= a ? b - a : null
}

function formatDuration(ms: number): string {
	const s = Math.floor(ms / 1000)
	if (s < 60) return tr('service.tasks.durationSeconds', { n: s })
	const m = Math.floor(s / 60)
	if (m < 60) return tr('service.tasks.durationMinSec', { m, s: s % 60 })
	const h = Math.floor(m / 60)
	if (h < 24) return tr('service.tasks.durationHoursMinutes', { h, m: m % 60 })
	return tr('service.tasks.durationDaysHours', { d: Math.floor(h / 24), h: h % 24 })
}

async function fetchTasks() {
	loading.value = true
	try {
		const params: Record<string, any> = {
			page: page.value,
			page_size: pageSize.value,
		}
		if (filterStatus.value) params.status = filterStatus.value
		if (filterPlatform.value) params.platform = filterPlatform.value
		if (filterTaskId.value) params.public_task_id = filterTaskId.value
		if (filterStartDate.value) params.start_date = filterStartDate.value
		if (filterEndDate.value) params.end_date = filterEndDate.value

		const res: any = await request.get('/tenant/tasks', { params })
		const raw = res.data?.data
		tasks.value = Array.isArray(raw?.list) ? raw.list : []
		total.value = raw?.total || 0
	} catch {
		tasks.value = []
		total.value = 0
	} finally {
		loading.value = false
	}
}

async function openDetail(task: TaskItem) {
	detailTask.value = task
	showDetail.value = true
	detailLoading.value = true
	try {
		const res: any = await request.get(`/tenant/tasks/${task.id}`)
		const raw = res.data?.data
		if (raw?.task) {
			// 详情接口不返回 username（只有列表接口 join 得到），整体替换会把它抹掉，故显式回落
			detailTask.value = { ...task, ...raw.task, username: raw.task.username || task.username }
		}
	} catch {
		// keep the list-level data
	} finally {
		detailLoading.value = false
	}
}

// === 详情弹窗展示 ===

const detailStatusColor = computed(() => statusColor[detailTask.value?.status || ''] || statusColor.NOT_START)

// 进度百分比：解析后端 "50%" 字符串；成功一律补满，保证终态视觉一致
const progressPercent = computed(() => {
	if (detailTask.value?.status === 'SUCCESS') return 100
	const n = parseInt(String(detailTask.value?.progress || '').replace('%', ''), 10)
	return Number.isNaN(n) ? 0 : Math.min(100, Math.max(0, n))
})

// 结果资源类型：图片走缩略图、视频/音频内联播放，其余才回退成链接
const resultKind = computed<'image' | 'video' | 'audio' | 'file'>(() => {
	const url = detailTask.value?.result_url || ''
	if (/\.(jpg|jpeg|png|gif|webp|bmp|svg)([?#]|$)/i.test(url)) return 'image'
	if (/\.(mp4|mov|webm|m4v|mkv)([?#]|$)/i.test(url)) return 'video'
	if (/\.(mp3|wav|m4a|aac|ogg|flac)([?#]|$)/i.test(url)) return 'audio'
	return 'file'
})

const resultKindLabel = computed(() =>
	({ image: tr('service.tasks.resultImage'), video: tr('service.tasks.resultVideo'), audio: tr('service.tasks.resultAudio'), file: tr('service.tasks.resultFile') }[resultKind.value]),
)

// Icon 组件按名取 path，取不到会渲染空图标并留下空白占位，故需按类型给出真实存在的图标名
const resultIconName = computed(
	() => ({ image: 'photo', video: 'film', audio: 'musicalNote', file: 'link' }[resultKind.value]),
)

// 结果文件名：取 URL 路径末段（去掉查询串），供下载按钮落盘用
const resultFileName = computed(() => {
	const path = (detailTask.value?.result_url || '').split('?')[0]
	const base = path.substring(path.lastIndexOf('/') + 1)
	try {
		return base ? decodeURIComponent(base) : ''
	} catch {
		return base
	}
})

// 进行中任务抬头区的「已运行」按秒刷新
const nowTs = ref(Date.now())
let heroTicker: ReturnType<typeof setInterval> | undefined

function startHeroTicker() {
	stopHeroTicker()
	heroTicker = setInterval(() => { nowTs.value = Date.now() }, 1000)
}

function stopHeroTicker() {
	if (heroTicker) {
		clearInterval(heroTicker)
		heroTicker = undefined
	}
}

watch(
	[showDetail, () => detailTask.value?.status],
	([visible, status]) => {
		const running = visible && ['NOT_START', 'SUBMITTED', 'IN_PROGRESS'].includes(String(status || ''))
		if (running) startHeroTicker()
		else stopHeroTicker()
	},
	{ immediate: true },
)

onUnmounted(stopHeroTicker)

// 抬头区右侧文案：终态给总耗时与完成时刻，进行中给已运行时长
const detailTimingText = computed(() => {
	const t = detailTask.value
	if (!t) return ''
	if (t.status === 'SUCCESS' || t.status === 'FAILURE' || t.status === 'TIMEOUT') {
		const total = diffMs(t.created_at, t.finish_time)
		if (total === null) return ''
		return tr('service.tasks.totalDuration', { duration: formatDuration(total) }) + (t.finish_time ? tr('service.tasks.finishSuffix', { time: formatTime(t.finish_time) }) : '')
	}
	const since = parseTs(t.submit_time) ?? parseTs(t.created_at)
	if (since === null) return ''
	return tr('service.tasks.runningFor', { duration: formatDuration(Math.max(0, nowTs.value - since)) })
})

// 执行耗时 = 提交上游 → 完成，无完成时间（进行中）时显示「-」
const detailDurationText = computed(() => {
	const ms = diffMs(detailTask.value?.submit_time, detailTask.value?.finish_time)
	return ms === null ? '-' : formatDuration(ms)
})

// 复制反馈：按 key 区分触发源，短暂显示「已复制」后复位（可编辑文本行内提示，不额外引 toast）
const copiedKey = ref('')
async function copyText(text: string, key = 'default') {
	if (!text) return
	try {
		await navigator.clipboard.writeText(text)
		copiedKey.value = key
		setTimeout(() => {
			if (copiedKey.value === key) copiedKey.value = ''
		}, 1500)
	} catch (e) {
		console.error(e)
	}
}

// 下载结果：跨域直链的 download 属性会被浏览器忽略，故先取 blob 落盘；
// 对象存储未开 CORS 时 fetch 会失败，降级为新标签打开（与「打开原文件」一致）
async function downloadResult() {
	const url = detailTask.value?.result_url
	if (!url) return
	try {
		const res = await fetch(url)
		if (!res.ok) throw new Error(String(res.status))
		const blob = await res.blob()
		const href = URL.createObjectURL(blob)
		const a = document.createElement('a')
		a.href = href
		a.download = resultFileName.value || 'task-result'
		document.body.appendChild(a)
		a.click()
		a.remove()
		URL.revokeObjectURL(href)
	} catch (e) {
		// 下载失败降级为新标签打开（日志面向开发者，不做多语言）
		console.error('[task-result] download failed, fallback to opening in a new tab', e)
		window.open(url, '_blank', 'noopener')
	}
}

function applyFilters() {
	page.value = 1
	fetchTasks()
}

function resetFilters() {
	filterStatus.value = ''
	filterPlatform.value = ''
	filterTaskId.value = ''
	filterStartDate.value = todayStart()
	filterEndDate.value = todayEnd()
	page.value = 1
	fetchTasks()
}

// 任务状态 → NTag type 映射（statusColor 为语义色，无法映射到 renderBadge，改为直接渲染 NTag）
const taskStatusType: Record<string, 'default' | 'success' | 'info' | 'warning' | 'error' | 'primary'> = {
	NOT_START: 'default',
	SUBMITTED: 'info',
	IN_PROGRESS: 'warning',
	SUCCESS: 'success',
	FAILURE: 'error',
	TIMEOUT: 'warning',
}

// NDataTable 列定义
const columns = computed<DataTableColumns<TaskItem>>(() => [
	{
		title: tr('service.tasks.taskId'),
		key: 'public_task_id',
		width: 200,
		render: (row) => h('span', { class: 'font-mono text-xs text-ink-2' }, row.public_task_id),
	},
	{
		title: tr('service.tasks.platform'),
		key: 'platform',
		width: 100,
		render: (row) => h('span', { class: 'text-sm font-medium text-ink-2' }, platformLabel[row.platform] || row.platform),
	},
	{
		title: tr('service.common.colStatus'),
		key: 'status',
		width: 60,
		render: (row) =>
			h(NTag, { type: taskStatusType[row.status] || 'default', size: 'small' }, { default: () => statusLabel[row.status] || row.status }),
	},
	{
		title: tr('service.common.colModel'),
		key: 'model_name',
		width: 160,
		render: (row) => h('span', { class: 'text-sm text-ink-2' }, row.model_name || '-'),
	},
	{
		title: tr('service.common.colSpec'),
		key: 'request_meta',
		width: 180,
		render: (row) => renderRequestMetaCell(row.request_meta),
	},
	{
		title: tr('service.common.colCost'),
		key: 'cost',
		width: 110,
		render: (row) =>
			row.billing_settled && row.actual_cost > 0
				? h('span', { class: 'text-sm font-medium text-emerald-600' }, formatCost(row.actual_cost))
				: row.pre_deduct_amount > 0
				? h('span', { class: 'text-sm text-ink-3' }, formatCost(row.pre_deduct_amount) + ' ' + tr('service.tasks.preDeductSuffix'))
				: h('span', { class: 'text-sm text-ink-3' }, '-'),
	},
	{
		title: tr('service.tasks.colSubmitTime'),
		key: 'submit_time',
		width: 150,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, formatTime(row.submit_time)),
	},
	{
		title: tr('service.tasks.colFinishTime'),
		key: 'finish_time',
		width: 150,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, formatTime(row.finish_time)),
	},
	{
		title: tr('service.common.colActions'),
		key: 'actions',
		width: 120,
		align: 'right',
		render: (row) =>
			h(NButton, { size: 'small', 'aria-label': tr('service.tasks.viewDetailAria'), onClick: () => openDetail(row) }, { icon: () => h(Icon, { name: 'eye', size: 'sm' }) }),
	},
])

// pageSize 变化回第 1 页并刷新
function handlePageSizeChange() {
	page.value = 1
	fetchTasks()
}

onMounted(() => {
	const route = useRoute()
	if (route.query.public_task_id) {
		filterTaskId.value = String(route.query.public_task_id)
	}
	fetchTasks()
})
</script>

<template>
	<div class="viewport-table-page space-y-6">
		<!-- Filters -->
		<div class="card">
			<div class="card-body !p-4">
				<form class="flex flex-wrap items-center gap-x-3 gap-y-3" @submit.prevent="applyFilters">
					<DateTimeRangePicker
						v-model:start="filterStartDate"
						v-model:end="filterEndDate"
						@change="applyFilters"
					/>
					<div class="flex items-center gap-2">
						<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('service.tasks.taskId') }}</label>
						<n-input v-model:value="filterTaskId" :placeholder="$t('service.tasks.searchTaskIdPlaceholder')" style="width:200px" @keydown.enter="applyFilters" />
					</div>
					<div class="flex items-center gap-2">
						<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('service.common.colStatus') }}</label>
						<BaseSelect v-model="filterStatus" :options="[{value:'',label:$t('service.common.all')},{value:'NOT_START',label:$t('service.tasks.statusNotStart')},{value:'SUBMITTED',label:$t('service.tasks.statusSubmitted')},{value:'IN_PROGRESS',label:$t('service.tasks.statusInProgress')},{value:'SUCCESS',label:$t('service.tasks.statusSuccess')},{value:'FAILURE',label:$t('service.tasks.statusFailure')}]" container-class="w-[120px]" />
					</div>
					<div class="flex items-center gap-2">
						<label class="text-sm text-ink-3 whitespace-nowrap">{{ $t('service.tasks.platform') }}</label>
						<BaseSelect v-model="filterPlatform" :options="[{value:'',label:$t('service.common.all')},{value:'js',label:$t('service.tasks.platformJs')},{value:'sora',label:'Sora'},{value:'kling',label:'Kling'},{value:'midjourney',label:'Midjourney'},{value:'suno',label:'Suno'},{value:'volcengine',label:$t('service.tasks.platformVolcengine')},{value:'ali',label:$t('service.tasks.platformAli')},{value:'minimax',label:'MiniMax'}]" container-class="w-[120px]" />
					</div>
					<div class="ml-auto flex items-center gap-2">
						<button type="submit" class="btn btn-primary btn-sm">
							<Icon name="search" size="sm" />
							{{ $t('layout.filter.search') }}
						</button>
						<button type="button" class="btn btn-secondary btn-sm" @click="resetFilters">{{ $t('layout.filter.reset') }}</button>
						<span class="mx-1 h-6 w-px bg-surface-3" aria-hidden="true"></span>
						<n-dropdown trigger="click" :options="exportDropdownOptions" @select="handleExport">
							<button type="button" class="btn btn-secondary btn-sm" :disabled="exporting || loading">
								<Icon v-if="exporting" name="refresh" size="sm" class="animate-spin" />
								<Icon v-else name="download" size="sm" />
								{{ $t('layout.export.button') }}
								<Icon name="chevronDown" size="xs" />
							</button>
						</n-dropdown>
					</div>
				</form>
			</div>
		</div>

		<!-- Table -->
		<div class="viewport-table-panel relative z-0 p-0 overflow-hidden">
			<ResponsiveDataTable
				remote
				fill-height
				v-model:page="page"
				v-model:page-size="pageSize"
				:item-count="total"
				:page-sizes="[10, 20, 50, 100]"
				show-size-picker
				:loading="loading"
				:columns="columns"
				:scroll-x="tableScrollX(columns)"
				:data="tasks"
				:row-key="(row: TaskItem) => row.id"
				card-title-key="public_task_id"
				card-badge-key="status"
				card-subtitle-key="submit_time"
				:card-fields="['platform', 'model_name', 'cost', 'finish_time']"
				card-actions-key="actions"
				:row-click="openDetail"
				@update:page="fetchTasks"
				@update:page-size="handlePageSizeChange"
			>
				<template #empty>
					<div class="empty-state">
						<Icon name="clipboard" size="xl" class="empty-state-icon text-ink-weak" />
						<p class="empty-state-title">{{ $t('service.tasks.emptyTitle') }}</p>
						<p class="empty-state-description">{{ $t('service.tasks.emptyHint') }}</p>
					</div>
				</template>
			</ResponsiveDataTable>
		</div>

		<!-- Detail Modal -->
		<BaseModal :show="showDetail" :title="$t('service.tasks.detailTitle')" width="extra-wide" @close="showDetail = false">
			<div v-if="detailLoading" class="p-8 text-center">
				<div class="spinner mx-auto mb-3"></div>
				<p class="text-sm text-ink-3">{{ $t('layout.common.loading') }}</p>
			</div>

			<div v-else-if="detailTask" class="space-y-5">
				<!-- 状态抬头区：打开弹窗第一眼即可判断结果与耗时 -->
				<div class="rounded-xl bg-surface-2 px-4 py-3">
					<div class="flex items-center justify-between gap-3">
						<div class="flex min-w-0 items-center gap-2">
							<span class="h-2 w-2 shrink-0 rounded-full" :style="{ background: detailStatusColor }"></span>
							<span class="shrink-0 text-base font-semibold text-ink">{{ statusLabel[detailTask.status] || detailTask.status }}</span>
							<span class="truncate text-xs text-ink-3">{{ detailTask.model_name || '-' }} · {{ detailTask.action || '-' }}</span>
						</div>
						<div class="flex shrink-0 items-center gap-1.5">
							<span v-if="platformKind[detailTask.platform]" class="rounded-md bg-surface px-2 py-0.5 text-xs font-medium text-ink-2">
								{{ platformKind[detailTask.platform] }}
							</span>
							<span class="rounded-md bg-surface px-2 py-0.5 text-xs font-medium text-primary-700">
								{{ platformLabel[detailTask.platform] || detailTask.platform }}
							</span>
						</div>
					</div>
					<div class="mt-2.5 h-1.5 overflow-hidden rounded-full bg-surface-3">
						<div
							class="h-full rounded-full transition-all duration-500"
							:style="{ width: progressPercent + '%', background: detailStatusColor }"
						></div>
					</div>
					<div class="mt-1.5 flex items-center justify-between gap-3 text-xs text-ink-3">
						<span>{{ $t('service.tasks.progress', { progress: detailTask.progress || '0%' }) }}</span>
						<span v-if="detailTimingText">{{ detailTimingText }}</span>
					</div>
				</div>

				<!-- 失败原因：紧跟抬头区，避免埋在字段末尾被忽略 -->
				<div v-if="detailTask.fail_reason" class="flex items-start gap-2 rounded-xl border border-red-100 bg-red-50 px-4 py-3">
					<Icon name="xCircle" size="sm" class="mt-0.5 shrink-0 text-red-500" />
					<div class="min-w-0 text-sm text-red-700">
						<p class="mb-1 font-semibold">{{ $t('service.tasks.taskFailed') }}</p>
						<p class="break-all leading-relaxed">{{ detailTask.fail_reason }}</p>
					</div>
				</div>

				<!-- Basic Info -->
				<div>
					<h4 class="text-sm font-semibold text-ink-2 mb-3 flex items-center gap-2">
						<Icon name="document" size="sm" class="text-primary-500" />
						{{ $t('service.common.basicInfo') }}
					</h4>

					<!-- 任务 ID 独占一行：等宽 + 单行省略，长 ID 不再折行挤乱右侧字段的对齐 -->
					<div class="flex items-center gap-2 text-sm">
						<span class="w-[60px] shrink-0 text-ink-3">{{ $t('service.tasks.taskId') }}</span>
						<span class="min-w-0 flex-1 truncate font-mono text-xs text-ink-2" :title="detailTask.public_task_id">
							{{ detailTask.public_task_id }}
						</span>
						<button
							class="shrink-0 text-ink-3 transition-colors hover:text-primary-500"
							:title="$t('service.tasks.copyTaskIdAria')"
							:aria-label="$t('service.tasks.copyTaskIdAria')"
							@click="copyText(detailTask.public_task_id, 'task')"
						>
							<Icon :name="copiedKey === 'task' ? 'check' : 'copy'" size="xs" />
						</button>
					</div>

					<!-- label 固定宽 + 值左对齐：两端对齐留下的中间空洞会让 label 与值难以对照 -->
					<div class="mt-2.5 grid grid-cols-2 gap-x-6 gap-y-2.5 text-sm">
						<div class="flex items-center gap-2">
							<span class="w-[60px] shrink-0 text-ink-3">{{ $t('service.tasks.platform') }}</span>
							<span class="min-w-0 truncate text-ink-2">{{ platformLabel[detailTask.platform] || detailTask.platform || '-' }}</span>
						</div>
						<div class="flex items-center gap-2">
							<span class="w-[60px] shrink-0 text-ink-3">{{ $t('service.tasks.actionLabel') }}</span>
							<span class="min-w-0 truncate text-ink-2">{{ detailTask.action || '-' }}</span>
						</div>
						<div class="flex items-center gap-2">
							<span class="w-[60px] shrink-0 text-ink-3">{{ $t('service.common.colModel') }}</span>
							<span class="min-w-0 truncate font-mono text-xs text-ink-2">{{ detailTask.model_name || '-' }}</span>
						</div>
						<div class="flex items-center gap-2">
							<span class="w-[60px] shrink-0 text-ink-3">{{ $t('service.common.member') }}</span>
							<span class="min-w-0 truncate text-ink-2">{{ detailTask.username || '-' }}</span>
						</div>
						<div class="flex items-center gap-2">
							<span class="w-[60px] shrink-0 text-ink-3">{{ $t('service.tasks.colSubmitTime') }}</span>
							<span class="min-w-0 truncate text-xs text-ink-2">{{ formatTime(detailTask.submit_time) }}</span>
						</div>
						<div class="flex items-center gap-2">
							<span class="w-[60px] shrink-0 text-ink-3">{{ $t('service.tasks.colFinishTime') }}</span>
							<span class="min-w-0 truncate text-xs text-ink-2">{{ formatTime(detailTask.finish_time) }}</span>
						</div>
						<div class="flex items-center gap-2">
							<span class="w-[60px] shrink-0 text-ink-3">{{ $t('service.tasks.createdAt') }}</span>
							<span class="min-w-0 truncate text-xs text-ink-2">{{ formatTime(detailTask.created_at) }}</span>
						</div>
						<div class="flex items-center gap-2">
							<span class="w-[60px] shrink-0 text-ink-3">{{ $t('service.tasks.executionDuration') }}</span>
							<span class="min-w-0 truncate text-xs text-ink-2">{{ detailDurationText }}</span>
						</div>
					</div>
				</div>

				<!-- Request Meta -->
				<div v-if="requestMetaEntries(detailTask.request_meta).length">
					<h4 class="text-sm font-semibold text-ink-2 mb-3 flex items-center gap-2">
						<Icon name="document" size="sm" class="text-primary-500" />
						{{ $t('service.common.requestSpec') }}
					</h4>
					<div class="grid grid-cols-2 gap-x-6 gap-y-2.5 text-sm">
						<div v-for="entry in requestMetaEntries(detailTask.request_meta)" :key="entry.label" class="flex items-center gap-2">
							<span class="w-[60px] shrink-0 text-ink-3">{{ entry.label }}</span>
							<span class="min-w-0 truncate font-mono text-xs text-ink-2">{{ entry.value }}</span>
						</div>
					</div>
				</div>

				<!-- Cost -->
				<div>
					<h4 class="text-sm font-semibold text-ink-2 mb-3 flex items-center gap-2">
						<Icon name="creditCard" size="sm" class="text-primary-500" />
						{{ $t('service.tasks.costInfo') }}
					</h4>
					<div class="grid grid-cols-2 gap-3">
						<div class="rounded-xl bg-surface-2 px-4 py-3">
							<p class="text-xs text-ink-3">{{ $t('service.tasks.preDeductAmount') }}</p>
							<p class="mt-1 text-base font-semibold text-ink">{{ formatCost(detailTask.pre_deduct_amount) }}</p>
						</div>
						<div class="rounded-xl bg-surface-2 px-4 py-3">
							<div class="flex items-center gap-1.5">
								<p class="text-xs text-ink-3">{{ $t('service.common.actualCost') }}</p>
								<span v-if="detailTask.billing_settled" class="rounded bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium leading-tight text-emerald-600">{{ $t('service.tasks.settled') }}</span>
							</div>
							<p v-if="detailTask.billing_settled" class="mt-1 text-base font-semibold text-emerald-600">
								{{ formatCost(detailTask.actual_cost) }}
							</p>
							<p v-else class="mt-1 text-base font-semibold text-ink-3">{{ $t('service.tasks.unsettled') }}</p>
						</div>
					</div>
				</div>

				<!-- Result -->
				<div v-if="detailTask.result_url">
					<div class="mb-3 flex items-center justify-between gap-3">
						<h4 class="text-sm font-semibold text-ink-2 flex items-center gap-2">
							<Icon :name="resultIconName" size="sm" class="text-primary-500" />
							{{ $t('service.tasks.resultTitle') }}
							<span class="rounded bg-surface-3 px-1.5 py-0.5 text-[10px] font-medium leading-tight text-ink-3">{{ resultKindLabel }}</span>
						</h4>
						<div class="flex shrink-0 items-center gap-3 text-xs">
							<a :href="detailTask.result_url" target="_blank" rel="noopener" class="text-primary-600 hover:text-primary-700">{{ $t('service.tasks.openOriginal') }}</a>
							<button class="text-primary-600 hover:text-primary-700" @click="downloadResult">{{ $t('service.tasks.download') }}</button>
							<button class="text-primary-600 hover:text-primary-700" @click="copyText(detailTask.result_url || '', 'result')">
								{{ copiedKey === 'result' ? $t('service.tasks.copied') : $t('service.tasks.copyLink') }}
							</button>
						</div>
					</div>
					<div class="bg-surface-2 rounded-xl p-3">
						<!-- 图片：内联展示缩略图（省流量），点击在新标签打开原图 -->
						<a
							v-if="resultKind === 'image'"
							:href="detailTask.result_url"
							target="_blank"
							rel="noopener"
							:title="$t('service.tasks.viewOriginalTitle')"
						>
							<img
								:src="detailTask.result_thumb_url || detailTask.result_url"
								:alt="$t('service.tasks.resultAlt')"
								class="max-w-full rounded-lg cursor-zoom-in"
							/>
						</a>
						<!-- 视频/音频：内联播放，客户不必再另开签名链接 -->
						<video
							v-else-if="resultKind === 'video'"
							:src="detailTask.result_url"
							class="w-full max-h-[420px] rounded-lg bg-black"
							controls
							preload="metadata"
						></video>
						<audio
							v-else-if="resultKind === 'audio'"
							:src="detailTask.result_url"
							class="w-full"
							controls
							preload="metadata"
						></audio>
						<a v-else :href="detailTask.result_url" target="_blank" rel="noopener" class="text-primary-600 hover:text-primary-700 text-sm break-all">
							{{ detailTask.result_url }}
						</a>
					</div>
				</div>
			</div>

		</BaseModal>
	</div>
</template>
