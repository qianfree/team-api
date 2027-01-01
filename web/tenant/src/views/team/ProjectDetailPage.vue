<script setup lang="ts">
import { ref, reactive, computed, onMounted, onBeforeUnmount, inject, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NButton, NDropdown, NTag } from 'naive-ui'
import { renderBadge, formatDate, formatTokens, formatMs, tableScrollX } from '@/utils/renderUtils'
import { useRoute, useRouter } from 'vue-router'
import BaseModal from '@/components/common/BaseModal.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import ApiKeyEditModal from '@/components/common/ApiKeyEditModal.vue'
import type { ApiKeyData } from '@/components/common/ApiKeyEditModal.vue'
import Icon from '@/components/common/Icon.vue'
import request from '@/utils/request'
import { toast } from '@/utils/toast'
import { useConfirm } from '@/composables/useConfirm'
import { formatBilling } from '@/composables/useCurrency'
import { tr } from '@/i18n'

const { confirm } = useConfirm()

const route = useRoute()
const router = useRouter()
const projectId = computed(() => Number(route.params.id))

// 注入返回按钮注册方法
const registerBackButton = inject<(config: { title: string; handler: () => void }) => void>('registerBackButton')
const unregisterBackButton = inject<() => void>('unregisterBackButton')

// Project info
interface Project {
	id: number
	name: string
	description: string
	status: string
	budget: string | null
	created_by: number
	created_at: string
	updated_at: string
	active_keys: number
	total_keys: number
	month_cost: number
	budget_used: number
	month_requests: number
}
const project = ref<Partial<Project>>({})
const loading = ref(false)

// Tabs
const activeTab = ref<'overview' | 'keys' | 'usage'>('overview')

// Edit form
const editForm = reactive({
	name: '',
	description: '',
	budget: '',
})
const editLoading = ref(false)

// API Keys
interface ApiKey {
	id: number
	name: string
	key_prefix: string
	key_masked: string
	scope: string
	model_count: number
	status: string
	expires_at: string | null
	rate_limit_qps: number | null
	rate_limit_concurrency: number | null
	ip_whitelist: string[] | null
	total_quota: number | null
	used_quota: number | null
	created_at: string
}
const keys = ref<ApiKey[]>([])
const keysLoading = ref(false)
const keysPage = ref(1)
const keysPageSize = ref(20)
const keysTotal = ref(0)

// 密钥有效性筛选：默认仅展示可用密钥（与个人 API 密钥页同口径）
const validityFilter = ref('valid')
const validityOptions = [
	{ label: tr('team.projectDetail.validOnly'), key: 'valid' },
	{ label: tr('team.projectDetail.validAll'), key: 'all' },
	{ label: tr('team.projectDetail.validInvalidOnly'), key: 'invalid' },
]
const currentValidityLabel = computed(
	() => validityOptions.find((o) => o.key === validityFilter.value)?.label ?? tr('team.projectDetail.validOnly'),
)

function handleValiditySelect(key: string | number) {
	validityFilter.value = String(key)
	keysPage.value = 1
	fetchKeys()
}

// Key modals (shared component)
const showCreateModal = ref(false)
const showEditModal = ref(false)
const editingKey = ref<ApiKeyData | null>(null)

// Model scope modal
const showScopeModal = ref(false)
const scopeModalTitle = ref('')
const scopeModalModels = ref<string[]>([])
const scopeModalLoading = ref(false)

async function openScopeModal(keyId: number, keyName: string) {
	scopeModalTitle.value = tr('team.projectDetail.scopeTitle', { name: keyName })
	scopeModalModels.value = []
	scopeModalLoading.value = true
	showScopeModal.value = true
	try {
		const res: any = await request.get(`/tenant/api-keys/${keyId}/model-scopes`)
		scopeModalModels.value = res.data?.data?.model_names || []
	} catch {
		scopeModalModels.value = []
	} finally {
		scopeModalLoading.value = false
	}
}

