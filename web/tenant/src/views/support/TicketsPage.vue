<script setup lang="ts">
import { ref, reactive, onMounted, computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NInput, NDropdown } from 'naive-ui'
import BaseModal from '@/components/common/BaseModal.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import Icon from '@/components/common/Icon.vue'
import BaseSelect from '../../components/common/BaseSelect.vue'
import { renderBadge, tableScrollX } from '@/utils/renderUtils'
import request from '@/utils/request'
import { toast } from '@/utils/toast'
import { useExport } from '@/composables/useExport'
import { tr } from '@/i18n'

interface Ticket {
	id: number
	title: string
	category: string
	urgency: string
	status: string
	description: string
	assigned_admin_name: string
	created_at: string
	updated_at: string
}

interface Reply {
	id: number
	content: string
	user_type: string
	author_name: string
	created_at: string
}

const tickets = ref<Ticket[]>([])
const loading = ref(false)
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

// 导出格式下拉选项（NDropdown 默认 teleport 到 body，避免被 .card 的 backdrop-filter
// stacking context 困住而被下方表格面板遮挡）
const exportDropdownOptions = [
	{ label: tr('layout.export.csv'), key: 'csv' },
	{ label: tr('layout.export.excel'), key: 'xlsx' },
]

function handleExport(format: string | number) {
	exportFile(format as 'csv' | 'xlsx')
}
const { exporting, exportFile } = useExport({
	url: '/tenant/tickets/export',
})

const showCreateModal = ref(false)
const createLoading = ref(false)
const createForm = reactive({
	category: 'technical' as string,
	title: '',
	description: '',
	urgency: 'normal' as string,
})

const showDetailModal = ref(false)
const detailLoading = ref(false)
const detailTicket = ref<Ticket | null>(null)
const detailReplies = ref<Reply[]>([])
const detailReplyContent = ref('')
const detailReplyLoading = ref(false)

const categoryOptions = [
	{ label: tr('support.tickets.category.technical'), value: 'technical' },
	{ label: tr('support.tickets.category.billing'), value: 'billing' },
	{ label: tr('support.tickets.category.featureRequest'), value: 'feature_request' },
	{ label: tr('support.tickets.category.other'), value: 'other' },
]

const urgencyOptions = [
	{ label: tr('support.tickets.urgency.low'), value: 'low' },
	{ label: tr('support.tickets.urgency.normal'), value: 'normal' },
	{ label: tr('support.tickets.urgency.high'), value: 'high' },
	{ label: tr('support.tickets.urgency.urgent'), value: 'urgent' },
]

const statusLabel: Record<string, string> = {
	pending: tr('support.tickets.status.pending'),
	processing: tr('support.tickets.status.processing'),
	replied: tr('support.tickets.status.replied'),
	closed: tr('support.tickets.status.closed'),
	reopened: tr('support.tickets.status.reopened'),
}

const statusBadgeClass: Record<string, string> = {
	pending: 'badge-primary',
	processing: 'badge-warning',
	replied: 'badge-success',
	closed: 'badge-gray',
	reopened: 'badge-purple',
}

const categoryLabel: Record<string, string> = {
	technical: tr('support.tickets.category.technical'),
	billing: tr('support.tickets.category.billing'),
	feature_request: tr('support.tickets.category.featureRequest'),
	other: tr('support.tickets.category.other'),
}

const urgencyLabel: Record<string, string> = {
	low: tr('support.tickets.urgency.low'),
	normal: tr('support.tickets.urgency.normal'),
	high: tr('support.tickets.urgency.high'),
	urgent: tr('support.tickets.urgency.urgent'),
}

const urgencyBadgeClass: Record<string, string> = {
	low: 'badge-gray',
	normal: 'badge-primary',
	high: 'badge-warning',
	urgent: 'badge-danger',
}


async function fetchTickets() {
	loading.value = true
	try {
		const res: any = await request.get('/tenant/tickets', {
			params: { page: page.value, page_size: pageSize.value },
		})
		const raw = res.data?.data
		tickets.value = Array.isArray(raw) ? raw : (raw?.data || raw?.list || [])
		total.value = raw?.total || 0
	} catch {
		tickets.value = []
		total.value = 0
	} finally {
		loading.value = false
	}
}

