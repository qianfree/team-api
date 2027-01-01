import type { MarketplaceModel, TimePriceItem } from '@/api/marketplace'
import { formatBilling } from '@/composables/useCurrency'
import { tr, currentLocale } from '@/i18n'

// 分类元数据：卡片磁贴渐变、筛选 pills 与各类徽章共用同一份配置
export interface CategoryMeta {
	key: string
	// null 表示「全部」，请求时不传 category
	value: string | null
	// 完整名称：卡片类别徽章 / 抽屉 / 规格行
	label: string
	// 两个字：筛选 pills 用
	shortLabel: string
	// hover 提示
	description: string
	// Icon.vue 内置图标名
	icon: string
	// 渐变起止色
	from: string
	to: string
	// 发光阴影 RGB（"r, g, b"），供 rgba() 拼接 box-shadow
	glow: string
}

// 色值与全局 .icon-tile-* 系列保持一致，chat 占据主色 teal（label 走词典，模块级求值：切换语言整页刷新）
export const categoryMetaList: CategoryMeta[] = [
	{ key: 'all', value: null, label: tr('marketplace.category.all.label'), shortLabel: tr('marketplace.category.all.short'), description: tr('marketplace.category.all.desc'), icon: 'grid', from: '#2dd4bf', to: '#0d9488', glow: '20, 184, 166' },
	{ key: 'chat', value: 'chat', label: tr('marketplace.category.chat.label'), shortLabel: tr('marketplace.category.chat.short'), description: tr('marketplace.category.chat.desc'), icon: 'chat', from: '#2dd4bf', to: '#0d9488', glow: '20, 184, 166' },
	{ key: 'embedding', value: 'embedding', label: tr('marketplace.category.embedding.label'), shortLabel: tr('marketplace.category.embedding.short'), description: tr('marketplace.category.embedding.desc'), icon: 'cube', from: '#a78bfa', to: '#8b5cf6', glow: '139, 92, 246' },
	{ key: 'image', value: 'image', label: tr('marketplace.category.image.label'), shortLabel: tr('marketplace.category.image.short'), description: tr('marketplace.category.image.desc'), icon: 'eye', from: '#f472b6', to: '#ec4899', glow: '236, 72, 153' },
	{ key: 'audio', value: 'audio', label: tr('marketplace.category.audio.label'), shortLabel: tr('marketplace.category.audio.short'), description: tr('marketplace.category.audio.desc'), icon: 'bell', from: '#fbbf24', to: '#f59e0b', glow: '245, 158, 11' },
	{ key: 'video', value: 'video', label: tr('marketplace.category.video.label'), shortLabel: tr('marketplace.category.video.short'), description: tr('marketplace.category.video.desc'), icon: 'film', from: '#fb7185', to: '#f43f5e', glow: '244, 63, 94' },
	{ key: 'rerank', value: 'rerank', label: tr('marketplace.category.rerank.label'), shortLabel: tr('marketplace.category.rerank.short'), description: tr('marketplace.category.rerank.desc'), icon: 'trendingUp', from: '#22d3ee', to: '#06b6d4', glow: '6, 182, 212' },
]

// 未知分类的渲染兜底：仅用于展示，绝不进入筛选 pills
export const fallbackCategoryMeta: CategoryMeta = {
	key: 'other', value: null, label: tr('marketplace.category.other.label'), shortLabel: tr('marketplace.category.other.short'), description: tr('marketplace.category.other.desc'), icon: 'bolt', from: '#d1d5db', to: '#9ca3af', glow: '156, 163, 175',
}

export function getCategoryMeta(category?: string | null): CategoryMeta {
	if (!category) return categoryMetaList[0]
	return categoryMetaList.find(item => item.value === category) || fallbackCategoryMeta
}

