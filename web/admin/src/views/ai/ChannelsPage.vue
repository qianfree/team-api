<script setup lang="ts">
import { ref, reactive, computed, onMounted, onActivated, h } from 'vue'
import { useRouter } from 'vue-router'
import { Tag, Button, Space, Switch, Dropdown, Doption, Modal, Message, Radio, InputNumber, Select, Tooltip } from '@arco-design/web-vue'
import { IconInfoCircle, IconRefresh, IconDelete, IconSearch, IconDownload } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import request from '@/utils/request'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ChannelModelTestModal from '@/components/ChannelModelTestModal.vue'
import ChannelCreateModal from '@/components/ChannelCreateModal.vue'
import TableColumnSetting from '@/components/TableColumnSetting.vue'
import FilterBar, { type FilterChip } from '@/components/FilterBar.vue'
import { FilterItem } from '@/components/filter-grid'
import { useTableColumns } from '@/composables/useTableColumns'
import { useExport } from '@/composables/useExport'
import { hasPermission } from '@/utils/permission'
import { I18nT } from 'vue-i18n'
import { tr } from '@/i18n'
import { providerTypeOptions, providerTypeName, filterProviderOption } from '@/constants/channel'

const router = useRouter()
const message = Message

const providerTagColor: Record<number, string> = {
  1: 'green', 2: 'arcoblue', 3: 'orangered', 8: 'green', 15: 'arcoblue',
}

// === Channel List ===
const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })
const filterType = ref<number | string | null>(null)
const filterStatus = ref<string | null>(null)
const filterSearch = ref('')
const filterID = ref<number | null>(null)
const filterModel = ref('')
const filterBaseURL = ref('')
const filterDebug = ref<string | null>(null)

const statusOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('monitor.state.enabled'), value: 'active' }, { label: tr('monitor.state.disabled'), value: 'disabled' }, { label: tr('channel.status.testing'), value: 'testing' },
]

// 调试日志开关筛选：后端按 settings JSONB 的 debug_log_enabled 过滤，与统计口径一致
const debugOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('channel.status.opened'), value: 'true' }, { label: tr('channel.status.closed'), value: 'false' },
]

// 筛选下拉带「全部」项（值为空串， fetchData 空值跳过），与模型列表筛选约定一致
const typeFilterOptions = [{ label: tr('channel.status.all'), value: '' }, ...providerTypeOptions]
const breakerTagColor: Record<number, string> = { 0: 'green', 1: 'red', 2: 'orange' }
const breakerLabel: Record<number, string> = { 0: tr('channel.list.breakerNormal'), 1: tr('channel.list.breakerOpen'), 2: tr('channel.list.breakerHalfOpen') }

// 调度状态悬浮说明：渠道级熔断 / 半开探活 / 模型级熔断的语义区分。
function breakerTooltip(state: number, models: number): string {
  if (state === 1) return tr('channel.list.breakerTipOpen')
  if (state === 2) return tr('channel.list.breakerTipHalf')
  if (models > 0) return tr('channel.list.breakerTipModels', { count: String(models) })
  return tr('channel.list.breakerTipOk')
}

const tierLabel: Record<string, string> = { primary: tr('channel.tier.primary'), secondary: tr('channel.tier.secondary'), reserve: tr('channel.tier.reserve') }
const tierTagColor: Record<string, string> = { primary: 'arcoblue', secondary: 'orange', reserve: 'gray' }

function healthColor(score: number | null | undefined) {
  if (score === null || score === undefined) return '#94a3b8'
  if (score >= 80) return '#10b981'
  if (score >= 50) return '#f59e0b'
  return '#ef4444'
}

function openDetail(row: any) {
  router.push({ name: 'AdminChannelDetail', params: { id: row.id } })
}

// === 渠道模型快捷检测（不进详情页，弹窗内逐模型发起测试） ===
const showChannelTest = ref(false)
const testTarget = ref<any>(null)

function openChannelTest(row: any) {
  testTarget.value = row
  showChannelTest.value = true
}