onMounted(() => {
	// 注册返回按钮
	if (registerBackButton) {
		registerBackButton({
			title: tr('team.projectDetail.backToList'),
			handler: () => router.push('/tenant/projects'),
		})
	}

	fetchProject()
})

onBeforeUnmount(() => {
	// 取消注册返回按钮
	if (unregisterBackButton) {
		unregisterBackButton()
	}
})

// Usage stats
const usageStats = ref<any>(null)
const usageLoading = ref(false)

// Usage logs
const usageLogs = ref<any[]>([])
const usageLogsLoading = ref(false)
const usageLogsPage = ref(1)
const usageLogsPageSize = ref(20)
const usageLogsTotal = ref(0)

const statusBadgeClasses: Record<string, string> = {
	active: 'badge-success',
	archived: 'badge-gray',
	budget_exhausted: 'badge-danger',
}
const statusLabels: Record<string, string> = {
	active: tr('team.projectStatus.active'),
	archived: tr('team.projectStatus.archived'),
	budget_exhausted: tr('team.projectStatus.budget_exhausted'),
}
const keyStatusBadgeClass: Record<string, string> = {
	active: 'badge-success',
	disabled: 'badge-gray',
	revoked: 'badge-danger',
	expired: 'badge-warning',
}
const keyStatusLabel: Record<string, string> = {
	active: tr('team.keyStatus.active'),
	disabled: tr('team.keyStatus.disabled'),
	revoked: tr('team.keyStatus.revoked'),
	expired: tr('team.keyStatus.expired'),
}

// 已过期的密钥 status 仍为 active，展示时按 expires_at 归一为"已过期"
function displayStatus(key: ApiKey): string {
	if (key.status === 'active' && key.expires_at && new Date(key.expires_at).getTime() < Date.now()) {
		return 'expired'
	}
	return key.status
}
const relayModeLabel: Record<string, string> = {
	'chat': tr('team.relayMode.chat'),
	'embedding': tr('team.relayMode.embedding'),
	'image': tr('team.relayMode.image'),
	'audio-speech': tr('team.relayMode.audio-speech'),
	'audio-transcription': tr('team.relayMode.audio-transcription'),
	'rerank': tr('team.relayMode.rerank'),
}

const budgetUsage = computed(() => {
	const budget = project.value.budget ? Number(project.value.budget) : 0
	if (!budget || budget <= 0) return 0
	// 必须用 budget_used（累计实扣，与 CheckProjectBudget 同源），不能用 month_cost：
	// 后者是「本月」「列表价」，拿它除以「累计」预算得到的百分比没有意义，
	// 会出现页面显示 20%、项目其实已因超预算被停用的错位。
	const cost = project.value.budget_used || 0
	return Math.min(Math.round((cost / budget) * 10000) / 100, 100)
})

const budgetColor = computed(() => {
	const pct = budgetUsage.value
	if (pct >= 90) return 'text-red-600'
	if (pct >= 70) return 'text-amber-600'
	return 'text-emerald-600'
})

async function fetchProject() {
	loading.value = true
	try {
		const res: any = await request.get(`/tenant/projects/${projectId.value}`)
		const raw = res.data?.data
		const data = raw?.data || raw
		if (data) {
			project.value = data
			editForm.name = data.name || ''
			editForm.description = data.description || ''
			editForm.budget = data.budget ? String(data.budget) : ''
		}
	} catch {
		router.push('/tenant/projects')
	} finally {
		loading.value = false
	}
}

async function handleSave() {
	if (!editForm.name.trim()) return
	editLoading.value = true
	try {
		const data: any = { name: editForm.name, description: editForm.description }
		if (editForm.budget && Number(editForm.budget) > 0) {
			data.budget = Number(editForm.budget)
		} else {
			data.budget = 0
		}
		await request.put(`/tenant/projects/${projectId.value}`, data)
		toast.success(tr('team.projectDetail.saveSuccess'))
		fetchProject()
	} catch {
	} finally {
		editLoading.value = false
	}
}

