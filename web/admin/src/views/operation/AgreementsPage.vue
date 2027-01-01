<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h, computed } from 'vue'
import {
  Tag, Button, Space, Message, Modal,
} from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import { marked } from 'marked'
import { sanitizeHtml } from '@/utils/sanitize'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'

const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })

const codeFilter = ref<string | undefined>(undefined)
const statusFilter = ref<string | undefined>(undefined)

const codeOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('operation.agreements.terms'), value: 'terms' },
  { label: tr('operation.agreements.privacy'), value: 'privacy' },
]
const statusOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('operation.common.status.draft'), value: 'draft' },
  { label: tr('operation.common.status.published'), value: 'published' },
  { label: tr('operation.common.status.archived'), value: 'archived' },
]

const codeLabelMap: Record<string, string> = { terms: tr('operation.agreements.terms'), privacy: tr('operation.agreements.privacy') }
const statusColorMap: Record<string, string | undefined> = { draft: undefined, published: 'green', archived: 'gray' }
const statusLabelMap: Record<string, string> = { draft: tr('operation.common.status.draft'), published: tr('operation.common.status.published'), archived: tr('operation.common.status.archived') }

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('operation.agreements.colCode'), dataIndex: 'code', width: 110, render({ record }) {
    return codeLabelMap[record.code] || record.code
  }},
  { title: tr('operation.agreements.colVersion'), dataIndex: 'version', width: 90 },
  { title: tr('operation.common.colTitle'), dataIndex: 'title', width: 200, ellipsis: true, tooltip: true },
  { title: tr('monitor.col.status'), dataIndex: 'status', width: 90, render({ record }) {
    const parts = [
      h(Tag, { color: statusColorMap[record.status], size: 'small' }, () => statusLabelMap[record.status] || record.status),
    ]
    if (record.is_current) {
      parts.push(h(Tag, { color: 'arcoblue', size: 'small', style: 'margin-left:4px' }, () => tr('operation.agreements.currentTag')))
    }
    return h(Space, { size: 4 }, () => parts)
  }},
  { title: tr('operation.agreements.colForceAccept'), dataIndex: 'force_accept', width: 90, render({ record }) {
    return record.force_accept ? tr('operation.common.yes') : tr('operation.common.no')
  }},
  { title: tr('operation.common.colPublishedAt'), dataIndex: 'published_at', width: 160, render({ record }) { return record.published_at || '-' } },
  { title: tr('operation.common.colCreatedAt'), dataIndex: 'created_at', width: 160 },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 260, fixed: 'right',
    render({ record }) {
      return h(Space, { size: 'small' }, () => [
        h(Button, { size: 'small', type: 'text', onClick: () => openEditModal(record) }, () => record.status === 'draft' ? tr('monitor.action.edit') : tr('operation.common.view')),
        record.status === 'draft' ? h(Button, { size: 'small', type: 'text', status: 'success', onClick: () => publishAgreement(record) }, () => tr('operation.common.publish')) : null,
        h(Button, { size: 'small', type: 'text', onClick: () => openAcceptances(record) }, () => tr('operation.agreements.acceptRecords')),
        record.status === 'draft' ? h(Button, { size: 'small', type: 'text', status: 'danger', onClick: () => deleteAgreement(record) }, () => tr('monitor.action.del')) : null,
      ])
    },
  },
]

async function fetchList() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (codeFilter.value) params.code = codeFilter.value
    if (statusFilter.value) params.status = statusFilter.value
    const res = await request.get('/admin/agreements', { params })
    const d = res.data?.data
    data.value = d?.list || []
    pagination.total = d?.total || 0
  } catch {
    // error auto-displayed by interceptor
  } finally {
    loading.value = false
  }
}

// === Create / Edit Drawer ===
const showModal = ref(false)
const editingId = ref<number | null>(null)
const editingStatus = ref<string>('draft')
const formLoading = ref(false)
const form = reactive({
  code: 'terms' as string,
  version: '',
  title: '',
  content: '',
  summary: '',
  force_accept: true,
})

const isReadonly = computed(() => editingId.value !== null && editingStatus.value !== 'draft')

function resetForm() {
  Object.assign(form, { code: 'terms', version: '', title: '', content: '', summary: '', force_accept: true })
}

function openCreateModal() {
  editingId.value = null
  editingStatus.value = 'draft'
  resetForm()
  showModal.value = true
}

async function openEditModal(row: any) {
  editingId.value = row.id
  editingStatus.value = row.status
  // Fetch full detail (with content)
  try {
    const res = await request.get(`/admin/agreements/${row.id}`)
    const d = res.data?.data
    Object.assign(form, {
      code: d.code || 'terms',
      version: d.version || '',
      title: d.title || '',
      content: d.content || '',
      summary: d.summary || '',
      force_accept: d.force_accept ?? true,
    })
  } catch {
    Object.assign(form, {
      code: row.code || 'terms',
      version: row.version || '',
      title: row.title || '',
      content: '',
      summary: row.summary || '',
      force_accept: row.force_accept ?? true,
    })
  }
  showModal.value = true
}

