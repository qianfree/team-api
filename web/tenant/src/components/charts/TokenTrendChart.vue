<script setup lang="ts">
import { computed, ref } from 'vue'
import { Line } from 'vue-chartjs'
import {
	CategoryScale,
	Chart as ChartJS,
	Filler,
	Legend,
	LinearScale,
	LineElement,
	PointElement,
	Title,
	Tooltip,
	type ChartData,
	type ChartOptions,
} from 'chart.js'
import Icon from '@/components/common/Icon.vue'
import { formatBilling } from '@/composables/useCurrency'
import { formatNumber } from '@/utils/renderUtils'
import { useThemeStore } from '@/stores/theme'
import { tr } from '@/i18n'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Title, Tooltip, Legend, Filler)

const themeStore = useThemeStore()

const props = withDefaults(defineProps<{
	data?: Array<{
		date: string
		input_tokens: number
		output_tokens: number
		total_cost: number
		requests: number
	}>
	loading?: boolean
	days?: number
	title?: string
	subtitle?: string
}>(), {
	data: () => [],
	days: 7,
	title: tr('layout.trend.title'),
	subtitle: tr('layout.trend.subtitle'),
})

const emit = defineEmits<{
	changeDays: [days: number]
}>()

type MetricKey = 'cost' | 'tokens' | 'requests'

// 单轴 + 度量切换：原实现把「Token 用量」挂左轴、「请求数」挂右轴，
// 两条不同量纲的线共用一张图，交叉点与相对高低都不代表任何含义。
// 改为一次只画一个度量，纵轴含义始终唯一。
const METRICS: Record<MetricKey, {
	label: string
	color: string
	soft: string
	value: (item: { input_tokens: number; output_tokens: number; total_cost: number; requests: number }) => number
	format: (value: number) => string
}> = {
	cost: {
		label: tr('layout.trend.metricCost'),
		color: '#14b8a6',
		soft: 'rgba(20, 184, 166, 0.12)',
		value: (item) => Number(item.total_cost) || 0,
		// 金额一律走本位币格式化，精度规则与 ModelDistChart 保持一致
		format: (value) => (value === 0 || value >= 1 ? formatBilling(value, 2) : formatBilling(value, 4)),
	},
	tokens: {
		label: 'Token',
		color: '#8b5cf6',
		soft: 'rgba(139, 92, 246, 0.12)',
		value: (item) => (Number(item.input_tokens) || 0) + (Number(item.output_tokens) || 0),
		format: (value) => formatNumber(value),
	},
	requests: {
		label: tr('layout.trend.metricRequests'),
		color: '#3b82f6',
		soft: 'rgba(59, 130, 246, 0.12)',
		value: (item) => Number(item.requests) || 0,
		format: (value) => formatNumber(value),
	},
}

const METRIC_ORDER: MetricKey[] = ['cost', 'tokens', 'requests']

const metric = ref<MetricKey>('cost')
const activeMetric = computed(() => METRICS[metric.value])

// canvas 内的颜色读不到 CSS 变量，这里按主题取当前语义色。
// 之前是硬编码靛蓝（tooltip rgba(30,36,61)、点填充 #1e293b），与新暗色底不同族，
// 暗色下 tooltip 会泛蓝、折线上的点像"贴了块蓝补丁"。
function themeToken(name: string, fallback: string): string {
	if (typeof window === 'undefined') return fallback
	const value = getComputedStyle(document.body).getPropertyValue(name).trim()
	return value || fallback
}

const chartColors = computed(() => {
	// 依赖 isDark 触发重算：切主题时重新读一次 CSS 变量
	void themeStore.isDark
	return {
		tooltipBg: themeToken('--color-surface-3', '#2c3745'),
		tooltipBorder: themeToken('--color-line-strong', '#44576b'),
		tick: themeToken('--color-ink-4', '#73859e'),
		grid: themeStore.isDark ? 'rgba(148, 163, 184, 0.12)' : 'rgba(148, 163, 184, 0.2)',
		pointFill: themeToken('--color-surface', '#171e25'),
	}
})

