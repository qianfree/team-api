<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onActivated, onDeactivated, onUnmounted, h } from 'vue'
import { useRoute } from 'vue-router'
import {
  Tag, Button, Space, Popconfirm, Message,
} from '@arco-design/web-vue'
import { IconSync } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import request from '@/utils/request'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import FilterBar, { type FilterChip } from '@/components/FilterBar.vue'
import { FilterItem } from '@/components/filter-grid'
import TableColumnSetting from '@/components/TableColumnSetting.vue'
import { useTableColumns } from '@/composables/useTableColumns'
import { useDateRange } from '@/composables/useDateRange'
import { formatBilling } from '@/composables/useCurrency'
import { renderRequestMetaCell, requestMetaEntries } from '@/utils/requestMeta'
import { tr } from '@/i18n'

const { defaultEnd, defaultTodayRange, quickDateRanges } = useDateRange()

const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showPageSize: true,
  pageSizeOptions: [10, 20, 50],
})

const filterStatus = ref<string | null>(null)
const filterPlatform = ref<string | null>(null)
const filterTaskId = ref('')
const filterDateRange = ref<string[]>(defaultTodayRange())
const filterModel = ref('')
const filterTenantId = ref<number | undefined>(undefined)
const filterUserId = ref<number | undefined>(undefined)

const statusOptions = [
  { label: tr('ai.tasks.allStatus'), value: '' },
  { label: tr('ai.tasks.statusNotStart'), value: 'NOT_START' },
  { label: tr('ai.tasks.statusSubmitted'), value: 'SUBMITTED' },
  { label: tr('ai.tasks.statusInProgress'), value: 'IN_PROGRESS' },
  { label: tr('ai.tasks.statusSuccess'), value: 'SUCCESS' },
  { label: tr('ai.tasks.statusFailure'), value: 'FAILURE' },
]

const platformOptions = [
  { label: tr('ai.tasks.allPlatforms'), value: '' },
  { label: 'Sora', value: 'sora' },
  { label: 'Kling', value: 'kling' },
  { label: 'Midjourney', value: 'midjourney' },
  { label: 'Suno', value: 'suno' },
  { label: tr('ai.tasks.platformVolcengine'), value: 'volcengine' },
  { label: tr('ai.tasks.platformAli'), value: 'ali' },
  { label: 'MiniMax', value: 'minimax' },
]

const statusTagColor: Record<string, string | undefined> = {
  NOT_START: 'gray',
  SUBMITTED: 'arcoblue',
  IN_PROGRESS: 'arcoblue',
  SUCCESS: 'green',
  FAILURE: 'red',
}

const statusTagLabel: Record<string, string> = {
  NOT_START: tr('ai.tasks.statusNotStart'),
  SUBMITTED: tr('ai.tasks.statusSubmitted'),
  IN_PROGRESS: tr('ai.tasks.statusInProgress'),
  SUCCESS: tr('ai.tasks.statusSuccess'),
  FAILURE: tr('ai.tasks.statusFailure'),
}

const platformLabel: Record<string, string> = {
  sora: 'Sora',
  kling: 'Kling',
  midjourney: 'Midjourney',
  suno: 'Suno',
  volcengine: tr('ai.tasks.platformVolcengine'),
  ali: tr('ai.tasks.platformAli'),
  minimax: 'MiniMax',
}

const baseColumns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: tr('ai.tasks.colTaskId'), dataIndex: 'public_task_id', width: 160, ellipsis: true, tooltip: true },
  {
    title: tr('monitor.col.tenant'),
    dataIndex: 'tenant_name',
    width: 120,
    ellipsis: true,
    render({ record }) {
      return record.tenant_name || record.tenant_id || '-'
    },
  },
  {
    title: tr('ai.tasks.colPlatform'),
    dataIndex: 'platform',
    width: 110,
    render({ record }) {
      return platformLabel[record.platform] || record.platform
    },
  },
  {
    title: tr('ai.tasks.colAction'),
    dataIndex: 'action',
    width: 120,
    ellipsis: true,
    tooltip: true,
  },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'status',
    width: 100,
    render({ record }) {
      return h(Tag, {
        color: statusTagColor[record.status],
        size: 'small',
      }, () => statusTagLabel[record.status] || record.status)
    },
  },
  {
    title: tr('ai.tasks.colProgress'),
    dataIndex: 'progress',
    width: 80,
  },
  {
    title: tr('monitor.col.model'),
    dataIndex: 'model_name',
    width: 150,
    ellipsis: true,
    tooltip: true,
  },
  {
    title: tr('ai.tasks.colSpec'),
    dataIndex: 'request_meta',
    width: 180,
    render({ record }) {
      return renderRequestMetaCell(record.request_meta)
    },
  },
  {
    title: tr('ai.tasks.colCost'),
    dataIndex: 'actual_cost',
    width: 100,
    render({ record }) {
      if (record.billing_settled && record.actual_cost > 0) {
        return formatBilling(record.actual_cost, 6)
      }
      if (record.pre_deduct_amount > 0) {
        return `${formatBilling(record.pre_deduct_amount, 6)}${tr('ai.tasks.preDeductSuffix')}`
      }
      return '-'
    },
  },
  { title: tr('ai.tasks.colSubmitTime'), dataIndex: 'submit_time', width: 170 },
  { title: tr('ai.tasks.colFinishTime'), dataIndex: 'finish_time', width: 170 },
  {
    title: tr('monitor.col.actions'),
    dataIndex: 'actions',
    width: 120,
    fixed: 'right',
    render({ record }) {
      const buttons: any[] = [
        h(Button, { size: 'small', type: 'text', onClick: () => openDetail(record) }, () => tr('ai.tasks.actionDetail')),
      ]
      if (record.status === 'NOT_START' || record.status === 'SUBMITTED' || record.status === 'IN_PROGRESS') {
        buttons.push(
          h(Popconfirm, {
            content: tr('ai.tasks.confirmCancel'),
            onOk: () => cancelTask(record),
          }, () => h(Button, { size: 'small', type: 'text', status: 'warning' }, () => tr('common.action.cancel'))),
        )
      }
      return h(Space, { size: 0 }, () => buttons)
    },
  },
]

