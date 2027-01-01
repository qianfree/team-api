/**
 * 规格能力声明（capabilities）前端工具：渠道页与模型页共用同一摘要口径，
 * 与后端 relaykit/dispatch/capabilities.go 的 ChannelCapabilities JSON key 同源。
 */
import { tr } from '@/i18n'

// 显示名映射：key（后端 JSON key）在模块加载时求值一次
export const refRoleLabels: Record<string, string> = {
  first_frame: tr('layout.caps.refRole.first_frame'),
  last_frame: tr('layout.caps.refRole.last_frame'),
  reference_image: tr('layout.caps.refRole.reference_image'),
  reference_video: tr('layout.caps.refRole.reference_video'),
  reference_audio: tr('layout.caps.refRole.reference_audio'),
  file: tr('layout.caps.refRole.file'),
  link: tr('layout.caps.refRole.link'),
}

/**
 * capabilitySummary 能力声明的紧凑摘要（如 `768P/1080P · 3-15s · 16:9 · 组合约束×2`）。
 * @param caps 后端返回的 capabilities 对象（null = 不限制，返回空串）
 */
export function capabilitySummary(caps: any): string {
  if (!caps) return ''
  const parts: string[] = []
  if (caps.resolutions?.length) parts.push(caps.resolutions.join('/'))
  if (caps.qualities?.length) parts.push(caps.qualities.join('/'))
  if (caps.formats?.length) parts.push(`${caps.formats.slice(0, 3).join('/')}${caps.formats.length > 3 ? tr('layout.caps.formatsMore', { count: caps.formats.length }) : ''}`)
  if (caps.support_transparent === false) parts.push(tr('layout.caps.noTransparent'))
  if (caps.max_count > 0) parts.push(tr('layout.caps.maxCount', { count: caps.max_count }))
  if (caps.min_duration > 0 && caps.max_duration > 0) parts.push(`${caps.min_duration}-${caps.max_duration}s`)
  else if (caps.min_duration > 0) parts.push(`≥${caps.min_duration}s`)
  else if (caps.max_duration > 0) parts.push(`≤${caps.max_duration}s`)
  if (caps.smart_duration === true) parts.push(tr('layout.caps.smartDuration'))
  if (caps.aspect_ratios?.length) parts.push(caps.aspect_ratios.join('/'))
  if (caps.support_audio === false) parts.push(tr('layout.caps.noAudio'))
  if (caps.support_references === false) parts.push(tr('layout.caps.textOnly'))
  else if (caps.reference_roles?.length) {
    parts.push(caps.reference_roles.map((r: string) => refRoleLabels[r] || r).join('/'))
  }
  if (caps.profiles?.length) parts.push(tr('layout.caps.profiles', { count: caps.profiles.length }))
  return parts.join(' · ')
}
