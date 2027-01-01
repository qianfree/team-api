<script setup lang="ts">
import { ref, reactive, computed, onMounted, onActivated, h } from 'vue'
import { Tag, Button, Space, Popconfirm, Message } from '@arco-design/web-vue'
import { IconSearch } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import request from '@/utils/request'
import { formatDateTime } from '@/utils/format'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import { tr } from '@/i18n'

const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showPageSize: true,
  pageSizeOptions: [10, 20, 50],
})

const filterSearch = ref('')
const filterStatus = ref<string | null>(null)

const hasDefaultGroup = computed(() => {
  return data.value.some((item: any) => item.is_default && item.status === 'active')
})

async function fetchData() {
  loading.value = true
  try {
    const params: any = {
      page: pagination.current,
      page_size: pagination.pageSize,
    }
    if (filterSearch.value) params.search = filterSearch.value
    if (filterStatus.value) params.status = filterStatus.value
    const res: any = await request.get('/admin/model-groups', { params })
    data.value = res.data?.data?.list || res.data?.list || []
    pagination.total = res.data?.data?.total || res.data?.total || 0
  } catch {
  } finally {
    loading.value = false
  }
}

function handlePageChange(page: number) {
  pagination.current = page
  fetchData()
}

function handlePageSizeChange(pageSize: number) {
  pagination.pageSize = pageSize
  pagination.current = 1
  fetchData()
}

function resetFilter() {
  filterSearch.value = ''
  filterStatus.value = null
  pagination.current = 1
  fetchData()
}

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('ai.groups.colName'), dataIndex: 'name', width: 160, ellipsis: true },
  { title: tr('ai.groups.colCode'), dataIndex: 'code', width: 140, ellipsis: true },
  { title: tr('ai.common.description'), dataIndex: 'description', width: 200, ellipsis: true },
  {
    title: tr('monitor.col.status'), dataIndex: 'status', width: 80,
    render({ record }) {
      const color = record.status === 'active' ? 'green' : undefined
      const label = record.status === 'active' ? tr('monitor.state.enabled') : tr('monitor.state.disabled')
      return h(Tag, { color, size: 'small' }, () => label)
    },
  },
  {
    title: tr('ai.groups.colDefault'), dataIndex: 'is_default', width: 70,
    render({ record }) {
      return record.is_default ? h(Tag, { color: 'blue', size: 'small' }, () => tr('ai.groups.colDefault')) : '-'
    },
  },
  { title: tr('ai.groups.colModelCount'), dataIndex: 'model_count', width: 68 },
  { title: tr('ai.groups.colTenantCount'), dataIndex: 'tenant_count', width: 68 },
  {
    title: tr('ai.groups.colCreatedAt'), dataIndex: 'created_at', width: 176,
    render({ record }) {
      return h('span', { style: 'white-space:nowrap;font-variant-numeric:tabular-nums' }, formatDateTime(record.created_at))
    },
  },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 220, fixed: 'right',
    render({ record }) {
      return h(Space, { size: 4 }, () => [
        h(Button, { size: 'small', onClick: () => openModelsModal(record) }, () => tr('ai.groups.manageModels')),
        h(Button, { size: 'small', onClick: () => openEdit(record) }, () => tr('monitor.action.edit')),
        h(Popconfirm, { content: tr('ai.groups.confirmDelete'), onOk: () => handleDelete(record) }, () =>
          h(Button, { size: 'small', status: 'danger' }, () => tr('monitor.action.del'))
        ),
      ])
    },
  },
]

// ==================== 分组 CRUD ====================

const showModal = ref(false)
const modalTitle = ref(tr('ai.groups.create'))
const formLoading = ref(false)
const editingId = ref<number | null>(null)

const form = reactive({
  name: '',
  code: '',
  description: '',
  is_default: false,
})

function resetForm() {
  form.name = ''
  form.code = ''
  form.description = ''
  form.is_default = false
}

