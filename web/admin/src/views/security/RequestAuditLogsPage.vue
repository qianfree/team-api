<script setup lang="ts">
import { ref, reactive, computed, onMounted, onActivated, h } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
	Tag, Button, Message,
} from '@arco-design/web-vue'
import { IconSync, IconMessage, IconCopy, IconLaunch } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import TableStats from '@/components/TableStats.vue'
import ForwardingTracePanel from '@/components/ForwardingTracePanel.vue'
import ConversationDrawer from './ConversationDrawer.vue'
import request from '@/utils/request'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import FilterBar, { type FilterChip } from '@/components/FilterBar.vue'
import { FilterItem } from '@/components/filter-grid'
import TableColumnSetting from '@/components/TableColumnSetting.vue'
import { useTableColumns } from '@/composables/useTableColumns'
import { useDateRange } from '@/composables/useDateRange'
import { renderRequestMetaCell, requestMetaEntries } from '@/utils/requestMeta'
import { tr } from '@/i18n'

const { defaultEnd, defaultTodayRange, quickDateRanges } = useDateRange()

const router = useRouter()

const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({
	current: 1,
	pageSize: 20,
	total: 0,
	showPageSize: true,
	pageSizeOptions: [10, 20, 50],
})
const filter = reactive({
	id: null as number | null,
	request_id: '',
	tenant_id: null as number | null,
	user_id: null as number | null,
	api_key_id: '',
	model: '',
	date_range: defaultTodayRange(),
})

const tenantOptions = ref<{ label: string; value: number }[]>([])

async function fetchTenantOptions(keyword: string) {
	try {
		const res: any = await request.get('/admin/tenants', {
			params: { page: 1, page_size: 20, keyword, status: 'active' },
		})
		const list = res.data?.data?.list || res.data?.list || []
		tenantOptions.value = list.map((t: any) => ({
			label: `${t.name}（${t.code}）`,
			value: t.id,
		}))
	} catch { /* ignore */ }
}

const detailLoading = ref(false)
const showDetail = ref(false)
const detailRecord = ref<any>(null)

// 会话视图：从任意审计记录进入，还原其所在完整对话
const showConversation = ref(false)
const conversationAnchorId = ref<number | null>(null)

function openConversation(id: number) {
	conversationAnchorId.value = id
	showConversation.value = true
}

// 会话视图内点击消息脚注 → 打开对应记录的审计详情
function openRecordDetail(id: number) {
	showConversation.value = false
	fetchDetail(id)
}

// 复制会话键（完整值为哈希派生键，不含敏感原文）
async function copySessionKey(key: string) {
	try {
		await navigator.clipboard.writeText(key)
		Message.success({ content: tr('security.requestAudit.copiedMsg'), duration: 2000 })
	} catch {
		Message.warning({ content: tr('security.requestAudit.copyFailedMsg'), duration: 2000 })
	}
}

const statusCodeColor: Record<number, string> = {
	200: 'green',
	400: 'orange',
	401: 'red',
	403: 'red',
	404: 'orange',
	429: 'red',
	500: 'red',
	502: 'red',
	503: 'red',
}

const auditLevelTagColor: Record<string, string> = {
	full: 'green',
	full_text: 'cyan',
	masked: 'arcoblue',
	question_only: 'orange',
	meta_only: 'gray',
	none: 'red',
}

const auditLevelLabel: Record<string, string> = {
	full: tr('security.requestAudit.auditLevel.full'),
	full_text: tr('security.requestAudit.auditLevel.full_text'),
	masked: tr('security.requestAudit.auditLevel.masked'),
	question_only: tr('security.requestAudit.auditLevel.question_only'),
	meta_only: tr('security.requestAudit.auditLevel.meta_only'),
	none: tr('security.requestAudit.auditLevel.none'),
}

const taskStatusLabel: Record<string, string> = {
	SUBMITTED: tr('security.requestAudit.taskStatus.SUBMITTED'),
	QUEUED: tr('security.requestAudit.taskStatus.QUEUED'),
	IN_PROGRESS: tr('security.requestAudit.taskStatus.IN_PROGRESS'),
	SUCCESS: tr('security.requestAudit.taskStatus.SUCCESS'),
	FAILURE: tr('security.requestAudit.taskStatus.FAILURE'),
	TIMEOUT: tr('security.requestAudit.taskStatus.TIMEOUT'),
}

