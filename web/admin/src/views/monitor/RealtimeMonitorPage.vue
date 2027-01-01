<script setup lang="ts">
/**
 * 实时监控（当前进程视角）
 *
 * 版面按运营价值排序：吞吐指标 → 趋势 → 在途请求/分布 → Worker 池 → 进程运行时（默认折叠）。
 * 内存 / GC 是开发诊断信息，日常巡检不需要，折叠后只在摘要行露出关键值。
 *
 * RPM/TPM 后端只给当前值（Redis 60s 滑动窗口）没有历史，迷你线由前端在本页会话内
 * 按每次轮询累积（最多 30 个点），刷新页面后重新积累。
 */
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { LineChart, BarChart } from 'echarts/charts'
import { GridComponent, TooltipComponent, LegendComponent } from 'echarts/components'
import VChart from 'vue-echarts'
import {
  IconThunderbolt,
  IconList,
  IconApps,
  IconDownload,
  IconUpload,
  IconStorage,
  IconPause,
  IconPlayArrow,
  IconRight,
} from '@arco-design/web-vue/es/icon'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { createPoller } from '@/composables/usePolling'
import { useChartTheme, TONE_COLORS } from '@/utils/chartTheme'
import StatTile from '@/components/dashboard/StatTile.vue'
import DashCard from '@/components/dashboard/DashCard.vue'

use([CanvasRenderer, LineChart, BarChart, GridComponent, TooltipComponent, LegendComponent])

const chartTheme = useChartTheme()

const POLL_MS = 10000
const RATE_HISTORY_MAX = 30
const SLOW_MS = 60000

const data = ref<any>({})
const loading = ref(true)
const paused = ref(false)
const lastUpdated = ref<Date | null>(null)
const now = ref(Date.now())
const runtimeOpen = ref(false)
const distMode = ref<'model' | 'channel'>('model')
const rpmHistory = ref<number[]>([])
const tpmHistory = ref<number[]>([])
let elapsedTimer: ReturnType<typeof setInterval> | null = null

// 隐藏期间的监控数据无展示意义：页面隐藏时暂停，恢复可见时立即补拉
const poller = createPoller(fetchRealtime, POLL_MS)

async function fetchRealtime() {
  try {
    const res = await request.get('/admin/monitor/realtime')
    data.value = res.data?.data || {}
    lastUpdated.value = new Date()
    pushRate(rpmHistory, Number(data.value.rpm) || 0)
    pushRate(tpmHistory, Number(data.value.tpm) || 0)
  } catch {
    // 拦截器已提示
  } finally {
    loading.value = false
  }
}

function pushRate(list: typeof rpmHistory, v: number) {
  const next = [...list.value, v]
  list.value = next.length > RATE_HISTORY_MAX ? next.slice(-RATE_HISTORY_MAX) : next
}

function togglePause() {
  paused.value = !paused.value
  if (paused.value) poller.stop()
  else {
    fetchRealtime()
    poller.start()
  }
}

// ===== 格式化 =====
function fmtBytes(v: number): { value: string; unit: string } {
  if (!v || v < 1024) return { value: (v || 0).toFixed(0), unit: 'B/s' }
  if (v < 1024 * 1024) return { value: (v / 1024).toFixed(1), unit: 'KB/s' }
  return { value: (v / 1024 / 1024).toFixed(1), unit: 'MB/s' }
}
const bytesText = (v: number) => { const b = fmtBytes(v); return `${b.value} ${b.unit}` }

function fmtCompact(v: number): { value: string; unit?: string } {
  if (v >= 1e6) return { value: (v / 1e6).toFixed(2), unit: 'M' }
  if (v >= 1e4) return { value: (v / 1e3).toFixed(1), unit: 'K' }
  return { value: (v || 0).toLocaleString() }
}

function fmtMB(v: number | undefined, d = 1) {
  return v === undefined || v === null ? '0' : Number(v).toFixed(d)
}

function fmtClock(ts: string | Date) {
  const d = new Date(ts)
  return `${String(d.getMinutes()).padStart(2, '0')}:${String(d.getSeconds()).padStart(2, '0')}`
}

