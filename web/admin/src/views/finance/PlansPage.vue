<script setup lang="ts">
import { ref, reactive, onMounted, h } from 'vue'
import {
  Tag, Button, Space, Message, Modal,
} from '@arco-design/web-vue'
import type { TableColumnData, FormInstance } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { useExport } from '@/composables/useExport'
import { formatOrder } from '@/composables/useCurrency'

const loading = ref(false)
const plans = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })
const statusFilter = ref<string | undefined>(undefined)
const statusOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('finance.plans.statusActive'), value: 'active' },
  { label: tr('finance.plans.statusArchived'), value: 'archived' },
]

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: tr('channel.list.colName'), dataIndex: 'name', width: 120 },
  { title: tr('finance.plans.colIdentifier'), dataIndex: 'identifier', width: 100 },
  { title: tr('finance.plans.colMonthlyPrice'), dataIndex: 'monthly_price', width: 100, render({ record }) { return formatOrder(record.monthly_price, 2) } },
  { title: tr('finance.plans.colYearlyPrice'), dataIndex: 'yearly_price', width: 100, render({ record }) { return formatOrder(record.yearly_price, 2) } },
  {
    title: tr('monitor.col.status'), dataIndex: 'status', width: 80,
    render({ record }) { return h(Tag, { color: record.status === 'active' ? 'green' : undefined, size: 'small' }, () => record.status === 'active' ? tr('finance.plans.statusActive') : tr('finance.plans.statusArchived')) },
  },
  {
    title: tr('finance.plans.recommended'), dataIndex: 'is_recommended', width: 70,
    render({ record }) { return h(Tag, { color: record.is_recommended ? 'orangered' : undefined, size: 'small' }, () => record.is_recommended ? tr('finance.plans.recommended') : '-') },
  },
  { title: tr('finance.plans.colSort'), dataIndex: 'sort_order', width: 70 },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 200, fixed: 'right',
    render({ record }) {
      return h(Space, { size: 4 }, () => [
        h(Button, { size: 'small', type: 'primary', onClick: () => openEditModal(record) }, () => tr('monitor.action.edit')),
        h(Button, { size: 'small', onClick: () => toggleRecommend(record) }, () => record.is_recommended ? tr('finance.plans.unrecommend') : tr('finance.plans.recommend')),
        record.status === 'active' ? h(Button, { size: 'small', status: 'danger', onClick: () => archivePlan(record) }, () => tr('finance.plans.archive')) : null,
      ])
    },
  },
]

async function fetchPlans() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (statusFilter.value) params.status = statusFilter.value
    const res = await request.get('/admin/plans', { params })
    const data = res.data?.data
    plans.value = data?.list || []
    pagination.total = data?.total || 0
  } catch { /* interceptor handles error toast */ } finally { loading.value = false }
}

const showModal = ref(false)
const editingId = ref<number | null>(null)
const formRef = ref<FormInstance | null>(null)
const formLoading = ref(false)
const formData = reactive({
  name: '', identifier: '', description: '', monthly_price: 0, yearly_price: 0,
  sort_order: 0, is_recommended: false,
})

function openCreateModal() {
  editingId.value = null
  showModal.value = true
}

function openEditModal(row: any) {
  editingId.value = row.id
  showModal.value = true
}

async function handleSubmit() {
  formLoading.value = true
  try {
    if (editingId.value) {
      await request.put(`/admin/plans/${editingId.value}`, { ...formData, status: undefined, created_at: undefined, updated_at: undefined, id: undefined, version: undefined })
      Message.success(tr('finance.common.updated'))
    } else {
      await request.post('/admin/plans', formData)
      Message.success(tr('finance.common.created'))
    }
    showModal.value = false
    fetchPlans()
  } catch { /* interceptor handles error toast */ } finally { formLoading.value = false }
}

async function toggleRecommend(row: any) {
  try { await request.put(`/admin/plans/${row.id}/toggle-recommend`); Message.success(tr('finance.common.opSuccess')); fetchPlans() }
  catch { /* interceptor handles error toast */ }
}

