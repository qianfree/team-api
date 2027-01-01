<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, onUnmounted, h } from 'vue'
import { Message, Modal, Tag, Button, Space } from '@arco-design/web-vue'
import { IconSearch, IconDelete } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { formatDateTime } from '@/utils/format'
import { hasPermission } from '@/utils/permission'

const loading = ref(false)
const data = ref<any[]>([])
const total = ref(0)
const pagination = reactive({ current: 1, pageSize: 20 })

const filterStatus = ref('')
const filterLevel = ref('')

const showResolveModal = ref(false)
const resolveEventId = ref<number | null>(null)
const resolveNotes = ref('')
const resolveLoading = ref(false)

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('monitor.rules.colName'), dataIndex: 'rule_name', width: 150 },
  { title: tr('monitor.rules.colMetric'), dataIndex: 'metric_type', width: 150 },
  {
    title: tr('monitor.rules.colLevel'),
    dataIndex: 'level',
    width: 80,
    render({ record }: { record: any }) {
      const colorMap: any = { info: 'arcoblue', warning: 'orange', critical: 'red' }
      const labelMap: any = { info: tr('monitor.level.info'), warning: tr('monitor.level.warning'), critical: tr('monitor.level.critical') }
      return h(Tag, { color: colorMap[record.level] || 'blue', size: 'small' }, () => labelMap[record.level] || record.level)
    },
  },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'status',
    width: 90,
    render({ record }: { record: any }) {
      const colorMap: any = { firing: 'red', acknowledged: 'orange', resolved: 'green' }
      const labelMap: any = { firing: tr('monitor.events.statusFiring'), acknowledged: tr('monitor.events.statusAcknowledged'), resolved: tr('monitor.events.statusResolved') }
      return h(Tag, { color: colorMap[record.status] || 'blue', size: 'small' }, () => labelMap[record.status] || record.status)
    },
  },
  {
    title: tr('monitor.events.colTriggerValue'),
    dataIndex: 'trigger_value',
    width: 100,
    render({ record }: { record: any }) {
      return record.trigger_value != null ? Number(record.trigger_value).toFixed(2) : '-'
    },
  },
  {
    title: tr('monitor.rules.threshold'),
    dataIndex: 'threshold_value',
    width: 100,
    render({ record }: { record: any }) {
      return record.threshold_value != null ? Number(record.threshold_value).toFixed(2) : '-'
    },
  },
  {
    title: tr('monitor.events.colTriggerMessage'),
    dataIndex: 'trigger_message',
    ellipsis: true,
    width: 200,
  },
  {
    title: tr('monitor.events.colTriggerTime'),
    dataIndex: 'created_at',
    width: 160,
    render({ record }: { record: any }) {
      return formatDateTime(record.created_at)
    },
  },
  {
    title: tr('monitor.col.actions'),
    width: 160,
    fixed: 'right',
    render({ record }: { record: any }) {
      const buttons: any[] = []
      if (record.status === 'firing') {
        buttons.push(h(Button, { size: 'small', type: 'primary', onClick: () => acknowledgeEvent(record.id) }, () => tr('monitor.events.ack')))
      }
      if (record.status === 'firing' || record.status === 'acknowledged') {
        buttons.push(h(Button, { size: 'small', status: 'success', onClick: () => openResolve(record.id) }, () => tr('monitor.events.resolve')))
      }
      if (record.status === 'resolved' && record.resolve_notes) {
        buttons.push(h(Button, { size: 'small', onClick: () => Message.info(record.resolve_notes) }, () => tr('monitor.events.notes')))
      }
      return h(Space, { size: 4 }, () => buttons)
    },
  },
]

async function fetchData() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (filterStatus.value) params.status = filterStatus.value
    if (filterLevel.value) params.level = filterLevel.value
    const res = await request.get('/admin/alert/events', { params })
    data.value = res.data?.data?.list || []
    total.value = res.data?.data?.total || 0
  } catch {
    // error auto-shown by Axios interceptor
  } finally {
    loading.value = false
  }
}

