<script setup lang="ts">
import { ref, reactive, onMounted, onBeforeUnmount, inject, computed, h } from 'vue'
import { useRouter } from 'vue-router'
import type { DataTableColumns } from 'naive-ui'
import request from '@/utils/request'
import { tableScrollX } from '@/utils/renderUtils'
import { formatBilling } from '@/composables/useCurrency'
import Icon from '@/components/common/Icon.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'

interface ModelItem { model_id: string; model_name: string; category: string }
interface ComparisonItem {
	model_name: string
	requests: number
	success_rate: number
	avg_latency_ms: number
	p95_latency_ms: number
	total_cost: number
	avg_cost_per_request: number
	input_tokens: number
	output_tokens: number
	score: number
	is_recommended: boolean
}
interface TrendDetail { model_name: string; requests: number; cost: number; latency_ms: number }
interface TrendDay { date: string; details: TrendDetail[] }

const loading = ref(false)
const models = ref<ModelItem[]>([])
const selectedModels = ref<string[]>([])
const days = ref(7)
const dayOptions = [7, 30, 90]

const items = ref<ComparisonItem[]>([])
const trends = ref<TrendDay[]>([])
const summary = reactive({ total_requests: 0, total_cost: 0, recommended: '', reason: '' })

const router = useRouter()
const registerBackButton = inject<(config: { title: string; handler: () => void }) => void>('registerBackButton')
const unregisterBackButton = inject<() => void>('unregisterBackButton')

onMounted(() => {
	registerBackButton?.({
		title: '返回可用模型',
		handler: () => router.push('/tenant/models'),
	})
	loadModels()
})

onBeforeUnmount(() => {
	unregisterBackButton?.()
})

async function loadModels() {
	try {
		const res = await request.get('/tenant/models')
		if (res.data?.code === 0) {
			models.value = (res.data.data.list || []).filter((m: ModelItem) => m.category === 'chat')
		}
	} catch (e) { console.error(e) }
}

const canCompare = computed(() => selectedModels.value.length >= 2 && selectedModels.value.length <= 4)

function toggleModel(name: string) {
	const idx = selectedModels.value.indexOf(name)
	if (idx >= 0) {
		selectedModels.value.splice(idx, 1)
	} else if (selectedModels.value.length < 4) {
		selectedModels.value.push(name)
	}
}

async function compare() {
	if (!canCompare.value) return
	loading.value = true
	try {
		const params = new URLSearchParams()
		params.set('models', selectedModels.value.join(','))
		params.set('days', String(days.value))
		const res = await request.get(`/tenant/model-comparison?${params}`)
		if (res.data?.code === 0) {
			const data = res.data.data
			items.value = data.items || []
			trends.value = data.trends || []
			summary.total_requests = data.summary.total_requests
			summary.total_cost = data.summary.total_cost
			summary.recommended = data.summary.recommended
			summary.reason = data.summary.reason
		}
	} catch (e) { console.error(e) } finally {
		loading.value = false
	}
}

// Find best value in a column for highlighting
function isBest(item: ComparisonItem, field: keyof ComparisonItem): boolean {
	if (items.value.length < 2) return false
	const values = items.value.filter(i => i.requests > 0).map(i => Number(i[field]))
	if (values.length === 0) return false
	const val = Number(item[field])
	if (field === 'success_rate' || field === 'score') return val === Math.max(...values)
	return val === Math.min(...values)
}

// 金额格式化统一走本位币（bil 层数据直显，formatBilling 内部读取响应式 displayCurrency 自动重渲染）
function formatCost(v: number): string {
	if (v < 0.01 && v > 0) return formatBilling(v, 6)
	return formatBilling(v, 4)
}

function formatPct(v: number): string {
	return v.toFixed(1) + '%'
}

// Simple trend chart via ASCII-like bars
const chartDays = computed(() => {
	if (trends.value.length === 0) return []
	return trends.value.slice(-14)
})

function getTrendCost(day: TrendDay, modelName: string): number {
	const d = day.details.find(x => x.model_name === modelName)
	return d?.cost || 0
}

function getTrendLatency(day: TrendDay, modelName: string): number {
	const d = day.details.find(x => x.model_name === modelName)
	return d?.latency_ms || 0
}

const maxTrendCost = computed(() => {
	let max = 0
	for (const day of chartDays.value) {
		for (const d of day.details) {
			if (d.cost > max) max = d.cost
		}
	}
	return max || 1
})

const modelColors = ['#7b8ff5', '#f7b955', '#5b9df9', '#f6a5c0']
function modelColor(idx: number): string {
	return modelColors[idx % modelColors.length]
}