// 能力标签：合并控制台模型页的映射（键保持后端 capabilities 枚举原值），缺失的 key 回退为可读文本
const capabilityLabels: Record<string, string> = {
	streaming: tr('marketplace.cap.streaming'),
	function_calling: tr('marketplace.cap.functionCalling'),
	tool_calling: tr('marketplace.cap.toolCalling'),
	parallel_function_calling: tr('marketplace.cap.parallelFunctionCalling'),
	tool_choice: tr('marketplace.cap.toolChoice'),
	vision: tr('marketplace.cap.vision'),
	multimodal: tr('marketplace.cap.multimodal'),
	json_mode: tr('marketplace.cap.jsonMode'),
	response_schema: tr('marketplace.cap.responseSchema'),
	system_messages: tr('marketplace.cap.systemMessages'),
	reasoning: tr('marketplace.cap.reasoning'),
	web_search: tr('marketplace.cap.webSearch'),
	image_generation: tr('marketplace.cap.imageGeneration'),
	prompt_caching: tr('marketplace.cap.promptCaching'),
	audio: tr('marketplace.cap.audio'),
	audio_input: tr('marketplace.cap.audioInput'),
	audio_output: tr('marketplace.cap.audioOutput'),
	pdf_input: tr('marketplace.cap.pdfInput'),
	embedding_image: tr('marketplace.cap.embeddingImage'),
}

// capabilities 是 { key: boolean } 形态，只取为真的项并转成中文标签
export function getCapabilityList(model: MarketplaceModel, limit = 4): string[] {
	if (!model.capabilities || typeof model.capabilities !== 'object') return []
	return Object.entries(model.capabilities)
		.filter(([, value]) => value === true || value === 1 || value === 'true')
		.map(([key]) => capabilityLabels[key] || key.replaceAll('_', ' '))
		.filter((item, index, list) => list.indexOf(item) === index)
		.slice(0, limit)
}

export function formatTokens(tokens?: number | null): string {
	const value = Number(tokens || 0)
	if (!value) return '—'
	if (value >= 1_000_000) return `${Number((value / 1_000_000).toFixed(1))}M`
	if (value >= 1_000) return `${Number((value / 1_000).toFixed(1))}K`
	return value.toLocaleString('en-US')
}

export function formatPrice(price?: number | null): string {
	const value = Number(price)
	if (!Number.isFinite(value)) return '—'
	// 本位币直显：最多保留 6 位小数（与后端 NUMERIC(20,10) 精度对齐），自动去掉末尾的 0
	return formatBilling(value, 6)
}

export function billingModeLabel(mode?: string | null): string {
	if (mode === 'per_request') return tr('marketplace.billing.perRequest')
	if (mode === 'tiered') return tr('marketplace.billing.tiered')
	if (mode === 'per_second') return tr('marketplace.billing.perSecond')
	if (mode === 'special') return tr('marketplace.billing.special')
	return tr('marketplace.billing.token')
}

// ── 时段价目展示辅助（价格为后端换算好的展示价，前端直接渲染） ──

function daysLabel(days?: number[] | null): string {
	if (!days || days.length === 0) return tr('service.models.everyDay')
	const sorted = [...days].sort((a, b) => a - b)
	if (sorted.join(',') === '1,2,3,4,5') return tr('service.models.weekday')
	if (sorted.join(',') === '6,7') return tr('service.models.weekend')
	const names = [
		'',
		tr('service.models.dayMon'),
		tr('service.models.dayTue'),
		tr('service.models.dayWed'),
		tr('service.models.dayThu'),
		tr('service.models.dayFri'),
		tr('service.models.daySat'),
		tr('service.models.daySun'),
	]
	return sorted.map((d) => names[d] || String(d)).join('、')
}

export function timeWindow(tp: TimePriceItem): string {
	const parts: string[] = [daysLabel(tp.days)]
	if (tp.start_time && tp.end_time) parts.push(`${tp.start_time}~${tp.end_time}`)
	else parts.push(tr('service.models.allDay'))
	if (tp.valid_from) parts.push(tp.valid_to ? `${tp.valid_from}~${tp.valid_to}` : tr('service.models.validFromSuffix', { from: tp.valid_from }))
	return parts.join(' · ')
}