const baseColumns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: tr('channel.list.colName'), dataIndex: 'name', width: 140 },
  {
    title: tr('monitor.col.type'), dataIndex: 'type', width: 140,
    render({ record }) {
      const label = providerTypeName[record.type] || `Unknown(${record.type})`
      // JS 任务插件渠道：类型下方标注绑定的插件 key（分发器按 plugin_key 绑定调度）
      if (record.type === 43) {
        const nodes = [h(Tag, { color: providerTagColor[record.type], size: 'small' }, () => label)]
        if (record.plugin_key) {
          nodes.push(h('span', {
            style: 'font-size:12px;color:var(--color-text-3);overflow:hidden;text-overflow:ellipsis;white-space:nowrap',
            title: record.plugin_key,
          }, record.plugin_key))
        } else {
          nodes.push(h('span', { style: 'font-size:12px;color:#e6532e' }, tr('channel.list.noPluginBound')))
        }
        return h('div', { style: 'display:flex;flex-direction:column;gap:2px;line-height:1.3' }, nodes)
      }
      return h(Tag, { color: providerTagColor[record.type], size: 'small' }, () => label)
    },
  },
  { title: 'Base URL', dataIndex: 'base_url', width: 250, ellipsis: true },
  {
    title: tr('channel.list.colTier'), dataIndex: 'tier', width: 120,
    render({ record }) {
      // 无编辑权限时只读展示
      if (!hasPermission('channel:edit')) {
        return h(Tag, { color: tierTagColor[record.tier] || 'gray', size: 'small' }, () => tierLabel[record.tier] || record.tier || '-')
      }
      return h(Select, {
        modelValue: record.tier,
        size: 'small',
        style: 'width: 108px',
        options: [
          { label: tr('channel.tier.primary'), value: 'primary' },
          { label: tr('channel.tier.secondary'), value: 'secondary' },
          { label: tr('channel.tier.reserve'), value: 'reserve' },
        ],
        'onUpdate:modelValue': (val: any) => { record.tier = val },
        onChange: (val: any) => saveTier(record, val),
      })
    },
  },
  {
    title: tr('channel.list.colWeight'), dataIndex: 'weight', width: 100,
    render({ record }) {
      // 无编辑权限时只读展示
      if (!hasPermission('channel:edit')) return h('span', {}, record.weight)
      return h(InputNumber, {
        modelValue: record.weight,
        min: 0,
        max: 100,
        size: 'small',
        disabled: record._saving,
        style: 'width: 84px',
        'onUpdate:modelValue': (val: number | undefined) => { record.weight = val ?? 0 },
        onChange: (val: number | undefined) => onWeightChange(record, val),
      })
    },
  },
  {
    title: tr('channel.list.colHealth'), dataIndex: 'health_score', width: 80,
    render({ record }) {
      if (record.health_score === null || record.health_score === undefined) return h('span', { style: 'color:var(--ta-text-tertiary)' }, 'N/A')
      const score = h('span', { style: { color: healthColor(record.health_score), fontWeight: 600 } }, record.health_score.toFixed(0))
      // 渠道分是各模型均值，单个模型全挂会被其余健康模型摊薄（10 健康 + 1 全挂 ≈ 90 分绿灯）。
      // 最差模型低于健康档时补一行提示，让"是哪个模型拖后腿"在列表页直接可见。
      // disabled / testing 渠道不在目录快照，无最差项数据。
      const worst = record.worst_model_score
      if (record.status !== 'active' || !record.worst_model || worst === null || worst === undefined || worst >= 80) {
        return score
      }
      return h('div', { style: 'display:flex; flex-direction:column; gap:2px; line-height:1.3' }, [
        score,
        h('span', {
          style: `color:${healthColor(worst)}; font-size:12px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap`,
          title: tr('channel.list.worstModelTitle', { model: record.worst_model, score: worst.toFixed(0) }),
        }, `⚠ ${record.worst_model} ${worst.toFixed(0)}`),
      ])
    },
  },
  {
    title: tr('channel.list.colBreaker'), dataIndex: 'breaker_state', width: 110,
    render({ record }) {
      // disabled / testing 渠道不在目录快照中，熔断状态无意义，置灰展示
      if (record.status !== 'active') {
        return h('span', { style: 'color:var(--ta-text-tertiary)' }, '—')
      }
      const state = record.breaker_state ?? 0
      const models = record.breaker_models ?? 0
      const tag = h(Tag, { color: breakerTagColor[state], size: 'small' }, () => breakerLabel[state])
      const badge = models > 0
        ? h('span', { style: 'font-size:12px;color:#f59e0b;margin-left:4px;font-weight:600' }, `${models}`)
        : null
      const trigger = h('span', { style: 'display:inline-flex;gap:4px;align-items:center;cursor:help' }, [tag, badge])
      const content = () => h('div', { style: 'line-height:1.8' }, [
        h('div', null, breakerTooltip(state, models)),
        (state === 1 || state === 2 || models > 0) && hasPermission('channel:edit')
          ? h('a', { style: 'color:#165dff;cursor:pointer', onClick: () => resetHealth(record) }, tr('channel.action.resetHealth'))
          : null,
      ])
      return h(Tooltip, null, { default: () => trigger, content })
    },
  },
  {
    // 启停独立成列：开关状态即渠道状态（active=开）。开关受控（modelValue 绑 record.status），
    // 点击只弹确认框，确认后由 toggleStatus 乐观更新驱动开关联动；取消则开关不动。
    title: tr('monitor.col.status'), dataIndex: 'status', width: 110,
    render({ record }) {
      const nodes = [
        h(Switch, {
          modelValue: record.status === 'active',
          size: 'small',
          loading: !!record._toggling,
          disabled: !hasPermission('channel:edit'),
          onChange: () => confirmAction(
            record.status === 'active' ? tr('channel.list.confirmDisable') : tr('channel.list.confirmEnable'),
            () => toggleStatus(record)),
        }),
      ]
      // testing 渠道开关为关，但语义是「测试中」而非「禁用」，补标签区分
      if (record.status === 'testing') {
        nodes.push(h(Tag, { color: 'orange', size: 'small' }, () => tr('channel.status.testing')))
      }
      return h('span', { style: 'display:inline-flex;align-items:center;gap:6px' }, nodes)
    },
  },
  {
    // 日常动作（检测/详情）常驻；低频/危险动作（重置健康度/删除）收进「更多」下拉，避免操作列撑爆换行
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 200, fixed: 'right',
    render({ record }) {
      // 破坏性写操作按权限点渲染（super_admin 在 hasPermission 内直接放行）。
      const moreItems = []
      if (hasPermission('channel:edit')) {
        moreItems.push(h(Doption, {
          onClick: () => confirmAction(tr('channel.list.confirmResetHealth'), () => resetHealth(record)),
        }, { icon: () => h(IconRefresh), default: () => tr('channel.action.resetHealth') }))
      }
      if (hasPermission('channel:delete')) {
        // 删除不可逆，在下拉里标红，避免顺手点到
        moreItems.push(h(Doption, {
          class: 'doption-danger',
          onClick: () => confirmAction(tr('channel.list.confirmDelete'), () => deleteChannel(record), true),
        }, { icon: () => h(IconDelete), default: () => tr('monitor.action.del') }))
      }
      const nodes = [
        h(Button, {
          size: 'small',
          onClick: () => openChannelTest(record),
        }, () => tr('channel.action.test')),
        h(Button, {
          size: 'small',
          type: 'primary',
          onClick: () => openDetail(record),
        }, () => tr('channel.action.detail')),
      ]
      if (moreItems.length) {
        // 文字按钮 + 悬停展开：日常视线焦点留在检测/详情，更多低频动作悬停即现
        nodes.push(h(Dropdown, { trigger: 'hover' }, {
          default: () => h(Button, { size: 'small', type: 'text' }, () => tr('channel.action.more')),
          content: () => moreItems,
        }))
      }
      return h(Space, { size: 4 }, () => nodes)
    },
  },
]

