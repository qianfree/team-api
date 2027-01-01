<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import {
  Tag, Button, Space, Message, Modal,
} from '@arco-design/web-vue'
import { IconSearch } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { formatDateTime } from '@/utils/format'
import { useExport } from '@/composables/useExport'
import { useDayShortcuts } from '@/composables/useDateRange'
import { useTenantOptions } from '@/composables/useTenantOptions'
import { formatOrder } from '@/composables/useCurrency'
import { hasPermission } from '@/utils/permission'

const dayShortcuts = useDayShortcuts()
const { tenantOptions, fetchTenantOptions, handleTenantSearch } = useTenantOptions()

const loading = ref(false)
const orders = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })
const statusFilter = ref<string | undefined>(undefined)
const tenantFilter = ref<number | undefined>(undefined)
const orderNoFilter = ref('')
// 时间范围（YYYY-MM-DD 闭区间），缺省查全部
const dateRange = ref<string[] | undefined>(undefined)
const statusOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('finance.orders.status.pending'), value: 'pending' }, { label: tr('finance.orders.status.paid'), value: 'paid' },
  { label: tr('finance.orders.status.fulfilled'), value: 'fulfilled' }, { label: tr('finance.common.expired'), value: 'expired' },
  { label: tr('finance.orders.status.cancelled'), value: 'cancelled' }, { label: tr('finance.orders.status.refunding'), value: 'refunding' },
  { label: tr('finance.orders.status.refunded'), value: 'refunded' },
]

const statusTagColor: Record<string, string> = {
  pending: 'orangered', paid: 'arcoblue', fulfilled: 'green',
  expired: undefined, cancelled: undefined, refunding: 'orangered', refunded: 'red', refund_failed: 'red',
}
const statusLabel: Record<string, string> = {
  pending: tr('finance.orders.status.pending'), paid: tr('finance.orders.status.paid'), fulfilled: tr('finance.orders.status.fulfilled'), expired: tr('finance.common.expired'),
  cancelled: tr('finance.orders.status.cancelled'), refunding: tr('finance.orders.status.refunding'), refunded: tr('finance.orders.status.refunded'), refund_failed: tr('finance.orders.status.refund_failed'),
}
const orderTypeLabel: Record<string, string> = {
  new_plan: tr('finance.orders.type.new_plan'), renew: tr('finance.orders.type.renew'), upgrade: tr('finance.orders.type.upgrade'), downgrade: tr('finance.orders.type.downgrade'), recharge: tr('finance.orders.type.recharge'),
}

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: tr('finance.orders.colOrderNo'), dataIndex: 'order_no', width: 170, ellipsis: true, tooltip: true },
  {
    title: tr('monitor.col.tenant'), dataIndex: 'tenant_name', width: 150, ellipsis: true, tooltip: true,
    render({ record }) { return `[${record.tenant_id}]${record.tenant_name}` },
  },
  {
    title: tr('monitor.col.type'), dataIndex: 'order_type', width: 80,
    render({ record }) { return h(Tag, { size: 'small' }, () => orderTypeLabel[record.order_type] || record.order_type) },
  },
  {
    title: tr('tenant.tx.colAmount'), dataIndex: 'final_amount', width: 100,
    render({ record }) { return formatOrder(record.final_amount, 2) },
  },
  { title: tr('finance.orders.colChannel'), dataIndex: 'payment_channel', width: 90 },
  {
    title: tr('monitor.col.status'), dataIndex: 'status', width: 90,
    render({ record }) { return h(Tag, { color: statusTagColor[record.status], size: 'small' }, () => statusLabel[record.status] || record.status) },
  },
  {
    title: tr('finance.common.colCreatedAt'), dataIndex: 'created_at', width: 180,
    render({ record }) {
      return h('span', { style: 'white-space:nowrap;font-variant-numeric:tabular-nums' }, formatDateTime(record.created_at))
    },
  },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 120, fixed: 'right',
    render({ record }) {
      const btns: any[] = []
      // 退款/手动完成同一权限点（服务端 rbac 对 /refund 与 /complete 均映射 order:refund）
      if (hasPermission('order:refund')) {
        if (record.status === 'pending') {
          btns.push(h(Button, { size: 'small', status: 'success', onClick: () => handleComplete(record) }, () => tr('finance.orders.complete')))
        }
        if (record.status === 'paid' || record.status === 'fulfilled') {
          btns.push(h(Button, { size: 'small', status: 'warning', onClick: () => openRefundModal(record) }, () => tr('finance.orders.refund')))
        }
      }
      return h(Space, { size: 'small' }, () => btns)
    },
  },
]

async function fetchOrders() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (statusFilter.value) params.status = statusFilter.value
    if (tenantFilter.value) params.tenant_id = tenantFilter.value
    if (orderNoFilter.value.trim()) params.order_no = orderNoFilter.value.trim()
    if (dateRange.value?.[0]) params.start_date = dateRange.value[0]
    if (dateRange.value?.[1]) params.end_date = dateRange.value[1]
    const res = await request.get('/admin/orders', { params })
    const data = res.data?.data
    orders.value = data?.list || []
    pagination.total = data?.total || 0
  } catch { /* interceptor handles error toast */ } finally { loading.value = false }
}

// === Refund Modal ===
const showRefundModal = ref(false)
const refundOrderId = ref<number | null>(null)
const refundAmount = ref(0)
const refundForm = reactive({ reason: '' })
const refundLoading = ref(false)

