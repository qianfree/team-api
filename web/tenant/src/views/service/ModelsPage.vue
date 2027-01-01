<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { NInput } from 'naive-ui'
import { useRouter } from 'vue-router'
import Icon from '@/components/common/Icon.vue'
import VendorLogo from '@/components/common/VendorLogo.vue'
import request from '@/utils/request'
import { formatBilling } from '@/composables/useCurrency'
import { vendorMetaList, vendorLabel } from '@/constants/vendor'
import { tr } from '@/i18n'

const router = useRouter()

function goToPlayground() {
	router.push({ name: 'TenantPlayground' })
}

interface PricingTierItem {
	min_tokens: number
	max_tokens: number | null
	input_price: number
	output_price: number
}

interface TimePriceItem {
	name: string
	days?: number[] | null
	start_time?: string
	end_time?: string
	valid_from?: string
	valid_to?: string
	multiplier: number
	input_price?: number | null
	output_price?: number | null
	per_request_price?: number | null
	per_second_price?: number | null
}

interface ModelItem {
	id: number
	model_id: string
	model_name: string
	category: string
	/** 研发厂商枚举（openai/anthropic/alibaba 等，空串/未设置=未分类） */
	vendor?: string | null
	max_context_tokens: number
	max_output_tokens: number
	description: string
	tags: string
	capabilities: string
	billing_mode: string | null
	per_request_price: number | null
	per_second_prices?: Record<string, number> | null
	discount_ratio: number | null
	max_concurrency: number | null
	input_price: number | null
	output_price: number | null
	cache_read_price: number | null
	cache_creation_price: number | null
	pricing_tiers: PricingTierItem[]
	time_prices?: TimePriceItem[] | null
	discount_label?: string | null
	price_change_note?: string | null
}

// 能力枚举显示名：键保持原值，未知值回退原值
const capabilityLabel: Record<string, string> = {
	vision: tr('service.models.capVision'),
	function_calling: tr('service.models.capFunctionCalling'),
	parallel_function_calling: tr('service.models.capParallelFunctionCalling'),
	tool_choice: tr('service.models.capToolChoice'),
	response_schema: tr('service.models.capResponseSchema'),
	system_messages: tr('service.models.capSystemMessages'),
	prompt_caching: tr('service.models.capPromptCaching'),
	audio_input: tr('service.models.capAudioInput'),
	audio_output: tr('service.models.capAudioOutput'),
	pdf_input: tr('service.models.capPdfInput'),
	embedding_image: tr('service.models.capEmbeddingImage'),
	reasoning: tr('service.models.capReasoning'),
	web_search: tr('service.models.capWebSearch'),
}

function parseCapabilities(raw: string): string[] {
	if (!raw) return []
	try {
		const obj = JSON.parse(raw)
		return Object.entries(obj)
			.filter(([, v]) => v === true)
			.map(([k]) => k)
	} catch {
		return []
	}
}

function parseTags(raw: string): string[] {
	if (!raw) return []
	try {
		const arr = JSON.parse(raw)
		return Array.isArray(arr) ? arr : []
	} catch {
		return []
	}
}

const copiedId = ref('')

function copyModelId(id: string) {
	navigator.clipboard.writeText(id)
	copiedId.value = id
	setTimeout(() => {
		if (copiedId.value === id) copiedId.value = ''
	}, 1500)
}

const models = ref<ModelItem[]>([])
const loading = ref(false)
const searchQuery = ref('')
const activeCategory = ref('')
// 厂商多选：选中的厂商按 OR 过滤，空数组 = 不过滤（全部）
const activeVendors = ref<string[]>([])
const expandedPricingId = ref<number | null>(null)

function toggleVendor(vendor: string) {
	activeVendors.value = activeVendors.value.includes(vendor)
		? activeVendors.value.filter(v => v !== vendor)
		: [...activeVendors.value, vendor]
}

