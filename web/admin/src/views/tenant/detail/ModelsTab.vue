<script setup lang="ts">
import { ref, computed, watch, onMounted, h } from 'vue'
import { Tag, Button, Space, Popconfirm, Message } from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import TableStats from '@/components/TableStats.vue'
import TenantModelPricingModal from '@/components/TenantModelPricingModal.vue'
import { modelCategoryLabelMap, modelCategoryTagColor } from '@/constants/modelCategory'
import request from '@/utils/request'
import { tr } from '@/i18n'

const props = defineProps<{
  tenantId: string
  active: boolean
}>()

// === 独立模型列表 ===
const modelsLoading = ref(false)
const modelsData = ref<any[]>([])
const allModels = ref<any[]>([])

// 是否存在任一定价覆盖（独立模型表「覆盖」列）：pricing blob 任一键/折扣/展示字段。
// 后端仅在有覆盖键时回显 pricing 对象（含显式关闭的空数组键）
function hasAnyOverride(r: any): boolean {
  if (r.pricing && Object.keys(r.pricing).length > 0) return true
  if (r.discount_ratio) return true
  if (r.price_note || r.discount_label || r.price_change_note) return true
  return false
}

const modelColumns: TableColumnData[] = [
  { title: tr('tenant.models.colModelCode'), dataIndex: 'model_code', width: 180, ellipsis: true },
  { title: tr('tenant.models.colDisplayName'), dataIndex: 'model_name', width: 150, ellipsis: true },
  {
    title: tr('tenant.models.colCategory'), dataIndex: 'category', width: 80,
    render({ record }) {
      return h(Tag, { color: modelCategoryTagColor[record.category], size: 'small' }, () => modelCategoryLabelMap[record.category] || record.category)
    },
  },
  {
    title: tr('tenant.models.colEnabled'), dataIndex: 'enabled', width: 70,
    render({ record }) {
      return h(Tag, { color: record.enabled ? 'green' : undefined, size: 'small' }, () => record.enabled ? tr('tenant.models.yes') : tr('tenant.models.no'))
    },
  },
  {
    title: tr('tenant.models.colBilling'), dataIndex: 'billing_mode', width: 80,
    render({ record }) {
      // 覆盖模式取 pricing.billing_mode（租户覆盖键），无覆盖显示「默认」
      const mode = record.pricing?.billing_mode
      if (mode === 'per_request') return h(Tag, { color: 'purple', size: 'small' }, () => tr('tenant.enum.billingPerRequest'))
      if (mode === 'tiered') return h(Tag, { color: 'orange', size: 'small' }, () => tr('tenant.enum.billingTiered'))
      if (mode === 'token') return h(Tag, { color: 'cyan', size: 'small' }, () => tr('tenant.models.billingToken'))
      return h(Tag, { color: 'arcoblue', size: 'small' }, () => tr('tenant.models.billingDefault'))
    },
  },
  {
    title: tr('tenant.models.colDiscount'), dataIndex: 'discount_ratio', width: 80,
    render({ record }) {
      if (!record.discount_ratio || record.discount_ratio === 1) return '-'
      return `${(record.discount_ratio * 100).toFixed(0)}%`
    },
  },
  {
    title: tr('tenant.models.colOverride'), dataIndex: '_override', width: 70,
    render({ record }) {
      return record._override
        ? h(Tag, { color: 'orangered', size: 'small' }, () => tr('tenant.models.overrideYes'))
        : h('span', { style: 'color: var(--color-text-4)' }, tr('tenant.models.overrideInherit'))
    },
  },
  {
    title: tr('tenant.models.colConcurrency'), dataIndex: 'max_concurrency', width: 70,
    render({ record }) { return record.max_concurrency || '-' },
  },
  { title: tr('tenant.models.colVersion'), dataIndex: 'version', width: 60 },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 200, fixed: 'right',
    render({ record }) {
      return h(Space, { size: 4 }, () => [
        h(Button, { size: 'small', onClick: () => openPricingModal(record) }, () => tr('tenant.models.actionPricing')),
        // 快速折扣：一行已配专属价时禁用（互斥，后端同样拒绝并存）
        h(Button, {
          size: 'small',
          disabled: recordHasCustomPrice(record),
          title: recordHasCustomPrice(record) ? tr('tenant.models.discountDisabledTip') : tr('tenant.models.discountTip'),
          onClick: () => openQuickDiscount(record),
        }, () => tr('tenant.models.actionDiscount')),
        h(Popconfirm, { content: tr('tenant.models.confirmRemove'), onOk: () => removeModel(record) }, () =>
          h(Button, { size: 'small', status: 'danger' }, () => tr('tenant.models.actionRemove'))
        ),
      ])
    },
  },
]