function openRefundModal(row: any) {
  refundOrderId.value = row.id
  refundAmount.value = Number(row.final_amount)
  refundForm.reason = ''
  showRefundModal.value = true
}

async function handleRefund(done: () => void) {
  if (!refundForm.reason.trim()) { Message.warning(tr('finance.orders.reasonRequired')); return }
  refundLoading.value = true
  try {
    await request.post(`/admin/orders/${refundOrderId.value}/refund`, { reason: refundForm.reason })
    Message.success(tr('finance.orders.refundStarted'))
    done(); fetchOrders()
  } catch { return false } finally { refundLoading.value = false }
}

// 手动完成订单：标记已支付并立即履约（充值按原价入账 / 套餐立即生效），
// 适用于线下收款等已实际收款的场景，操作会以 ADMIN_管理员ID 记入支付流水号
function handleComplete(row: any) {
  const typeText = orderTypeLabel[row.order_type] || row.order_type
  Modal.confirm({
    title: tr('finance.orders.completeTitle'),
    content: tr('finance.orders.completeContent', { no: row.order_no, type: typeText, amount: formatOrder(row.final_amount, 2) }),
    okText: tr('finance.orders.completeOk'),
    okButtonProps: { status: 'warning' },
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.post(`/admin/orders/${row.id}/complete`)
        Message.success(tr('finance.orders.completedMsg'))
        fetchOrders()
      } catch { /* interceptor handles error toast */ }
    },
  })
}

function resetAndFetch() {
  pagination.current = 1
  fetchOrders()
}

function handleReset() {
  orderNoFilter.value = ''
  tenantFilter.value = undefined
  statusFilter.value = undefined
  dateRange.value = undefined
  resetAndFetch()
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminOrders' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchOrders()
})

onMounted(() => {
  fetchTenantOptions()
  fetchOrders()
})

const { exporting, exportFile } = useExport({
  url: '/admin/orders/export',
  getFilters: () => ({
    status: statusFilter.value,
    tenant_id: tenantFilter.value,
    order_no: orderNoFilter.value.trim(),
    start_date: dateRange.value?.[0],
    end_date: dateRange.value?.[1],
  }),
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.orders')" :description="$t('finance.orders.desc')">
      <template #actions>
        <ADropdown trigger="hover">
          <AButton :loading="exporting">{{ $t('channel.action.export') }}</AButton>
          <template #content>
            <ADoption @click="exportFile('csv')">{{ $t('channel.list.exportCsv') }}</ADoption>
            <ADoption @click="exportFile('xlsx')">{{ $t('channel.list.exportExcel') }}</ADoption>
          </template>
        </ADropdown>
      </template>
    </PageHeader>

    <ACard :bordered="false" class="mb-4">
      <div class="filter-bar">
        <!-- 时间范围恒为首个筛选条件 -->
        <ResponsiveRangePicker
          v-model="dateRange"
          format="YYYY-MM-DD"
          :shortcuts="dayShortcuts"
          shortcuts-position="bottom"
          style="width: 260px"
          allow-clear
          @change="resetAndFetch"
        />
        <ASelect
          v-model="tenantFilter"
          :options="tenantOptions"
          :placeholder="$t('monitor.col.tenant')"
          allow-search
          allow-clear
          :filter-option="false"
          style="width: 200px"
          @search="handleTenantSearch"
          @change="resetAndFetch"
          @clear="resetAndFetch"
        />
        <AInput v-model="orderNoFilter" :placeholder="$t('finance.orders.colOrderNo')" allow-clear style="width: 200px" @clear="resetAndFetch" @keydown.enter="resetAndFetch" />
        <ASelect v-model="statusFilter" :options="statusOptions" :placeholder="$t('monitor.col.status')" style="width: 130px" allow-clear @change="resetAndFetch" />
        <div class="filter-actions">
          <AButton type="primary" @click="resetAndFetch"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</AButton>
          <AButton @click="handleReset">{{ $t('monitor.action.reset') }}</AButton>
        </div>
      </div>
    </ACard>

    <ACard :bordered="false">
      <ResponsiveTable
        :columns="columns"
        :data="orders"
        :loading="loading"
        row-key="id"
        :scroll="{ x: 1050 }"
        card-title-key="order_no"
        card-badge-key="status"
        card-subtitle-key="created_at"
        :card-fields="['order_type', 'final_amount', 'payment_channel', 'tenant_name']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchOrders" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchOrders() }" />
      </div>
    </ACard>

    <!-- Refund Modal -->
    <AModal v-model:visible="showRefundModal" :title="$t('finance.orders.refundTitle')" :width="450" :mask-closable="false" :on-before-ok="handleRefund" :ok-loading="refundLoading">
      <AForm :model="refundForm" :auto-label-width="true" layout="vertical">
        <AFormItem :label="$t('finance.orders.refundAmount')">
          <span class="text-red-500 font-medium">{{ formatOrder(refundAmount, 2) }}</span>
        </AFormItem>
        <AFormItem :label="$t('finance.orders.refundReason')" required>
          <AInput v-model="refundForm.reason" type="textarea" :auto-size="{ minRows: 3, maxRows: 5 }" :placeholder="$t('finance.orders.reasonRequired')" />
        </AFormItem>
      </AForm>
    </AModal>
  </div>
</template>

<style scoped>
/* 筛选栏样式统一由全局 .filter-bar / .filter-actions 提供（src/styles/components.css） */
</style>
