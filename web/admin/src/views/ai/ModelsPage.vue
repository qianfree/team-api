<script setup lang="ts">
import { ref, reactive, computed, onMounted, onActivated, h } from 'vue'
import { useRouter } from 'vue-router'
import { I18nT } from 'vue-i18n'
import {
  Tag, Button, Space, Popconfirm, Message, Tooltip,
} from '@arco-design/web-vue'
import {
  IconPlus, IconUpload, IconDownload, IconSearch, IconCopy,
} from '@arco-design/web-vue/es/icon'
import type { TableColumnData, FormInstance } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import FilterBar, { type FilterChip } from '@/components/FilterBar.vue'
import { FilterItem } from '@/components/filter-grid'
import ModelPricingModal from '@/components/ModelPricingModal.vue'
import request from '@/utils/request'
import { capabilitySummary } from '@/utils/capability'
import { useExport } from '@/composables/useExport'
import { useTableColumns } from '@/composables/useTableColumns'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveDatePicker from '@/components/ResponsiveDatePicker.vue'
import TableColumnSetting from '@/components/TableColumnSetting.vue'
import { formatBilling } from '@/composables/useCurrency'
import { vendorOptions, filterVendorOption } from '@/constants/vendor'
import VendorLabel from '@/components/VendorLabel.vue'
import { modelCategoryOptions, modelCategoryLabelMap as categoryTagLabel } from '@/constants/modelCategory'
import { tr } from '@/i18n'

const loading = ref(false)
const data = ref<any[]>([])
const router = useRouter()
const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showPageSize: true,
  pageSizeOptions: [10, 20, 50],
})

const filterCategory = ref<string | null>(null)
const filterVendor = ref<string | null>(null)
const filterStatus = ref<string | null>(null)
const filterSearch = ref('')
const filterPricingStatus = ref<string | null>(null)
const filterRecommended = ref<string | null>(null)
const filterIsNew = ref<string | null>(null)

const pricingStatusOptions = [
  { label: tr('ai.common.all'), value: '' },
  { label: tr('ai.models.priced'), value: 'priced' },
  { label: tr('ai.models.unpriced'), value: 'unpriced' },
]

// 广场展示位筛选（值为 'true'/'false' 字符串，与后端布尔筛选约定一致）
const recommendedOptions = [
  { label: tr('ai.common.all'), value: '' },
  { label: tr('ai.models.inRecommended'), value: 'true' },
  { label: tr('ai.models.notInRecommended'), value: 'false' },
]

const isNewOptions = [
  { label: tr('ai.common.all'), value: '' },
  { label: tr('ai.models.inNew'), value: 'true' },
  { label: tr('ai.models.notInNew'), value: 'false' },
]

// 定价抽屉
const pricingDrawerVisible = ref(false)
const pricingDrawerModelId = ref<number | null>(null)
const pricingDrawerModelIdStr = ref('')

// 筛选下拉带「全部」项；表单分类单选用 categoryOptions.filter(o => o.value) 排除
const categoryOptions = [{ label: tr('ai.common.all'), value: '' }, ...modelCategoryOptions]

const vendorFilterOptions = [{ label: tr('ai.common.all'), value: '' }, ...vendorOptions]

const statusOptions = [
  { label: tr('ai.common.all'), value: '' },
  { label: tr('ai.models.statusActive'), value: 'active' },
  { label: tr('ai.models.statusDeprecated'), value: 'deprecated' },
  { label: tr('ai.models.statusOffline'), value: 'offline' },
]

const showModal = ref(false)
const modalTitle = ref(tr('ai.models.createTitle'))
const formRef = ref<FormInstance | null>(null)
const formLoading = ref(false)
const editingId = ref<number | null>(null)
const editingVersion = ref(0)

const form = reactive({
  model_id: '',
  model_name: '',
  category: 'chat',
  vendor: '',
  max_context_tokens: null as number | null,
  max_output_tokens: null as number | null,
  capabilities: {} as Record<string, boolean>,
  description: '',
  tags: [] as string[],
  status: 'active',
  sunset_date: '',
  replacement_model: '',
  // 模型广场展示位（运营配置）
  is_recommended: false,
  is_new: false,
  display_order: 0,
})

const fetchingInfo = ref(false)

const capabilityOptions = [
  { label: tr('ai.models.capVision'), value: 'vision' },
  { label: tr('ai.models.capFunctionCalling'), value: 'function_calling' },
  { label: tr('ai.models.capParallelFunctionCalling'), value: 'parallel_function_calling' },
  { label: tr('ai.models.capToolChoice'), value: 'tool_choice' },
  { label: tr('ai.models.capResponseSchema'), value: 'response_schema' },
  { label: tr('ai.models.capSystemMessages'), value: 'system_messages' },
  { label: tr('ai.models.capPromptCaching'), value: 'prompt_caching' },
  { label: tr('ai.models.capAudioInput'), value: 'audio_input' },
  { label: tr('ai.models.capAudioOutput'), value: 'audio_output' },
  { label: tr('ai.models.capPdfInput'), value: 'pdf_input' },
  { label: tr('ai.models.capEmbeddingImage'), value: 'embedding_image' },
  { label: tr('ai.models.capReasoning'), value: 'reasoning' },
  { label: tr('ai.models.capWebSearch'), value: 'web_search' },
]

async function fetchOfficialInfo() {
  const modelName = form.model_id?.trim()
  if (!modelName) {
    Message.warning(tr('ai.models.modelIdRequired'))
    return
  }
  fetchingInfo.value = true
  try {
    const res: any = await request.get('/admin/models/official-info', { params: { model_name: modelName } })
    const info = res.data?.data || res.data
    if (!info?.found) {
      if (info?.error) {
        Message.warning(tr('ai.models.officialRemoteFailed', { error: info.error }))
      } else {
        Message.warning(tr('ai.models.officialNotFound'))
      }
      return
    }
    if (info.max_context_tokens) form.max_context_tokens = info.max_context_tokens
    if (info.max_output_tokens) form.max_output_tokens = info.max_output_tokens
    if (info.capabilities) form.capabilities = { ...info.capabilities }
    Message.success(tr('ai.models.officialApplied'))
  } catch {
    Message.error(tr('ai.models.officialFetchFailed'))
  } finally {
    fetchingInfo.value = false
  }
}

