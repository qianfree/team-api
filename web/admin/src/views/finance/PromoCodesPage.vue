<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import {
  Tag, Button, Space, Message,
} from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { useExport } from '@/composables/useExport'
import { formatOrder } from '@/composables/useCurrency'

const loading = ref(false)
const promoCodes = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })

const showUsages = ref(false)
const usagesLoading = ref(false)
const usages = ref<any[]>([])
const usagesPagination = reactive({ current: 1, pageSize: 20, total: 0 })
const usagePromoCodeId = ref<number>(0)

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: tr('channel.list.colName'), dataIndex: 'name', width: 140 },
  { title: tr('finance.promo.colCode'), dataIndex: 'code', width: 140, render({ record }) { return h('span', { class: 'font-mono text-xs font-bold' }, record.code) } },
  { title: tr('monitor.col.type'), dataIndex: 'type', width: 80, render({ record }) { return h(Tag, { size: 'small' }, () => record.type === 'percentage' ? tr('finance.promo.typePercent') : tr('finance.promo.typeFixed')) } },
  { title: tr('finance.promo.colDiscountValue'), dataIndex: 'discount_value', width: 90 },
  { title: tr('finance.promo.colUsage'), dataIndex: 'usage', width: 90, render({ record }) { return `${record.used_count}/${record.total_count || tr('finance.promo.unlimited')}` } },
  { title: tr('monitor.col.status'), dataIndex: 'status', width: 80, render({ record }) {
    const map: Record<string, string | undefined> = { active: 'green', disabled: 'orangered', expired: undefined }
    const labels: Record<string, string> = { active: tr('monitor.state.enabled'), disabled: tr('monitor.state.disabled'), expired: tr('finance.common.expired') }
    return h(Tag, { color: map[record.status], size: 'small' }, () => labels[record.status] || record.status)
  }},
  { title: tr('finance.promo.colValidTo'), dataIndex: 'valid_to', width: 110, render({ record }) { return record.valid_to?.substring(0, 10) || '-' } },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 150, fixed: 'right',
    render({ record }) {
      return h(Space, { size: 'small' }, () => [
        h(Button, { size: 'small', onClick: () => showUsageDetail(record) }, () => tr('finance.common.usageRecords')),
        h(Button, { size: 'small', onClick: () => toggleStatus(record) }, () => record.status === 'active' ? tr('monitor.state.disabled') : tr('monitor.state.enabled')),
      ])
    },
  },
]

async function fetchList() {
  loading.value = true
  try {
    const res = await request.get('/admin/promo-codes', { params: { page: pagination.current, page_size: pagination.pageSize } })
    const data = res.data?.data
    promoCodes.value = data?.list || []; pagination.total = data?.total || 0
  } catch { /* interceptor handles error toast */ } finally { loading.value = false }
}

async function toggleStatus(row: any) {
  try { await request.put(`/admin/promo-codes/${row.id}`, { status: row.status === 'active' ? 'disabled' : 'active' }); Message.success(tr('finance.common.opSuccess')); fetchList() }
  catch { /* interceptor handles error toast */ }
}

async function showUsageDetail(row: any) {
  usagePromoCodeId.value = row.id
  showUsages.value = true; usagesPagination.current = 1; await fetchUsages()
}

async function fetchUsages() {
  usagesLoading.value = true
  try {
    const res = await request.get(`/admin/promo-codes/${usagePromoCodeId.value}/usages`, { params: { page: usagesPagination.current, page_size: usagesPagination.pageSize } })
    const data = res.data?.data
    usages.value = data?.list || []; usagesPagination.total = data?.total || 0
  } catch { /* interceptor handles error toast */ } finally { usagesLoading.value = false }
}

// Create/Edit modal
const showFormModal = ref(false)
const editingId = ref<number | null>(null)
const formLoading = ref(false)
const form = reactive({
  name: '', code: '', type: 'fixed', discount_value: 0,
  min_amount: 0, max_discount: 0, total_count: 0, per_user_limit: 1,
  valid_from: '', valid_to: '', status: 'active',
})

function openCreate() {
  editingId.value = null
  Object.assign(form, { name: '', code: '', type: 'fixed', discount_value: 0, min_amount: 0, max_discount: 0, total_count: 0, per_user_limit: 1, valid_from: '', valid_to: '', status: 'active' })
  showFormModal.value = true
}

