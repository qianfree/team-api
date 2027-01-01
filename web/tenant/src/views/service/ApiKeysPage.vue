<script setup lang="ts">
import { ref, onMounted, computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NButton, NDropdown, NTag } from 'naive-ui'
import BaseModal from '@/components/common/BaseModal.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import ApiKeyEditModal from '@/components/common/ApiKeyEditModal.vue'
import type { ApiKeyData } from '@/components/common/ApiKeyEditModal.vue'
import Icon from '@/components/common/Icon.vue'
import { renderBadge, tableScrollX } from '@/utils/renderUtils'
import request from '@/utils/request'
import { toast } from '@/utils/toast'
import { useConfirm } from '@/composables/useConfirm'
import { formatBilling } from '@/composables/useCurrency'
import { tr } from '@/i18n'

const { confirm } = useConfirm()

interface ApiKey {
	id: number
	name: string
	key_prefix: string
	key_masked: string
	scope: string
	model_count: number
	status: string
	key_type: string
	expires_at: string | null
	rate_limit_qps: number | null
	rate_limit_concurrency: number | null
	ip_whitelist: string[] | null
	total_quota: number | null
	used_quota: number | null
	created_at: string
	updated_at: string
}

const keys = ref<ApiKey[]>([])
const loading = ref(false)
const copyingKeyId = ref<number | null>(null)
const baseUrl = `${window.location.origin}/v1`
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

// 有效性筛选：默认仅展示可用密钥
const validityFilter = ref('valid')
const validityOptions = [
	{ label: tr('service.apiKeys.filterValidOnly'), key: 'valid' },
	{ label: tr('service.apiKeys.filterAll'), key: 'all' },
	{ label: tr('service.apiKeys.filterInvalidOnly'), key: 'invalid' },
]
const currentValidityLabel = computed(
	() => validityOptions.find((o) => o.key === validityFilter.value)?.label ?? tr('service.apiKeys.filterValidOnly'),
)

function handleValiditySelect(key: string | number) {
	validityFilter.value = String(key)
	page.value = 1
	fetchKeys()
}

// Create modal
const showCreateModal = ref(false)

// Edit modal
const showEditModal = ref(false)
const editingKey = ref<ApiKeyData | null>(null)

// Model scope modal
const showScopeModal = ref(false)
const scopeModalTitle = ref('')
const scopeModalModels = ref<string[]>([])
const scopeModalLoading = ref(false)

