<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import {
  Tag, Button, Space, Message, Modal,
} from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'

// ============================================================
// Stats
// ============================================================
const stats = reactive({
  total: 0, pending: 0, acknowledged: 0, in_progress: 0, resolved: 0, closed: 0,
})

async function fetchStats() {
  try {
    const res = await request.get('/admin/feedbacks/stats')
    const d = res.data?.data
    if (d) {
      stats.total = d.total || 0
      stats.pending = d.pending || 0
      stats.acknowledged = d.acknowledged || 0
      stats.in_progress = d.in_progress || 0
      stats.resolved = d.resolved || 0
      stats.closed = d.closed || 0
    }
  } catch { /* auto-displayed */ }
}

const statCards = [
  { key: 'total', label: tr('operation.feedback.statTotal'), color: '' },
  { key: 'pending', label: tr('operation.feedback.status.pending'), color: 'arcoblue' },
  { key: 'in_progress', label: tr('operation.feedback.status.in_progress'), color: 'orangered' },
  { key: 'resolved', label: tr('operation.feedback.status.resolved'), color: 'green' },
  { key: 'closed', label: tr('operation.feedback.status.closed'), color: '' },
]

// ============================================================
// List
// ============================================================
const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })

const filters = reactive({ status: '' as string, category: '' as string, priority: '' as string })

const categoryLabelMap: Record<string, string> = { bug_report: tr('operation.feedback.category.bug_report'), feature_request: tr('operation.feedback.category.feature_request'), suggestion: tr('operation.feedback.category.suggestion'), complaint: tr('operation.feedback.category.complaint') }
const categoryColorMap: Record<string, string> = { bug_report: 'orangered', feature_request: 'arcoblue', suggestion: 'green', complaint: 'red' }
const statusLabelMap: Record<string, string> = { pending: tr('operation.feedback.status.pending'), acknowledged: tr('operation.feedback.status.acknowledged'), in_progress: tr('operation.feedback.status.in_progress'), resolved: tr('operation.feedback.status.resolved'), closed: tr('operation.feedback.status.closed') }
const statusColorMap: Record<string, string> = { pending: 'arcoblue', acknowledged: 'cyan', in_progress: 'orangered', resolved: 'green', closed: undefined }
const priorityLabelMap: Record<string, string> = { low: tr('operation.feedback.priority.low'), normal: tr('operation.feedback.priority.normal'), high: tr('operation.feedback.priority.high'), critical: tr('operation.feedback.priority.critical') }
const priorityColorMap: Record<string, string> = { low: undefined, normal: 'arcoblue', high: 'orangered', critical: 'red' }

const statusOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('operation.feedback.status.pending'), value: 'pending' },
  { label: tr('operation.feedback.status.acknowledged'), value: 'acknowledged' },
  { label: tr('operation.feedback.status.in_progress'), value: 'in_progress' },
  { label: tr('operation.feedback.status.resolved'), value: 'resolved' },
  { label: tr('operation.feedback.status.closed'), value: 'closed' },
]
const categoryOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('operation.feedback.category.bug_report'), value: 'bug_report' },
  { label: tr('operation.feedback.category.feature_request'), value: 'feature_request' },
  { label: tr('operation.feedback.category.suggestion'), value: 'suggestion' },
  { label: tr('operation.feedback.category.complaint'), value: 'complaint' },
]
const priorityOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('operation.feedback.priority.low'), value: 'low' },
  { label: tr('operation.feedback.priority.normal'), value: 'normal' },
  { label: tr('operation.feedback.priority.high'), value: 'high' },
  { label: tr('operation.feedback.priority.critical'), value: 'critical' },
]
const replyStatusOptions = [
  { label: tr('operation.feedback.status.acknowledged'), value: 'acknowledged' },
  { label: tr('operation.feedback.status.in_progress'), value: 'in_progress' },
  { label: tr('operation.feedback.status.resolved'), value: 'resolved' },
  { label: tr('operation.feedback.status.closed'), value: 'closed' },
]

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('monitor.col.tenant'), dataIndex: 'tenant_name', width: 120, ellipsis: true, tooltip: true },
  { title: tr('tenant.tx.colUser'), dataIndex: 'user_display_name', width: 100, ellipsis: true, tooltip: true },
  { title: tr('operation.feedback.colCategory'), dataIndex: 'category', width: 90, render({ record }) {
    return h(Tag, { color: categoryColorMap[record.category] || undefined, size: 'small' }, () => categoryLabelMap[record.category] || record.category)
  }},
  { title: tr('operation.feedback.colPriority'), dataIndex: 'priority', width: 80, render({ record }) {
    return h(Tag, { color: priorityColorMap[record.priority] || undefined, size: 'small' }, () => priorityLabelMap[record.priority] || record.priority)
  }},
  { title: tr('operation.common.colTitle'), dataIndex: 'title', width: 200, ellipsis: true, tooltip: true },
  { title: tr('monitor.col.status'), dataIndex: 'status', width: 90, render({ record }) {
    return h(Tag, { color: statusColorMap[record.status] || undefined, size: 'small' }, () => statusLabelMap[record.status] || record.status)
  }},
  { title: tr('operation.common.colCreatedAt'), dataIndex: 'created_at', width: 160 },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 200, fixed: 'right',
    render({ record }) {
      return h(Space, { size: 'small' }, () => [
        h(Button, { size: 'small', type: 'text', onClick: () => openDetail(record) }, () => tr('operation.common.view')),
        record.status !== 'closed' && record.status !== 'resolved'
          ? h(Button, { size: 'small', type: 'text', status: 'success', onClick: () => openReplyModal(record) }, () => tr('operation.common.reply'))
          : null,
        h(Button, { size: 'small', type: 'text', onClick: () => openStatusModal(record) }, () => tr('monitor.col.status')),
      ])
    },
  },
]

