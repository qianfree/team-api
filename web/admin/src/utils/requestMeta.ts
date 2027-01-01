import { h } from 'vue'
import { Tag, Space, Tooltip } from '@arco-design/web-vue'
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
  color: string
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

const qualityColor: Record<string, string> = {
  low: 'gray',
  medium: 'arcoblue',
  standard: 'arcoblue',
  std: 'arcoblue',
  high: 'orangered',
  hd: 'orangered',
  pro: 'orangered',
  auto: 'gray',
}

export function requestMetaTags(raw: unknown): RequestMetaTag[] {
  const m = parseRequestMeta(raw)
  if (!m) return []

  const tags: RequestMetaTag[] = []
  if (m.resolution) tags.push({ text: m.resolution, color: 'arcoblue' })
  if (m.size) tags.push({ text: m.size, color: 'arcoblue' })
  if (m.duration && m.duration > 0) tags.push({ text: formatDurationSec(m.duration), color: 'purple' })
  if (m.aspect_ratio) tags.push({ text: m.aspect_ratio, color: 'cyan' })
  if (m.quality) tags.push({ text: m.quality, color: qualityColor[m.quality.toLowerCase()] || 'green' })
  if (m.count && m.count > 1) tags.push({ text: `×${m.count}`, color: 'gray' })
  if (m.has_ref_image) tags.push({ text: tr('layout.meta.refImage'), color: 'gold' })
  if (m.has_ref_video) tags.push({ text: tr('layout.meta.refVideo'), color: 'magenta' })
  if (tags.length === 0 && m.count === 1) {
    tags.push({ text: tr('layout.meta.oneImage'), color: 'gray' })
  }
  return tags
}

export function requestMetaEntries(raw: unknown): RequestMetaEntry[] {
  const m = parseRequestMeta(raw)
  if (!m) return []

  const entries: RequestMetaEntry[] = []
  if (m.resolution) entries.push({ label: tr('layout.meta.resolution'), value: m.resolution })
  if (m.size) entries.push({ label: tr('layout.meta.size'), value: m.size })
  if (m.aspect_ratio) entries.push({ label: tr('layout.meta.aspectRatio'), value: m.aspect_ratio })
  if (m.quality) entries.push({ label: tr('layout.meta.quality'), value: m.quality })
  if (m.count && m.count > 0) entries.push({ label: tr('layout.meta.count'), value: `${m.count}` })
  if (m.duration && m.duration > 0) entries.push({ label: tr('layout.meta.duration'), value: formatDurationSec(m.duration) })
  if (m.has_ref_image) entries.push({ label: tr('layout.meta.refImage'), value: tr('layout.meta.yes') })
  if (m.has_ref_video) entries.push({ label: tr('layout.meta.refVideo'), value: tr('layout.meta.yes') })
  return entries
}

// 表格「规格」列统一渲染：最多展示 3 个标签，超出折叠 +N，悬浮展示全部明细
export function renderRequestMetaCell(raw: unknown, maxVisible = 3) {
  const tags = requestMetaTags(raw)
  if (tags.length === 0) {
    return h('span', { style: 'color: var(--color-text-4)' }, '-')
  }
  const entries = requestMetaEntries(raw)
  const visible = tags.slice(0, maxVisible)
  const rest = tags.length - visible.length

  const tagNodes = visible.map((t) =>
    h(Tag, { color: t.color, size: 'small' }, () => t.text),
  )
  if (rest > 0) {
    tagNodes.push(h(Tag, { color: 'gray', size: 'small' }, () => `+${rest}`))
  }

  return h(
    Tooltip,
    { position: 'top' },
    {
      default: () => h(Space, { size: 4, wrap: false }, () => tagNodes),
      content: () =>
        h(
          'div',
          { style: 'font-size: 12px; line-height: 1.6;' },
          entries.map((e) =>
            h('div', { style: 'display: flex; justify-content: space-between; gap: 12px;' }, [
              h('span', { style: 'opacity: 0.75;' }, e.label),
              h('span', { style: 'font-weight: 500;' }, e.value),
            ]),
          ),
        ),
    },
  )
}