async function openScopeModal(keyId: number, keyName: string) {
	scopeModalTitle.value = tr('service.apiKeys.scopeModalTitle', { name: keyName })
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

const statusBadgeClass: Record<string, string> = {
	active: 'badge-success',
	disabled: 'badge-gray',
	revoked: 'badge-danger',
	expired: 'badge-warning',
}

// 状态枚举显示名：键保持原值，未知值回退原值
const statusLabel: Record<string, string> = {
	active: tr('service.apiKeys.statusActive'),
	disabled: tr('service.apiKeys.statusDisabled'),
	revoked: tr('service.apiKeys.statusRevoked'),
	expired: tr('service.apiKeys.statusExpired'),
}

// 已过期的密钥 status 仍为 active，展示时按 expires_at 归一为"已过期"
function displayStatus(key: ApiKey): string {
	if (key.status === 'active' && key.expires_at && new Date(key.expires_at).getTime() < Date.now()) {
		return 'expired'
	}
	return key.status
}

async function fetchKeys() {
	loading.value = true
	try {
		const res: any = await request.get('/tenant/api-keys', {
			params: { page: page.value, page_size: pageSize.value, key_type: 'personal', validity: validityFilter.value },
		})
		const raw = res.data?.data
		keys.value = Array.isArray(raw) ? raw : (raw?.data || raw?.list || [])
		total.value = raw?.total || 0
	} catch {
		keys.value = []
	} finally {
		loading.value = false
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

function formatLimit(value: number | null | undefined, suffix = ''): string {
	if (value === null || value === undefined) return tr('service.apiKeys.limitDefault')
	if (value <= 0) return tr('service.apiKeys.limitUnlimited')
	return `${value}${suffix}`
}

// Key 额度展示（bil 层，本位币直显）
function formatQuota(key: ApiKey): string {
	const used = key.used_quota || 0
	if (!key.total_quota || key.total_quota <= 0) return tr('service.apiKeys.quotaUnlimited', { used: formatBilling(used, 2) })
	return `${formatBilling(used, 2)} / ${formatBilling(key.total_quota, 2)}`
}

async function disableKey(keyId: number) {
	if (!await confirm({ message: tr('service.apiKeys.disableConfirmMsg'), confirmText: tr('service.apiKeys.disableConfirmText'), danger: true })) return
	try {
		await request.delete(`/tenant/api-keys/${keyId}`)
		// 禁用后刷新列表，保证"仅可用"筛选下失效密钥即时移除
		await fetchKeys()
	} catch {
	}
}

async function copyKey(keyId: number) {
	if (copyingKeyId.value !== null) return

	copyingKeyId.value = keyId
	try {
		const res: any = await request.get(`/tenant/api-keys/${keyId}/value`)
		const plainKey = res.data?.data?.key
		if (typeof plainKey !== 'string' || plainKey.length === 0) {
			toast.error(tr('service.apiKeys.keyFetchFailed'))
			return
		}

		try {
			await navigator.clipboard.writeText(plainKey)
			toast.success(tr('service.apiKeys.copied'))
		} catch {
			toast.error(tr('service.apiKeys.copyFailed'))
		}
	} catch {
		// 请求错误由统一拦截器提示。
	} finally {
		copyingKeyId.value = null
	}
}

async function copyBaseUrl() {
	try {
		await navigator.clipboard.writeText(baseUrl)
		toast.success(tr('service.apiKeys.baseUrlCopied'))
	} catch {
		toast.error(tr('service.apiKeys.copyFailed'))
	}
}

function formatDate(d: string | null): string {
	if (!d) return tr('service.apiKeys.neverExpires')
	return d.replace('T', ' ').substring(0, 16)
}

// NDataTable 列定义
const columns = computed<DataTableColumns<ApiKey>>(() => [
	{ title: tr('service.apiKeys.colName'), key: 'name', width: 130, render: (row) => h('span', { class: 'font-medium text-ink' }, row.name) },
	{
		title: tr('service.apiKeys.colApiKey'),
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
						title: copyingKeyId.value === row.id ? tr('service.apiKeys.copying') : tr('service.apiKeys.copyKeyTitle'),
						onClick: () => copyKey(row.id),
					},
					copyingKeyId.value === row.id
						? h('span', { class: 'spinner h-3.5 w-3.5 border-primary-500' })
						: h(Icon, { name: 'copy', size: 'xs' })
				),
			]),
	},
	{
		title: tr('service.apiKeys.colScope'),
		key: 'model_count',
		width: 110,
		render: (row) =>
			row.model_count > 0
				? h(
						NTag,
						{ type: 'info', size: 'small', style: 'cursor:pointer', onClick: () => openScopeModal(row.id, row.name) },
						{ default: () => tr('service.apiKeys.modelCount', { n: row.model_count }) }
					)
				: renderBadge('unlimited', { unlimited: tr('service.apiKeys.unlimitedModels') }, { unlimited: 'badge-gray' }),
	},
	{
		title: tr('service.apiKeys.colLimits'),
		key: 'limits',
		width: 200,
		render: (row) =>
			h('div', { class: 'space-y-1 text-xs text-ink-3' }, [
				h('div', { class: 'flex items-center gap-3 whitespace-nowrap' }, [
					h('span', {}, tr('service.apiKeys.limitQps', { value: formatLimit(row.rate_limit_qps) })),
					h('span', {}, tr('service.apiKeys.limitConcurrency', { value: formatLimit(row.rate_limit_concurrency) })),
				]),
				h('div', {}, tr('service.apiKeys.limitQuota', { value: formatQuota(row) })),
				// 仅配置了 IP 白名单时才显示该行
				...(row.ip_whitelist?.length ? [h('div', {}, tr('service.apiKeys.limitIpCount', { n: row.ip_whitelist.length }))] : []),
			]),
	},
	{ title: tr('service.common.colStatus'), key: 'status', width: 90, render: (row) => renderBadge(displayStatus(row), statusLabel, statusBadgeClass) },
	{ title: tr('service.apiKeys.colExpiresAt'), key: 'expires_at', width: 150, render: (row) => h('span', { class: 'text-ink-3 text-xs' }, formatDate(row.expires_at)) },
	{
		title: tr('service.apiKeys.colCreatedAt'),
		key: 'created_at',
		width: 150,
		render: (row) => h('span', { class: 'text-ink-3 text-xs' }, (row.created_at || '').replace('T', ' ').substring(0, 16)),
	},
	{
		title: tr('service.common.colActions'),
		key: 'actions',
		align: 'right',
		width: 110,
		render: (row) =>
			h('div', { class: 'flex items-center justify-end gap-1' }, [
				row.status === 'active'
					? h(
							NButton,
							{ text: true, size: 'small', onClick: () => openEditModal(row) },
							{ icon: () => h(Icon, { name: 'edit', size: 'xs' }), default: () => tr('service.apiKeys.edit') }
						)
					: null,
				row.status === 'active'
					? h(
							NButton,
							{ text: true, size: 'small', type: 'error', onClick: () => disableKey(row.id) },
							{ icon: () => h(Icon, { name: 'trash', size: 'xs' }), default: () => tr('service.apiKeys.disable') }
						)
					: null,
				row.status === 'disabled' ? h('span', { class: 'text-xs text-ink-3' }, tr('service.apiKeys.statusDisabled')) : null,
			]),
	},
])