const taskStatusColor: Record<string, string> = {
	SUBMITTED: 'arcoblue',
	QUEUED: 'cyan',
	IN_PROGRESS: 'orange',
	SUCCESS: 'green',
	FAILURE: 'red',
	TIMEOUT: 'orangered',
}

function formatJson(str: string): string {
	if (!str) return ''
	try {
		return JSON.stringify(JSON.parse(str), null, 2)
	} catch {
		return str
	}
}

function parseJson(str: string): any {
	if (!str) return null
	try {
		return JSON.parse(str)
	} catch {
		return null
	}
}

function formatMs(ms: number): string {
	if (ms < 1000) return `${ms}ms`
	return `${(ms / 1000).toFixed(2)}s`
}

function goToTask(taskId: string) {
	showDetail.value = false
	router.push({ path: '/admin/task-logs', query: { public_task_id: taskId } })
}

const baseColumns: TableColumnData[] = [
	{ title: tr('monitor.col.time'), dataIndex: 'created_at', width: 180 },
	{ title: tr('monitor.col.tenant'), dataIndex: 'tenant_name', width: 120, ellipsis: true, render({ record }) {
			return record.tenant_name || record.tenant_id
		}},
	{ title: tr('security.requestAudit.colUserProject'), dataIndex: 'username', width: 120, ellipsis: true, render({ record }) {
			if (record.project_name) return h('span', { style: 'color: #165dff' }, record.project_name)
			return record.username || '-'
		},
	},
	{ title: 'API Key', dataIndex: 'api_key_name', width: 120, ellipsis: true, render({ record }) {
			return record.api_key_name || record.api_key_id || '-'
		}},
	// Request ID、方法不在表格展示（体积长、噪声大），需要时可通过「详情」抽屉查看
	{ title: tr('security.common.colPath'), dataIndex: 'path', width: 160, ellipsis: true },
	{ title: tr('monitor.col.model'), dataIndex: 'model_name', width: 150, ellipsis: true, render({ record }) {
			return record.model_name || '-'
		}},
	{
		title: tr('security.requestAudit.colSpec'), dataIndex: 'request_meta', width: 170,
		render({ record }) {
			return renderRequestMetaCell(record.request_meta)
		},
	},
	{
		title: tr('security.common.labelStatusCode'), dataIndex: 'status_code', width: 80,
		render({ record }) {
			const color = statusCodeColor[record.status_code] || 'gray'
			return h(Tag, { color, size: 'small' }, () => String(record.status_code))
		},
	},
	{ title: tr('security.requestAudit.colClientIp'), dataIndex: 'client_ip', width: 130 },
	{
		title: tr('security.requestAudit.colElapsed'), dataIndex: 'latency_ms', width: 90,
		render({ record }) {
			const ms = record.latency_ms
			const color = ms < 10000 ? 'green' : ms < 30000 ? 'orange' : 'red'
			return h(Tag, { color, size: 'small' }, () => formatMs(ms))
		},
	},
	{
		title: tr('security.requestAudit.colFirstToken'), dataIndex: "first_token_ms", width: 90,
		render({ record }) {
			const ms = record.first_token_ms
			if (!ms) return h("span", { style: "color: #c9cdd4" }, "-")
			const color = ms < 2000 ? "green" : ms < 5000 ? "orange" : "red"
			return h(Tag, { color, size: "small" }, () => formatMs(ms))
		},
	},
	{
		title: tr('security.requestAudit.colAuditLevel'), dataIndex: 'audit_level', width: 90,
		render({ record }) {
			return h(Tag, { color: auditLevelTagColor[record.audit_level] || 'gray', size: 'small' }, () => auditLevelLabel[record.audit_level] || record.audit_level)
		},
	},
	{
		title: tr('monitor.col.actions'), dataIndex: 'actions', width: 80, fixed: 'right',
		render({ record }) {
			return h(Button, {
				size: 'mini', type: 'text',
				onClick: () => fetchDetail(record.id),
			}, () => tr('security.common.detail'))
		},
	},
]