function openCreate() {
  resetForm()
  editingId.value = null
  modalTitle.value = tr('ai.groups.create')
  showModal.value = true
}

function openEdit(row: any) {
  form.name = row.name || ''
  form.code = row.code || ''
  form.description = row.description || ''
  form.is_default = !!row.is_default
  editingId.value = row.id
  modalTitle.value = tr('ai.groups.edit')
  showModal.value = true
}

async function handleSubmit(done: () => void) {
  if (!form.name.trim()) {
    Message.warning(tr('ai.groups.nameRequired'))
    return
  }
  formLoading.value = true
  try {
    const payload: any = { name: form.name, description: form.description, is_default: form.is_default }
    if (editingId.value) {
      await request.put(`/admin/model-groups/${editingId.value}`, payload)
      Message.success(tr('ai.common.updated'))
    } else {
      if (!form.code.trim()) {
        Message.warning(tr('ai.groups.codeRequired'))
        formLoading.value = false
        return
      }
      payload.code = form.code
      await request.post('/admin/model-groups', payload)
      Message.success(tr('ai.common.created'))
    }
    done()
    fetchData()
  } catch {
    return false
  } finally {
    formLoading.value = false
  }
}

async function handleDelete(row: any) {
  try {
    await request.delete(`/admin/model-groups/${row.id}`)
    Message.success(tr('ai.common.deleted'))
    fetchData()
  } catch {
  }
}

// ==================== 模型管理弹窗 ====================

const showModelsModal = ref(false)
const modelsLoading = ref(false)
const groupModels = ref<any[]>([])
const allModels = ref<any[]>([])
const selectedModelIds = ref<number[]>([])
const currentGroup = ref<any>(null)

async function fetchAllModels() {
  try {
    const res: any = await request.get('/admin/models/options')
    allModels.value = res.data?.data?.list || res.data?.list || []
  } catch {
  }
}

async function openModelsModal(row: any) {
  currentGroup.value = row
  selectedModelIds.value = []
  showModelsModal.value = true
  modelsLoading.value = true
  try {
    const [groupRes] = await Promise.all([
      request.get(`/admin/model-groups/${row.id}/models`),
      allModels.value.length === 0 ? fetchAllModels() : Promise.resolve(),
    ])
    groupModels.value = (groupRes as any).data?.data?.list || (groupRes as any).data?.list || []
    selectedModelIds.value = groupModels.value.map((m: any) => {
      const found = allModels.value.find((am: any) => am.model_id === m.model_id)
      return found ? found.id : 0
    }).filter((id: number) => id > 0)
  } catch {
  } finally {
    modelsLoading.value = false
  }
}

const transferOptions = computed(() => {
  return allModels.value.map((m: any) => ({
    value: m.id,
    label: `${m.model_id}${m.model_name ? ` (${m.model_name})` : ''}`,
  }))
})

