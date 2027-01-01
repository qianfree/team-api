<script setup lang="ts">
import { ref, computed, onMounted, h } from 'vue'
import { Tag, Message, Table, Spin, Empty } from '@arco-design/web-vue'
import { IconInfoCircle, IconSearch } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import TableEmpty from '@/components/TableEmpty.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { displayCurrency, formatBilling } from '@/composables/useCurrency'

const loading = ref(false)
const data = ref<any[]>([])
// 默认只查当天（配合后端 Redis 当日实时热桶，打开即可看到最新的模型性能）
const dateRange = ref<[string, string] | null>(defaultRange(0))
// 指标说明弹窗
const showMetricsGuide = ref(false)

// 渠道/模型可选筛选：选定渠道后按渠道查看其下各模型性能；清空下拉 = 全部
const filterChannelId = ref<number | undefined>(undefined)
const filterModelName = ref<string | undefined>(undefined)
const channelOptions = ref<{ label: string; value: number }[]>([])
const modelOptions = ref<{ label: string; value: string }[]>([])

// 行展开状态：记录正在加载和已加载的模型名
const expandedRows = ref<Set<string>>(new Set())
const expandLoading = ref<Set<string>>(new Set())
const channelData = ref<Map<string, any[]>>(new Map())
// 渠道下拉数据：专用不分页接口 /admin/channels/options，返回全部渠道（含已停用）。
// 不用 /admin/channels——那是渠道管理列表（分页 + 健康度联表 + 运行态 + 上限 100 条）。
async function fetchChannelOptions() {
  try {
    const res: any = await request.get('/admin/channels/options')
    channelOptions.value = (res.data?.data?.list || []).map((c: any) => ({
      label: c.name ? `${c.name} (#${c.id})` : `#${c.id}`,
      value: c.id,
    }))
  } catch {
    channelOptions.value = []
  }
}

// 模型下拉数据：专用不分页接口 /admin/models/options（model_id 与统计口径 model_name 同名）
async function fetchModelOptions() {
  try {
    const res: any = await request.get('/admin/models/options')
    modelOptions.value = (res.data?.data?.list || res.data?.list || []).map((m: any) => ({
      label: m.model_name ? `${m.model_name} (${m.model_id})` : m.model_id,
      value: m.model_id,
    }))
  } catch {
    modelOptions.value = []
  }
}

// 行展开：加载指定模型的各渠道性能
async function handleExpand(record: any) {
  const modelName = record.model_name

  // 切换展开状态
  if (expandedRows.value.has(modelName)) {
    expandedRows.value.delete(modelName)
    return
  }

  expandedRows.value.add(modelName)

  // 如果已有缓存数据，直接使用
  if (channelData.value.has(modelName)) {
    return
  }

  // 否则加载数据
  expandLoading.value.add(modelName)
  try {
    const params: Record<string, any> = { model_name: modelName }
    if (dateRange.value && dateRange.value.length === 2) {
      params.start_date = dateRange.value[0]
      params.end_date = dateRange.value[1]
    }
    const res = await request.get('/admin/monitor/model-channels', { params })
    const list = res.data?.data?.list || res.data?.list || []
    channelData.value.set(modelName, list)
  } catch (err: any) {
    Message.error(err.message || tr('monitor.perf.loadChannelsFailed'))
    expandedRows.value.delete(modelName)
  } finally {
    expandLoading.value.delete(modelName)
  }
}

function handleTableExpand(_rowKey: string | number, record: any) {
  handleExpand(record)
}

