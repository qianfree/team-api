<script setup lang="ts">
/**
 * 总览（原「工作台」+「仪表盘」合并）
 *
 * 版面顺序即优先级：先看要处理的事（待办），再看业务走势（图表）。
 *  - 待办：由后端从各业务源表实时派生，前端不判定严重度、不持久化状态；没有「标记完成」，
 *    唯一出路是点进源头解决，下一轮收集自然消失。清空是常态，所以空态只占一条状态条。
 *  - 指标：统一「较昨日同期」口径（后端 /dashboard 的 yesterday 已是同期），附 7 日迷你线。
 *  - 每张图表卡片标题都写明时间窗，切换某一区块范围不会悄悄影响其它卡片。
 */
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { Message } from '@arco-design/web-vue'
import {
  IconRefresh,
  IconRight,
  IconExclamationCircle,
  IconCheck,
  IconBarChart,
  IconThunderbolt,
  IconApps,
  IconCheckCircle,
  IconUserGroup,
  IconExclamationPolygonFill,
} from '@arco-design/web-vue/es/icon'
import { use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { BarChart, LineChart, PieChart } from 'echarts/charts'
import { GridComponent, TooltipComponent, LegendComponent } from 'echarts/components'
import VChart from 'vue-echarts'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { displayCurrency, formatBilling } from '@/composables/useCurrency'
import { createPoller } from '@/composables/usePolling'
import { useChartTheme, CHART_PALETTE, TONE_COLORS } from '@/utils/chartTheme'
import StatTile from '@/components/dashboard/StatTile.vue'
import DashCard from '@/components/dashboard/DashCard.vue'

use([CanvasRenderer, BarChart, LineChart, PieChart, GridComponent, TooltipComponent, LegendComponent])

const router = useRouter()
const chartTheme = useChartTheme()

// ===== 待办常量（字面量与后端 api/admin/v1/workbench.go 约定，勿随意改动）=====
type Severity = 'p0' | 'p1' | 'p2'
type DomainKey = 'availability' | 'money' | 'customer' | 'system'

const DOMAINS: Record<DomainKey, { label: string; color: string }> = {
  availability: { label: tr('dashboard.domain.availability'), color: '#f97316' },
  money: { label: tr('dashboard.domain.money'), color: '#0d9488' },
  customer: { label: tr('dashboard.domain.customer'), color: '#0284c7' },
  system: { label: tr('dashboard.domain.system'), color: '#7c3aed' },
}

const SEVERITY: Record<Severity, { label: string; cls: string }> = {
  p0: { label: tr('dashboard.severity.p0'), cls: 'is-red' },
  p1: { label: tr('dashboard.severity.p1'), cls: 'is-orange' },
  p2: { label: tr('dashboard.severity.p2'), cls: 'is-gray' },
}

// 路径参数路由：跳转时要走 params 而非 query
const PARAM_ROUTES: Record<string, string[]> = {
  AdminChannelDetail: ['id'],
  AdminTenantDetail: ['id'],
}

// ===== 状态 =====
const loading = ref(false)
const lastRefresh = ref<Date | null>(null)
const onlyUrgent = ref(false)
const activeDomain = ref<DomainKey | 'all'>('all')

const summary = ref<any>(null) // 工作台汇总：待办 + 5 分钟错误率 + 模型可用渠道 + 熔断
const stats = ref<any>(null) // 今日 / 昨日同期 / 活跃渠道 / IP 黑名单
const sparkTrend = ref<any[]>([]) // 近 7 日，供指标卡迷你线
const trends = ref<any[]>([])
const topTenants = ref<any[]>([])
const modelDist = ref<any[]>([])
const channelHealth = ref<any[]>([])
const recentAlerts = ref<any[]>([])
const modelHourly = ref<any>(null)

const trendDays = ref(30)
const hourlyHours = ref(24)

// 后端各聚合接口自带 30s~5min 缓存，60s 静默轮询不会额外压库
const poller = createPoller(() => fetchAll(true), 60000)

// ===== 格式化 =====
const money = (v: any) => formatBilling(Number(v) || 0, 2)
const int = (v: any) => (Number(v) || 0).toLocaleString()

function compact(v: number): { value: string; unit?: string } {
  if (v >= 1e9) return { value: (v / 1e9).toFixed(2), unit: 'B' }
  if (v >= 1e6) return { value: (v / 1e6).toFixed(2), unit: 'M' }
  if (v >= 1e4) return { value: (v / 1e3).toFixed(1), unit: 'K' }
  return { value: v.toLocaleString() }
}

function growth(cur: number, prev: number): number | null {
  if (!prev) return cur > 0 ? null : 0
  return ((cur - prev) / prev) * 100
}

function timeAgo(iso: string) {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const diffMin = Math.floor((Date.now() - d.getTime()) / 60000)
  if (diffMin < 1) return tr('dashboard.time.justNow')
  if (diffMin < 60) return tr('dashboard.time.minutesAgo', { n: diffMin })
  const h = Math.floor(diffMin / 60)
  if (h < 24) return tr('dashboard.time.hoursAgo', { n: h })
  return tr('dashboard.time.daysAgo', { n: Math.floor(h / 24) })
}

const refreshText = computed(() =>
  lastRefresh.value ? lastRefresh.value.toLocaleTimeString('zh-CN', { hour12: false }) : '—',
)

// ===== 指标卡 =====
const tiles = computed(() => {
  const t = stats.value?.today || {}
  const y = stats.value?.yesterday || {}
  const sp = sparkTrend.value
  const col = (k: string) => sp.map((r: any) => Number(r[k]) || 0)

  const todayTokens = (t.input_tokens || 0) + (t.output_tokens || 0)
  const yTokens = (y.input_tokens || 0) + (y.output_tokens || 0)
  const tk = compact(todayTokens)

  const errMetric = (summary.value?.metrics || []).find((m: any) => m.key === 'error_rate_5m')
  const errRate = Number(errMetric?.value) || 0

  return [
    { key: 'revenue', label: tr('dashboard.tiles.revenue'), value: money(t.total_cost), icon: IconBarChart, tone: 'teal',
      delta: growth(t.total_cost || 0, y.total_cost || 0), spark: col('revenue') },
    { key: 'requests', label: tr('dashboard.tiles.requests'), value: int(t.requests), icon: IconThunderbolt, tone: 'blue',
      delta: growth(t.requests || 0, y.requests || 0), spark: col('requests') },
    { key: 'tokens', label: tr('dashboard.tiles.tokens'), value: tk.value, unit: tk.unit, icon: IconApps, tone: 'violet',
      delta: growth(todayTokens, yTokens), spark: col('tokens') },
    // 成功率变化用百分点（pt）而非百分比，避免 97%→98% 显示成 +1.03%
    { key: 'success', label: tr('dashboard.tiles.successRate'), value: (Number(t.success_rate) || 0).toFixed(1) + '%', icon: IconCheckCircle, tone: 'green',
      delta: y.requests ? (Number(t.success_rate) || 0) - (Number(y.success_rate) || 0) : null, deltaUnit: 'pt',
      spark: col('success_rate') },
    { key: 'tenants', label: tr('dashboard.tiles.activeTenants'), value: int(t.active_tenants), icon: IconUserGroup, tone: 'amber',
      delta: growth(t.active_tenants || 0, y.active_tenants || 0), spark: col('active_tenants') },
    // 5 分钟错误率：今日成功率会被一整天的历史稀释，正在发生的故障要看这个
    { key: 'err5m', label: tr('dashboard.tiles.err5m'), value: errRate.toFixed(1) + '%', icon: IconExclamationPolygonFill, tone: 'red',
      foot: errRate >= 5 ? tr('dashboard.tiles.errFootHigh') : tr('dashboard.tiles.errFootNormal'), alert: errRate >= 5 },
  ] as any[]
})

// ===== 待办 =====
const items = computed<any[]>(() => summary.value?.items || [])
const urgentCount = computed(() => items.value.filter(i => i.severity === 'p0').length)
const filtered = computed(() =>
  items.value.filter(i => {
    if (onlyUrgent.value && i.severity !== 'p0') return false
    if (activeDomain.value !== 'all' && i.domain !== activeDomain.value) return false
    return true
  }),
)
const domainStats = computed(() =>
  (Object.keys(DOMAINS) as DomainKey[]).map(key => {
    const list = items.value.filter(i => i.domain === key)
    return { key, ...DOMAINS[key], total: list.length, urgent: list.filter(i => i.severity === 'p0').length }
  }),
)
// 只有「真的没有待办」才显示绿条；筛选后为空仍保留列表卡，否则用户找不到取消筛选的入口
const inboxEmpty = computed(() => items.value.length === 0)

function pickDomain(key: DomainKey) {
  activeDomain.value = activeDomain.value === key ? 'all' : key
}

// 跳转时自动带上筛选条件，让管理员落地即看到问题现场
function goAction(item: any) {
  if (!item.action_route) return
  const q = item.action_query || {}
  const paramKeys = PARAM_ROUTES[item.action_route]
  if (paramKeys) {
    const params: Record<string, string> = {}
    const query: Record<string, string> = {}
    Object.entries(q).forEach(([k, v]) => {
      if (paramKeys.includes(k)) params[k] = String(v)
      else query[k] = String(v)
    })
    router.push({ name: item.action_route, params, query })
    return
  }
  router.push({ name: item.action_route, query: q })
}

// ===== 渠道状况：熔断 + 模型缺渠道 + 低健康分，异常优先 =====
const channelRows = computed(() => {
  const rows: { key: string; name: string; sub: string; tag: string; cls: string }[] = []
  for (const b of summary.value?.breakers || []) {
    rows.push({
      key: `b-${b.channel_id}-${b.model}`,
      name: b.channel_name,
      sub: `${b.model || tr('dashboard.channel.allModels')} · ${b.channel_level ? tr('dashboard.channel.channelLevel') : tr('dashboard.channel.modelLevel')}`,
      tag: b.half_open ? tr('dashboard.channel.probing') : tr('dashboard.channel.breakerOpen'),
      cls: b.half_open ? 'is-blue' : 'is-red',
    })
  }
  for (const m of summary.value?.models || []) {
    if (m.available >= m.total) continue
    rows.push({
      key: `m-${m.model}`,
      name: m.model,
      sub: tr('dashboard.channel.availableChannels', { available: m.available, total: m.total }),
      tag: m.available === 0 ? tr('dashboard.channel.noAvailable') : tr('dashboard.channel.degraded'),
      cls: m.available === 0 ? 'is-red' : 'is-orange',
    })
  }
  for (const c of channelHealth.value) {
    const score = c.health_score
    rows.push({
      key: `h-${c.channel_id}`,
      name: c.channel_name,
      sub: tr('dashboard.channel.healthSub', {
        rate: c.success_rate != null ? Number(c.success_rate).toFixed(1) + '%' : '—',
        latency: c.latency_ms != null ? c.latency_ms + 'ms' : '—',
      }),
      tag: score != null ? tr('dashboard.channel.scoreTag', { score: Number(score).toFixed(0) }) : 'N/A',
      cls: score == null ? 'is-gray' : score >= 80 ? 'is-green' : score >= 50 ? 'is-orange' : 'is-red',
    })
  }
  return rows.slice(0, 6)
})
const breakerCount = computed(() => (summary.value?.breakers || []).length)
const degradedCount = computed(() => (summary.value?.models || []).filter((m: any) => m.available < m.total).length)

// ===== 告警 / 黑名单 =====
const alertLevel: Record<string, { label: string; cls: string }> = {
  critical: { label: tr('dashboard.alertLevel.critical'), cls: 'is-red' },
  warning: { label: tr('dashboard.alertLevel.warning'), cls: 'is-orange' },
  info: { label: tr('dashboard.alertLevel.info'), cls: 'is-blue' },
}
const ipBlacklist = computed(() => stats.value?.ip_blacklist)
const ipTop = computed(() => (ipBlacklist.value?.list || []).slice(0, 6))

// ===== TOP 租户 =====
const tenantMax = computed(() => Math.max(1, ...topTenants.value.map((t: any) => Number(t.total_cost) || 0)))

// ===== 图表 option =====
const axisLabel = { fontSize: 11 }

const hourlyOption = computed(() => {
  const d = modelHourly.value
  if (!d?.hours?.length) return null
  const series = (d.series || []).map((s: any, i: number, arr: any[]) => ({
    name: s.model,
    type: 'bar',
    stack: 'total',
    data: s.data,
    barMaxWidth: 22,
    emphasis: { focus: 'series' },
    // 只给栈顶圆角，中间段方角拼接
    itemStyle: i === arr.length - 1 ? { borderRadius: [3, 3, 0, 0] } : undefined,
  }))
  return {
    color: CHART_PALETTE,
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' }, valueFormatter: (v: number) => formatBilling(v, 4) },
    legend: { type: 'scroll', bottom: 0, icon: 'roundRect', itemWidth: 10, itemHeight: 10, textStyle: { fontSize: 11 } },
    grid: { left: 52, right: 8, top: 12, bottom: 44 },
    xAxis: { type: 'category', data: d.hours.map((h: string) => h.slice(5)), axisLabel, axisTick: { show: false }, splitLine: { show: false } },
    yAxis: { type: 'value', axisLabel: { ...axisLabel, formatter: (v: number) => formatBilling(v) }, splitLine: { lineStyle: { type: 'dashed' } } },
    series,
  }
})

const trendOption = computed(() => {
  if (!trends.value.length) return null
  const revName = tr('dashboard.chart.revenueLegend', { currency: displayCurrency.value })
  const reqName = tr('dashboard.chart.requests')
  return {
    tooltip: { trigger: 'axis' },
    legend: { top: 0, right: 0, icon: 'roundRect', itemWidth: 10, itemHeight: 10, textStyle: { fontSize: 11 }, data: [revName, reqName] },
    grid: { left: 52, right: 44, top: 30, bottom: 22 },
    xAxis: { type: 'category', data: trends.value.map((r: any) => String(r.date || '').slice(5, 10)), axisLabel, axisTick: { show: false } },
    yAxis: [
      { type: 'value', axisLabel: { ...axisLabel, formatter: (v: number) => formatBilling(v) }, splitLine: { lineStyle: { type: 'dashed' } } },
      { type: 'value', axisLabel, splitLine: { show: false } },
    ],
    series: [
      { name: revName, type: 'bar', data: trends.value.map((r: any) => Number(r.revenue) || 0), barMaxWidth: 12,
        itemStyle: { color: TONE_COLORS.teal, borderRadius: [3, 3, 0, 0] } },
      { name: reqName, type: 'line', yAxisIndex: 1, data: trends.value.map((r: any) => Number(r.requests) || 0),
        smooth: true, symbol: 'none', lineStyle: { width: 2, color: TONE_COLORS.indigo }, itemStyle: { color: TONE_COLORS.indigo } },
    ],
  }
})

// 模型费用占比：TOP 7 + 其他（来源接口返回按费用降序的 TOP 20）
const modelShare = computed(() => {
  const list = modelDist.value.map((r: any) => ({ name: r.model_name || '-', value: Number(r.total_cost) || 0 })).filter(r => r.value > 0)
  if (list.length <= 8) return list
  const head = list.slice(0, 7)
  const rest = list.slice(7).reduce((a, b) => a + b.value, 0)
  return [...head, { name: tr('dashboard.chart.others'), value: rest }]
})
const modelShareTotal = computed(() => modelShare.value.reduce((a, b) => a + b.value, 0))

const shareOption = computed(() => {
  if (!modelShare.value.length) return null
  const total = modelShareTotal.value
  return {
    color: CHART_PALETTE,
    tooltip: { trigger: 'item', formatter: (x: any) => `${x.name}<br/>${formatBilling(x.value, 2)} · ${x.percent}%` },
    legend: {
      orient: 'vertical', right: 0, top: 'middle', icon: 'roundRect', itemWidth: 10, itemHeight: 10, itemGap: 9,
      textStyle: { fontSize: 11 },
      formatter: (n: string) => {
        const v = modelShare.value.find(s => s.name === n)?.value || 0
        const name = n.length > 16 ? n.slice(0, 15) + '…' : n
        return `${name}  ${total ? ((v / total) * 100).toFixed(1) : '0.0'}%`
      },
    },
    series: [{
      type: 'pie', radius: ['52%', '78%'], center: ['26%', '50%'],
      label: { show: true, position: 'center', formatter: () => `{a|${formatBilling(total, 0)}}\n{b|${tr('dashboard.chart.last30Total')}}`,
        rich: { a: { fontSize: 17, fontWeight: 700 }, b: { fontSize: 11, color: '#94a3b8', padding: [4, 0, 0, 0] } } },
      labelLine: { show: false },
      itemStyle: { borderWidth: 0 },
      emphasis: { scale: false },
      data: modelShare.value,
    }],
  }
})

// ===== 数据 =====
const ok = (r: PromiseSettledResult<any>) => (r.status === 'fulfilled' ? r.value.data?.data : undefined)

async function fetchAll(silent = false) {
  if (!silent) loading.value = true
  const results = await Promise.allSettled([
    request.get('/admin/workbench/summary'),
    request.get('/admin/dashboard'),
    request.get('/admin/dashboard/trends', { params: { days: 7 } }),
    request.get('/admin/dashboard/trends', { params: { days: trendDays.value } }),
    request.get('/admin/dashboard/top-tenants', { params: { days: 30 } }),
    request.get('/admin/dashboard/model-distribution', { params: { days: 30 } }),
    request.get('/admin/dashboard/channel-health'),
    request.get('/admin/dashboard/recent-alerts'),
    request.get('/admin/dashboard/model-hourly-cost', { params: { hours: hourlyHours.value } }),
  ])
  const [sum, st, sp, trendRes, tt, md, ch, al, mh] = results.map(ok)
  if (sum) summary.value = sum
  if (st) stats.value = st
  if (sp) sparkTrend.value = sp.list || []
  if (trendRes) trends.value = trendRes.list || []
  if (tt) topTenants.value = tt.list || []
  if (md) modelDist.value = md.list || []
  if (ch) channelHealth.value = ch.list || []
  if (al) recentAlerts.value = al.list || []
  if (mh) modelHourly.value = mh
  if (!silent && results[0].status === 'rejected' && results[1].status === 'rejected') {
    Message.error(tr('dashboard.loadFailed'))
  }
  lastRefresh.value = new Date()
  if (!silent) loading.value = false
}

async function onTrendDays(val: any) {
  trendDays.value = Number(val)
  try {
    const res = await request.get('/admin/dashboard/trends', { params: { days: trendDays.value } })
    trends.value = res.data?.data?.list || []
  } catch { /* 拦截器已提示 */ }
}

async function onHourly(val: any) {
  hourlyHours.value = Number(val)
  try {
    const res = await request.get('/admin/dashboard/model-hourly-cost', { params: { hours: hourlyHours.value } })
    modelHourly.value = res.data?.data
  } catch { /* 拦截器已提示 */ }
}

function manualRefresh() {
  fetchAll()
}

onMounted(() => {
  fetchAll()
  poller.start()
})

onBeforeUnmount(() => {
  poller.stop()
})
</script>

<template>
  <ASpin :loading="loading" class="ov-spin">
    <div class="ov">
      <!-- 页头 -->
      <div class="ov-header">
        <div>
          <h1 class="ov-header__title">{{ $t('route.dashboard') }}</h1>
          <p class="ov-header__desc">{{ $t('dashboard.header.desc') }}</p>
        </div>
        <div class="ov-header__ops">
          <span class="ov-live">{{ $t('dashboard.header.updated', { time: refreshText }) }}</span>
          <ASwitch v-model="onlyUrgent" size="small" />
          <span class="ov-header__label">{{ $t('dashboard.header.onlyUrgent') }}</span>
          <AButton size="small" @click="manualRefresh">
            <template #icon><IconRefresh /></template>
            {{ $t('dashboard.action.refresh') }}
          </AButton>
        </div>
      </div>

      <!-- 指标 -->
      <div class="ov-grid ov-grid--tiles">
        <StatTile
          v-for="t in tiles"
          :key="t.key"
          :label="t.label"
          :value="t.value"
          :unit="t.unit"
          :icon="t.icon"
          :tone="t.tone"
          :delta="t.delta"
          :delta-unit="t.deltaUnit"
          :foot="t.foot"
          :spark="t.spark"
          :alert="t.alert"
        />
      </div>

      <!-- 待办：空 = 一条状态条 -->
      <div v-if="inboxEmpty && !onlyUrgent" class="ov-inbox-ok">
        <span class="ov-inbox-ok__icon"><IconCheck :size="16" /></span>
        <div class="ov-inbox-ok__text"><b>{{ $t('dashboard.inbox.allDone') }}</b><span> · {{ $t('dashboard.inbox.allDoneHint') }}</span></div>
        <div class="ov-inbox-ok__chips">
          <span v-for="d in domainStats" :key="d.key">{{ d.label }}<i>{{ d.total }}</i></span>
        </div>
      </div>

      <template v-else>
        <div v-if="urgentCount > 0 && !onlyUrgent" class="ov-banner" @click="onlyUrgent = true">
          <IconExclamationCircle :size="16" />
          <span class="ov-banner__text"><b>{{ $t('dashboard.banner.urgentCount', { count: urgentCount }) }}</b> {{ $t('dashboard.banner.urgentDesc') }}</span>
          <span class="ov-banner__link">{{ $t('dashboard.banner.viewOnly') }} <IconRight /></span>
        </div>
        <DashCard :title="$t('dashboard.todo.title')" flush class="ov-todo-card">
          <template #badge><span class="ov-count">{{ filtered.length }}</span></template>
          <template #extra>
            <div class="ov-dchips">
              <span
                v-for="d in domainStats"
                :key="d.key"
                class="ov-dchip"
                :class="{ 'is-on': activeDomain === d.key }"
                @click="pickDomain(d.key)"
              >
                <i :style="{ background: d.color }" />{{ d.label }}
                <span class="ov-dchip__n">{{ d.total }}</span>
                <span v-if="d.urgent" class="ov-dchip__u">{{ d.urgent }}</span>
              </span>
            </div>
          </template>
          <TransitionGroup name="ov-item" tag="div" class="ov-todos">
            <div v-for="item in filtered" :key="item.key" class="ov-todo" :class="`is-${item.severity}`">
              <span class="ov-tag" :class="SEVERITY[item.severity as Severity]?.cls">{{ SEVERITY[item.severity as Severity]?.label }}</span>
              <span class="ov-todo__dom">
                <i :style="{ background: DOMAINS[item.domain as DomainKey]?.color }" />{{ DOMAINS[item.domain as DomainKey]?.label }}
              </span>
              <div class="ov-todo__main">
                <div class="ov-todo__title">{{ item.title }}</div>
                <div class="ov-todo__desc" :title="item.desc">{{ item.desc }}</div>
              </div>
              <span class="ov-todo__time">{{ item.occurred_at ? timeAgo(item.occurred_at) : '' }}</span>
              <AButton v-if="item.action_route" size="mini" type="primary" @click="goAction(item)">
                {{ item.action_text || $t('dashboard.todo.goHandle') }}
              </AButton>
              <span v-else />
            </div>
          </TransitionGroup>
          <div v-if="filtered.length === 0" class="ov-empty">{{ $t('dashboard.todo.emptyFiltered') }}</div>
        </DashCard>
      </template>

      <!-- 模型费用（小时） + TOP 10 租户 -->
      <div class="ov-grid ov-grid--main">
        <DashCard :title="$t('dashboard.chart.modelCost')" :scope="$t('dashboard.chart.modelCostScope')">
          <template #extra>
            <ARadioGroup type="button" size="small" :model-value="hourlyHours" @change="onHourly">
              <ARadio :value="12">12h</ARadio>
              <ARadio :value="24">24h</ARadio>
              <ARadio :value="72">{{ $t('dashboard.chart.day3') }}</ARadio>
            </ARadioGroup>
          </template>
          <VChart v-if="hourlyOption" :option="hourlyOption" :theme="chartTheme" autoresize class="ov-chart ov-chart--lg" />
          <AEmpty v-else class="ov-chart ov-chart--lg" :description="$t('dashboard.chart.noCostData')" />
        </DashCard>
        <DashCard :title="$t('dashboard.topTenants.title')" :scope="$t('dashboard.topTenants.scope')">
          <template #extra><ALink @click="router.push({ name: 'AdminTenants' })">{{ $t('dashboard.topTenants.all') }}</ALink></template>
          <table v-if="topTenants.length" class="ov-rank">
            <tr v-for="(t, i) in topTenants.slice(0, 10)" :key="t.tenant_id">
              <td class="ov-rank__ix" :class="{ 'is-top': i < 3 }">{{ i + 1 }}</td>
              <td class="ov-rank__nm" :title="t.tenant_name">{{ t.tenant_name }}</td>
              <td class="ov-rank__val">
                {{ money(t.total_cost) }}
                <span class="ov-share"><b :style="{ width: ((Number(t.total_cost) || 0) / tenantMax * 100) + '%' }" /></span>
              </td>
            </tr>
          </table>
          <AEmpty v-else :description="$t('dashboard.empty.noData')" />
        </DashCard>
      </div>

      <!-- 收入与请求趋势 + 模型费用占比 -->
      <div class="ov-grid ov-grid--main">
        <DashCard :title="$t('dashboard.trend.title')" :scope="$t('dashboard.trend.scope', { days: trendDays })">
          <template #extra>
            <ARadioGroup type="button" size="small" :model-value="trendDays" @change="onTrendDays">
              <ARadio :value="7">{{ $t('dashboard.trend.d7') }}</ARadio>
              <ARadio :value="30">{{ $t('dashboard.trend.d30') }}</ARadio>
              <ARadio :value="90">{{ $t('dashboard.trend.d90') }}</ARadio>
            </ARadioGroup>
          </template>
          <VChart v-if="trendOption" :option="trendOption" :theme="chartTheme" autoresize class="ov-chart" />
          <AEmpty v-else class="ov-chart" :description="$t('dashboard.empty.noData')" />
        </DashCard>
        <DashCard :title="$t('dashboard.share.title')" :scope="$t('dashboard.share.scope')">
          <VChart v-if="shareOption" :option="shareOption" :theme="chartTheme" autoresize class="ov-chart" />
          <AEmpty v-else class="ov-chart" :description="$t('dashboard.empty.noData')" />
        </DashCard>
      </div>

      <!-- 渠道状况 / 最近告警 / IP 黑名单 -->
      <div class="ov-grid ov-grid--3">
        <DashCard :title="$t('dashboard.channelCard.title')" :scope="$t('dashboard.channelCard.scope')">
          <template #extra><ALink @click="router.push({ name: 'AdminChannels' })">{{ $t('route.channels') }}</ALink></template>
          <div class="ov-mini">
            <div><b>{{ int(stats?.active_channels) }}</b><span>{{ $t('dashboard.channelCard.active') }}</span></div>
            <div><b :class="{ 'is-red': breakerCount > 0 }">{{ breakerCount }}</b><span>{{ $t('dashboard.channel.breakerOpen') }}</span></div>
            <div><b :class="{ 'is-orange': degradedCount > 0 }">{{ degradedCount }}</b><span>{{ $t('dashboard.channelCard.degradedModels') }}</span></div>
          </div>
          <div v-if="channelRows.length" class="ov-rows">
            <div v-for="r in channelRows" :key="r.key" class="ov-row">
              <div class="ov-row__main">
                <div class="ov-row__name" :title="r.name">{{ r.name }}</div>
                <div class="ov-row__sub">{{ r.sub }}</div>
              </div>
              <span class="ov-tag" :class="r.cls">{{ r.tag }}</span>
            </div>
          </div>
          <div v-else class="ov-empty">{{ $t('dashboard.channelCard.allNormal') }}</div>
        </DashCard>

        <DashCard :title="$t('dashboard.alerts.title')">
          <template #extra><ALink @click="router.push({ name: 'AdminAlertEvents' })">{{ $t('route.alertEvents') }}</ALink></template>
          <div v-if="recentAlerts.length" class="ov-rows">
            <div v-for="a in recentAlerts" :key="a.id" class="ov-row">
              <span class="ov-tag" :class="alertLevel[a.level]?.cls || 'is-gray'">{{ alertLevel[a.level]?.label || a.level }}</span>
              <span v-if="a.status === 'firing'" class="ov-tag is-red">{{ $t('dashboard.alerts.firing') }}</span>
              <span class="ov-row__msg" :title="a.trigger_message">{{ a.trigger_message }}</span>
              <span class="ov-row__time">{{ timeAgo(a.created_at) }}</span>
            </div>
          </div>
          <div v-else class="ov-empty">{{ $t('dashboard.alerts.empty') }}</div>
        </DashCard>

        <DashCard :title="$t('dashboard.ipbl.title')">
          <template #extra>
            <span class="ov-tag" :class="ipBlacklist?.enabled ? 'is-red' : 'is-gray'">{{ ipBlacklist?.enabled ? $t('dashboard.ipbl.enabled') : $t('dashboard.ipbl.disabled') }}</span>
          </template>
          <div class="ov-ipbl-total">
            <b>{{ int(ipBlacklist?.total) }}</b><span>{{ $t('dashboard.ipbl.totalBlocked') }}</span>
          </div>
          <div v-if="ipTop.length" class="ov-rows">
            <div v-for="it in ipTop" :key="it.ip" class="ov-row">
              <span class="ov-mono">{{ it.ip }}</span>
              <span class="ov-mono ov-row__right">{{ $t('dashboard.ipbl.times', { count: int(it.count) }) }}</span>
            </div>
          </div>
          <div v-else class="ov-empty">{{ $t('dashboard.ipbl.empty') }}</div>
        </DashCard>
      </div>
    </div>
  </ASpin>
</template>

<style scoped>
.ov-spin { width: 100%; }
.ov { width: 100%; }

/* ===== 页头 ===== */
.ov-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}
.ov-header__title {
  font-size: 20px;
  font-weight: 700;
  color: var(--ta-text-primary);
  letter-spacing: -0.01em;
}
.ov-header__desc {
  margin-top: 2px;
  font-size: 13px;
  color: var(--ta-text-tertiary);
}
.ov-header__ops {
  display: flex;
  align-items: center;
  gap: 8px;
}
.ov-header__label {
  font-size: 13px;
  color: var(--ta-text-secondary);
  margin-right: 4px;
}
.ov-live {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-right: 6px;
  font-size: 12px;
  color: var(--ta-text-tertiary);
  font-family: var(--ta-font-mono);
}
.ov-live::before {
  content: '';
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--ta-success);
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.18);
}