function archivePlan(row: any) {
  Modal.warning({
    title: tr('finance.plans.archiveTitle'),
    content: tr('finance.plans.archiveConfirm', { name: row.name }),
    okText: tr('common.action.confirm'), cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try { await request.delete(`/admin/plans/${row.id}`); Message.success(tr('finance.plans.archivedMsg')); fetchPlans() }
      catch { /* interceptor handles error toast */ }
    },
  })
}

onMounted(fetchPlans)

const { exporting, exportFile } = useExport({
  url: '/admin/plans/export',
  getFilters: () => ({
    status: statusFilter.value,
  }),
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('finance.plans.title')" :description="$t('finance.plans.desc')">
      <template #actions>
        <AButton type="primary" @click="openCreateModal">{{ $t('finance.plans.create') }}</AButton>
        <ADropdown trigger="hover">
          <AButton :loading="exporting">{{ $t('channel.action.export') }}</AButton>
          <template #content>
            <ADoption @click="exportFile('csv')">{{ $t('channel.list.exportCsv') }}</ADoption>
            <ADoption @click="exportFile('xlsx')">{{ $t('channel.list.exportExcel') }}</ADoption>
          </template>
        </ADropdown>
      </template>
    </PageHeader>

    <ACard :bordered="false">
      <template #title>
        <div class="flex items-center justify-between w-full">
          <span>{{ $t('finance.plans.listTitle') }}</span>
          <ASelect v-model="statusFilter" :options="statusOptions" style="width: 120px" allow-clear @change="() => { pagination.current = 1; fetchPlans() }" />
        </div>
      </template>
      <ResponsiveTable
        :columns="columns"
        :data="plans"
        :loading="loading"
        row-key="id"
        :scroll="{ x: 1200 }"
        card-title-key="name"
        card-subtitle-key="identifier"
        card-badge-key="status"
        :card-fields="['monthly_price', 'yearly_price', 'is_recommended', 'sort_order']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchPlans" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchPlans() }" />
      </div>
    </ACard>

    <ADrawer v-model:visible="showModal" :title="editingId ? $t('finance.plans.editTitle') : $t('finance.plans.create')" :width="520" :mask-closable="false" :footer="true" unmount-on-close>
      <AForm ref="formRef" :model="formData" :auto-label-width="true" layout="vertical">
        <AFormItem :label="$t('channel.list.colName')" required><AInput v-model="formData.name" :placeholder="$t('finance.plans.namePlaceholder')" /></AFormItem>
        <AFormItem :label="$t('finance.plans.colIdentifier')" required><AInput v-model="formData.identifier" :placeholder="$t('finance.plans.identifierPlaceholder')" :disabled="!!editingId" /></AFormItem>
        <AFormItem :label="$t('tenant.tx.colDescription')"><AInput v-model="formData.description" type="textarea" :auto-size="{ minRows: 2, maxRows: 4 }" :placeholder="$t('finance.plans.descPlaceholder')" /></AFormItem>
        <AFormItem :label="$t('finance.plans.labelMonthlyPrice')"><AInputNumber v-model="formData.monthly_price" :min="0" :precision="2" class="w-full" /></AFormItem>
        <AFormItem :label="$t('finance.plans.labelYearlyPrice')"><AInputNumber v-model="formData.yearly_price" :min="0" :precision="2" class="w-full" /></AFormItem>
        <AFormItem :label="$t('finance.plans.labelTokenQuota')"><AInputNumber v-model="formData.monthly_quota_tokens" :min="0" class="w-full" :placeholder="$t('finance.plans.unlimitedHint')" /></AFormItem>
        <AFormItem :label="$t('finance.plans.labelSortWeight')"><AInputNumber v-model="formData.sort_order" :min="0" class="w-full" :placeholder="$t('finance.plans.sortHint')" /></AFormItem>
        <AFormItem :label="$t('finance.plans.recommended')"><ASwitch v-model="formData.is_recommended" /></AFormItem>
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
