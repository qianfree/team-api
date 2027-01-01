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
import { formatBilling } from '@/composables/useCurrency'

const loading = ref(false)
const redemptions = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })
const statusFilter = ref<string | undefined>('')

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: tr('finance.redemptions.colCode'), dataIndex: 'code', width: 150, render({ record }) { return h('span', { class: 'font-mono text-xs' }, record.code) } },
  { title: tr('monitor.col.type'), dataIndex: 'type', width: 80, render({ record }) {
    const labels: any = { quota: tr('finance.redemptions.typeQuota'), plan: tr('finance.redemptions.typePlan'), duration: tr('finance.redemptions.typeDuration') }
    return h(Tag, { size: 'small' }, () => labels[record.type] || record.type)
  }},
  { title: tr('finance.redemptions.colValue'), dataIndex: 'value', width: 100, render({ record }) { return record.type === 'quota' ? record.value.toLocaleString() : record.value } },
  { title: tr('finance.redemptions.colPlanId'), dataIndex: 'plan_id', width: 80 },
  { title: tr('finance.redemptions.colDurationDays'), dataIndex: 'duration_days', width: 80 },
  { title: tr('finance.redemptions.colBatch'), dataIndex: 'batch_no', width: 120 },
  { title: tr('finance.redemptions.colUsage'), dataIndex: 'usage', width: 90, render({ record }) { return `${record.used_count || 0}/${record.max_uses}` } },
  { title: tr('finance.redemptions.colExpiresAt'), dataIndex: 'expires_at', width: 170, render({ record }) { return record.expires_at?.substring(0, 19) || '-' } },
  { title: tr('monitor.col.status'), dataIndex: 'status', width: 80, render({ record }) {
    const map: Record<string, string | undefined> = { active: 'green', disabled: 'orangered', expired: undefined }
    const labels: Record<string, string> = { active: tr('monitor.state.enabled'), disabled: tr('monitor.state.disabled'), expired: tr('finance.common.expired') }
    return h(Tag, { color: map[record.status], size: 'small' }, () => labels[record.status] || record.status)
  }},
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 160, fixed: 'right',
    render({ record }) {
      const btns = [
        h(Button, { size: 'small', onClick: () => showUsageDetail(record) }, () => tr('finance.common.usageRecords')),
      ]
      if (record.status === 'active') {
        btns.push(h(Button, { size: 'small', status: 'warning', onClick: () => disableCode(record) }, () => tr('monitor.state.disabled')))
      }
      return h(Space, { size: 'small' }, () => btns)
    },
  },
]

async function fetchRedemptions() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (statusFilter.value) params.status = statusFilter.value
    const res = await request.get('/admin/redemptions', { params })
    const payload = res.data?.data
    const list = payload?.list || payload?.data || []
    redemptions.value = Array.isArray(list) ? list.filter(Boolean) : []
    pagination.total = payload?.total || 0
  } catch { /* interceptor handles error toast */ } finally { loading.value = false }
}

function disableCode(row: any) {
  request.put(`/admin/redemptions/${row.id}/disable`).then(() => {
    Message.success(tr('finance.redemptions.disabledMsg')); fetchRedemptions()
  }).catch(() => { /* interceptor handles error toast */ })
}

// Batch Create
const showCreateModal = ref(false)
const createForm = reactive({ count: 10, type: 'quota', value: 100, plan_id: null, duration_days: 30, max_uses: 1, expires_days: 90 })
const createLoading = ref(false)

async function handleCreate(done: () => void) {
  createLoading.value = true
  try {
    await request.post('/admin/redemptions', createForm)
    Message.success(tr('finance.redemptions.createdMsg', { count: createForm.count }))
    done(); fetchRedemptions()
  } catch { return false } finally { createLoading.value = false }
}

// === 使用记录（弹窗，按兑换码查看） ===
const showUsages = ref(false)
const usagesLoading = ref(false)
const usages = ref<any[]>([])
const usagesPagination = reactive({ current: 1, pageSize: 20, total: 0 })
const usageRedemptionId = ref<number>(0)
const usageCode = ref('')

function showUsageDetail(row: any) {
  usageRedemptionId.value = row.id
  usageCode.value = row.code
  showUsages.value = true; usagesPagination.current = 1; fetchUsages()
}

async function fetchUsages() {
  usagesLoading.value = true
  try {
    const res = await request.get('/admin/redemptions/usages', {
      params: { page: usagesPagination.current, page_size: usagesPagination.pageSize, redemption_id: usageRedemptionId.value },
    })
    const payload = res.data?.data
    usages.value = payload?.list || []
    usagesPagination.total = payload?.total || 0
  } catch { /* interceptor handles error toast */ } finally { usagesLoading.value = false }
}

