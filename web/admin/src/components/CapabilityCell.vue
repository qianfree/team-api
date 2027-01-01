<script setup lang="ts">
/**
 * 规格能力声明（capabilities）表格单元格：
 * 把扁平摘要字符串改为「分类标签 + 悬停详情」——标签只放紧凑维度值（超过 4 项折叠 +N），
 * 悬停气泡逐维度列出完整声明，避免长串文本在「规格限制」列里被硬截断。
 * 字段口径与 relaykit/dispatch/capabilities.go 的 ChannelCapabilities 同源。
 */
import { computed } from 'vue'
import { tr } from '@/i18n'
import { refRoleLabels } from '@/utils/capability'

const props = withDefaults(
  defineProps<{
    capabilities?: any
    modelName?: string
    /** 平台模型类别（mdl_models.category）：仅 video/image 支持规格配置，其余显示「—」 */
    category?: string
  }>(),
  { capabilities: null, modelName: '', category: '' },
)

// 标签最多展示 4 个，其余折叠为 +N（完整明细在悬停气泡里）
const MAX_VISIBLE_PILLS = 4

// 类别门控：未收录（空）/ 非 video|image 类不展示声明
const categorySupported = computed(() => props.category === 'video' || props.category === 'image')

const caps = computed<any | null>(() => {
  const c = props.capabilities
  return c && typeof c === 'object' && !Array.isArray(c) ? c : null
})

function asList(v: any): string[] {
  if (!Array.isArray(v)) return []
  return v.filter((x) => x !== null && x !== undefined && String(x).trim() !== '').map(String)
}

// 列表摘要：≤max 项直接拼接，超过时保留前 max 项并标总数（如「480P/720P 等6档」）
function summarizeList(list: string[], max: number, unit: string): string {
  if (list.length <= max) return list.join('/')
  return tr('channel.cap.more', { list: list.slice(0, max).join('/'), count: String(list.length), unit })
}

function durationText(min: any, max: any): string {
  const lo = Number(min) > 0 ? Number(min) : 0
  const hi = Number(max) > 0 ? Number(max) : 0
  if (lo && hi) return `${lo}-${hi}s`
  if (lo) return `≥${lo}s`
  if (hi) return `≤${hi}s`
  return ''
}

function refLimitText(c: any): string {
  const parts: string[] = []
  if (Number(c.max_ref_images) > 0) parts.push(tr('channel.cap.refImages', { count: String(c.max_ref_images) }))
  if (Number(c.max_ref_videos) > 0) parts.push(tr('channel.cap.refVideos', { count: String(c.max_ref_videos) }))
  if (Number(c.max_ref_audios) > 0) parts.push(tr('channel.cap.refAudios', { count: String(c.max_ref_audios) }))
  return parts.join(' ')
}

interface CapPill {
  key: string
  text: string
  tone: 'primary' | 'warn'
}

const allPills = computed<CapPill[]>(() => {
  const c = caps.value
  if (!c) return []
  const pills: CapPill[] = []

  const res = asList(c.resolutions)
  if (res.length) pills.push({ key: 'resolutions', text: summarizeList(res, 2, tr('channel.cap.unitTier')), tone: 'primary' })

  const qualities = asList(c.qualities)
  if (qualities.length) pills.push({ key: 'qualities', text: summarizeList(qualities, 2, tr('channel.cap.unitQuality')), tone: 'primary' })

  const formats = asList(c.formats)
  if (formats.length) pills.push({ key: 'formats', text: summarizeList(formats.map((f) => f.toUpperCase()), 2, tr('channel.cap.unitFormat')), tone: 'primary' })

  if (c.support_transparent === false) pills.push({ key: 'transparent', text: tr('layout.caps.noTransparent'), tone: 'primary' })
  else if (c.support_transparent === true) pills.push({ key: 'transparent', text: tr('channel.cap.transparent'), tone: 'primary' })

  if (Number(c.max_count) > 0) pills.push({ key: 'count', text: tr('layout.caps.maxCount', { count: String(c.max_count) }), tone: 'primary' })

  const dur = durationText(c.min_duration, c.max_duration)
  if (dur) pills.push({ key: 'duration', text: dur, tone: 'primary' })

  if (c.smart_duration === true) pills.push({ key: 'smart', text: tr('channel.cap.smartDurationYes'), tone: 'primary' })
  else if (c.smart_duration === false) pills.push({ key: 'smart', text: tr('channel.cap.smartDurationNo'), tone: 'primary' })

  const ratios = asList(c.aspect_ratios)
  if (ratios.length) pills.push({ key: 'ratios', text: summarizeList(ratios, 2, tr('channel.cap.unitKind')), tone: 'primary' })

  if (c.support_audio === false) pills.push({ key: 'audio', text: tr('channel.cap.audioNo'), tone: 'primary' })
  else if (c.support_audio === true) pills.push({ key: 'audio', text: tr('channel.cap.audioYes'), tone: 'primary' })

  if (c.support_references === false) {
    const textOnly = props.category === 'image' ? tr('channel.cap.textToImageOnly') : tr('channel.cap.textToVideoOnly')
    pills.push({ key: 'refs', text: textOnly, tone: 'primary' })
  } else {
    const roles = asList(c.reference_roles).map((r) => refRoleLabels[r] || r)
    if (roles.length) pills.push({ key: 'roles', text: summarizeList(roles, 2, tr('channel.cap.unitRole')), tone: 'primary' })
    const limits = refLimitText(c)
    if (limits) pills.push({ key: 'limits', text: limits, tone: 'primary' })
  }

  const profiles = Array.isArray(c.profiles) ? c.profiles : []
  if (profiles.length) pills.push({ key: 'profiles', text: tr('channel.cap.profiles', { count: String(profiles.length) }), tone: 'warn' })

  return pills
})

