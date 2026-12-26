/**
 * 规格能力声明（capabilities）前端工具：渠道页与模型页共用同一摘要口径，
 * 与后端 relaykit/dispatch/capabilities.go 的 ChannelCapabilities JSON key 同源。
 */

export const refRoleLabels: Record<string, string> = {
  first_frame: '首帧',
  last_frame: '尾帧',
  reference_image: '参考图',
  reference_video: '参考视频',
  reference_audio: '参考音频',
  file: '文档',
  link: '链接',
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
  if (caps.formats?.length) parts.push(`${caps.formats.slice(0, 3).join('/')}${caps.formats.length > 3 ? ` 等${caps.formats.length}种` : ''}`)
  if (caps.support_transparent === false) parts.push('不支持透明背景')
  if (caps.max_count > 0) parts.push(`≤${caps.max_count}张`)
  if (caps.min_duration > 0 && caps.max_duration > 0) parts.push(`${caps.min_duration}-${caps.max_duration}s`)
  else if (caps.min_duration > 0) parts.push(`≥${caps.min_duration}s`)
  else if (caps.max_duration > 0) parts.push(`≤${caps.max_duration}s`)
  if (caps.smart_duration === true) parts.push('智能时长')
  if (caps.aspect_ratios?.length) parts.push(caps.aspect_ratios.join('/'))
  if (caps.support_audio === false) parts.push('无声')
  if (caps.support_references === false) parts.push('仅文生')
  else if (caps.reference_roles?.length) {
    parts.push(caps.reference_roles.map((r: string) => refRoleLabels[r] || r).join('/'))
  }
  if (caps.profiles?.length) parts.push(`组合约束×${caps.profiles.length}`)
  return parts.join(' · ')
}