// 渠道矩阵小表列定义
const channelColumns: TableColumnData[] = [
  { title: tr('monitor.col.channel'), dataIndex: 'channel_name', width: 200 },
  {
    title: tr('monitor.col.requests'),
    dataIndex: 'request_count',
    width: 110,
    align: 'right',
    render: ({ record }: any) => fmtNum(record.request_count).toLocaleString(),
  },
  {
    title: tr('monitor.col.successRate'),
    dataIndex: 'success_rate',
    width: 110,
    align: 'right',
    render: ({ record }: any) => {
      const rate = fmtNum(record.success_rate)
      const grade = rateGrade(rate)
      return h(Tag, { color: gradeColor[grade] || 'blue', size: 'small' }, () => `${rate.toFixed(2)}%`)
    },
  },
  {
    title: tr('monitor.perf.colAvgLatency'),
    dataIndex: 'avg_latency_ms',
    width: 110,
    align: 'right',
    render: ({ record }: any) => `${fmtNum(record.avg_latency_ms).toFixed(0)} ms`,
  },
  {
    title: tr('monitor.perf.colFirstToken'),
    dataIndex: 'avg_first_token_ms',
    width: 130,
    align: 'right',
    render: ({ record }: any) => `${fmtNum(record.avg_first_token_ms).toFixed(0)} ms`,
  },
  {
    title: tr('monitor.perf.colTps'),
    dataIndex: 'tps',
    width: 110,
    align: 'right',
    render: ({ record }: any) => `${fmtNum(record.tps).toFixed(1)} t/s`,
  },
  {
    title: tr('monitor.perf.colCacheHit'),
    dataIndex: 'cache_read_tokens',
    width: 170,
    align: 'right',
    render: ({ record }: any) => {
      if (fmtNum(record.cache_read_tokens) === 0 && fmtNum(record.cache_creation_tokens) === 0) return '—'
      return `${fmtNum(record.cache_read_tokens).toLocaleString()} (${fmtNum(record.cache_hit_rate).toFixed(1)}%)`
    },
  },
  {
    title: tr('monitor.perf.colCacheHitReq'),
    dataIndex: 'cache_hit_request_rate',
    width: 140,
    align: 'right',
    render: ({ record }: any) => {
      if (fmtNum(record.cache_read_tokens) === 0 && fmtNum(record.cache_creation_tokens) === 0) return '—'
      return `${fmtNum(record.cache_hit_request_rate).toFixed(1)}%`
    },
  },
]


// 页头描述：追加当前筛选提示，避免「跨渠道」文案与实际筛选状态不符
const pageDescription = computed(() => {
  const base = tr('monitor.perf.descBase')
  const parts: string[] = []
  if (filterChannelId.value) {
    const ch = channelOptions.value.find((c) => c.value === filterChannelId.value)
    parts.push(tr('monitor.perf.filterChannel', { name: ch ? ch.label : `#${filterChannelId.value}` }))
  }
  if (filterModelName.value) parts.push(tr('monitor.perf.filterModel', { name: filterModelName.value }))
  return parts.length ? tr('monitor.perf.descWithFilter', { base, parts: parts.join(tr('monitor.perf.filterJoin')) }) : base
})

function toDateStr(d: Date): string {
  const m = `${d.getMonth() + 1}`.padStart(2, '0')
  const day = `${d.getDate()}`.padStart(2, '0')
  return `${d.getFullYear()}-${m}-${day}`
}

function defaultRange(days: number): [string, string] {
  const end = new Date()
  const start = new Date()
  start.setDate(start.getDate() - days)
  return [toDateStr(start), toDateStr(end)]
}

// 快捷时间范围：start/end 为相对今天的偏移天数（0=今天，-1=昨天...）
const QUICK_RANGES = [
  { label: tr('layout.range.today'), start: 0, end: 0 },
  { label: tr('layout.range.yesterday'), start: -1, end: -1 },
  { label: tr('monitor.perf.range3d'), start: -2, end: 0 },
  { label: tr('monitor.perf.rangeWeek'), start: -6, end: 0 },
  { label: tr('monitor.perf.rangeMonth'), start: -29, end: 0 },
]

function dateOffsetStr(offset: number): string {
  const d = new Date()
  d.setDate(d.getDate() + offset)
  return toDateStr(d)
}

function applyQuickRange(q: { start: number; end: number }) {
  dateRange.value = [dateOffsetStr(q.start), dateOffsetStr(q.end)]
  fetchData()
}

// 当前选择的日期范围与某快捷范围一致时将其按钮高亮（primary）
function isActive(q: { start: number; end: number }): boolean {
  return (
    !!dateRange.value &&
    dateRange.value[0] === dateOffsetStr(q.start) &&
    dateRange.value[1] === dateOffsetStr(q.end)
  )
}