const visiblePills = computed(() => allPills.value.slice(0, MAX_VISIBLE_PILLS))
const hiddenCount = computed(() => Math.max(0, allPills.value.length - MAX_VISIBLE_PILLS))
const hasRestrictions = computed(() => allPills.value.length > 0)

// 悬停气泡：只列已声明的维度（未声明的维度即不限制，见脚注），逐维度给完整取值
const detailRows = computed<Array<{ label: string; value: string }>>(() => {
  const c = caps.value
  if (!c) return []
  const rows: Array<{ label: string; value: string }> = []

  const res = asList(c.resolutions)
  if (res.length) rows.push({ label: tr('channel.cap.labelResolutions'), value: res.join(' / ') })

  const qualities = asList(c.qualities)
  if (qualities.length) rows.push({ label: tr('channel.cap.labelQualities'), value: qualities.join(' / ') })

  const formats = asList(c.formats)
  if (formats.length) rows.push({ label: tr('channel.cap.labelFormats'), value: formats.map((f) => f.toUpperCase()).join(' / ') })

  if (c.support_transparent === true) rows.push({ label: tr('channel.cap.labelTransparent'), value: tr('channel.cap.supported') })
  else if (c.support_transparent === false) rows.push({ label: tr('channel.cap.labelTransparent'), value: tr('channel.cap.transparentRejected') })

  if (Number(c.max_count) > 0) rows.push({ label: tr('channel.cap.labelCountLimit'), value: tr('channel.cap.singleMax', { count: String(c.max_count) }) })

  const dur = durationText(c.min_duration, c.max_duration)
  if (dur) rows.push({ label: tr('channel.cap.labelDuration'), value: dur.replace('s', tr('channel.cap.secSuffix')) })

  if (c.smart_duration === true) rows.push({ label: tr('layout.caps.smartDuration'), value: tr('channel.cap.smartYesDetail') })
  else if (c.smart_duration === false) rows.push({ label: tr('layout.caps.smartDuration'), value: tr('channel.cap.unsupported') })

  const ratios = asList(c.aspect_ratios)
  if (ratios.length) rows.push({ label: tr('channel.cap.labelRatios'), value: ratios.join(' / ') })

  if (c.support_audio === true) rows.push({ label: tr('channel.cap.labelAudio'), value: tr('channel.cap.supported') })
  else if (c.support_audio === false) rows.push({ label: tr('channel.cap.labelAudio'), value: tr('channel.cap.audioMuted') })

  if (c.support_references === false) {
    rows.push({ label: tr('channel.cap.labelReferences'), value: tr('channel.cap.referencesForbidden') })
  } else {
    const roles = asList(c.reference_roles).map((r) => refRoleLabels[r] || r)
    if (roles.length) rows.push({ label: tr('channel.cap.labelRefRoles'), value: roles.join(' / ') })
    const limits = refLimitText(c)
    if (limits) rows.push({ label: tr('channel.cap.labelCountLimit'), value: limits })
  }

  const profiles = Array.isArray(c.profiles) ? c.profiles : []
  if (profiles.length) rows.push({ label: tr('channel.cap.labelProfiles'), value: tr('channel.cap.profilesDetail', { count: String(profiles.length) }) })

  return rows
})

