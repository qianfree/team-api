<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import { Message, Modal, Tag } from '@arco-design/web-vue'
import { IconSearch, IconRefresh, IconDelete } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { formatDateTime } from '@/utils/format'
import { hasPermission } from '@/utils/permission'

const loading = ref(false)
const data = ref<any[]>([])
const total = ref(0)
const pagination = reactive({ current: 1, pageSize: 20 })

const filterMode = ref('')
const filterBlocked = ref('')
const filterTenantId = ref<number | undefined>(undefined)
const filterDateRange = ref<string[]>([])
const filterKeyword = ref('')

// Tenant selector
const tenantOptions = ref<{ value: number; label: string }[]>([])
const tenantLoading = ref(false)
const tenantKeyword = ref('')
const tenantPage = ref(1)
const tenantHasMore = ref(false)
let tenantSearchTimer: ReturnType<typeof setTimeout> | null = null

async function fetchTenantOptions(reset = true) {
	tenantLoading.value = true
	try {
		const params: any = { page: tenantPage.value, page_size: 20 }
		if (tenantKeyword.value) params.keyword = tenantKeyword.value
		const res = await request.get('/admin/tenants/select', { params })
		const d = res.data?.data
		const list: { id: number; name: string; code: string }[] = d?.list || []
		const items = list.map(t => ({ value: t.id, label: `${t.name} (${t.code})` }))
		if (reset) {
			tenantOptions.value = items
		} else {
			tenantOptions.value = [...tenantOptions.value, ...items]
		}
		tenantHasMore.value = tenantOptions.value.length < (d?.total || 0)
	} catch {
		// ignore
	} finally {
		tenantLoading.value = false
	}
}

function handleTenantSearch(val: string) {
	if (tenantSearchTimer) clearTimeout(tenantSearchTimer)
	tenantSearchTimer = setTimeout(() => {
		tenantKeyword.value = val
		tenantPage.value = 1
		fetchTenantOptions(true)
	}, 300)
}

function handleTenantScrollReachEdge(e: Event) {
	if (!tenantHasMore.value || tenantLoading.value) return
	const el = e.target as HTMLElement
	if (el.scrollHeight - el.scrollTop - el.clientHeight < 30) {
		tenantPage.value++
		fetchTenantOptions(false)
	}
}

function openTenantDropdown() {
	if (tenantOptions.value.length === 0) {
		tenantKeyword.value = ''
		tenantPage.value = 1
		fetchTenantOptions(true)
	}
}

const modeColorMap: Record<string, string> = {
	log: 'arcoblue',
	replace: 'orange',
	block: 'red',
}
const modeLabelMap: Record<string, string> = {
	log: tr('monitor.content.mode.log'),
	replace: tr('monitor.content.mode.replace'),
	block: tr('monitor.content.mode.block'),
}

const columns: TableColumnData[] = [
	{ title: 'ID', dataIndex: 'id', width: 60 },
	{
		title: tr('monitor.content.colMode'),
		dataIndex: 'filter_mode',
		width: 90,
		render: ({ record }: any) => {
			const mode = record.filter_mode
			return h(Tag, { color: modeColorMap[mode] || 'gray' }, () => modeLabelMap[mode] || mode)
		},
	},
	{
		title: tr('monitor.content.colBlocked'),
		dataIndex: 'blocked',
		width: 90,
		render: ({ record }: any) => {
			return record.blocked
				? h(Tag, { color: 'red' }, () => tr('monitor.content.blocked'))
				: h(Tag, { color: 'green' }, () => tr('monitor.content.passed'))
		},
	},
	{
		title: tr('monitor.col.tenant'),
		dataIndex: 'tenant_name',
		width: 120,
		ellipsis: true,
		tooltip: true,
	},
	{
		title: tr('monitor.content.colUser'),
		dataIndex: 'user_name',
		width: 110,
		ellipsis: true,
		tooltip: true,
	},
	{
		title: tr('monitor.content.colProject'),
		dataIndex: 'project_name',
		width: 110,
		ellipsis: true,
		tooltip: true,
	},
	{
		title: 'API Key',
		dataIndex: 'api_key_name',
		width: 120,
		ellipsis: true,
		tooltip: true,
	},
	{ title: tr('monitor.col.method'), dataIndex: 'method', width: 80 },
	{
		title: tr('monitor.col.path'),
		dataIndex: 'path',
		width: 200,
		ellipsis: true,
		tooltip: true,
	},
	{
		title: tr('monitor.content.colMatched'),
		dataIndex: 'matched_words',
		width: 250,
		render: ({ record }: any) => {
			let words: string[] = []
			if (typeof record.matched_words === 'string') {
				try { words = JSON.parse(record.matched_words) } catch { words = [record.matched_words] }
			} else if (Array.isArray(record.matched_words)) {
				words = record.matched_words
			}
			return h('div', { style: 'display:flex;flex-wrap:wrap;gap:4px' },
				words.map((w: string) => h(Tag, { color: 'red', size: 'small' }, () => w))
			)
		},
	},
	{ title: tr('monitor.content.colClientIp'), dataIndex: 'client_ip', width: 130 },
	{
		title: tr('monitor.col.time'),
		dataIndex: 'created_at',
		width: 160,
		render: ({ record }: any) => {
			if (!record.created_at) return '-'
			return formatDateTime(record.created_at)
		},
	},
]