function elapsedMs(start: string) {
  return now.value - new Date(start).getTime()
}

function fmtElapsed(start: string): string {
  const ms = elapsedMs(start)
  if (ms < 1000) return ms + 'ms'
  if (ms < 60000) return (ms / 1000).toFixed(1) + 's'
  const m = Math.floor(ms / 60000)
  const s = Math.floor((ms % 60000) / 1000)
  if (m < 60) return `${m}m ${s}s`
  return `${Math.floor(m / 60)}h ${m % 60}m`
}

const updatedText = computed(() =>
  lastUpdated.value ? lastUpdated.value.toLocaleTimeString('zh-CN', { hour12: false }) : '—',
)

// ===== 派生 =====
const conc = computed(() => data.value.concurrency || {})
const bw = computed(() => data.value.bandwidth || {})
const goRt = computed(() => data.value.go_runtime || {})
const mem = computed(() => goRt.value.memory || {})
const gc = computed(() => goRt.value.gc || {})
const history = computed<any[]>(() => data.value.history || [])
const bwHistory = computed<any[]>(() => data.value.bandwidth_history || [])
const pool = computed(() => data.value.sync_image_pool || {})

const peak = (arr: any[], k: string) => arr.reduce((m, h) => Math.max(m, Number(h[k]) || 0), 0)
// 迷你线取最近 30 个点，与趋势图同源
const tail = (arr: any[], k: string) => arr.slice(-30).map(h => Number(h[k]) || 0)

const workerPct = computed(() => {
  const t = pool.value.worker_total || 0
  return t > 0 ? Math.min(100, ((pool.value.worker_busy || 0) / t) * 100) : 0
})
const queuePct = computed(() => {
  const c = pool.value.queue_cap || 0
  return c > 0 ? Math.min(100, ((pool.value.queue_depth || 0) / c) * 100) : 0
})
// 队列水位：>95% 红（即将背压 429）、>80% 橙、否则主色
const queueColor = computed(() => (queuePct.value > 95 ? TONE_COLORS.red : queuePct.value > 80 ? TONE_COLORS.amber : TONE_COLORS.teal))

const tiles = computed(() => {
  const rpm = Number(data.value.rpm) || 0
  const tpm = fmtCompact(Number(data.value.tpm) || 0)
  const bin = fmtBytes(bw.value.bytes_in_per_sec || 0)
  const bout = fmtBytes(bw.value.bytes_out_per_sec || 0)
  const list: any[] = [
    { key: 'conc', label: tr('monitor.rt.tileConc'), value: String(conc.value.total_active || 0), icon: IconThunderbolt, tone: 'teal',
      foot: tr('monitor.rt.concFoot', { stream: conc.value.streaming_active || 0, plain: conc.value.non_streaming_active || 0 }), spark: tail(history.value, 'total_active') },
    { key: 'rpm', label: 'RPM', hint: tr('monitor.rt.window60'), value: rpm.toLocaleString(), icon: IconList, tone: 'blue',
      foot: rpmHistory.value.length > 1 ? tr('monitor.rt.pagePeak', { value: Math.max(...rpmHistory.value).toLocaleString() }) : tr('monitor.rt.rpmFoot'), spark: rpmHistory.value },
    { key: 'tpm', label: 'TPM', hint: tr('monitor.rt.window60'), value: tpm.value, unit: tpm.unit, icon: IconApps, tone: 'violet',
      foot: tpmHistory.value.length > 1 ? tr('monitor.rt.pagePeak', { value: `${fmtCompact(Math.max(...tpmHistory.value)).value}${fmtCompact(Math.max(...tpmHistory.value)).unit || ''}` }) : tr('monitor.rt.tpmFoot'), spark: tpmHistory.value },
    { key: 'in', label: tr('monitor.rt.tileIn'), value: bin.value, unit: bin.unit, icon: IconDownload, tone: 'green',
      foot: tr('monitor.rt.peakFoot', { value: bytesText(peak(bwHistory.value, 'bytes_in_per_sec')) }), spark: tail(bwHistory.value, 'bytes_in_per_sec') },
    { key: 'out', label: tr('monitor.rt.tileOut'), value: bout.value, unit: bout.unit, icon: IconUpload, tone: 'amber',
      foot: tr('monitor.rt.peakFoot', { value: bytesText(peak(bwHistory.value, 'bytes_out_per_sec')) }), spark: tail(bwHistory.value, 'bytes_out_per_sec') },
  ]
  if (pool.value.enabled) {
    list.push({ key: 'queue', label: tr('monitor.rt.tileQueue'), value: queuePct.value.toFixed(0) + '%', icon: IconStorage,
      tone: queuePct.value > 95 ? 'red' : queuePct.value > 80 ? 'amber' : 'teal',
      foot: tr('monitor.rt.queueFoot', { depth: pool.value.queue_depth || 0, cap: pool.value.queue_cap || 0, busy: pool.value.worker_busy || 0, total: pool.value.worker_total || 0 }),
      alert: queuePct.value > 95 })
  } else {
    list.push({ key: 'goroutine', label: 'Goroutine', value: (goRt.value.num_goroutine || 0).toLocaleString(), icon: IconStorage, tone: 'gray',
      foot: `Heap ${fmtMB(mem.value.heap_alloc_mb ?? data.value.runtime?.heap_alloc_mb, 0)} MB` })
  }
  return list
})