// 平铺厂商项：当前分类+搜索（忽略厂商筛选本身）下有模型的厂商，字典序在前、字典外原值追加；
// 已选厂商即使当前无匹配模型也保留，避免筛选生效但按钮消失导致无法取消
const vendorChips = computed(() => {
	const q = searchQuery.value.toLowerCase()
	const pool = models.value.filter(m =>
		(!activeCategory.value || m.category === activeCategory.value)
		&& (!q || m.model_id.toLowerCase().includes(q) || m.model_name.toLowerCase().includes(q)))
	const available = new Set(pool.map(m => m.vendor).filter((v): v is string => !!v))
	for (const v of activeVendors.value) available.add(v)
	const knownValues = new Set(vendorMetaList.map(v => v.value))
	const known = vendorMetaList.filter(v => available.has(v.value)).map(v => ({ value: v.value, label: v.label }))
	const unknown = [...available].filter(v => !knownValues.has(v)).map(v => ({ value: v, label: vendorLabel(v) }))
	return [...known, ...unknown]
})

function togglePricingExpand(id: number) {
	expandedPricingId.value = expandedPricingId.value === id ? null : id
}

// 模型分类复用 layout.modelCategory 词条
const categories = [
	{ value: '', label: tr('service.common.all') },
	{ value: 'chat', label: tr('layout.modelCategory.chat') },
	{ value: 'embedding', label: tr('layout.modelCategory.embedding') },
	{ value: 'image', label: tr('layout.modelCategory.image') },
	{ value: 'audio', label: tr('layout.modelCategory.audio') },
	{ value: 'video', label: tr('layout.modelCategory.video') },
	{ value: 'rerank', label: tr('layout.modelCategory.rerank') },
]

const categoryLabel: Record<string, string> = {
	chat: tr('layout.modelCategory.chat'),
	embedding: tr('layout.modelCategory.embedding'),
	image: tr('layout.modelCategory.image'),
	audio: tr('layout.modelCategory.audio'),
	video: tr('layout.modelCategory.video'),
	rerank: tr('layout.modelCategory.rerank'),
}

const categoryBadgeStyle: Record<string, string> = {
	chat: 'background:rgba(123,143,245,0.1);color:#6d80f0',
	embedding: 'background:rgba(139,92,246,0.1);color:#7c3aed',
	image: 'background:rgba(245,158,11,0.1);color:#d97706',
	audio: 'background:rgba(16,185,129,0.1);color:#059669',
	video: 'background:rgba(244,63,94,0.1);color:#e11d48',
	rerank: 'background:rgba(107,114,128,0.1);color:var(--color-ink-2)',
}

const filteredModels = computed(() => {
	let result = models.value
	if (activeCategory.value) {
		result = result.filter((m) => m.category === activeCategory.value)
	}
	if (activeVendors.value.length) {
		result = result.filter((m) => !!m.vendor && activeVendors.value.includes(m.vendor))
	}
	if (searchQuery.value) {
		const q = searchQuery.value.toLowerCase()
		result = result.filter(
			(m) =>
				m.model_id.toLowerCase().includes(q) ||
				m.model_name.toLowerCase().includes(q)
		)
	}
	return result
})

const groupedModels = computed(() => {
	const groups: Record<string, ModelItem[]> = {}
	for (const m of filteredModels.value) {
		const cat = m.category || 'other'
		if (!groups[cat]) groups[cat] = []
		groups[cat].push(m)
	}
	return groups
})

function formatTokens(n: number): string {
	if (n >= 1000000) return (n / 1000000).toFixed(1) + 'M'
	if (n >= 1000) return (n / 1000).toFixed(0) + 'K'
	return String(n)
}

// 价格格式化统一走本位币（bil 层定价直显，formatBilling 内部读取响应式 displayCurrency 自动重渲染）
function formatPrice(n: number | null): string {
	if (n == null || n === 0) return '-'
	return formatBilling(n, 2)
}

function formatTokenRange(min: number, max: number | null): string {
	const fmtMin = formatTokens(min)
	if (max == null) return fmtMin + '+'
	return fmtMin + ' ~ ' + formatTokens(max)
}

function hasPricing(m: ModelItem): boolean {
	if (m.billing_mode === 'per_request' && m.per_request_price != null) return true
	// special（特殊计费）与 per_second 同走输出矩阵判定：矩阵是输出生成组件的参考单价
	if ((m.billing_mode === 'per_second' || m.billing_mode === 'special') && m.per_second_prices && Object.keys(m.per_second_prices).length > 0) return true
	if (m.billing_mode === 'token' && (m.input_price != null || m.output_price != null)) return true
	if (m.billing_mode === 'tiered' && m.pricing_tiers?.length > 0) return true
	return false
}

