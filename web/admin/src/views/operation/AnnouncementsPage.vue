<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import {
  Tag, Button, Space, Switch, Message, Modal,
} from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveDatePicker from '@/components/ResponsiveDatePicker.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'

const loading = ref(false)
const announcements = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })

const statusFilter = ref<string | undefined>(undefined)
const statusOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('operation.common.status.draft'), value: 'draft' },
  { label: tr('operation.common.status.published'), value: 'published' },
  { label: tr('operation.common.status.archived'), value: 'archived' },
]

const typeOptions = [
  { label: tr('operation.announcements.type.info'), value: 'info' },
  { label: tr('operation.announcements.type.warning'), value: 'warning' },
  { label: tr('operation.announcements.type.important'), value: 'important' },
]
const typeColorMap: Record<string, string> = { info: 'arcoblue', warning: 'orangered', important: 'red' }
const typeLabelMap: Record<string, string> = { info: tr('operation.announcements.type.info'), warning: tr('operation.announcements.type.warning'), important: tr('operation.announcements.type.important') }

const positionOptions = [
  { label: tr('operation.announcements.position.login'), value: 'login' },
  { label: tr('operation.announcements.position.console'), value: 'console' },
  { label: tr('operation.announcements.position.both'), value: 'both' },
]
const positionLabelMap: Record<string, string> = { login: tr('operation.announcements.position.login'), console: tr('operation.announcements.position.console'), both: tr('operation.announcements.position.bothLabel') }

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('operation.common.colTitle'), dataIndex: 'title', width: 180, ellipsis: true, tooltip: true },
  { title: tr('monitor.col.type'), dataIndex: 'type', width: 80, render({ record }) {
    return h(Tag, { color: typeColorMap[record.type] || undefined, size: 'small' }, () => typeLabelMap[record.type] || record.type)
  }},
  { title: tr('monitor.col.status'), dataIndex: 'status', width: 80, render({ record }) {
    const colorMap: Record<string, string> = { draft: undefined, published: 'green', archived: 'orangered' }
    const labelMap: Record<string, string> = { draft: tr('operation.common.status.draft'), published: tr('operation.common.status.published'), archived: tr('operation.common.status.archived') }
    return h(Tag, { color: colorMap[record.status] || undefined, size: 'small' }, () => labelMap[record.status] || record.status)
  }},
  // 置顶独立成列：开关受控（modelValue 绑 record.is_pinned），复用 PUT /admin/announcements/{id} 仅提交 is_pinned，
  // 乐观更新驱动开关联动，失败回滚。切换不重新拉列表（置顶影响排序，刷新时自然生效）
  { title: tr('operation.announcements.colPinned'), dataIndex: 'is_pinned', width: 70, render({ record }) {
    return h(Switch, {
      modelValue: !!record.is_pinned,
      size: 'small',
      loading: !!record._pinning,
      onChange: () => togglePinned(record),
    })
  }},
  { title: tr('operation.announcements.colPosition'), dataIndex: 'display_position', width: 100, render({ record }) {
    return h('span', {}, positionLabelMap[record.display_position] || record.display_position)
  }},
  { title: tr('operation.announcements.colEffectiveAt'), dataIndex: 'effective_at', width: 160, render({ record }) { return record.effective_at || '-' } },
  { title: tr('operation.common.colExpiresAt'), dataIndex: 'expires_at', width: 160, render({ record }) { return record.expires_at || '-' } },
  { title: tr('operation.common.colCreatedAt'), dataIndex: 'created_at', width: 160 },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 220, fixed: 'right',
    render({ record }) {
      return h(Space, { size: 'small' }, () => [
        h(Button, { size: 'small', type: 'text', onClick: () => openEditModal(record) }, () => tr('monitor.action.edit')),
        record.status === 'draft' ? h(Button, { size: 'small', type: 'text', status: 'success', onClick: () => publishAnnouncement(record) }, () => tr('operation.common.publish')) : null,
        record.status === 'published' ? h(Button, { size: 'small', type: 'text', status: 'warning', onClick: () => archiveAnnouncement(record) }, () => tr('operation.announcements.archive')) : null,
      ])
    },
  },
]

async function fetchList() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (statusFilter.value) params.status = statusFilter.value
    const res = await request.get('/admin/announcements', { params })
    const data = res.data?.data
    announcements.value = data?.list || []
    pagination.total = data?.total || 0
  } catch {
    // error auto-displayed by Axios interceptor
  } finally {
    loading.value = false
  }
}

// Create / Edit modal
const showModal = ref(false)
const editingId = ref<number | null>(null)
const formLoading = ref(false)
const form = reactive({
  title: '',
  type: 'info' as string,
  content: '',
  status: 'draft' as string,
  is_pinned: false,
  display_position: 'both' as string,
  effective_at: '',
  expires_at: '',
})

function resetForm() {
  Object.assign(form, {
    title: '', type: 'info', content: '', status: 'draft',
    is_pinned: false, display_position: 'both', effective_at: '', expires_at: '',
  })
}

function openCreateModal() {
  editingId.value = null
  resetForm()
  showModal.value = true
}

function openEditModal(row: any) {
  editingId.value = row.id
  Object.assign(form, {
    title: row.title || '',
    type: row.type || 'info',
    content: row.content || '',
    status: row.status || 'draft',
    is_pinned: !!row.is_pinned,
    display_position: row.display_position || 'both',
    effective_at: row.effective_at || '',
    expires_at: row.expires_at || '',
  })
  showModal.value = true
}