// 在途请求：耗时最长的排最前（卡住的请求才是要看的）
const activeRequests = computed(() =>
  [...(data.value.active_requests || [])].sort((a: any, b: any) => new Date(a.start_time).getTime() - new Date(b.start_time).getTime()),
)

function toDist(m: Record<string, number> = {}) {
  const entries = Object.entries(m).sort(([, a], [, b]) => b - a).slice(0, 10)
  const max = entries.length ? entries[0][1] : 1
  return entries.map(([k, v]) => ({ name: k, count: v, pct: (v / max) * 100 }))
}
const distRows = computed(() => (distMode.value === 'model' ? toDist(data.value.by_model) : toDist(data.value.by_channel)))
const poolInflight = computed(() => toDist(pool.value.channel_inflight))

const heapPct = computed(() => {
  const sys = mem.value.heap_sys_mb
  return sys ? Math.min(100, (mem.value.heap_inuse_mb / sys) * 100) : 0
})

// ===== 图表 =====
const lineLegend = { top: 0, right: 0, icon: 'roundRect', itemWidth: 10, itemHeight: 3, textStyle: { fontSize: 11 } }
const axisLabel = { fontSize: 11 }

const concOption = computed(() => ({
  tooltip: { trigger: 'axis' },
  legend: lineLegend,
  grid: { left: 32, right: 8, top: 28, bottom: 22 },
  xAxis: { type: 'category', boundaryGap: false, data: history.value.map(h => fmtClock(h.timestamp)), axisLabel, axisTick: { show: false } },
  yAxis: { type: 'value', minInterval: 1, axisLabel, splitLine: { lineStyle: { type: 'dashed' } } },
  series: [
    { name: tr('monitor.rt.seriesTotal'), type: 'line', step: 'middle', symbol: 'none', data: history.value.map(h => h.total_active),
      lineStyle: { width: 2, color: TONE_COLORS.teal }, itemStyle: { color: TONE_COLORS.teal }, areaStyle: { color: 'rgba(13,148,136,0.08)' } },
    { name: tr('monitor.rt.seriesStream'), type: 'line', step: 'middle', symbol: 'none', data: history.value.map(h => h.streaming_active),
      lineStyle: { width: 1.5, color: TONE_COLORS.indigo }, itemStyle: { color: TONE_COLORS.indigo } },
    { name: tr('monitor.rt.seriesPlain'), type: 'line', step: 'middle', symbol: 'none', data: history.value.map(h => h.non_streaming_active),
      lineStyle: { width: 1.5, color: TONE_COLORS.amber }, itemStyle: { color: TONE_COLORS.amber } },
  ],
}))