// 表格设置（列显隐/顺序/宽度/密度）：与用量日志页同一模式，操作列锁定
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
} = useTableColumns('admin_request_audit_logs', baseColumns, {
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
		if (filter.id) params.id = filter.id
		if (filter.request_id) params.request_id = filter.request_id
		if (filter.tenant_id) params.tenant_id = filter.tenant_id
		if (filter.user_id) params.user_id = filter.user_id
		if (filter.api_key_id) params.api_key_id = parseInt(filter.api_key_id)
		if (filter.model) params.model = filter.model
		if (filter.date_range.length === 2) {
			params.start_date = filter.date_range[0]
			// 截止时间为默认「现在」时不传 end_date（后端按「到现在」实时处理），仅手动选择后才显式下发
			if (filter.date_range[1] && filter.date_range[1] !== defaultEnd) {
				params.end_date = filter.date_range[1]
			}
		}
		const res: any = await request.get('/admin/audit/request-logs', { params })
		const raw = res.data?.data
		data.value = (Array.isArray(raw?.list) ? raw.list : []).filter(Boolean)
		pagination.total = Number(raw?.total) || 0
	} catch {
		data.value = []
		pagination.total = 0
	} finally {
		loading.value = false
	}
}

async function fetchDetail(id: number) {
	detailLoading.value = true
	showDetail.value = true
	try {
		const res: any = await request.get(`/admin/audit/request-logs/${id}`)
		const detail = res.data?.data || null
		if (detail?.forwarding_trace) {
			detail.forwarding_trace = parseJson(detail.forwarding_trace)
		}
		if (detail?.task_upstream_headers) {
			detail.task_upstream_headers = parseJson(detail.task_upstream_headers)
		}
		detailRecord.value = detail
	} catch {
		detailRecord.value = null
	} finally {
		detailLoading.value = false
	}
}

function handleFilter() {
	pagination.current = 1
	fetchData()
}

function handleReset() {
	filter.id = null
	filter.request_id = ''
	filter.tenant_id = null
	filter.user_id = null
	filter.api_key_id = ''
	filter.model = ''
	filter.date_range = defaultTodayRange()
	pagination.current = 1
	fetchData()
}

// 已生效的筛选条件胶囊（grid 模式按 FilterItem name 关联：收起态可见的条件不出胶囊，移动端显示全部）
const filterChips = computed<FilterChip[]>(() => {
	const chips: FilterChip[] = []
	if (filter.id) {
		chips.push({
			key: 'id',
			label: tr('security.requestAudit.chipLogId'),
			value: String(filter.id),
			onRemove: () => { filter.id = null; handleFilter() },
		})
	}
	if (filter.request_id) {
		chips.push({
			key: 'request_id',
			label: 'Request ID',
			value: filter.request_id,
			onRemove: () => { filter.request_id = ''; handleFilter() },
		})
	}
	if (filter.tenant_id) {
		const opt = tenantOptions.value.find(o => o.value === filter.tenant_id)
		chips.push({
			key: 'tenant_id',
			label: tr('monitor.col.tenant'),
			value: opt?.label || `#${filter.tenant_id}`,
			onRemove: () => { filter.tenant_id = null; handleFilter() },
		})
	}
	if (filter.user_id) {
		chips.push({
			key: 'user_id',
			label: tr('security.requestAudit.chipUserId'),
			value: String(filter.user_id),
			onRemove: () => { filter.user_id = null; handleFilter() },
		})
	}
	if (filter.api_key_id) {
		chips.push({
			key: 'api_key_id',
			label: tr('security.requestAudit.chipKeyId'),
			value: filter.api_key_id,
			onRemove: () => { filter.api_key_id = ''; handleFilter() },
		})
	}
	if (filter.model) {
		chips.push({
			key: 'model',
			label: tr('monitor.col.model'),
			value: filter.model,
			onRemove: () => { filter.model = ''; handleFilter() },
		})
	}
	return chips
})

// 移动端抽屉草稿：打开时快照，取消或点击外部时回滚
function snapshotFilters() {
	return {
		id: filter.id, requestId: filter.request_id, tenantId: filter.tenant_id,
		userId: filter.user_id, apiKeyId: filter.api_key_id, model: filter.model,
	}
}
function restoreFilters(s: ReturnType<typeof snapshotFilters>) {
	filter.id = s.id
	filter.request_id = s.requestId
	filter.tenant_id = s.tenantId
	filter.user_id = s.userId
	filter.api_key_id = s.apiKeyId
	filter.model = s.model
}

// 刷新：清空所有筛选条件，仅按当天起始时间查询最新记录（截止留空 = 到现在）
function handleRefresh() {
	handleReset()
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminRequestAuditLogs' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
	if (skipFirstActivate) {
		skipFirstActivate = false
		return
	}
	fetchData()
})