// === Keys ===
async function fetchKeys() {
	keysLoading.value = true
	try {
		const res: any = await request.get(`/tenant/projects/${projectId.value}/api-keys`, {
			params: { page: keysPage.value, page_size: keysPageSize.value, validity: validityFilter.value },
		})
		const raw = res.data?.data
		keys.value = Array.isArray(raw) ? raw : (raw?.data || raw?.list || [])
		keysTotal.value = raw?.total || 0
	} catch {
		keys.value = []
	} finally {
		keysLoading.value = false
	}
}

function openEditModal(key: ApiKey) {
	editingKey.value = {
		id: key.id,
		name: key.name,
		expires_at: key.expires_at,
		rate_limit_qps: key.rate_limit_qps,
		rate_limit_concurrency: key.rate_limit_concurrency,
		ip_whitelist: key.ip_whitelist || [],
		total_quota: key.total_quota,
		used_quota: key.used_quota,
	}
	showEditModal.value = true
}

function formatKeyLimit(value: number | null | undefined): string {
	if (value === null || value === undefined) return tr('team.projectDetail.limitDefault')
	if (value <= 0) return tr('team.projectDetail.limitUnlimited')
	return String(value)
}

// 复制 API Key 明文（与个人 API 密钥页同款交互）
const copyingKeyId = ref<number | null>(null)

async function copyKey(keyId: number) {
	if (copyingKeyId.value !== null) return

	copyingKeyId.value = keyId
	try {
		const res: any = await request.get(`/tenant/api-keys/${keyId}/value`)
		const plainKey = res.data?.data?.key
		if (typeof plainKey !== 'string' || plainKey.length === 0) {
			toast.error(tr('team.projectDetail.keyFetchFailed'))
			return
		}

		try {
			await navigator.clipboard.writeText(plainKey)
			toast.success(tr('team.projectDetail.keyCopied'))
		} catch {
			toast.error(tr('team.projectDetail.keyCopyFailed'))
		}
	} catch {
		// 请求错误由统一拦截器提示。
	} finally {
		copyingKeyId.value = null
	}
}

// Key 额度展示（bil 层，本位币直显）
function formatKeyQuota(key: ApiKey): string {
	const used = key.used_quota || 0
	if (!key.total_quota || key.total_quota <= 0) return `${formatBilling(used, 2)} / ${tr('team.projectDetail.limitUnlimited')}`
	return `${formatBilling(used, 2)} / ${formatBilling(key.total_quota, 2)}`
}

async function deleteKey(keyId: number) {
	if (!await confirm({ message: tr('team.projectDetail.disableConfirm'), confirmText: tr('team.projectDetail.disableConfirmText'), danger: true })) return
	try {
		await request.delete(`/tenant/projects/${projectId.value}/api-keys/${keyId}`)
		fetchKeys()
	} catch {
	}
}

// === Usage ===
async function fetchUsageStats() {
	usageLoading.value = true
	try {
		const res: any = await request.get(`/tenant/projects/${projectId.value}/usage-stats`)
		usageStats.value = res.data?.data || null
	} catch {
		usageStats.value = null
	} finally {
		usageLoading.value = false
	}
}

async function fetchUsageLogs() {
	usageLogsLoading.value = true
	try {
		const res: any = await request.get(`/tenant/projects/${projectId.value}/usage-logs`, {
			params: { page: usageLogsPage.value, page_size: usageLogsPageSize.value },
		})
		const raw = res.data?.data
		usageLogs.value = Array.isArray(raw) ? raw : (raw?.list || [])
		usageLogsTotal.value = raw?.total || 0
	} catch {
		usageLogs.value = []
	} finally {
		usageLogsLoading.value = false
	}
}

// 金额格式化统一走本位币（formatBilling 内部读取响应式 displayCurrency，配置变化自动重渲染）
function formatCost(n: number): string {
	return formatBilling(n, 4)
}

function switchTab(tab: 'overview' | 'keys' | 'usage') {
	activeTab.value = tab
	if (tab === 'keys') fetchKeys()
	if (tab === 'usage') {
		fetchUsageStats()
		fetchUsageLogs()
	}
}