function fmtNum(v: any): number {
  return typeof v === 'number' ? v : 0
}

// 成功率分级标签：excellent≥99 / good≥95 / warning≥90 / critical<90
const gradeColor: Record<string, string> = {
  excellent: 'green',
  good: 'arcoblue',
  warning: 'orange',
  critical: 'red',
}

// 列定义为 computed：总成本列头币种跟随本位币（配置异步加载后自动更新）
const columns = computed<TableColumnData[]>(() => [
  { title: tr('monitor.col.model'), dataIndex: 'model_name', ellipsis: true, tooltip: true, width: 220, sortable: { sortDirections: ['ascend', 'descend'] } },
  {
    title: tr('monitor.col.requests'),
    dataIndex: 'request_count',
    width: 110,
    align: 'right',
    sortable: { sortDirections: ['ascend', 'descend'] },
    render: ({ record }: any) => fmtNum(record.request_count).toLocaleString(),
  },
  {
    title: tr('monitor.col.successRate'),
    dataIndex: 'success_rate',
    width: 120,
    align: 'right',
    sortable: { sortDirections: ['ascend', 'descend'] },
    render: ({ record }: any) =>
      h(Tag, { color: gradeColor[record.grade] || 'blue', size: 'small' }, () => `${fmtNum(record.success_rate).toFixed(2)}%`),
  },
  {
    title: tr('monitor.perf.colAvgLatency'),
    dataIndex: 'avg_latency_ms',
    width: 120,
    align: 'right',
    sortable: { sortDirections: ['ascend', 'descend'] },
    render: ({ record }: any) => `${fmtNum(record.avg_latency_ms).toFixed(0)} ms`,
  },
  {
    title: tr('monitor.perf.colFirstToken'),
    dataIndex: 'avg_first_token_ms',
    width: 130,
    align: 'right',
    sortable: { sortDirections: ['ascend', 'descend'] },
    render: ({ record }: any) => `${fmtNum(record.avg_first_token_ms).toFixed(0)} ms`,
  },
  {
    title: tr('monitor.perf.colTps'),
    dataIndex: 'tps',
    width: 110,
    align: 'right',
    sortable: { sortDirections: ['ascend', 'descend'] },
    render: ({ record }: any) => `${fmtNum(record.tps).toFixed(1)} t/s`,
  },
  {
    title: tr('monitor.perf.colCacheHit'),
    dataIndex: 'cache_read_tokens',
    width: 170,
    align: 'right',
    sortable: { sortDirections: ['ascend', 'descend'] },
    render: ({ record }: any) => {
      // 无缓存活动（读/写均为 0）显示 —，embedding/图像类模型不参与缓存统计
      if (fmtNum(record.cache_read_tokens) === 0 && fmtNum(record.cache_creation_tokens) === 0) return '—'
      return `${fmtNum(record.cache_read_tokens).toLocaleString()} (${fmtNum(record.cache_hit_rate).toFixed(1)}%)`
    },
  },
  {
    title: tr('monitor.perf.colCacheHitReq'),
    dataIndex: 'cache_hit_request_rate',
    width: 140,
    align: 'right',
    sortable: { sortDirections: ['ascend', 'descend'] },
    render: ({ record }: any) => {
      if (fmtNum(record.cache_read_tokens) === 0 && fmtNum(record.cache_creation_tokens) === 0) return '—'
      return `${fmtNum(record.cache_hit_request_rate).toFixed(1)}%`
    },
  },
  {
    title: tr('monitor.perf.colTotalTokens'),
    dataIndex: 'total_tokens',
    width: 130,
    align: 'right',
    sortable: { sortDirections: ['ascend', 'descend'] },
    render: ({ record }: any) => fmtNum(record.total_tokens).toLocaleString(),
  },
  {
    title: tr('monitor.perf.colTotalCost', { currency: displayCurrency.value }),
    dataIndex: 'total_cost',
    width: 140,
    align: 'right',
    sortable: { sortDirections: ['ascend', 'descend'] },
    render: ({ record }: any) => formatBilling(fmtNum(record.total_cost), 6),
  },
])

