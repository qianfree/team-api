<script setup lang="ts">
/**
 * 迷你走势线（纯 SVG，无 ECharts 实例开销）。
 * 看板一屏会有 6~12 条，用 SVG 比逐个 init ECharts 轻得多，且天然随容器缩放。
 */
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  data: number[]
  color: string
  width?: number
  height?: number
}>(), { width: 84, height: 28 })

// 每个实例独立的渐变 id，避免同页多条线共用同一 <defs>
const gid = `spk-${Math.random().toString(36).slice(2, 9)}`

const paths = computed(() => {
  const d = (props.data || []).map(v => (Number.isFinite(v) ? v : 0))
  if (d.length < 2) return null
  const w = props.width
  const h = props.height
  const pad = 2
  const min = Math.min(...d)
  const max = Math.max(...d)
  const span = max - min || 1
  const step = w / (d.length - 1)
  const pts = d.map((v, i) => [i * step, h - pad - ((v - min) / span) * (h - pad * 2)] as const)
  // 全平时画在中线，避免贴底像「掉零」
  if (max === min) pts.forEach(p => ((p as any)[1] = h / 2))
  const line = pts.map((p, i) => `${i ? 'L' : 'M'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ')
  const area = `${line} L${w},${h} L0,${h} Z`
  return { line, area }
})
</script>

<template>
  <svg
    v-if="paths"
    class="sparkline"
    :width="width"
    :height="height"
    :viewBox="`0 0 ${width} ${height}`"
    preserveAspectRatio="none"
    aria-hidden="true"
  >
    <defs>
      <linearGradient :id="gid" x1="0" y1="0" x2="0" y2="1">
        <stop offset="0%" :stop-color="color" stop-opacity="0.22" />
        <stop offset="100%" :stop-color="color" stop-opacity="0" />
      </linearGradient>
    </defs>
    <path :d="paths.area" :fill="`url(#${gid})`" />
    <path :d="paths.line" fill="none" :stroke="color" stroke-width="1.5" stroke-linejoin="round" stroke-linecap="round" />
  </svg>
</template>

<style scoped>
.sparkline {
  display: block;
  flex-shrink: 0;
}
</style>