const bwOption = computed(() => ({
  tooltip: { trigger: 'axis', valueFormatter: (v: number) => bytesText(v) },
  legend: lineLegend,
  grid: { left: 64, right: 8, top: 28, bottom: 22 },
  xAxis: { type: 'category', boundaryGap: false, data: bwHistory.value.map(h => fmtClock(h.timestamp)), axisLabel, axisTick: { show: false } },
  yAxis: { type: 'value', axisLabel: { ...axisLabel, formatter: (v: number) => bytesText(v) }, splitLine: { lineStyle: { type: 'dashed' } } },
  series: [
    { name: tr('monitor.rt.seriesIn'), type: 'line', smooth: true, symbol: 'none', data: bwHistory.value.map(h => h.bytes_in_per_sec),
      lineStyle: { width: 1.5, color: TONE_COLORS.blue }, itemStyle: { color: TONE_COLORS.blue }, areaStyle: { color: 'rgba(2,132,199,0.08)' } },
    { name: tr('monitor.rt.seriesOut'), type: 'line', smooth: true, symbol: 'none', data: bwHistory.value.map(h => h.bytes_out_per_sec),
      lineStyle: { width: 1.5, color: TONE_COLORS.green }, itemStyle: { color: TONE_COLORS.green }, areaStyle: { color: 'rgba(16,185,129,0.08)' } },
  ],
}))

// 折叠时不构造 option，避免对不可见图表做无用计算
const gcOptionComputed = computed(() => {
  if (!runtimeOpen.value) return null
  const pauses: number[] = (gc.value.recent_pause_ms || []).slice().reverse()
  const base = (gc.value.num_gc || 0) - pauses.length
  return {
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' }, valueFormatter: (v: number) => v?.toFixed(2) + ' ms' },
    grid: { left: 48, right: 8, top: 8, bottom: 20 },
    xAxis: { type: 'category', data: pauses.map((_, i) => `#${base + i + 1}`), axisLabel, axisTick: { show: false } },
    yAxis: { type: 'value', axisLabel: { ...axisLabel, formatter: (v: number) => v.toFixed(2) + 'ms' }, splitLine: { lineStyle: { type: 'dashed' } } },
    series: [{ type: 'bar', data: pauses, barMaxWidth: 18, itemStyle: { color: TONE_COLORS.gray, borderRadius: [3, 3, 0, 0] } }],
  }
})

onMounted(() => {
  fetchRealtime()
  poller.start()
  elapsedTimer = setInterval(() => { now.value = Date.now() }, 1000)
})

onUnmounted(() => {
  poller.stop()
  if (elapsedTimer) clearInterval(elapsedTimer)
  elapsedTimer = null
})
</script>