async function handleSubmit() {
  if (!form.version.trim()) { Message.warning(tr('operation.common.versionRequired')); return }
  if (!form.title.trim()) { Message.warning(tr('operation.common.titleRequired')); return }
  if (!form.content.trim()) { Message.warning(tr('operation.common.contentRequired')); return }
  formLoading.value = true
  try {
    if (editingId.value) {
      await request.put(`/admin/agreements/${editingId.value}`, {
        title: form.title,
        content: form.content,
        summary: form.summary,
        force_accept: form.force_accept,
      })
      Message.success(tr('operation.common.updated'))
    } else {
      await request.post('/admin/agreements', form)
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

function publishAgreement(row: any) {
  Modal.confirm({
    title: tr('operation.common.publishConfirmTitle'),
    content: tr('operation.agreements.publishConfirm', { name: codeLabelMap[row.code] || row.code, version: row.version }),
    okText: tr('operation.common.publishConfirmOk'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.post(`/admin/agreements/${row.id}/publish`)
        Message.success(tr('operation.common.publishedMsg'))
        fetchList()
      } catch { /* auto-displayed */ }
    },
  })
}

function deleteAgreement(row: any) {
  Modal.confirm({
    title: tr('operation.common.confirmDeleteTitle'),
    content: tr('operation.agreements.deleteConfirm', { name: codeLabelMap[row.code] || row.code, version: row.version }),
    okText: tr('operation.common.deleteOk'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.delete(`/admin/agreements/${row.id}`)
        Message.success(tr('operation.common.deletedMsg'))
        fetchList()
      } catch { /* auto-displayed */ }
    },
  })
}

// === Acceptances Drawer ===
const showAcceptances = ref(false)
const acceptancesTitle = ref('')
const acceptancesLoading = ref(false)
const acceptancesData = ref<any[]>([])
const acceptancesPagination = reactive({ current: 1, pageSize: 20, total: 0 })
const currentAcceptanceId = ref<number | null>(null)

const acceptanceColumns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('operation.agreements.acceptance.colUserType'), dataIndex: 'user_type', width: 100, render({ record }) {
    return record.user_type === 'admin' ? tr('operation.agreements.acceptance.userTypeAdmin') : tr('operation.agreements.acceptance.userTypeTenant')
  }},
  { title: tr('operation.agreements.acceptance.colUserId'), dataIndex: 'user_id', width: 90 },
  { title: tr('operation.agreements.acceptance.colIp'), dataIndex: 'ip_address', width: 140 },
  { title: tr('operation.agreements.acceptance.colAcceptedAt'), dataIndex: 'created_at', width: 180 },
]

function openAcceptances(row: any) {
  currentAcceptanceId.value = row.id
  acceptancesTitle.value = `${codeLabelMap[row.code] || row.code} ${row.version} - ${tr('operation.agreements.acceptRecords')}`
  acceptancesPagination.current = 1
  showAcceptances.value = true
  fetchAcceptances()
}

async function fetchAcceptances() {
  if (!currentAcceptanceId.value) return
  acceptancesLoading.value = true
  try {
    const params = { page: acceptancesPagination.current, page_size: acceptancesPagination.pageSize }
    const res = await request.get(`/admin/agreements/${currentAcceptanceId.value}/acceptances`, { params })
    const d = res.data?.data
    acceptancesData.value = d?.list || []
    acceptancesPagination.total = d?.total || 0
  } catch {
    // auto-displayed
  } finally {
    acceptancesLoading.value = false
  }
}