const statusTagColor: Record<string, string | undefined> = {
  active: 'green',
  deprecated: 'orangered',
  offline: undefined,
}

const statusTagLabel: Record<string, string> = {
  active: tr('ai.models.statusActive'),
  deprecated: tr('ai.models.statusDeprecated'),
  offline: tr('ai.models.statusOffline'),
}

const pricingModeTagColor: Record<string, string> = {
  token: 'arcoblue',
  per_request: 'orangered',
  tiered: 'purple',
  per_second: 'green',
  special: 'orange',
  formula: 'cyan',
}

// ===== 移动端卡片自定义布局用的格式化（仅用于卡片插槽，不改动桌面端列 render）=====

// token 数紧凑格式化：128000 → 128K，1500000 → 1.5M，无值返回 '-'
function formatTokens(n: number | null | undefined): string {
  if (!n) return '-'
  if (n >= 1_000_000) {
    const m = n / 1_000_000
    return `${Number.isInteger(m) ? m : m.toFixed(1)}M`
  }
  if (n >= 1_000) return `${Math.round(n / 1000)}K`
  return String(n)
}

// 按秒模式基准单价：优先 "*" 兜底价，否则取矩阵最小正价（与定价弹窗 perSecondBasePrice 口径一致）
function perSecondBasePrice(row: any): number {
  const prices = Object.values(row.per_second_prices || {}).map((p) => Number(p) || 0).filter((p) => p > 0)
  if (prices.length === 0) return 0
  const wildcard = Number(row.per_second_prices?.['*']) || 0
  return wildcard > 0 ? wildcard : Math.min(...prices)
}

// 定价主文本：本位币 输入/输出、单价/次、单价/秒、未定价（bil 层定价直显）；
// special（特殊计费）按输出生成组件的每秒基准价展示；formula（表达式）无单一基准价，显示公式标记
function pricingMain(row: any): string {
  if (!row.pricing_mode) return tr('ai.models.unpriced')
  if (row.pricing_mode === 'per_request') {
    return `${formatBilling(row.per_request_price ?? 0, 4)}${tr('ai.models.perCall')}`
  }
  if (row.pricing_mode === 'per_second' || row.pricing_mode === 'special') {
    return `${formatBilling(perSecondBasePrice(row), 4)}${tr('ai.models.perSecondUnit')}`
  }
  if (row.pricing_mode === 'formula') {
    return tr('ai.models.byFormula')
  }
  return `${formatBilling(row.input_price ?? 0, 2)}/${formatBilling(row.output_price ?? 0, 2)}`
}

// 定价模式副文本：按量 / 按次 / 阶梯 / 按秒 / 特殊 / 表达式（未定价返回空串）
function pricingMode(row: any): string {
  const m: Record<string, string> = { token: tr('ai.models.modeToken'), per_request: tr('ai.models.modePerRequest'), tiered: tr('ai.models.modeTiered'), per_second: tr('ai.models.modePerSecond'), special: tr('ai.models.modeSpecial'), formula: tr('ai.models.modeFormula') }
  return row.pricing_mode ? (m[row.pricing_mode] || row.pricing_mode) : ''
}

// 可用渠道数量
function channelCount(row: any): number {
  return row.channels?.length ?? 0
}

// 可用渠道名摘要：前 2 个渠道名 + 其余数量，无则 '—'
function channelSummary(row: any): string {
  const ch = row.channels
  if (!ch || ch.length === 0) return '—'
  const names = ch.slice(0, 2).map((c: any) => c.channel_name).filter(Boolean)
  if (ch.length > 2) names.push(`+${ch.length - 2}`)
  return names.join('、') || '—'
}

// 点击复制模型标识（表格「模型名称」列与移动端卡片头部共用）
async function copyModelId(text?: string) {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    Message.success(tr('ai.models.modelIdCopied'))
  } catch {
    Message.error(tr('ai.common.copyFailed'))
  }
}