// === 表格设置（列显隐/顺序/宽度/密度，localStorage 持久化） ===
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
} = useTableColumns('admin_channels', baseColumns, {
  lockedKeys: ['actions'],
})

// === 渠道统计（表格工具栏展示：总数 / 启用数 / 调试日志开启数） ===
const channelStats = ref<{ total: number; active: number; debug_enabled: number } | null>(null)

async function fetchChannelStats() {
  try {
    const res: any = await request.get('/admin/channels/stats')
    channelStats.value = res.data?.data || null
  } catch {
    channelStats.value = null // 拉取失败回退占位文案，不打断列表
  }
}

async function fetchData() {
  loading.value = true
  try {
    const params: Record<string, any> = { page: pagination.current, page_size: pagination.pageSize }
    if (filterType.value) params.type = filterType.value
    if (filterStatus.value) params.status = filterStatus.value
    if (filterSearch.value) params.search = filterSearch.value
    if (filterID.value) params.id = filterID.value
    if (filterModel.value) params.model = filterModel.value
    if (filterBaseURL.value) params.base_url = filterBaseURL.value
    if (filterDebug.value) params.debug_log_enabled = filterDebug.value
    const res: any = await request.get('/admin/channels', { params })
    data.value = res.data?.data?.list || res.data?.list || []
    // 记录本次加载时已持久化的权重/层级，供行内编辑失败回滚
    data.value.forEach((r: any) => { r._savedWeight = r.weight; r._tierSaved = r.tier })
    pagination.total = res.data?.data?.total || res.data?.total || 0
  } catch {
    data.value = []; pagination.total = 0
  } finally { loading.value = false }
}

