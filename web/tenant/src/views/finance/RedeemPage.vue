<script setup lang="ts">
import { ref, onMounted, computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NInput } from 'naive-ui'
import Icon from '@/components/common/Icon.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import { renderBadge, tableScrollX } from '@/utils/renderUtils'
import request from '@/utils/request'
import { formatBilling } from '@/composables/useCurrency'
import { tr } from '@/i18n'

const code = ref('')
const loading = ref(false)
const result = ref<any>(null)
const error = ref('')
const recentRedemptions = ref<any[]>([])
const historyLoading = ref(false)

// 兑换类型枚举显示名：键保持原值，未知值回退原值
const typeLabels = computed<Record<string, string>>(() => ({
	quota: tr('finance.redeem.typeQuota'),
	plan: tr('finance.redeem.typePlan'),
	duration: tr('finance.redeem.typeDuration'),
}))
const typeBadgeClasses: Record<string, string> = { quota: 'badge-success', plan: 'badge-primary', duration: 'badge-warning' }

async function handleRedeem() {
	if (!code.value.trim()) {
		error.value = tr('finance.redeem.errRequired')
		return
	}
	loading.value = true
	error.value = ''
	result.value = null
	try {
		const res: any = await request.post('/tenant/redemptions/redeem', { code: code.value.trim() })
		result.value = res.data?.data
		code.value = ''
		await fetchHistory()
	} catch {
		// interceptor handles error toast
	} finally {
		loading.value = false
	}
}

async function fetchHistory() {
	historyLoading.value = true
	try {
		const res: any = await request.get('/tenant/redemptions/usages', {
			params: { page: 1, page_size: 10 }
		})
		recentRedemptions.value = res.data?.data?.list || []
	} catch {
		// ignore
	} finally {
		historyLoading.value = false
	}
}

// NDataTable 列定义（无分页，固定最近 10 条）
const columns = computed<DataTableColumns<any>>(() => [
	{
		title: tr('finance.redeem.colCode'),
		key: 'code',
		width: 180,
		render: (row) => h('span', { class: 'font-mono text-xs' }, row.code || '-'),
	},
	{
		title: tr('finance.redeem.colType'),
		key: 'type',
		width: 110,
		render: (row) => renderBadge(row.type, typeLabels.value, typeBadgeClasses),
	},
	{
		title: tr('finance.redeem.colValue'),
		key: 'value',
		width: 130,
		// 兑换码面值属 bil 层（本位币），兑换入账恒为正数
		render: (row) =>
			row.type === 'quota'
				? h('span', { class: 'font-mono' }, formatBilling(row.value, 6, true))
				: h('span', { class: 'font-mono' }, '-'),
	},
	{
		title: tr('finance.tx.time'),
		key: 'created_at',
		width: 170,
		render: (row) => h('span', { class: 'text-ink-3 text-xs' }, row.created_at?.substring(0, 16)),
	},
])

onMounted(fetchHistory)
</script>

<template>
	<div>
		<div class="page-header">
			<h1 class="page-title">{{ $t('route.redeem.title') }}</h1>
			<p class="page-description">{{ $t('finance.redeem.intro') }}</p>
		</div>

		<div class="card mb-6 p-6">
			<h2 class="text-lg font-semibold text-ink mb-1">{{ $t('finance.redeem.inputTitle') }}</h2>
			<p class="text-sm text-ink-3 mb-4">{{ $t('finance.redeem.sourceHint') }}</p>

			<div class="flex gap-3">
				<div class="flex-1">
					<n-input
						v-model:value="code"
						type="text"
						class="font-mono"
						:placeholder="$t('finance.redeem.inputPlaceholder')"
						:maxlength="32"
						@keyup.enter="handleRedeem"
					/>
				</div>
				<button
					class="btn btn-primary"
					:disabled="loading || !code.trim()"
					@click="handleRedeem"
				>
					<Icon v-if="loading" name="refresh" size="sm" class="animate-spin" />
					<Icon v-else name="check" size="sm" />
					{{ loading ? $t('finance.redeem.redeeming') : $t('finance.redeem.redeemNow') }}
				</button>
			</div>

			<!-- Error -->
			<div v-if="error" class="mt-3 flex items-center gap-2 text-sm text-red-600 bg-red-50 rounded-lg px-3 py-2">
				<Icon name="xCircle" size="sm" />
				{{ error }}
			</div>

			<!-- Success -->
			<div v-if="result" class="mt-3 flex items-center gap-2 text-sm text-emerald-700 bg-emerald-50 rounded-lg px-3 py-2">
				<Icon name="checkCircle" size="sm" />
				{{ $t('finance.redeem.successTitle') }}
				<span v-if="result.type === 'quota'" class="font-medium">
					{{ $t('finance.redeem.gotQuota', { amount: result.credited?.toLocaleString() }) }}
				</span>
				<span v-else-if="result.type === 'plan'" class="font-medium">
					{{ $t('finance.redeem.gotPlan', { months: result.months }) }}
				</span>
				<span v-else-if="result.type === 'duration'" class="font-medium">
					{{ $t('finance.redeem.gotDuration', { days: result.extended_days }) }}
				</span>
			</div>
		</div>

		<!-- Recent redemption history -->
		<div class="card">
			<div class="card-header">
				<h3 class="text-base font-semibold text-ink">{{ $t('finance.redeem.historyTitle') }}</h3>
			</div>

			<ResponsiveDataTable
				:show-pagination="false"
				:loading="historyLoading"
				:columns="columns"
				:scroll-x="tableScrollX(columns)"
				:data="recentRedemptions"
				:row-key="(row: any) => row.id"
				card-title-key="code"
				card-badge-key="type"
				card-subtitle-key="created_at"
				:card-fields="['value']"
			>
				<template #empty>
					<div class="flex flex-col items-center justify-center px-4 py-12 text-center">
						<div class="mb-4 text-ink-weak">
							<Icon name="document" size="xl" />
						</div>
						<p class="text-sm text-ink-3">{{ $t('finance.redeem.historyEmpty') }}</p>
					</div>
				</template>
			</ResponsiveDataTable>
		</div>
	</div>
</template>
