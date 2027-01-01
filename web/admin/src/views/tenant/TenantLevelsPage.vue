<script setup lang="ts">
import { ref, reactive, computed, onMounted, onActivated, h } from 'vue'
import {
  Tag, Button, Space, Message, Modal,
} from '@arco-design/web-vue'
import type { TableColumnData, FormInstance } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import request from '@/utils/request'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import { displayCurrency, formatBilling } from '@/composables/useCurrency'
import { tr } from '@/i18n'

const loading = ref(false)
const levels = ref<any[]>([])

// 列定义为 computed：阈值列头币种跟随本位币（配置异步加载后自动更新）
const columns = computed<TableColumnData[]>(() => [
  { title: tr('tenant.levels.colLevelNo'), dataIndex: 'level', width: 80 },
  { title: tr('tenant.levels.colName'), dataIndex: 'name', width: 120 },
  {
    title: tr('tenant.levels.colThreshold', { currency: displayCurrency.value }), dataIndex: 'cumulative_recharge_threshold', width: 180,
    render({ record }) { return formatBilling(record.cumulative_recharge_threshold, 2) },
  },
  {
    title: tr('tenant.levels.colMaxMembers'), dataIndex: 'max_members', width: 100,
    render({ record }) { return record.max_members === 0 ? tr('tenant.common.unlimited') : record.max_members },
  },
  {
    title: tr('tenant.levels.colMaxConcurrency'), dataIndex: 'max_concurrency', width: 100,
    render({ record }) { return record.max_concurrency === 0 ? tr('tenant.common.unlimited') : record.max_concurrency },
  },
  {
    title: tr('tenant.levels.colPriceMultiplier'), dataIndex: 'price_multiplier', width: 100,
    render({ record }) {
      const v = Number(record.price_multiplier)
      if (v === 1) return '-'
      return `${(v * 100).toFixed(1)}%`
    },
  },
  { title: tr('tenant.levels.colSort'), dataIndex: 'sort_order', width: 70 },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 150, fixed: 'right',
    render({ record }) {
      return h(Space, { size: 4 }, () => [
        h(Button, { size: 'small', type: 'primary', onClick: () => openEditModal(record) }, () => tr('monitor.action.edit')),
        record.level === 1 ? null : h(Button, { size: 'small', status: 'danger', onClick: () => deleteLevel(record) }, () => tr('monitor.action.del')),
      ])
    },
  },
])

async function fetchLevels() {
  loading.value = true
  try {
    const res = await request.get('/admin/tenant-level-configs')
    levels.value = res.data?.data?.list || []
  } catch { /* interceptor handles error toast */ } finally { loading.value = false }
}

const showModal = ref(false)
const editingId = ref<number | null>(null)
const formRef = ref<FormInstance | null>(null)
const formLoading = ref(false)
const formData = reactive({
  level: 1,
  name: '',
  cumulative_recharge_threshold: 0,
  max_members: 5,
  max_concurrency: 10,
  price_multiplier: 1.0,
  sort_order: 0,
})

function resetForm() {
  formData.level = 1
  formData.name = ''
  formData.cumulative_recharge_threshold = 0
  formData.max_members = 5
  formData.max_concurrency = 10
  formData.price_multiplier = 1.0
  formData.sort_order = 0
}

function openCreateModal() {
  editingId.value = null
  resetForm()
  showModal.value = true
}

function openEditModal(row: any) {
  editingId.value = row.id
  formData.level = row.level
  formData.name = row.name
  formData.cumulative_recharge_threshold = row.cumulative_recharge_threshold
  formData.max_members = row.max_members
  formData.max_concurrency = row.max_concurrency
  formData.price_multiplier = row.price_multiplier
  formData.sort_order = row.sort_order
  showModal.value = true
}