// 弹窗内同一兑换码的类型/面值恒定，只保留兑换方与时间信息
const usageColumns: TableColumnData[] = [
  { title: tr('finance.redemptions.colTenantName'), dataIndex: 'tenant_name', width: 160 },
  { title: tr('finance.redemptions.colRedeemer'), dataIndex: 'username', width: 130 },
  { title: tr('finance.redemptions.colFaceValue'), dataIndex: 'value', width: 120, render({ record }) { return record.type === 'quota' ? formatBilling(record.value, 6, true) : '-' } },
  { title: tr('monitor.col.time'), dataIndex: 'created_at', width: 180, render({ record }) { return record.created_at?.substring(0, 19) || '-' } },
]

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminRedemptions' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchRedemptions()
})

onMounted(fetchRedemptions)

const { exporting, exportFile } = useExport({
  url: '/admin/redemptions/export',
  getFilters: () => ({
    status: statusFilter.value || undefined,
  }),
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.redemptions')" :description="$t('finance.redemptions.desc')">
      <template #actions>
        <ASelect v-model="statusFilter" :options="[
          { label: $t('channel.status.all'), value: '' }, { label: $t('finance.redemptions.statusActive'), value: 'active' },
          { label: $t('finance.redemptions.statusDisabled'), value: 'disabled' }, { label: $t('finance.common.expired'), value: 'expired' },
        ]" style="width: 120px" @change="() => { pagination.current = 1; fetchRedemptions() }" />
        <ADropdown trigger="hover">
          <AButton :loading="exporting">{{ $t('channel.action.export') }}</AButton>
          <template #content>
            <ADoption @click="exportFile('csv')">{{ $t('channel.list.exportCsv') }}</ADoption>
            <ADoption @click="exportFile('xlsx')">{{ $t('channel.list.exportExcel') }}</ADoption>
          </template>
        </ADropdown>
        <AButton type="primary" @click="showCreateModal = true">{{ $t('finance.redemptions.generate') }}</AButton>
      </template>
    </PageHeader>

    <ACard :bordered="false">
      <ResponsiveTable
        :columns="columns"
        :data="redemptions"
        :loading="loading"
        row-key="id"
        :scroll="{ x: 1270 }"
        card-title-key="code"
        card-subtitle-key="type"
        card-badge-key="status"
        :card-fields="['value', 'usage', 'batch_no', 'duration_days', 'plan_id']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchRedemptions" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchRedemptions() }" />
      </div>
    </ACard>

    <AModal v-model:visible="showCreateModal" :title="$t('finance.redemptions.batchTitle')" :width="450" :mask-closable="false" :on-before-ok="handleCreate" :ok-loading="createLoading">
      <AForm :model="createForm" :auto-label-width="true" layout="vertical">
        <AFormItem :label="$t('finance.redemptions.labelCount')"><AInputNumber v-model="createForm.count" :min="1" :max="1000" class="w-full" /></AFormItem>
        <AFormItem :label="$t('monitor.col.type')">
          <ASelect v-model="createForm.type" :options="[
            { label: $t('finance.redemptions.typeQuota'), value: 'quota' }, { label: $t('finance.redemptions.typePlanDuration'), value: 'plan' }, { label: $t('finance.redemptions.colDurationDays'), value: 'duration' },
          ]" />
        </AFormItem>
        <AFormItem v-if="createForm.type === 'quota'" :label="$t('finance.redemptions.labelQuotaValue')"><AInputNumber v-model="createForm.value" :min="0" class="w-full" /></AFormItem>
        <AFormItem v-if="createForm.type === 'plan'" :label="$t('finance.redemptions.colPlanId')"><AInputNumber v-model="createForm.plan_id" :min="1" class="w-full" :placeholder="$t('finance.redemptions.colPlanId')" /></AFormItem>
        <AFormItem v-if="createForm.type === 'duration'" :label="$t('finance.redemptions.labelDays')"><AInputNumber v-model="createForm.duration_days" :min="1" class="w-full" /></AFormItem>
        <AFormItem :label="$t('finance.redemptions.labelMaxUses')" :extra="$t('finance.redemptions.maxUsesHint')">
          <AInputNumber v-model="createForm.max_uses" :min="1" :max="100000" class="w-full" />
        </AFormItem>
        <AFormItem :label="$t('finance.redemptions.labelExpiresDays')"><AInputNumber v-model="createForm.expires_days" :min="1" :max="730" class="w-full" /></AFormItem>
      </AForm>
    </AModal>

    <!-- Usages Modal -->
    <AModal v-model:visible="showUsages" :title="`${$t('finance.common.usageRecords')} · ${usageCode}`" :width="700" :footer="false">
      <ATable :columns="usageColumns" :data="usages" :loading="usagesLoading" :pagination="false" row-key="id" />
      <div class="mt-4 flex justify-end">
        <APagination v-model:current="usagesPagination.current" v-model:page-size="usagesPagination.pageSize" :total="usagesPagination.total" show-page-size @change="fetchUsages" @page-size-change="() => { usagesPagination.current = 1; fetchUsages() }" />
      </div>
    </AModal>
  </div>
</template>
