import * as echarts from 'echarts'
import { computed } from 'vue'
import { useThemeStore } from '@/stores/theme'

/**
 * ECharts 双主题注册与取用。
 *
 * 图表内的系列色（品牌青绿、强调紫、语义色等）明暗两态通用，不需要跟随主题；
 * 需要跟随的是坐标轴、图例、tooltip 这类"底板"配色 —— 在主题里集中注册一次，
 * 图表按当前主题传不同 theme 名即可，无需逐个 option 修改。
 *
 * 注意 theme 必须透明背景：图表卡片本身已有 --ta-bg-card 底色，
 * echarts 内置 'dark' 主题的紫色实底会盖住卡片，因此自定义注册。
 */

const LIGHT_THEME = 'ta-light'
const DARK_THEME = 'ta-dark'

const AXIS_TEXT = { color: '#94a3b8' }

echarts.registerTheme(LIGHT_THEME, {
  backgroundColor: 'transparent',
  textStyle: { color: '#475569' },
  legend: { textStyle: { color: '#475569' } },
  categoryAxis: {
    axisLine: { lineStyle: { color: '#e2e8f0' } },
    axisTick: { lineStyle: { color: '#e2e8f0' } },
    axisLabel: AXIS_TEXT,
    splitLine: { lineStyle: { color: '#f1f5f9' } },
    nameTextStyle: { color: '#64748b' },
  },
  valueAxis: {
    axisLine: { lineStyle: { color: '#e2e8f0' } },
    axisLabel: AXIS_TEXT,
    splitLine: { lineStyle: { color: '#f1f5f9' } },
    nameTextStyle: { color: '#64748b' },
  },
  timeAxis: {
    axisLine: { lineStyle: { color: '#e2e8f0' } },
    axisLabel: AXIS_TEXT,
    splitLine: { lineStyle: { color: '#f1f5f9' } },
    nameTextStyle: { color: '#64748b' },
  },
  logAxis: {
    axisLine: { lineStyle: { color: '#e2e8f0' } },
    axisLabel: AXIS_TEXT,
    splitLine: { lineStyle: { color: '#f1f5f9' } },
  },
  tooltip: {
    backgroundColor: '#ffffff',
    borderColor: '#e2e8f0',
    textStyle: { color: '#1e293b' },
  },
})

echarts.registerTheme(DARK_THEME, {
  backgroundColor: 'transparent',
  textStyle: { color: '#cbd5e1' },
  legend: { textStyle: { color: '#cbd5e1' } },
  categoryAxis: {
    axisLine: { lineStyle: { color: '#334155' } },
    axisTick: { lineStyle: { color: '#334155' } },
    axisLabel: { color: '#94a3b8' },
    splitLine: { lineStyle: { color: 'rgba(51, 65, 85, 0.6)' } },
    nameTextStyle: { color: '#64748b' },
  },
  valueAxis: {
    axisLine: { lineStyle: { color: '#334155' } },
    axisLabel: { color: '#94a3b8' },
    splitLine: { lineStyle: { color: 'rgba(51, 65, 85, 0.6)' } },
    nameTextStyle: { color: '#64748b' },
  },
  timeAxis: {
    axisLine: { lineStyle: { color: '#334155' } },
    axisLabel: { color: '#94a3b8' },
    splitLine: { lineStyle: { color: 'rgba(51, 65, 85, 0.6)' } },
    nameTextStyle: { color: '#64748b' },
  },
  logAxis: {
    axisLine: { lineStyle: { color: '#334155' } },
    axisLabel: { color: '#94a3b8' },
    splitLine: { lineStyle: { color: 'rgba(51, 65, 85, 0.6)' } },
  },
  tooltip: {
    backgroundColor: '#1e293b',
    borderColor: '#334155',
    textStyle: { color: '#f1f5f9' },
  },
})

/** 当前主题对应的 ECharts theme 名（随 theme store 响应式变化） */
export function useChartTheme() {
  const themeStore = useThemeStore()
  return computed(() => (themeStore.isDark ? DARK_THEME : LIGHT_THEME))
}

/**
 * 看板分类色板：teal 品牌色打头，相邻色相刻意拉开（不出现两个相近紫色），
 * 第 9 位中性灰固定给「其他」。明暗两态通用。
 */
export const CHART_PALETTE = [
  '#0d9488', '#4f46e5', '#f59e0b', '#e11d48', '#0284c7',
  '#a855f7', '#65a30d', '#ec4899', '#94a3b8',
]

/** 看板语义色：指标卡图标、迷你线与对应图表系列共用，保证同一指标跨区块同色 */
export const TONE_COLORS = {
  teal: '#0d9488',
  blue: '#0284c7',
  indigo: '#4f46e5',
  violet: '#7c3aed',
  green: '#10b981',
  amber: '#f59e0b',
  red: '#ef4444',
  gray: '#94a3b8',
} as const

export type Tone = keyof typeof TONE_COLORS