// 成功率分级（与后端 gradeSuccessRate 同阈值）：excellent≥99 / good≥95 / warning≥90 / critical<90
function rateGrade(rate: number): string {
  if (rate >= 99) return 'excellent'
  if (rate >= 95) return 'good'
  if (rate >= 90) return 'warning'
  return 'critical'
}

// 概览卡颜色：按成功率分级映射（红色仅用于 critical）
const gradeCardClass: Record<string, string> = {
  excellent: 'metric-card--green',
  good: 'metric-card--green',
  warning: 'metric-card--orange',
  critical: 'metric-card--red',
}

// 顶部概览统计：从当前列表聚合（无额外请求）
const stats = computed(() => {
  let totalRequests = 0
  let totalSuccess = 0
  let totalCost = 0
  let totalCacheHitReq = 0
  let totalCacheTokens = 0
  for (const item of data.value) {
    totalRequests += fmtNum(item.request_count)
    totalSuccess += fmtNum(item.success_count)
    totalCost += fmtNum(item.total_cost)
    totalCacheHitReq += fmtNum(item.cache_hit_request_count)
    totalCacheTokens += fmtNum(item.cache_read_tokens) + fmtNum(item.cache_creation_tokens)
  }
  return {
    modelCount: data.value.length,
    totalRequests,
    overallRate: totalRequests > 0 ? (totalSuccess / totalRequests) * 100 : 0,
    totalCost,
    // 全局请求缓存命中率（无任何缓存活动时为 null，页面显示 —）
    cacheHitReqRate: totalCacheTokens > 0 && totalRequests > 0 ? (totalCacheHitReq / totalRequests) * 100 : null,
  }
})

// 安全的展开键数组（防止 undefined/null 导致迭代错误）
const expandedRowKeysArray = computed(() => {
  return expandedRows.value ? Array.from(expandedRows.value) : []
})

async function fetchData() {
  loading.value = true
  try {
    const params: Record<string, any> = {}
    if (dateRange.value && dateRange.value.length === 2) {
      params.start_date = dateRange.value[0]
      params.end_date = dateRange.value[1]
    }
    // 可选筛选：清空下拉（undefined）即不传参 = 全部
    if (filterChannelId.value) params.channel_id = filterChannelId.value
    if (filterModelName.value) params.model_name = filterModelName.value
    const res = await request.get('/admin/monitor/model-performance', { params })
    data.value = res.data?.data?.list || res.data?.list || []
    // 清空展开状态和缓存（日期范围/筛选条件变化后，旧的渠道数据已失效）
    expandedRows.value.clear()
    channelData.value.clear()
  } catch {
    // 错误由 Axios 拦截器统一提示
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  fetchData()
  // 下拉数据与列表并行加载，失败仅选项为空，不影响主列表
  fetchChannelOptions()
  fetchModelOptions()
})