// 表格设置（列显隐/顺序/宽度/密度）：与用量日志页同一模式，操作列锁定
const {
  columns,
  scrollX,
  tableSize,
  columnResizable,
  columnSettings,
  isCustomized,
  setTableSize,
  setColumnResizable,
  setColumnVisible,
  setAllVisible,
  reorderColumns,
  setColumnWidth,
  setColumnFixed,
  resetColumns,
} = useTableColumns('admin_task_logs', baseColumns, {
  lockedKeys: ['actions'],
})

async function fetchData() {
  loading.value = true
  try {
    const params: Record<string, any> = {
      page: pagination.current,
      page_size: pagination.pageSize,
    }
    if (filterStatus.value) params.status = filterStatus.value
    if (filterPlatform.value) params.platform = filterPlatform.value
    if (filterTaskId.value) params.public_task_id = filterTaskId.value
    if (filterDateRange.value && filterDateRange.value.length === 2) {
      params.start_date = filterDateRange.value[0]
      // 截止时间为默认「现在」时不传 end_date（后端按「到现在」实时处理），仅手动选择后才显式下发
      if (filterDateRange.value[1] && filterDateRange.value[1] !== defaultEnd) {
        params.end_date = filterDateRange.value[1]
      }
    }
    if (filterModel.value) params.model_name = filterModel.value
    if (filterTenantId.value) params.tenant_id = filterTenantId.value
    if (filterUserId.value) params.user_id = filterUserId.value
    const res: any = await request.get('/admin/tasks', { params })
    const raw = res.data?.data
    data.value = (raw?.list || []).filter(Boolean)
    pagination.total = Number(raw?.total) || 0
  } catch {
    data.value = []
    pagination.total = 0
  } finally {
    loading.value = false
  }
}

function handleFilter() {
  pagination.current = 1
  fetchData()
}

function resetFilter() {
  filterStatus.value = null
  filterPlatform.value = null
  filterTaskId.value = ''
  filterDateRange.value = defaultTodayRange()
  filterModel.value = ''
  filterTenantId.value = undefined
  filterUserId.value = undefined
  pagination.current = 1
  fetchData()
}

// 已生效的筛选条件胶囊（grid 模式按 FilterItem name 关联：收起态可见的条件不出胶囊，移动端显示全部）
const filterChips = computed<FilterChip[]>(() => {
  const chips: FilterChip[] = []
  if (filterStatus.value) {
    const opt = statusOptions.find(o => o.value === filterStatus.value)
    chips.push({
      key: 'status',
      label: tr('monitor.col.status'),
      value: opt?.label || filterStatus.value,
      onRemove: () => { filterStatus.value = null; handleFilter() },
    })
  }
  if (filterPlatform.value) {
    const opt = platformOptions.find(o => o.value === filterPlatform.value)
    chips.push({
      key: 'platform',
      label: tr('ai.tasks.colPlatform'),
      value: opt?.label || filterPlatform.value,
      onRemove: () => { filterPlatform.value = null; handleFilter() },
    })
  }
  if (filterTaskId.value) {
    chips.push({
      key: 'public_task_id',
      label: tr('ai.tasks.colTaskId'),
      value: filterTaskId.value,
      onRemove: () => { filterTaskId.value = ''; handleFilter() },
    })
  }
  if (filterModel.value) {
    chips.push({
      key: 'model',
      label: tr('monitor.col.model'),
      value: filterModel.value,
      onRemove: () => { filterModel.value = ''; handleFilter() },
    })
  }
  if (filterTenantId.value) {
    chips.push({
      key: 'tenant_id',
      label: tr('ai.tasks.chipTenantId'),
      value: String(filterTenantId.value),
      onRemove: () => { filterTenantId.value = undefined; handleFilter() },
    })
  }
  if (filterUserId.value) {
    chips.push({
      key: 'user_id',
      label: tr('ai.tasks.chipUserId'),
      value: String(filterUserId.value),
      onRemove: () => { filterUserId.value = undefined; handleFilter() },
    })
  }
  return chips
})