// NDataTable 列定义
const columns = computed<DataTableColumns<ComparisonItem>>(() => [
	{
		title: '模型',
		key: 'model_name',
		width: 160,
		render: (row) =>
			h('div', { class: 'flex items-center gap-2' }, [
				h('span', { class: 'font-medium text-ink text-sm' }, row.model_name),
				row.is_recommended ? h('span', { class: 'badge badge-success text-xs' }, '推荐') : undefined,
			]),
	},
	{
		title: '请求数',
		key: 'requests',
		width: 110,
		render: (row) =>
			h(
				'span',
				{ class: isBest(row, 'requests') && row.requests > 0 ? 'text-emerald-600 font-medium' : '' },
				row.requests > 0 ? row.requests.toLocaleString() : '-'
			),
	},
	{
		title: '成功率',
		key: 'success_rate',
		width: 120,
		render: (row) =>
			h(
				'span',
				{ class: isBest(row, 'success_rate') && row.requests > 0 ? 'text-emerald-600 font-medium' : '' },
				row.requests > 0 ? formatPct(row.success_rate) : '-'
			),
	},
	{
		title: '平均延迟',
		key: 'avg_latency_ms',
		width: 130,
		render: (row) =>
			h(
				'span',
				{ class: isBest(row, 'avg_latency_ms') && row.requests > 0 ? 'text-emerald-600 font-medium' : '' },
				row.requests > 0 ? Math.round(row.avg_latency_ms) + 'ms' : '-'
			),
	},
	{
		title: 'P95 延迟',
		key: 'p95_latency_ms',
		width: 130,
		render: (row) =>
			h(
				'span',
				{ class: isBest(row, 'p95_latency_ms') && row.requests > 0 ? 'text-emerald-600 font-medium' : '' },
				row.requests > 0 ? Math.round(row.p95_latency_ms) + 'ms' : '-'
			),
	},
	{
		title: '总费用',
		key: 'total_cost',
		width: 120,
		render: (row) =>
			h(
				'span',
				{ class: isBest(row, 'total_cost') && row.requests > 0 ? 'text-emerald-600 font-medium' : '' },
				row.requests > 0 ? formatCost(row.total_cost) : '-'
			),
	},
	{
		title: '平均费用/次',
		key: 'avg_cost_per_request',
		width: 150,
		render: (row) =>
			h(
				'span',
				{ class: isBest(row, 'avg_cost_per_request') && row.requests > 0 ? 'text-emerald-600 font-medium' : '' },
				row.requests > 0 ? formatCost(row.avg_cost_per_request) : '-'
			),
	},
	{
		title: 'Token',
		key: 'token',
		width: 160,
		render: (row) =>
			h(
				'span',
				{ class: 'text-xs text-ink-3' },
				row.requests > 0 ? (row.input_tokens + row.output_tokens).toLocaleString() : '-'
			),
	},
	{
		title: '评分',
		key: 'score',
		width: 110,
		render: (row) =>
			row.requests > 0
				? h(
						'span',
						{ class: ['badge', row.score >= 70 ? 'badge-success' : row.score >= 40 ? 'badge-warning' : 'badge-gray'] },
						row.score.toFixed(0)
				  )
				: h('span', { class: 'text-ink-weak' }, '-'),
	},
])
</script>