/* ===== 栅格 ===== */
.ov-grid {
  display: grid;
  gap: 16px;
  margin-bottom: 16px;
}
.ov-grid--tiles { grid-template-columns: repeat(6, minmax(0, 1fr)); }
.ov-grid--main { grid-template-columns: minmax(0, 1.75fr) minmax(0, 1fr); }
.ov-grid--3 { grid-template-columns: repeat(3, minmax(0, 1fr)); }

.ov-chart { width: 100%; height: 260px; }
.ov-chart--lg { height: 300px; }

/* ===== 通用标签 ===== */
.ov-tag {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  height: 20px;
  padding: 0 7px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
}
.ov-tag.is-red { background: rgba(239, 68, 68, 0.08); color: #dc2626; }
.ov-tag.is-orange { background: rgba(245, 158, 11, 0.1); color: #d97706; }
.ov-tag.is-green { background: rgba(16, 185, 129, 0.09); color: #059669; }
.ov-tag.is-blue { background: rgba(2, 132, 199, 0.09); color: #0284c7; }
.ov-tag.is-gray { background: var(--ta-bg-secondary); color: var(--ta-text-secondary); }
.ov-mono {
  font-family: var(--ta-font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 12px;
}
.ov-count {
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
.ov-empty {
  padding: 20px 0;
  text-align: center;
  font-size: 13px;
  color: var(--ta-text-tertiary);
}

/* ===== 待办：空态状态条 ===== */
.ov-inbox-ok {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;
  padding: 11px 16px;
  border-radius: var(--ta-radius);
  background: rgba(16, 185, 129, 0.08);
  border: 1px solid rgba(16, 185, 129, 0.22);
}
.ov-inbox-ok__icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--ta-success);
  color: #fff;
}
.ov-inbox-ok__text { font-size: 14px; color: var(--ta-text-primary); }
.ov-inbox-ok__text span { font-size: 13px; color: var(--ta-text-secondary); }
.ov-inbox-ok__chips {
  margin-left: auto;
  display: flex;
  gap: 16px;
  font-size: 12px;
  color: var(--ta-text-secondary);
}
.ov-inbox-ok__chips i {
  margin-left: 4px;
  font-style: normal;
  font-weight: 600;
  font-family: var(--ta-font-mono);
  color: var(--ta-text-primary);
}

/* ===== 待办：紧急横幅 ===== */
.ov-banner {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
  padding: 10px 16px;
  border-radius: 8px;
  background: rgba(239, 68, 68, 0.07);
  border: 1px solid rgba(239, 68, 68, 0.25);
  color: var(--ta-danger);
  font-size: 13px;
  cursor: pointer;
  transition: background var(--ta-duration-normal);
}
.ov-banner:hover { background: rgba(239, 68, 68, 0.11); }
.ov-banner__text { flex: 1; color: var(--ta-text-primary); }
.ov-banner__text b { color: var(--ta-danger); }
.ov-banner__link { font-weight: 500; white-space: nowrap; }

/* ===== 待办：列表 ===== */
.ov-todo-card { margin-bottom: 16px; }
.ov-dchips { display: flex; flex-wrap: wrap; gap: 6px; }
.ov-dchip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 10px;
  border: 1px solid var(--ta-border);
  border-radius: 13px;
  background: var(--ta-bg-card);
  font-size: 12px;
  color: var(--ta-text-secondary);
  cursor: pointer;
  user-select: none;
  transition: border-color var(--ta-duration-fast);
}
.ov-dchip:hover { border-color: var(--ta-primary); }
.ov-dchip.is-on {
  border-color: var(--ta-primary);
  background: var(--ta-primary-light);
  color: var(--ta-primary);
  font-weight: 600;
}
.ov-dchip i { width: 6px; height: 6px; border-radius: 50%; }
.ov-dchip__n { font-family: var(--ta-font-mono); font-weight: 600; color: var(--ta-text-primary); }
.ov-dchip__u {
  padding: 0 5px;
  border-radius: 8px;
  background: var(--ta-danger);
  color: #fff;
  font-size: 10px;
  line-height: 15px;
  font-family: var(--ta-font-mono);
}
.ov-todos {
  position: relative;
  max-height: 380px;
  overflow-y: auto;
}
.ov-todo {
  display: grid;
  grid-template-columns: 44px 96px minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 12px;
  padding: 11px 16px;
  border-bottom: 1px solid var(--ta-border-light);
  border-left: 3px solid transparent;
  background: var(--ta-bg-card);
}
.ov-todo:last-child { border-bottom: none; }
.ov-todo:hover { background: var(--ta-bg-secondary); }
.ov-todo.is-p0 { border-left-color: var(--ta-danger); background: rgba(239, 68, 68, 0.035); }
.ov-todo.is-p1 { border-left-color: var(--ta-warning); }
.ov-todo.is-p2 { border-left-color: var(--ta-text-weakest); }
.ov-todo__dom {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--ta-text-secondary);
  white-space: nowrap;
}
.ov-todo__dom i { width: 6px; height: 6px; border-radius: 50%; }
.ov-todo__main { min-width: 0; }
.ov-todo__title {
  font-size: 13px;
  font-weight: 600;
  color: var(--ta-text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ov-todo__desc {
  margin-top: 2px;
  font-size: 12px;
  color: var(--ta-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ov-todo__time { font-size: 12px; color: var(--ta-text-tertiary); white-space: nowrap; }

.ov-item-leave-active { transition: all 0.3s ease; position: absolute; width: 100%; }
.ov-item-leave-to { opacity: 0; transform: translateX(24px); }
.ov-item-move { transition: transform 0.3s ease; }

/* ===== TOP 租户 ===== */
.ov-rank { width: 100%; border-collapse: collapse; font-size: 13px; table-layout: fixed; }
.ov-rank td { padding: 7px 0; border-top: 1px solid var(--ta-border-light); white-space: nowrap; }
.ov-rank tr:first-child td { border-top: none; padding-top: 0; }
.ov-rank__ix {
  width: 30px;
  font-family: var(--ta-font-mono);
  font-size: 12px;
  color: var(--ta-text-tertiary);
}
.ov-rank__ix.is-top { color: var(--ta-primary); font-weight: 700; }
.ov-rank__nm { overflow: hidden; text-overflow: ellipsis; padding-right: 10px; color: var(--ta-text-primary); }
.ov-rank__val {
  width: 150px;
  text-align: right;
  font-family: var(--ta-font-mono);
  font-variant-numeric: tabular-nums;
}
.ov-share {
  display: inline-block;
  width: 46px;
  height: 4px;
  margin-left: 8px;
  vertical-align: middle;
  border-radius: 2px;
  overflow: hidden;
  background: var(--ta-bg-secondary);
}
.ov-share b { display: block; height: 100%; border-radius: 2px; background: var(--ta-primary); }

/* ===== 底部列表 ===== */
.ov-mini {
  display: flex;
  margin-bottom: 12px;
  border: 1px solid var(--ta-border-light);
  border-radius: 8px;
  overflow: hidden;
}
.ov-mini > div { flex: 1; padding: 8px 10px; border-left: 1px solid var(--ta-border-light); }
.ov-mini > div:first-child { border-left: none; }
.ov-mini b {
  display: block;
  font-size: 17px;
  font-family: var(--ta-font-mono);
  font-variant-numeric: tabular-nums;
  color: var(--ta-text-primary);
}
.ov-mini b.is-red { color: var(--ta-danger); }
.ov-mini b.is-orange { color: #d97706; }
.ov-mini span { font-size: 11px; color: var(--ta-text-tertiary); }
.ov-rows { display: flex; flex-direction: column; }
.ov-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 8px 0;
  border-top: 1px solid var(--ta-border-light);
  font-size: 13px;
}
.ov-row:first-child { border-top: none; padding-top: 0; }
.ov-row__main { flex: 1; min-width: 0; }
.ov-row__name {
  font-weight: 500;
  color: var(--ta-text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ov-row__sub,
.ov-row__time {
  font-size: 12px;
  color: var(--ta-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ov-row__time { flex-shrink: 0; }
.ov-row__msg {
  flex: 1;
  min-width: 0;
  color: var(--ta-text-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ov-row__right { margin-left: auto; color: var(--ta-text-secondary); }
.ov-ipbl-total { display: flex; align-items: baseline; gap: 6px; margin-bottom: 10px; }
.ov-ipbl-total b {
  font-size: 22px;
  font-family: var(--ta-font-mono);
  font-variant-numeric: tabular-nums;
  color: var(--ta-text-primary);
}
.ov-ipbl-total span { font-size: 12px; color: var(--ta-text-tertiary); }

/* ===== 响应式 ===== */
@media (max-width: 1400px) {
  .ov-grid--tiles { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@media (max-width: 1100px) {
  .ov-grid--main,
  .ov-grid--3 { grid-template-columns: 1fr; }
}
@media (max-width: 767px) {
  .ov-grid { gap: 10px; margin-bottom: 10px; }
  .ov-grid--tiles { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .ov-header { align-items: flex-start; flex-direction: column; }
  .ov-live { display: none; }
  .ov-inbox-ok__chips { display: none; }
  .ov-todo { grid-template-columns: 40px minmax(0, 1fr) auto; }
  .ov-todo__dom,
  .ov-todo__time { display: none; }
  .ov-chart { height: 220px; }
  .ov-chart--lg { height: 260px; }
}
</style>