// 移动端抽屉草稿：打开时快照，取消或点击外部时回滚
function snapshotFilters() {
  return {
    status: filterStatus.value, platform: filterPlatform.value, taskId: filterTaskId.value,
    model: filterModel.value, tenantId: filterTenantId.value, userId: filterUserId.value,
  }
}
function restoreFilters(s: ReturnType<typeof snapshotFilters>) {
  filterStatus.value = s.status
  filterPlatform.value = s.platform
  filterTaskId.value = s.taskId
  filterModel.value = s.model
  filterTenantId.value = s.tenantId
  filterUserId.value = s.userId
}

// 刷新：清空所有筛选条件，仅按当天起始时间查询最新记录（截止留空 = 到现在）
function handleRefresh() {
  resetFilter()
}

async function cancelTask(row: any) {
  try {
    await request.post(`/admin/tasks/${row.id}/cancel`)
    Message.success(tr('ai.tasks.cancelSuccess'))
    fetchData()
  } catch {
    // error handled by interceptor
  }
}

// === Detail Drawer ===
const showDetail = ref(false)
const detailLoading = ref(false)
const detailData = ref<any>(null)

// 进行中任务在抽屉内按秒刷新「已运行」时长
const nowTs = ref(Date.now())
let heroTicker: ReturnType<typeof setInterval> | undefined

function startHeroTicker() {
  stopHeroTicker()
  heroTicker = setInterval(() => { nowTs.value = Date.now() }, 1000)
}

function stopHeroTicker() {
  if (heroTicker) {
    clearInterval(heroTicker)
    heroTicker = undefined
  }
}

async function openDetail(row: any) {
  detailData.value = row
  showDetail.value = true
  await reloadDetail(row.id)
}

async function reloadDetail(id?: number) {
  const taskId = id ?? detailData.value?.id
  if (!taskId) return
  detailLoading.value = true
  try {
    const res: any = await request.get(`/admin/tasks/${taskId}`)
    const raw = res.data?.data
    if (raw?.task) {
      detailData.value = raw.task
    }
  } catch {
    // error handled by interceptor
  } finally {
    detailLoading.value = false
  }
}

// 状态语义色：抬头区状态点、进度条与时间线节点共用（与列表 Tag 的色彩语义一致）
const statusVisual: Record<string, { label: string; dot: string; bar: string }> = {
  NOT_START: { label: tr('ai.tasks.statusNotStart'), dot: 'var(--color-text-4)', bar: 'var(--color-text-4)' },
  SUBMITTED: { label: tr('ai.tasks.statusSubmitted'), dot: 'rgb(var(--arcoblue-6))', bar: 'rgb(var(--arcoblue-6))' },
  IN_PROGRESS: { label: tr('ai.tasks.statusInProgress'), dot: 'rgb(var(--arcoblue-6))', bar: 'rgb(var(--arcoblue-6))' },
  SUCCESS: { label: tr('ai.tasks.statusSuccess'), dot: 'var(--ta-success)', bar: 'var(--ta-success)' },
  FAILURE: { label: tr('ai.tasks.statusFailure'), dot: 'var(--ta-danger)', bar: 'var(--ta-danger)' },
}

// 平台 → 任务类型，用于抬头区类型标签（覆盖范围与 platformOptions 一致）
const platformKind: Record<string, string> = {
  sora: tr('ai.tasks.kindVideo'),
  kling: tr('ai.tasks.kindVideo'),
  volcengine: tr('ai.tasks.kindVideo'),
  ali: tr('ai.tasks.kindVideo'),
  minimax: tr('ai.tasks.kindVideo'),
  midjourney: tr('ai.tasks.kindImage'),
  suno: tr('ai.tasks.kindMusic'),
}

const detailVisual = computed(() => {
  const status = String(detailData.value?.status || '')
  return statusVisual[status] || { label: status || '-', dot: 'var(--color-text-4)', bar: 'var(--color-text-4)' }
})

// 进度条比值：Arco ProgressLine 的 percent 是 0~1 小数（内部 `width: percent * 100%`），
// 本仓库其余用法（AdminLayout/RealtimeMonitorPage/MonitorPage）也都传比值；传 0~100 会被
// .arco-progress-line-bar 的 max-width:100% 夹成满格，出现「失败任务进度条画满整条」的假象
const progressRatio = computed(() => {
  if (detailData.value?.status === 'SUCCESS') return 1
  const n = parseInt(String(detailData.value?.progress || '').replace('%', ''), 10)
  if (Number.isNaN(n)) return 0
  return Math.min(100, Math.max(0, n)) / 100
})

// 后端时间为 Asia/Shanghai 墙钟（YYYY-MM-DD HH:mm:ss），此处只用来算时间差，不做时区换算；
// 把 - 换成 / 以兼容 Safari 的 Date 解析
function parseTime(v?: string): number | null {
  if (!v) return null
  const t = new Date(String(v).replace(/-/g, '/')).getTime()
  return Number.isNaN(t) ? null : t
}