// 按秒计费矩阵 → 排序后的规格列表（480p → 720p → 1080p → 数字序，"*" 兜底档排最后）
function perSecondEntries(m: ModelItem): Array<[string, number]> {
	if (!m.per_second_prices) return []
	return Object.entries(m.per_second_prices)
		.filter(([, v]) => Number(v) > 0)
		.sort(([a], [b]) => {
			if (a === '*') return 1
			if (b === '*') return -1
			return a.localeCompare(b, undefined, { numeric: true })
		})
}

function getTieredStartPrice(m: ModelItem): string {
	if (!m.pricing_tiers?.length) return '-'
	const first = m.pricing_tiers[0]
	if (first.input_price > 0 && first.output_price > 0) {
		return formatPrice(Math.min(first.input_price, first.output_price))
	}
	if (first.input_price > 0) return formatPrice(first.input_price)
	return formatPrice(first.output_price)
}

// ── 时段价目展示辅助（价格为后端换算好的展示价，前端直接渲染） ──

function daysLabel(days?: number[] | null): string {
	if (!days || days.length === 0) return tr('service.models.everyDay')
	const sorted = [...days].sort((a, b) => a - b)
	if (sorted.join(',') === '1,2,3,4,5') return tr('service.models.weekday')
	if (sorted.join(',') === '6,7') return tr('service.models.weekend')
	const names = ['', tr('service.models.dayMon'), tr('service.models.dayTue'), tr('service.models.dayWed'), tr('service.models.dayThu'), tr('service.models.dayFri'), tr('service.models.daySat'), tr('service.models.daySun')]
	return sorted.map((d) => names[d] || String(d)).join('、')
}

function timeWindow(tp: TimePriceItem): string {
	const parts: string[] = [daysLabel(tp.days)]
	if (tp.start_time && tp.end_time) parts.push(`${tp.start_time}~${tp.end_time}`)
	else parts.push(tr('service.models.allDay'))
	if (tp.valid_from) parts.push(tp.valid_to ? `${tp.valid_from}~${tp.valid_to}` : tr('service.models.validFromSuffix', { from: tp.valid_from }))
	return parts.join(' · ')
}

function timePriceText(m: ModelItem, tp: TimePriceItem): string {
	if (m.billing_mode === 'per_second' || m.billing_mode === 'special') return `${formatPrice(tp.per_second_price ?? null)}${tr('service.models.unitPerSecond')}`
	if (m.billing_mode === 'per_request') return `${formatPrice(tp.per_request_price ?? null)}${tr('service.models.unitPerRequest')}`
	if (m.billing_mode === 'tiered') return tr('service.models.tieredTimePrice', { input: formatPrice(tp.input_price ?? null), output: formatPrice(tp.output_price ?? null) })
	return tr('service.models.tokenTimePrice', { input: formatPrice(tp.input_price ?? null), output: formatPrice(tp.output_price ?? null) })
}

async function fetchModels() {
	loading.value = true
	try {
		const res: any = await request.get('/tenant/models')
		const raw = res.data?.data; models.value = Array.isArray(raw) ? raw : (raw?.data || raw?.list || [])
	} catch {
		// ignore
	} finally {
		loading.value = false
	}
}

onMounted(fetchModels)
</script>