// 气泡用主题卡片底色 + 无箭头，避免 Arco 默认弹层灰底在暗色下与页面脱节
const popoverContentStyle = {
  padding: '0',
  borderRadius: '10px',
  background: 'var(--ta-bg-card)',
  border: '1px solid var(--color-border-2)',
  boxShadow: 'var(--ta-shadow-hover)',
}
</script>

<template>
  <div class="cap-cell">
    <template v-if="categorySupported">
    <a-popover
      v-if="hasRestrictions"
      position="bl"
      trigger="hover"
      :show-arrow="false"
      :content-style="popoverContentStyle"
    >
      <div class="cap-pills">
        <span
          v-for="p in visiblePills"
          :key="p.key"
          class="cap-pill"
          :class="`is-${p.tone}`"
        >{{ p.text }}</span>
        <span v-if="hiddenCount" class="cap-pill is-more">+{{ hiddenCount }}</span>
      </div>
      <template #content>
        <div class="cap-pop">
          <div class="cap-pop-head">
            <span class="cap-pop-title">{{ $t('channel.cap.popTitle') }}</span>
            <span v-if="modelName" class="cap-pop-model">{{ modelName }}</span>
          </div>
          <div class="cap-pop-body">
            <div v-for="row in detailRows" :key="row.label" class="cap-pop-row">
              <span class="cap-pop-label">{{ row.label }}</span>
              <span class="cap-pop-value">{{ row.value }}</span>
            </div>
          </div>
          <div class="cap-pop-foot">{{ $t('channel.cap.popFoot') }}</div>
        </div>
      </template>
    </a-popover>
    <span v-else class="cap-pill is-off">{{ $t('channel.cap.unlimited') }}</span>
    </template>
    <a-tooltip v-else :content="category ? $t('channel.cap.categoryMismatch', { category }) : $t('channel.cap.categoryUnknown')">
      <span class="cap-pill is-off">—</span>
    </a-tooltip>
  </div>
</template>

<style scoped>
.cap-cell {
  display: flex;
  align-items: center;
  min-width: 0;
}
.cap-pills {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.cap-pill {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 7px;
  border-radius: 6px;
  font-size: 12px;
  line-height: 22px;
  white-space: nowrap;
  border: 1px solid transparent;
}
.cap-pill.is-primary {
  color: #0f766e;
  background: rgba(13, 148, 136, 0.08);
  border-color: rgba(13, 148, 136, 0.18);
}
body[data-theme='dark'] .cap-pill.is-primary {
  color: #5eead4;
  background: rgba(20, 184, 166, 0.12);
  border-color: rgba(20, 184, 166, 0.24);
}
.cap-pill.is-warn {
  color: #b45309;
  background: rgba(245, 158, 11, 0.1);
  border-color: rgba(245, 158, 11, 0.24);
}
body[data-theme='dark'] .cap-pill.is-warn {
  color: #fbbf24;
  background: rgba(245, 158, 11, 0.14);
  border-color: rgba(245, 158, 11, 0.28);
}
.cap-pill.is-more {
  color: var(--color-text-3);
  background: var(--color-fill-2);
  border-color: var(--color-border-2);
  padding: 0 6px;
}
.cap-pill.is-off {
  color: var(--color-text-3);
  background: var(--color-fill-2);
  border-color: var(--color-border-2);
  flex-shrink: 0;
}

/* 悬停详情气泡 */
.cap-pop {
  width: 320px;
  padding: 12px 14px;
  font-size: 12px;
}
.cap-pop-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}
.cap-pop-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--ta-text-primary);
}
.cap-pop-model {
  font-size: 12px;
  font-weight: 600;
  color: var(--ta-primary);
  background: var(--ta-primary-light);
  border-radius: 6px;
  padding: 1px 6px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cap-pop-body {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px 0;
  border-top: 1px solid var(--color-border-2);
  border-bottom: 1px solid var(--color-border-2);
}
.cap-pop-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  line-height: 1.5;
}
.cap-pop-label {
  width: 64px;
  flex-shrink: 0;
  color: var(--color-text-3);
}
.cap-pop-value {
  flex: 1;
  min-width: 0;
  color: var(--ta-text-primary);
  word-break: break-word;
}
.cap-pop-foot {
  margin-top: 8px;
  font-size: 12px;
  color: var(--color-text-3);
  line-height: 1.5;
}
</style>