// 渲染行展开内容：渠道性能对比小表
function renderChannelMatrix(record: any) {
  const modelName = record.model_name
  const channels = channelData.value.get(modelName) || []
  const isLoading = expandLoading.value.has(modelName)

  if (isLoading) {
    return h(
      'div',
      { class: 'channel-matrix-loading' },
      h(Spin, { tip: tr('monitor.perf.loadingChannels') })
    )
  }

  if (channels.length === 0) {
    return h(
      'div',
      { class: 'channel-matrix-empty' },
      h(Empty, { description: tr('monitor.perf.noChannelData') })
    )
  }

  return h(
    'div',
    { class: 'channel-matrix' },
    h(Table, {
      columns: channelColumns,
      data: channels,
      pagination: false,
      bordered: { cell: true },
      size: 'small',
      stripe: true,
    })
  )
}
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.modelPerformance')" :description="pageDescription" />

    <!-- 筛选条件卡片 -->
    <a-card class="filter-card" :bordered="false">
      <div class="filter-container">
        <!-- 第一行：渠道/模型筛选 -->
        <div class="filter-row">
          <div class="filter-item">
            <span class="filter-label">{{ $t('monitor.perf.labelChannel') }}</span>
            <a-select
              v-model="filterChannelId"
              :options="channelOptions"
              :placeholder="$t('monitor.perf.allChannels')"
              allow-clear
              allow-search
              style="width: 220px"
              @change="fetchData"
            />
          </div>
          <div class="filter-item">
            <span class="filter-label">{{ $t('monitor.perf.labelModel') }}</span>
            <a-select
              v-model="filterModelName"
              :options="modelOptions"
              :placeholder="$t('monitor.perf.allModels')"
              allow-clear
              allow-search
              style="width: 280px"
              @change="fetchData"
            />
          </div>
        </div>

        <!-- 第二行：时间范围 -->
        <div class="filter-row">
          <div class="filter-item filter-item--full">
            <span class="filter-label">{{ $t('monitor.perf.labelTimeRange') }}</span>
            <div class="time-range-container">
              <!-- 快捷时间范围按钮组 -->
              <a-space :size="8">
                <a-button
                  size="small"
                  v-for="q in QUICK_RANGES"
                  :key="q.label"
                  :type="isActive(q) ? 'primary' : undefined"
                  @click="applyQuickRange(q)"
                >
                  {{ q.label }}
                </a-button>
              </a-space>
              <!-- 自定义时间范围 -->
              <ResponsiveRangePicker v-model="dateRange" value-format="YYYY-MM-DD" style="width: 260px" @change="fetchData" />
              <a-button class="time-range-query" type="primary" :loading="loading" @click="fetchData"><template #icon><IconSearch /></template>{{ $t('layout.filter.search') }}</a-button>
            </div>
          </div>
        </div>
      </div>
    </a-card>

    <!-- 指标说明入口（点击弹窗） -->
    <div class="metrics-hint" @click="showMetricsGuide = true">
      <IconInfoCircle /> {{ $t('monitor.perf.metricsHint') }}
    </div>

    <!-- 指标说明弹窗 -->
    <a-modal v-model:visible="showMetricsGuide" :title="$t('monitor.perf.guideTitle')" :width="720" :footer="false">
      <div class="metrics-guide">
        <p class="guide-intro">
          {{ $t('monitor.perf.guideIntroA') }}<code>bil_usage_logs</code>{{ $t('monitor.perf.guideIntroB') }}
        </p>

        <div class="guide-group">{{ $t('monitor.perf.groupBasic') }}</div>
        <div class="metric-item">
          <div class="metric-name">{{ $t('monitor.col.requests') }}</div>
          <div class="metric-body">
            <p>{{ $t('monitor.perf.mRequestsDesc') }}</p>
            <p><code>{{ $t('monitor.perf.fRequests') }}</code></p>
          </div>
        </div>
        <div class="metric-item">
          <div class="metric-name">{{ $t('monitor.col.successRate') }}</div>
          <div class="metric-body">
            <p>{{ $t('monitor.perf.mSuccessRateDesc') }}</p>
            <p><code>{{ $t('monitor.perf.fSuccessRate') }}</code></p>
          </div>
        </div>
        <div class="metric-item">
          <div class="metric-name">{{ $t('monitor.perf.colTotalTokens') }}</div>
          <div class="metric-body">
            <p>{{ $t('monitor.perf.mTotalTokensDesc') }}</p>
            <p><code>{{ $t('monitor.perf.fTotalTokens') }}</code></p>
          </div>
        </div>
        <div class="metric-item">
          <div class="metric-name">{{ $t('monitor.perf.mTotalCost') }}</div>
          <div class="metric-body">
            <p>{{ $t('monitor.perf.mTotalCostDesc', { currency: displayCurrency }) }}</p>
            <p><code>{{ $t('monitor.perf.fTotalCost') }}</code></p>
          </div>
        </div>

        <div class="guide-group">{{ $t('monitor.perf.groupLatency') }}</div>
        <div class="metric-item">
          <div class="metric-name">{{ $t('monitor.perf.colAvgLatency') }}</div>
          <div class="metric-body">
            <p>{{ $t('monitor.perf.mAvgLatencyDesc') }}</p>
            <p><code>{{ $t('monitor.perf.fAvgLatency') }}</code></p>
          </div>
        </div>
        <div class="metric-item">
          <div class="metric-name">{{ $t('monitor.perf.colFirstToken') }}</div>
          <div class="metric-body">
            <p>{{ $t('monitor.perf.mFirstTokenDesc') }}</p>
            <p><code>{{ $t('monitor.perf.fFirstToken') }}</code></p>
          </div>
        </div>
        <div class="metric-item">
          <div class="metric-name">{{ $t('monitor.perf.colTps') }}</div>
          <div class="metric-body">
            <p>{{ $t('monitor.perf.mTpsDesc') }}</p>
            <p><code>{{ $t('monitor.perf.fTps') }}</code></p>
          </div>
        </div>

        <div class="guide-group">{{ $t('monitor.perf.groupCache') }}</div>
        <div class="metric-item">
          <div class="metric-name">{{ $t('monitor.perf.colCacheHit') }}</div>
          <div class="metric-body">
            <p>{{ $t('monitor.perf.mCacheHitDesc') }}</p>
            <p><code>{{ $t('monitor.perf.fCacheHit') }}</code></p>
          </div>
        </div>
        <div class="metric-item">
          <div class="metric-name">{{ $t('monitor.perf.mCacheRateName') }}<br />{{ $t('monitor.perf.mCacheRateToken') }}</div>
          <div class="metric-body">
            <p>{{ $t('monitor.perf.mCacheRateDesc') }}</p>
            <p><code>{{ $t('monitor.perf.fCacheRate') }}</code></p>
          </div>
        </div>
        <div class="metric-item">
          <div class="metric-name">{{ $t('monitor.perf.colCacheHitReq') }}</div>
          <div class="metric-body">
            <p>{{ $t('monitor.perf.mCacheReqDesc') }}</p>
            <p><code>{{ $t('monitor.perf.fCacheReq') }}</code></p>
          </div>
        </div>
      </div>
    </a-modal>

    <div class="stats-row">
      <div class="metric-card metric-card--blue">
        <div class="metric-card__label">{{ $t('monitor.perf.statModels') }}</div>
        <div class="metric-card__value">{{ stats.modelCount }}</div>
      </div>
      <div class="metric-card metric-card--purple">
        <div class="metric-card__label">{{ $t('monitor.perf.statRequests') }}</div>
        <div class="metric-card__value">{{ stats.totalRequests.toLocaleString() }}</div>
      </div>
      <div class="metric-card" :class="stats.totalRequests > 0 ? gradeCardClass[rateGrade(stats.overallRate)] : ''">
        <div class="metric-card__label">{{ $t('monitor.perf.statSuccessRate') }}</div>
        <div class="metric-card__value">{{ stats.overallRate.toFixed(2) }}%</div>
      </div>
      <div class="metric-card metric-card--orange">
        <div class="metric-card__label">{{ $t('monitor.perf.statCost', { currency: displayCurrency }) }}</div>
        <div class="metric-card__value">{{ formatBilling(stats.totalCost, 6) }}</div>
      </div>
      <div class="metric-card metric-card--green">
        <div class="metric-card__label">{{ $t('monitor.perf.colCacheHitReq') }}</div>
        <div class="metric-card__value">{{ stats.cacheHitReqRate === null ? '—' : `${stats.cacheHitReqRate.toFixed(2)}%` }}</div>
      </div>
    </div>

    <a-card :bordered="false">
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        row-key="model_name"
        :scroll="{ x: 1510 }"
        size="large"
        stripe
        :border="{ wrapper: true, headerCell: true }"
        card-title-key="model_name"
        card-subtitle-key="request_count"
        card-badge-key="success_rate"
        :card-fields="['avg_latency_ms', 'avg_first_token_ms', 'tps', 'total_tokens', 'total_cost']"
        :expandable="{
          title: tr('monitor.col.channel'),
          width: 60,
          expandedRowRender: (record: any) => renderChannelMatrix(record),
          expandedRowKeys: expandedRowKeysArray,
        }"
        @expand="handleTableExpand"
      >
        <template #empty>
          <TableEmpty :description="$t('monitor.perf.empty')" />
        </template>
      </ResponsiveTable>
      <div class="table-footer">
        <TableStats :total="data.length" />
      </div>
    </a-card>
  </div>
