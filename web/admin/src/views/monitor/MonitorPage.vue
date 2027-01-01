<script setup lang="ts">
/**
 * 系统监控（全局视角）
 *
 * 版面自上而下：页头（告警状态胶囊 + 时间窗）→ 四张趋势卡（当前值 + 峰值/均值 + 走势）
 *  → 四张资源面板（服务质量 / 数据库 / Redis / 主机与运行时）→ 调度引擎（摘要常显，明细折叠）。
 * 目标 1080p 一屏看完：告警概要并入页头胶囊；KPI 当前值与趋势图合并为一张卡，不再重复展示。
 * 视觉沿用总览 / 实时监控的看板语言（卡片底板、等宽数字、浅底语义标签）。
 */
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { LineChart } from 'echarts/charts'
import { GridComponent, TooltipComponent, MarkLineComponent } from 'echarts/components'
import VChart from 'vue-echarts'
import {
  IconRefresh,
  IconDown,
  IconQuestionCircle,
  IconCheckCircleFill,
  IconExclamationCircleFill,
  IconRight,
} from '@arco-design/web-vue/es/icon'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { createPoller } from '@/composables/usePolling'
import { useChartTheme, TONE_COLORS } from '@/utils/chartTheme'

use([CanvasRenderer, LineChart, GridComponent, TooltipComponent, MarkLineComponent])

// 图表底板配色（坐标轴/tooltip）随明暗主题切换，系列色明暗通用
const chartTheme = useChartTheme()

const POLL_MS = 30000

const loading = ref(false)
const timeRange = ref(5) // minutes
const dashboardData = ref<any>({})
const systemHistory = ref<any[]>([])
const trafficData = ref<any[]>([])
const updatedAt = ref<Date | null>(null)

// ---------- 格式化 ----------

function num(v: any, fallback = 0): number {
  return typeof v === 'number' && Number.isFinite(v) ? v : fallback
}

type Level = 'ok' | 'warn' | 'crit'
const LEVEL_TEXT: Record<Level, string> = { ok: tr('monitor.level.ok'), warn: tr('monitor.level.warn'), crit: tr('monitor.level.crit') }

function level(v: any, warnAt: number, critAt: number): Level {
  const n = num(v)
  if (n > critAt) return 'crit'
  if (n > warnAt) return 'warn'
  return 'ok'
}

// 大数紧凑显示：12.3K / 3.4M
function fmtCompact(v: any, decimals = 1): string {
  const n = num(v)
  const abs = Math.abs(n)
  if (abs >= 1e9) return (n / 1e9).toFixed(decimals) + 'B'
  if (abs >= 1e6) return (n / 1e6).toFixed(decimals) + 'M'
  if (abs >= 1e4) return (n / 1e3).toFixed(decimals) + 'K'
  return Number.isInteger(n) ? n.toLocaleString() : n.toFixed(decimals)
}

function fmtMB(mb: any): string {
  const n = num(mb)
  return n >= 1024 ? `${(n / 1024).toFixed(1)} GB` : `${n.toFixed(0)} MB`
}