// 密钥分页：pageSize 变化回第 1 页并刷新
function handleKeysPageSizeChange() {
	keysPage.value = 1
	fetchKeys()
}

// 用量日志分页：pageSize 变化回第 1 页并刷新
function handleUsageLogsPageSizeChange() {
	usageLogsPage.value = 1
	fetchUsageLogs()
}

// API 密钥表列定义
const keysColumns = computed<DataTableColumns<ApiKey>>(() => [
	{
		title: tr('team.projectDetail.colName'),
		key: 'name',
		width: 140,
		render: (row) => h('span', { class: 'font-medium text-ink' }, row.name),
	},
	{
		title: tr('team.projectDetail.colApiKey'),
		key: 'key_masked',
		width: 170,
		render: (row) =>
			h('div', { class: 'inline-flex items-center gap-1.5' }, [
				h('span', { class: 'code' }, row.key_masked || `${row.key_prefix}...`),
				h(
					'button',
					{
						type: 'button',
						class:
							'inline-flex h-7 w-7 flex-none cursor-pointer items-center justify-center rounded-md text-ink-3 transition-colors hover:bg-surface-3 hover:text-primary-600 focus:outline-none focus:ring-2 focus:ring-primary-500/40 disabled:cursor-not-allowed disabled:opacity-50',
						disabled: copyingKeyId.value !== null,
						title: copyingKeyId.value === row.id ? tr('team.projectDetail.copyCopying') : tr('team.projectDetail.copyKeyTitle'),
						onClick: () => copyKey(row.id),
					},
					copyingKeyId.value === row.id
						? h('span', { class: 'spinner h-3.5 w-3.5 border-primary-500' })
						: h(Icon, { name: 'copy', size: 'xs' })
				),
			]),
	},
	{
		title: tr('team.projectDetail.colScope'),
		key: 'scope',
		width: 160,
		render: (row) =>
			row.model_count > 0
				? h(
						NButton,
						{ text: true, type: 'primary', size: 'small', onClick: () => openScopeModal(row.id, row.name) },
						{ default: () => tr('team.projectDetail.modelCount', { n: row.model_count }) }
				  )
				: h('span', { class: 'badge badge-gray' }, tr('team.projectDetail.modelsUnlimited')),
	},
	{
		title: tr('team.projectDetail.colLimits'),
		key: 'limit',
		width: 200,
		render: (row) =>
			h('div', { class: 'space-y-1 text-xs text-ink-3' }, [
				h('div', { class: 'flex items-center gap-3 whitespace-nowrap' }, [
					h('span', {}, tr('team.projectDetail.qpsLabel', { value: formatKeyLimit(row.rate_limit_qps) })),
					h('span', {}, tr('team.projectDetail.concurrencyLabel', { value: formatKeyLimit(row.rate_limit_concurrency) })),
				]),
				h('div', {}, tr('team.projectDetail.quotaLabel', { value: formatKeyQuota(row) })),
				// 仅配置了 IP 白名单时才显示该行
				...(row.ip_whitelist?.length ? [h('div', {}, tr('team.projectDetail.ipCountLabel', { n: row.ip_whitelist.length }))] : []),
			]),
	},
	{
		title: tr('team.projectDetail.colStatus'),
		key: 'status',
		width: 90,
		render: (row) => renderBadge(displayStatus(row), keyStatusLabel, keyStatusBadgeClass),
	},
	{
		title: tr('team.projectDetail.colExpiresAt'),
		key: 'expires_at',
		width: 160,
		render: (row) =>
			h(
				'span',
				{ class: 'text-xs text-ink-3' },
				row.expires_at ? String(row.expires_at).replace('T', ' ').substring(0, 16) : tr('team.projectDetail.neverExpires')
			),
	},
	{
		title: tr('team.projectDetail.colCreatedAt'),
		key: 'created_at',
		width: 160,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, formatDate(row.created_at)),
	},
	{
		title: tr('team.projectDetail.colActions'),
		key: 'actions',
		width: 120,
		align: 'right',
		render: (row) => {
			if (row.status === 'active') {
				return h('div', { class: 'flex items-center justify-end gap-1' }, [
					h(
						NButton,
						{ text: true, size: 'small', onClick: () => openEditModal(row) },
						{ default: () => [h(Icon, { name: 'edit', size: 'xs' }), ` ${tr('team.common.edit')}`] }
					),
					h(
						NButton,
						{ text: true, size: 'small', type: 'error', onClick: () => deleteKey(row.id) },
						{ default: () => [h(Icon, { name: 'trash', size: 'xs' }), ` ${tr('team.projectDetail.disable')}`] }
					),
				])
			}
			return h('span', { class: 'text-xs text-ink-3' }, keyStatusLabel[row.status] || tr('team.keyStatus.disabled'))
		},
	},
])