async function handleSubmit() {
  if (!form.title.trim()) {
    Message.warning(tr('operation.common.titleRequired'))
    return
  }
  if (!form.content.trim()) {
    Message.warning(tr('operation.common.contentRequired'))
    return
  }
  formLoading.value = true
  try {
    const payload = {
      ...form,
      effective_at: form.effective_at || null,
      expires_at: form.expires_at || null,
    }
    if (editingId.value) {
      await request.put(`/admin/announcements/${editingId.value}`, payload)
      Message.success(tr('operation.common.updated'))
    } else {
      await request.post('/admin/announcements', payload)
      Message.success(tr('operation.common.created'))
    }
    showModal.value = false
    fetchList()
  } catch {
    // error auto-displayed by Axios interceptor
  } finally {
    formLoading.value = false
  }
}

async function publishAnnouncement(row: any) {
  Modal.confirm({
    title: tr('operation.common.publishConfirmTitle'),
    content: tr('operation.announcements.publishConfirm', { title: row.title }),
    okText: tr('operation.common.publishConfirmOk'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.put(`/admin/announcements/${row.id}/publish`)
        Message.success(tr('operation.common.publishedMsg'))
        fetchList()
      } catch {
        // error auto-displayed by Axios interceptor
      }
    },
  })
}

async function archiveAnnouncement(row: any) {
  Modal.confirm({
    title: tr('operation.announcements.archiveTitle'),
    content: tr('operation.announcements.archiveConfirm', { title: row.title }),
    okText: tr('operation.announcements.archiveOk'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.put(`/admin/announcements/${row.id}/archive`)
        Message.success(tr('operation.announcements.archivedMsg'))
        fetchList()
      } catch {
        // error auto-displayed by Axios interceptor
      }
    },
  })
}

// 快捷置顶/取消置顶：复用 PUT /admin/announcements/{id}，仅提交 is_pinned（后端零值字段跳过，不影响其他字段）
async function togglePinned(record: any) {
  if (record._pinning) return
  const next = record.is_pinned ? 0 : 1
  const prev = record.is_pinned
  record._pinning = true
  record.is_pinned = next // 乐观更新，开关即时联动
  try {
    await request.put(`/admin/announcements/${record.id}`, { is_pinned: next })
    Message.success(next ? tr('operation.announcements.pinnedMsg') : tr('operation.announcements.unpinnedMsg'))
  } catch {
    record.is_pinned = prev // 失败回滚，错误提示由 request 拦截器统一处理
  } finally {
    record._pinning = false
  }
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminAnnouncements' })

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
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.announcements')" :description="$t('operation.announcements.desc')">
      <template #actions>
        <AButton type="primary" @click="openCreateModal">{{ $t('operation.announcements.create') }}</AButton>
      </template>
    </PageHeader>

    <ACard :bordered="false">
      <template #title>
        <div class="flex items-center justify-between w-full">
          <span>{{ $t('operation.announcements.listTitle') }}</span>
          <ASelect v-model="statusFilter" :options="statusOptions" style="width: 120px" allow-clear :placeholder="$t('operation.common.statusFilter')" @change="() => { pagination.current = 1; fetchList() }" />
        </div>
      </template>
      <ResponsiveTable
        :columns="columns"
        :data="announcements"
        :loading="loading"
        row-key="id"
        :scroll="{ x: 1400 }"
        card-title-key="title"
        card-subtitle-key="display_position"
        card-badge-key="status"
        :card-fields="['type', 'is_pinned', 'effective_at', 'expires_at', 'created_at']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchList" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchList() }" />
      </div>
    </ACard>

    <!-- Create/Edit Drawer -->
    <ADrawer v-model:visible="showModal" :title="editingId ? $t('operation.announcements.editTitle') : $t('operation.announcements.createTitle')" :width="560" :mask-closable="false" :footer="true" unmount-on-close>
      <AForm :model="form" :auto-label-width="true" layout="vertical">
        <AFormItem :label="$t('operation.common.colTitle')" required>
          <AInput v-model="form.title" :placeholder="$t('operation.announcements.titlePlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('monitor.col.type')">
          <ASelect v-model="form.type" :options="typeOptions" />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colContent')" required>
          <ATextarea v-model="form.content" :auto-size="{ minRows: 6, maxRows: 16 }" :placeholder="$t('operation.announcements.contentPlaceholder')" />
        </AFormItem>
        <AFormItem v-if="!editingId" :label="$t('monitor.col.status')">
          <ASelect v-model="form.status" :options="[{ label: $t('operation.common.status.draft'), value: 'draft' }, { label: $t('operation.announcements.statusPublish'), value: 'published' }]" />
        </AFormItem>
        <AFormItem :label="$t('operation.announcements.colPinned')">
          <ASwitch v-model="form.is_pinned" />
        </AFormItem>
        <AFormItem :label="$t('operation.announcements.colPosition')">
          <ASelect v-model="form.display_position" :options="positionOptions" />
        </AFormItem>
        <AFormItem :label="$t('operation.announcements.colEffectiveAt')">
          <ResponsiveDatePicker v-model="form.effective_at" show-time format="YYYY-MM-DD HH:mm:ss" class="w-full" :placeholder="$t('operation.announcements.effectivePlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colExpiresAt')">
          <ResponsiveDatePicker v-model="form.expires_at" show-time format="YYYY-MM-DD HH:mm:ss" class="w-full" :placeholder="$t('operation.announcements.expiresPlaceholder')" />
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