function handlePageSizeChange() {
	page.value = 1
	fetchKeys()
}

onMounted(() => {
	fetchKeys()
})
</script>

<template>
	<div class="viewport-table-page space-y-6">
		<!-- Page Header -->
		<div class="page-header flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
			<div class="min-w-0">
				<h1 class="page-title">{{ $t('route.apiKeys.title') }}</h1>
				<p class="page-description flex flex-wrap items-center gap-x-1.5 gap-y-2">
					<span>{{ $t('service.apiKeys.description') }}</span>
					<span class="font-medium text-ink-2">Base URL</span>
					<code class="code break-all text-xs sm:text-sm">{{ baseUrl }}</code>
					<button
						type="button"
						class="inline-flex h-7 w-7 flex-none cursor-pointer items-center justify-center rounded-md text-ink-3 transition-colors hover:bg-surface-3 hover:text-primary-600 focus:outline-none focus:ring-2 focus:ring-primary-500/40"
						:aria-label="$t('service.apiKeys.copyBaseUrl')"
						:title="$t('service.apiKeys.copyBaseUrl')"
						@click="copyBaseUrl"
					>
						<Icon name="copy" size="xs" />
					</button>
				</p>
			</div>
			<div class="flex flex-wrap items-center gap-2 lg:flex-none">
				<!-- Validity filter -->
				<NDropdown trigger="click" :options="validityOptions" @select="handleValiditySelect">
					<button type="button" class="btn btn-secondary">
						{{ currentValidityLabel }}
						<Icon name="chevronDown" size="xs" class="text-ink-3" />
					</button>
				</NDropdown>
				<button class="btn btn-primary" @click="showCreateModal = true">
					<Icon name="plus" size="sm" />
					{{ $t('service.apiKeys.create') }}
				</button>
			</div>
		</div>

		<!-- Keys Table -->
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
				:data="keys"
				:row-key="(row: ApiKey) => row.id"
				card-title-key="name"
				card-badge-key="status"
				card-subtitle-key="created_at"
				:card-fields="[{ key: 'key_masked', full: true }, 'model_count', 'expires_at', { key: 'limits', full: true }]"
				card-actions-key="actions"
				@update:page="fetchKeys"
				@update:page-size="handlePageSizeChange"
			>
				<template #empty>
					<div class="empty-state">
						<Icon name="key" size="xl" class="empty-state-icon" />
						<p class="empty-state-title">
							{{
								validityFilter === 'valid'
									? $t('service.apiKeys.emptyValidTitle')
									: validityFilter === 'invalid'
									? $t('service.apiKeys.emptyInvalidTitle')
									: $t('service.apiKeys.emptyAllTitle')
							}}
						</p>
						<p class="empty-state-description">
							{{
								validityFilter === 'valid'
									? $t('service.apiKeys.emptyValidHint')
									: validityFilter === 'invalid'
									? $t('service.apiKeys.emptyInvalidHint')
									: $t('service.apiKeys.emptyAllHint')
							}}
						</p>
					</div>
				</template>
			</ResponsiveDataTable>
		</div>

		<!-- Create Modal -->
		<ApiKeyEditModal
			v-model:show="showCreateModal"
			mode="create"
			@saved="fetchKeys"
		/>

		<!-- Edit Modal -->
		<ApiKeyEditModal
			v-model:show="showEditModal"
			mode="edit"
			:api-key="editingKey"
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
				<div v-if="scopeModalModels.length === 0" class="py-8 text-center text-sm text-ink-3">{{ $t('service.apiKeys.scopeEmpty') }}</div>
			</div>
			<template #footer>
				<div class="text-xs text-ink-3">
					{{ $t('service.apiKeys.scopeTotal', { n: scopeModalModels.length }) }}
				</div>
			</template>
		</BaseModal>
	</div>
</template>
