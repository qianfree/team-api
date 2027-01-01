<script setup lang="ts">
/**
 * 看板指标卡（总览 / 实时监控共用）。
 *
 * 视觉约定：32px 浅底图标按语义取色（收入 teal、风险红/橙…），不再每张一种渐变；
 * 数值用等宽字体 + tabular-nums，刷新时数字宽度不跳动。
 *
 * 底部文案二选一：
 *  - delta：较昨日同期的变化（正=绿▲，负=红▼，0=持平）；invert=true 时颜色反转（错误率上升是坏事）
 *  - foot：自由文本（实时类指标的峰值 / 构成说明）
 */
import { computed } from 'vue'
import Sparkline from './Sparkline.vue'
import { TONE_COLORS, type Tone } from '@/utils/chartTheme'
import { tr } from '@/i18n'

const props = withDefaults(defineProps<{
  label: string
  value: string
  unit?: string
  icon?: any
  tone?: Tone
  hint?: string
  /** 变化百分比（或百分点）；null/undefined 表示无对比口径 */
  delta?: number | null
  deltaUnit?: string
  deltaLabel?: string
  /** 数值上升是坏事（错误率等）时设为 true，颜色语义反转 */
  invert?: boolean
  foot?: string
  spark?: number[]
  /** 异常态：左侧红条 + 红色描边 */
  alert?: boolean
}>(), {
  tone: 'teal',
  deltaUnit: '%',
  deltaLabel: tr('dashboard.stat.deltaLabel'),
})

const color = computed(() => TONE_COLORS[props.tone])

const deltaView = computed(() => {
  const d = props.delta
  if (d === null || d === undefined || !Number.isFinite(d)) return null
  const v = Math.round(d * 10) / 10
  if (v === 0) return { cls: 'flat', arrow: '—', text: tr('dashboard.stat.flat') }
  const good = props.invert ? v < 0 : v > 0
  return {
    cls: good ? 'up' : 'down',
    arrow: v > 0 ? '▲' : '▼',
    text: `${Math.abs(v)}${props.deltaUnit}`,
  }
})
</script>

<template>
  <div class="stat-tile" :class="{ 'is-alert': alert }">
    <div class="stat-tile__top">
      <span v-if="icon" class="stat-tile__icon" :style="{ color, background: color + '17' }">
        <component :is="icon" :size="15" />
      </span>
      <span class="stat-tile__label">{{ label }}</span>
      <span v-if="hint" class="stat-tile__hint">{{ hint }}</span>
    </div>
    <div class="stat-tile__value">
      {{ value }}<small v-if="unit">{{ unit }}</small>
    </div>
    <div class="stat-tile__foot">
      <span v-if="deltaView" class="stat-tile__delta" :class="`is-${deltaView.cls}`">
        {{ deltaView.arrow }} {{ deltaView.text }}
        <em>{{ deltaLabel }}</em>
      </span>
      <span v-else-if="foot" class="stat-tile__delta is-flat">{{ foot }}</span>
      <span v-else />
      <Sparkline v-if="spark && spark.length > 1" :data="spark" :color="color" class="stat-tile__spark" />
    </div>
  </div>
</template>

<style scoped>
.stat-tile {
  position: relative;
  overflow: hidden;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 14px 16px 10px;
  background: var(--ta-bg-card);
  border: 1px solid var(--ta-border-light);
  border-radius: var(--ta-radius);
  box-shadow: var(--ta-shadow-default);
}

.stat-tile.is-alert {
  border-color: rgba(239, 68, 68, 0.35);
}

.stat-tile.is-alert::before {
  content: '';
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 3px;
  background: var(--ta-danger);
}

.stat-tile__top {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.stat-tile__icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  flex-shrink: 0;
}

.stat-tile__label {
  font-size: 13px;
  font-weight: 500;
  color: var(--ta-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-tile__hint {
  margin-left: auto;
  font-size: 11px;
  color: var(--ta-text-tertiary);
  white-space: nowrap;
}

.stat-tile__value {
  font-family: var(--ta-font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 24px;
  font-weight: 700;
  line-height: 1.15;
  letter-spacing: -0.02em;
  color: var(--ta-text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-tile__value small {
  margin-left: 3px;
  font-size: 12px;
  font-weight: 500;
  color: var(--ta-text-tertiary);
  letter-spacing: 0;
}

.stat-tile__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-height: 28px;
}

.stat-tile__delta {
  min-width: 0;
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-tile__delta em {
  font-style: normal;
  color: var(--ta-text-tertiary);
  margin-left: 2px;
}

.stat-tile__delta.is-up { color: #059669; }
.stat-tile__delta.is-down { color: var(--ta-danger); }
.stat-tile__delta.is-flat { color: var(--ta-text-tertiary); }

@media (max-width: 767px) {
  .stat-tile__value { font-size: 20px; }
  .stat-tile__spark { display: none; }
}
</style>
