<script setup lang="ts">
import { ref, onMounted, computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NInput } from 'naive-ui'
import Icon from '@/components/common/Icon.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import request from '@/utils/request'
import { renderBadge, tableScrollX } from '@/utils/renderUtils'
import BaseSelect from '../../components/common/BaseSelect.vue'
import { tr } from '@/i18n'

const list = ref<any[]>([])
const loading = ref(false)
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

const filterUsername = ref('')
const filterIpAddress = ref('')
const filterSuccess = ref('')
const filterMethod = ref('')
const filterStartDate = ref('')
const filterEndDate = ref('')

onMounted(() => {
	fetchData()
})

async function fetchData() {
	loading.value = true
	try {
		const params: Record<string, any> = {
			page: page.value,
			page_size: pageSize.value,
		}
		if (filterUsername.value) params.username = filterUsername.value
		if (filterIpAddress.value) params.ip_address = filterIpAddress.value
		if (filterSuccess.value !== '') params.success = filterSuccess.value === 'true'
		if (filterMethod.value) params.login_method = filterMethod.value
		if (filterStartDate.value) params.start_time = filterStartDate.value
		if (filterEndDate.value) params.end_time = filterEndDate.value

		const res = await request.get('/tenant/security/login-history', { params })
		const raw = res.data?.data
		list.value = raw?.list || []
		total.value = raw?.total || 0
	} catch {
		list.value = []
	} finally {
		loading.value = false
	}
}

function applyFilters() {
	page.value = 1
	fetchData()
}

function resetFilters() {
	filterUsername.value = ''
	filterIpAddress.value = ''
	filterSuccess.value = ''
	filterMethod.value = ''
	filterStartDate.value = ''
	filterEndDate.value = ''
	page.value = 1
	fetchData()
}

const methodBadge: Record<string, string> = {
	password: 'badge-primary',
	totp: 'badge-success',
	sso: 'badge-purple',
}

const methodLabel: Record<string, string> = {
	password: tr('settings.loginHistory.methodPassword'),
	totp: tr('settings.loginHistory.methodTotp'),
	sso: tr('settings.loginHistory.methodSso'),
}

// NDataTable 列定义
const columns = computed<DataTableColumns<any>>(() => [
	{
		title: tr('settings.loginHistory.colTime'),
		key: 'created_at',
		width: 170,
		render: (row) => h('span', { class: 'whitespace-nowrap' }, row.created_at),
	},
	{
		title: tr('settings.loginHistory.colUser'),
		key: 'user',
		width: 140,
		render: (row) =>
			h('div', {}, [
				row.display_name || row.username || '-',
				row.display_name && row.username ? h('div', { class: 'text-xs text-ink-3' }, row.username) : null,
			]),
	},
	{
		title: tr('settings.loginHistory.colMethod'),
		key: 'login_method',
		width: 120,
		render: (row) => renderBadge(row.login_method, methodLabel, methodBadge),
	},
	{
		title: tr('settings.loginHistory.colIp'),
		key: 'ip_address',
		width: 150,
		render: (row) => h('span', { class: 'font-mono text-sm' }, row.ip_address),
	},
	{
		title: tr('settings.loginHistory.colDevice'),
		key: 'user_agent',
		width: 240,
		render: (row) =>
			h('span', { class: 'max-w-[200px] truncate block text-ink-3', title: row.user_agent }, row.user_agent),
	},
	{
		title: tr('settings.loginHistory.colStatus'),
		key: 'success',
		width: 100,
		render: (row) =>
			row.success
				? renderBadge('ok', { ok: tr('settings.loginHistory.statusSuccess') }, { ok: 'badge-success' })
				: renderBadge('fail', { fail: tr('settings.loginHistory.statusFail') }, { fail: 'badge-danger' }),
	},
	{
		title: tr('settings.loginHistory.colFailReason'),
		key: 'fail_reason',
		width: 180,
		render: (row) => h('span', { class: 'text-ink-3' }, row.fail_reason || '-'),
	},
])