type TrendPoint = {
	date: string
	input_tokens: number
	output_tokens: number
	total_cost: number
	requests: number
}

const DATE_RE = /^(\d{4})-(\d{2})-(\d{2})/

function parseLocalDate(dateStr: string): Date | null {
	const match = DATE_RE.exec(dateStr)
	if (!match) return null
	const year = Number(match[1])
	const month = Number(match[2])
	const day = Number(match[3])
	const parsed = new Date(year, month - 1, day)
	return Number.isNaN(parsed.getTime()) ? null : parsed
}

function formatIsoDate(date: Date): string {
	const y = date.getFullYear()
	const m = String(date.getMonth() + 1).padStart(2, '0')
	const d = String(date.getDate()).padStart(2, '0')
	return `${y}-${m}-${d}`
}

// 按完整日期序列补齐零消费日期，避免 X 轴跳过空档日期导致折线斜率与时间跨度失真
const filledData = computed<TrendPoint[]>(() => {
	if (props.data.length === 0) return []

	const byDate = new Map<string, TrendPoint>()
	let minDataDate: Date | null = null
	let maxDataDate: Date | null = null

	for (const item of props.data) {
		const parsed = parseLocalDate(item.date)
		if (!parsed) return props.data
		const key = formatIsoDate(parsed)
		byDate.set(key, { ...item, date: key })
		if (!minDataDate || parsed < minDataDate) minDataDate = parsed
		if (!maxDataDate || parsed > maxDataDate) maxDataDate = parsed
	}

	const now = new Date()
	const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
	const span = Math.max(1, props.days || 7)
	const defaultStart = new Date(today.getFullYear(), today.getMonth(), today.getDate() - (span - 1))

	const start = minDataDate && minDataDate < defaultStart ? minDataDate : defaultStart
	const end = maxDataDate && maxDataDate > today ? maxDataDate : today

	const series: TrendPoint[] = []
	const cursor = new Date(start.getFullYear(), start.getMonth(), start.getDate())
	while (cursor <= end) {
		const key = formatIsoDate(cursor)
		series.push(
			byDate.get(key) ?? {
				date: key,
				input_tokens: 0,
				output_tokens: 0,
				total_cost: 0,
				requests: 0,
			},
		)
		cursor.setDate(cursor.getDate() + 1)
	}
	return series
})

// canvas 对读屏不可见，用文字概要替代（峰值/最新/合计，信息等价于看图）
const chartSummary = computed(() => {
	const cfg = activeMetric.value
	const series = filledData.value
	if (series.length === 0) return tr('layout.trend.summaryEmpty', { days: props.days, metric: cfg.label })
	const values = series.map((item) => cfg.value(item))
	const maxIdx = values.indexOf(Math.max(...values))
	return tr('layout.trend.summary', {
		days: props.days,
		metric: cfg.label,
		peak: cfg.format(values[maxIdx]),
		date: series[maxIdx].date,
		latest: cfg.format(values[values.length - 1]),
		total: cfg.format(values.reduce((a, b) => a + b, 0)),
	})
})

function formatDateLabel(date: string): string {
	const parts = date.split('-')
	return parts.length === 3 ? `${parts[1]}-${parts[2]}` : date
}

const chartData = computed<ChartData<'line'>>(() => {
	const cfg = activeMetric.value
	const series = filledData.value
	return {
		labels: series.map((item) => formatDateLabel(item.date)),
		datasets: [
			{
				label: cfg.label,
				data: series.map((item) => cfg.value(item)),
				borderColor: cfg.color,
				backgroundColor: cfg.soft,
				fill: true,
				tension: 0.3,
				cubicInterpolationMode: 'monotone',
				pointRadius: series.length >= 60 ? 1.5 : 2.5,
				pointHoverRadius: 5,
				pointBackgroundColor: chartColors.value.pointFill,
				pointBorderColor: cfg.color,
				pointBorderWidth: 2,
				borderWidth: 2.25,
			},
		],
	}
})