async function fetchTenantModels() {
  modelsLoading.value = true
  try {
    const res: any = await request.get(`/admin/tenants/${props.tenantId}/models`)
    const list = res.data?.data?.list || res.data?.list || []
    // 「覆盖」列标记注入（响应不含 _override，前端按覆盖字段推导）；卡片计费字段同理
    for (const row of list) {
      row._override = hasAnyOverride(row)
      row._billingMode = row.pricing?.billing_mode ? String(row.pricing.billing_mode) : tr('tenant.models.billingDefault')
    }
    modelsData.value = list
  } catch {
  } finally {
    modelsLoading.value = false
  }
}

// 候选模型走专用不分页接口 /admin/models/options：一次拉回全部 active 模型，
// 不受 /admin/models 的 page_size=100 上限约束（平台模型超 100 个时旧写法会漏模型）
async function fetchAllModels() {
  try {
    const res: any = await request.get('/admin/models/options')
    allModels.value = res.data?.data?.list || []
  } catch (err: any) {
    console.error('fetchAllModels failed:', err)
  }
}

// === 定价弹窗（TenantModelPricingModal，参考平台定价弹窗形态）===
const showPricingModal = ref(false)
const pricingModel = ref<any>(null)

function openPricingModal(record: any) {
  pricingModel.value = record
  showPricingModal.value = true
}

function onPricingSaved() {
  fetchTenantModels()
}

// === 快速折扣（轻量弹窗：平台价 × 折扣，与专属价互斥）===
const showQuickDiscount = ref(false)
const quickSaving = ref(false)
const quickRatio = ref<number | null>(null)
const quickPresets = [0.95, 0.9, 0.85, 0.8, 0.5]
// 折扣档位显示名（键保持字面量，避免动态拼接 key）
const presetLabels: Record<string, string> = {
  0.95: tr('tenant.models.preset95'),
  0.9: tr('tenant.models.preset90'),
  0.85: tr('tenant.models.preset85'),
  0.8: tr('tenant.models.preset80'),
  0.5: tr('tenant.models.preset50'),
}

// 行是否已配专属价（pricing blob 含价格键：五价/按次/阶梯/矩阵）——折扣互斥判定
function recordHasCustomPrice(r: any): boolean {
  const p = r?.pricing
  if (!p) return false
  return ['input_price', 'output_price', 'cache_read_price', 'cache_creation_price', 'cache_creation_1h_price', 'price', 'tiers', 'prices'].some((k) => {
    const v = p[k]
    if (Array.isArray(v)) return v.length > 0
    if (v !== null && typeof v === 'object') return Object.keys(v).length > 0
    return v !== null && v !== undefined && v !== ''
  })
}

function openQuickDiscount(record: any) {
  pricingModel.value = record
  quickRatio.value = record.discount_ratio || null
  showQuickDiscount.value = true
}

async function saveQuickDiscount() {
  const record = pricingModel.value
  if (!record) return
  if ((quickRatio.value ?? 0) <= 0 || (quickRatio.value ?? 0) > 1) {
    Message.warning(tr('tenant.models.discountInvalid'))
    return
  }
  quickSaving.value = true
  try {
    // 只动折扣维度；pricing 覆盖不携带（后端省略=不动）
    await request.put(`/admin/tenants/${props.tenantId}/models/${record.model_id}`, {
      discount_ratio: quickRatio.value,
      version: record.version,
    })
    Message.success(tr('tenant.models.discountSet', { percent: (quickRatio.value! * 100).toFixed(0) }))
    showQuickDiscount.value = false
    fetchTenantModels()
  } catch {
    // 拦截器统一提示
  } finally {
    quickSaving.value = false
  }
}