// 用量日志表列定义
const usageLogsColumns = computed<DataTableColumns<any>>(() => [
	{
		title: tr('team.projectDetail.colModel'),
		key: 'model_name',
		width: 160,
		render: (row) => h('span', { class: 'code text-xs' }, row.model_name),
	},
	{
		title: tr('team.projectDetail.colType'),
		key: 'relay_mode',
		width: 120,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, relayModeLabel[row.relay_mode] || row.relay_mode),
	},
	{
		title: tr('team.projectDetail.colInput'),
		key: 'input_tokens',
		width: 120,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, formatTokens(row.input_tokens || 0)),
	},
	{
		title: tr('team.projectDetail.colOutput'),
		key: 'output_tokens',
		width: 120,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, formatTokens(row.output_tokens || 0)),
	},
	{
		title: tr('team.projectDetail.colCost'),
		key: 'total_cost',
		width: 120,
		render: (row) => h('span', { class: 'text-xs font-medium' }, formatCost(row.total_cost || 0)),
	},
	{
		title: tr('team.projectDetail.colLatency'),
		key: 'latency_ms',
		width: 110,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, formatMs(row.latency_ms)),
	},
	{
		title: tr('team.projectDetail.colStatus'),
		key: 'status',
		width: 100,
		render: (row) =>
			h(
				NTag,
				{ size: 'small', type: row.status === 'success' ? 'success' : 'error' },
				{ default: () => (row.status === 'success' ? tr('team.projectDetail.statusSuccess') : tr('team.projectDetail.statusFail')) }
			),
	},
	{
		title: tr('team.projectDetail.colTime'),
		key: 'created_at',
		width: 170,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, formatDate(row.created_at)),
	},
])
</script>