// === Preview ===
const showPreview = ref(false)
const previewHtml = computed(() => {
  if (!form.content) return ''
  return sanitizeHtml(marked(form.content) as string)
})

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminAgreements' })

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
    <PageHeader :title="$t('route.agreements')" :description="$t('operation.agreements.desc')">
      <template #actions>
        <AButton type="primary" @click="openCreateModal">{{ $t('operation.agreements.createVersion') }}</AButton>
      </template>
    </PageHeader>

    <ACard :bordered="false">
      <template #title>
        <div class="flex items-center justify-between w-full">
          <span>{{ $t('operation.agreements.listTitle') }}</span>
          <div class="flex gap-2">
            <ASelect v-model="codeFilter" :options="codeOptions" style="width: 130px" allow-clear :placeholder="$t('operation.agreements.colCode')" @change="() => { pagination.current = 1; fetchList() }" />
            <ASelect v-model="statusFilter" :options="statusOptions" style="width: 120px" allow-clear :placeholder="$t('operation.common.statusFilter')" @change="() => { pagination.current = 1; fetchList() }" />
          </div>
        </div>
      </template>
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        row-key="id"
        :scroll="{ x: 1400 }"
        card-title-key="title"
        card-subtitle-key="code"
        card-badge-key="status"
        :card-fields="['version', 'force_accept', 'published_at', 'created_at']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchList" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchList() }" />
      </div>
    </ACard>

    <!-- Create / Edit Drawer -->
    <ADrawer v-model:visible="showModal" :title="editingId ? (isReadonly ? $t('operation.agreements.viewTitle') : $t('operation.agreements.editTitle')) : $t('operation.agreements.createTitle')" :width="720" :mask-closable="false" :footer="!isReadonly" unmount-on-close>
      <AForm :model="form" :auto-label-width="true" layout="vertical">
        <div class="flex gap-4">
          <AFormItem :label="$t('operation.agreements.colCode')" required class="flex-1">
            <ASelect v-model="form.code" :disabled="!!editingId">
              <AOption value="terms">{{ $t('operation.agreements.terms') }}</AOption>
              <AOption value="privacy">{{ $t('operation.agreements.privacy') }}</AOption>
            </ASelect>
          </AFormItem>
          <AFormItem :label="$t('operation.agreements.labelVersion')" required class="flex-1">
            <AInput v-model="form.version" :placeholder="$t('operation.agreements.versionPlaceholder')" :disabled="!!editingId" />
          </AFormItem>
        </div>
        <AFormItem :label="$t('operation.common.colTitle')" required>
          <AInput v-model="form.title" :placeholder="$t('operation.agreements.titlePlaceholder')" :disabled="isReadonly" />
        </AFormItem>
        <AFormItem :label="$t('operation.agreements.summaryLabel')">
          <AInput v-model="form.summary" :placeholder="$t('operation.agreements.summaryPlaceholder')" :disabled="isReadonly" />
        </AFormItem>
        <AFormItem :label="$t('operation.agreements.colForceAccept')">
          <ASwitch v-model="form.force_accept" :disabled="isReadonly" />
          <span class="ml-2 text-gray-500 text-sm">{{ $t('operation.agreements.forceAcceptHint') }}</span>
        </AFormItem>
        <AFormItem :label="$t('operation.agreements.contentLabel')" required>
          <div class="flex gap-2 mb-2">
            <AButton size="mini" type="text" @click="showPreview = !showPreview">
              {{ showPreview ? $t('monitor.action.edit') : $t('operation.agreements.preview') }}
            </AButton>
          </div>
          <ATextarea v-if="!showPreview" v-model="form.content" :auto-size="{ minRows: 12, maxRows: 30 }" :placeholder="$t('operation.agreements.contentPlaceholder')" :disabled="isReadonly" />
          <div v-else class="agreement-preview" v-html="previewHtml" />
        </AFormItem>
      </AForm>
      <template v-if="!isReadonly" #footer>
        <Space>
          <AButton @click="showModal = false">{{ $t('common.action.cancel') }}</AButton>
          <AButton type="primary" :loading="formLoading" @click="handleSubmit">{{ $t('common.action.confirm') }}</AButton>
        </Space>
      </template>
    </ADrawer>

    <!-- Acceptances Drawer -->
    <ADrawer v-model:visible="showAcceptances" :title="acceptancesTitle" :width="640" unmount-on-close>
      <ResponsiveTable
        :columns="acceptanceColumns"
        :data="acceptancesData"
        :loading="acceptancesLoading"
        row-key="id"
        card-title-key="user_type"
        card-subtitle-key="user_id"
        :card-fields="['ip_address', 'created_at']"
      />
      <div class="mt-4 flex justify-end">
        <APagination v-model:current="acceptancesPagination.current" :total="acceptancesPagination.total" :page-size="acceptancesPagination.pageSize" @change="fetchAcceptances" />
      </div>
    </ADrawer>
  </div>
</template>

<style scoped>
.agreement-preview {
  border: 1px solid var(--color-border-2);
  border-radius: 4px;
  padding: 16px;
  min-height: 200px;
  max-height: 500px;
  overflow-y: auto;
  background: var(--color-fill-1);
  line-height: 1.8;
  font-size: 14px;
}

.agreement-preview :deep(h1),
.agreement-preview :deep(h2),
.agreement-preview :deep(h3) {
  margin-top: 16px;
  margin-bottom: 8px;
}

.agreement-preview :deep(ul),
.agreement-preview :deep(ol) {
  padding-left: 20px;
}

.agreement-preview :deep(p) {
  margin-bottom: 8px;
}
</style>