// === 分配模型弹窗 ===
const showAssignModal = ref(false)
const assignLoading = ref(false)
const selectedModelIds = ref<string[]>([])

const transferOptions = computed(() => {
  const assignedIds = new Set(modelsData.value.map((m: any) => m.model_id))
  return allModels.value
    .filter((m: any) => !assignedIds.has(m.id))
    .map((m: any) => ({
      value: String(m.id),
      label: `${m.model_id}${m.model_name ? ` (${m.model_name})` : ''}`,
    }))
})

function openAssignModal() {
  selectedModelIds.value = []
  showAssignModal.value = true
  if (allModels.value.length === 0) {
    fetchAllModels()
  }
}

async function handleAssign(done: () => void) {
  if (selectedModelIds.value.length === 0) {
    Message.warning(tr('tenant.models.assignRequired'))
    return
  }
  assignLoading.value = true
  try {
    const assignments = selectedModelIds.value.map(id => ({ model_id: Number(id), enabled: true }))
    const res: any = await request.post(`/admin/tenants/${props.tenantId}/models`, { assignments })
    const assigned = res.data?.data?.assigned ?? res.data?.assigned ?? 0
    Message.success(tr('tenant.models.assignedCount', { count: assigned }))
    done()
    fetchTenantModels()
  } catch {
    return false
  } finally {
    assignLoading.value = false
  }
}

async function removeModel(record: any) {
  try {
    await request.delete(`/admin/tenants/${props.tenantId}/models/${record.model_id}`)
    Message.success(tr('tenant.models.removed'))
    fetchTenantModels()
  } catch {
  }
}

// === 模型分组 ===
const groupsLoading = ref(false)
const tenantGroups = ref<any[]>([])
const allGroups = ref<any[]>([])
const showGroupModal = ref(false)
const groupAssignLoading = ref(false)
const selectedGroupIds = ref<number[]>([])

const groupColumns: TableColumnData[] = [
  { title: tr('tenant.models.groupColName'), dataIndex: 'name', width: 160, ellipsis: true },
  { title: tr('tenant.models.groupColCode'), dataIndex: 'code', width: 140, ellipsis: true },
  { title: tr('monitor.col.status'), dataIndex: 'status', width: 80,
    render({ record }) {
      const color = record.status === 'active' ? 'green' : undefined
      const label = record.status === 'active' ? tr('monitor.state.enabled') : tr('monitor.state.disabled')
      return h(Tag, { color, size: 'small' }, () => label)
    },
  },
  { title: tr('tenant.models.groupColModels'), dataIndex: 'model_count', width: 80 },
]

async function fetchTenantGroups() {
  groupsLoading.value = true
  try {
    const res: any = await request.get(`/admin/tenants/${props.tenantId}/groups`)
    tenantGroups.value = res.data?.data?.list || res.data?.list || []
  } catch {
  } finally {
    groupsLoading.value = false
  }
}

async function fetchAllGroups() {
  try {
    const res: any = await request.get('/admin/model-groups/options')
    allGroups.value = res.data?.data?.list || res.data?.list || []
  } catch {
  }
}

const groupTransferOptions = computed(() => {
  return allGroups.value.map((g: any) => ({
    value: g.id,
    label: `${g.name}（${g.code}）${g.model_count ? tr('tenant.models.groupOptionModels', { count: g.model_count }) : ''}`,
  }))
})

function openGroupModal() {
  selectedGroupIds.value = tenantGroups.value.map((g: any) => g.group_id)
  showGroupModal.value = true
  if (allGroups.value.length === 0) {
    fetchAllGroups()
  }
}

async function handleSaveGroups(done: () => void) {
  groupAssignLoading.value = true
  try {
    await request.put(`/admin/tenants/${props.tenantId}/groups`, { group_ids: selectedGroupIds.value })
    Message.success(tr('tenant.models.groupSaved'))
    done()
    // 分组变化会影响独立模型表（分组模型并入可用集），两张表都刷新
    fetchTenantGroups()
    fetchTenantModels()
  } catch {
    return false
  } finally {
    groupAssignLoading.value = false
  }
}