async function handleSubmit() {
  formLoading.value = true
  try {
    if (editingId.value) {
      await request.put(`/admin/tenant-level-configs/${editingId.value}`, {
        name: formData.name,
        cumulative_recharge_threshold: formData.cumulative_recharge_threshold,
        max_members: formData.max_members,
        max_concurrency: formData.max_concurrency,
        price_multiplier: formData.price_multiplier,
        sort_order: formData.sort_order,
      })
      Message.success(tr('tenant.levels.updated'))
    } else {
      await request.post('/admin/tenant-level-configs', formData)
      Message.success(tr('tenant.levels.created'))
    }
    showModal.value = false
    fetchLevels()
  } catch { /* interceptor handles error toast */ } finally { formLoading.value = false }
}

function deleteLevel(row: any) {
  Modal.warning({
    title: tr('tenant.levels.confirmDeleteTitle'),
    content: tr('tenant.levels.confirmDelete', { name: row.name }),
    okText: tr('common.action.confirm'), cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try { await request.delete(`/admin/tenant-level-configs/${row.id}`); Message.success(tr('tenant.levels.deleted')); fetchLevels() }
      catch { /* interceptor handles error toast */ }
    },
  })
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminTenantLevels' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchLevels()
})

onMounted(fetchLevels)
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.tenantLevels')" :description="$t('tenant.levels.desc')">
      <template #actions>
        <AButton type="primary" @click="openCreateModal">{{ $t('tenant.levels.create') }}</AButton>
      </template>
    </PageHeader>

    <ACard :bordered="false">
      <template #title>{{ $t('tenant.levels.listTitle') }}</template>
      <ResponsiveTable
        :columns="columns"
        :data="levels"
        :loading="loading"
        row-key="id"
        :scroll="{ x: 900 }"
        card-title-key="name"
        :card-fields="['level', 'cumulative_recharge_threshold', 'price_multiplier', 'max_members']"
      />
      <div class="table-footer">
        <TableStats :total="levels.length" />
      </div>
    </ACard>

    <ADrawer v-model:visible="showModal" :title="editingId ? $t('tenant.levels.edit') : $t('tenant.levels.create')" :width="520" :mask-closable="false" :footer="true" unmount-on-close>
      <AForm ref="formRef" :model="formData" :auto-label-width="true" layout="vertical">
        <AFormItem :label="$t('tenant.levels.colLevelNo')" required>
          <AInputNumber v-model="formData.level" :min="1" :max="99" class="w-full" :disabled="!!editingId" :placeholder="$t('tenant.levels.formLevelPlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('tenant.levels.formName')" required>
          <AInput v-model="formData.name" :placeholder="$t('tenant.levels.formNamePlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('tenant.levels.colThreshold', { currency: displayCurrency })" required>
          <AInputNumber v-model="formData.cumulative_recharge_threshold" :min="0" :precision="2" class="w-full" :placeholder="$t('tenant.levels.formThresholdPlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('tenant.levels.colMaxMembers')">
          <AInputNumber v-model="formData.max_members" :min="0" class="w-full" :placeholder="$t('tenant.levels.limitPlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('tenant.levels.colMaxConcurrency')">
          <AInputNumber v-model="formData.max_concurrency" :min="0" class="w-full" :placeholder="$t('tenant.levels.limitPlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('tenant.levels.colPriceMultiplier')" :extra="$t('tenant.levels.multiplierExtra')">
          <AInputNumber v-model="formData.price_multiplier" :min="0.01" :max="1" :step="0.05" :precision="4" class="w-full" :placeholder="$t('tenant.levels.multiplierPlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('tenant.levels.formSort')">
          <AInputNumber v-model="formData.sort_order" :min="0" class="w-full" />
        </AFormItem>
      </AForm>
      <template #footer>
        <Space>
          <AButton @click="showModal = false">{{ $t('common.action.cancel') }}</AButton>
          <AButton type="primary" :loading="formLoading" @click="handleSubmit">{{ $t('common.action.confirm') }}</AButton>
        </Space>
      </template>
    </ADrawer>
  </div>
</template>