export function timePriceText(model: MarketplaceModel, tp: TimePriceItem): string {
	if (model.billing_mode === 'per_request') return `${formatPrice(tp.per_request_price)}${tr('service.models.unitPerRequest')}`
	// per_second / special：时段价后端按每秒基准价换算，per_second_price 字段下发
	if (model.billing_mode === 'per_second' || model.billing_mode === 'special') {
		return `${formatPrice(tp.per_second_price)}${tr('service.models.unitPerSecond')}`
	}
	const input = formatPrice(tp.input_price)
	const output = formatPrice(tp.output_price)
	return model.billing_mode === 'tiered'
		? tr('service.models.tieredTimePrice', { input, output })
		: tr('service.models.tokenTimePrice', { input, output })
}

// ── 模型卡片：按品类/计费模式自适应（价格锚是全卡唯一大号元素） ──

export interface CardPriceSlot {
	label: string
	value: string
	/** 单位附注（11px 灰） */
	unit: string
	primary: boolean
}

export interface CardView {
	price: {
		slots: CardPriceSlot[]
		/** tiered=首档价、per_second=多规格 → 角标「起」 */
		fromNote: boolean
		/** 配置了分时段价 → 价格区角落显示时钟提示 */
		hasTimePrices: boolean
	}
	/** 规格行片段（等宽值），如 [上下文 400K · 最大输出 64K] / [480p · 720p] */
	specSegments: { label: string; value: string }[]
}

// per_second 矩阵展示档摘要：取非 "*" 的规格键（字典序），最多两档
function perSecondSpecs(prices: Record<string, number> | null | undefined): string[] {
	if (!prices) return []
	return Object.keys(prices)
		.filter(k => k !== '*')
		.sort()
		.slice(0, 2)
}

// per_second 价格锚：兜底档 "*" 优先，无则取最低档（多档时 from=true）
function perSecondAnchor(prices: Record<string, number> | null | undefined): { value: number; from: boolean } {
	if (!prices) return { value: 0, from: false }
	if (prices['*'] != null && prices['*'] > 0) return { value: prices['*'], from: false }
	const positive = Object.values(prices).filter(v => v > 0)
	if (!positive.length) return { value: 0, from: false }
	return { value: Math.min(...positive), from: Object.keys(prices).length > 1 }
}

export function getCardView(model: MarketplaceModel): CardView {
	const mode = model.billing_mode || 'token'
	const hasTimePrices = !!model.time_prices?.length

	// 按次计费（图像等）：单价锚 + tags 作规格行
	if (mode === 'per_request') {
		return {
			price: {
				slots: [{ label: tr('marketplace.billing.perRequest'), value: formatPrice(model.per_request_price), unit: tr('marketplace.card.unitPerRequest'), primary: true }],
				fromNote: false,
				hasTimePrices,
			},
			specSegments: (model.tags || []).slice(0, 2).map(t => ({ label: t, value: '' })),
		}
	}

	// 按秒计费（视频等）：每秒价锚 + 规格档摘要
	if (mode === 'per_second' || mode === 'special') {
		const anchor = perSecondAnchor(model.per_second_prices)
		return {
			price: {
				slots: [{ label: tr('marketplace.billing.perSecond'), value: formatPrice(anchor.value), unit: tr('marketplace.card.unitPerSecond'), primary: true }],
				fromNote: anchor.from,
				hasTimePrices,
			},
			specSegments: perSecondSpecs(model.per_second_prices).map(s => ({ label: s, value: '' })),
		}
	}

	// token / tiered：输入+输出双价锚（向量/重排类只显示输入价）
	const isEmbeddingLike = model.category === 'embedding' || model.category === 'rerank'
	const slots: CardPriceSlot[] = [
		{ label: tr('service.common.input'), value: formatPrice(model.input_price), unit: tr('marketplace.card.unitPerMillion'), primary: true },
	]
	if (!isEmbeddingLike) {
		slots.push({ label: tr('service.common.output'), value: formatPrice(model.output_price), unit: tr('marketplace.card.unitPerMillion'), primary: false })
	}

	// 规格行：chat 类给上下文/输出硬参数；无硬参数时 tags 兜底
	const specSegments: { label: string; value: string }[] = []
	if (model.max_context_tokens) specSegments.push({ label: tr('marketplace.card.context'), value: formatTokens(model.max_context_tokens) })
	if (model.max_output_tokens && !isEmbeddingLike) specSegments.push({ label: tr('service.common.output'), value: formatTokens(model.max_output_tokens) })
	if (!specSegments.length) {
		for (const tag of (model.tags || []).slice(0, 2)) specSegments.push({ label: tag, value: '' })
	}

	return {
		price: { slots, fromNote: mode === 'tiered', hasTimePrices },
		specSegments,
	}
}

