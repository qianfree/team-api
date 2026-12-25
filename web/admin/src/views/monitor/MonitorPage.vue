<script setup lang="ts">
import { ref, shallowRef, computed, onMounted, onUnmounted } from 'vue'
import { use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { LineChart } from 'echarts/charts'
import { GridComponent, TooltipComponent, MarkLineComponent } from 'echarts/components'
import VChart from 'vue-echarts'
import PageHeader from '@/components/PageHeader.vue'
import request from '@/utils/request'
import { useChartTheme } from '@/utils/chartTheme'

use([CanvasRenderer, LineChart, GridComponent, TooltipComponent, MarkLineComponent])

// 图表底板配色（坐标轴/图例/tooltip）按明暗主题切换，系列品牌色保持不变
const chartTheme = useChartTheme()

const loading = ref(false)
const timeRange = ref(5) // minutes
const dashboardData = ref<any>({})
const systemHistory = ref<any[]>([])
const trafficData = ref<any[]>([])

function num(v: any, fallback = 0): number {
  return typeof v === 'number' ? v : fallback
}

function pct(v: any): number {
  return typeof v === 'number' ? v / 100 : 0
}

function colorThreshold(v: any, warnAt: number, critAt: number): string {
  const n = typeof v === 'number' ? v : 0
  if (n > critAt) return '#f53f3f'
  if (n > warnAt) return '#ff7d00'
  return '#00b42a'
}

// --- time formatting ---

function fmtTimeSec(ts: string) {
  const d = new Date(ts)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}:${String(d.getSeconds()).padStart(2, '0')}`
}

function fmtTimeMin(ts: string) {
  const d = new Date(ts)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

// --- full chart options with time axis ---

interface ChartPoint { time: string; value: number }

function buildTimeSeriesChart(
  points: ChartPoint[],
  opts: {
    color: string
    unit: string
    yMin?: number
    yMax?: number
    decimals?: number
    warnLine?: number
    critLine?: number
  },
) {
  const times = points.map(p => p.time)
  const values = points.map(p => p.value)
  const dec = opts.decimals ?? 1
  const maxVal = Math.max(...values, 1)

  const markLine: any = { silent: true, symbol: 'none', data: [] as any[] }
  if (opts.warnLine != null) {
    markLine.data.push({ yAxis: opts.warnLine, lineStyle: { color: '#ff7d00', type: 'dashed', width: 1 }, label: { formatter: '警告', fontSize: 11, color: '#ff7d00' } })
  }
  if (opts.critLine != null) {
    markLine.data.push({ yAxis: opts.critLine, lineStyle: { color: '#f53f3f', type: 'dashed', width: 1 }, label: { formatter: '严重', fontSize: 11, color: '#f53f3f' } })
  }

  return {
    tooltip: {
      trigger: 'axis',
      formatter(params: any) {
        const p = params?.[0]
        if (!p) return ''
        return `${p.axisValue}<br/><span style="color:${opts.color}">●</span> ${p.value.toFixed(dec)} ${opts.unit}`
      },
    },
    grid: { left: 52, right: 16, top: 12, bottom: 28 },
    xAxis: {
      type: 'category',
      data: times,
      boundaryGap: false,
      axisLabel: { fontSize: 11, color: '#86909c', interval: 'auto' as const },
      axisLine: { lineStyle: { color: '#e5e6eb' } },
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      min: opts.yMin ?? 0,
      max: opts.yMax ?? (maxVal * 1.3),
      axisLabel: { fontSize: 11, color: '#86909c', formatter: (v: number) => v.toFixed(v >= 100 ? 0 : dec) },
      splitLine: { lineStyle: { type: 'dashed', color: '#e5e6eb' } },
    },
    series: [{
      type: 'line',
      data: values,
      smooth: true,
      showSymbol: false,
      lineStyle: { width: 2, color: opts.color },
      areaStyle: {
        color: {
          type: 'linear', x: 0, y: 0, x2: 0, y2: 1,
          colorStops: [
            { offset: 0, color: opts.color + '25' },
            { offset: 1, color: opts.color + '05' },
          ],
        },
      },
      markLine: markLine.data.length > 0 ? markLine : undefined,
    }],
  }
}

const cpuChartOption = shallowRef<any>({})
const memChartOption = shallowRef<any>({})
const qpsChartOption = shallowRef<any>({})
const tpmChartOption = shallowRef<any>({})

function updateCharts() {
  // CPU trend
  if (systemHistory.value.length > 1) {
    cpuChartOption.value = buildTimeSeriesChart(
      systemHistory.value.map((h: any) => ({
        time: fmtTimeSec(h.timestamp),
        value: h.cpu?.percent ?? 0,
      })),
      { color: '#165DFF', unit: '%', decimals: 1, yMax: 100, warnLine: 60, critLine: 85 },
    )
  }

  // Memory trend
  if (systemHistory.value.length > 1) {
    memChartOption.value = buildTimeSeriesChart(
      systemHistory.value.map((h: any) => ({
        time: fmtTimeSec(h.timestamp),
        value: h.memory?.used_percent ?? 0,
      })),
      { color: '#00B42A', unit: '%', decimals: 0, yMax: 100, warnLine: 60, critLine: 85 },
    )
  }

  // QPS trend
  if (trafficData.value.length > 1) {
    qpsChartOption.value = buildTimeSeriesChart(
      trafficData.value.map((t: any) => ({
        time: fmtTimeMin(t.time),
        value: (t.requests ?? 0) / 60,
      })),
      { color: '#722ED1', unit: 'req/s', decimals: 2 },
    )
  }

  // TPM trend
  if (trafficData.value.length > 1) {
    tpmChartOption.value = buildTimeSeriesChart(
      trafficData.value.map((t: any) => ({
        time: fmtTimeMin(t.time),
        value: t.tokens ?? 0,
      })),
      { color: '#F77234', unit: 'tokens', decimals: 0 },
    )
  }
}

// --- data fetching ---

async function fetchDashboard() {
  try {
    const res = await request.get('/admin/monitor/dashboard', { params: { minutes: timeRange.value } })
    dashboardData.value = res.data?.data || {}
  } catch {
    // error auto-shown by Axios interceptor
  }
}

async function fetchSystemHistory() {
  try {
    const res = await request.get('/admin/monitor/system', { params: { minutes: timeRange.value } })
    systemHistory.value = res.data?.data?.history || []
  } catch {
    // keep previous data
  }
}

async function fetchTraffic() {
  try {
    const res = await request.get('/admin/monitor/traffic', { params: { minutes: timeRange.value } })
    trafficData.value = res.data?.data || []
  } catch {
    // keep previous data
  }
}

// --- 调度引擎指标 ---
const dispatchData = ref<any>(null)
// 窗口增量优先（首尾快照做差）；窗口内只有一条快照时退回累计值
const dispatchWindow = computed(() => dispatchData.value?.window || dispatchData.value?.latest)

const dispatchReasonLabels: Record<string, string> = {
  bind: '绑定命中', hrw: '新选择', overflow: '溢出', probe: '熔断探测', cred_rotate: '凭证轮换',
}
const dispatchSourceLabels: Record<string, string> = {
  hdr: '显式头', anthropic: 'Claude 会话', openai: 'OpenAI 会话', ident: '身份级',
}
const dispatchTierLabels: Record<string, string> = { primary: '首选', secondary: '备用', reserve: '保底' }
const capabilityDimLabels: Record<string, string> = {
  resolution: '分辨率', quality: '画质', count: '生成数量', format: '输出格式',
  duration: '时长', smart_duration: '智能时长', aspect_ratio: '宽高比',
  audio: '音频', transparent: '透明背景', reference_role: '参考素材角色', reference_count: '参考数量', profile: '组合约束',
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
  return Object.values(m || {}).reduce((a, b) => a + b, 0)
}
function bindHitRate(m?: Record<string, number>) {
  const total = sumCounter(m)
  if (!total) return 0
  return ((m?.bind ?? 0) / total) * 100
}

async function fetchDispatch() {
  try {
    const res = await request.get('/admin/monitor/dispatch', { params: { minutes: timeRange.value } })
    dispatchData.value = res.data?.data || res.data
  } catch {
    // keep previous data
  }
}

async function fetchAll() {
  loading.value = true
  try {
    await Promise.all([fetchDashboard(), fetchSystemHistory(), fetchTraffic(), fetchDispatch()])
    updateCharts()
  } finally {
    loading.value = false
  }
}

const cpuChart = ref()
const memChart = ref()
const qpsChart = ref()
const tpmChart = ref()

let resizeTimer: ReturnType<typeof setTimeout> | null = null

function onWindowResize() {
  if (resizeTimer) clearTimeout(resizeTimer)
  resizeTimer = setTimeout(() => {
    cpuChart.value?.resize?.()
    memChart.value?.resize?.()
    qpsChart.value?.resize?.()
    tpmChart.value?.resize?.()
  }, 200)
}

onMounted(() => {
  fetchAll()
  window.addEventListener('resize', onWindowResize)
})

onUnmounted(() => {
  window.removeEventListener('resize', onWindowResize)
  if (resizeTimer) clearTimeout(resizeTimer)
})
</script>

<template>
  <div>
    <PageHeader title="系统监控" description="实时监控系统运行状态">
      <template #actions>
        <a-radio-group v-model="timeRange" type="button" @change="fetchAll">
          <a-radio :value="5">5分钟</a-radio>
          <a-radio :value="15">15分钟</a-radio>
          <a-radio :value="30">30分钟</a-radio>
          <a-radio :value="60">1小时</a-radio>
        </a-radio-group>
      </template>
    </PageHeader>

    <a-spin :loading="loading" style="width: 100%">
      <!-- System resource trends -->
      <div class="grid grid-cols-2 gap-4 mb-4">
        <a-card :bordered="false">
          <template #title>
            <div class="card-title">
              <span>CPU 使用率</span>
              <a-tag :color="colorThreshold(dashboardData.system?.cpu?.percent, 60, 85) === '#00b42a' ? 'green' : colorThreshold(dashboardData.system?.cpu?.percent, 60, 85) === '#ff7d00' ? 'orangered' : 'red'" size="small">
                {{ num(dashboardData.system?.cpu?.percent).toFixed(1) }}%
              </a-tag>
            </div>
          </template>
          <v-chart ref="cpuChart" v-if="systemHistory.length > 1" :option="cpuChartOption" :theme="chartTheme" style="height: 220px" autoresize />
          <a-empty v-else description="暂无数据" style="padding: 60px 0" />
        </a-card>
        <a-card :bordered="false">
          <template #title>
            <div class="card-title">
              <span>内存使用率</span>
              <a-tag :color="colorThreshold(dashboardData.system?.memory?.used_percent, 60, 85) === '#00b42a' ? 'green' : colorThreshold(dashboardData.system?.memory?.used_percent, 60, 85) === '#ff7d00' ? 'orangered' : 'red'" size="small">
                {{ num(dashboardData.system?.memory?.used_percent).toFixed(0) }}%
                ({{ num(dashboardData.system?.memory?.used_mb, 0).toFixed(0) }} / {{ num(dashboardData.system?.memory?.total_mb, 0).toFixed(0) }} MB)
              </a-tag>
            </div>
          </template>
          <v-chart ref="memChart" v-if="systemHistory.length > 1" :option="memChartOption" :theme="chartTheme" style="height: 220px" autoresize />
          <a-empty v-else description="暂无数据" style="padding: 60px 0" />
        </a-card>
      </div>

      <!-- API traffic trends -->
      <div class="grid grid-cols-2 gap-4 mb-4">
        <a-card :bordered="false">
          <template #title>
            <div class="card-title">
              <span>QPS (请求/秒)</span>
              <a-tag color="arcoblue" size="small">{{ num(dashboardData.api?.qps).toFixed(2) }}</a-tag>
            </div>
          </template>
          <v-chart ref="qpsChart" v-if="trafficData.length > 1" :option="qpsChartOption" :theme="chartTheme" style="height: 220px" autoresize />
          <a-empty v-else description="暂无数据" style="padding: 60px 0" />
        </a-card>
        <a-card :bordered="false">
          <template #title>
            <div class="card-title">
              <span>TPM (Token/分钟)</span>
              <a-tag color="orangered" size="small">{{ num(dashboardData.api?.tpm).toFixed(0) }}</a-tag>
            </div>
          </template>
          <v-chart ref="tpmChart" v-if="trafficData.length > 1" :option="tpmChartOption" :theme="chartTheme" style="height: 220px" autoresize />
          <a-empty v-else description="暂无数据" style="padding: 60px 0" />
        </a-card>
      </div>

      <!-- Quick stats row -->
      <div class="grid grid-cols-4 gap-4 mb-4">
        <a-card :bordered="false">
          <a-statistic title="磁盘使用率" :value="num(dashboardData.system?.disk?.used_percent)" :precision="1">
            <template #suffix>
              <span style="font-size: 14px">%</span>
            </template>
          </a-statistic>
          <div style="margin-top: 4px; font-size: 12px; color: var(--color-text-3)">
            {{ num(dashboardData.system?.disk?.used_gb, 0).toFixed(0) }} / {{ num(dashboardData.system?.disk?.total_gb, 0).toFixed(0) }} GB
          </div>
          <div style="margin-top: 8px">
            <a-progress :percent="pct(dashboardData.system?.disk?.used_percent)" :show-text="false"
              :color="colorThreshold(dashboardData.system?.disk?.used_percent, 70, 90)" />
          </div>
        </a-card>
        <a-card :bordered="false">
          <a-statistic title="Goroutine 数" :value="num(dashboardData.system?.runtime?.goroutine_count)" />
          <div style="margin-top: 4px; font-size: 12px; color: var(--color-text-3)">
            Heap: {{ num(dashboardData.system?.runtime?.heap_alloc_mb, 0).toFixed(0) }} MB
          </div>
        </a-card>
        <a-card :bordered="false">
          <a-statistic title="P99 延迟 (ms)" :value="num(dashboardData.api?.latency?.p99)" :precision="0" />
        </a-card>
        <a-card :bordered="false">
          <a-statistic title="错误率" :value="num(dashboardData.api?.error_rates?.total)" :precision="2">
            <template #suffix>
              <span style="font-size: 14px">%</span>
            </template>
          </a-statistic>
        </a-card>
      </div>

      <!-- DB and Redis pool -->
      <div class="grid grid-cols-2 gap-4 mb-4">
        <a-card :bordered="false" title="数据库连接池">
          <div class="grid grid-cols-4 gap-4">
            <a-statistic title="活跃连接" :value="num(dashboardData.db_pool?.active_connections)" />
            <a-statistic title="空闲连接" :value="num(dashboardData.db_pool?.idle_connections)" />
            <a-statistic title="总连接" :value="num(dashboardData.db_pool?.total_connections)" />
            <a-statistic title="最大连接" :value="num(dashboardData.db_pool?.max_connections)" />
          </div>
        </a-card>
        <a-card :bordered="false" title="Redis 缓存">
          <div class="grid grid-cols-4 gap-4">
            <a-statistic title="连接数" :value="num(dashboardData.redis_pool?.connected_clients)" />
            <a-statistic title="内存使用" :value="num(dashboardData.redis_pool?.used_memory_mb)" :precision="1">
              <template #suffix>
                <span style="font-size: 14px">MB</span>
              </template>
            </a-statistic>
            <a-statistic title="OPS" :value="num(dashboardData.redis_pool?.instantaneous_ops)" />
            <a-statistic title="命中率" :value="num(dashboardData.redis_pool?.hit_rate)" :precision="1">
              <template #suffix>
                <span style="font-size: 14px">%</span>
              </template>
            </a-statistic>
          </div>
        </a-card>
      </div>

      <!-- Dispatch engine -->
      <a-card :bordered="false" class="mb-4">
        <template #title>
          <span>调度引擎</span>
          <span v-if="dispatchData?.available" style="margin-left: 8px; font-size: 12px; color: var(--color-text-3)">
            窗口内增量 · 最新快照 {{ dispatchData.collected_at }}
          </span>
        </template>
        <template v-if="dispatchData?.available">
          <div class="grid grid-cols-4 gap-4 mb-4">
            <a-statistic title="选择次数（窗口）" :value="sumCounter(dispatchWindow?.selections)" />
            <a-statistic title="绑定命中率" :value="bindHitRate(dispatchWindow?.selections)" :precision="1">
              <template #suffix><span style="font-size: 14px">%</span></template>
            </a-statistic>
            <a-statistic title="熔断打开" :value="num(dispatchWindow?.breaker_opens)"
              :value-style="{ color: num(dispatchWindow?.breaker_opens) > 0 ? '#ff7d00' : undefined }" />
            <a-statistic title="无可用渠道" :value="num(dispatchWindow?.no_candidate)"
              :value-style="{ color: num(dispatchWindow?.no_candidate) > 0 ? '#f53f3f' : undefined }" />
          </div>
          <div class="dispatch-tag-rows">
            <div class="dispatch-tag-row">
              <span class="dispatch-tag-label">选择原因</span>
              <a-tag v-for="(cnt, k) in dispatchWindow?.selections || {}" :key="'sel-' + k" size="small">
                {{ selectionReasonLabel(String(k)) }} {{ cnt }}
              </a-tag>
            </div>
            <div class="dispatch-tag-row">
              <span class="dispatch-tag-label">会话来源</span>
              <a-tag v-for="(cnt, k) in dispatchWindow?.session_sources || {}" :key="'src-' + k" size="small" color="arcoblue">
                {{ sessionSourceLabel(String(k)) }} {{ cnt }}
              </a-tag>
            </div>
            <div v-if="Object.keys(dispatchWindow?.overflow_by_tier || {}).length" class="dispatch-tag-row">
              <span class="dispatch-tag-label">溢出流向</span>
              <a-tag v-for="(cnt, k) in dispatchWindow?.overflow_by_tier || {}" :key="'ovf-' + k" size="small" color="orange">
                → {{ tierLabel(String(k)) }} {{ cnt }}
              </a-tag>
            </div>
            <div v-if="Object.keys(dispatchWindow?.retries || {}).length" class="dispatch-tag-row">
              <span class="dispatch-tag-label">重试决策</span>
              <a-tag v-for="(cnt, k) in dispatchWindow?.retries || {}" :key="'rt-' + k" size="small" color="gray">
                {{ k }} {{ cnt }}
              </a-tag>
            </div>
            <!-- 能力调度（规格硬过滤 / 本地校验换选）-->
            <div v-if="Object.keys(dispatchWindow?.local_validate_failovers || {}).length" class="dispatch-tag-row">
              <span class="dispatch-tag-label">本地校验换选</span>
              <a-tag v-for="(cnt, k) in dispatchWindow?.local_validate_failovers || {}" :key="'lvf-' + k" size="small" color="green">
                {{ k }} {{ cnt }}
              </a-tag>
              <span class="dispatch-tag-note">声明漏配兜底：候选被适配器/插件校验拒绝后无成本换选</span>
            </div>
            <div v-if="Object.keys(dispatchWindow?.capability_excluded || {}).length" class="dispatch-tag-row">
              <span class="dispatch-tag-label">能力排除</span>
              <a-tag v-for="(cnt, k) in dispatchWindow?.capability_excluded || {}" :key="'cex-' + k" size="small" color="orange">
                {{ k }} {{ cnt }}
              </a-tag>
              <span class="dispatch-tag-note">候选因规格超出渠道能力声明被硬排除（正常分流，不计健康）</span>
            </div>
            <div v-if="Object.keys(dispatchWindow?.capability_no_match || {}).length" class="dispatch-tag-row">
              <span class="dispatch-tag-label">规格无匹配</span>
              <a-tag v-for="(cnt, k) in dispatchWindow?.capability_no_match || {}" :key="'cnm-' + k" size="small" color="red">
                {{ noMatchLabel(String(k)) }} {{ cnt }}
              </a-tag>
              <span class="dispatch-tag-note">全候选不支持该规格（400 unsupported_parameters），频繁出现建议核对渠道声明</span>
            </div>
          </div>
        </template>
        <div v-else style="color: var(--color-text-3); font-size: 13px">暂无调度指标数据（窗口内无调度活动或采集尚未落库）</div>
      </a-card>

      <!-- Alerts summary -->
      <a-card :bordered="false" title="告警概要" class="mb-4">
        <div class="grid grid-cols-4 gap-4">
          <a-statistic title="触发中" :value="num(dashboardData.alerts?.total_firing)"
            :value-style="{ color: num(dashboardData.alerts?.total_firing) > 0 ? '#f53f3f' : undefined }" />
          <a-statistic title="已确认" :value="num(dashboardData.alerts?.status_counts?.acknowledged)" />
          <a-statistic title="严重" :value="num(dashboardData.alerts?.level_counts?.critical)"
            :value-style="{ color: num(dashboardData.alerts?.level_counts?.critical) > 0 ? '#f53f3f' : undefined }" />
          <a-statistic title="警告" :value="num(dashboardData.alerts?.level_counts?.warning)"
            :value-style="{ color: num(dashboardData.alerts?.level_counts?.warning) > 0 ? '#ff7d00' : undefined }" />
        </div>
      </a-card>
    </a-spin>
  </div>
</template>

<style scoped>
.grid {
  display: grid;
}
.grid-cols-2 { grid-template-columns: repeat(2, 1fr); }
.grid-cols-4 { grid-template-columns: repeat(4, 1fr); }
.gap-4 { gap: 16px; }
.mb-4 { margin-bottom: 16px; }
.card-title {
  display: flex;
  align-items: center;
  gap: 8px;
}
.dispatch-tag-rows {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.dispatch-tag-row {
  display: flex;  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.dispatch-tag-label {
  color: var(--color-text-3);
  font-size: 12px;
  width: 64px;
  flex-shrink: 0;
}
.dispatch-tag-note {
  color: var(--color-text-4);
  font-size: 12px;
  align-self: center;
}
</style>