<template>
	<div>
		<div class="page-header flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
			<div class="min-w-0">
				<h1 class="page-title">{{ $t('route.models.title') }}</h1>
				<p class="page-description">
					{{ $t('service.models.description') }}
					<a
						class="font-medium text-primary-600 hover:text-primary-700 underline underline-offset-2 transition-colors cursor-pointer"
						@click="goToPlayground"
					>{{ $t('route.playground.title') }}</a>
					{{ $t('service.models.descriptionSuffix') }}
				</p>
			</div>
			<div class="flex flex-wrap items-center gap-2.5 flex-shrink-0 self-start sm:self-auto">
				<router-link to="/marketplace" class="btn btn-secondary">
					<Icon name="grid" size="sm" />
					{{ $t('route.marketplace.title') }}
				</router-link>
				<router-link to="/tenant/model-comparison" class="btn btn-secondary">
					<Icon name="chart" size="sm" />
					{{ $t('route.modelComparison.title') }}
				</router-link>
			</div>
		</div>

		<!-- Filters -->
		<div class="card mb-6">
			<div class="flex flex-col gap-4 px-6 py-4 sm:flex-row sm:items-center sm:justify-between">
				<div class="tabs">
					<button
						v-for="cat in categories"
						:key="cat.value"
						class="tab"
						:class="{ 'tab-active': activeCategory === cat.value }"
						@click="activeCategory = cat.value"
					>
						{{ cat.label }}
						<span v-if="cat.value" class="ml-1 text-xs text-ink-3">
							({{ models.filter((m) => m.category === cat.value).length }})
						</span>
						<span v-else class="ml-1 text-xs text-ink-3">
							({{ models.length }})
						</span>
					</button>
				</div>
				<div class="w-full sm:w-64">
					<n-input v-model:value="searchQuery" type="text" :placeholder="$t('layout.apiKey.searchPlaceholder')">
						<template #prefix><Icon name="search" size="sm" class="text-ink-3" /></template>
					</n-input>
				</div>
			</div>

			<!-- 厂商平铺多选：只显示当前条件下有模型的厂商，点选过滤（OR），「全部」清空 -->
			<div v-if="vendorChips.length" class="flex flex-wrap items-center gap-2 border-t border-line-soft px-6 pb-4 pt-3">
				<span class="mr-1 text-xs font-medium text-ink-3">{{ $t('service.models.vendorLabel') }}</span>
				<button
					type="button"
					class="inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-medium transition-all duration-200 active:scale-[0.98]"
					:class="
						activeVendors.length === 0
							? 'border-transparent bg-gray-900 text-white'
							: 'border-line bg-surface text-ink-2 hover:border-primary-300 hover:text-primary-700'
					"
					@click="activeVendors = []"
				>
					{{ $t('service.common.all') }}
				</button>
				<button
					v-for="vendor in vendorChips"
					:key="vendor.value"
					type="button"
					class="inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-medium transition-all duration-200 active:scale-[0.98]"
					:class="
						activeVendors.includes(vendor.value)
							? 'border-transparent bg-gray-900 text-white'
							: 'border-line bg-surface text-ink-2 hover:border-primary-300 hover:text-primary-700'
					"
					@click="toggleVendor(vendor.value)"
				>
					<VendorLogo :vendor="vendor.value" size="xs" />
					{{ vendor.label }}
					<Icon v-if="activeVendors.includes(vendor.value)" name="check" size="xs" />
				</button>
			</div>
		</div>

		<!-- Loading -->
		<div v-if="loading" class="flex items-center justify-center py-12">
			<div class="spinner h-6 w-6 text-primary-500"></div>
		</div>

		<!-- Empty -->
		<div v-else-if="models.length === 0" class="card">
			<div class="empty-state">
				<Icon name="cube" size="xl" class="empty-state-icon" />
				<h3 class="empty-state-title">{{ $t('service.models.emptyTitle') }}</h3>
				<p class="empty-state-description">{{ $t('service.models.emptyHint') }}</p>
			</div>
		</div>

		<!-- No results after filter -->
		<div v-else-if="filteredModels.length === 0" class="card">
			<div class="empty-state">
				<Icon name="search" size="xl" class="empty-state-icon" />
				<h3 class="empty-state-title">{{ $t('service.models.noMatchTitle') }}</h3>
				<p class="empty-state-description">{{ $t('service.models.noMatchHint') }}</p>
			</div>
		</div>

		<!-- Model list grouped by category -->
		<div v-else class="space-y-6">
			<div v-for="(items, cat) in groupedModels" :key="cat">
				<h2 class="mb-3 text-sm font-semibold text-ink-3 uppercase tracking-wider">
					{{ categoryLabel[cat] || cat }}
					<span class="text-ink-weak">({{ items.length }})</span>
				</h2>
				<div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
					<div
						v-for="m in items"
						:key="m.id"
						class="card card-hover p-5 flex flex-col relative overflow-hidden"
					>
						<!-- Discount ribbon (top-right corner) -->
						<div
							v-if="m.discount_ratio && m.discount_ratio < 1"
							class="absolute top-3 -right-6 w-24 h-5 flex items-center justify-center"
							style="transform: rotate(45deg); background: linear-gradient(135deg, #f43f5e, #fb923c); box-shadow: 0 2px 8px rgba(244,63,94,0.35);"
						>
							<span class="text-white font-bold text-[10px] tracking-wide">
								{{ '-' + ((1 - m.discount_ratio) * 100).toFixed(0) + '%' }}
							</span>
						</div>

						<!-- Header: Vendor logo + Category badge + Model name -->
						<div class="flex items-center gap-2" :class="{ 'pr-14': m.discount_ratio && m.discount_ratio < 1 }">
							<VendorLogo :vendor="m.vendor" size="sm" class="shrink-0" />
							<span
								class="shrink-0 px-1.5 py-0.5 text-[10px] font-medium rounded"
								:style="categoryBadgeStyle[m.category] || categoryBadgeStyle.rerank"
							>
								{{ categoryLabel[m.category] || m.category }}
							</span>
							<h3 class="text-sm font-semibold text-ink truncate">{{ m.model_name || m.model_id }}</h3>
							<span
								v-if="m.discount_label"
								class="shrink-0 px-1.5 py-0.5 text-[10px] font-semibold text-white rounded-md"
								style="background: linear-gradient(135deg, #f43f5e, #fb923c);"
							>
								{{ m.discount_label }}
							</span>
						</div>

						<!-- Model ID + Copy -->
						<div class="flex items-center gap-1 mt-1">
							<span class="text-xs text-ink-3 font-mono truncate">{{ m.model_id }}</span>
							<button
								class="shrink-0 p-0.5 rounded text-ink-weak hover:text-primary-500 transition-colors duration-150"
								:title="$t('service.models.copyModelId')"
								@click="copyModelId(m.model_id)"
							>
								<Icon v-if="copiedId !== m.model_id" name="copy" size="xs" />
								<Icon v-else name="check" size="xs" class="text-emerald-500" />
							</button>
						</div>

						<!-- Description (only if exists) -->
						<p v-if="m.description" class="mt-2.5 text-xs text-ink-3 line-clamp-2 leading-relaxed">
							{{ m.description }}
						</p>

						<!-- Key specs (dot-separated) -->
						<div class="mt-2.5 flex items-center gap-1.5 text-[11px] text-ink-3">
							<span v-if="m.max_context_tokens">{{ $t('service.models.contextSpec', { tokens: formatTokens(m.max_context_tokens) }) }}</span>
							<span v-if="m.max_context_tokens && m.max_output_tokens" class="text-ink-weak">·</span>
							<span v-if="m.max_output_tokens">{{ $t('service.models.outputSpec', { tokens: formatTokens(m.max_output_tokens) }) }}</span>
							<template v-if="m.max_concurrency">
								<span class="text-ink-weak">·</span>
								<span>{{ $t('service.models.concurrencySpec', { n: m.max_concurrency }) }}</span>
							</template>
						</div>

						<!-- Capabilities (max 4 visible) -->
						<div v-if="parseCapabilities(m.capabilities).length" class="mt-2.5 flex flex-wrap gap-1">
							<span
								v-for="cap in parseCapabilities(m.capabilities).slice(0, 4)"
								:key="cap"
								class="inline-flex items-center rounded-md bg-primary-50 px-1.5 py-0.5 text-[10px] font-medium text-primary-600"
							>
								{{ capabilityLabel[cap] || cap }}
							</span>
							<span
								v-if="parseCapabilities(m.capabilities).length > 4"
								class="inline-flex items-center rounded-md bg-surface-2 px-1.5 py-0.5 text-[10px] text-ink-3"
							>
								+{{ parseCapabilities(m.capabilities).length - 4 }}
							</span>
						</div>

						<!-- 价格调整说明（平台调价提示，仅配置时展示） -->
						<div
							v-if="m.price_change_note"
							class="mt-2.5 flex items-start gap-1.5 text-[11px] text-amber-700 bg-amber-50 border border-amber-100 rounded-lg px-2 py-1.5"
						>
							<Icon name="infoCircle" size="xs" class="shrink-0 mt-px text-amber-500" />
							<span>{{ m.price_change_note }}</span>
						</div>

							<!-- Pricing (pushed to bottom) -->
							<div v-if="hasPricing(m)" class="mt-auto pt-3 border-t border-line-soft">
								<template v-if="m.billing_mode === 'token'">
									<div class="flex items-baseline gap-3 text-xs">
										<span>
											<span class="text-ink-3">{{ $t('service.common.input') }}</span>
											<span class="ml-1 font-semibold text-ink">{{ formatPrice(m.input_price) }}</span>
										</span>
										<span>
											<span class="text-ink-3">{{ $t('service.common.output') }}</span>
											<span class="ml-1 font-semibold text-ink">{{ formatPrice(m.output_price) }}</span>
										</span>
										<span v-if="m.cache_read_price">
											<span class="text-ink-3">{{ $t('service.common.cacheRead') }}</span>
											<span class="ml-1 font-semibold text-ink">{{ formatPrice(m.cache_read_price) }}</span>
										</span>
										<span class="text-ink-weak">/1M tokens</span>
									</div>
								</template>

								<template v-else-if="m.billing_mode === 'per_request'">
									<div class="text-xs">
										<span class="font-semibold text-ink">{{ formatPrice(m.per_request_price) }}</span>
										<span class="text-ink-3">{{ $t('service.models.unitPerRequest') }}</span>
									</div>
								</template>

								<!-- 按秒/特殊计费：分辨率 × 每秒单价矩阵（special 的矩阵为输出生成组件参考单价，
								     素材组件单价见模型详情的特殊计费说明） -->
								<template v-else-if="m.billing_mode === 'per_second' || m.billing_mode === 'special'">
									<div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
										<span
											v-for="([spec, price], idx) in perSecondEntries(m)"
											:key="idx"
										>
											<span class="text-ink-3">{{ spec === '*' ? $t('service.models.specOther') : spec }}</span>
											<span class="ml-1 font-semibold text-ink">{{ formatPrice(price) }}</span>
											<span class="text-ink-3">{{ $t('service.models.unitPerSecond') }}</span>
										</span>
									</div>
								</template>

								<template v-else-if="m.billing_mode === 'tiered'">
									<div class="flex items-center justify-between">
										<div class="text-xs">
											<span class="font-semibold text-ink">{{ getTieredStartPrice(m) }}</span>
											<span class="text-ink-3">{{ $t('service.models.tieredUnit') }}</span>
										</div>
										<button
											class="flex items-center gap-0.5 text-xs text-primary-500 hover:text-primary-600 transition-colors"
											@click.stop="togglePricingExpand(m.id)"
										>
											{{ expandedPricingId === m.id ? $t('service.models.collapse') : $t('service.models.tierDetails') }}
											<Icon :name="expandedPricingId === m.id ? 'chevronUp' : 'chevronDown'" size="xs" />
										</button>
									</div>
									<div v-if="expandedPricingId === m.id && m.pricing_tiers?.length" class="mt-2 bg-surface-2 rounded-lg p-2.5 space-y-1.5">
										<div
											v-for="(tier, idx) in m.pricing_tiers"
											:key="idx"
											class="flex items-center justify-between text-xs"
										>
											<span class="text-ink-3 font-mono">{{ formatTokenRange(tier.min_tokens, tier.max_tokens) }}</span>
											<span>
												<span class="text-ink-3">{{ $t('service.common.input') }}</span>
												<span class="font-medium text-ink-2 ml-0.5">{{ formatPrice(tier.input_price) }}</span>
												<span class="text-ink-weak mx-1">|</span>
												<span class="text-ink-3">{{ $t('service.common.output') }}</span>
												<span class="font-medium text-ink-2 ml-0.5">{{ formatPrice(tier.output_price) }}</span>
											</span>
										</div>
									</div>
								</template>

							<!-- 时段价目（平台配置了时段定价时展示，价格为换算后的展示价） -->
							<div v-if="m.time_prices?.length" class="mt-2 space-y-1 border-t border-dashed border-line-soft pt-2">
								<div
									v-for="(tp, idx) in m.time_prices"
									:key="idx"
									class="flex items-center justify-between gap-2 text-xs"
								>
									<span class="text-ink-3 truncate">
										{{ tp.name }}
										<span class="text-ink-3 ml-1">{{ timeWindow(tp) }}</span>
									</span>
									<span class="shrink-0 text-ink-2">{{ timePriceText(m, tp) }}</span>
								</div>
							</div>
						</div>
					</div>
				</div>
			</div>
		</div>
	</div>
</template>