// ── 卡片状态徽章：至多一枚，优先级 折扣 > NEW(运营标记) > 推荐 ──

export type CardBadgeType = 'deal' | 'new' | 'rec'

export function getCardBadge(model: MarketplaceModel): { type: CardBadgeType; text: string } | null {
	if (model.discount_label) return { type: 'deal', text: model.discount_label }
	if (model.is_new) return { type: 'new', text: 'NEW' }
	if (model.is_recommended) return { type: 'rec', text: tr('marketplace.badge.recommended') }
	return null
}

// ── 筛选/排序常量 ──

export const marketplaceSortOptions = [
	{ value: '', label: tr('marketplace.sort.default') },
	{ value: 'newest', label: tr('marketplace.sort.newest') },
	{ value: 'price_asc', label: tr('marketplace.sort.priceAsc') },
	{ value: 'price_desc', label: tr('marketplace.sort.priceDesc') },
	{ value: 'context_desc', label: tr('marketplace.sort.contextDesc') },
]

export const marketplaceBillingOptions = [
	{ value: '', label: tr('marketplace.billing.all') },
	{ value: 'token', label: tr('marketplace.billing.token') },
	{ value: 'per_request', label: tr('marketplace.billing.perRequest') },
	{ value: 'per_second', label: tr('marketplace.billing.perSecond') },
	{ value: 'tiered', label: tr('marketplace.billing.tiered') },
]

/** 能力键 → 筛选选项标签（键即后端 capabilities JSONB 键） */
export function capabilityOptionLabel(key: string): string {
	return capabilityLabels[key] || key.replaceAll('_', ' ')
}

// ── 上架时间展示 ──

/** 相对时间：7 天内「N 天前」，更早显示日期（新上线条与详情用；日期按当前语言格式化） */
export function relativeCreatedAt(dateStr?: string | null): string {
	if (!dateStr) return ''
	const date = new Date(`${dateStr}T00:00:00`)
	if (Number.isNaN(date.getTime())) return dateStr
	const days = Math.floor((Date.now() - date.getTime()) / 86_400_000)
	if (days <= 0) return tr('marketplace.time.today')
	if (days < 7) return tr('marketplace.time.daysAgo', { n: days })
	if (days < 30) return tr('marketplace.time.weeksAgo', { n: Math.floor(days / 7) })
	return date.toLocaleDateString(currentLocale(), { month: 'long', day: 'numeric' })
}

// ── 快速接入代码块（详情抽屉） ──

export interface QuickStartSnippet {
	key: 'curl' | 'python'
	label: string
	code: string
}

/** 接入示例：baseUrl 为当前部署的网关地址（window.location.origin + /v1） */
export function quickStartSnippets(modelId: string, baseUrl: string): QuickStartSnippet[] {
	return [
		{
			key: 'curl',
			label: 'cURL',
			code: [
				`curl ${baseUrl}/chat/completions \\`,
				`  -H "Authorization: Bearer $API_KEY" \\`,
				`  -H "Content-Type: application/json" \\`,
				`  -d '{`,
				`    "model": "${modelId}",`,
				`    "messages": [{"role": "user", "content": "Hello"}]`,
				`  }'`,
			].join('\n'),
		},
		{
			key: 'python',
			label: 'Python',
			code: [
				`from openai import OpenAI`,
				``,
				`client = OpenAI(`,
				`    base_url="${baseUrl}",`,
				`    api_key="$API_KEY",`,
				`)`,
				``,
				`resp = client.chat.completions.create(`,
				`    model="${modelId}",`,
				`    messages=[{"role": "user", "content": "Hello"}],`,
				`)`,
				`print(resp.choices[0].message.content)`,
			].join('\n'),
		},
	]
}
