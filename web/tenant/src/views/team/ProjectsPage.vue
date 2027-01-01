<script setup lang="ts">
import { ref, onMounted, computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NButton, NInput, NInputNumber } from 'naive-ui'
import { useRouter } from 'vue-router'
import Icon from '@/components/common/Icon.vue'
import BaseModal from '@/components/common/BaseModal.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import { renderBadge, tableScrollX } from '@/utils/renderUtils'
import request from '@/utils/request'
import { useConfirm } from '@/composables/useConfirm'
import { formatBilling } from '@/composables/useCurrency'
import { tr } from '@/i18n'

const { confirm } = useConfirm()

const router = useRouter()
const loading = ref(false)
const projects = ref<any[]>([])
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

const statusLabels: Record<string, string> = {
	active: tr('team.projectStatus.active'), archived: tr('team.projectStatus.archived'), budget_exhausted: tr('team.projectStatus.budget_exhausted'),
}
const statusBadgeClasses: Record<string, string> = {
	active: 'badge-success', archived: 'badge-gray', budget_exhausted: 'badge-danger',
}

// Create/Edit modal
const showModal = ref(false)
const formLoading = ref(false)
const editingId = ref<number | null>(null)
const form = ref({ name: '', description: '', budget: null as number | null })

function openCreate() {
	editingId.value = null
	form.value = { name: '', description: '', budget: null }
	showModal.value = true
}

function openEdit(item: any) {
	editingId.value = item.id
	form.value = { name: item.name, description: item.description || '', budget: item.budget ? Number(item.budget) : null }
	showModal.value = true
}

async function handleSubmit() {
	if (!form.value.name.trim()) return
	formLoading.value = true
	try {
		const data: any = { name: form.value.name, description: form.value.description }
		if (form.value.budget && Number(form.value.budget) > 0) {
			data.budget = Number(form.value.budget)
		} else {
			data.budget = 0
		}
		if (editingId.value) {
			await request.put(`/tenant/projects/${editingId.value}`, data)
		} else {
			await request.post('/tenant/projects', data)
		}
		showModal.value = false
		await fetchProjects()
	} catch {
	} finally {
		formLoading.value = false
	}
}

async function handleArchive(item: any) {
	if (!await confirm({ message: tr('team.projects.archiveConfirm', { name: item.name }), confirmText: tr('team.projects.archiveConfirmText'), danger: true })) return
	try {
		await request.post(`/tenant/projects/${item.id}/archive`)
		await fetchProjects()
	} catch {
	}
}

async function handleUnarchive(item: any) {
	try {
		await request.post(`/tenant/projects/${item.id}/unarchive`)
		await fetchProjects()
	} catch {
	}
}

async function fetchProjects() {
	loading.value = true
	try {
		const res: any = await request.get('/tenant/projects', {
			params: { page: page.value, page_size: pageSize.value }
		})
		const raw = res.data?.data
		projects.value = Array.isArray(raw) ? raw : (raw?.data || raw?.list || [])
		total.value = raw?.total || 0
	} catch {
		// ignore
	} finally {
		loading.value = false
	}
}

onMounted(fetchProjects)

function goToDetail(item: any) {
	router.push(`/tenant/projects/${item.id}`)
}

