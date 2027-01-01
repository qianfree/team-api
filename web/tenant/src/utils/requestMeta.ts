import { h } from 'vue'
import { NTooltip } from 'naive-ui'
import { tr } from '@/i18n'

export interface RequestMeta {
	resolution?: string
	size?: string
	aspect_ratio?: string
	quality?: string
	count?: number
	duration?: number
	has_ref_image?: boolean
	has_ref_video?: boolean
}

export interface RequestMetaTag {
	text: string
	badgeClass: string
}

export interface RequestMetaEntry {
	label: string
	value: string
}

export function parseRequestMeta(raw: unknown): RequestMeta | null {
	if (!raw) return null
	let obj: unknown = raw
	if (typeof raw === 'string') {
		const s = raw.trim()
		if (!s || s === 'null' || s === '{}') return null
		try {
			obj = JSON.parse(s)
		} catch {
			return null
		}
	}
	if (!obj || typeof obj !== 'object' || Array.isArray(obj)) return null
	const m = obj as RequestMeta
	if (
		!m.resolution &&
		!m.size &&
		!m.aspect_ratio &&
		!m.quality &&
		!(m.count && m.count > 0) &&
		!(m.duration && m.duration > 0) &&
		!m.has_ref_image &&
		!m.has_ref_video
	) {
		return null
	}
	return m
}

function formatDurationSec(d: number): string {
	return `${Number.isInteger(d) ? d : Number(d.toFixed(1))}s`
}

const qualityBadge: Record<string, string> = {
	low: 'bg-surface-3 text-ink-2',
	medium: 'bg-sky-50 text-sky-700',
	standard: 'bg-sky-50 text-sky-700',
	std: 'bg-sky-50 text-sky-700',
	high: 'bg-orange-50 text-orange-700',
	hd: 'bg-orange-50 text-orange-700',
	pro: 'bg-orange-50 text-orange-700',
	auto: 'bg-surface-3 text-ink-2',
}

export function requestMetaTags(raw: unknown): RequestMetaTag[] {
	const m = parseRequestMeta(raw)
	if (!m) return []

	const tags: RequestMetaTag[] = []
	if (m.resolution) tags.push({ text: m.resolution, badgeClass: 'bg-blue-50 text-blue-700' })
	if (m.size) tags.push({ text: m.size, badgeClass: 'bg-blue-50 text-blue-700' })
	if (m.duration && m.duration > 0) {
		tags.push({ text: formatDurationSec(m.duration), badgeClass: 'bg-purple-50 text-purple-700' })
	}
	if (m.aspect_ratio) tags.push({ text: m.aspect_ratio, badgeClass: 'bg-cyan-50 text-cyan-700' })
	if (m.quality) {
		tags.push({
			text: m.quality,
			badgeClass: qualityBadge[m.quality.toLowerCase()] || 'bg-emerald-50 text-emerald-700',
		})
	}
	if (m.count && m.count > 1) tags.push({ text: `×${m.count}`, badgeClass: 'bg-surface-3 text-ink-2' })
	if (m.has_ref_image) tags.push({ text: tr('layout.requestMeta.refImage'), badgeClass: 'bg-amber-50 text-amber-700' })
	if (m.has_ref_video) tags.push({ text: tr('layout.requestMeta.refVideo'), badgeClass: 'bg-pink-50 text-pink-700' })
	if (tags.length === 0 && m.count === 1) {
		tags.push({ text: tr('layout.requestMeta.oneImage'), badgeClass: 'bg-surface-3 text-ink-2' })
	}
	return tags
}

export function requestMetaEntries(raw: unknown): RequestMetaEntry[] {
	const m = parseRequestMeta(raw)
	if (!m) return []

	const entries: RequestMetaEntry[] = []
	if (m.resolution) entries.push({ label: tr('layout.requestMeta.resolution'), value: m.resolution })
	if (m.size) entries.push({ label: tr('layout.requestMeta.size'), value: m.size })
	if (m.aspect_ratio) entries.push({ label: tr('layout.requestMeta.aspectRatio'), value: m.aspect_ratio })
	if (m.quality) entries.push({ label: tr('layout.requestMeta.quality'), value: m.quality })
	if (m.count && m.count > 0) entries.push({ label: tr('layout.requestMeta.count'), value: `${m.count}` })
	if (m.duration && m.duration > 0) entries.push({ label: tr('layout.requestMeta.duration'), value: formatDurationSec(m.duration) })
	if (m.has_ref_image) entries.push({ label: tr('layout.requestMeta.refImage'), value: tr('layout.requestMeta.yes') })
	if (m.has_ref_video) entries.push({ label: tr('layout.requestMeta.refVideo'), value: tr('layout.requestMeta.yes') })
	return entries
}

// 表格「规格」列统一渲染：最多展示 3 个标签，超出折叠 +N，悬浮展示全部明细
export function renderRequestMetaCell(raw: unknown, maxVisible = 3) {
	const tags = requestMetaTags(raw)
	if (tags.length === 0) {
		return h('span', { class: 'text-sm text-ink-3' }, '-')
	}
	const entries = requestMetaEntries(raw)
	const visible = tags.slice(0, maxVisible)
	const rest = tags.length - visible.length

	const nodes = visible.map((t) =>
		h(
			'span',
			{
				class: ['inline-flex items-center rounded px-1.5 py-0.5 text-xs font-medium whitespace-nowrap', t.badgeClass],
			},
			t.text
		)
	)
	if (rest > 0) {
		nodes.push(
			h(
				'span',
				{ class: 'inline-flex items-center rounded px-1.5 py-0.5 text-xs font-medium bg-surface-3 text-ink-3' },
				`+${rest}`
			)
		)
	}

	return h(
		NTooltip,
		{ trigger: 'hover' },
		{
			trigger: () => h('div', { class: 'inline-flex items-center gap-1 flex-nowrap' }, nodes),
			default: () =>
				h(
					'div',
					{ class: 'space-y-0.5 text-xs' },
					entries.map((e) =>
						h('div', { class: 'flex items-center justify-between gap-4' }, [
							h('span', { class: 'opacity-75' }, e.label),
							h('span', { class: 'font-medium' }, e.value),
						])
					)
				),
		}
	)
}