async function handleSaveModels(done: () => void) {
  if (!currentGroup.value) return
  modelsLoading.value = true
  try {
    await request.put(`/admin/model-groups/${currentGroup.value.id}/models`, { model_ids: selectedModelIds.value })
    Message.success(tr('ai.groups.modelsSaved'))
    done()
    fetchData()
  } catch {
    return false
  } finally {
    modelsLoading.value = false
  }
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminModelGroups' })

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
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.modelGroups')" :description="$t('ai.groups.description')">
      <template #actions>
        <AButton type="primary" data-tour="groups-create" @click="openCreate">{{ $t('ai.groups.create') }}</AButton>
      </template>
    </PageHeader>

    <AAlert v-if="!loading && !hasDefaultGroup" type="warning" class="mb-4" closable>
      {{ $t('ai.groups.noDefaultAlert') }}
    </AAlert>

    <ACard :bordered="false" class="mb-4">
      <div class="filter-bar">
        <AInput v-model="filterSearch" :placeholder="$t('ai.groups.searchPlaceholder')" allow-clear style="width: 220px" @clear="resetFilter" @press-enter="() => { pagination.current = 1; fetchData() }" />
        <ASelect v-model="filterStatus" :placeholder="$t('ai.groups.allStatus')" allow-clear style="width: 140px" @change="() => { pagination.current = 1; fetchData() }">
          <AOption value="active">{{ $t('monitor.state.enabled') }}</AOption>
          <AOption value="disabled">{{ $t('monitor.state.disabled') }}</AOption>
        </ASelect>
        <div class="filter-actions">
          <AButton type="primary" @click="() => { pagination.current = 1; fetchData() }"><template #icon><IconSearch /></template>{{ $t('layout.filter.search') }}</AButton>
        </div>
      </div>
    </ACard>

    <ACard :bordered="false">
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        :stripe="true"
        row-key="id"
        :scroll="{ x: 1012 }"
        card-title-key="name"
        card-subtitle-key="code"
        card-badge-key="status"
        :card-fields="['description', 'model_count', 'tenant_count', 'created_at']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination
          v-model:current="pagination.current"
          v-model:page-size="pagination.pageSize"
          :total="pagination.total"
          :show-page-size="pagination.showPageSize"
          :page-size-options="pagination.pageSizeOptions"
          @change="handlePageChange"
          @page-size-change="handlePageSizeChange"
        />
      </div>
    </ACard>

    <!-- 创建/编辑分组弹窗 -->
    <AModal
      v-model:visible="showModal"
      :title="modalTitle"
      :on-before-ok="handleSubmit"
      :ok-loading="formLoading"
    >
      <AForm :model="form" layout="vertical">
        <AFormItem :label="$t('ai.groups.colName')" required>
          <AInput v-model="form.name" :placeholder="$t('ai.groups.namePlaceholder')" />
        </AFormItem>
        <AFormItem v-if="!editingId" :label="$t('ai.groups.formCode')" required>
          <AInput v-model="form.code" :placeholder="$t('ai.groups.codePlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('ai.common.description')">
          <ATextarea v-model="form.description" :placeholder="$t('ai.groups.descPlaceholder')" :auto-size="{ minRows: 2, maxRows: 4 }" />
        </AFormItem>
        <AFormItem :label="$t('ai.groups.defaultSwitch')">
          <ASwitch v-model="form.is_default" />
          <span style="margin-left: 8px; color: var(--color-text-3); font-size: 12px">{{ $t('ai.groups.defaultHint') }}</span>
        </AFormItem>
      </AForm>
    </AModal>

    <!-- 模型管理弹窗 -->
    <AModal
      v-model:visible="showModelsModal"
      :title="$t('ai.groups.modelsTitle', { name: currentGroup?.name || '' })"
      :width="750"
      :on-before-ok="handleSaveModels"
      :ok-loading="modelsLoading"
    >
      <ASpin :loading="modelsLoading" class="models-transfer-wrap">
        <ATransfer
          v-model="selectedModelIds"
          :data="transferOptions"
          :title="[$t('ai.groups.availableModels'), $t('ai.groups.selectedModels')]"
          searchable
          class="models-transfer"
        />
      </ASpin>
    </AModal>
  </div>
</template>

<style scoped>
.page-table {
  padding: 0 20px 20px;
}
.table-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
/* 统计栏移入底部后，去掉全局样式的下边距，与分页栏垂直居中 */
.table-footer :deep(.table-stats) {
  margin-bottom: 0;
}
.mb-4 {
  margin-bottom: 16px;
}
/* 模型穿梭框：弹窗内水平居中，两侧列表加高 */
.models-transfer-wrap {
  display: flex;
  justify-content: center;
}
.models-transfer :deep(.arco-transfer-view) {
  height: 420px;
  /* Arco 默认 200px，模型名较长会被截断，加宽到 300px（750px 弹窗内容区可容纳） */
  width: 300px;
}
</style>