onMounted(() => {
	fetchTenantOptions('')
	const route = useRoute()
	if (route.query.request_id) {
		filter.request_id = String(route.query.request_id)
	}
	if (route.query.user_id) {
		const uid = Number(route.query.user_id)
		if (!Number.isNaN(uid) && uid > 0) filter.user_id = uid
	}
	fetchData()
})
</script>

<template>
	<div class="page-table">
		<a-card :bordered="false" class="mb-4" :body-style="{ padding: '12px 16px' }">
			<FilterBar
				layout="grid"
				storage-key="admin-request-audit-logs"
				:chips="filterChips"
				:loading="loading"
				:snapshot="snapshotFilters"
				:restore="restoreFilters"
				@search="handleFilter"
				@reset="handleReset"
			>
				<!-- 统一栅格：时间/租户/模型为高频（primary），精确排查 ID 项跟随补满收起行 -->
				<template #default="{ apply }">
					<FilterItem :span="2" primary name="time">
						<ResponsiveRangePicker
							v-model="filter.date_range"
							show-time
							:shortcuts="quickDateRanges"
							shortcuts-position="bottom"
							@change="apply"
						>
							<template #prefix>
								<span class="fb-prefix">{{ $t('monitor.col.time') }}</span>
							</template>
						</ResponsiveRangePicker>
					</FilterItem>

					<FilterItem primary name="tenant_id" :mobile-span="2">
						<a-select
							v-model="filter.tenant_id"
							:options="tenantOptions"
							:placeholder="$t('channel.status.all')"
							allow-clear
							allow-search
							:filter-option="false"
							@search="fetchTenantOptions"
							@change="apply"
							@clear="apply"
						>
							<template #prefix>
								<span class="fb-prefix" :class="{ 'fb-prefix--active': filter.tenant_id !== null }">{{ $t('monitor.col.tenant') }}</span>
							</template>
						</a-select>
					</FilterItem>

					<FilterItem primary name="model" :mobile-span="2">
						<a-input
							v-model="filter.model"
							:placeholder="$t('security.requestAudit.modelPlaceholder')"
							allow-clear
							@keydown.enter="apply"
							@clear="apply"
						>
							<template #prefix>
								<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filter.model }">{{ $t('monitor.col.model') }}</span>
							</template>
						</a-input>
					</FilterItem>

					<FilterItem name="id">
						<a-input-number
							v-model="filter.id"
							:placeholder="$t('channel.list.idPlaceholder')"
							:min="1"
							allow-clear
							@keydown.enter="apply"
							@change="apply"
							@clear="apply"
						>
							<template #prefix>
								<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filter.id }">{{ $t('security.requestAudit.prefixLog') }}</span>
							</template>
						</a-input-number>
					</FilterItem>

					<FilterItem name="request_id" :mobile-span="2">
						<a-input
							v-model="filter.request_id"
							:placeholder="$t('security.requestAudit.pasteIdPlaceholder')"
							allow-clear
							@keydown.enter="apply"
							@clear="apply"
						>
							<template #prefix>
								<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filter.request_id }">{{ $t('security.requestAudit.prefixRequest') }}</span>
							</template>
						</a-input>
					</FilterItem>

					<FilterItem name="user_id">
						<a-input-number
							v-model="filter.user_id"
							:placeholder="$t('channel.list.idPlaceholder')"
							:min="1"
							allow-clear
							@keydown.enter="apply"
							@change="apply"
							@clear="apply"
						>
							<template #prefix>
								<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filter.user_id }">{{ $t('security.requestAudit.prefixUser') }}</span>
							</template>
						</a-input-number>
					</FilterItem>

					<FilterItem name="api_key_id">
						<a-input
							v-model="filter.api_key_id"
							:placeholder="$t('channel.list.idPlaceholder')"
							allow-clear
							@keydown.enter="apply"
							@clear="apply"
						>
							<template #prefix>
								<span class="fb-prefix" :class="{ 'fb-prefix--active': !!filter.api_key_id }">Key</span>
							</template>
						</a-input>
					</FilterItem>
				</template>
			</FilterBar>
		</a-card>

		<a-card :bordered="false" :body-style="{ padding: '8px 16px 14px' }">
			<div class="mb-2 flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-1)] pb-1.5">
				<span class="text-xs text-[var(--color-text-3)]">{{ $t('security.requestAudit.auditTitle') }}</span>
				<div class="flex items-center gap-0.5">
					<a-button
						type="text"
						size="small"
						class="!h-6 !px-2 !text-xs !text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]"
						:loading="loading"
						@click="handleRefresh"
					>
						<template #icon><IconSync /></template>
						{{ $t('security.common.refresh') }}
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
				card-title-key="path"
				card-subtitle-key="created_at"
				card-badge-key="status_code"
				:card-fields="['tenant_name', 'model_name', 'latency_ms', 'first_token_ms', 'client_ip']"
			/>
			<div class="table-footer">
				<TableStats :total="pagination.total" />
				<a-pagination
					v-model:current="pagination.current"
					v-model:page-size="pagination.pageSize"
					:total="pagination.total"
					:page-size-options="pagination.pageSizeOptions"
					show-page-size
					@change="fetchData"
					@page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchData() }"
				/>
			</div>
		</a-card>

		<a-drawer v-model:visible="showDetail" :width="640" :title="$t('security.requestAudit.detailTitle')">
			<a-spin :loading="detailLoading" class="w-full">
				<template v-if="detailRecord">
					<!-- 会话入口：跳转到该记录所在会话的完整对话视图 -->
					<div class="mb-4">
						<a-button size="small" @click="openConversation(detailRecord.id)">
							<template #icon><IconMessage /></template>
							{{ $t('security.requestAudit.viewConversation') }}
						</a-button>
					</div>
					<!-- 基础信息 -->
					<a-descriptions :column="1" bordered size="medium">
						<a-descriptions-item label="Request ID">{{ detailRecord.request_id }}</a-descriptions-item>
						<a-descriptions-item v-if="detailRecord.session_key" :label="$t('security.requestAudit.labelSessionKey')">
							<div class="session-key-row">
								<span class="session-key-text">{{ detailRecord.session_key }}</span>
								<a-button size="mini" type="text" @click="copySessionKey(detailRecord.session_key)"><template #icon><IconCopy /></template>{{ $t('security.common.copy') }}</a-button>
							</div>
						</a-descriptions-item>
						<a-descriptions-item :label="$t('security.requestAudit.labelTenantUserKey')">{{ detailRecord.tenant_id }} / {{ detailRecord.user_id }} / {{ detailRecord.api_key_id }}</a-descriptions-item>
						<a-descriptions-item :label="$t('security.common.labelMethod')">{{ detailRecord.method }}</a-descriptions-item>
						<a-descriptions-item :label="$t('security.common.colPath')">{{ detailRecord.path }}</a-descriptions-item>
						<a-descriptions-item :label="$t('monitor.col.model')">{{ detailRecord.model_name || '-' }}</a-descriptions-item>
						<a-descriptions-item v-if="detailRecord.query_params" :label="$t('security.requestAudit.labelQueryParams')">{{ detailRecord.query_params }}</a-descriptions-item>
						<a-descriptions-item :label="$t('security.common.labelStatusCode')">{{ detailRecord.status_code }}</a-descriptions-item>
						<a-descriptions-item :label="$t('security.requestAudit.colClientIp')">{{ detailRecord.client_ip }}</a-descriptions-item>
						<a-descriptions-item label="User-Agent">{{ detailRecord.user_agent }}</a-descriptions-item>
						<a-descriptions-item :label="$t('security.requestAudit.labelLatency')">{{ formatMs(detailRecord.latency_ms) }}</a-descriptions-item>
						<a-descriptions-item :label="$t('security.requestAudit.labelFirstTokenDetail')">{{ detailRecord.first_token_ms ? formatMs(detailRecord.first_token_ms) : '-' }}</a-descriptions-item>
						<a-descriptions-item :label="$t('security.requestAudit.colAuditLevel')">{{ auditLevelLabel[detailRecord.audit_level] || detailRecord.audit_level }}</a-descriptions-item>
						<a-descriptions-item :label="$t('monitor.col.time')">{{ detailRecord.created_at }}</a-descriptions-item>
					</a-descriptions>

					<!-- 请求规格 -->
					<div v-if="requestMetaEntries(detailRecord.request_meta).length" class="mt-4">
						<h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.requestAudit.requestSpec') }}</h4>
						<a-descriptions :column="2" bordered size="medium">
							<a-descriptions-item
								v-for="entry in requestMetaEntries(detailRecord.request_meta)"
								:key="entry.label"
								:label="entry.label"
							>
								{{ entry.value }}
							</a-descriptions-item>
						</a-descriptions>
					</div>

					<!-- 异步任务信息（紧跟基础信息） -->
					<div v-if="detailRecord.task_id" class="mt-4">
						<h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.requestAudit.taskSection') }}</h4>
						<a-descriptions :column="1" bordered size="medium">
							<a-descriptions-item :label="$t('security.requestAudit.labelTaskId')">
								<div style="display:flex;align-items:center;gap:8px">
									<span>{{ detailRecord.task_id }}</span>
									<a-button size="mini" type="text" @click="goToTask(detailRecord.task_id)"><template #icon><IconLaunch /></template>{{ $t('security.requestAudit.viewTask') }}</a-button>
								</div>
							</a-descriptions-item>
							<a-descriptions-item :label="$t('security.requestAudit.labelTaskStatus')">
								<Tag :color="taskStatusColor[detailRecord.task_status] || 'gray'" size="small">{{ taskStatusLabel[detailRecord.task_status] || detailRecord.task_status }}</Tag>
							</a-descriptions-item>
							<a-descriptions-item v-if="detailRecord.task_completed_at" :label="$t('security.requestAudit.labelCompletedAt')">{{ detailRecord.task_completed_at }}</a-descriptions-item>
						</a-descriptions>
						<div v-if="detailRecord.task_result" style="margin-top:12px">
							<h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.requestAudit.upstreamBody') }}</h4>
							<pre class="audit-body">{{ formatJson(detailRecord.task_result) }}</pre>
						</div>
						<div v-if="detailRecord.task_upstream_headers" style="margin-top:12px">
							<h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.requestAudit.upstreamHeaders') }}</h4>
							<pre class="audit-body">{{ formatJson(detailRecord.task_upstream_headers) }}</pre>
						</div>
					</div>

					<!-- 转发路径追踪 -->
					<ForwardingTracePanel v-if="detailRecord.forwarding_trace" :trace="detailRecord.forwarding_trace" />

					<!-- 请求/响应内容 -->
					<div v-if="detailRecord.request_body" class="mt-4">
						<h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.common.labelRequestBody') }}</h4>
						<pre class="audit-body">{{ formatJson(detailRecord.request_body) }}</pre>
					</div>
					<div v-if="detailRecord.response_body" class="mt-4">
						<h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.requestAudit.labelResponseBody') }}</h4>
						<pre class="audit-body">{{ formatJson(detailRecord.response_body) }}</pre>
					</div>
					<div v-if="detailRecord.request_headers" class="mt-4">
						<h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.requestAudit.labelRequestHeaders') }}</h4>
						<pre class="audit-body">{{ formatJson(detailRecord.request_headers) }}</pre>
					</div>
					<div v-if="detailRecord.response_headers" class="mt-4">
						<h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.requestAudit.labelResponseHeaders') }}</h4>
						<pre class="audit-body">{{ formatJson(detailRecord.response_headers) }}</pre>
					</div>
				</template>
			</a-spin>
		</a-drawer>

		<!-- 会话视图抽屉（完整对话还原） -->
		<ConversationDrawer
			v-model:visible="showConversation"
			:record-id="conversationAnchorId"
			@open-record="openRecordDetail"
		/>
	</div>
</template>

<style scoped>
/* 筛选栏样式统一由全局 .filter-bar / .filter-actions 提供（src/styles/components.css） */
.table-footer {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	padding-top: 16px;
}
/* 统计栏移入底部后，去掉全局样式的下边距，与分页栏垂直居中 */
.table-footer :deep(.table-stats) {
	margin-bottom: 0;
}
/* 会话键行：长键值换行展示，操作按钮不换行 */
.session-key-row {
	display: flex;
	align-items: center;
	gap: 4px;
	flex-wrap: wrap;
}
.session-key-text {
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
	font-size: 12px;
	word-break: break-all;
}
.audit-body {
	background: var(--color-fill-2, var(--color-fill-2));
	padding: 12px;
	border-radius: 6px;
	font-size: 12px;
	max-height: 400px;
	overflow: auto;
	white-space: pre-wrap;
	word-break: break-all;
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
}
</style>