function diffMs(start?: string, end?: string): number | null {
  const a = parseTime(start)
  const b = parseTime(end)
  if (a === null || b === null) return null
  return b >= a ? b - a : null
}

function formatDuration(ms: number): string {
  const s = Math.floor(ms / 1000)
  if (s < 60) return tr('ai.tasks.durationSec', { s })
  const m = Math.floor(s / 60)
  if (m < 60) return tr('ai.tasks.durationMin', { m, s: s % 60 })
  const h = Math.floor(m / 60)
  if (h < 24) return tr('ai.tasks.durationHour', { h, m: m % 60 })
  return tr('ai.tasks.durationDay', { d: Math.floor(h / 24), h: h % 24 })
}

// 终态显示总耗时，进行中显示至今已运行时长
const runningOrTotalText = computed(() => {
  const d = detailData.value || {}
  if (d.status === 'SUCCESS' || d.status === 'FAILURE') {
    const total = diffMs(d.created_at, d.finish_time)
    return total === null ? '' : tr('ai.tasks.totalDuration', { duration: formatDuration(total) })
  }
  const since = parseTime(d.start_time) ?? parseTime(d.submit_time) ?? parseTime(d.created_at)
  if (since === null) return ''
  return tr('ai.tasks.runningFor', { duration: formatDuration(Math.max(0, nowTs.value - since)) })
})

const timelineNodes = computed(() => {
  const d = detailData.value || {}
  const status = String(d.status || '')
  const active = status === 'FAILURE'
    ? 'var(--ta-danger)'
    : status === 'SUCCESS' ? 'var(--ta-success)' : 'rgb(var(--arcoblue-6))'
  const mk = (label: string, time?: string) => ({
    label,
    time: time || '',
    short: time ? String(time).slice(11, 19) : '',
    color: time ? active : 'var(--color-text-4)',
  })
  return [
    mk(tr('ai.tasks.nodeCreate'), d.created_at),
    mk(tr('ai.tasks.nodeSubmit'), d.submit_time),
    mk(tr('ai.tasks.nodeStart'), d.start_time),
    mk(tr('ai.tasks.nodeFinish'), d.finish_time),
  ]
})

const durationList = computed(() => {
  const d = detailData.value || {}
  const items: { label: string; ms: number | null }[] = [
    { label: tr('ai.tasks.durQueue'), ms: diffMs(d.created_at, d.submit_time) },
    { label: tr('ai.tasks.durExecute'), ms: diffMs(d.start_time || d.submit_time, d.finish_time) },
    { label: tr('ai.tasks.durTotal'), ms: diffMs(d.created_at, d.finish_time) },
  ]
  return items
    .filter((i): i is { label: string; ms: number } => i.ms !== null)
    .map(i => ({ label: i.label, value: formatDuration(i.ms) }))
})