// === 可用模型预览 ===
const showPreviewModal = ref(false)
const previewLoading = ref(false)
const previewData = ref<any[]>([])

const previewColumns: TableColumnData[] = [
  { title: tr('tenant.models.colModelCode'), dataIndex: 'model_id', width: 180, ellipsis: true },
  { title: tr('tenant.models.colDisplayName'), dataIndex: 'model_name', width: 150, ellipsis: true },
  {
    title: tr('tenant.models.colCategory'), dataIndex: 'category', width: 80,
    render({ record }) {
      return h(Tag, { color: modelCategoryTagColor[record.category], size: 'small' }, () => modelCategoryLabelMap[record.category] || record.category)
    },
  },
  { title: tr('tenant.models.colContext'), dataIndex: 'max_context_tokens', width: 100,
    render({ record }) { return record.max_context_tokens ? record.max_context_tokens.toLocaleString() : '-' },
  },
  { title: tr('tenant.models.colMaxOutput'), dataIndex: 'max_output_tokens', width: 100,
    render({ record }) { return record.max_output_tokens ? record.max_output_tokens.toLocaleString() : '-' },
  },
  { title: tr('tenant.models.colSource'), dataIndex: 'source', width: 80,
    render({ record }) {
      const color = record.source === 'explicit' ? 'arcoblue' : 'green'
      const label = record.source === 'explicit' ? tr('tenant.models.sourceExplicit') : tr('tenant.models.sourceGroup')
      return h(Tag, { color, size: 'small' }, () => label)
    },
  },
]

async function fetchAvailableModels() {
  previewLoading.value = true
  try {
    const res: any = await request.get(`/admin/tenants/${props.tenantId}/available-models`)
    previewData.value = res.data?.data?.list || res.data?.list || []
  } catch {
  } finally {
    previewLoading.value = false
  }
}

function openPreviewModal() {
  showPreviewModal.value = true
  fetchAvailableModels()
}

// 激活时刷新：模型列表 + 全量模型 + 分组（复刻原 onTabChange('models') 三连请求）
function refresh() {
  fetchTenantModels()
  fetchAllModels()
  fetchTenantGroups()
}

// 首挂拉取一次；之后每次切回该 Tab 都刷新
onMounted(refresh)
watch(() => props.active, (v) => { if (v) refresh() })

// 供父级 ATabs #extra「查看可用模型」按钮调用
defineExpose({ openPreviewModal })
</script>