async function acknowledgeEvent(id: number) {
  try {
    await request.put(`/admin/alert/events/${id}/acknowledge`)
    Message.success(tr('monitor.events.statusAcknowledged'))
    fetchData()
  } catch {
    // error auto-shown by Axios interceptor
  }
}

function openResolve(id: number) {
  resolveEventId.value = id
  resolveNotes.value = ''
  showResolveModal.value = true
}

async function handleResolve() {
  if (!resolveEventId.value) return
  resolveLoading.value = true
  try {
    await request.put(`/admin/alert/events/${resolveEventId.value}/resolve`, { notes: resolveNotes.value })
    Message.success(tr('monitor.events.resolvedMsg'))
    showResolveModal.value = false
    fetchData()
  } catch {
    return false
  } finally {
    resolveLoading.value = false
  }
}

function handlePageChange(page: number) {
  pagination.current = page
  fetchData()
}

// 清空全部告警记录（硬删除）：异常频发时事件表会迅速膨胀拖累数据库，需二次确认。
function clearEvents() {
  Modal.confirm({
    title: tr('monitor.events.clearTitle'),
    content: tr('monitor.events.clearContent'),
    okText: tr('monitor.action.clear'),
    okButtonProps: { status: 'danger' },
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.delete('/admin/alert/events/clear')
        Message.success(tr('monitor.events.cleared'))
        fetchData()
      } catch {
        // error auto-shown by Axios interceptor
      }
    },
  })
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminAlertEvents' })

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

onUnmounted(() => {
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.alertEvents')" :description="$t('monitor.events.desc')">
      <template #actions>
        <a-button v-if="hasPermission('monitor:edit')" status="danger" @click="clearEvents">
          <template #icon><IconDelete /></template>
          {{ $t('monitor.events.clearBtn') }}
        </a-button>
      </template>
    </PageHeader>

    <a-card :bordered="false" class="mb-4">
      <div class="filter-bar">
        <a-select v-model="filterStatus" :placeholder="$t('monitor.col.status')" allow-clear style="width: 120px">
          <a-option value="firing">{{ $t('monitor.events.statusFiring') }}</a-option>
          <a-option value="acknowledged">{{ $t('monitor.events.statusAcknowledged') }}</a-option>
          <a-option value="resolved">{{ $t('monitor.events.statusResolved') }}</a-option>
        </a-select>
        <a-select v-model="filterLevel" :placeholder="$t('monitor.rules.colLevel')" allow-clear style="width: 120px">
          <a-option value="info">{{ $t('monitor.level.info') }}</a-option>
          <a-option value="warning">{{ $t('monitor.level.warning') }}</a-option>
          <a-option value="critical">{{ $t('monitor.level.critical') }}</a-option>
        </a-select>
        <div class="filter-actions">
          <a-button type="primary" @click="fetchData"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</a-button>
        </div>
      </div>
    </a-card>

    <a-card :bordered="false">
      <ResponsiveTable
        :data="data"
        :columns="columns"
        :loading="loading"
        row-key="id"
        card-title-key="rule_name"
        card-subtitle-key="metric_type"
        card-badge-key="status"
        :card-fields="[
          'level',
          'trigger_value',
          'threshold_value',
          { key: 'trigger_message', full: true },
          'created_at',
        ]"
      />
      <div class="table-footer">
        <TableStats :total="total" />
        <a-pagination :current="pagination.current" :page-size="pagination.pageSize" :total="total" @change="handlePageChange" />
      </div>
    </a-card>

    <a-modal v-model:visible="showResolveModal" :title="$t('monitor.events.resolveTitle')" :on-before-ok="handleResolve" :ok-loading="resolveLoading">
      <a-form :model="{ notes: resolveNotes }" layout="vertical">
        <a-form-item :label="$t('monitor.events.notesLabel')">
          <a-textarea v-model="resolveNotes" :placeholder="$t('monitor.events.notesPlaceholder')" :auto-size="{ minRows: 3, maxRows: 6 }" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

<style scoped>
.mb-4 { margin-bottom: 16px; }
</style>