// 必须保持 computed：tooltip 与刻度回调要在 displayCurrency 变化时重新求值
const chartOptions = computed<ChartOptions<'line'>>(() => {
	const cfg = activeMetric.value
	return {
		responsive: true,
		maintainAspectRatio: false,
		interaction: { mode: 'index', intersect: false },
		animation: { duration: 650, easing: 'easeOutQuart' },
		plugins: {
			// 只有一条线时不需要图例——上方的度量切换器本身就是图例
			legend: { display: false },
			tooltip: {
				backgroundColor: chartColors.value.tooltipBg,
				borderColor: chartColors.value.tooltipBorder,
				borderWidth: 1,
				titleColor: themeToken('--color-ink', '#fcfdfd'),
				bodyColor: themeToken('--color-ink-2', '#ced2d9'),
				padding: 12,
				cornerRadius: 12,
				displayColors: true,
				callbacks: {
					label: (context) => `${cfg.label}: ${cfg.format(context.parsed.y ?? 0)}`,
				},
			},
		},
		scales: {
			x: {
				border: { display: false },
				grid: { display: false },
				ticks: {
					color: chartColors.value.tick,
					font: { size: 10 },
					maxRotation: 0,
					autoSkip: true,
					maxTicksLimit: props.days <= 7 ? 7 : 10,
				},
			},
			y: {
				position: 'left',
				border: { display: false },
				grid: { color: chartColors.value.grid, lineWidth: 1 },
				ticks: {
					color: chartColors.value.tick,
					font: { size: 10 },
					padding: 8,
					callback: (value) => cfg.format(Number(value) || 0),
				},
				beginAtZero: true,
			},
		},
	}
})
</script>

<template>
	<div class="card card-prominent p-5 sm:p-6">
		<div class="mb-3 flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
			<div>
				<h2 class="text-base font-semibold text-ink">{{ title }}</h2>
				<p class="mt-0.5 text-xs text-ink-3">{{ subtitle }}</p>
			</div>

			<div class="flex flex-wrap items-center gap-2">
				<div class="inline-flex w-fit items-center gap-1 rounded-xl bg-surface-3 p-1" role="group" :aria-label="$t('layout.trend.metricGroupAria')">
					<button
						v-for="key in METRIC_ORDER"
						:key="key"
						type="button"
						class="rounded-lg px-3 py-1.5 text-xs font-medium transition-all"
						:class="metric === key ? 'bg-surface text-ink shadow-sm' : 'text-ink-3 hover:text-ink-2'"
						:aria-pressed="metric === key"
						@click="metric = key"
					>
						{{ METRICS[key].label }}
					</button>
				</div>

				<div class="inline-flex w-fit items-center gap-1 rounded-xl border border-line bg-surface/60 p-1 shadow-sm" role="group" :aria-label="$t('layout.trend.rangeGroupAria')">
					<button
						v-for="option in [7, 30, 90]"
						:key="option"
						type="button"
						class="rounded-lg px-3 py-1.5 text-xs font-medium transition-all"
						:class="days === option ? 'bg-surface text-primary-600 shadow-sm' : 'text-ink-3 hover:text-ink-2'"
						:aria-pressed="days === option"
						@click="emit('changeDays', option)"
					>
						{{ $t('layout.trend.days', { n: option }) }}
					</button>
				</div>
			</div>
		</div>

		<div v-if="loading" class="flex h-[300px] items-center justify-center" role="status" aria-live="polite">
			<div class="spinner h-8 w-8 text-primary-500"></div>
			<span class="sr-only">{{ $t('layout.common.loadingPlain') }}</span>
		</div>
		<div v-else-if="data.length === 0" class="flex h-[300px] flex-col items-center justify-center text-ink-3" role="status">
			<div class="flex h-14 w-14 items-center justify-center rounded-2xl bg-primary-500/10 text-primary-400">
				<Icon name="chart" size="lg" />
			</div>
			<p class="mt-3 text-sm font-medium text-ink-3">{{ $t('layout.trend.empty') }}</p>
			<p class="mt-1 text-xs">{{ $t('layout.trend.emptyHint') }}</p>
		</div>
		<div v-else class="h-[300px]" role="img" :aria-label="chartSummary">
			<Line :data="chartData" :options="chartOptions" />
		</div>
	</div>
</template>