<template>
	<div class="space-y-6">
		<!-- Breadcrumb -->
		<div class="flex items-center gap-2 text-sm text-ink-3">
			<button class="hover:text-primary-600 transition-colors" @click="router.push('/tenant/projects')">
				{{ $t('route.projects.title') }}
			</button>
			<Icon name="chevronRight" size="xs" />
			<span class="text-ink font-medium">{{ project.name || $t('layout.common.loading') }}</span>
		</div>

		<div v-if="loading" class="flex justify-center py-12">
			<div class="spinner h-6 w-6 text-primary-500"></div>
		</div>

		<template v-else>
			<!-- Project Header Card -->
			<div class="card">
				<div class="card-body">
					<div class="flex flex-col sm:flex-row sm:items-start justify-between gap-4">
						<div class="flex-1 min-w-0">
							<div class="flex items-center gap-3 mb-1">
								<h1 class="text-xl font-bold text-ink truncate">{{ project.name }}</h1>
								<span class="badge flex-shrink-0" :class="statusBadgeClasses[project.status || ''] || 'badge-gray'">
									{{ statusLabels[project.status || ''] || project.status }}
								</span>
							</div>
							<p class="text-sm text-ink-3">{{ project.description || $t('team.projectDetail.descriptionEmpty') }}</p>
						</div>
						<div class="flex items-center gap-2 flex-shrink-0">
							<button v-if="project.status === 'active'" class="btn btn-secondary btn-sm" @click="showCreateModal = true">
								<Icon name="plus" size="xs" />
								{{ $t('team.projectDetail.createKey') }}
							</button>
						</div>
					</div>

					<!-- Stats Row -->
						<div class="mt-5 grid grid-cols-2 sm:grid-cols-4 gap-4">
							<div class="stat-card-mini">
								<span class="stat-card-mini-label">{{ $t('team.projectDetail.statActiveKeys') }}</span>
								<span class="stat-card-mini-value">{{ project.active_keys || 0 }} <span class="text-ink-3 text-xs font-normal">/ {{ project.total_keys || 0 }}</span></span>
							</div>
							<div class="stat-card-mini">
								<span class="stat-card-mini-label">{{ $t('team.projectDetail.statMonthRequests') }}</span>
								<span class="stat-card-mini-value">{{ (project.month_requests || 0).toLocaleString() }}</span>
							</div>
							<div class="stat-card-mini">
								<span class="stat-card-mini-label">{{ $t('team.projectDetail.statMonthCost') }}</span>
								<span class="stat-card-mini-value">{{ formatCost(project.month_cost || 0) }}</span>
							</div>
							<div class="stat-card-mini">
								<span class="stat-card-mini-label">{{ $t('team.projectDetail.statBudgetUsage') }}</span>
								<div class="flex items-center gap-2">
									<span class="stat-card-mini-value" :class="budgetColor">
										{{ project.budget && Number(project.budget) > 0 ? budgetUsage + '%' : $t('team.projectDetail.budgetUnlimited') }}
									</span>
								<div v-if="project.budget && Number(project.budget) > 0" class="flex-1 h-1.5 bg-surface-3 rounded-full overflow-hidden max-w-[80px]">
									<div class="h-full rounded-full transition-all duration-500"
										:class="budgetUsage >= 90 ? 'bg-red-500' : budgetUsage >= 70 ? 'bg-amber-500' : 'bg-emerald-500'"
										:style="{ width: budgetUsage + '%' }">
									</div>
								</div>
							</div>
						</div>
					</div>
				</div>
			</div>

			<!-- Tabs -->
			<div class="tabs">
				<button class="tab" :class="{ 'tab-active': activeTab === 'overview' }" @click="switchTab('overview')">
					{{ $t('team.projectDetail.tabOverview') }}
				</button>
				<button class="tab" :class="{ 'tab-active': activeTab === 'keys' }" @click="switchTab('keys')">
					{{ $t('team.projectDetail.tabKeys') }}
				</button>
				<button class="tab" :class="{ 'tab-active': activeTab === 'usage' }" @click="switchTab('usage')">
					{{ $t('team.projectDetail.tabUsage') }}
				</button>
			</div>

			<!-- Overview Tab -->
			<div v-if="activeTab === 'overview'" class="card">
				<div class="card-header">
					<h2 class="text-base font-semibold text-ink">{{ $t('team.projectDetail.settingsTitle') }}</h2>
				</div>
				<div class="card-body space-y-4">
					<div>
						<label class="input-label">{{ $t('team.projects.colName') }} <span class="text-red-500">*</span></label>
						<input v-model="editForm.name" type="text" class="input" :placeholder="$t('team.projects.namePlaceholder')" />
					</div>
					<div>
						<label class="input-label">{{ $t('team.projects.descriptionLabel') }}</label>
						<textarea v-model="editForm.description" class="input" rows="3" :placeholder="$t('team.projects.descriptionPlaceholder')"></textarea>
					</div>
					<div>
						<label class="input-label">{{ $t('team.projects.budgetLabel') }}</label>
						<input v-model="editForm.budget" type="number" step="0.01" min="0" class="input" :placeholder="$t('team.projects.budgetPlaceholder')" />
						<p class="input-hint">{{ $t('team.projects.budgetHint') }}</p>
					</div>
					<div class="flex justify-end">
						<button class="btn btn-primary" :disabled="editLoading || !editForm.name.trim()" @click="handleSave">
							{{ editLoading ? $t('team.common.saving') : $t('team.projectDetail.saveChanges') }}
						</button>
					</div>
				</div>
			</div>

			<!-- Keys Tab -->
			<div v-if="activeTab === 'keys'" class="space-y-4">
				<div class="flex justify-end">
					<!-- Validity filter -->
					<NDropdown trigger="click" :options="validityOptions" @select="handleValiditySelect">
						<button type="button" class="btn btn-secondary btn-sm">
							{{ currentValidityLabel }}
							<Icon name="chevronDown" size="xs" class="text-ink-3" />
						</button>
					</NDropdown>
				</div>
				<div>
					<ResponsiveDataTable
						remote
						v-model:page="keysPage"
						v-model:page-size="keysPageSize"
						:item-count="keysTotal"
						:page-sizes="[10, 20, 50, 100]"
						show-size-picker
						:loading="keysLoading"
						:columns="keysColumns"
						:scroll-x="tableScrollX(keysColumns)"
						:data="keys"
						:row-key="(row: ApiKey) => row.id"
						card-title-key="name"
						card-badge-key="status"
						card-subtitle-key="created_at"
						:card-fields="[{ key: 'key_masked', full: true }, 'scope', { key: 'limit', full: true }, 'expires_at']"
						card-actions-key="actions"
						@update:page="fetchKeys"
						@update:page-size="handleKeysPageSizeChange"
					>
						<template #empty>
							<div class="empty-state">
								<Icon name="key" size="xl" class="empty-state-icon" />
								<p class="empty-state-title">
									{{ validityFilter === 'valid' ? $t('team.projectDetail.emptyValidTitle') : validityFilter === 'invalid' ? $t('team.projectDetail.emptyInvalidTitle') : $t('team.projectDetail.emptyAllTitle') }}
								</p>
								<p class="empty-state-description">
									{{ validityFilter === 'valid' ? $t('team.projectDetail.emptyValidDesc') : validityFilter === 'invalid' ? $t('team.projectDetail.emptyInvalidDesc') : $t('team.projectDetail.emptyAllDesc') }}
								</p>
							</div>
						</template>
					</ResponsiveDataTable>
				</div>
			</div>

			<!-- Usage Tab -->
			<div v-if="activeTab === 'usage'" class="space-y-6">
				<!-- Usage Summary Cards -->
				<div v-if="usageLoading" class="flex justify-center py-8">
					<div class="spinner h-6 w-6 text-primary-500"></div>
				</div>
				<template v-else-if="usageStats">
						<div class="grid grid-cols-2 sm:grid-cols-4 gap-4">
							<div class="card p-4">
								<p class="text-xs text-ink-3 mb-1">{{ $t('team.projectDetail.totalCost') }}</p>
								<p class="text-lg font-bold text-ink">{{ formatCost(usageStats.total_cost || 0) }}</p>
							</div>
							<div class="card p-4">
								<p class="text-xs text-ink-3 mb-1">{{ $t('team.projectDetail.totalRequests') }}</p>
								<p class="text-lg font-bold text-ink">{{ (usageStats.total_requests || 0).toLocaleString() }}</p>
							</div>
							<div class="card p-4">
								<p class="text-xs text-ink-3 mb-1">{{ $t('team.projectDetail.inputTokens') }}</p>
								<p class="text-lg font-bold text-ink">{{ formatTokens(usageStats.total_input_tokens || 0) }}</p>
							</div>
							<div class="card p-4">
								<p class="text-xs text-ink-3 mb-1">{{ $t('team.projectDetail.outputTokens') }}</p>
								<p class="text-lg font-bold text-ink">{{ formatTokens(usageStats.total_output_tokens || 0) }}</p>
							</div>
						</div>

						<!-- Model Distribution -->
						<div v-if="usageStats.models && usageStats.models.length > 0" class="card">
							<div class="card-header">
								<h3 class="text-base font-semibold text-ink">{{ $t('team.projectDetail.modelDistTitle') }}</h3>
							</div>
						<div class="card-body">
							<div class="space-y-3">
								<div v-for="m in usageStats.models" :key="m.model_name" class="flex items-center gap-3">
									<span class="code text-xs min-w-[140px] truncate" :title="m.model_name">{{ m.model_name }}</span>
									<div class="flex-1 h-2 bg-surface-3 rounded-full overflow-hidden">
										<div class="h-full bg-primary-500 rounded-full transition-all duration-500"
											:style="{ width: ((m.request_count / usageStats.total_requests) * 100) + '%' }">
										</div>
									</div>
									<span class="text-xs text-ink-3 w-16 text-right">{{ $t('team.projectDetail.requestCount', { n: m.request_count }) }}</span>
									<span class="text-xs font-medium text-ink-2 w-20 text-right">{{ formatCost(m.total_cost || 0) }}</span>
								</div>
							</div>
						</div>
					</div>

					<!-- Usage Logs -->
						<div class="space-y-3">
							<div class="card-header">
								<h3 class="text-base font-semibold text-ink">{{ $t('team.projectDetail.usageLogsTitle') }}</h3>
							</div>
						<ResponsiveDataTable
							remote
							v-model:page="usageLogsPage"
							v-model:page-size="usageLogsPageSize"
							:item-count="usageLogsTotal"
							:page-sizes="[10, 20, 50, 100]"
							show-size-picker
							:loading="usageLogsLoading"
							:columns="usageLogsColumns"
							:scroll-x="tableScrollX(usageLogsColumns)"
							:data="usageLogs"
							:row-key="(row: any) => row.id"
							card-title-key="model_name"
							card-badge-key="status"
							card-subtitle-key="created_at"
							:card-fields="['relay_mode', 'input_tokens', 'output_tokens', 'total_cost', 'latency_ms']"
							@update:page="fetchUsageLogs"
							@update:page-size="handleUsageLogsPageSizeChange"
						>
								<template #empty>
									<div class="empty-state">
										<Icon name="chart" size="xl" class="empty-state-icon" />
										<p class="empty-state-title">{{ $t('team.projectDetail.usageEmptyTitle') }}</p>
										<p class="empty-state-description">{{ $t('team.projectDetail.usageEmptyDesc') }}</p>
									</div>
								</template>
						</ResponsiveDataTable>
					</div>
				</template>
			</div>
		</template>

		<!-- Create Key Modal -->
		<ApiKeyEditModal
			v-model:show="showCreateModal"
			mode="create"
			:project-id="projectId"
			@saved="fetchKeys"
		/>

		<!-- Edit Key Modal -->
		<ApiKeyEditModal
			v-model:show="showEditModal"
			mode="edit"
			:api-key="editingKey"
			:project-id="projectId"
			@saved="fetchKeys"
		/>

		<!-- Model Scope Modal -->
		<BaseModal
			:show="showScopeModal"
			:title="scopeModalTitle"
			width="narrow"
			@close="showScopeModal = false"
		>
			<div v-if="scopeModalLoading" class="flex justify-center py-8">
				<div class="spinner h-6 w-6 text-primary-500"></div>
			</div>
			<div v-else class="max-h-80 overflow-y-auto">
				<div v-for="name in scopeModalModels" :key="name" class="px-3 py-2 border-b border-line-soft last:border-b-0">
					<p class="text-sm font-mono text-ink-2">{{ name }}</p>
				</div>
				<div v-if="scopeModalModels.length === 0" class="py-8 text-center text-sm text-ink-3">{{ $t('team.projectDetail.scopeEmpty') }}</div>
			</div>
			<template #footer>
				<div class="text-xs text-ink-3">
					{{ $t('team.projectDetail.scopeTotal', { n: scopeModalModels.length }) }}
				</div>
			</template>
		</BaseModal>
	</div>
</template>

<style scoped>
.stat-card-mini {
	display: flex;
	flex-direction: column;
	gap: 2px;
	padding: 8px 0;
}
.stat-card-mini-label {
	font-size: 12px;
	color: var(--color-ink-4);
}
.stat-card-mini-value {
	font-size: 16px;
	font-weight: 600;
	color: var(--color-ink);
}
</style>