const baseColumns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  {
    title: tr('ai.models.colCategory'),
    dataIndex: 'category',
    width: 100,
    render({ record }) {
      return categoryTagLabel[record.category] || record.category
    },
  },
  {
    // 合并列：上行模型标识（点击复制），下行显示名（无则不展示）
    title: tr('ai.models.colName'),
    dataIndex: 'model_id',
    width: 240,
    render({ record }) {
      return h('div', { class: 'models-name-cell' }, [
        h('span', {
          class: 'models-name-id',
          title: tr('ai.models.copyTooltip'),
          onClick: () => copyModelId(record.model_id),
        }, [
          h('span', { class: 'models-name-id-text' }, record.model_id),
          h(IconCopy, { class: 'models-name-id-icon', size: 12 }),
        ]),
        record.model_name
          ? h('div', { class: 'models-name-sub' }, record.model_name)
          : null,
      ])
    },
  },
  {
    title: tr('ai.models.colVendor'),
    dataIndex: 'vendor',
    width: 110,
    render({ record }) {
      return h(VendorLabel, { vendor: record.vendor })
    },
  },
  {
    title: tr('ai.models.colPricing'),
    dataIndex: 'pricing',
    width: 180,
    render({ record }) {
      if (!record.pricing_mode) {
        return h(Tag, { color: 'orangered', size: 'small' }, () => tr('ai.models.unpriced'))
      }
      const modeLabel: Record<string, string> = { token: tr('ai.models.modeToken'), per_request: tr('ai.models.modePerRequest'), tiered: tr('ai.models.modeTiered'), per_second: tr('ai.models.modePerSecond'), special: tr('ai.models.modeSpecial'), formula: tr('ai.models.modeFormula') }
      const tags = [
        h(Tag, { color: pricingModeTagColor[record.pricing_mode] || 'gray', size: 'small' }, () => modeLabel[record.pricing_mode] || record.pricing_mode),
      ]
      if (record.pricing_mode === 'per_request') {
        tags.push(h('span', { style: 'font-size: 12px; color: var(--color-text-3); margin-left: 4px;' },
          `${formatBilling(record.per_request_price ?? 0, 4)}${tr('ai.models.perCall')}`))
      } else if (record.pricing_mode === 'per_second' || record.pricing_mode === 'special') {
        tags.push(h('span', { style: 'font-size: 12px; color: var(--color-text-3); margin-left: 4px;' },
          `${formatBilling(perSecondBasePrice(record), 4)}${tr('ai.models.perSecondUnit')}`))
      } else if (record.pricing_mode === 'formula') {
        tags.push(h('span', { style: 'font-size: 12px; color: var(--color-text-3); margin-left: 4px;' }, tr('ai.models.byFormula')))
      } else {
        tags.push(h('span', { style: 'font-size: 12px; color: var(--color-text-3); margin-left: 4px;' },
          `${formatBilling(record.input_price ?? 0, 2)}/${formatBilling(record.output_price ?? 0, 2)}`))
      }
      return h('span', { style: 'display: inline-flex; gap: 4px; align-items: center;' }, tags)
    },
  },
  {
    // 渠道名逐个用普通 Tag 展示，默认 2 个，超出部分 +N，悬停显示全部。
    // 单渠道覆盖时标橙提示（渠道故障即模型不可用）；携带渠道能力声明并集摘要（悬停看全文）
    title: tr('ai.models.colChannels'),
    dataIndex: 'channels',
    width: 220,
    render({ record }) {
      const channels = record.channels
      if (!channels || channels.length === 0) {
        return h('span', { style: 'color:var(--color-text-4);font-size:12px' }, '—')
      }
      const tags = channels.slice(0, 2).map((c: any) =>
        h(Tag, { size: 'small' }, () => c.channel_name))
      if (channels.length > 2) {
        tags.push(h(Tag, { size: 'small' }, () => `+${channels.length - 2}`))
      }
      if (channels.length === 1) {
        tags.push(h(Tag, { size: 'small', color: 'orange', title: tr('ai.models.singleChannelTitle') }, () => tr('ai.models.singleChannelTag')))
      }
      const unionSummary = capabilitySummary(record.capability_union)
      if (unionSummary) {
        tags.push(h(Tag, {
          size: 'small',
          color: 'arcoblue',
          title: tr('ai.models.capabilityUnionTitle', { summary: unionSummary }),
        }, () => tr('ai.models.specTag')))
      }
      const trigger = h('span', { style: 'display:inline-flex;flex-wrap:wrap;gap:4px' }, tags)
      if (channels.length <= 2) return trigger
      const tooltip = h('div', { style: 'display:flex;flex-direction:column;gap:4px;max-width:360px' },
        channels.map((c: any) => h(Tag, { size: 'small' }, () => c.channel_name)))
      return h(Tooltip, null, { default: () => trigger, content: () => tooltip })
    },
  },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'status',
    width: 100,
    render({ record }) {
      const tags = [
        h(Tag, { color: statusTagColor[record.status], size: 'small' }, () => statusTagLabel[record.status] || record.status),
      ]
      if (record.status === 'deprecated' && record.sunset_date) {
        tags.push(h(Tag, { color: 'red', size: 'small' }, () => tr('ai.models.offlineAt', { date: record.sunset_date })))
      }
      return h('span', { style: 'display: inline-flex; gap: 4px; align-items: center;' }, tags)
    },
  },
  { title: tr('ai.models.colUpdatedAt'), dataIndex: 'updated_at', width: 180 },
  {
    title: tr('monitor.col.actions'),
    dataIndex: 'actions',
    width: 200,
    fixed: 'right',
    render({ record }) {
      return h(Space, { size: 4 }, () => [
        h(Button, { size: 'small', onClick: () => openEdit(record) }, () => tr('monitor.action.edit')),
        h(Button, { size: 'small', type: 'outline', onClick: () => openPricingDrawer(record) }, () => tr('ai.models.colPricing')),
        h(Popconfirm, {
          content: tr('ai.models.confirmDelete'),
          onOk: () => deleteModel(record),
        }, () => h(Button, { size: 'small', status: 'danger' }, () => tr('monitor.action.del'))),
      ])
    },
  },
]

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
} = useTableColumns('admin_models', baseColumns, {
  lockedKeys: ['actions'],
  extraWidth: 48,
})