async function createTicket() {
	if (!createForm.title.trim()) { toast.warning(tr('support.tickets.errTitleRequired')); return }
	if (!createForm.description.trim()) { toast.warning(tr('support.tickets.errDescRequired')); return }
	createLoading.value = true
	try {
		await request.post('/tenant/tickets', {
			category: createForm.category,
			title: createForm.title,
			description: createForm.description,
			urgency: createForm.urgency,
		})
		showCreateModal.value = false
		createForm.category = 'technical'
		createForm.title = ''
		createForm.description = ''
		createForm.urgency = 'normal'
		fetchTickets()
	} catch {
	} finally {
		createLoading.value = false
	}
}

async function openDetail(ticket: Ticket) {
	detailTicket.value = ticket
	detailReplies.value = []
	detailReplyContent.value = ''
	showDetailModal.value = true
	detailLoading.value = true
	try {
		const res: any = await request.get(`/tenant/tickets/${ticket.id}`)
		const data = res.data?.data
		detailTicket.value = data?.ticket || data || ticket
		detailReplies.value = data?.replies || []
	} catch {
	} finally {
		detailLoading.value = false
	}
}

async function handleDetailReply() {
	if (!detailTicket.value || !detailReplyContent.value.trim()) return
	detailReplyLoading.value = true
	try {
		await request.post(`/tenant/tickets/${detailTicket.value.id}/reply`, {
			content: detailReplyContent.value,
		})
		detailReplyContent.value = ''
		// Refresh detail
		const res: any = await request.get(`/tenant/tickets/${detailTicket.value!.id}`)
		const data = res.data?.data
		detailTicket.value = data?.ticket || data || detailTicket.value
		detailReplies.value = data?.replies || []
		fetchTickets()
	} catch {
	} finally {
		detailReplyLoading.value = false
	}
}

async function closeTicket() {
	if (!detailTicket.value) return
	try {
		await request.post(`/tenant/tickets/${detailTicket.value.id}/close`)
		detailTicket.value = { ...detailTicket.value, status: 'closed' }
		fetchTickets()
	} catch {
	}
}

async function reopenTicket() {
	if (!detailTicket.value) return
	try {
		await request.post(`/tenant/tickets/${detailTicket.value.id}/reopen`)
		detailTicket.value = { ...detailTicket.value, status: 'reopened' }
		fetchTickets()
	} catch {
	}
}

// NDataTable 列定义
const columns = computed<DataTableColumns<Ticket>>(() => [
	{ title: 'ID', key: 'id', width: 70, render: (row) => h('span', { class: 'font-mono text-xs text-ink-3' }, `#${row.id}`) },
	{ title: tr('support.tickets.colCategory'), key: 'category', width: 120, render: (row) => h('span', { class: 'text-sm text-ink-2' }, categoryLabel[row.category] || row.category) },
	{
		title: tr('support.tickets.colTitle'),
		key: 'title',
		width: 260,
		render: (row) => h('span', { class: 'font-medium text-ink max-w-[240px] truncate block' }, row.title),
	},
	{ title: tr('support.tickets.colPriority'), key: 'urgency', width: 100, render: (row) => renderBadge(row.urgency, urgencyLabel, urgencyBadgeClass) },
	{ title: tr('support.tickets.colStatus'), key: 'status', width: 110, render: (row) => renderBadge(row.status, statusLabel, statusBadgeClass) },
	{ title: tr('support.tickets.colAssignee'), key: 'assigned_admin_name', width: 140, render: (row) => h('span', { class: 'text-sm text-ink-3' }, row.assigned_admin_name || tr('support.tickets.unassigned')) },
	{
		title: tr('support.tickets.colCreatedAt'),
		key: 'created_at',
		width: 180,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, row.created_at ? new Date(row.created_at).toLocaleString() : '-'),
	},
])

function handlePageSizeChange() {
	page.value = 1
	fetchTickets()
}

onMounted(() => {
	fetchTickets()
})
</script>