function handleFilter() { pagination.current = 1; fetchData() }

function resetFilters() {
  filterID.value = null
  filterType.value = null
  filterStatus.value = null
  filterModel.value = ''
  filterBaseURL.value = ''
  filterSearch.value = ''
  filterDebug.value = null
  handleFilter()
}

// 已生效的筛选条件胶囊（grid 模式按 FilterItem name 关联：收起态可见的条件不出胶囊，移动端显示全部）
const filterChips = computed<FilterChip[]>(() => {
  const chips: FilterChip[] = []
  if (filterID.value) {
    chips.push({
      key: 'id',
      label: tr('channel.list.chipId'),
      value: String(filterID.value),
      onRemove: () => { filterID.value = null; handleFilter() },
    })
  }
  if (filterType.value) {
    const opt = typeFilterOptions.find(o => o.value === filterType.value)
    chips.push({
      key: 'type',
      label: tr('monitor.col.type'),
      value: opt?.label || String(filterType.value),
      onRemove: () => { filterType.value = null; handleFilter() },
    })
  }
  if (filterStatus.value) {
    const opt = statusOptions.find(o => o.value === filterStatus.value)
    chips.push({
      key: 'status',
      label: tr('monitor.col.status'),
      value: opt?.label || filterStatus.value,
      onRemove: () => { filterStatus.value = null; handleFilter() },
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
  if (filterBaseURL.value) {
    chips.push({
      key: 'base_url',
      label: tr('channel.list.chipBaseUrl'),
      value: filterBaseURL.value,
      onRemove: () => { filterBaseURL.value = ''; handleFilter() },
    })
  }
  if (filterDebug.value) {
    chips.push({
      key: 'debug_log_enabled',
      label: tr('channel.list.chipDebug'),
      value: filterDebug.value === 'true' ? tr('channel.status.opened') : tr('channel.status.closed'),
      onRemove: () => { filterDebug.value = null; handleFilter() },
    })
  }
  return chips
})

// 浮层/移动端抽屉草稿：打开时快照，取消或点击外部时回滚（渠道名搜索常驻主行不进草稿）
function snapshotFilters() {
  return {
    id: filterID.value,
    type: filterType.value,
    status: filterStatus.value,
    model: filterModel.value,
    baseURL: filterBaseURL.value,
    debug: filterDebug.value,
  }
}
function restoreFilters(s: ReturnType<typeof snapshotFilters>) {
  filterID.value = s.id
  filterType.value = s.type
  filterStatus.value = s.status
  filterModel.value = s.model
  filterBaseURL.value = s.baseURL
  filterDebug.value = s.debug
}

// === Create Channel Modal（两步向导组件 ChannelCreateModal 承载） ===
const showModal = ref(false)

function openCreate() {
  showModal.value = true
}

// 创建成功：列表与统计（总数/启用数）都受影响，一并刷新
function handleCreated() {
  fetchData()
  fetchChannelStats()
}

async function deleteChannel(row: any) {
  try {
    await request.delete(`/admin/channels/${row.id}`)
    message.success(tr('channel.list.deleted'))
    fetchData()
    fetchChannelStats() // 删除影响总数/启用计数
  } catch { /* interceptor handles error toast */ }
}

// 重置渠道健康度：熔断复位 + 成功率恢复，渠道立即恢复被调度选择的能力。
async function resetHealth(row: any) {
  try {
    await request.post(`/admin/channels/${row.id}/reset-health`)
    message.success(tr('channel.list.healthReset'))
    fetchData()
  } catch { /* interceptor handles error toast */ }
}

/**
 * 下拉菜单 / 状态开关里的二次确认。
 *
 * 这些动作原先用 Popconfirm 包按钮，但 Popconfirm 依附于触发元素，放进下拉里会随菜单
 * 收起一起消失；开关自带状态也不适合包 Popconfirm。统一改用 Modal.confirm，与其他页面一致。
 */
function confirmAction(content: string, onOk: () => void, danger = false) {
  Modal.confirm({
    title: tr('channel.list.confirmTitle'),
    content,
    okText: tr('common.action.confirm'),
    cancelText: tr('common.action.cancel'),
    okButtonProps: danger ? { status: 'danger' } : undefined,
    onOk,
  })
}

// 快捷启用/禁用渠道：复用 PUT /admin/channels/{id}。
// status 为 active → 禁用；其它（disabled/testing）→ 启用为 active。
async function toggleStatus(record: any) {
  if (record._toggling) return
  const isActive = record.status === 'active'
  const nextStatus = isActive ? 'disabled' : 'active'
  const prevStatus = record.status
  record._toggling = true
  record.status = nextStatus // 乐观更新，状态 Tag 即刻变化
  try {
    await request.put(`/admin/channels/${record.id}`, {
      status: nextStatus,
    })
    message.success(nextStatus === 'active' ? tr('channel.list.enabledNow') : tr('channel.list.disabledNow'))
    fetchChannelStats() // 启停影响启用计数，同步刷新统计
  } catch {
    record.status = prevStatus // 失败回滚，错误提示由 request 拦截器统一处理
  } finally {
    record._toggling = false
  }
}

// === 行内编辑（权重 / 层级） ===
// 行内编辑复用 PUT /admin/channels/{id}，仅提交变更字段（其余字段留空不更新）。
const weightTimers = new Map<number, any>()

function onWeightChange(record: any, val: number | undefined) {
  if (val === undefined || val === null) {
    // 清空字段时取消待提交的防抖任务，避免误提交旧值
    const timer = weightTimers.get(record.id)
    if (timer) { clearTimeout(timer); weightTimers.delete(record.id) }
    return
  }
  const timer = weightTimers.get(record.id)
  if (timer) clearTimeout(timer)
  // 防抖：连续点击步进按钮或连续输入时，只提交最后一次值
  weightTimers.set(record.id, setTimeout(() => saveWeight(record, val), 350))
}

async function saveWeight(record: any, val: number) {
  if (record._saving || val === record._savedWeight) return
  const prev = record._savedWeight
  record._saving = true
  try {
    await request.put(`/admin/channels/${record.id}`, {
      weight: val,
    })
    record._savedWeight = val
    message.success(tr('channel.list.weightUpdated'))
  } catch {
    record.weight = prev // 失败回滚显示值
  } finally {
    record._saving = false
  }
}

async function saveTier(record: any, val: string) {
  if (!val || record._saving || val === record._tierSaved) return
  const prev = record._tierSaved
  record._saving = true
  try {
    await request.put(`/admin/channels/${record.id}`, {
      tier: val,
    })
    record._tierSaved = val
    message.success(tr('channel.list.tierUpdated'))
  } catch {
    record.tier = prev // 失败回滚
  } finally {
    record._saving = false
  }
}

// 统计是全量计数（不随筛选/翻页变化），只在挂载与增删改渠道后刷新，
// 不跟随列表拉取——翻页/筛选反复重发统计请求无意义
// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminChannels' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchData()
})

onMounted(() => {
  fetchData()
  fetchChannelStats()
})

// === OAuth ===
const showOAuthDialog = ref(false)
const oauthStep2 = ref(false)
const oauthLoading = ref(false)
const oauthForm = reactive({
  platform: 'claude' as string,
  auth_mode: 'browser' as string,
  scope: 'full' as string,
  oauth_type: 'code_assist' as string,
  session_key: '',
  code: '',
  state: '',
  session_id: '',
})

async function handleOAuthStart() {
  oauthLoading.value = true
  try {
    const res: any = await request.post('/admin/channels/oauth/auth-url', {
      platform: oauthForm.platform,
      auth_mode: oauthForm.auth_mode,
      scope: oauthForm.scope,
      oauth_type: oauthForm.oauth_type,
      session_key: oauthForm.session_key || undefined,
    })
    const data = res.data?.data || res.data
    if (data?.auth_url) {
      // 浏览器模式：打开授权链接，进入第二步
      oauthForm.session_id = data.session_id
      window.open(data.auth_url, '_blank')
      oauthForm.code = ''
      oauthForm.state = ''
      oauthStep2.value = true
    } else if (data?.key_id) {
      // Cookie 模式：已完成
      message.success(tr('channel.oauth.cookieSuccess'))
      showOAuthDialog.value = false
      fetchData()
    }
  } catch { /* interceptor handles error */ }
  finally { oauthLoading.value = false }
}

async function handleOAuthExchange() {
  if (!oauthForm.code) { message.warning(tr('channel.oauth.codeRequired')); return }
  oauthLoading.value = true
  try {
    await request.post('/admin/channels/oauth/exchange', {
      session_id: oauthForm.session_id,
      code: oauthForm.code,
      state: oauthForm.state || undefined,
    })
    message.success(tr('channel.oauth.success'))
    showOAuthDialog.value = false
    oauthStep2.value = false
    fetchData()
  } catch { /* interceptor handles error */ }
  finally { oauthLoading.value = false }
}

const showSchedulingGuide = ref(false)

const { exporting, exportFile } = useExport({
  url: '/admin/channels/export',
  getFilters: () => ({
    type: filterType.value,
    status: filterStatus.value,
    search: filterSearch.value,
    id: filterID.value,
    model: filterModel.value,
    base_url: filterBaseURL.value,
  }),
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.channels')" :description="$t('channel.list.desc')">
      <template #actions>
        <AButton type="primary" data-tour="channels-create" @click="openCreate">{{ $t('channel.list.create') }}</AButton>
        <AButton type="outline" status="success" @click="showOAuthDialog = true">{{ $t('channel.list.oauth') }}</AButton>
        <AButton type="text" @click="showSchedulingGuide = true">
          <template #icon><IconInfoCircle /></template>
          {{ $t('channel.list.dispatchGuide') }}
        </AButton>
      </template>
    </PageHeader>

    <!-- 调度说明弹窗 -->
    <AModal v-model:visible="showSchedulingGuide" :title="$t('channel.guide.title')" :width="680" :footer="false">
      <div class="scheduling-guide">
        <p class="guide-intro">{{ $t('channel.guide.intro') }}</p>

        <section class="guide-section">
          <div class="guide-title"><span class="guide-index">1</span>{{ $t('channel.guide.s1Title') }}</div>
          <p>{{ $t('channel.guide.s1Body') }}</p>
        </section>

        <section class="guide-section">
          <div class="guide-title"><span class="guide-index">2</span>{{ $t('channel.guide.s2Title') }}</div>
          <I18nT keypath="channel.guide.s2Body" tag="p" scope="global">
            <template #w0><code>{{ $t('channel.guide.weight0') }}</code></template>
          </I18nT>
        </section>

        <section class="guide-section">
          <div class="guide-title"><span class="guide-index">3</span>{{ $t('channel.guide.s3Title') }}</div>
          <p>{{ $t('channel.guide.s3Body') }}</p>
        </section>

        <section class="guide-section">
          <div class="guide-title"><span class="guide-index">4</span>{{ $t('channel.guide.s4Title') }}</div>
          <p>{{ $t('channel.guide.s4Body') }}</p>
        </section>

        <div class="guide-example">
          <div class="guide-example-title">{{ $t('channel.guide.exampleTitle') }}</div>
          <I18nT keypath="channel.guide.example1" tag="p" scope="global">
            <template #p100><code>{{ $t('channel.guide.prio100') }}</code></template>
            <template #p50><code>{{ $t('channel.guide.prio50') }}</code></template>
          </I18nT>
          <I18nT keypath="channel.guide.example2" tag="p" scope="global">
            <template #w70><code>{{ $t('channel.guide.weight70') }}</code></template>
            <template #w30><code>{{ $t('channel.guide.weight30') }}</code></template>
          </I18nT>
        </div>
      </div>
    </AModal>

    <!-- Filters -->
    <ACard :bordered="false" class="mb-3" :body-style="{ padding: '12px 16px' }">
      <FilterBar
        layout="grid"
        storage-key="admin-channels"
        :chips="filterChips"
        :has-active-filters="Boolean(filterSearch.trim())"
        :loading="loading"
        :snapshot="snapshotFilters"
        :restore="restoreFilters"
        @search="handleFilter"
        @reset="resetFilters"
      >
        <!-- 统一栅格：渠道名/类型/状态为高频（primary），ID/模型/地址跟随其后补满收起行 -->
        <template #default="{ apply }">
          <FilterItem primary name="search">
            <AInput
              v-model="filterSearch"
              :placeholder="$t('channel.list.searchPlaceholder')"
              allow-clear
              @keydown.enter="apply"
              @clear="apply"
            >
              <template #prefix>
                <IconSearch class="text-[var(--color-text-3)]" />
              </template>
            </AInput>
          </FilterItem>

          <FilterItem primary name="type">
            <ASelect
              v-model="filterType"
              :options="typeFilterOptions"
              :placeholder="$t('channel.status.all')"
              allow-clear
              allow-search
              :filter-option="filterProviderOption"
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterType }">{{ $t('monitor.col.type') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem primary name="status">
            <ASelect
              v-model="filterStatus"
              :options="statusOptions"
              :placeholder="$t('channel.status.all')"
              allow-clear
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterStatus }">{{ $t('monitor.col.status') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem name="id">
            <AInputNumber
              v-model="filterID"
              :placeholder="$t('channel.list.idPlaceholder')"
              :min="1"
              allow-clear
              @keydown.enter="apply"
              @change="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterID }">ID</span>
              </template>
            </AInputNumber>
          </FilterItem>

          <FilterItem name="model">
            <AInput
              v-model="filterModel"
              :placeholder="$t('channel.list.modelPlaceholder')"
              allow-clear
              @keydown.enter="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterModel }">{{ $t('monitor.col.model') }}</span>
              </template>
            </AInput>
          </FilterItem>

          <FilterItem name="base_url" :mobile-span="2">
            <AInput
              v-model="filterBaseURL"
              :placeholder="$t('channel.list.baseUrlPlaceholder')"
              allow-clear
              @keydown.enter="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterBaseURL }">{{ $t('channel.list.chipBaseUrl') }}</span>
              </template>
            </AInput>
          </FilterItem>

          <FilterItem name="debug">
            <ASelect
              v-model="filterDebug"
              :options="debugOptions"
              :placeholder="$t('channel.status.all')"
              allow-clear
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterDebug }">{{ $t('channel.list.chipDebug') }}</span>
              </template>
            </ASelect>
          </FilterItem>
        </template>
      </FilterBar>
    </ACard>

    <!-- Table -->
    <ACard :bordered="false" :body-style="{ padding: '8px 16px 14px' }">
      <div class="mb-2 flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-1)] pb-1.5">
        <I18nT
          v-if="channelStats"
          keypath="channel.list.stats"
          tag="span"
          class="text-xs text-[var(--color-text-3)]"
          scope="global"
        >
          <template #total><strong class="font-semibold text-[var(--color-text-1)]">{{ channelStats.total }}</strong></template>
          <template #active><strong class="font-semibold text-[var(--color-text-1)]">{{ channelStats.active }}</strong></template>
          <template #debug><strong class="font-semibold" :class="channelStats.debug_enabled > 0 ? 'text-[#f59e0b]' : 'text-[var(--color-text-1)]'">{{ channelStats.debug_enabled }}</strong></template>
        </I18nT>
        <span v-else class="text-xs text-[var(--color-text-3)]">{{ $t('channel.list.title') }}</span>
        <div class="flex items-center gap-0.5">
          <ADropdown trigger="hover">
            <AButton
              type="text"
              size="small"
              class="!h-6 !px-2 !text-xs !text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]"
              :loading="exporting"
            >
              <template #icon><IconDownload /></template>
              {{ $t('channel.action.export') }}
            </AButton>
            <template #content>
              <ADoption @click="exportFile('csv')">{{ $t('channel.list.exportCsv') }}</ADoption>
              <ADoption @click="exportFile('xlsx')">{{ $t('channel.list.exportExcel') }}</ADoption>
            </template>
          </ADropdown>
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
        row-key="id"
        :row-click="openDetail"
        card-title-key="name"
        card-subtitle-key="base_url"
        card-badge-key="tier"
        :card-fields="['type', 'status', 'health_score', 'breaker_state', 'weight']"
        @column-resize="setColumnWidth"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchData" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchData() }" />
      </div>
    </ACard>

    <!-- Create Channel Modal（两步向导：基本信息 + 高级配置） -->
    <ChannelCreateModal v-model:visible="showModal" @created="handleCreated" />

    <!-- 渠道模型检测弹窗（行「检测」按钮入口） -->
    <ChannelModelTestModal
      v-model:visible="showChannelTest"
      :channel-id="testTarget?.id ?? null"
      :channel-name="testTarget?.name"
    />

    <!-- OAuth Dialog -->
    <AModal v-model:visible="showOAuthDialog" :title="$t('channel.oauth.title')" :width="560" :footer="false" :mask-closable="false">
      <!-- Step 1: Choose platform & mode -->
      <div v-if="!oauthStep2">
        <AForm :model="oauthForm" layout="vertical">
          <AFormItem :label="$t('channel.oauth.platform')" required>
            <ARadioGroup v-model="oauthForm.platform">
              <Radio value="claude">Claude</Radio>
              <Radio value="openai">OpenAI</Radio>
              <Radio value="codex">Codex</Radio>
              <Radio value="gemini">Gemini</Radio>
            </ARadioGroup>
          </AFormItem>
          <AFormItem v-if="oauthForm.platform === 'claude'" :label="$t('channel.oauth.authMode')">
            <ARadioGroup v-model="oauthForm.auth_mode">
              <Radio value="browser">{{ $t('channel.oauth.modeBrowser') }}</Radio>
              <Radio value="cookie">{{ $t('channel.oauth.modeCookie') }}</Radio>
            </ARadioGroup>
          </AFormItem>
          <AFormItem v-if="oauthForm.auth_mode === 'cookie'" label="Session Key">
            <AInput v-model="oauthForm.session_key" type="textarea" :auto-size="{ minRows: 2 }" :placeholder="$t('channel.oauth.sessionKeyPlaceholder')" />
          </AFormItem>
          <AFormItem v-if="oauthForm.platform === 'claude'" :label="$t('channel.oauth.scope')">
            <ARadioGroup v-model="oauthForm.scope">
              <Radio value="full">{{ $t('channel.oauth.scopeFull') }}</Radio>
              <Radio value="inference">{{ $t('channel.oauth.scopeInference') }}</Radio>
            </ARadioGroup>
          </AFormItem>
          <AButton type="primary" :loading="oauthLoading" long @click="handleOAuthStart">
            {{ oauthForm.auth_mode === 'cookie' ? $t('channel.oauth.runCookie') : $t('channel.oauth.genUrl') }}
          </AButton>
        </AForm>
      </div>
      <!-- Step 2: Enter code -->
      <div v-else>
        <AAlert type="info" class="mb-4">{{ $t('channel.oauth.step2Alert') }}</AAlert>
        <AForm :model="oauthForm" layout="vertical">
          <AFormItem label="Authorization Code" required>
            <AInput v-model="oauthForm.code" :placeholder="$t('channel.oauth.codePlaceholder')" />
          </AFormItem>
          <AFormItem :label="$t('channel.oauth.stateLabel')">
            <AInput v-model="oauthForm.state" :placeholder="$t('channel.oauth.statePlaceholder')" />
          </AFormItem>
          <ASpace direction="vertical" fill class="w-full">
            <AButton type="primary" :loading="oauthLoading" long @click="handleOAuthExchange">{{ $t('channel.oauth.exchange') }}</AButton>
            <AButton long @click="oauthStep2 = false">{{ $t('channel.oauth.back') }}</AButton>
          </ASpace>
        </AForm>
      </div>
    </AModal>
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
.scheduling-guide {
  color: var(--color-text-1);
  font-size: 14px;
  line-height: 1.7;
}
.guide-intro {
  margin: 0 0 14px;
  color: var(--color-text-2);
}
.guide-section {
  margin-bottom: 14px;
}
.guide-title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
  font-weight: 600;
}
.guide-index {
  display: inline-flex;
  width: 22px;
  height: 22px;
  align-items: center;
  justify-content: center;
  flex: 0 0 22px;
  border-radius: 50%;
  color: rgb(var(--arcoblue-6));
  background: var(--color-primary-light-1);
  font-size: 12px;
}
.guide-section p,
.guide-example p {
  margin: 0;
}
.guide-example {
  padding: 14px 16px;
  border-radius: 6px;
  background: var(--color-fill-2);
}
.guide-example-title {
  margin-bottom: 6px;
  font-weight: 600;
}
.guide-example p + p {
  margin-top: 8px;
}
.scheduling-guide code {
  padding: 1px 4px;
  border-radius: 3px;
  color: rgb(var(--arcoblue-6));
  background: var(--color-primary-light-1);
}
</style>

<style>
/* 下拉里的危险动作：颜色是唯一的视觉区分，必须标出来。
   弹层由 Trigger teleport 到 body 下，页面 scoped 样式够不到，只能全局定义；
   hover 覆盖 Arco 自带的 .arco-dropdown-option:not(…disabled):hover 颜色回置。 */
.arco-dropdown-option.doption-danger,
.arco-dropdown-option.doption-danger:not(.arco-dropdown-option-disabled):hover {
  color: rgb(var(--red-6));
}
</style>