async function fetchData() {
	loading.value = true
	try {
		const params: any = {
			page: pagination.current,
			page_size: pagination.pageSize,
		}
		if (filterMode.value) params.mode = filterMode.value
		if (filterBlocked.value) params.blocked = filterBlocked.value
		if (filterTenantId.value) params.tenant_id = filterTenantId.value
		if (filterKeyword.value) params.keyword = filterKeyword.value
		if (filterDateRange.value?.length === 2) {
			params.start_date = filterDateRange.value[0]
			params.end_date = filterDateRange.value[1]
		}
		const res: any = await request.get('/admin/audit/content-filter-logs', { params })
		const d = res.data?.data || res.data
		data.value = d?.list || []
		total.value = d?.total || 0
	} catch {
		data.value = []
		total.value = 0
	} finally {
		loading.value = false
	}
}

function handlePageChange(page: number) {
	pagination.current = page
	fetchData()
}

function handlePageSizeChange(pageSize: number) {
	pagination.pageSize = pageSize
	pagination.current = 1
	fetchData()
}

function handleSearch() {
	pagination.current = 1
	fetchData()
}

function handleReset() {
	filterMode.value = ''
	filterBlocked.value = ''
	filterTenantId.value = undefined
	filterDateRange.value = []
	filterKeyword.value = ''
	pagination.current = 1
	fetchData()
}

// 清空全部拦截日志（硬删除）：日志大量堆积时快速释放数据库空间，需二次确认。
function clearLogs() {
	Modal.confirm({
		title: tr('monitor.content.clearTitle'),
		content: tr('monitor.content.clearContent'),
		okText: tr('monitor.action.clear'),
		okButtonProps: { status: 'danger' },
		cancelText: tr('common.action.cancel'),
		onOk: async () => {
			try {
				await request.delete('/admin/audit/content-filter-logs/clear')
				Message.success(tr('monitor.content.cleared'))
				pagination.current = 1
				fetchData()
			} catch {
				// error auto-shown by Axios interceptor
			}
		},
	})
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminContentFilterLogs' })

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
	fetchData()
})
</script>

<template>
	<div class="page-table">
		<PageHeader :title="$t('monitor.content.pageTitle')" :description="$t('monitor.content.desc')">
			<template #actions>
				<a-button v-if="hasPermission('audit:clear')" status="danger" @click="clearLogs">
					<template #icon><IconDelete /></template>
					{{ $t('monitor.chErrors.clearBtn') }}
				</a-button>
			</template>
		</PageHeader>

		<a-card :bordered="false" class="mb-4">
			<div class="filter-bar">
				<a-select v-model="filterMode" :placeholder="$t('monitor.content.colMode')" allow-clear style="width: 130px">
					<a-option value="log">{{ $t('monitor.content.mode.log') }}</a-option>
					<a-option value="replace">{{ $t('monitor.content.mode.replace') }}</a-option>
					<a-option value="block">{{ $t('monitor.content.mode.block') }}</a-option>
				</a-select>
				<a-select v-model="filterBlocked" :placeholder="$t('monitor.content.filterBlocked')" allow-clear style="width: 130px">
					<a-option value="true">{{ $t('monitor.content.blocked') }}</a-option>
					<a-option value="false">{{ $t('monitor.content.notBlocked') }}</a-option>
				</a-select>
				<a-select
					v-model="filterTenantId"
					:options="tenantOptions"
					:loading="tenantLoading"
					:placeholder="$t('monitor.content.selectTenant')"
					allow-search
					allow-clear
					:filter-option="false"
					style="width: 200px"
					@search="handleTenantSearch"
					@dropdown-scroll-reach-edge="handleTenantScrollReachEdge"
					@popup-visible-change="(visible: boolean) => { if (visible) openTenantDropdown() }"
				/>
					<ResponsiveRangePicker v-model="filterDateRange" style="width: 260px" />
				<a-input v-model="filterKeyword" :placeholder="$t('monitor.content.searchPlaceholder')" allow-clear style="width: 200px" @keydown.enter="handleSearch" />
				<div class="filter-actions">
					<a-button type="primary" @click="handleSearch"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</a-button>
					<a-button @click="handleReset"><template #icon><IconRefresh /></template>{{ $t('monitor.action.reset') }}</a-button>
				</div>
			</div>
		</a-card>

		<a-card :bordered="false">
			<ResponsiveTable
				:data="data"
				:columns="columns"
				:loading="loading"
				row-key="id"
				card-title-key="user_name"
				card-subtitle-key="tenant_name"
				card-badge-key="blocked"
				:card-fields="[
					'filter_mode',
					'method',
					'client_ip',
					'created_at',
					{ key: 'path', full: true },
					{ key: 'matched_words', full: true },
				]"
			/>
			<div class="table-footer">
				<TableStats :total="total" />
				<a-pagination
					v-model:current="pagination.current"
					v-model:page-size="pagination.pageSize"
					:total="total"
					:page-size-options="[10, 20, 50]"
					show-page-size
					@change="handlePageChange"
					@page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchData() }"
				/>
			</div>
		</a-card>
	</div>
</template>

<style scoped>
.mb-4 {
	margin-bottom: 16px;
}
</style>
