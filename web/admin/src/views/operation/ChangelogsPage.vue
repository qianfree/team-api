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

const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })

const statusFilter = ref<string | undefined>(undefined)
const typeFilter = ref<string | undefined>(undefined)

const typeColorMap: Record<string, string> = { feature: 'arcoblue', fix: 'orangered', improvement: 'green', breaking: 'red' }
const typeLabelMap: Record<string, string> = { feature: tr('operation.changelogs.type.feature'), fix: tr('operation.changelogs.type.fix'), improvement: tr('operation.changelogs.type.improvement'), breaking: tr('operation.changelogs.type.breaking') }
const statusColorMap: Record<string, string> = { draft: undefined, published: 'green' }
const statusLabelMap: Record<string, string> = { draft: tr('operation.common.status.draft'), published: tr('operation.common.status.published') }

const typeOptions = [
  { label: tr('operation.changelogs.type.feature'), value: 'feature' },
  { label: tr('operation.changelogs.type.fix'), value: 'fix' },
  { label: tr('operation.changelogs.type.improvement'), value: 'improvement' },
  { label: tr('operation.changelogs.type.breaking'), value: 'breaking' },
]
const statusOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('operation.common.status.draft'), value: 'draft' },
  { label: tr('operation.common.status.published'), value: 'published' },
]
const typeFilterOptions = [
  { label: tr('channel.status.all'), value: '' },
  ...typeOptions,
]

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('operation.agreements.colVersion'), dataIndex: 'version', width: 100 },
  { title: tr('operation.common.colTitle'), dataIndex: 'title', width: 200, ellipsis: true, tooltip: true },
  { title: tr('monitor.col.type'), dataIndex: 'type', width: 100, render({ record }) {
    return h(Tag, { color: typeColorMap[record.type] || undefined, size: 'small' }, () => typeLabelMap[record.type] || record.type)
  }},
  { title: tr('monitor.col.status'), dataIndex: 'status', width: 90, render({ record }) {
    return h(Tag, { color: statusColorMap[record.status] || undefined, size: 'small' }, () => statusLabelMap[record.status] || record.status)
  }},
  { title: tr('operation.common.colPublishedAt'), dataIndex: 'published_at', width: 160, render({ record }) { return record.published_at || '-' } },
  { title: tr('operation.common.colCreatedAt'), dataIndex: 'created_at', width: 160 },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 200, fixed: 'right',
    render({ record }) {
      return h(Space, { size: 'small' }, () => [
        h(Button, { size: 'small', type: 'text', onClick: () => openEditModal(record) }, () => tr('monitor.action.edit')),
        record.status === 'draft' ? h(Button, { size: 'small', type: 'text', status: 'success', onClick: () => publishChangelog(record) }, () => tr('operation.common.publish')) : null,
        h(Button, { size: 'small', type: 'text', status: 'danger', onClick: () => deleteChangelog(record) }, () => tr('monitor.action.del')),
      ])
    },
  },
]

async function fetchList() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (statusFilter.value) params.status = statusFilter.value
    if (typeFilter.value) params.type = typeFilter.value
    const res = await request.get('/admin/changelogs', { params })
    const d = res.data?.data
    data.value = d?.list || []
    pagination.total = d?.total || 0
  } catch {
    // error auto-displayed by interceptor
  } finally {
    loading.value = false
  }
}

const showModal = ref(false)
const editingId = ref<number | null>(null)
const formLoading = ref(false)
const form = reactive({
  version: '',
  title: '',
  content: '',
  type: 'feature' as string,
})

function resetForm() {
  Object.assign(form, { version: '', title: '', content: '', type: 'feature' })
}

function openCreateModal() {
  editingId.value = null
  resetForm()
  showModal.value = true
}

function openEditModal(row: any) {
  editingId.value = row.id
  Object.assign(form, {
    version: row.version || '',
    title: row.title || '',
    content: row.content || '',
    type: row.type || 'feature',
  })
  showModal.value = true
}

async function handleSubmit() {
  if (!form.version.trim()) { Message.warning(tr('operation.common.versionRequired')); return }
  if (!form.title.trim()) { Message.warning(tr('operation.common.titleRequired')); return }
  if (!form.content.trim()) { Message.warning(tr('operation.common.contentRequired')); return }
  formLoading.value = true
  try {
    if (editingId.value) {
      await request.put(`/admin/changelogs/${editingId.value}`, form)
      Message.success(tr('operation.common.updated'))
    } else {
      await request.post('/admin/changelogs', form)
      Message.success(tr('operation.common.created'))
    }
    showModal.value = false
    fetchList()
  } catch {
    // error auto-displayed
  } finally {
    formLoading.value = false
  }
}

function publishChangelog(row: any) {
  Modal.confirm({
    title: tr('operation.common.publishConfirmTitle'),
    content: tr('operation.changelogs.publishConfirm', { version: row.version }),
    okText: tr('operation.common.publishConfirmOk'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.post(`/admin/changelogs/${row.id}/publish`)
        Message.success(tr('operation.common.publishedMsg'))
        fetchList()
      } catch { /* auto-displayed */ }
    },
  })
}

function deleteChangelog(row: any) {
  Modal.confirm({
    title: tr('operation.common.confirmDeleteTitle'),
    content: tr('operation.changelogs.deleteConfirm', { version: row.version }),
    okText: tr('operation.common.deleteOk'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.delete(`/admin/changelogs/${row.id}`)
        Message.success(tr('operation.common.deletedMsg'))
        fetchList()
      } catch { /* auto-displayed */ }
    },
  })
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminChangelogs' })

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
    <PageHeader :title="$t('route.changelogs')" :description="$t('operation.changelogs.desc')">
      <template #actions>
        <AButton type="primary" @click="openCreateModal">{{ $t('operation.changelogs.create') }}</AButton>
      </template>
    </PageHeader>

    <ACard :bordered="false">
      <template #title>
        <div class="flex items-center justify-between w-full">
          <span>{{ $t('operation.changelogs.listTitle') }}</span>
          <div class="flex gap-2">
            <ASelect v-model="typeFilter" :options="typeFilterOptions" style="width: 120px" allow-clear :placeholder="$t('operation.common.typeFilter')" @change="() => { pagination.current = 1; fetchList() }" />
            <ASelect v-model="statusFilter" :options="statusOptions" style="width: 120px" allow-clear :placeholder="$t('operation.common.statusFilter')" @change="() => { pagination.current = 1; fetchList() }" />
          </div>
        </div>
      </template>
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        row-key="id"
        :scroll="{ x: 1200 }"
        card-title-key="title"
        card-subtitle-key="version"
        card-badge-key="status"
        :card-fields="['type', 'published_at', 'created_at']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchList" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchList() }" />
      </div>
    </ACard>

    <ADrawer v-model:visible="showModal" :title="editingId ? $t('operation.changelogs.editTitle') : $t('operation.changelogs.createTitle')" :width="560" :mask-closable="false" :footer="true" unmount-on-close>
      <AForm :model="form" :auto-label-width="true" layout="vertical">
        <AFormItem :label="$t('operation.agreements.labelVersion')" required>
          <AInput v-model="form.version" :placeholder="$t('operation.changelogs.versionPlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colTitle')" required>
          <AInput v-model="form.title" :placeholder="$t('operation.changelogs.titlePlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('monitor.col.type')">
          <ASelect v-model="form.type" :options="typeOptions" />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colContent')" required>
          <ATextarea v-model="form.content" :auto-size="{ minRows: 6, maxRows: 20 }" :placeholder="$t('operation.changelogs.contentPlaceholder')" />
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