</template>

<style scoped>
/* 指标说明入口（复用渠道页 scheduling-hint 风格） */
.metrics-hint {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-bottom: 16px;
  font-size: 13px;
  color: var(--color-text-3);
  cursor: pointer;
  transition: color 0.2s;
  user-select: none;
}
.metrics-hint:hover {
  color: rgb(var(--arcoblue-6));
}

/* 指标说明弹窗 */
.metrics-guide {
  color: var(--color-text-1);
  font-size: 14px;
  line-height: 1.7;
}
.guide-intro {
  margin: 0 0 14px;
  color: var(--color-text-2);
}
.guide-group {
  margin: 18px 0 10px;
  padding-bottom: 6px;
  font-weight: 600;
  border-bottom: 1px solid var(--color-border);
}
.metric-item {
  display: grid;
  grid-template-columns: 110px 1fr;
  gap: 4px 14px;
  padding: 6px 0;
}
.metric-name {
  font-weight: 600;
  color: var(--color-text-2);
}
.metric-body p {
  margin: 0;
  color: var(--color-text-2);
}
.metric-body p + p {
  margin-top: 2px;
}
.metrics-guide code {
  padding: 1px 4px;
  border-radius: 3px;
  color: rgb(var(--arcoblue-6));
  background: var(--color-primary-light-1);
  word-break: break-all;
}
@media (max-width: 600px) {
  .metric-item {
    grid-template-columns: 1fr;
  }
}

