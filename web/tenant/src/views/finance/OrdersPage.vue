<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount, inject, computed, h } from 'vue'
import { useRouter } from 'vue-router'
import type { DataTableColumns } from 'naive-ui'
import { NButton, NDropdown } from 'naive-ui'
import Icon from '@/components/common/Icon.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import { renderBadge, formatMoney, tableScrollX } from '@/utils/renderUtils'
import request from '@/utils/request'
import { dispatchPayment } from '@/utils/payment'
import { useExport } from '@/composables/useExport'
import { tr } from '@/i18n'

const loading = ref(false)
const orders = ref<any[]>([])
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const statusFilter = ref('')

// 导出格式下拉选项（NDropdown 默认 teleport 到 body，避免被 .card 的 backdrop-filter
// stacking context 困住而被下方表格面板遮挡）
const exportDropdownOptions = [
  { label: tr('layout.export.csv'), key: 'csv' },
  { label: tr('layout.export.excel'), key: 'xlsx' },
]

function handleExport(format: string | number) {
	exportFile(format as 'csv' | 'xlsx')
}
const { exporting, exportFile } = useExport({
	url: '/tenant/orders/export',
	getFilters: () => ({
		status: statusFilter.value,
	}),
})

// 订单类型枚举显示名：键保持原值，未知值回退原值（recharge 与交易类型共用词条）
const orderTypeLabel = computed<Record<string, string>>(() => ({
  new_plan: tr('finance.order.typeNewPlan'),
  renew: tr('finance.order.typeRenew'),
  upgrade: tr('finance.order.typeUpgrade'),
  downgrade: tr('finance.order.typeDowngrade'),
  recharge: tr('finance.tx.typeRecharge'),
}))

// 订单状态枚举显示名：键保持原值，未知值回退原值
const statusLabel = computed<Record<string, string>>(() => ({
  pending: tr('finance.order.statusPending'),
  paid: tr('finance.order.statusPaid'),
  fulfilled: tr('finance.order.statusFulfilled'),
  expired: tr('finance.order.statusExpired'),
  cancelled: tr('finance.order.statusCancelled'),
  refunding: tr('finance.order.statusRefunding'),
  refunded: tr('finance.order.statusRefunded'),
  refund_failed: tr('finance.order.statusRefundFailed'),
}))

const statusBadgeClass: Record<string, string> = {
  pending: 'badge-warning',
  paid: 'badge-primary',
  fulfilled: 'badge-success',
  expired: 'badge-gray',
  cancelled: 'badge-gray',
  refunding: 'badge-warning',
  refunded: 'badge-danger',
  refund_failed: 'badge-danger',
}

const statusFilterOptions = computed(() => [
  { label: tr('finance.tx.all'), value: '' },
  { label: tr('finance.order.statusPending'), value: 'pending' },
  { label: tr('finance.order.filterFulfilled'), value: 'fulfilled' },
  { label: tr('finance.order.statusCancelled'), value: 'cancelled' },
])

async function fetchOrders() {
  loading.value = true
  try {
    const params: any = { page: page.value, page_size: pageSize.value }
    if (statusFilter.value) params.status = statusFilter.value
    const res = await request.get('/tenant/orders', { params })
    const raw = res.data?.data
    orders.value = Array.isArray(raw) ? raw : (raw?.data || raw?.list || [])
    total.value = raw?.total || 0
  } catch (e) {
    // interceptor handles error toast
  } finally {
    loading.value = false
  }
}

async function handlePay(order: any) {
  try {
    // 后端 OrderPay 要求必传支付渠道：优先用订单留存的渠道，缺失时兜底 epay
    const res: any = await request.post(`/tenant/orders/${order.id}/pay`, {
      payment_channel: order.payment_channel || 'epay',
      payment_method: order.payment_method || 'alipay',
    })
    const data = res.data?.data
    if (data?.payment_url) {
      // 整页跳转易支付收银台完成付款
      dispatchPayment(data)
      return
    }
    fetchOrders()
  } catch (e) {
    // interceptor handles error toast
  }
}

async function handleCancel(order: any) {
  try {
    await request.post(`/tenant/orders/${order.id}/cancel`)
    fetchOrders()
  } catch (e) {
    // interceptor handles error toast
  }
}