// NDataTable 列定义
const columns = computed<DataTableColumns<any>>(() => [
	{ title: tr('team.projects.colName'), key: 'name', width: 160, render: (row) => h('span', { class: 'font-medium text-ink' }, row.name) },
	{
		title: tr('team.projects.colDescription'),
		key: 'description',
		width: 240,
		render: (row) =>
			h('span', { class: 'text-ink-3 max-w-[200px] truncate block' }, row.description || '-'),
	},
	{
		title: tr('team.projects.colStatus'),
		key: 'status',
		width: 100,
		render: (row) => renderBadge(row.status, statusLabels, statusBadgeClasses),
	},
	{
		title: tr('team.projects.colBudget'),
		key: 'budget',
		width: 140,
		render: (row) =>
			h('span', { class: 'font-mono' }, row.budget ? formatBilling(row.budget, 2) : tr('team.projects.budgetUnlimited')),
	},
	{
		title: tr('team.projects.colCreatedAt'),
		key: 'created_at',
		width: 170,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, row.created_at?.substring(0, 16)),
	},
	{
		title: tr('team.projects.colActions'),
		key: 'actions',
		width: 120,
		align: 'right',
		render: (row) =>
			h('div', { class: 'flex items-center gap-1 justify-end' }, [
				h(
					NButton,
					{ quaternary: true, size: 'small', title: tr('team.projects.titleDetail'), onClick: (e: MouseEvent) => { e.stopPropagation(); goToDetail(row) } },
					{ icon: () => h(Icon, { name: 'eye', size: 'sm' }) }
				),
				row.status === 'active'
					? h(
							NButton,
							{ quaternary: true, size: 'small', title: tr('team.common.edit'), onClick: (e: MouseEvent) => { e.stopPropagation(); openEdit(row) } },
							{ icon: () => h(Icon, { name: 'edit', size: 'sm' }) }
						)
					: null,
				row.status === 'active'
					? h(
							NButton,
							{ quaternary: true, size: 'small', title: tr('team.projects.archive'), onClick: (e: MouseEvent) => { e.stopPropagation(); handleArchive(row) } },
							{ icon: () => h(Icon, { name: 'x', size: 'sm' }) }
						)
					: null,
				row.status === 'archived'
					? h(
							NButton,
							{ quaternary: true, size: 'small', title: tr('team.projects.unarchive'), onClick: (e: MouseEvent) => { e.stopPropagation(); handleUnarchive(row) } },
							{ icon: () => h(Icon, { name: 'refresh', size: 'sm' }) }
						)
					: null,
			]),
	},
])

function handlePageSizeChange() {
	page.value = 1
	fetchProjects()
}
</script>

<template>
	<div class="viewport-table-page">
		<div class="page-header flex items-center justify-between">
			<div>
				<h1 class="page-title">{{ $t('route.projects.title') }}</h1>
				<p class="page-description">{{ $t('team.projects.description') }}</p>
			</div>
			<button class="btn btn-primary" @click="openCreate">
				<Icon name="plus" size="sm" />
				{{ $t('team.projects.create') }}
			</button>
		</div>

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
				:data="projects"
				:row-key="(row: any) => row.id"
				card-title-key="name"
				card-badge-key="status"
				card-subtitle-key="created_at"
				:card-fields="[{ key: 'description', full: true }, 'budget']"
				card-actions-key="actions"
				:row-click="goToDetail"
				@update:page="fetchProjects"
				@update:page-size="handlePageSizeChange"
			>
				<template #empty>
					<div class="empty-state">
						<Icon name="project" size="xl" class="empty-state-icon" />
						<h3 class="empty-state-title">{{ $t('team.projects.emptyTitle') }}</h3>
						<p class="empty-state-description">{{ $t('team.projects.emptyDesc') }}</p>
					</div>
				</template>
			</ResponsiveDataTable>
		</div>

		<!-- Create/Edit Modal -->
		<BaseModal :show="showModal" :title="editingId ? $t('team.projects.editTitle') : $t('team.projects.create')" width="normal" @close="showModal = false">
			<div class="space-y-4">
				<div>
					<label class="input-label">{{ $t('team.projects.colName') }} <span class="text-red-500">*</span></label>
					<n-input v-model:value="form.name" type="text" :placeholder="$t('team.projects.namePlaceholder')" />
				</div>
				<div>
					<label class="input-label">{{ $t('team.projects.descriptionLabel') }}</label>
					<n-input
						v-model:value="form.description"
						type="textarea"
						:rows="2"
						:placeholder="$t('team.projects.descriptionPlaceholder')"
					/>
				</div>
				<div>
					<label class="input-label">{{ $t('team.projects.budgetLabel') }}</label>
					<n-input-number v-model:value="form.budget" :min="0" :step="0.01" :placeholder="$t('team.projects.budgetPlaceholder')" style="width: 100%" />
					<p class="input-hint">{{ $t('team.projects.budgetHint') }}</p>
				</div>
			</div>
			<template #footer>
				<div class="flex justify-end gap-3">
					<button class="btn btn-secondary" @click="showModal = false">{{ $t('common.action.cancel') }}</button>
					<button class="btn btn-primary" :disabled="formLoading || !form.name.trim()" @click="handleSubmit">
						{{ formLoading ? $t('team.common.saving') : (editingId ? $t('team.common.save') : $t('team.projects.create')) }}
					</button>
				</div>
			</template>
		</BaseModal>
	</div>
</template>