async function fetchData() {
  loading.value = true
  try {
    const params: Record<string, any> = {
      page: pagination.current,
      page_size: pagination.pageSize,
    }
    if (filterCategory.value) params.category = filterCategory.value
    if (filterVendor.value) params.vendor = filterVendor.value
    if (filterStatus.value) params.status = filterStatus.value
    if (filterSearch.value) params.search = filterSearch.value
    if (filterPricingStatus.value) params.pricing_status = filterPricingStatus.value
    if (filterRecommended.value) params.is_recommended = filterRecommended.value
    if (filterIsNew.value) params.is_new = filterIsNew.value

    const res: any = await request.get('/admin/models', { params })
    data.value = res.data?.data?.list || res.data?.list || []
    pagination.total = res.data?.data?.total || res.data?.total || 0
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

function resetFilters() {
  filterCategory.value = null
  filterVendor.value = null
  filterStatus.value = null
  filterPricingStatus.value = null
  filterRecommended.value = null
  filterIsNew.value = null
  filterSearch.value = ''
  handleFilter()
}

// 已生效的筛选条件胶囊（grid 模式按 FilterItem name 关联：收起态可见的条件不出胶囊，移动端显示全部）
const filterChips = computed<FilterChip[]>(() => {
  const chips: FilterChip[] = []
  if (filterCategory.value) {
    const opt = categoryOptions.find(o => o.value === filterCategory.value)
    chips.push({
      key: 'category',
      label: tr('ai.models.colCategory'),
      value: opt?.label || filterCategory.value,
      onRemove: () => { filterCategory.value = null; handleFilter() },
    })
  }
  if (filterVendor.value) {
    const opt = vendorFilterOptions.find(o => o.value === filterVendor.value)
    chips.push({
      key: 'vendor',
      label: tr('ai.models.colVendor'),
      value: opt?.label || filterVendor.value,
      onRemove: () => { filterVendor.value = null; handleFilter() },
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
  if (filterPricingStatus.value) {
    const opt = pricingStatusOptions.find(o => o.value === filterPricingStatus.value)
    chips.push({
      key: 'pricing',
      label: tr('ai.models.chipPricingStatus'),
      value: opt?.label || filterPricingStatus.value,
      onRemove: () => { filterPricingStatus.value = null; handleFilter() },
    })
  }
  if (filterRecommended.value) {
    const opt = recommendedOptions.find(o => o.value === filterRecommended.value)
    chips.push({
      key: 'recommended',
      label: tr('ai.models.chipRecommended'),
      value: opt?.label || filterRecommended.value,
      onRemove: () => { filterRecommended.value = null; handleFilter() },
    })
  }
  if (filterIsNew.value) {
    const opt = isNewOptions.find(o => o.value === filterIsNew.value)
    chips.push({
      key: 'is_new',
      label: tr('ai.models.chipNew'),
      value: opt?.label || filterIsNew.value,
      onRemove: () => { filterIsNew.value = null; handleFilter() },
    })
  }
  return chips
})

// 浮层/移动端抽屉草稿：打开时快照，取消或点击外部时回滚
function snapshotFilters() {
  return {
    category: filterCategory.value,
    vendor: filterVendor.value,
    status: filterStatus.value,
    pricingStatus: filterPricingStatus.value,
    recommended: filterRecommended.value,
    isNew: filterIsNew.value,
  }
}
function restoreFilters(s: ReturnType<typeof snapshotFilters>) {
  filterCategory.value = s.category
  filterVendor.value = s.vendor
  filterStatus.value = s.status
  filterPricingStatus.value = s.pricingStatus
  filterRecommended.value = s.recommended
  filterIsNew.value = s.isNew
}

function openCreate() {
  modalTitle.value = tr('ai.models.createTitle')
  editingId.value = null
  editingVersion.value = 0
  form.model_id = ''
  form.model_name = ''
  form.category = 'chat'
  form.vendor = ''
  form.max_context_tokens = null
  form.max_output_tokens = null
  form.capabilities = {}
  form.description = ''
  form.tags = []
  form.status = 'active'
  form.sunset_date = ''
  form.replacement_model = ''
  form.is_recommended = false
  form.is_new = false
  form.display_order = 0
  showModal.value = true
}

function openEdit(row: any) {
  modalTitle.value = tr('ai.models.editTitle')
  editingId.value = row.id
  editingVersion.value = row.version || 0
  form.model_id = row.model_id
  form.model_name = row.model_name || ''
  form.category = row.category
  form.vendor = row.vendor || ''
  form.max_context_tokens = row.max_context_tokens || null
  form.max_output_tokens = row.max_output_tokens || null
  form.capabilities = row.capabilities || {}
  form.description = row.description || ''
  form.tags = row.tags || []
  form.status = row.status
  form.sunset_date = row.sunset_date || ''
  form.replacement_model = row.replacement_model || ''
  form.is_recommended = !!row.is_recommended
  form.is_new = !!row.is_new
  form.display_order = row.display_order || 0
  showModal.value = true
}

async function handleSubmit(done: () => void) {
  try {
    const errors = await formRef.value?.validate()
    if (errors) return
  } catch {
    return
  }

  formLoading.value = true
  try {
    const payload: any = { ...form }
    payload.max_context_tokens = form.max_context_tokens ?? 0
    payload.max_output_tokens = form.max_output_tokens ?? 0
    if (editingId.value) {
      payload.version = editingVersion.value
      await request.put(`/admin/models/${editingId.value}`, payload)
      Message.success(tr('ai.common.updated'))
    } else {
      await request.post('/admin/models', payload)
      Message.success(tr('ai.common.created'))
    }
    done()
    fetchData()
  } catch {
    return false
  } finally {
    formLoading.value = false
  }
}

async function deleteModel(row: any) {
  try {
    await request.delete(`/admin/models/${row.id}`)
    Message.success(tr('ai.common.deleted'))
    fetchData()
  } catch {
    // error handled by interceptor
  }
}

function openPricingDrawer(record: any) {
  pricingDrawerModelId.value = record.id
  pricingDrawerModelIdStr.value = record.model_id
  pricingDrawerVisible.value = true
}

function onPricingSaved() {
  pricingDrawerVisible.value = false
  fetchData()
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminModels' })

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
})

const { exporting, exportFile } = useExport({
  url: '/admin/models/export',
  getFilters: () => ({
    category: filterCategory.value,
    vendor: filterVendor.value,
    status: filterStatus.value,
    search: filterSearch.value,
  }),
})

// ===== 模型导入导出 =====

const selectedRowKeys = ref<number[]>([])
const exportingJson = ref(false)

function handleSelectionChange(keys: number[]) {
  selectedRowKeys.value = keys
}

async function exportJson() {
  if (selectedRowKeys.value.length === 0) {
    Message.warning(tr('ai.models.exportSelectRequired'))
    return
  }
  // 获取选中行的 model_id
  const modelIds = data.value
    .filter((row: any) => selectedRowKeys.value.includes(row.id))
    .map((row: any) => row.model_id)

  if (modelIds.length === 0) {
    Message.warning(tr('ai.models.exportSelectRequired'))
    return
  }

  exportingJson.value = true
  try {
    const res: any = await request.post('/admin/models/export-json',
      { model_ids: modelIds },
      { responseType: 'blob', timeout: 300000 },
    )
    const blob = res.data instanceof Blob ? res.data : new Blob([res.data], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    const disposition = res.headers?.['content-disposition'] || ''
    const match = disposition.match(/filename\*=UTF-8''(.+)/)
    a.download = match ? decodeURIComponent(match[1]) : 'models.json'
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
    Message.success(tr('ai.models.exportedCount', { count: modelIds.length }))
  } catch {
    // error handled by interceptor
  } finally {
    exportingJson.value = false
  }
}

// 导入相关
const showImportModal = ref(false)
const importPreviewData = ref<any[]>([])
const importPreviewing = ref(false)
const importing = ref(false)
const importSelectedKeys = ref<string[]>([])
const importConflictActions = ref<Record<string, string>>({})

const importColumns: TableColumnData[] = [
  {
    title: tr('ai.models.colModelId'),
    dataIndex: 'model_id',
    width: 180,
    ellipsis: true,
  },
  {
    title: tr('ai.models.colDisplayName'),
    dataIndex: 'model_name',
    width: 160,
    ellipsis: true,
  },
  {
    title: tr('ai.models.colCategory'),
    dataIndex: 'category',
    width: 80,
    render({ record }) {
      return categoryTagLabel[record.category] || record.category
    },
  },
  {
    title: tr('ai.models.colVendor'),
    dataIndex: 'vendor',
    width: 100,
    render({ record }) {
      return h(VendorLabel, { vendor: record.vendor })
    },
  },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'status',
    width: 80,
  },
  {
    title: tr('ai.models.colConflict'),
    dataIndex: 'conflict',
    width: 100,
    render({ record }) {
      if (record.conflict === 'exists') {
        return h(Tag, { color: 'orangered', size: 'small' }, () => tr('ai.models.conflictExists'))
      }
      return h(Tag, { color: 'green', size: 'small' }, () => tr('ai.models.conflictNew'))
    },
  },
  {
    title: tr('ai.models.colConflictAction'),
    dataIndex: 'conflict_action',
    width: 120,
    render({ record }: any) {
      if (record.conflict !== 'exists') return null
      return h('select', {
        value: importConflictActions.value[record.model_id] || 'skip',
        onChange: (e: Event) => {
          importConflictActions.value[record.model_id] = (e.target as HTMLSelectElement).value
        },
        style: 'width: 100%; padding: 2px 8px; border: 1px solid var(--color-border); border-radius: 4px; font-size: 13px; background: var(--color-bg-2); color: var(--color-text-1);',
      }, [
        h('option', { value: 'skip' }, tr('ai.models.conflictSkip')),
        h('option', { value: 'overwrite' }, tr('ai.models.conflictOverwrite')),
      ])
    },
  },
]

function openImportModal() {
  importPreviewData.value = []
  importSelectedKeys.value = []
  importConflictActions.value = {}
  showImportModal.value = true
}

async function handleImportUpload(fileItemList: any[], fileItem: any) {
  // Arco Design Vue @change 回调参数: (fileItemList: FileItem[], fileItem: FileItem)
  // fileItem.file 才是浏览器原生 File 对象
  console.log('[ModelImport] @change triggered', {
    fileListLen: fileItemList?.length,
    fileItem,
    rawFile: fileItem?.file,
  })

  const file = fileItem?.file
  if (!file) {
    console.warn('[ModelImport] no native File object, fileItem =', fileItem)
    return
  }

  console.log('[ModelImport] uploading preview, file:', file.name, file.size, 'bytes')
  importPreviewing.value = true
  try {
    const formData = new FormData()
    formData.append('file', file)
    const res: any = await request.post('/admin/models/import-preview', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 30000,
    })
    console.log('[ModelImport] preview response:', res)
    const models = res.data?.data?.models || res.data?.models || []
    console.log('[ModelImport] parsed models:', models.length)
    importPreviewData.value = models
    // 默认全选
    importSelectedKeys.value = models.map((m: any) => m.model_id)
    // 冲突模型默认跳过
    for (const m of models) {
      if (m.conflict === 'exists') {
        importConflictActions.value[m.model_id] = 'skip'
      }
    }
  } catch (err) {
    console.error('[ModelImport] preview failed:', err)
    // error handled by interceptor
  } finally {
    importPreviewing.value = false
  }
}

async function confirmImport() {
  const selectedModels = importPreviewData.value
    .filter((m: any) => importSelectedKeys.value.includes(m.model_id))
    .map((m: any) => ({
      ...m,
      conflict_action: m.conflict === 'exists'
        ? (importConflictActions.value[m.model_id] || 'skip')
        : 'skip',
    }))

  console.log('[ModelImport] confirm import, selected models:', selectedModels.length, selectedModels.map((m: any) => m.model_id))

  if (selectedModels.length === 0) {
    Message.warning(tr('ai.models.importSelectRequired'))
    return
  }

  importing.value = true
  try {
    const res: any = await request.post('/admin/models/import', { models: selectedModels })
    console.log('[ModelImport] import response:', res)
    const result = res.data?.data || res.data
    Message.success(tr('ai.models.importDone', { imported: result.imported, skipped: result.skipped }))
    if (result.errors?.length) {
      Message.warning(result.errors.join('; '))
    }
    showImportModal.value = false
    fetchData()
  } catch (err) {
    console.error('[ModelImport] import failed:', err)
    // error handled by interceptor
  } finally {
    importing.value = false
  }
}

function resetImport() {
  importPreviewData.value = []
  importSelectedKeys.value = []
  importConflictActions.value = {}
}
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.models')" :description="$t('ai.models.description')">
      <template #actions>
        <AButton type="primary" data-tour="models-create" @click="openCreate">
          <template #icon><IconPlus /></template>
          {{ $t('ai.models.create') }}
        </AButton>
        <AButton type="outline" @click="openImportModal">
          <template #icon><IconUpload /></template>
          {{ $t('ai.models.importConfig') }}
        </AButton>
        <ADivider direction="vertical" class="!mx-1" />
        <AButton
          type="text"
          class="!text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]"
          @click="router.push({ name: 'AdminModelToolPricing' })"
        >
          {{ $t('ai.models.toolPricingButton') }}
        </AButton>
      </template>
    </PageHeader>

    <!-- Filters -->
    <ACard :bordered="false" class="mb-3" :body-style="{ padding: '12px 16px' }">
      <FilterBar
        layout="grid"
        storage-key="admin-models"
        :chips="filterChips"
        :has-active-filters="Boolean(filterSearch.trim())"
        :loading="loading"
        :snapshot="snapshotFilters"
        :restore="restoreFilters"
        @search="handleFilter"
        @reset="resetFilters"
      >
        <!-- 统一栅格：搜索/分类/厂商/状态为高频（primary），定价与广场展示位跟随其后补满收起行 -->
        <template #default="{ apply }">
          <FilterItem primary name="search">
            <AInput
              v-model="filterSearch"
              :placeholder="$t('ai.models.searchPlaceholder')"
              allow-clear
              @keydown.enter="apply"
              @clear="apply"
            >
              <template #prefix>
                <IconSearch class="text-[var(--color-text-3)]" />
              </template>
            </AInput>
          </FilterItem>

          <FilterItem primary name="category">
            <ASelect
              v-model="filterCategory"
              :options="categoryOptions"
              :placeholder="$t('ai.common.all')"
              allow-clear
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterCategory }">{{ $t('ai.models.colCategory') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem primary name="vendor">
            <ASelect
              v-model="filterVendor"
              :options="vendorFilterOptions"
              :placeholder="$t('ai.common.all')"
              allow-clear
              allow-search
              :filter-option="filterVendorOption"
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterVendor }">{{ $t('ai.models.colVendor') }}</span>
              </template>
              <!-- 选项/选中值均带厂商 Logo（VendorLabel 渲染品牌图标+名称）；「全部」为空值走纯文本 -->
              <template #label="{ data }">
                <VendorLabel v-if="data && data.value" :vendor="data.value" />
                <span v-else-if="data">{{ data.label }}</span>
              </template>
              <template #option="{ data }">
                <VendorLabel v-if="data && data.value" :vendor="data.value" />
                <span v-else>{{ data.label }}</span>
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

          <FilterItem name="pricing">
            <ASelect
              v-model="filterPricingStatus"
              :options="pricingStatusOptions"
              :placeholder="$t('ai.common.all')"
              allow-clear
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterPricingStatus }">{{ $t('ai.models.colPricing') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem name="recommended">
            <ASelect
              v-model="filterRecommended"
              :options="recommendedOptions"
              :placeholder="$t('ai.common.all')"
              allow-clear
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterRecommended }">{{ $t('ai.models.prefixRecommended') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem name="is_new">
            <ASelect
              v-model="filterIsNew"
              :options="isNewOptions"
              :placeholder="$t('ai.common.all')"
              allow-clear
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filterIsNew }">{{ $t('ai.models.prefixNew') }}</span>
              </template>
            </ASelect>
          </FilterItem>
        </template>
      </FilterBar>
    </ACard>

    <!-- Table -->
    <ACard :bordered="false" :body-style="{ padding: '8px 16px 14px' }">
      <div class="mb-2 flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-1)] pb-1.5">
        <span class="text-xs text-[var(--color-text-3)]">
          <I18nT keypath="ai.models.selectedCount" tag="span" scope="global">
            <template #count><strong class="font-semibold text-[var(--color-text-1)]">{{ selectedRowKeys.length }}</strong></template>
          </I18nT>
        </span>
        <div class="flex items-center gap-0.5">
          <AButton
            type="text"
            size="small"
            class="!h-6 !px-2 !text-xs !text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]"
            :disabled="selectedRowKeys.length === 0"
            :loading="exportingJson"
            @click="exportJson"
          >
            <template #icon><IconDownload /></template>
            {{ $t('ai.models.exportConfig') }}{{ selectedRowKeys.length > 0 ? ` (${selectedRowKeys.length})` : '' }}
          </AButton>
          <ADropdown trigger="hover">
            <AButton
              type="text"
              size="small"
              class="!h-6 !px-2 !text-xs !text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]"
              :loading="exporting"
            >
              <template #icon><IconDownload /></template>
              {{ $t('ai.models.exportReport') }}
            </AButton>
            <template #content>
              <ADoption @click="exportFile('csv')">{{ $t('ai.models.exportCsv') }}</ADoption>
              <ADoption @click="exportFile('xlsx')">{{ $t('ai.models.exportExcel') }}</ADoption>
            </template>
          </ADropdown>
          <TableColumnSetting
            button-type="text"
            button-size="mini"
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
        :row-selection="{ type: 'checkbox', showCheckedAll: true }"
        :selected-keys="selectedRowKeys"
        :card-fields="[]"
        @selection-change="handleSelectionChange"
        @column-resize="setColumnWidth"
      >
        <!-- 卡片头部：模型名称（上行标识点击复制、下行显示名）+ 状态 -->
        <template #card-header="{ row }">
          <div class="flex items-center justify-between gap-3">
            <div class="min-w-0 flex-1">
              <div
                class="cursor-pointer truncate font-mono text-base font-semibold text-[var(--color-text-1)] hover:text-[rgb(var(--primary-6))]"
                :title="$t('ai.models.copyTooltip')"
                @click="copyModelId(row.model_id)"
              >
                {{ row.model_id }}
              </div>
              <div v-if="row.model_name" class="mt-0.5 truncate text-xs text-[var(--color-text-3)]">
                {{ row.model_name }}
              </div>
            </div>
            <div class="flex flex-shrink-0 items-center">
              <Tag :color="statusTagColor[row.status]" size="small">
                {{ statusTagLabel[row.status] || row.status }}
              </Tag>
            </div>
          </div>
        </template>

        <!-- 卡片正文：定价/上下文指标块 + 可用渠道 -->
        <template #card-extra="{ row }">
          <div class="mt-3 grid grid-cols-2 gap-2">
            <div class="rounded-lg bg-[var(--color-fill-2)] px-3 py-2">
              <div class="text-xs text-[var(--color-text-3)]">{{ $t('ai.models.colPricing') }}</div>
              <div
                class="mt-0.5 text-sm font-semibold"
                :class="row.pricing_mode ? 'text-[var(--color-text-1)]' : 'text-[var(--color-danger-6)]'"
              >
                {{ pricingMain(row) }}
              </div>
              <div v-if="pricingMode(row)" class="text-xs text-[var(--color-text-3)]">
                {{ pricingMode(row) }}
              </div>
            </div>
            <div class="rounded-lg bg-[var(--color-fill-2)] px-3 py-2">
              <div class="text-xs text-[var(--color-text-3)]">{{ $t('ai.models.cardContext') }}</div>
              <div class="mt-0.5 text-sm font-semibold text-[var(--color-text-1)]">
                {{ formatTokens(row.max_context_tokens) }}
              </div>
              <div v-if="row.max_output_tokens" class="text-xs text-[var(--color-text-3)]">
                {{ $t('ai.models.cardOutput', { tokens: formatTokens(row.max_output_tokens) }) }}
              </div>
            </div>
          </div>
          <div class="mt-2 flex items-center justify-between gap-2 text-xs">
            <span class="text-[var(--color-text-3)]">{{ $t('ai.models.colChannels') }}</span>
            <span
              class="truncate"
              :class="channelCount(row) ? 'text-[var(--color-text-2)]' : 'text-[var(--color-text-4)]'"
            >
              {{ channelSummary(row) }}
            </span>
          </div>
        </template>
      </ResponsiveTable>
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

    <!-- Create/Edit Modal -->
    <AModal
      v-model:visible="showModal"
      :title="modalTitle"
      :mask-closable="false"
      :width="720"
      modal-class="model-edit-modal"
      :on-before-ok="handleSubmit"
      :ok-loading="formLoading"
    >
      <AForm ref="formRef" :model="form" :auto-label-width="true" layout="vertical">
        <!-- 首行：分类单选（分段按钮式），等宽铺满整行 -->
        <AFormItem field="category" :label="$t('ai.models.colCategory')" :rules="[{ required: true, message: $t('ai.models.categoryRequired') }]">
          <ARadioGroup v-model="form.category" type="button" class="cat-seg">
            <ARadio v-for="opt in categoryOptions.filter(o => o.value)" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </ARadio>
          </ARadioGroup>
        </AFormItem>
        <!-- 第二行：模型标识 / 显示名称 -->
        <div class="grid grid-cols-1 md:grid-cols-2 gap-x-4">
          <AFormItem field="model_id" :label="$t('ai.models.colModelId')" :rules="[{ required: true, message: $t('ai.models.modelIdFieldRequired') }]">
            <AInput v-model="form.model_id" placeholder="gpt-4o" :disabled="!!editingId" />
          </AFormItem>
          <AFormItem :label="$t('ai.models.formDisplayName')">
            <AInput v-model="form.model_name" placeholder="GPT-4o" />
          </AFormItem>
        </div>
        <!-- 第三行：厂商 / 状态 / 官方数据 -->
        <div class="grid grid-cols-1 md:grid-cols-3 gap-x-4">
          <AFormItem :label="$t('ai.models.colVendor')">
            <ASelect
              v-model="form.vendor"
              :options="[{ label: $t('ai.models.vendorUncategorized'), value: '' }, ...vendorOptions]"
              :placeholder="$t('ai.models.vendorPlaceholder')"
              allow-search
              :filter-option="filterVendorOption"
            >
              <!-- 选项/选中值均带厂商 Logo；「未分类」为空值走纯文本 -->
              <template #label="{ data }">
                <VendorLabel v-if="data && data.value" :vendor="data.value" />
                <span v-else-if="data">{{ data.label }}</span>
              </template>
              <template #option="{ data }">
                <VendorLabel v-if="data && data.value" :vendor="data.value" />
                <span v-else>{{ data.label }}</span>
              </template>
            </ASelect>
          </AFormItem>
          <AFormItem :label="$t('monitor.col.status')">
            <ASelect v-model="form.status" :options="statusOptions.filter(o => o.value)" />
          </AFormItem>
          <AFormItem :label="$t('ai.models.officialInfo')">
            <AButton type="outline" :loading="fetchingInfo" long @click="fetchOfficialInfo">
              {{ $t('ai.models.fetchOfficial') }}
            </AButton>
          </AFormItem>
        </div>
        <!-- 第四行：最大上下文 / 最大输出 / 标签 -->
        <div class="grid grid-cols-1 md:grid-cols-3 gap-x-4">
          <AFormItem :label="$t('ai.models.maxContext')">
            <AInputNumber v-model="form.max_context_tokens" :min="0" :placeholder="$t('ai.models.maxContextPlaceholder')" class="w-full" />
          </AFormItem>
          <AFormItem :label="$t('ai.models.maxOutput')">
            <AInputNumber v-model="form.max_output_tokens" :min="0" :placeholder="$t('ai.models.maxOutputPlaceholder')" class="w-full" />
          </AFormItem>
          <AFormItem :label="$t('ai.models.tagsLabel')">
            <AInputTag v-model="form.tags" :placeholder="$t('ai.models.tagsPlaceholder')" allow-clear />
          </AFormItem>
        </div>
        <!-- 第五行：模型广场展示位（运营配置） -->
        <div class="grid grid-cols-1 md:grid-cols-3 gap-x-4">
          <AFormItem :label="$t('ai.models.formRecommended')">
            <div class="flex items-center gap-2">
              <ASwitch v-model="form.is_recommended" />
              <span class="text-xs" style="color: var(--color-text-3);">{{ $t('ai.models.recommendedHint') }}</span>
            </div>
          </AFormItem>
          <AFormItem :label="$t('ai.models.formNew')">
            <div class="flex items-center gap-2">
              <ASwitch v-model="form.is_new" />
              <span class="text-xs" style="color: var(--color-text-3);">{{ $t('ai.models.newHint') }}</span>
            </div>
          </AFormItem>
          <AFormItem :label="$t('ai.models.displayOrder')">
            <AInputNumber v-model="form.display_order" :min="0" :step="1" :placeholder="$t('ai.models.displayOrderPlaceholder')" class="w-full" />
          </AFormItem>
        </div>
        <!-- 弃用时展示：下线日期 / 替代模型 -->
        <div v-if="editingId && form.status === 'deprecated'" class="grid grid-cols-1 md:grid-cols-2 gap-x-4">
          <AFormItem :label="$t('ai.models.sunsetDate')">
            <ResponsiveDatePicker v-model="form.sunset_date" style="width: 100%" :placeholder="$t('ai.models.sunsetDatePlaceholder')" />
          </AFormItem>
          <AFormItem :label="$t('ai.models.replacementModel')">
            <AInput v-model="form.replacement_model" :placeholder="$t('ai.models.replacementPlaceholder')" />
          </AFormItem>
        </div>
        <AFormItem :label="$t('ai.models.capabilities')">
          <div class="cap-grid">
            <ACheckbox
              v-for="cap in capabilityOptions"
              :key="cap.value"
              :model-value="!!form.capabilities[cap.value]"
              @change="(v: boolean | (string | number | boolean)[]) => { form.capabilities[cap.value] = v as boolean }"
            >
              {{ cap.label }}
            </ACheckbox>
          </div>
        </AFormItem>
        <AFormItem :label="$t('ai.common.description')">
          <AInput v-model="form.description" type="textarea" :auto-size="{ minRows: 2, maxRows: 4 }" :placeholder="$t('ai.models.descPlaceholder')" />
        </AFormItem>
      </AForm>
    </AModal>

    <!-- Import Modal -->
    <AModal
      v-model:visible="showImportModal"
      :title="$t('ai.models.importTitle')"
      :width="850"
      :footer="false"
      :mask-closable="false"
      @close="resetImport"
    >
      <!-- Upload area -->
      <div v-if="importPreviewData.length === 0">
        <AUpload
          draggable
          accept=".json"
          :auto-upload="false"
          :show-file-list="false"
          @change="handleImportUpload"
        >
          <template #upload-button>
            <div class="import-upload-area">
              <div style="color: var(--color-text-3); font-size: 14px;">
                {{ $t('ai.models.importDropTitle') }}
              </div>
              <div style="color: var(--color-text-4); font-size: 12px; margin-top: 4px;">
                {{ $t('ai.models.importDropHint') }}
              </div>
            </div>
          </template>
        </AUpload>
        <div v-if="importPreviewing" style="text-align: center; padding: 20px;">
          <ASpin /> {{ $t('ai.models.importParsing') }}
        </div>
      </div>

      <!-- Preview table -->
      <div v-else>
        <div style="margin-bottom: 12px; display: flex; justify-content: space-between; align-items: center;">
          <span style="color: var(--color-text-2); font-size: 13px;">
            {{ $t('ai.models.importSummary', { total: importPreviewData.length, selected: importSelectedKeys.length }) }}
          </span>
          <ASpace>
            <AButton size="small" @click="resetImport">{{ $t('ai.models.importReselect') }}</AButton>
          </ASpace>
        </div>
        <ATable
          :columns="importColumns"
          :data="importPreviewData"
          :pagination="false"
          :bordered="false"
          :stripe="true"
          row-key="model_id"
          :row-selection="{ type: 'checkbox', showCheckedAll: true }"
          v-model:selectedKeys="importSelectedKeys"
          :scroll="{ y: 400 }"
        />
        <div style="display: flex; justify-content: flex-end; gap: 8px; margin-top: 16px;">
          <AButton @click="showImportModal = false">{{ $t('common.action.cancel') }}</AButton>
          <AButton
            type="primary"
            :loading="importing"
            :disabled="importSelectedKeys.length === 0"
            @click="confirmImport"
          >
            {{ $t('ai.models.importConfirm', { count: importSelectedKeys.length }) }}
          </AButton>
        </div>
      </div>
    </AModal>

    <!-- Pricing Modal -->
    <ModelPricingModal
      v-model:visible="pricingDrawerVisible"
      :model-id="pricingDrawerModelId"
      :model-id-str="pricingDrawerModelIdStr"
      @saved="onPricingSaved"
    />
  </div>