// NDataTable 列定义
const columns = computed<DataTableColumns<any>>(() => [
  {
    title: tr('finance.order.colOrderNo'),
    key: 'order_no',
    width: 180,
    render: (row) => h('span', { class: 'font-mono text-xs text-ink-2' }, row.order_no),
  },
  {
    title: tr('finance.tx.type'),
    key: 'order_type',
    width: 110,
    render: (row) => h('span', { class: 'font-medium text-ink' }, orderTypeLabel.value[row.order_type] || row.order_type),
  },
  {
    title: tr('finance.tx.amount'),
    key: 'final_amount',
    width: 150,
    // 有折扣时补充划线原价，说明实付为何低于面额（档位折扣 + 优惠码均计入 discount_amount）
    render: (row) => {
      const final = h('span', { class: 'font-medium' }, formatMoney(row.final_amount, { currency: 'CNY', precision: 2 }))
      if (!(Number(row.discount_amount) > 0)) return final
      return h('div', { class: 'leading-tight' }, [
        final,
        h('div', { class: 'text-xs text-ink-3 line-through' }, formatMoney(row.amount, { currency: 'CNY', precision: 2 })),
      ])
    },
  },
  {
    title: tr('finance.order.status'),
    key: 'status',
    width: 110,
    render: (row) => renderBadge(row.status, statusLabel.value, statusBadgeClass),
  },
  {
    title: tr('finance.order.createdAt'),
    key: 'created_at',
    width: 170,
    render: (row) => h('span', { class: 'text-xs text-ink-3' }, row.created_at ? new Date(row.created_at).toLocaleString() : '-'),
  },
  {
    title: tr('finance.order.actions'),
    key: 'actions',
    width: 120,
    align: 'right',
    render: (row) =>
      h('div', { class: 'flex items-center justify-end gap-2' }, [
        row.status === 'pending'
          ? h(NButton, { size: 'small', type: 'primary', onClick: () => handlePay(row) }, { default: () => tr('finance.order.pay') })
          : null,
        row.status === 'pending'
          ? h(NButton, { size: 'small', onClick: () => handleCancel(row) }, { default: () => tr('common.action.cancel') })
          : null,
      ]),
  },
])

function handlePageSizeChange() {
  page.value = 1
  fetchOrders()
}

const router = useRouter()
const registerBackButton = inject<(config: { title: string; handler: () => void }) => void>('registerBackButton')
const unregisterBackButton = inject<() => void>('unregisterBackButton')

onMounted(() => {
  registerBackButton?.({
    title: tr('finance.common.backToWallet'),
    handler: () => router.push('/tenant/wallet'),
  })
  fetchOrders()
})

onBeforeUnmount(() => {
  unregisterBackButton?.()
})
</script>

<template>
  <div class="viewport-table-page">
    <div class="page-header">
      <div class="flex items-center justify-between">
        <div>
          <h2 class="page-title">{{ $t('route.orders.title') }}</h2>
          <p class="page-description">{{ $t('finance.order.description') }}</p>
        </div>
        <!-- Export dropdown -->
        <n-dropdown trigger="click" :options="exportDropdownOptions" @select="handleExport">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="exporting">
            <Icon v-if="exporting" name="refresh" size="sm" class="animate-spin" />
            <Icon v-else name="download" size="sm" />
            {{ $t('layout.export.button') }}
            <Icon name="chevronDown" size="xs" />
          </button>
        </n-dropdown>
      </div>
    </div>

    <!-- Filters -->
    <div class="flex items-center gap-3 mb-4">
      <div v-for="opt in statusFilterOptions" :key="opt.value">
        <button
          class="tab"
          :class="{ 'tab-active': statusFilter === opt.value }"
          @click="statusFilter = opt.value; page = 1; fetchOrders()"
        >
          {{ opt.label }}
        </button>
      </div>
    </div>


    <!-- Table -->
    <div class="viewport-table-panel p-0 overflow-hidden">
      <ResponsiveDataTable
        remote
        fill-height
        v-model:page="page"
        v-model:page-size="pageSize"
        :item-count="total"
        :page-sizes="[10, 20, 50, 100]"
        show-size-picker
        :loading="loading"
        :columns="columns"
        :scroll-x="tableScrollX(columns)"
        :data="orders"
        :row-key="(row: any) => row.id"
        card-title-key="order_no"
        card-badge-key="status"
        card-subtitle-key="created_at"
        :card-fields="['order_type', 'final_amount']"
        card-actions-key="actions"
        @update:page="fetchOrders"
        @update:page-size="handlePageSizeChange"
      >
        <template #empty>
          <div class="empty-state">
            <Icon name="document" size="xl" class="empty-state-icon text-ink-weak" />
            <p class="empty-state-title">{{ $t('finance.order.emptyTitle') }}</p>
            <p class="empty-state-description">{{ $t('finance.order.emptyDescription') }}</p>
          </div>
        </template>
      </ResponsiveDataTable>
    </div>
  </div>
</template>

<style scoped>
.tabs {
  display: flex;
  gap: 0.25rem;
  padding: 0.25rem;
  border-radius: 0.75rem;
  background: var(--color-surface-3);
}
.tab {
  border-radius: 0.5rem;
  padding: 0.5rem 1rem;
  font-size: 0.875rem;
  font-weight: 500;
  color: var(--color-ink-2);
  transition: all 0.15s;
  cursor: pointer;
  border: none;
  background: transparent;
}
.tab-active {
  background: white;
  color: var(--color-ink);
  box-shadow: 0 1px 2px rgba(0,0,0,0.05);
}

.modal-enter-active,
.modal-leave-active {
  transition: opacity 250ms ease-out;
}
.modal-enter-active .modal-content,
.modal-leave-active .modal-content {
  transition: transform 250ms ease-out, opacity 250ms ease-out;
}
.modal-enter-from,
.modal-leave-to {
  opacity: 0;
}
.modal-enter-from .modal-content {
  transform: scale(0.95);
  opacity: 0;
}
.modal-leave-to .modal-content {
  transform: scale(0.95);
  opacity: 0;
}
</style>