/* 顶部概览卡片：与实时监控页 metric-card 风格保持一致（左色条 + 渐变底） */
.stats-row {
  display: grid;
  grid-template-columns: repeat(5, 1fr);
  gap: 16px;
  margin-bottom: 20px;
}
.metric-card {
  background: var(--color-bg-2);
  border: 1px solid var(--color-border);
  border-radius: var(--border-radius-medium);
  padding: 18px 20px;
  border-left: 4px solid transparent;
}
.metric-card--blue {
  border-left-color: #165dff;
  background: linear-gradient(135deg, rgba(22, 93, 255, 0.05), var(--color-bg-2) 70%);
}
.metric-card--purple {
  border-left-color: #722ed1;
  background: linear-gradient(135deg, rgba(114, 46, 209, 0.05), var(--color-bg-2) 70%);
}
.metric-card--green {
  border-left-color: #00b42a;
  background: linear-gradient(135deg, rgba(0, 180, 42, 0.05), var(--color-bg-2) 70%);
}
.metric-card--orange {
  border-left-color: #ff7d00;
  background: linear-gradient(135deg, rgba(255, 125, 0, 0.05), var(--color-bg-2) 70%);
}
.metric-card--red {
  border-left-color: #f53f3f;
  background: linear-gradient(135deg, rgba(245, 63, 63, 0.05), var(--color-bg-2) 70%);
}
.metric-card__label {
  font-size: 13px;
  color: var(--color-text-3);
  margin-bottom: 8px;
}
.metric-card__value {
  font-size: 26px;
  font-weight: 600;
  color: var(--color-text-1);
  font-variant-numeric: tabular-nums;
}
@media (max-width: 768px) {
  .stats-row {
    grid-template-columns: repeat(2, 1fr);
  }
}

/* 渠道矩阵展开区域样式 */
.channel-matrix {
  padding: 16px 24px;
  background: var(--color-fill-1);
}
.channel-matrix-loading,
.channel-matrix-empty {
  padding: 32px;
  text-align: center;
}

/* 筛选条件卡片 */
.filter-card {
  margin-bottom: 16px;
}