</template>

<style scoped>
/* 筛选区已由 FilterBar layout="grid" 统一栅格接管（列宽随容器自适应），
   不再需要旧的弹性搜索框/下拉宽度样式 */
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
.cap-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
  gap: 8px 0;
  width: 100%;
}
/* 分类分段按钮组：等宽铺满表单整行 */
.cat-seg {
  display: flex;
  width: 100%;
}
.cat-seg :deep(.arco-radio-button) {
  flex: 1;
}
.cat-seg :deep(.arco-radio-button-content) {
  text-align: center;
}
/* 弹窗 teleport 到 body，scoped 属性选择器不生效，用 :global 兜底移动端宽度 */
:global(.model-edit-modal) {
  max-width: calc(100vw - 24px);
}
/* 「模型名称」合并列（标识+显示名）：render 函数生成的元素无 scoped 属性，样式需 :global */
:global(.models-name-id) {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
  cursor: pointer;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  color: var(--color-text-1);
}
:global(.models-name-id-text) {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
:global(.models-name-id-icon) {
  flex-shrink: 0;
  color: var(--color-text-4);
  visibility: hidden;
}
:global(.models-name-id:hover) {
  color: rgb(var(--primary-6));
}
:global(.models-name-id:hover .models-name-id-icon) {
  visibility: visible;
}
:global(.models-name-sub) {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  color: var(--color-text-3);
}
.import-upload-area {
  border: 1px dashed var(--color-border-2);
  border-radius: 8px;
  padding: 40px 20px;
  text-align: center;
  cursor: pointer;
  transition: border-color 0.2s;
}
.import-upload-area:hover {
  border-color: rgb(var(--primary-6));
}
</style>