async function fetchList() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (filters.status) params.status = filters.status
    if (filters.category) params.category = filters.category
    if (filters.priority) params.priority = filters.priority
    const res = await request.get('/admin/feedbacks', { params })
    const d = res.data?.data
    data.value = d?.list || []
    pagination.total = d?.total || 0
  } catch { /* auto-displayed */ } finally {
    loading.value = false
  }
}

function onFilterChange() {
  pagination.current = 1
  fetchList()
}

// ============================================================
// Detail Modal
// ============================================================
const showDetailModal = ref(false)
const detailRecord = ref<any>(null)

function openDetail(row: any) {
  detailRecord.value = row
  showDetailModal.value = true
}

// ============================================================
// Reply Drawer
// ============================================================
const showReplyModal = ref(false)
const replyLoading = ref(false)
const replyForm = reactive({ reply: '', status: 'acknowledged' as string, resolution: '' })
const replyingId = ref<number | null>(null)

function openReplyModal(row: any) {
  replyingId.value = row.id
  Object.assign(replyForm, { reply: '', status: 'acknowledged', resolution: '' })
  showReplyModal.value = true
}

async function handleReply() {
  if (!replyForm.reply.trim()) { Message.warning(tr('operation.common.replyRequired')); return }
  replyLoading.value = true
  try {
    await request.post(`/admin/feedbacks/${replyingId.value}/reply`, replyForm)
    Message.success(tr('operation.common.repliedMsg'))
    showReplyModal.value = false
    fetchList()
    fetchStats()
  } catch { /* auto-displayed */ } finally {
    replyLoading.value = false
  }
}

// ============================================================
// Update Status Modal
// ============================================================
const showStatusModal = ref(false)
const statusLoading = ref(false)
const statusForm = reactive({ status: '' as string, priority: '' as string })
const statusId = ref<number | null>(null)

function openStatusModal(row: any) {
  statusId.value = row.id
  Object.assign(statusForm, { status: row.status, priority: row.priority })
  showStatusModal.value = true
}

async function handleStatusUpdate() {
  if (!statusForm.status) { Message.warning(tr('operation.feedback.statusRequired')); return }
  statusLoading.value = true
  try {
    await request.put(`/admin/feedbacks/${statusId.value}/status`, statusForm)
    Message.success(tr('operation.common.statusUpdatedMsg'))
    showStatusModal.value = false
    fetchList()
    fetchStats()
  } catch { /* auto-displayed */ } finally {
    statusLoading.value = false
  }
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminFeedback' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchStats()
  fetchList()
})