function handlePageSizeChange() {
	page.value = 1
	fetchData()
}
</script>

<template>
	<div class="viewport-table-page">
		<div class="page-header">
			<h1 class="page-title">{{ $t('route.loginHistory.title') }}</h1>
			<p class="page-description">{{ $t('settings.loginHistory.description') }}</p>
		</div>

		<!-- Filters -->
		<div class="card mb-6">
			<div class="card-body">
				<div class="flex flex-wrap items-end justify-between gap-4">
					<div class="flex flex-1 flex-wrap items-end gap-4">
						<div class="w-full sm:w-auto sm:min-w-[120px]">
							<label class="input-label">{{ $t('settings.loginHistory.filterUsername') }}</label>
							<n-input
								v-model:value="filterUsername"
								type="text"
								:placeholder="$t('settings.loginHistory.usernamePlaceholder')"
								@keyup.enter="applyFilters"
							/>
						</div>
						<div class="w-full sm:w-auto sm:min-w-[140px]">
							<label class="input-label">{{ $t('settings.loginHistory.filterIp') }}</label>
							<n-input
								v-model:value="filterIpAddress"
								type="text"
								:placeholder="$t('settings.loginHistory.ipPlaceholder')"
								@keyup.enter="applyFilters"
							/>
						</div>
						<div class="w-full sm:w-auto sm:min-w-[100px]">
							<label class="input-label">{{ $t('settings.loginHistory.filterStatus') }}</label>
							<BaseSelect v-model="filterSuccess" :options="[{value:'',label:$t('settings.loginHistory.all')},{value:'true',label:$t('settings.loginHistory.statusSuccess')},{value:'false',label:$t('settings.loginHistory.statusFail')}]" />
						</div>
						<div class="w-full sm:w-auto sm:min-w-[100px]">
							<label class="input-label">{{ $t('settings.loginHistory.colMethod') }}</label>
							<BaseSelect v-model="filterMethod" :options="[{value:'',label:$t('settings.loginHistory.all')},{value:'password',label:$t('settings.loginHistory.methodPassword')},{value:'totp',label:$t('settings.loginHistory.methodTotp')},{value:'sso',label:$t('settings.loginHistory.methodSso')}]" />
						</div>
						<div class="w-full sm:w-auto sm:min-w-[140px]">
							<label class="input-label">{{ $t('settings.loginHistory.startDate') }}</label>
							<input v-model="filterStartDate" type="date" class="input" />
						</div>
						<div class="w-full sm:w-auto sm:min-w-[140px]">
							<label class="input-label">{{ $t('settings.loginHistory.endDate') }}</label>
							<input v-model="filterEndDate" type="date" class="input" />
						</div>
					</div>
					<div class="flex items-center gap-2">
						<button class="btn btn-secondary" @click="applyFilters">
							<Icon name="search" size="sm" />
							{{ $t('layout.filter.search') }}
						</button>
						<button class="btn btn-ghost" @click="resetFilters">{{ $t('layout.filter.reset') }}</button>
					</div>
				</div>
			</div>
		</div>

		<!-- Table -->
		<div class="viewport-table-panel">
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
				:data="list"
				:row-key="(row: any) => row.id"
				card-title-key="user"
				card-badge-key="success"
				card-subtitle-key="created_at"
				:card-fields="['login_method', 'ip_address', { key: 'user_agent', full: true }, { key: 'fail_reason', full: true }]"
				@update:page="fetchData"
				@update:page-size="handlePageSizeChange"
			>
				<template #empty>
					<div class="empty-state">
						<Icon name="shield" size="xl" class="empty-state-icon" />
						<p class="empty-state-title">{{ $t('settings.loginHistory.emptyTitle') }}</p>
						<p class="empty-state-description">{{ $t('settings.loginHistory.emptyDesc') }}</p>
					</div>
				</template>
			</ResponsiveDataTable>
		</div>
	</div>
</template>