<template>
  <div class="rt">
    <div class="rt-header">
      <div>
        <h1 class="rt-header__title">{{ $t('route.realtime') }}</h1>
        <p class="rt-header__desc">{{ $t('monitor.rt.desc') }}</p>
      </div>
      <div class="rt-header__ops">
        <span class="rt-live" :class="{ 'is-paused': paused }">
          {{ updatedText }} · {{ paused ? $t('monitor.rt.paused') : $t('monitor.header.everySec', { n: POLL_MS / 1000 }) }}
        </span>
        <AButton size="small" @click="togglePause">
          <template #icon><IconPlayArrow v-if="paused" /><IconPause v-else /></template>
          {{ paused ? $t('monitor.rt.resume') : $t('monitor.rt.pause') }}
        </AButton>
      </div>
    </div>

    <ASpin :loading="loading" class="rt-spin">
      <!-- 指标 -->
      <div class="rt-grid rt-grid--tiles">
        <StatTile
          v-for="t in tiles"
          :key="t.key"
          :label="t.label"
          :value="t.value"
          :unit="t.unit"
          :icon="t.icon"
          :tone="t.tone"
          :hint="t.hint"
          :foot="t.foot"
          :spark="t.spark"
          :alert="t.alert"
        />
      </div>

      <!-- 趋势 -->
      <div class="rt-grid rt-grid--2">
        <DashCard :title="$t('monitor.rt.concTrend')" :scope="$t('monitor.rt.scope10min')">
          <VChart :option="concOption" :theme="chartTheme" autoresize class="rt-chart" />
        </DashCard>
        <DashCard :title="$t('monitor.rt.bwTrend')" :scope="$t('monitor.rt.scope10min')">
          <VChart :option="bwOption" :theme="chartTheme" autoresize class="rt-chart" />
        </DashCard>
      </div>

      <!-- 在途请求 + 分布 -->
      <div class="rt-grid rt-grid--main">
        <DashCard :title="$t('monitor.rt.inflight')" :scope="$t('monitor.rt.inflightScope')" flush>
          <template #badge><span class="rt-count">{{ activeRequests.length }}</span></template>
          <div class="rt-table-wrap">
            <ATable
              :data="activeRequests"
              :pagination="activeRequests.length > 20 ? { pageSize: 20, size: 'small' } : false"
              size="small"
              :bordered="false"
              :scroll="{ x: 760 }"
              row-key="request_id"
            >
              <template #empty><div class="rt-empty">{{ $t('monitor.rt.inflightEmpty') }}</div></template>
              <template #columns>
                <ATableColumn :title="$t('monitor.rt.colRequestId')" :width="190" ellipsis tooltip>
                  <template #cell="{ record }"><span class="rt-mono">{{ record.task_id || record.request_id }}</span></template>
                </ATableColumn>
                <ATableColumn :title="$t('monitor.col.tenant')" data-index="tenant_id" :width="70" />
                <ATableColumn :title="$t('monitor.col.model')" data-index="model_name" :width="170" ellipsis tooltip />
                <ATableColumn :title="$t('monitor.col.channel')" :width="150" ellipsis tooltip>
                  <template #cell="{ record }">{{ record.channel_name || '—' }}</template>
                </ATableColumn>
                <ATableColumn :title="$t('monitor.col.type')" :width="84">
                  <template #cell="{ record }">
                    <span v-if="record.is_async_task" class="rt-tag is-blue">{{ $t('monitor.rt.tagAsync') }}</span>
                    <span v-else class="rt-tag" :class="record.is_stream ? 'is-green' : 'is-orange'">{{ record.is_stream ? $t('monitor.rt.seriesStream') : $t('monitor.rt.seriesPlain') }}</span>
                  </template>
                </ATableColumn>
                <ATableColumn :title="$t('monitor.rt.colElapsed')" :width="96" align="right">
                  <template #cell="{ record }">
                    <span class="rt-mono" :class="{ 'is-slow': elapsedMs(record.start_time) > SLOW_MS }">{{ fmtElapsed(record.start_time) }}</span>
                  </template>
                </ATableColumn>
                <ATableColumn :title="$t('monitor.rt.colPath')" data-index="path" ellipsis tooltip />
              </template>
            </ATable>
          </div>
        </DashCard>
        <DashCard :title="$t('monitor.rt.distTitle')">
          <template #extra>
            <ARadioGroup v-model="distMode" type="button" size="small">
              <ARadio value="model">{{ $t('monitor.rt.byModel') }}</ARadio>
              <ARadio value="channel">{{ $t('monitor.rt.byChannel') }}</ARadio>
            </ARadioGroup>
          </template>
          <div v-if="distRows.length" class="rt-dist">
            <div v-for="d in distRows" :key="d.name" class="rt-dist__row">
              <div class="rt-dist__label">
                <span class="rt-dist__name" :title="d.name">{{ d.name }}</span>
                <b class="rt-mono">{{ d.count }}</b>
              </div>
              <div class="rt-bar"><i :style="{ width: d.pct + '%', background: distMode === 'model' ? TONE_COLORS.teal : TONE_COLORS.indigo }" /></div>
            </div>
          </div>
          <div v-else class="rt-empty">{{ $t('monitor.rt.distEmpty') }}</div>
        </DashCard>
      </div>

      <!-- Worker 池 -->
      <DashCard v-if="pool.enabled" :title="$t('monitor.rt.poolTitle')" class="rt-block">
        <template #badge><span class="rt-tag is-blue">{{ $t('monitor.rt.poolBadge') }}</span></template>
        <div class="rt-kv rt-kv--6">
          <div>
            <span>{{ $t('monitor.rt.workerBusy') }}</span>
            <b>{{ pool.worker_busy || 0 }}<small>/ {{ pool.worker_total || 0 }}</small></b>
            <div class="rt-bar"><i :style="{ width: workerPct + '%' }" /></div>
          </div>
          <div>
            <span>{{ $t('monitor.rt.queueLevel') }}</span>
            <b>{{ pool.queue_depth || 0 }}<small>/ {{ pool.queue_cap || 0 }}</small></b>
            <div class="rt-bar"><i :style="{ width: queuePct + '%', background: queueColor }" /></div>
          </div>
          <div><span>{{ $t('monitor.rt.enqueued') }}</span><b>{{ (pool.enqueued || 0).toLocaleString() }}</b></div>
          <div><span>{{ $t('monitor.rt.succeeded') }}</span><b class="is-green">{{ (pool.succeeded || 0).toLocaleString() }}</b></div>
          <div><span>{{ $t('monitor.rt.failed') }}</span><b :class="{ 'is-red': (pool.failed || 0) > 0 }">{{ (pool.failed || 0).toLocaleString() }}</b></div>
          <div><span>{{ $t('monitor.rt.rejected') }}</span><b :class="{ 'is-red': (pool.rejected || 0) > 0 }">{{ (pool.rejected || 0).toLocaleString() }}</b></div>
        </div>
        <div v-if="poolInflight.length" class="rt-inflight">
          <div class="rt-sub-title">{{ $t('monitor.rt.perChannelInflight') }}</div>
          <div class="rt-dist rt-dist--inline">
            <div v-for="d in poolInflight" :key="d.name" class="rt-dist__row">
              <div class="rt-dist__label">
                <span class="rt-dist__name">{{ $t('monitor.rt.channelN', { name: d.name }) }}</span>
                <b class="rt-mono">{{ d.count }}</b>
              </div>
              <div class="rt-bar"><i :style="{ width: d.pct + '%', background: TONE_COLORS.violet }" /></div>
            </div>
          </div>
        </div>
      </DashCard>

      <!-- 进程运行时（默认折叠） -->
      <section class="rt-runtime" :class="{ 'is-open': runtimeOpen }">
        <header class="rt-runtime__head" @click="runtimeOpen = !runtimeOpen">
          <IconRight class="rt-runtime__chev" />
          <h3>{{ $t('monitor.rt.runtime') }}</h3>
          <span class="rt-runtime__summary">
            Go {{ goRt.go_version || '—' }} · {{ $t('monitor.trend.cores', { n: goRt.num_cpu || 0 }) }} · {{ $t('monitor.rt.uptime', { uptime: goRt.uptime || '—' }) }}
            · Goroutine {{ (goRt.num_goroutine || 0).toLocaleString() }} · Heap {{ fmtMB(mem.heap_alloc_mb ?? data.runtime?.heap_alloc_mb, 0) }} MB
            · GC CPU {{ ((gc.gc_cpu_fraction || 0) * 100).toFixed(2) }}%
          </span>
          <span class="rt-runtime__toggle">{{ runtimeOpen ? $t('monitor.rt.collapse') : $t('monitor.rt.expand') }}</span>
        </header>
        <div v-if="runtimeOpen" class="rt-runtime__body">
          <div class="rt-kv rt-kv--4">
            <div><span>{{ $t('monitor.rt.memInUse') }}</span><b>{{ fmtMB(mem.alloc_mb) }}<small>MB</small></b></div>
            <div><span>{{ $t('monitor.rt.memFromOS') }}</span><b>{{ fmtMB(mem.sys_mb) }}<small>MB</small></b></div>
            <div><span>{{ $t('monitor.rt.memTotalAlloc') }}</span><b>{{ fmtMB(mem.total_alloc_mb) }}<small>MB</small></b></div>
            <div>
              <span>{{ $t('monitor.rt.heapMem') }}</span>
              <b>{{ fmtMB(mem.heap_inuse_mb) }}<small>/ {{ fmtMB(mem.heap_sys_mb) }} MB</small></b>
              <div class="rt-bar"><i :style="{ width: heapPct + '%' }" /></div>
            </div>
            <div><span>{{ $t('monitor.rt.heapIdle') }}</span><b>{{ fmtMB(mem.heap_idle_mb) }}<small>MB</small></b></div>
            <div><span>{{ $t('monitor.rt.heapReleased') }}</span><b>{{ fmtMB(mem.heap_released_mb) }}<small>MB</small></b></div>
            <div><span>{{ $t('monitor.rt.heapObjects') }}</span><b>{{ (mem.heap_objects || 0).toLocaleString() }}</b></div>
            <div><span>{{ $t('monitor.rt.stackInUse') }}</span><b>{{ fmtMB(mem.stack_inuse_mb) }}<small>MB</small></b></div>
            <div><span>{{ $t('monitor.rt.gcCount') }}</span><b>{{ (gc.num_gc || 0).toLocaleString() }}</b></div>
            <div><span>{{ $t('monitor.rt.gcForced') }}</span><b>{{ gc.num_forced_gc || 0 }}</b></div>
            <div><span>{{ $t('monitor.rt.gcLastPause') }}</span><b>{{ fmtMB(gc.pause_last_ms, 2) }}<small>ms</small></b></div>
            <div><span>{{ $t('monitor.rt.gcNextThreshold') }}</span><b>{{ fmtMB(gc.next_gc_mb) }}<small>MB</small></b></div>
          </div>
          <div class="rt-gc">
            <div class="rt-sub-title">{{ $t('monitor.rt.gcChartTitle', { total: fmtMB(gc.pause_total_ms) }) }}</div>
            <VChart v-if="gcOptionComputed" :option="gcOptionComputed" :theme="chartTheme" autoresize class="rt-chart rt-chart--sm" />
          </div>
        </div>
      </section>
    </ASpin>
  </div>