function fmtBytesRate(bps: any): string {
  const n = num(bps)
  if (n >= 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB/s`
  if (n >= 1024) return `${(n / 1024).toFixed(1)} KB/s`
  return `${n.toFixed(0)} B/s`
}

function pad2(n: number) {
  return String(n).padStart(2, '0')
}
function fmtTimeSec(ts: string | Date) {
  const d = new Date(ts)
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`
}
function fmtTimeMin(ts: string) {
  const d = new Date(ts)
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`
}

const updatedText = computed(() => (updatedAt.value ? tr('monitor.header.updated', { time: fmtTimeSec(updatedAt.value) }) : tr('monitor.header.loading')))
const rangeText = computed(() => (timeRange.value >= 60 ? tr('monitor.rangeHour') : tr('monitor.rangeMinutes', { n: timeRange.value })))

// ---------- 趋势卡 ----------

interface Series { times: string[]; values: number[] }

const cpuSeries = computed<Series>(() => ({
  times: systemHistory.value.map((h: any) => fmtTimeSec(h.timestamp)),
  values: systemHistory.value.map((h: any) => num(h.cpu?.percent)),
}))
const memSeries = computed<Series>(() => ({
  times: systemHistory.value.map((h: any) => fmtTimeSec(h.timestamp)),
  values: systemHistory.value.map((h: any) => num(h.memory?.used_percent)),
}))
const qpsSeries = computed<Series>(() => ({
  times: trafficData.value.map((t: any) => fmtTimeMin(t.time)),
  values: trafficData.value.map((t: any) => num(t.requests) / 60),
}))
const tpmSeries = computed<Series>(() => ({
  times: trafficData.value.map((t: any) => fmtTimeMin(t.time)),
  values: trafficData.value.map((t: any) => num(t.tokens)),
}))

function peakAvg(values: number[]) {
  if (!values.length) return null
  const peak = Math.max(...values)
  const avg = values.reduce((a, b) => a + b, 0) / values.length
  return { peak, avg }
}

interface ChartOpts {
  color: string
  fmt: (v: number) => string
  yMax?: number
  warn?: number
  crit?: number
}

function axisFmt(v: number): string {
  if (Math.abs(v) >= 1e4) return fmtCompact(v, 0)
  return Number.isInteger(v) ? String(v) : v.toFixed(1)
}

function buildChart(s: Series, o: ChartOpts) {
  const markData: any[] = []
  if (o.warn != null) markData.push({ yAxis: o.warn, lineStyle: { color: TONE_COLORS.amber, type: 'dashed', width: 1, opacity: 0.55 } })
  if (o.crit != null) markData.push({ yAxis: o.crit, lineStyle: { color: TONE_COLORS.red, type: 'dashed', width: 1, opacity: 0.55 } })
  return {
    animationDuration: 300,
    tooltip: {
      trigger: 'axis',
      confine: true,
      formatter(params: any) {
        const p = params?.[0]
        if (!p) return ''
        return `<div style="font-size:12px;opacity:.7">${p.axisValue}</div><div style="font-weight:600">${p.marker}${o.fmt(Number(p.value))}</div>`
      },
    },
    grid: { left: 2, right: 6, top: 8, bottom: 2, containLabel: true },
    xAxis: {
      type: 'category',
      data: s.times,
      boundaryGap: false,
      axisTick: { show: false },
      axisLine: { show: false },
      axisLabel: { fontSize: 10, hideOverlap: true },
    },
    yAxis: {
      type: 'value',
      min: 0,
      max: o.yMax,
      splitNumber: 2,
      axisLabel: { fontSize: 10, formatter: axisFmt },
      splitLine: { lineStyle: { type: 'dashed' } },
    },
    series: [{
      type: 'line',
      data: s.values,
      smooth: 0.35,
      showSymbol: false,
      symbol: 'circle',
      symbolSize: 6,
      lineStyle: { width: 1.75, color: o.color },
      itemStyle: { color: o.color },
      areaStyle: {
        color: {
          type: 'linear', x: 0, y: 0, x2: 0, y2: 1,
          colorStops: [
            { offset: 0, color: o.color + '38' },
            { offset: 1, color: o.color + '00' },
          ],
        },
      },
      markLine: markData.length ? { silent: true, symbol: 'none', label: { show: false }, data: markData } : undefined,
    }],
  }
}

const fmtPct1 = (v: number) => `${v.toFixed(1)}%`
const fmtPct0 = (v: number) => `${v.toFixed(0)}%`

const trendCards = computed(() => {
  const sys = dashboardData.value.system || {}
  const api = dashboardData.value.api || {}
  const cpuNow = num(sys.cpu?.percent)
  const memNow = num(sys.memory?.used_percent)
  const cards = [
    {
      key: 'cpu', title: tr('monitor.trend.cpu'), value: cpuNow.toFixed(1), unit: '%',
      level: level(cpuNow, 60, 85) as Level | null,
      meta: sys.cpu?.core_count ? tr('monitor.trend.cores', { n: sys.cpu.core_count }) : '',
      series: cpuSeries.value, fmt: fmtPct1,
      chart: { color: TONE_COLORS.teal, fmt: fmtPct1, yMax: 100, warn: 60, crit: 85 },
    },
    {
      key: 'mem', title: tr('monitor.trend.memory'), value: memNow.toFixed(0), unit: '%',
      level: level(memNow, 60, 85) as Level | null,
      meta: sys.memory?.total_mb ? `${fmtMB(sys.memory?.used_mb)} / ${fmtMB(sys.memory?.total_mb)}` : '',
      series: memSeries.value, fmt: fmtPct0,
      chart: { color: TONE_COLORS.indigo, fmt: fmtPct0, yMax: 100, warn: 60, crit: 85 },
    },
    {
      key: 'qps', title: 'QPS', value: num(api.qps).toFixed(2), unit: 'req/s',
      level: null, meta: tr('monitor.trend.qpsMeta'),
      series: qpsSeries.value, fmt: (v: number) => v.toFixed(2),
      chart: { color: TONE_COLORS.blue, fmt: (v: number) => `${v.toFixed(2)} req/s` },
    },
    {
      key: 'tpm', title: 'TPM', value: fmtCompact(api.tpm), unit: 'tokens',
      level: null, meta: tr('monitor.trend.tpmMeta'),
      series: tpmSeries.value, fmt: (v: number) => fmtCompact(v),
      chart: { color: TONE_COLORS.violet, fmt: (v: number) => `${fmtCompact(v)} tokens` },
    },
  ]
  return cards.map(c => ({
    ...c,
    stats: peakAvg(c.series.values),
    option: c.series.values.length > 1 ? buildChart(c.series, c.chart) : null,
  }))
})

// ---------- 资源面板 ----------

const quality = computed(() => {
  const api = dashboardData.value.api || {}
  const err = num(api.error_rates?.total)
  return {
    p99: num(api.latency?.p99),
    p95: num(api.latency?.p95),
    p50: num(api.latency?.p50),
    err,
    rate4xx: num(api.error_rates?.rate_4xx),
    rate5xx: num(api.error_rates?.rate_5xx),
    errLevel: err > 0 ? level(err, 1, 5) : null,
    successPct: Math.max(0, Math.min(100, 100 - err)),
  }
})

const dbPool = computed(() => {
  const p = dashboardData.value.db_pool || {}
  const max = num(p.max_connections)
  const total = num(p.total_connections)
  const active = num(p.active_connections)
  const idle = num(p.idle_connections)
  const usage = max > 0 ? (total / max) * 100 : 0
  return {
    max, total, active, idle,
    waiting: num(p.waiting_queries),
    usage,
    usageLevel: level(usage, 70, 90),
    activePct: max > 0 ? Math.min(100, (active / max) * 100) : 0,
    idlePct: max > 0 ? Math.min(100, (idle / max) * 100) : 0,
  }
})

const redis = computed(() => {
  const r = dashboardData.value.redis_pool || {}
  return {
    hitRate: num(r.hit_rate),
    ops: num(r.instantaneous_ops),
    clients: num(r.connected_clients),
    memMB: num(r.used_memory_mb),
    maxMemMB: num(r.max_memory_mb),
    hits: num(r.keyspace_hits),
    misses: num(r.keyspace_misses),
  }
})

const host = computed(() => {
  const s = dashboardData.value.system || {}
  const disk = num(s.disk?.used_percent)
  return {
    disk,
    diskLevel: level(disk, 70, 90),
    diskUsed: num(s.disk?.used_gb),
    diskTotal: num(s.disk?.total_gb),
    goroutines: num(s.runtime?.goroutine_count),
    heap: num(s.runtime?.heap_alloc_mb),
    sent: num(s.network?.bytes_sent_per_sec),
    recv: num(s.network?.bytes_recv_per_sec),
  }
})

const alerts = computed(() => {
  const a = dashboardData.value.alerts || {}
  return {
    firing: num(a.total_firing),
    ack: num(a.status_counts?.acknowledged),
    critical: num(a.level_counts?.critical),
    warning: num(a.level_counts?.warning),
  }
})

// ---------- 调度引擎 ----------

const dispatchData = ref<any>(null)
// 窗口增量优先（首尾快照做差）；窗口内只有一条快照时退回累计值
const dispatchWindow = computed(() => dispatchData.value?.window || dispatchData.value?.latest)

const dispatchReasonLabels: Record<string, string> = {
  bind: tr('monitor.dispatch.reason.bind'), hrw: tr('monitor.dispatch.reason.hrw'), overflow: tr('monitor.dispatch.reason.overflow'), probe: tr('monitor.dispatch.reason.probe'), cred_rotate: tr('monitor.dispatch.reason.cred_rotate'),
}
const dispatchSourceLabels: Record<string, string> = {
  hdr: tr('monitor.dispatch.source.hdr'), anthropic: tr('monitor.dispatch.source.anthropic'), openai: tr('monitor.dispatch.source.openai'), ident: tr('monitor.dispatch.source.ident'),
}
const dispatchTierLabels: Record<string, string> = { primary: tr('monitor.dispatch.tier.primary'), secondary: tr('monitor.dispatch.tier.secondary'), reserve: tr('monitor.dispatch.tier.reserve') }
const capabilityDimLabels: Record<string, string> = {
  resolution: tr('monitor.dispatch.dim.resolution'), quality: tr('monitor.dispatch.dim.quality'), count: tr('monitor.dispatch.dim.count'), format: tr('monitor.dispatch.dim.format'),
  duration: tr('monitor.dispatch.dim.duration'), smart_duration: tr('monitor.dispatch.dim.smart_duration'), aspect_ratio: tr('monitor.dispatch.dim.aspect_ratio'),
  audio: tr('monitor.dispatch.dim.audio'), transparent: tr('monitor.dispatch.dim.transparent'), reference_role: tr('monitor.dispatch.dim.reference_role'), reference_count: tr('monitor.dispatch.dim.reference_count'), profile: tr('monitor.dispatch.dim.profile'),
}
// no-match 键为 model|dim：拆开渲染为「模型 · 维度」
function noMatchLabel(key: string) {
  const idx = key.lastIndexOf('|')
  if (idx < 0) return key
  const model = key.slice(0, idx)
  const dim = capabilityDimLabels[key.slice(idx + 1)] || key.slice(idx + 1)
  return `${model} · ${dim}`
}
const selectionReasonLabel = (k: string) => dispatchReasonLabels[k] || k
const sessionSourceLabel = (k: string) => dispatchSourceLabels[k] || k
const tierLabel = (k: string) => dispatchTierLabels[k] || k

function sumCounter(m?: Record<string, number>) {
  return Object.values(m || {}).reduce((a, b) => a + num(b), 0)
}
function bindHitRate(m?: Record<string, number>) {
  const total = sumCounter(m)
  if (!total) return 0
  return (num(m?.bind) / total) * 100
}

const REASON_COLORS: Record<string, string> = {
  bind: TONE_COLORS.teal, hrw: TONE_COLORS.blue, overflow: TONE_COLORS.amber, probe: TONE_COLORS.red, cred_rotate: TONE_COLORS.violet,
}
const SOURCE_COLORS: Record<string, string> = {
  hdr: TONE_COLORS.indigo, anthropic: '#d97706', openai: TONE_COLORS.green, ident: TONE_COLORS.gray,
}
const FALLBACK_COLORS = ['#64748b', '#0891b2', '#a855f7', TONE_COLORS.gray]

// 构成条：按次数降序，生成占比分段
function buildMix(m: Record<string, number> | undefined, labelFn: (k: string) => string, colors: Record<string, string>) {
  const entries = Object.entries(m || {}).filter(([, v]) => num(v) > 0).sort((a, b) => b[1] - a[1])
  const total = entries.reduce((a, [, v]) => a + v, 0)
  return {
    total,
    segs: entries.map(([k, v], i) => ({
      k,
      label: labelFn(k),
      cnt: v,
      pct: total ? (v / total) * 100 : 0,
      color: colors[k] || FALLBACK_COLORS[i % FALLBACK_COLORS.length],
    })),
  }
}

const dispatchMixes = computed(() => {
  const w = dispatchWindow.value || {}
  return [
    { key: 'sel', label: tr('monitor.dispatch.mixSel'), ...buildMix(w.selections, selectionReasonLabel, REASON_COLORS) },
    { key: 'src', label: tr('monitor.dispatch.mixSrc'), ...buildMix(w.session_sources, sessionSourceLabel, SOURCE_COLORS) },
  ]
})

const dispatchStats = computed(() => {
  const w = dispatchWindow.value || {}
  return {
    selections: sumCounter(w.selections),
    bindRate: bindHitRate(w.selections),
    breakerOpens: num(w.breaker_opens),
    noCandidate: num(w.no_candidate),
  }
})

interface DetailGroup {
  key: string
  label: string
  tone: 'orange' | 'gray' | 'green' | 'red'
  note?: string
  items: { k: string; text: string; cnt: number }[]
}

// 折叠区明细：仅保留有数据的分组
const dispatchDetails = computed<DetailGroup[]>(() => {
  const w = dispatchWindow.value || {}
  const groups: DetailGroup[] = []
  const push = (key: string, label: string, m: Record<string, number> | undefined, fmt: (k: string) => string, tone: DetailGroup['tone'], note?: string) => {
    const items = Object.entries(m || {}).sort((a, b) => b[1] - a[1]).map(([k, cnt]) => ({ k, text: fmt(k), cnt }))
    if (items.length) groups.push({ key, label, tone, note, items })
  }
  push('ovf', tr('monitor.dispatch.detailOverflow'), w.overflow_by_tier, k => '→ ' + tierLabel(k), 'orange')
  push('rt', tr('monitor.dispatch.detailRetry'), w.retries, k => k, 'gray')
  push('lvf', tr('monitor.dispatch.detailFailover'), w.local_validate_failovers, k => k, 'green', tr('monitor.dispatch.noteFailover'))
  push('cex', tr('monitor.dispatch.detailExcluded'), w.capability_excluded, k => k, 'orange', tr('monitor.dispatch.noteExcluded'))
  push('cnm', tr('monitor.dispatch.detailNoMatch'), w.capability_no_match, noMatchLabel, 'red', tr('monitor.dispatch.noteNoMatch'))
  return groups
})
// 收起时仍需提醒的异常：规格无匹配次数挂在展开按钮上
const dispatchNoMatchCount = computed(() => sumCounter(dispatchWindow.value?.capability_no_match))

// 明细展开状态按浏览器记忆，默认收起
const DISPATCH_EXPAND_KEY = 'monitor:dispatch-expanded'
function readExpand(): boolean {
  try { return localStorage.getItem(DISPATCH_EXPAND_KEY) === '1' } catch { return false }
}
const dispatchExpanded = ref(readExpand())
function toggleDispatch() {
  dispatchExpanded.value = !dispatchExpanded.value
  try { localStorage.setItem(DISPATCH_EXPAND_KEY, dispatchExpanded.value ? '1' : '0') } catch { /* ignore */ }
}

// ---------- 数据拉取 ----------

async function fetchDashboard() {
  try {
    const res = await request.get('/admin/monitor/dashboard', { params: { minutes: timeRange.value } })
    dashboardData.value = res.data?.data || {}
  } catch {
    // 错误由 Axios 拦截器统一提示
  }
}

async function fetchSystemHistory() {
  try {
    const res = await request.get('/admin/monitor/system', { params: { minutes: timeRange.value } })
    systemHistory.value = res.data?.data?.history || []
  } catch {
    // 保留上一次数据
  }
}

async function fetchTraffic() {
  try {
    const res = await request.get('/admin/monitor/traffic', { params: { minutes: timeRange.value } })
    trafficData.value = res.data?.data || []
  } catch {
    // 保留上一次数据
  }
}

async function fetchDispatch() {
  try {
    const res = await request.get('/admin/monitor/dispatch', { params: { minutes: timeRange.value } })
    dispatchData.value = res.data?.data || res.data
  } catch {
    // 保留上一次数据
  }
}

// silent=true 用于定时轮询：不盖加载遮罩，避免每 30s 闪一次
async function fetchAll(silent = false) {
  if (!silent) loading.value = true
  try {
    await Promise.all([fetchDashboard(), fetchSystemHistory(), fetchTraffic(), fetchDispatch()])
    updatedAt.value = new Date()
  } finally {
    loading.value = false
  }
}

const poller = createPoller(() => fetchAll(true), POLL_MS)

onMounted(() => {
  fetchAll()
  poller.start()
})

onUnmounted(() => {
  poller.stop()
})
</script>

<template>
  <div class="mon">
    <!-- 页头：标题 + 告警状态 + 时间窗 -->
    <div class="mon-header">
      <div>
        <h1 class="mon-header__title">{{ $t('route.monitor') }}</h1>
        <p class="mon-header__desc">{{ $t('monitor.header.desc') }}</p>
      </div>
      <div class="mon-header__ops">
        <router-link :to="{ name: 'AdminAlertEvents' }" class="alert-pill" :class="alerts.firing > 0 ? 'is-crit' : 'is-ok'">
          <IconExclamationCircleFill v-if="alerts.firing > 0" />
          <IconCheckCircleFill v-else />
          <template v-if="alerts.firing > 0">
            <span><b>{{ alerts.firing }}</b> {{ $t('monitor.header.firingSuffix') }}</span>
            <em>{{ $t('monitor.header.critWarn', { critical: alerts.critical, warning: alerts.warning }) }}</em>
          </template>
          <template v-else>
            <span>{{ $t('monitor.header.noFiring') }}</span>
            <em v-if="alerts.ack > 0">{{ $t('monitor.header.acknowledged', { count: alerts.ack }) }}</em>
          </template>
          <IconRight class="alert-pill__arrow" />
        </router-link>
        <span class="mon-live">{{ updatedText }} · {{ $t('monitor.header.everySec', { n: POLL_MS / 1000 }) }}</span>
        <a-radio-group v-model="timeRange" type="button" size="small" @change="() => fetchAll()">
          <a-radio :value="5">{{ $t('monitor.header.m5') }}</a-radio>
          <a-radio :value="15">{{ $t('monitor.header.m15') }}</a-radio>
          <a-radio :value="30">{{ $t('monitor.header.m30') }}</a-radio>
          <a-radio :value="60">{{ $t('monitor.header.m60') }}</a-radio>
        </a-radio-group>
        <a-tooltip :content="$t('monitor.header.refreshNow')">
          <a-button size="small" @click="() => fetchAll()">
            <template #icon><IconRefresh /></template>
          </a-button>
        </a-tooltip>
      </div>
    </div>

    <a-spin :loading="loading" class="mon-spin">
      <!-- 趋势卡：当前值 + 峰值/均值 + 走势 -->
      <div class="mon-grid mon-grid--4">
        <section
          v-for="c in trendCards"
          :key="c.key"
          class="card tcard"
          :class="{ 'is-alert': c.level === 'crit' }"
        >
          <header class="tcard__head">
            <span class="tcard__dot" :style="{ background: c.chart.color }" />
            <span class="tcard__title">{{ c.title }}</span>
            <span v-if="c.level" class="chip" :class="'is-' + c.level">{{ LEVEL_TEXT[c.level] }}</span>
            <span class="tcard__meta">{{ c.meta }}</span>
          </header>
          <div class="tcard__metric">
            <span class="tcard__value" :class="c.level && c.level !== 'ok' ? 'tx-' + c.level : ''">
              {{ c.value }}<small>{{ c.unit }}</small>
            </span>
            <span v-if="c.stats" class="tcard__stats">
              {{ $t('monitor.trend.peak') }} <b>{{ c.fmt(c.stats.peak) }}</b>
              <i />
              {{ $t('monitor.trend.avg') }} <b>{{ c.fmt(c.stats.avg) }}</b>
            </span>
          </div>
          <VChart v-if="c.option" :option="c.option" :theme="chartTheme" class="tcard__chart" autoresize />
          <div v-else class="tcard__chart tcard__empty">{{ $t('monitor.trend.empty', { range: rangeText }) }}</div>
        </section>
      </div>

      <!-- 资源面板 -->
      <div class="mon-grid mon-grid--4">
        <!-- 服务质量 -->
        <section class="card panel">
          <header class="panel__head">
            <span class="panel__title">{{ $t('monitor.panel.quality') }}</span>
            <span class="panel__meta">{{ rangeText }}</span>
          </header>
          <div class="panel__primary">
            <div class="big">
              <span class="big__label">{{ $t('monitor.quality.p99') }}</span>
              <span class="big__value">{{ quality.p99.toFixed(0) }}<small>ms</small></span>
            </div>
            <div class="big big--end">
              <span class="big__label">{{ $t('monitor.quality.errorRate') }}</span>
              <span class="big__value" :class="quality.errLevel ? 'tx-' + quality.errLevel : ''">{{ quality.err.toFixed(2) }}<small>%</small></span>
            </div>
          </div>
          <a-tooltip :content="$t('monitor.quality.meterTip', { ok: quality.successPct.toFixed(2), err: quality.err.toFixed(2) })">
            <div class="meter">
              <i v-if="quality.successPct > 0" class="bg-ok" :style="{ width: quality.successPct + '%' }" />
              <i v-if="quality.err > 0" class="bg-crit" :style="{ width: Math.max(1, 100 - quality.successPct) + '%' }" />
            </div>
          </a-tooltip>
          <div class="kv">
            <div><span>P50</span><b>{{ quality.p50.toFixed(0) }}<small>ms</small></b></div>
            <div><span>P95</span><b>{{ quality.p95.toFixed(0) }}<small>ms</small></b></div>
            <div><span>4xx</span><b>{{ quality.rate4xx.toFixed(2) }}<small>%</small></b></div>
            <div><span>5xx</span><b :class="{ 'tx-crit': quality.rate5xx > 0 }">{{ quality.rate5xx.toFixed(2) }}<small>%</small></b></div>
          </div>
        </section>

        <!-- 数据库连接池 -->
        <section class="card panel">
          <header class="panel__head">
            <span class="panel__title">{{ $t('monitor.panel.dbPool') }}</span>
            <span class="chip" :class="'is-' + dbPool.usageLevel">{{ $t('monitor.db.usageChip', { pct: dbPool.usage.toFixed(0) }) }}</span>
          </header>
          <div class="panel__primary">
            <div class="big">
              <span class="big__label">{{ $t('monitor.db.established') }}</span>
              <span class="big__value">{{ dbPool.total }}<small>/ {{ dbPool.max || '—' }}</small></span>
            </div>
            <div class="big big--end">
              <span class="big__label">{{ $t('monitor.db.waiting') }}</span>
              <span class="big__value" :class="{ 'tx-warn': dbPool.waiting > 0 }">{{ dbPool.waiting }}</span>
            </div>
          </div>
          <a-tooltip :content="$t('monitor.db.meterTip', { active: dbPool.active, idle: dbPool.idle, max: dbPool.max })">
            <div class="meter">
              <i v-if="dbPool.activePct > 0" :style="{ width: dbPool.activePct + '%', background: TONE_COLORS.teal }" />
              <i v-if="dbPool.idlePct > 0" :style="{ width: dbPool.idlePct + '%', background: TONE_COLORS.teal + '55' }" />
            </div>
          </a-tooltip>
          <div class="kv">
            <div><span><em class="dot" :style="{ background: TONE_COLORS.teal }" />{{ $t('monitor.db.active') }}</span><b>{{ dbPool.active }}</b></div>
            <div><span><em class="dot" :style="{ background: TONE_COLORS.teal + '55' }" />{{ $t('monitor.db.idle') }}</span><b>{{ dbPool.idle }}</b></div>
            <div><span>{{ $t('monitor.panel.max') }}</span><b>{{ dbPool.max }}</b></div>
            <div><span>{{ $t('monitor.db.headroom') }}</span><b>{{ Math.max(0, dbPool.max - dbPool.total) }}</b></div>
          </div>
        </section>

        <!-- Redis -->
        <section class="card panel">
          <header class="panel__head">
            <span class="panel__title">{{ $t('monitor.panel.redis') }}</span>
            <span class="panel__meta">{{ $t('monitor.redis.connections', { count: redis.clients }) }}</span>
          </header>
          <div class="panel__primary">
            <div class="big">
              <span class="big__label">{{ $t('monitor.redis.hitRate') }}</span>
              <span class="big__value">{{ redis.hitRate.toFixed(1) }}<small>%</small></span>
            </div>
            <div class="big big--end">
              <span class="big__label">OPS</span>
              <span class="big__value">{{ fmtCompact(redis.ops) }}</span>
            </div>
          </div>
          <a-tooltip :content="$t('monitor.redis.meterTip', { hits: redis.hits.toLocaleString(), misses: redis.misses.toLocaleString() })">
            <div class="meter">
              <i v-if="redis.hitRate > 0" :style="{ width: Math.min(100, redis.hitRate) + '%', background: TONE_COLORS.blue }" />
            </div>
          </a-tooltip>
          <div class="kv">
            <div><span>{{ $t('monitor.redis.memory') }}</span><b>{{ fmtMB(redis.memMB) }}</b></div>
            <div><span>{{ $t('monitor.panel.max') }}</span><b>{{ redis.maxMemMB > 0 ? fmtMB(redis.maxMemMB) : $t('monitor.redis.unlimited') }}</b></div>
            <div><span>{{ $t('monitor.redis.hit') }}</span><b>{{ fmtCompact(redis.hits) }}</b></div>
            <div><span>{{ $t('monitor.redis.miss') }}</span><b>{{ fmtCompact(redis.misses) }}</b></div>
          </div>
        </section>

        <!-- 主机与运行时 -->
        <section class="card panel">
          <header class="panel__head">
            <span class="panel__title">{{ $t('monitor.panel.host') }}</span>
            <span class="chip" :class="'is-' + host.diskLevel">{{ $t('monitor.host.diskChip', { level: LEVEL_TEXT[host.diskLevel] }) }}</span>
          </header>
          <div class="panel__primary">
            <div class="big">
              <span class="big__label">{{ $t('monitor.host.diskUsage') }}</span>
              <span class="big__value" :class="host.diskLevel !== 'ok' ? 'tx-' + host.diskLevel : ''">{{ host.disk.toFixed(1) }}<small>%</small></span>
            </div>
            <div class="big big--end">
              <span class="big__label">{{ $t('monitor.host.capacity') }}</span>
              <span class="big__value big__value--sm">{{ host.diskUsed.toFixed(0) }}<small>/ {{ host.diskTotal.toFixed(0) }} GB</small></span>
            </div>
          </div>
          <div class="meter">
            <i v-if="host.disk > 0" :class="'bg-' + host.diskLevel" :style="{ width: Math.min(100, host.disk) + '%' }" />
          </div>
          <div class="kv">
            <div><span>Goroutine</span><b>{{ fmtCompact(host.goroutines) }}</b></div>
            <div><span>Heap</span><b>{{ fmtMB(host.heap) }}</b></div>
            <div><span>{{ $t('monitor.host.up') }}</span><b>{{ fmtBytesRate(host.sent) }}</b></div>
            <div><span>{{ $t('monitor.host.down') }}</span><b>{{ fmtBytesRate(host.recv) }}</b></div>
          </div>
        </section>
      </div>

      <!-- 调度引擎 -->
      <section class="card dsp">
        <header class="panel__head">
          <span class="panel__title">{{ $t('monitor.dispatch.title') }}</span>
          <span v-if="dispatchData?.available" class="panel__meta">{{ $t('monitor.dispatch.meta', { time: dispatchData.collected_at }) }}</span>
          <button
            v-if="dispatchData?.available && dispatchDetails.length"
            type="button"
            class="dsp__toggle"
            @click="toggleDispatch"
          >
            {{ dispatchExpanded ? $t('monitor.dispatch.collapse') : $t('monitor.dispatch.expand') }}
            <span v-if="!dispatchExpanded" class="dsp__count">{{ dispatchDetails.length }}</span>
            <span v-if="!dispatchExpanded && dispatchNoMatchCount > 0" class="dsp__alert">{{ $t('monitor.dispatch.noMatchBadge', { count: dispatchNoMatchCount }) }}</span>
            <IconDown class="dsp__arrow" :class="{ 'is-open': dispatchExpanded }" />
          </button>
        </header>

        <div v-if="dispatchData?.available" class="dsp__body">
          <div class="dsp__stats">
            <div class="stat">
              <span>{{ $t('monitor.dispatch.selections') }}</span>
              <b>{{ fmtCompact(dispatchStats.selections) }}</b>
            </div>
            <div class="stat">
              <span>{{ $t('monitor.dispatch.bindRate') }}</span>
              <b>{{ dispatchStats.bindRate.toFixed(1) }}<small>%</small></b>
            </div>
            <div class="stat" :class="{ 'is-warn': dispatchStats.breakerOpens > 0 }">
              <span>{{ $t('monitor.dispatch.breakerOpens') }}</span>
              <b>{{ dispatchStats.breakerOpens }}</b>
            </div>
            <div class="stat" :class="{ 'is-crit': dispatchStats.noCandidate > 0 }">
              <span>{{ $t('monitor.dispatch.noCandidate') }}</span>
              <b>{{ dispatchStats.noCandidate }}</b>
            </div>
          </div>

          <div class="dsp__mixes">
            <div v-for="m in dispatchMixes" :key="m.key" class="mix">
              <div class="mix__head">
                <span class="mix__label">{{ m.label }}</span>
                <span class="mix__total">{{ $t('monitor.dispatch.totalCount', { count: m.total.toLocaleString() }) }}</span>
              </div>
              <div class="mix__bar">
                <a-tooltip v-for="s in m.segs" :key="s.k" :content="$t('monitor.dispatch.segTip', { label: s.label, count: s.cnt.toLocaleString(), pct: s.pct.toFixed(1) })">
                  <i :style="{ flexGrow: s.cnt, background: s.color }" />
                </a-tooltip>
              </div>
              <div class="mix__legend">
                <span v-for="s in m.segs" :key="s.k">
                  <em class="dot" :style="{ background: s.color }" />{{ s.label }}
                  <b>{{ fmtCompact(s.cnt) }}</b>
                  <small>{{ s.pct.toFixed(0) }}%</small>
                </span>
                <span v-if="!m.segs.length" class="mix__none">{{ $t('monitor.dispatch.none') }}</span>
              </div>
            </div>
          </div>
        </div>
        <div v-else class="dsp__empty">{{ $t('monitor.dispatch.empty') }}</div>

        <div v-if="dispatchData?.available && dispatchExpanded && dispatchDetails.length" class="dsp__details">
          <div v-for="g in dispatchDetails" :key="g.key" class="detail">
            <span class="detail__label">
              {{ g.label }}
              <a-tooltip v-if="g.note" :content="g.note">
                <IconQuestionCircle class="detail__help" />
              </a-tooltip>
            </span>
            <div class="detail__items">
              <span v-for="it in g.items" :key="it.k" class="chip" :class="'is-' + g.tone">
                {{ it.text }}<b>{{ it.cnt.toLocaleString() }}</b>
              </span>
            </div>
          </div>
        </div>
      </section>
    </a-spin>
  </div>
</template>

<style scoped>
.mon { width: 100%; }
.mon-spin { width: 100%; display: block; }

/* ===== 页头（与总览 / 实时监控一致） ===== */
.mon-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}
.mon-header__title {
  font-size: 20px;
  font-weight: 700;
  color: var(--ta-text-primary);
  letter-spacing: -0.01em;
}
.mon-header__desc {
  margin-top: 2px;
  font-size: 13px;
  color: var(--ta-text-tertiary);
}
.mon-header__ops {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.mon-live {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--ta-text-tertiary);
  font-family: var(--ta-font-mono);
}
.mon-live::before {
  content: '';
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--ta-success);
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.18);
  animation: mon-pulse 2s infinite;
}
@keyframes mon-pulse { 50% { box-shadow: 0 0 0 5px rgba(16, 185, 129, 0.05); } }

/* 告警状态胶囊：点击进入告警记录 */
.alert-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px 0 9px;
  border-radius: 14px;
  font-size: 12px;
  text-decoration: none;
  border: 1px solid transparent;
  transition: filter var(--ta-duration-fast) var(--ta-ease);
}
.alert-pill:hover { filter: brightness(0.96); }
.alert-pill b { font-family: var(--ta-font-mono); font-weight: 700; }
.alert-pill em {
  font-style: normal;
  opacity: 0.8;
  padding-left: 6px;
  border-left: 1px solid rgba(127, 127, 127, 0.3);
}
.alert-pill__arrow { font-size: 11px; opacity: 0.6; }
.alert-pill.is-ok { background: rgba(16, 185, 129, 0.08); border-color: rgba(16, 185, 129, 0.2); color: #059669; }
.alert-pill.is-crit { background: rgba(239, 68, 68, 0.08); border-color: rgba(239, 68, 68, 0.25); color: #dc2626; }

/* ===== 栅格 / 卡片底板 ===== */
.mon-grid { display: grid; gap: 16px; margin-bottom: 16px; }
.mon-grid--4 { grid-template-columns: repeat(4, minmax(0, 1fr)); }

.card {
  position: relative;
  min-width: 0;
  background: var(--ta-bg-card);
  border: 1px solid var(--ta-border-light);
  border-radius: var(--ta-radius);
  box-shadow: var(--ta-shadow-default);
}
.card.is-alert { border-color: rgba(239, 68, 68, 0.35); }
.card.is-alert::before {
  content: '';
  position: absolute;
  left: -1px;
  top: 12px;
  bottom: 12px;
  width: 3px;
  border-radius: 0 3px 3px 0;
  background: var(--ta-danger);
}

/* ===== 语义色 ===== */
.tx-ok { color: #059669 !important; }
.tx-warn { color: #d97706 !important; }
.tx-crit { color: #dc2626 !important; }
.bg-ok { background: var(--ta-success); }
.bg-warn { background: var(--ta-warning); }
.bg-crit { background: var(--ta-danger); }

.chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 20px;
  padding: 0 7px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  flex-shrink: 0;
}
.chip b { font-family: var(--ta-font-mono); font-weight: 600; }
.chip.is-ok, .chip.is-green { background: rgba(16, 185, 129, 0.09); color: #059669; }
.chip.is-warn, .chip.is-orange { background: rgba(245, 158, 11, 0.1); color: #d97706; }
.chip.is-crit, .chip.is-red { background: rgba(239, 68, 68, 0.08); color: #dc2626; }
.chip.is-gray { background: var(--ta-bg-secondary); color: var(--ta-text-secondary); }

.dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: 2px;
  margin-right: 5px;
  flex-shrink: 0;
}

/* ===== 趋势卡 ===== */
.tcard {
  display: flex;
  flex-direction: column;
  padding: 14px 16px 8px;
}
.tcard__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.tcard__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}
.tcard__title {
  font-size: 13px;
  font-weight: 600;
  color: var(--ta-text-secondary);
  white-space: nowrap;
}
.tcard__meta {
  margin-left: auto;
  font-size: 12px;
  color: var(--ta-text-tertiary);
  font-family: var(--ta-font-mono);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.tcard__metric {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  margin-top: 8px;
}
.tcard__value {
  font-family: var(--ta-font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 26px;
  font-weight: 700;
  line-height: 1.1;
  letter-spacing: -0.02em;
  color: var(--ta-text-primary);
  white-space: nowrap;
}
.tcard__value small,
.big__value small,
.kv b small,
.stat b small {
  margin-left: 3px;
  font-size: 12px;
  font-weight: 500;
  letter-spacing: 0;
  color: var(--ta-text-tertiary);
}
.tcard__stats {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: var(--ta-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
}
.tcard__stats b {
  font-family: var(--ta-font-mono);
  font-weight: 600;
  color: var(--ta-text-secondary);
}
.tcard__stats i {
  width: 1px;
  height: 10px;
  margin: 0 4px;
  background: var(--ta-border);
}
.tcard__chart {
  width: 100%;
  height: 128px;
  margin-top: 6px;
}
.tcard__empty {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  color: var(--ta-text-tertiary);
  border-radius: 6px;
  background: repeating-linear-gradient(-45deg, transparent 0 6px, var(--ta-bg-secondary) 6px 7px);
}

/* ===== 资源面板 ===== */
.panel {
  display: flex;
  flex-direction: column;
  padding: 0 16px 14px;
}
.panel__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 42px;
  border-bottom: 1px solid var(--ta-border-light);
}
.panel__title {
  font-size: 14px;
  font-weight: 600;
  color: var(--ta-text-primary);
  white-space: nowrap;
}
.panel__meta {
  font-size: 12px;
  color: var(--ta-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.panel > .panel__head > .chip,
.panel > .panel__head > .panel__meta { margin-left: auto; }

.panel__primary {
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  gap: 12px;
  margin-top: 12px;
}
.big { display: flex; flex-direction: column; min-width: 0; }
.big--end { align-items: flex-end; text-align: right; }
.big__label {
  font-size: 12px;
  color: var(--ta-text-tertiary);
  line-height: 18px;
}
.big__value {
  font-family: var(--ta-font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 22px;
  font-weight: 700;
  line-height: 1.2;
  letter-spacing: -0.02em;
  color: var(--ta-text-primary);
  white-space: nowrap;
}
.big__value--sm { font-size: 16px; line-height: 26px; }

.meter {
  display: flex;
  gap: 2px;
  height: 6px;
  margin: 10px 0 12px;
  border-radius: 3px;
  overflow: hidden;
  background: var(--ta-bg-secondary);
}
.meter i {
  display: block;
  height: 100%;
  border-radius: 3px;
  transition: width 0.4s var(--ta-ease);
}

.kv {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
  padding-top: 10px;
  border-top: 1px dashed var(--ta-border);
}
.kv > div { min-width: 0; }
.kv span {
  display: flex;
  align-items: center;
  font-size: 11px;
  color: var(--ta-text-tertiary);
  line-height: 16px;
  white-space: nowrap;
}
.kv b {
  display: block;
  margin-top: 2px;
  font-family: var(--ta-font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 13px;
  font-weight: 600;
  color: var(--ta-text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.kv b small { font-size: 11px; margin-left: 2px; }

/* ===== 调度引擎 ===== */
.dsp { padding: 0 16px; }
.dsp__toggle {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 26px;
  padding: 0 8px 0 10px;
  border: none;
  border-radius: 6px;
  background: transparent;
  font-size: 12px;
  color: var(--ta-text-secondary);
  cursor: pointer;
  transition: background var(--ta-duration-fast) var(--ta-ease);
}
.dsp__toggle:hover { background: var(--ta-bg-secondary); color: var(--ta-text-primary); }
.dsp__count {
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 9px;
  background: var(--ta-bg-secondary);
  font-family: var(--ta-font-mono);
  font-weight: 600;
  line-height: 18px;
  text-align: center;
}
.dsp__toggle:hover .dsp__count { background: var(--ta-bg-card); }
.dsp__alert {
  height: 18px;
  padding: 0 6px;
  border-radius: 9px;
  background: rgba(239, 68, 68, 0.1);
  color: #dc2626;
  font-weight: 600;
  line-height: 18px;
}
.dsp__arrow { transition: transform var(--ta-duration-normal) var(--ta-ease); }
.dsp__arrow.is-open { transform: rotate(180deg); }

.dsp__body {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
  gap: 24px;
  padding: 14px 0;
}
.dsp__stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  align-content: center;
}
.stat {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border-radius: 8px;
  background: var(--ta-bg-secondary);
  min-width: 0;
}
.stat span {
  font-size: 12px;
  color: var(--ta-text-tertiary);
  white-space: nowrap;
}
.stat b {
  font-family: var(--ta-font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 20px;
  font-weight: 700;
  line-height: 1.2;
  color: var(--ta-text-primary);
  white-space: nowrap;
}
.stat.is-warn { background: rgba(245, 158, 11, 0.1); }
.stat.is-warn b { color: #d97706; }
.stat.is-crit { background: rgba(239, 68, 68, 0.08); }
.stat.is-crit b { color: #dc2626; }

.dsp__mixes {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 12px;
  padding-left: 24px;
  border-left: 1px solid var(--ta-border-light);
  min-width: 0;
}
.mix__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  margin-bottom: 6px;
}
.mix__label { font-size: 12px; font-weight: 600; color: var(--ta-text-secondary); }
.mix__total { font-size: 11px; color: var(--ta-text-tertiary); font-family: var(--ta-font-mono); }
.mix__bar {
  display: flex;
  gap: 2px;
  height: 8px;
  border-radius: 4px;
  overflow: hidden;
  background: var(--ta-bg-secondary);
}
.mix__bar i {
  display: block;
  flex-basis: 0;
  min-width: 3px;
  height: 100%;
  cursor: default;
  transition: opacity var(--ta-duration-fast);
}
.mix__bar i:hover { opacity: 0.8; }
.mix__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  margin-top: 6px;
  font-size: 12px;
  color: var(--ta-text-secondary);
}
.mix__legend > span { display: inline-flex; align-items: center; white-space: nowrap; }
.mix__legend b {
  margin-left: 6px;
  font-family: var(--ta-font-mono);
  font-weight: 600;
  color: var(--ta-text-primary);
}
.mix__legend small {
  margin-left: 4px;
  font-size: 11px;
  color: var(--ta-text-tertiary);
  font-family: var(--ta-font-mono);
}
.mix__none { color: var(--ta-text-tertiary); }

.dsp__empty {
  padding: 18px 0;
  font-size: 13px;
  color: var(--ta-text-tertiary);
}

.dsp__details {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 0 14px;
  border-top: 1px dashed var(--ta-border);
  animation: dsp-in var(--ta-duration-slow) var(--ta-ease);
}
@keyframes dsp-in { from { opacity: 0; transform: translateY(-4px); } }
.detail {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.detail__label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  width: 104px;
  flex-shrink: 0;
  line-height: 20px;
  font-size: 12px;
  color: var(--ta-text-tertiary);
}
.detail__help { color: var(--ta-text-weakest); cursor: help; }
.detail__items { display: flex; flex-wrap: wrap; gap: 6px; min-width: 0; }

/* ===== 窄屏降级 ===== */
@media (max-width: 1440px) {
  .dsp__body { grid-template-columns: minmax(0, 1fr); gap: 14px; }
  .dsp__mixes { padding-left: 0; border-left: none; }
}
@media (max-width: 1280px) {
  .mon-grid--4 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 767px) {
  .mon-grid--4 { grid-template-columns: minmax(0, 1fr); }
  .dsp__stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .alert-pill em { display: none; }
  .detail { flex-direction: column; gap: 4px; }
}
</style>