async function handleSubmit(done: () => void) {
  formLoading.value = true
  try {
    const payload = { ...form, valid_from: form.valid_from || null, valid_to: form.valid_to || null }
    if (editingId.value) {
      await request.put(`/admin/promo-codes/${editingId.value}`, payload)
      Message.success(tr('finance.common.updated'))
    } else {
      await request.post('/admin/promo-codes', payload)
      Message.success(tr('finance.common.created'))
    }
    done(); fetchList()
  } catch { return false } finally { formLoading.value = false }
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminPromoCodes' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchList()
})

onMounted(fetchList)

const { exporting, exportFile } = useExport({
  url: '/admin/promo-codes/export',
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.promoCodes')" :description="$t('finance.promo.desc')">
      <template #actions>
        <AButton type="primary" @click="openCreate">{{ $t('finance.promo.create') }}</AButton>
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
      <ResponsiveTable
        :columns="columns"
        :data="promoCodes"
        :loading="loading"
        row-key="id"
        :scroll="{ x: 1200 }"
        card-title-key="name"
        card-subtitle-key="code"
        card-badge-key="status"
        :card-fields="['type', 'discount_value', 'usage', 'valid_to']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchList" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchList() }" />
      </div>
    </ACard>

    <!-- Create/Edit Modal -->
    <AModal v-model:visible="showFormModal" :title="editingId ? $t('finance.promo.editTitle') : $t('finance.promo.create')" :width="640" :mask-closable="false" :on-before-ok="handleSubmit" :ok-loading="formLoading">
      <AForm :model="form" layout="vertical">
        <!-- 双列布局：同维度字段左右配对，缩短表单高度 -->
        <div class="grid grid-cols-2 gap-x-4">
          <AFormItem :label="$t('channel.list.colName')" required><AInput v-model="form.name" /></AFormItem>
          <AFormItem :label="$t('finance.promo.colCode')"><AInput v-model="form.code" :disabled="!!editingId" :placeholder="$t('finance.promo.codePlaceholder')" /></AFormItem>
          <AFormItem :label="$t('monitor.col.type')">
            <ASelect v-model="form.type" :options="[{ label: $t('finance.promo.typePercentLabel'), value: 'percentage' }, { label: $t('finance.promo.typeFixedLabel'), value: 'fixed' }]" />
          </AFormItem>
          <AFormItem :label="$t('finance.promo.colDiscountValue')"><AInputNumber v-model="form.discount_value" :min="0" class="w-full" :placeholder="$t('finance.promo.discountValueHint')" /></AFormItem>
          <AFormItem :label="$t('finance.promo.labelMinAmount')"><AInputNumber v-model="form.min_amount" :min="0" class="w-full" /></AFormItem>
          <AFormItem :label="$t('finance.promo.labelMaxDiscount')"><AInputNumber v-model="form.max_discount" :min="0" class="w-full" :placeholder="$t('finance.promo.zeroUnlimited')" /></AFormItem>
          <AFormItem :label="$t('finance.promo.labelTotalCount')"><AInputNumber v-model="form.total_count" :min="0" class="w-full" :placeholder="$t('finance.promo.zeroUnlimited')" /></AFormItem>
          <AFormItem :label="$t('finance.promo.labelPerUserLimit')"><AInputNumber v-model="form.per_user_limit" :min="0" class="w-full" /></AFormItem>
          <AFormItem :label="$t('layout.range.startDate')"><AInput type="date" v-model="form.valid_from" /></AFormItem>
          <AFormItem :label="$t('layout.range.endDate')"><AInput type="date" v-model="form.valid_to" /></AFormItem>
        </div>
      </AForm>
    </AModal>

    <!-- Usages Modal -->
    <AModal v-model:visible="showUsages" :title="$t('finance.common.usageRecords')" :width="700" :footer="false">
      <ATable :columns="[
        { title: $t('finance.promo.colTenantId'), dataIndex: 'tenant_id', width: 80 },
        { title: $t('finance.promo.colOrderId'), dataIndex: 'order_id', width: 80 },
        { title: $t('finance.promo.colDiscountAmount'), dataIndex: 'discount_amount', width: 100, render({ record }) { return formatOrder(record.discount_amount, 2) } },
        { title: $t('monitor.col.time'), dataIndex: 'created_at', width: 160 },
      ]" :data="usages" :loading="usagesLoading" :pagination="false" row-key="id" />
      <div class="mt-4 flex justify-end">
        <APagination v-model:current="usagesPagination.current" :total="usagesPagination.total" show-page-size @change="fetchUsages" />
      </div>
    </AModal>
  </div>
</template>