</template>

<style scoped>
.rt { width: 100%; }
.rt-spin { width: 100%; display: block; }

/* ===== 页头（与总览一致） ===== */
.rt-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}
.rt-header__title { font-size: 20px; font-weight: 700; color: var(--ta-text-primary); letter-spacing: -0.01em; }
.rt-header__desc { margin-top: 2px; font-size: 13px; color: var(--ta-text-tertiary); }
.rt-header__ops { display: flex; align-items: center; gap: 10px; }
.rt-live {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--ta-text-tertiary);
  font-family: var(--ta-font-mono);
}
.rt-live::before {
  content: '';
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--ta-success);
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.18);
  animation: rt-pulse 2s infinite;
}
.rt-live.is-paused::before { background: var(--ta-text-weakest); box-shadow: none; animation: none; }
@keyframes rt-pulse { 50% { box-shadow: 0 0 0 5px rgba(16, 185, 129, 0.05); } }

/* ===== 栅格 ===== */
.rt-grid { display: grid; gap: 16px; margin-bottom: 16px; }
.rt-grid--tiles { grid-template-columns: repeat(6, minmax(0, 1fr)); }
.rt-grid--2 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.rt-grid--main { grid-template-columns: minmax(0, 1.75fr) minmax(0, 1fr); }
.rt-block { margin-bottom: 16px; }