onMounted(() => { fetchStats(); fetchList() })
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.feedback')" :description="$t('operation.feedback.desc')" />

    <!-- Stats Cards -->
    <div class="grid grid-cols-5 gap-4 mb-4 max-md:grid-cols-3 max-md:gap-3">
      <ACard v-for="card in statCards" :key="card.key" :bordered="false" class="text-center">
        <div class="text-3xl font-bold" :class="card.color ? `text-${card.color}-500` : 'text-gray-700'">
          {{ (stats as any)[card.key] || 0 }}
        </div>
        <div class="text-sm text-gray-500 mt-1">{{ card.label }}</div>
      </ACard>
    </div>

    <ACard :bordered="false">
      <template #title>
        <div class="flex items-center justify-between w-full">
          <span>{{ $t('operation.feedback.listTitle') }}</span>
          <div class="flex gap-2">
            <ASelect v-model="filters.status" :options="statusOptions" style="width: 110px" allow-clear :placeholder="$t('monitor.col.status')" @change="onFilterChange" />
            <ASelect v-model="filters.category" :options="categoryOptions" style="width: 110px" allow-clear :placeholder="$t('operation.feedback.colCategory')" @change="onFilterChange" />
            <ASelect v-model="filters.priority" :options="priorityOptions" style="width: 100px" allow-clear :placeholder="$t('operation.feedback.colPriority')" @change="onFilterChange" />
          </div>
        </div>
      </template>
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        row-key="id"
        :scroll="{ x: 1300 }"
        :card-fields="['category', 'user_display_name', 'created_at']"
      >
        <template #card-header="{ row }">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0 flex-1">
              <div class="truncate text-base font-semibold text-[var(--color-text-1)]">
                {{ row.title }}
              </div>
              <div v-if="row.tenant_name" class="mt-0.5 truncate text-xs text-[var(--color-text-3)]">
                {{ row.tenant_name }}
              </div>
            </div>
            <div class="flex flex-shrink-0 flex-col items-end gap-1">
              <ATag :color="statusColorMap[row.status]" size="small">
                {{ statusLabelMap[row.status] || row.status }}
              </ATag>
              <ATag :color="priorityColorMap[row.priority]" size="small">
                {{ priorityLabelMap[row.priority] || row.priority }}
              </ATag>
            </div>
          </div>
        </template>
      </ResponsiveTable>
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchList" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchList() }" />
      </div>
    </ACard>

    <!-- Detail Modal -->
    <AModal v-model:visible="showDetailModal" :title="$t('operation.feedback.detailTitle')" :width="680" :footer="false">
      <template v-if="detailRecord">
        <ADescriptions :column="2" bordered>
          <ADescriptionsItem label="ID">{{ detailRecord.id }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('monitor.col.tenant')">{{ detailRecord.tenant_name }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.tx.colUser')">{{ detailRecord.user_display_name }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('operation.feedback.colCategory')">{{ categoryLabelMap[detailRecord.category] || detailRecord.category }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('operation.feedback.colPriority')">{{ priorityLabelMap[detailRecord.priority] || detailRecord.priority }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('monitor.col.status')">{{ statusLabelMap[detailRecord.status] || detailRecord.status }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('operation.common.colTitle')" :span="2">{{ detailRecord.title }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.tx.colDescription')" :span="2">
            <div class="whitespace-pre-wrap">{{ detailRecord.description }}</div>
          </ADescriptionsItem>
          <ADescriptionsItem v-if="detailRecord.admin_reply" :label="$t('operation.feedback.adminReply')" :span="2">
            <div class="whitespace-pre-wrap">{{ detailRecord.admin_reply }}</div>
          </ADescriptionsItem>
          <ADescriptionsItem v-if="detailRecord.resolution" :label="$t('operation.feedback.resolution')" :span="2">
            {{ detailRecord.resolution }}
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('operation.common.colCreatedAt')">{{ detailRecord.created_at }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('operation.common.colUpdatedAt')">{{ detailRecord.updated_at }}</ADescriptionsItem>
        </ADescriptions>
      </template>
    </AModal>

    <!-- Reply Drawer -->
    <ADrawer v-model:visible="showReplyModal" :title="$t('operation.feedback.replyTitle')" :width="520" :mask-closable="false" :footer="true" unmount-on-close>
      <AForm :model="replyForm" layout="vertical">
        <AFormItem :label="$t('operation.common.replyContent')" required>
          <ATextarea v-model="replyForm.reply" :auto-size="{ minRows: 4, maxRows: 10 }" :placeholder="$t('operation.common.replyRequired')" />
        </AFormItem>
        <AFormItem :label="$t('operation.feedback.updateStatus')">
          <ASelect v-model="replyForm.status" :options="replyStatusOptions" />
        </AFormItem>
        <AFormItem :label="$t('operation.feedback.resolution')">
          <ATextarea v-model="replyForm.resolution" :auto-size="{ minRows: 2, maxRows: 6 }" :placeholder="$t('operation.feedback.resolutionPlaceholder')" />
        </AFormItem>
      </AForm>
      <template #footer>
        <Space>
          <AButton @click="showReplyModal = false">{{ $t('common.action.cancel') }}</AButton>
          <AButton type="primary" :loading="replyLoading" @click="handleReply">{{ $t('operation.feedback.submitReply') }}</AButton>
        </Space>
      </template>
    </ADrawer>

    <!-- Update Status Modal -->
    <AModal v-model:visible="showStatusModal" :title="$t('operation.feedback.updateStatus')" @ok="handleStatusUpdate" :ok-loading="statusLoading">
      <AForm :model="statusForm" layout="vertical">
        <AFormItem :label="$t('monitor.col.status')" required>
          <ASelect v-model="statusForm.status" :options="statusOptions.filter(o => o.value)" />
        </AFormItem>
        <AFormItem :label="$t('operation.feedback.colPriority')">
          <ASelect v-model="statusForm.priority" :options="priorityOptions.filter(o => o.value)" allow-clear />
        </AFormItem>
      </AForm>
    </AModal>
  </div>
</template>
