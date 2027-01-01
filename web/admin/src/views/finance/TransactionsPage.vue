<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import { Tag } from '@arco-design/web-vue'
import { IconSearch } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { useDayShortcuts } from '@/composables/useDateRange'
import { useTenantOptions } from '@/composables/useTenantOptions'
import { formatBilling } from '@/composables/useCurrency'

const dayShortcuts = useDayShortcuts()
const { tenantOptions, fetchTenantOptions, handleTenantSearch } = useTenantOptions()

const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({
  current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50],
})

const filterTenantId = ref<number | undefined>(undefined)
const filterType = ref<string | undefined>(undefined)
// 时间范围（YYYY-MM-DD 闭区间），缺省查全部
const dateRange = ref<string[] | undefined>(undefined)

const typeOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('finance.tx.type.consume'), value: 'consume' },
  { label: tr('finance.tx.type.recharge'), value: 'recharge' },
  { label: tr('finance.tx.type.redemption'), value: 'redemption' },
  { label: tr('finance.tx.type.refund'), value: 'refund' },
  { label: tr('finance.tx.type.adjust'), value: 'adjust' },
]

const typeTagColor: Record<string, string> = {
  consume: 'orangered', recharge: 'green', redemption: 'green', refund: 'cyan', adjust: 'arcoblue',
}
const typeLabel: Record<string, string> = {
  consume: tr('finance.tx.type.consume'), recharge: tr('finance.tx.type.recharge'), redemption: tr('finance.tx.type.redemption'), refund: tr('finance.tx.type.refund'), adjust: tr('finance.tx.type.adjust'),
}

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 80 },
  { title: tr('monitor.col.tenant'), dataIndex: 'tenant_name', width: 120, ellipsis: true, tooltip: true },
  { title: tr('tenant.tx.colUser'), dataIndex: 'username', width: 120, ellipsis: true, tooltip: true },
  {
    title: tr('monitor.col.type'), dataIndex: 'type', width: 80,
    render({ record }) {
      return h(Tag, { color: typeTagColor[record.type], size: 'small' }, () => typeLabel[record.type] || record.type)
    },
  },
  {
    title: tr('tenant.tx.colAmount'), dataIndex: 'amount', width: 130,
    render({ record }) {
      const amount = record.amount || 0
      const color = amount > 0 ? 'rgb(var(--green-6))' : amount < 0 ? 'rgb(var(--red-6))' : undefined
      // bil 层本位币金额：showSign 自动带 +/- 符号（同时修复负数缺失负号的问题）
      return h('span', { style: { color, fontWeight: 500, fontFamily: 'monospace' } }, formatBilling(amount, 6, true))
    },
  },
  {
    title: tr('tenant.tx.colBalanceAfter'), dataIndex: 'balance_after', width: 130,
    render({ record }) { return formatBilling(record.balance_after || 0, 6) },
  },
  { title: tr('tenant.tx.colDescription'), dataIndex: 'description', width: 180, ellipsis: true, tooltip: true },
  { title: tr('monitor.col.model'), dataIndex: 'model_name', width: 140, ellipsis: true, tooltip: true },
  { title: tr('monitor.col.time'), dataIndex: 'created_at', width: 170 },
]

async function fetchData() {
  loading.value = true
  try {
    const params: Record<string, any> = { page: pagination.current, page_size: pagination.pageSize }
    if (filterTenantId.value) params.tenant_id = filterTenantId.value
    if (filterType.value) params.type = filterType.value
    if (dateRange.value?.[0]) params.start_date = dateRange.value[0]
    if (dateRange.value?.[1]) params.end_date = dateRange.value[1]
    const res: any = await request.get('/admin/transactions', { params })
    const raw = res.data?.data
    data.value = raw?.list || []
    pagination.total = raw?.total || 0
  } catch {
    data.value = []
    pagination.total = 0
  } finally { loading.value = false }
}

function resetAndFetch() {
  pagination.current = 1
  fetchData()
}

function handleReset() {
  filterTenantId.value = undefined
  filterType.value = undefined
  dateRange.value = undefined
  resetAndFetch()
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminTransactions' })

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
  fetchTenantOptions()
  fetchData()
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.transactions')" :description="$t('finance.tx.desc')" />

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
          v-model="filterTenantId"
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
        <ASelect v-model="filterType" :options="typeOptions" :placeholder="$t('monitor.col.type')" style="width: 120px" allow-clear @change="resetAndFetch" />
        <div class="filter-actions">
          <AButton type="primary" @click="resetAndFetch"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</AButton>
          <AButton @click="handleReset">{{ $t('monitor.action.reset') }}</AButton>
        </div>
      </div>
    </ACard>

    <ACard :bordered="false">
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        :scroll="{ x: 1200 }"
        :bordered="false"
        :stripe="true"
        size="small"
        row-key="id"
        card-title-key="username"
        card-subtitle-key="tenant_name"
        card-badge-key="type"
        :card-fields="[
          { key: 'amount' },
          { key: 'balance_after' },
          { key: 'created_at' },
          { key: 'description', full: true },
          { key: 'model_name' },
        ]"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchData" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchData() }" />
      </div>
    </ACard>
  </div>
</template>

<style scoped>
/* 筛选栏样式统一由全局 .filter-bar / .filter-actions 提供（src/styles/components.css） */
.table-footer {
  display: flex;
  justify-content: flex-end;
  padding-top: 16px;
}
</style>