// 结果资源类型：按扩展名判定，视频/音频内联播放，图片走缩略图，其余回退为链接
const resultKind = computed<'image' | 'video' | 'audio' | 'file'>(() => {
  const url = String(detailData.value?.result_url || '')
  if (/\.(jpg|jpeg|png|gif|webp|bmp|svg)([?#]|$)/i.test(url)) return 'image'
  if (/\.(mp4|mov|webm|m4v|mkv)([?#]|$)/i.test(url)) return 'video'
  if (/\.(mp3|wav|m4a|aac|ogg|flac)([?#]|$)/i.test(url)) return 'audio'
  return 'file'
})

// 复制上游排障标识到剪贴板（与上游沟通时直接粘贴）
async function copyText(text: string) {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    Message.success(tr('ai.common.copied'))
  } catch {
    Message.error(tr('ai.common.copyFailed'))
  }
}

// 秒表启停统一入口：抽屉可见且任务进行中才跑。除 watch 外，
// keep-alive 激活时也用它重估（失活期间表已停，watch 不会因激活重触发）
function syncHeroTicker() {
  const running = showDetail.value && ['NOT_START', 'SUBMITTED', 'IN_PROGRESS'].includes(String(detailData.value?.status || ''))
  if (running) startHeroTicker()
  else stopHeroTicker()
}

watch(
  [showDetail, () => detailData.value?.status],
  syncHeroTicker,
  { immediate: true },
)

onUnmounted(stopHeroTicker)
// keep-alive 失活：停掉秒表，避免缓存在后台空转；激活时由 onActivated 里的 syncHeroTicker 重启
onDeactivated(stopHeroTicker)

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminTaskLogs' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchData()
  syncHeroTicker()
})

onMounted(() => {
  const route = useRoute()
  if (route.query.public_task_id) {
    filterTaskId.value = String(route.query.public_task_id)
  }
  if (route.query.user_id) {
    const uid = Number(route.query.user_id)
    if (!Number.isNaN(uid) && uid > 0) filterUserId.value = uid
  }
  fetchData()
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.taskLogs')" :description="$t('ai.tasks.description')" />

    <!-- Filters -->
    <ACard :bordered="false" class="mb-4" :body-style="{ padding: '12px 16px' }">
      <FilterBar
        layout="grid"
        storage-key="admin-task-logs"
        :chips="filterChips"
        :loading="loading"
        :snapshot="snapshotFilters"
        :restore="restoreFilters"
        @search="handleFilter"
        @reset="resetFilter"
      >
        <!-- 统一栅格：时间/平台/状态/模型为高频（primary），任务ID 与精确排查项跟随补满收起行 -->
        <template #default="{ apply }">
          <FilterItem :span="2" primary name="time">
            <ResponsiveRangePicker
              v-model="filterDateRange"
              show-time
              :shortcuts="quickDateRanges"
              shortcuts-position="bottom"
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix">{{ $t('monitor.col.time') }}</span>
              </template>
            </ResponsiveRangePicker>
          </FilterItem>

          <FilterItem primary name="platform">
            <ASelect
              v-model="filterPlatform"
              :options="platformOptions"
              :placeholder="$t('ai.common.all')"
              allow-clear
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterPlatform }">{{ $t('ai.tasks.colPlatform') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem primary name="status">
            <ASelect
              v-model="filterStatus"
              :options="statusOptions"
              :placeholder="$t('ai.common.all')"
              allow-clear
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterStatus }">{{ $t('monitor.col.status') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem primary name="model" :mobile-span="2">
            <AInput
              v-model="filterModel"
              :placeholder="$t('ai.tasks.modelPlaceholder')"
              allow-clear
              @keydown.enter="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterModel }">{{ $t('monitor.col.model') }}</span>
              </template>
            </AInput>
          </FilterItem>

          <FilterItem name="public_task_id" :mobile-span="2">
            <AInput
              v-model="filterTaskId"
              :placeholder="$t('ai.tasks.idPlaceholder')"
              allow-clear
              @keydown.enter="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterTaskId }">{{ $t('ai.tasks.colTaskId') }}</span>
              </template>
            </AInput>
          </FilterItem>

          <FilterItem name="tenant_id">
            <AInputNumber
              v-model="filterTenantId"
              :placeholder="$t('ai.tasks.idPlaceholder')"
              :min="1"
              allow-clear
              @keydown.enter="apply"
              @change="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterTenantId }">{{ $t('monitor.col.tenant') }}</span>
              </template>
            </AInputNumber>
          </FilterItem>

          <FilterItem name="user_id">
            <AInputNumber
              v-model="filterUserId"
              :placeholder="$t('ai.tasks.idPlaceholder')"
              :min="1"
              allow-clear
              @keydown.enter="apply"
              @change="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterUserId }">{{ $t('ai.tasks.prefixUser') }}</span>
              </template>
            </AInputNumber>
          </FilterItem>
        </template>
      </FilterBar>
    </ACard>

    <!-- Table -->
    <ACard :bordered="false" :body-style="{ padding: '8px 16px 14px' }">
      <div class="mb-2 flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-1)] pb-1.5">
        <span class="text-xs text-[var(--color-text-3)]">{{ $t('ai.tasks.listLabel') }}</span>
        <div class="flex items-center gap-0.5">
          <AButton
            type="text"
            size="small"
            class="!h-6 !px-2 !text-xs !text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]"
            :loading="loading"
            @click="handleRefresh"
          >
            <template #icon><IconSync /></template>
            {{ $t('ai.common.refresh') }}
          </AButton>
          <TableColumnSetting
            button-type="text"
            button-size="small"
            :items="columnSettings"
            :size="tableSize"
            :resizable="columnResizable"
            :customized="isCustomized"
            @update:size="setTableSize"
            @update:resizable="setColumnResizable"
            @toggle-visible="setColumnVisible"
            @toggle-all="setAllVisible"
            @toggle-fixed="setColumnFixed"
            @reorder="reorderColumns"
            @reset="resetColumns"
          />
        </div>
      </div>
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        :scroll="{ x: scrollX }"
        :stripe="true"
        :size="tableSize"
        :column-resizable="columnResizable"
        @column-resize="setColumnWidth"
        row-key="id"
        card-title-key="public_task_id"
        card-subtitle-key="model_name"
        card-badge-key="status"
        :card-fields="['platform', 'action', 'progress', 'actual_cost']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination
          v-model:current="pagination.current"
          v-model:page-size="pagination.pageSize"
          :total="pagination.total"
          :page-size-options="pagination.pageSizeOptions"
          show-page-size
          @change="fetchData"
          @page-size-change="(size: number) => { pagination.pageSize = size; pagination.current = 1; fetchData() }"
        />
      </div>
    </ACard>

    <!-- Detail Drawer -->
    <ADrawer v-model:visible="showDetail" :width="760" :title="$t('ai.tasks.detailTitle')" unmount-on-close>
      <ASpin class="detail-spin" :loading="detailLoading">
        <template v-if="detailData">
          <!-- 状态抬头区：打开抽屉第一眼就能判断任务处境 -->
          <div class="detail-hero">
            <div class="detail-hero__top">
              <div class="detail-hero__status">
                <span class="detail-hero__dot" :style="{ background: detailVisual.dot }"></span>
                <span class="detail-hero__text">{{ detailVisual.label }}</span>
                <span class="detail-hero__sub">{{ detailData.model_name || '-' }} · {{ detailData.action || '-' }}</span>
              </div>
              <ASpace :size="6">
                <ATag v-if="platformKind[detailData.platform]" size="small">{{ platformKind[detailData.platform] }}</ATag>
                <ATag size="small" color="arcoblue">{{ platformLabel[detailData.platform] || detailData.platform }}</ATag>
              </ASpace>
            </div>
            <AProgress
              class="detail-hero__progress"
              :percent="progressRatio"
              :show-text="false"
              size="small"
              :color="detailVisual.bar"
            />
            <div class="detail-hero__foot">
              <span>{{ $t('ai.tasks.progressValue', { value: detailData.progress || '0%' }) }}</span>
              <span v-if="runningOrTotalText">{{ runningOrTotalText }}</span>
            </div>
          </div>

          <!-- 失败原因：紧跟抬头区，避免埋在字段表末尾被忽略 -->
          <div v-if="detailData.fail_reason" class="detail-alert">
            <span class="detail-alert__title">{{ $t('ai.tasks.failReason') }}</span>
            <span class="detail-alert__body">{{ detailData.fail_reason }}</span>
          </div>

          <!-- 任务ID：等宽 + 单行省略，长 ID 不再折行破坏整体对齐 -->
          <div class="detail-idbar">
            <div class="detail-idbar__main">
              <span class="detail-idbar__label">{{ $t('ai.tasks.colTaskId') }}</span>
              <ATooltip :content="detailData.public_task_id" position="top" :disabled="!detailData.public_task_id">
                <span class="detail-idbar__value">{{ detailData.public_task_id || '-' }}</span>
              </ATooltip>
              <AButton
                v-if="detailData.public_task_id"
                size="mini"
                type="text"
                @click="copyText(detailData.public_task_id)"
              >{{ $t('ai.common.copy') }}</AButton>
            </div>
            <AButton size="mini" type="text" :loading="detailLoading" @click="reloadDetail()">{{ $t('ai.common.refresh') }}</AButton>
          </div>

          <h3 class="detail-section-title">{{ $t('ai.tasks.sectionInstance') }}</h3>
          <div class="detail-grid">
            <span class="detail-grid__k">{{ $t('ai.tasks.colPlatform') }}</span>
            <span class="detail-grid__v">{{ platformLabel[detailData.platform] || detailData.platform || '-' }}</span>
            <span class="detail-grid__k">{{ $t('ai.tasks.colAction') }}</span>
            <span class="detail-grid__v">{{ detailData.action || '-' }}</span>
            <span class="detail-grid__k">{{ $t('monitor.col.model') }}</span>
            <span class="detail-grid__v detail-mono">{{ detailData.model_name || '-' }}</span>
            <span class="detail-grid__k">{{ $t('ai.tasks.colUpstreamModel') }}</span>
            <span class="detail-grid__v detail-mono">{{ detailData.upstream_model || '-' }}</span>
            <span class="detail-grid__k">{{ $t('ai.tasks.chipTenantId') }}</span>
            <span class="detail-grid__v">#{{ detailData.tenant_id }}</span>
            <span class="detail-grid__k">{{ $t('ai.tasks.chipUserId') }}</span>
            <span class="detail-grid__v">#{{ detailData.user_id }}</span>
          </div>

          <template v-if="requestMetaEntries(detailData.request_meta).length">
            <h3 class="detail-section-title">{{ $t('ai.tasks.sectionRequestSpec') }}</h3>
            <div class="detail-grid">
              <template v-for="entry in requestMetaEntries(detailData.request_meta)" :key="entry.label">
                <span class="detail-grid__k">{{ entry.label }}</span>
                <span class="detail-grid__v detail-mono">{{ entry.value }}</span>
              </template>
            </div>
          </template>

          <h3 class="detail-section-title">{{ $t('ai.tasks.sectionBilling') }}</h3>
          <div class="detail-metrics">
            <div class="detail-metric">
              <div class="detail-metric__label">{{ $t('ai.tasks.preDeductAmount') }}</div>
              <div class="detail-metric__value">
                {{ detailData.pre_deduct_amount > 0 ? formatBilling(detailData.pre_deduct_amount, 4) : '-' }}
              </div>
            </div>
            <div class="detail-metric">
              <div class="detail-metric__label">{{ $t('ai.tasks.actualCost') }}</div>
              <div class="detail-metric__value">
                {{ detailData.billing_settled ? formatBilling(detailData.actual_cost, 4) : $t('ai.tasks.unsettled') }}
              </div>
            </div>
            <div class="detail-metric">
              <div class="detail-metric__label">{{ $t('ai.tasks.settleStatus') }}</div>
              <div class="detail-metric__value">{{ detailData.billing_settled ? $t('ai.tasks.settled') : $t('ai.tasks.pendingSettle') }}</div>
            </div>
          </div>

          <h3 class="detail-section-title">{{ $t('ai.tasks.sectionTimeline') }}</h3>
          <div class="detail-timeline">
            <span class="detail-timeline__track"></span>
            <div v-for="n in timelineNodes" :key="n.label" class="detail-timeline__node">
              <div class="detail-timeline__label">{{ n.label }}</div>
              <span class="detail-timeline__dot" :style="{ background: n.color }"></span>
              <div class="detail-timeline__time" :class="{ 'is-empty': !n.time }">{{ n.short || '—' }}</div>
            </div>
          </div>
          <div v-if="durationList.length" class="detail-durations">
            <span v-for="i in durationList" :key="i.label">{{ i.label }} {{ i.value }}</span>
          </div>

          <h3 class="detail-section-title">{{ $t('ai.tasks.sectionDebugIds') }}</h3>
          <div class="detail-grid detail-grid--wide">
            <span class="detail-grid__k">{{ $t('ai.tasks.colRequestId') }}</span>
            <span class="detail-grid__v">
              <template v-if="detailData.request_id">
                <ATooltip :content="detailData.request_id" position="top">
                  <span class="detail-mono detail-ellipsis">{{ detailData.request_id }}</span>
                </ATooltip>
                <AButton size="mini" type="text" @click="copyText(detailData.request_id)">{{ $t('ai.common.copy') }}</AButton>
              </template>
              <span v-else>-</span>
            </span>
            <span class="detail-grid__k">{{ $t('ai.tasks.colUpstreamTaskId') }}</span>
            <span class="detail-grid__v">
              <template v-if="detailData.upstream_task_id">
                <ATooltip :content="detailData.upstream_task_id" position="top">
                  <span class="detail-mono detail-ellipsis">{{ detailData.upstream_task_id }}</span>
                </ATooltip>
                <AButton size="mini" type="text" @click="copyText(detailData.upstream_task_id)">{{ $t('ai.common.copy') }}</AButton>
              </template>
              <span v-else>-</span>
            </span>
            <span class="detail-grid__k">{{ $t('ai.tasks.colUpstreamRequestId') }}</span>
            <span class="detail-grid__v">
              <template v-if="detailData.upstream_request_id">
                <ATooltip :content="detailData.upstream_request_id" position="top">
                  <span class="detail-mono detail-ellipsis">{{ detailData.upstream_request_id }}</span>
                </ATooltip>
                <AButton size="mini" type="text" @click="copyText(detailData.upstream_request_id)">{{ $t('ai.common.copy') }}</AButton>
              </template>
              <span v-else>-</span>
            </span>
          </div>

          <!-- 结果：图片缩略图 / 视频音频内联播放 / 其余回退为链接 -->
          <template v-if="detailData.result_url">
            <h3 class="detail-section-title">{{ $t('ai.tasks.sectionResult') }}</h3>
            <div class="result-preview">
              <a
                v-if="resultKind === 'image'"
                :href="detailData.result_url"
                target="_blank"
                rel="noopener"
                :title="$t('ai.tasks.viewOriginal')"
              >
                <img
                  :src="detailData.result_thumb_url || detailData.result_url"
                  :alt="$t('ai.tasks.resultAlt')"
                  class="result-image"
                />
              </a>
              <video
                v-else-if="resultKind === 'video'"
                class="result-video"
                :src="detailData.result_url"
                controls
                preload="metadata"
              ></video>
              <audio
                v-else-if="resultKind === 'audio'"
                class="result-audio"
                :src="detailData.result_url"
                controls
                preload="metadata"
              ></audio>
              <a v-else :href="detailData.result_url" target="_blank" rel="noopener" class="result-link">
                {{ detailData.result_url }}
              </a>
            </div>
            <div class="result-actions">
              <a :href="detailData.result_url" target="_blank" rel="noopener" class="result-action">{{ $t('ai.tasks.openOriginal') }}</a>
              <a class="result-action" @click="copyText(detailData.result_url)">{{ $t('ai.tasks.copyLink') }}</a>
            </div>
          </template>
        </template>
      </ASpin>
    </ADrawer>
  </div>
</template>

<style scoped>
.table-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-top: 16px;
}
/* 统计栏移入底部后，去掉全局样式的下边距，与分页栏垂直居中 */
.table-footer :deep(.table-stats) {
  margin-bottom: 0;
}

/* ===== 任务详情抽屉 ===== */

/* Arco Spin 根节点是 display:inline-block（arco.css: .arco-spin{display:inline-block}），
   会把内容压成「最长不可换行内容」决定的收缩宽度（本页长任务ID 等 nowrap 文本 → 约 418px），
   于是内部所有块级元素（hero / 告警 / idbar / 指标卡 / grid）在 720px 的抽屉里只占一半，
   右侧留大片空白。这里强制撑满抽屉内容宽度。 */
.detail-spin {
  display: block;
  width: 100%;
}

/* 状态抬头区：状态 + 进度 + 耗时，打开抽屉第一屏即给出结论 */
.detail-hero {
  background: var(--ta-bg-secondary);
  border-radius: var(--ta-radius);
  padding: 12px 14px;
}

.detail-hero__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.detail-hero__status {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.detail-hero__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.detail-hero__text {
  font-size: 15px;
  font-weight: 600;
  color: var(--ta-text-primary);
  flex-shrink: 0;
}

.detail-hero__sub {
  font-size: 12px;
  color: var(--ta-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.detail-hero__progress {
  margin-top: 10px;
}

.detail-hero__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 6px;
  font-size: 12px;
  color: var(--ta-text-secondary);
}

/* 失败原因告警块 */
.detail-alert {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-top: 10px;
  padding: 10px 12px;
  border-radius: var(--ta-radius);
  background: var(--color-danger-light-1);
  border: 1px solid var(--color-danger-light-2);
}

.detail-alert__title {
  flex-shrink: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--ta-danger);
  line-height: 1.6;
}

.detail-alert__body {
  font-size: 12px;
  line-height: 1.6;
  color: var(--ta-text-primary);
  word-break: break-all;
}

/* 任务ID：等宽 + 单行省略，避免长 ID 折行把整行行高撑成两倍 */
.detail-idbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 10px;
  padding: 5px 10px;
  border: 1px solid var(--ta-border);
  border-radius: var(--ta-radius);
}

.detail-idbar__main {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.detail-idbar__label {
  flex-shrink: 0;
  font-size: 12px;
  color: var(--ta-text-tertiary);
}

.detail-idbar__value {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: monospace;
  font-size: 12px;
  color: var(--ta-text-primary);
}

.detail-section-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--ta-text-primary);
  margin: 20px 0 10px;
}

.detail-section-title:first-child {
  margin-top: 0;
}

/* 字段表：两列 label/value，比 bordered 表格更紧凑，且不产生空单元格 */
.detail-grid {
  display: grid;
  grid-template-columns: 64px minmax(0, 1fr) 64px minmax(0, 1fr);
  gap: 9px 16px;
  align-items: baseline;
}

.detail-grid--wide {
  grid-template-columns: 76px minmax(0, 1fr);
}

.detail-grid__k {
  font-size: 13px;
  color: var(--ta-text-tertiary);
}

.detail-grid__v {
  font-size: 13px;
  color: var(--ta-text-primary);
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  word-break: break-all;
}

.detail-mono {
  font-family: monospace;
}

.detail-ellipsis {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
}

/* 计费指标卡 */
.detail-metrics {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}

.detail-metric {
  background: var(--ta-bg-secondary);
  border-radius: var(--ta-radius);
  padding: 10px 12px;
}

.detail-metric__label {
  font-size: 12px;
  color: var(--ta-text-tertiary);
}

.detail-metric__value {
  margin-top: 4px;
  font-size: 15px;
  font-weight: 600;
  color: var(--ta-text-primary);
}

/* 时间线：四节点等分，节点连线作为底轨 */
.detail-timeline {
  position: relative;
  display: flex;
}

.detail-timeline__track {
  position: absolute;
  top: 34px;
  left: 12.5%;
  right: 12.5%;
  height: 1px;
  background: var(--ta-border);
}

.detail-timeline__node {
  position: relative;
  flex: 1;
  min-width: 0;
  padding-top: 46px;
  text-align: center;
}

.detail-timeline__label {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  font-size: 12px;
  color: var(--ta-text-tertiary);
}

.detail-timeline__dot {
  position: absolute;
  top: 30px;
  left: 50%;
  width: 8px;
  height: 8px;
  margin-left: -4px;
  border-radius: 50%;
}

.detail-timeline__time {
  font-size: 12px;
  color: var(--ta-text-primary);
  font-family: monospace;
}

.detail-timeline__time.is-empty {
  color: var(--ta-text-tertiary);
}

.detail-durations {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
  margin-top: 10px;
  font-size: 12px;
  color: var(--ta-text-secondary);
}

.result-preview {
  background: var(--color-fill-1);
  border-radius: 6px;
  padding: 12px;
}

.result-image {
  display: block;
  max-width: 100%;
  border-radius: 6px;
  cursor: zoom-in;
}

.result-video {
  display: block;
  width: 100%;
  max-height: 400px;
  border-radius: 6px;
  background: #000;
}

.result-audio {
  display: block;
  width: 100%;
}

.result-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  margin-top: 8px;
  font-size: 12px;
}

.result-action {
  color: rgb(var(--arcoblue-6));
  cursor: pointer;
}

.result-link {
  color: rgb(var(--arcoblue-6));
  word-break: break-all;
}

@media (max-width: 767px) {
  .detail-grid,
  .detail-grid--wide {
    grid-template-columns: 68px minmax(0, 1fr);
  }
  .detail-metrics {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