.filter-container {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.filter-row {
  display: flex;
  align-items: center;
  gap: 24px;
  flex-wrap: wrap;
}

.filter-item {
  display: flex;
  align-items: center;
  gap: 12px;
}

.filter-item--full {
  flex: 1;
  min-width: 100%;
}

.filter-label {
  font-size: 14px;
  color: var(--color-text-2);
  white-space: nowrap;
  min-width: 56px;
}

.time-range-container {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  flex: 1;
  min-width: 0;
}

/* 查询按钮：脱离快捷时间组靠右，与其余列表页搜索按钮位置统一 */
.time-range-query {
  margin-left: auto;
}

@media (max-width: 768px) {
  .filter-row {
    flex-direction: column;
    align-items: flex-start;
  }

  .filter-item {
    width: 100%;
  }

  .filter-item :deep(.arco-select),
  .time-range-container {
    width: 100%;
  }

  .time-range-container :deep(.arco-range-picker) {
    width: 100% !important;
  }
}

/* 指标说明入口（复用渠道页 scheduling-hint 风格） */
.metrics-hint {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-bottom: 16px;
  font-size: 13px;
  color: var(--color-text-3);
  cursor: pointer;
  transition: color 0.2s;
  user-select: none;
}
.metrics-hint:hover {
  color: rgb(var(--arcoblue-6));
}

/* 指标说明弹窗 */
.metrics-guide {
  color: var(--color-text-1);
  font-size: 14px;
  line-height: 1.7;
}
.guide-intro {
  margin: 0 0 14px;
  color: var(--color-text-2);
}
.guide-group {
  margin: 18px 0 10px;
  padding-bottom: 6px;
  font-weight: 600;
  border-bottom: 1px solid var(--color-border);
}
.metric-item {
  display: grid;
  grid-template-columns: 140px 1fr;
  gap: 12px;
  margin: 12px 0 0;
  padding-left: 12px;
}
.metric-name {
  font-weight: 500;
  color: var(--color-text-2);
}
.metric-body p {
  margin: 0;
  color: var(--color-text-2);
}
.metric-body p + p {
  margin-top: 2px;
}
.metrics-guide code {
  padding: 1px 4px;
  border-radius: 3px;
  color: rgb(var(--arcoblue-6));
  background: var(--color-primary-light-1);
  word-break: break-all;
}
@media (max-width: 600px) {
  .metric-item {
    grid-template-columns: 1fr;
  }
}

/* 顶部概览卡片：与实时监控页 metric-card 风格保持一致（左色条 + 渐变底） */
.stats-row {
  display: grid;
  grid-template-columns: repeat(5, 1fr);
  gap: 16px;
  margin-bottom: 20px;
}
.metric-card {
  background: var(--color-bg-2);
  border: 1px solid var(--color-border);
  border-radius: var(--border-radius-medium);
  padding: 18px 20px;
  border-left: 4px solid transparent;
}
.metric-card--blue {
  border-left-color: #165dff;
  background: linear-gradient(135deg, rgba(22, 93, 255, 0.05), var(--color-bg-2) 70%);
}
.metric-card--purple {
  border-left-color: #722ed1;
  background: linear-gradient(135deg, rgba(114, 46, 209, 0.05), var(--color-bg-2) 70%);
}
.metric-card--green {
  border-left-color: #00b42a;
  background: linear-gradient(135deg, rgba(0, 180, 42, 0.05), var(--color-bg-2) 70%);
}
.metric-card--orange {
  border-left-color: #ff7d00;
  background: linear-gradient(135deg, rgba(255, 125, 0, 0.05), var(--color-bg-2) 70%);
}
.metric-card--red {
  border-left-color: #f53f3f;
  background: linear-gradient(135deg, rgba(245, 63, 63, 0.05), var(--color-bg-2) 70%);
}
.metric-card__label {
  font-size: 13px;
  color: var(--color-text-3);
  margin-bottom: 8px;
}
.metric-card__value {
  font-size: 26px;
  font-weight: 600;
  color: var(--color-text-1);
  font-variant-numeric: tabular-nums;
}
@media (max-width: 768px) {
  .stats-row {
    grid-template-columns: repeat(2, 1fr);
  }
}

/* 渠道矩阵展开区域样式 */
.channel-matrix {
  padding: 16px 24px;
  background: var(--color-fill-1);
}
.channel-matrix-loading,
.channel-matrix-empty {
  padding: 32px;
  text-align: center;
}
</style>

/* 指标说明入口（复用渠道页 scheduling-hint 风格） */
.metrics-hint {