<template>
  <ACard :bordered="false" class="mb-4" :title="$t('tenant.models.groupTitle')">
    <template #extra>
      <AButton type="primary" size="small" @click="openGroupModal">{{ $t('tenant.models.assignGroup') }}</AButton>
    </template>
    <div v-if="tenantGroups.length === 0" style="color: var(--ta-text-tertiary)">
      {{ $t('tenant.models.noGroups') }}
    </div>
    <ResponsiveTable
      v-else
      :columns="groupColumns"
      :data="tenantGroups"
      :loading="groupsLoading"
      :stripe="true"
      row-key="group_id"
      size="small"
      card-title-key="name"
      card-badge-key="status"
      :card-fields="['code', 'model_count']"
    />
    <div class="table-footer">
      <TableStats :total="tenantGroups.length" />
    </div>
  </ACard>

  <ACard :bordered="false" :title="$t('tenant.models.modelsTitle')">
    <template #extra>
      <AButton type="primary" size="small" @click="openAssignModal">{{ $t('tenant.models.assignModel') }}</AButton>
    </template>
    <div v-if="modelsData.length === 0" style="color: var(--ta-text-tertiary)">
      {{ $t('tenant.models.noModels') }}
    </div>
    <ResponsiveTable
      v-else
      :columns="modelColumns"
      :data="modelsData"
      :loading="modelsLoading"
      :stripe="true"
      row-key="id"
      :scroll="{ x: 1200 }"
      card-title-key="model_code"
      card-subtitle-key="model_name"
      card-badge-key="enabled"
      :card-fields="['category', '_billingMode', 'discount_ratio', 'max_concurrency', 'version']"
    />
    <div class="table-footer">
      <TableStats :total="modelsData.length" />
    </div>
  </ACard>

  <!-- 分配分组弹窗 -->
  <AModal
    v-model:visible="showGroupModal"
    :title="$t('tenant.models.groupModalTitle')"
    :width="700"
    :on-before-ok="handleSaveGroups"
    :ok-loading="groupAssignLoading"
  >
    <div class="mb-3 text-sm" style="color: var(--ta-text-tertiary)">
      {{ $t('tenant.models.groupModalHint') }}
    </div>
    <ATransfer
      v-model="selectedGroupIds"
      :data="groupTransferOptions"
      :title="[$t('tenant.models.transferGroupLeft'), $t('tenant.models.transferGroupRight')]"
      searchable
      class="tall-transfer"
    />
  </AModal>

  <!-- 分配模型弹窗 -->
  <AModal
    v-model:visible="showAssignModal"
    :title="$t('tenant.models.assignModel')"
    :width="750"
    :on-before-ok="handleAssign"
    :ok-loading="assignLoading"
  >
    <ATransfer
      v-model="selectedModelIds"
      :data="transferOptions"
      :title="[$t('tenant.models.transferModelLeft'), $t('tenant.models.transferModelRight')]"
      searchable
      class="tall-transfer"
    />
  </AModal>

  <!-- 可用模型预览弹窗 -->
  <AModal v-model:visible="showPreviewModal" :title="$t('tenant.models.previewTitle')" :width="800" :footer="false">
    <div class="mb-3 text-sm" style="color: var(--ta-text-tertiary)">
      {{ $t('tenant.models.previewCount', { count: previewData.length }) }}
    </div>
    <ATable
      :columns="previewColumns"
      :data="previewData"
      :loading="previewLoading"
      :bordered="false"
      :stripe="true"
      :pagination="false"
      row-key="model_id"
      size="small"
    />
  </AModal>

  <!-- 模型定价弹窗（参考平台定价弹窗形态：分节布局 + 覆盖三态 + 平台对照） -->
  <TenantModelPricingModal
    v-model:visible="showPricingModal"
    :tenant-id="tenantId"
    :model="pricingModel"
    @saved="onPricingSaved"
  />

  <!-- 快速折扣弹窗：平台价 × 折扣（与专属价互斥，专属价行入口已禁用） -->
  <AModal
    :visible="showQuickDiscount"
    :width="'min(420px, 94vw)'"
    :mask-closable="false"
    simple
    @cancel="showQuickDiscount = false"
    @ok="saveQuickDiscount"
    :ok-loading="quickSaving"
    :ok-text="$t('tenant.models.saveDiscount')"
  >
    <template #title>{{ $t('tenant.models.quickDiscountTitle', { model: pricingModel?.model_code }) }}</template>
    <div style="font-size: 12px; color: var(--color-text-3); margin-bottom: 8px">
      {{ $t('tenant.models.quickDiscountFormula') }}
    </div>
    <div style="display: flex; gap: 8px; margin-bottom: 12px">
      <Button
        v-for="d in quickPresets"
        :key="d"
        size="small"
        :type="quickRatio === d ? 'primary' : 'outline'"
        @click="quickRatio = d"
      >{{ presetLabels[d] }}</Button>
    </div>
    <AInputNumber
      v-model="quickRatio"
      :min="0.01"
      :max="1"
      :step="0.05"
      :precision="2"
      :placeholder="$t('tenant.models.discountPlaceholder')"
      style="width: 100%"
    />
  </AModal>
</template>

<style scoped>
@import './common.css';
/* 分配弹窗穿梭框：默认 224px 过矮、200px 过窄，加高加宽以显示更多选项，并在弹窗内水平居中 */
.tall-transfer {
  justify-content: center;
}
.tall-transfer :deep(.arco-transfer-view) {
  width: 260px;
  height: 460px;
}
</style>