<template>
	<div>
		<div class="page-header">
			<h1 class="page-title">模型对比</h1>
			<p class="page-description">对比不同模型的费用、延迟和成功率，选择最适合您的模型</p>
		</div>

		<!-- Model Selection -->
		<div class="card mb-6">
			<div class="card-header">
				<h3 class="text-sm font-semibold text-ink">选择模型</h3>
				<span class="text-xs text-ink-3">已选 {{ selectedModels.length }} / 4</span>
			</div>
			<div class="card-body">
				<div class="flex flex-wrap gap-2 mb-4">
					<button
						v-for="m in models"
						:key="m.model_id"
						@click="toggleModel(m.model_id)"
						class="badge border transition-all cursor-pointer text-sm px-3 py-1.5"
						:class="selectedModels.includes(m.model_id)
							? 'bg-primary-50 text-primary-700 border-primary-300 shadow-sm'
							: 'bg-surface text-ink-2 border-line hover:border-line-strong'"
					>
						{{ m.model_name || m.model_id }}
					</button>
				</div>
				<div class="flex items-center gap-4">
					<div class="flex items-center gap-2">
						<span class="text-sm text-ink-3">时间范围</span>
						<div class="tabs !inline-flex">
							<button
								v-for="d in dayOptions"
								:key="d"
								@click="days = d"
								class="tab !px-3 !py-1 text-xs"
								:class="days === d ? 'tab-active' : ''"
							>
								{{ d }}天
							</button>
						</div>
					</div>
					<button
						class="btn btn-primary"
						:disabled="!canCompare || loading"
						@click="compare"
					>
						<Icon v-if="loading" name="refresh" size="sm" class="animate-spin" />
						<Icon v-else name="chart" size="sm" />
						开始对比
					</button>
				</div>
			</div>
		</div>

		<!-- Results -->
		<template v-if="items.length > 0">
			<!-- Summary -->
			<div class="grid grid-cols-1 sm:grid-cols-3 gap-4 mb-6">
				<div class="stat-card flex items-center gap-4">
					<div class="stat-icon stat-icon-primary">
						<Icon name="chart" size="lg" />
					</div>
					<div class="min-w-0 flex-1 text-right">
						<div class="stat-value">{{ summary.total_requests.toLocaleString() }}</div>
						<div class="stat-label">总请求数</div>
					</div>
				</div>
				<div class="stat-card flex items-center gap-4">
					<div class="stat-icon stat-icon-warning">
						<Icon name="creditCard" size="lg" />
					</div>
					<div class="min-w-0 flex-1 text-right">
						<div class="stat-value">{{ formatCost(summary.total_cost) }}</div>
						<div class="stat-label">总费用</div>
					</div>
				</div>
				<div class="stat-card flex items-center gap-4">
					<div class="stat-icon stat-icon-success">
						<Icon name="checkCircle" size="lg" />
					</div>
					<div class="min-w-0 flex-1 text-right">
						<div class="stat-value">{{ summary.recommended || '-' }}</div>
						<div class="stat-label">{{ summary.reason || '推荐模型' }}</div>
					</div>
				</div>
			</div>

			<!-- Comparison Table -->
			<div class="card mb-6">
				<div class="card-header">
					<h3 class="text-sm font-semibold text-ink">详细对比</h3>
				</div>
				<div class="table-container">
					<ResponsiveDataTable
						:show-pagination="false"
						:columns="columns"
						:scroll-x="tableScrollX(columns)"
						:data="items"
						:row-key="(row: ComparisonItem) => row.model_name"
						card-title-key="model_name"
						card-badge-key="score"
						:card-fields="['requests', 'success_rate', 'avg_latency_ms', 'p95_latency_ms', 'total_cost', 'avg_cost_per_request', { key: 'token', full: true }]"
					>
						<template #empty>
							<div class="empty-state">
								<p class="text-sm text-ink-3">暂无对比数据</p>
							</div>
						</template>
					</ResponsiveDataTable>
				</div>
			</div>

			<!-- Trend Chart (CSS bars) -->
			<div v-if="chartDays.length > 0" class="card">
				<div class="card-header">
					<h3 class="text-sm font-semibold text-ink">费用趋势</h3>
					<span class="text-xs text-ink-3">最近 {{ chartDays.length }} 天</span>
				</div>
				<div class="card-body">
					<div class="flex items-end gap-1 h-40">
						<div v-for="(day, di) in chartDays" :key="day.date" class="flex-1 flex flex-col items-center gap-1">
							<div class="flex gap-0.5 items-end h-32">
								<template v-for="(model, mi) in selectedModels" :key="model">
									<div
										class="w-2 rounded-t transition-all"
										:style="{
											height: Math.max(2, (getTrendCost(day, model) / maxTrendCost) * 120) + 'px',
											backgroundColor: modelColor(mi),
										}"
										:title="`${model}: ${formatBilling(getTrendCost(day, model), 4)}`"
									></div>
								</template>
							</div>
							<span class="text-xs text-ink-3 truncate w-full text-center">{{ day.date.slice(5) }}</span>
						</div>
					</div>
					<!-- Legend -->
					<div class="flex gap-4 mt-3 justify-center">
						<div v-for="(model, mi) in selectedModels" :key="model" class="flex items-center gap-1.5">
							<div class="w-3 h-3 rounded-sm" :style="{ backgroundColor: modelColor(mi) }"></div>
							<span class="text-xs text-ink-2">{{ model }}</span>
						</div>
					</div>
				</div>
			</div>
		</template>

		<!-- Empty State -->
		<div v-else-if="!loading" class="card">
			<div class="empty-state">
				<div class="empty-state-icon">
					<Icon name="chart" size="xl" />
				</div>
				<h3 class="empty-state-title">选择模型开始对比</h3>
				<p class="empty-state-description">选择 2-4 个模型，设定时间范围，点击「开始对比」查看详细数据</p>
			</div>
		</div>
	</div>
</template>
