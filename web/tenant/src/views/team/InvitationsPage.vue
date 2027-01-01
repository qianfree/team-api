<script setup lang="ts">
import { ref, computed, onMounted, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NButton } from 'naive-ui'
import { useRouter } from 'vue-router'
import { useTenantAuthStore } from '@/stores/tenant-auth'
import Icon from '@/components/common/Icon.vue'
import TeamLockedBanner from '@/components/common/TeamLockedBanner.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import { renderBadge, tableScrollX } from '@/utils/renderUtils'
import request from '@/utils/request'
import { toast } from '@/utils/toast'
import { tr } from '@/i18n'

const router = useRouter()
const authStore = useTenantAuthStore()
const teamEnabled = computed(() => !!authStore.tenant?.team_enabled)

interface InvitationItem {
	id: number
	code: string
	role: string
	status: string
	invite_url: string
	expires_at: string
	max_uses: number
	use_count: number
	created_at: string
	creator_name: string
}

const invitations = ref<InvitationItem[]>([])
const loading = ref(false)
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const roleBadgeClass: Record<string, string> = {
	owner: 'badge-primary',
	admin: 'badge-warning',
	member: 'badge-gray',
}

const roleLabel: Record<string, string> = {
	owner: tr('team.role.owner'),
	admin: tr('team.role.admin'),
	member: tr('team.role.member'),
}

const statusBadgeMap: Record<string, string> = {
	active: 'badge-primary',
	pending: 'badge-primary',
	exhausted: 'badge-success',
	used: 'badge-success',
	expired: 'badge-gray',
	revoked: 'badge-danger',
}
const statusLabelMap: Record<string, string> = {
	active: tr('team.inviteStatus.active'),
	pending: tr('team.inviteStatus.pending'),
	exhausted: tr('team.inviteStatus.exhausted'),
	used: tr('team.inviteStatus.used'),
	expired: tr('team.inviteStatus.expired'),
	revoked: tr('team.inviteStatus.revoked'),
}

async function fetchInvitations() {
	loading.value = true
	try {
		const res: any = await request.get('/tenant/members/invitations', {
			params: { page: page.value, page_size: pageSize.value },
		})
		const raw = res.data?.data
		invitations.value = raw?.list || []
		total.value = raw?.total || 0
	} catch {
		invitations.value = []
	} finally {
		loading.value = false
	}
}

function copyInvitationLink(url: string) {
	navigator.clipboard.writeText(url)
	toast.success(tr('team.invitations.copied'))
}

async function revokeInvitation(id: number) {
	try {
		await request.delete(`/tenant/members/invitations/${id}`)
		toast.success(tr('team.invitations.revoked'))
		fetchInvitations()
	} catch {
	}
}

// NDataTable 列定义
const columns = computed<DataTableColumns<InvitationItem>>(() => [
	{ title: tr('team.invitations.colCode'), key: 'code', width: 160, render: (row) => h('span', { class: 'font-mono text-xs' }, row.code) },
	{ title: tr('team.invitations.colRole'), key: 'role', width: 110, render: (row) => renderBadge(row.role, roleLabel, roleBadgeClass) },
	{ title: tr('team.invitations.colStatus'), key: 'status', width: 110, render: (row) => renderBadge(row.status, statusLabelMap, statusBadgeMap) },
	{
		title: tr('team.invitations.colUsed'),
		key: 'use_count',
		width: 100,
		render: (row) => h('span', { class: 'text-ink-2 text-sm' }, `${row.use_count} / ${row.max_uses === 0 ? '∞' : row.max_uses}`),
	},
	{ title: tr('team.invitations.colCreator'), key: 'creator_name', width: 130, render: (row) => h('span', { class: 'text-ink-3' }, row.creator_name || '--') },
	{ title: tr('team.invitations.colExpiresAt'), key: 'expires_at', width: 170, render: (row) => h('span', { class: 'text-ink-3 text-xs' }, row.expires_at || tr('team.invitations.neverExpires')) },
	{ title: tr('team.invitations.colCreatedAt'), key: 'created_at', width: 170, render: (row) => h('span', { class: 'text-ink-3 text-xs' }, row.created_at) },
	{
		title: tr('team.invitations.colActions'),
		key: 'actions',
		width: 120,
		align: 'right',
		render: (row) =>
			h('div', { class: 'flex items-center justify-end gap-1' }, [
				row.status === 'active' && row.invite_url
					? h(
							NButton,
							{ text: true, size: 'small', type: 'primary', onClick: () => copyInvitationLink(row.invite_url) },
							{ default: () => tr('team.invitations.copy') }
						)
					: null,
				row.status === 'active'
					? h(
							NButton,
							{ text: true, size: 'small', type: 'error', onClick: () => revokeInvitation(row.id) },
							{ default: () => tr('team.invitations.revoke') }
						)
					: null,
			]),
	},
])

function handlePageSizeChange() {
	page.value = 1
	fetchInvitations()
}

onMounted(() => {
	fetchInvitations()
})
</script>

<template>
	<TeamLockedBanner v-if="!teamEnabled" />
	<div v-else class="viewport-table-page space-y-6">
		<!-- Page Header -->
		<div class="page-header flex items-center justify-between">
			<div>
				<div class="flex items-center gap-2 mb-1">
					<button
						@click="router.push('/tenant/members')"
						class="btn btn-ghost btn-sm text-ink-3 hover:text-ink-2 -ml-2"
					>
						<Icon name="chevronLeft" size="sm" />
						{{ $t('route.members.title') }}
					</button>
				</div>
				<h1 class="page-title">{{ $t('route.invitations.title') }}</h1>
				<p class="page-description">{{ $t('team.invitations.description') }}</p>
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
				:data="invitations"
				:row-key="(row: InvitationItem) => row.id"
				card-title-key="code"
				card-badge-key="status"
				card-subtitle-key="created_at"
				:card-fields="['role', 'use_count', 'creator_name', { key: 'expires_at', full: true }]"
				card-actions-key="actions"
				@update:page="fetchInvitations"
				@update:page-size="handlePageSizeChange"
			>
				<template #empty>
					<div class="empty-state">
						<Icon name="document" size="xl" class="empty-state-icon" />
						<p class="empty-state-title">{{ $t('team.invitations.emptyTitle') }}</p>
						<p class="empty-state-description">{{ $t('team.invitations.emptyDesc') }}</p>
					</div>
				</template>
			</ResponsiveDataTable>
		</div>
	</div>
</template>