.rt-chart { width: 100%; height: 240px; }
.rt-chart--sm { height: 110px; }

/* ===== 通用 ===== */
.rt-mono { font-family: var(--ta-font-mono); font-variant-numeric: tabular-nums; font-size: 12px; }
.rt-mono.is-slow { color: var(--ta-danger); font-weight: 600; }
.rt-count {
  padding: 0 7px;
  height: 18px;
  line-height: 18px;
  border-radius: 9px;
  background: var(--ta-bg-secondary);
  color: var(--ta-text-secondary);
  font-size: 12px;
  font-weight: 600;
  font-family: var(--ta-font-mono);
}
.rt-tag {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 7px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
}
.rt-tag.is-green { background: rgba(16, 185, 129, 0.09); color: #059669; }
.rt-tag.is-orange { background: rgba(245, 158, 11, 0.1); color: #d97706; }
.rt-tag.is-blue { background: rgba(2, 132, 199, 0.09); color: #0284c7; }
.rt-empty { padding: 24px 0; text-align: center; font-size: 13px; color: var(--ta-text-tertiary); }
.rt-sub-title { font-size: 12px; color: var(--ta-text-tertiary); margin-bottom: 8px; }
.rt-bar { height: 5px; margin-top: 5px; border-radius: 3px; overflow: hidden; background: var(--ta-bg-secondary); }
.rt-bar i { display: block; height: 100%; border-radius: 3px; background: var(--ta-primary); transition: width 0.3s ease; }

.rt-table-wrap { overflow-x: auto; }
.rt-table-wrap :deep(.arco-table-th) { background: var(--ta-bg-secondary); }

/* ===== 分布 ===== */
.rt-dist { display: flex; flex-direction: column; gap: 10px; }
.rt-dist--inline { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px 24px; }
.rt-dist__label { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 13px; }
.rt-dist__name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--ta-text-primary); }
.rt-dist__label b { font-size: 13px; color: var(--ta-text-primary); }

/* ===== KV 网格 ===== */
.rt-kv { display: grid; }
.rt-kv--6 { grid-template-columns: repeat(6, minmax(0, 1fr)); }
.rt-kv--4 { grid-template-columns: repeat(4, minmax(0, 1fr)); }
.rt-kv > div { padding: 10px 14px; border-left: 1px solid var(--ta-border-light); border-top: 1px solid var(--ta-border-light); min-width: 0; }
.rt-kv--6 > div { border-top: none; }
.rt-kv--6 > div:first-child,
.rt-kv--4 > div:nth-child(4n+1) { border-left: none; }
.rt-kv--4 > div:nth-child(-n+4) { border-top: none; }
.rt-kv span { display: block; font-size: 12px; color: var(--ta-text-tertiary); }
.rt-kv b {
  display: block;
  margin-top: 2px;
  font-size: 15px;
  font-weight: 600;
  font-family: var(--ta-font-mono);
  font-variant-numeric: tabular-nums;
  color: var(--ta-text-primary);
}
.rt-kv b small { margin-left: 3px; font-size: 11px; font-weight: 400; color: var(--ta-text-tertiary); }
.rt-kv b.is-green { color: #059669; }
.rt-kv b.is-red { color: var(--ta-danger); }
.rt-inflight { margin-top: 12px; padding-top: 12px; border-top: 1px solid var(--ta-border-light); }

/* ===== 进程运行时 ===== */
.rt-runtime {
  background: var(--ta-bg-card);
  border: 1px solid var(--ta-border-light);
  border-radius: var(--ta-radius);
  box-shadow: var(--ta-shadow-default);
}
.rt-runtime__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 48px;
  padding: 10px 16px;
  cursor: pointer;
  user-select: none;
}
.rt-runtime.is-open .rt-runtime__head { border-bottom: 1px solid var(--ta-border-light); }
.rt-runtime__head h3 { font-size: 14px; font-weight: 600; color: var(--ta-text-primary); white-space: nowrap; }
.rt-runtime__chev { color: var(--ta-text-tertiary); transition: transform var(--ta-duration-normal); flex-shrink: 0; }
.rt-runtime.is-open .rt-runtime__chev { transform: rotate(90deg); }
.rt-runtime__summary {
  min-width: 0;
  font-size: 12px;
  color: var(--ta-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.rt-runtime__toggle { margin-left: auto; font-size: 12px; color: var(--ta-primary); white-space: nowrap; }
.rt-gc { padding: 6px 16px 12px; }

/* ===== 响应式 ===== */
@media (max-width: 1400px) {
  .rt-grid--tiles { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .rt-kv--6 { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .rt-kv--6 > div:nth-child(4) { border-left: none; }
  .rt-kv--6 > div:nth-child(n+4) { border-top: 1px solid var(--ta-border-light); }
}
@media (max-width: 1100px) {
  .rt-grid--main,
  .rt-grid--2 { grid-template-columns: 1fr; }
  .rt-kv--4 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .rt-kv--4 > div:nth-child(n) { border-left: 1px solid var(--ta-border-light); border-top: 1px solid var(--ta-border-light); }
  .rt-kv--4 > div:nth-child(2n+1) { border-left: none; }
  .rt-kv--4 > div:nth-child(-n+2) { border-top: none; }
  .rt-dist--inline { grid-template-columns: 1fr; }
}
@media (max-width: 767px) {
  .rt-grid { gap: 10px; margin-bottom: 10px; }
  .rt-grid--tiles { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .rt-kv--6 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .rt-runtime__summary { display: none; }
  .rt-chart { height: 200px; }
}
</style>