<template>
	<div class="viewport-table-page space-y-6">
		<!-- Page Header -->
		<div class="page-header flex items-center justify-between">
			<div>
				<h1 class="page-title">{{ $t('support.tickets.title') }}</h1>
				<p class="page-description">{{ $t('support.tickets.description') }}</p>
			</div>
			<div class="flex items-center gap-2">
				<!-- Export dropdown -->
				<n-dropdown trigger="click" :options="exportDropdownOptions" @select="handleExport">
					<button type="button" class="btn btn-secondary" :disabled="exporting">
						<Icon v-if="exporting" name="refresh" size="sm" class="animate-spin" />
						<Icon v-else name="download" size="sm" />
						{{ $t('layout.export.button') }}
						<Icon name="chevronDown" size="xs" />
					</button>
				</n-dropdown>
				<button class="btn btn-primary" @click="showCreateModal = true">
					<Icon name="plus" size="sm" />
					{{ $t('support.tickets.create') }}
				</button>
			</div>
		</div>

		<!-- Table -->
		<div class="viewport-table-panel p-0 overflow-hidden">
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
				:data="tickets"
				:row-key="(row: Ticket) => row.id"
				card-title-key="title"
				card-badge-key="status"
				card-subtitle-key="created_at"
				:card-fields="['id', 'category', 'urgency', 'assigned_admin_name']"
				:row-click="openDetail"
				@update:page="fetchTickets"
				@update:page-size="handlePageSizeChange"
			>
				<template #empty>
					<div class="empty-state">
						<Icon name="document" size="xl" class="empty-state-icon text-ink-weak" />
						<p class="empty-state-title">{{ $t('support.tickets.empty.title') }}</p>
						<p class="empty-state-description">{{ $t('support.tickets.empty.desc') }}</p>
						<button class="btn btn-primary mt-4" @click="showCreateModal = true">
							<Icon name="plus" size="sm" />
							{{ $t('support.tickets.create') }}
						</button>
					</div>
				</template>
			</ResponsiveDataTable>
		</div>

		<!-- Create Ticket Modal -->
		<BaseModal
			:show="showCreateModal"
			:title="$t('support.tickets.create')"
			width="wide"
			@close="showCreateModal = false"
		>
			<div class="space-y-4">
				<div>
					<label class="input-label">{{ $t('support.tickets.colCategory') }}</label>
					<BaseSelect v-model="createForm.category" :options="categoryOptions" />
				</div>
				<div>
					<label class="input-label">{{ $t('support.tickets.colTitle') }} <span class="text-red-500">*</span></label>
					<n-input v-model:value="createForm.title" type="text" :placeholder="$t('support.tickets.form.titlePlaceholder')" :maxlength="200" />
				</div>
				<div>
					<label class="input-label">{{ $t('support.tickets.colPriority') }}</label>
					<BaseSelect v-model="createForm.urgency" :options="urgencyOptions" />
				</div>
				<div>
					<label class="input-label">{{ $t('support.tickets.form.description') }} <span class="text-red-500">*</span></label>
					<n-input
						v-model:value="createForm.description"
						type="textarea"
						:rows="5"
						:placeholder="$t('support.tickets.form.descPlaceholder')"
						:maxlength="2000"
					/>
					<p class="input-hint">{{ createForm.description.length }} / 2000</p>
				</div>
			</div>
			<template #footer>
				<div class="flex justify-end gap-3">
					<button class="btn btn-secondary" @click="showCreateModal = false">{{ $t('common.action.cancel') }}</button>
					<button
						class="btn btn-primary"
						:disabled="createLoading || !createForm.title.trim() || !createForm.description.trim()"
						@click="createTicket"
					>
						{{ createLoading ? $t('support.tickets.form.submitting') : $t('support.tickets.form.submit') }}
					</button>
				</div>
			</template>
		</BaseModal>

		<!-- Detail Modal -->
		<BaseModal
			:show="showDetailModal"
			:title="$t('support.tickets.detail.title', { id: detailTicket?.id || '' })"
			width="extra-wide"
			@close="showDetailModal = false"
		>
			<div v-if="detailLoading" class="text-center py-8">
				<div class="spinner mx-auto mb-3"></div>
				<p class="text-sm text-ink-3">{{ $t('layout.common.loading') }}</p>
			</div>
			<div v-else-if="detailTicket" class="space-y-4">
				<!-- Ticket Info -->
				<div class="p-4 bg-surface-2 rounded-xl space-y-3">
					<div class="flex items-start justify-between">
						<h3 class="text-lg font-semibold text-ink">{{ detailTicket.title }}</h3>
						<span class="badge" :class="statusBadgeClass[detailTicket.status] || 'badge-gray'">
							{{ statusLabel[detailTicket.status] || detailTicket.status }}
						</span>
					</div>
					<div class="flex items-center gap-4 text-sm text-ink-2">
						<span>{{ $t('support.tickets.detail.category', { name: categoryLabel[detailTicket.category] || detailTicket.category }) }}</span>
						<span>{{ $t('support.tickets.detail.priorityPrefix') }}
							<span class="badge" :class="urgencyBadgeClass[detailTicket.urgency] || 'badge-gray'">
								{{ urgencyLabel[detailTicket.urgency] || detailTicket.urgency }}
							</span>
						</span>
						<span>{{ $t('support.tickets.detail.assignee', { name: detailTicket.assigned_admin_name || $t('support.tickets.unassigned') }) }}</span>
					</div>
					<div class="text-xs text-ink-3">
						{{ $t('support.tickets.detail.createdAt', { time: detailTicket.created_at ? new Date(detailTicket.created_at).toLocaleString() : '-' }) }}
						<span class="mx-2">|</span>
						{{ $t('support.tickets.detail.updatedAt', { time: detailTicket.updated_at ? new Date(detailTicket.updated_at).toLocaleString() : '-' }) }}
					</div>
					<p class="text-sm text-ink-2 whitespace-pre-wrap">{{ detailTicket.description }}</p>

					<!-- Action buttons -->
					<div class="flex items-center gap-2 pt-2 border-t border-line">
						<button
							v-if="detailTicket.status !== 'closed'"
							class="btn btn-secondary btn-sm"
							@click="closeTicket"
						>
							{{ $t('support.tickets.detail.closeTicket') }}
						</button>
						<button
							v-if="detailTicket.status === 'closed'"
							class="btn btn-primary btn-sm"
							@click="reopenTicket"
						>
							{{ $t('support.tickets.detail.reopen') }}
						</button>
					</div>
				</div>

				<!-- Replies (chat-like layout: tenant on left, admin on right) -->
				<div class="space-y-3 max-h-96 overflow-y-auto pr-1">
					<h4 class="text-sm font-medium text-ink-2">{{ $t('support.tickets.detail.repliesTitle') }}</h4>
					<div v-if="detailReplies.length === 0" class="text-sm text-ink-3 text-center py-6">
						{{ $t('support.tickets.detail.repliesEmpty') }}
					</div>
					<div
						v-for="reply in detailReplies"
						:key="reply.id"
						class="flex gap-3"
						:class="reply.user_type === 'admin' ? 'flex-row-reverse' : 'flex-row'"
					>
						<!-- Avatar -->
						<div
							class="h-8 w-8 rounded-full flex items-center justify-center text-white text-xs font-medium flex-shrink-0"
							:class="reply.user_type === 'admin' ? 'bg-gradient-to-r from-primary-500 to-primary-600' : 'bg-gradient-to-r from-gray-400 to-gray-500'"
						>
							{{ reply.user_type === 'admin' ? (reply.author_name || $t('support.tickets.detail.adminAvatarFallback')).charAt(0) : $t('support.tickets.detail.selfName') }}
						</div>
						<!-- Bubble -->
						<div
							class="max-w-[75%] rounded-2xl px-4 py-2.5"
							:class="reply.user_type === 'admin'
								? 'bg-primary-50 border border-primary-100 rounded-tl-md'
								: 'bg-surface border border-line rounded-tr-md'"
						>
							<div class="flex items-center gap-2 mb-1">
								<span class="text-xs font-medium" :class="reply.user_type === 'admin' ? 'text-primary-600' : 'text-ink-2'">
									{{ reply.user_type === 'admin' ? (reply.author_name || $t('support.tickets.detail.adminNameFallback')) : $t('support.tickets.detail.selfName') }}
								</span>
								<span class="text-xs text-ink-3">{{ reply.created_at ? new Date(reply.created_at).toLocaleString() : '' }}</span>
							</div>
							<p class="text-sm text-ink-2 whitespace-pre-wrap leading-relaxed">{{ reply.content }}</p>
						</div>
					</div>
				</div>

				<!-- Reply Form -->
				<div v-if="detailTicket.status !== 'closed'" class="border-t border-line pt-4">
					<label class="input-label">{{ $t('support.tickets.detail.replyLabel') }}</label>
					<n-input
						v-model:value="detailReplyContent"
						type="textarea"
						:rows="3"
						:placeholder="$t('support.tickets.detail.replyPlaceholder')"
						@keyup.ctrl.enter="handleDetailReply"
					/>
					<div class="flex justify-end mt-2">
						<button
							class="btn btn-primary btn-sm"
							:disabled="detailReplyLoading || !detailReplyContent.trim()"
							@click="handleDetailReply"
						>
							{{ detailReplyLoading ? $t('support.tickets.detail.sending') : $t('support.tickets.detail.reply') }}
						</button>
					</div>
				</div>
			</div>
		</BaseModal>
	</div>
</template>
