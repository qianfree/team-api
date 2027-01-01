<script setup lang="ts">
import { ref, reactive, computed, h, onMounted, onActivated } from 'vue'
import { Tag, Button, Space, Message, Modal } from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { hasPermission } from '@/utils/permission'

const canEdit = hasPermission('support:edit')

const loading = ref(false)
const categories = ref<any[]>([])
// 全量分类（不分页），用于父分类选择与父分类名称展示
const allCategories = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })

// 图标选项与租户端帮助中心 categoryIconList 保持一致，避免配出无效图标名
const iconOptions = [
  { value: 'bookOpen', label: tr('system.helpCategories.iconManual') },
  { value: 'document', label: tr('system.helpCategories.iconDocument') },
  { value: 'cog', label: tr('system.helpCategories.iconCog') },
  { value: 'shield', label: tr('system.helpCategories.iconShield') },
  { value: 'key', label: tr('system.helpCategories.iconKey') },
  { value: 'creditCard', label: tr('system.helpCategories.iconCreditCard') },
  { value: 'bell', label: tr('system.helpCategories.iconBell') },
  { value: 'chat', label: tr('system.helpCategories.iconChat') },
  { value: 'bolt', label: tr('system.helpCategories.iconBolt') },
  { value: 'building', label: tr('system.helpCategories.iconBuilding') },
]

function parentName(id: number) {
  if (!id) return '-'
  return allCategories.value.find((c: any) => c.id === id)?.name || `#${id}`
}

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('channel.list.colName'), dataIndex: 'name', width: 160, ellipsis: true, render({ record }) { return record.parent_id ? `└ ${record.name}` : record.name } },
  { title: tr('system.helpCategories.colParent'), dataIndex: 'parent_id', width: 110, render({ record }) { return parentName(record.parent_id) }},
  { title: tr('system.helpCategories.colSlug'), dataIndex: 'slug', width: 140, ellipsis: true },
  { title: tr('tenant.tx.colDescription'), dataIndex: 'description', width: 180, ellipsis: true },
  { title: tr('system.helpCategories.colSort'), dataIndex: 'sort_order', width: 70 },
  { title: tr('system.helpCategories.colArticles'), dataIndex: 'article_count', width: 80 },
  { title: tr('system.helpCategories.colVisible'), dataIndex: 'is_visible', width: 70, render({ record }) {
    return h(Tag, { color: record.is_visible ? 'green' : undefined, size: 'small' }, () => record.is_visible ? tr('system.helpCategories.visible') : tr('system.helpCategories.hidden'))
  }},
  { title: tr('system.common.colCreatedAt'), dataIndex: 'created_at', width: 160 },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 160, fixed: 'right',
    render({ record }) {
      if (!canEdit) return '-'
      return h(Space, { size: 'small' }, () => [
        h(Button, { size: 'small', type: 'text', onClick: () => openEdit(record) }, () => tr('monitor.action.edit')),
        h(Button, { size: 'small', type: 'text', status: 'danger', onClick: () => deleteCategory(record) }, () => tr('monitor.action.del')),
      ])
    },
  },
]

async function fetchList() {
  loading.value = true
  try {
    const res = await request.get('/admin/help-categories', { params: { page: pagination.current, page_size: pagination.pageSize, parent_id: -1 } })
    const data = res.data?.data
    categories.value = data?.list || []
    pagination.total = data?.total || 0
  } catch {} finally { loading.value = false }
}

// 拉全量分类（分类总量小），供父分类选择器与父分类名称展示使用
async function fetchAllCategories() {
  try {
    const res = await request.get('/admin/help-categories', { params: { page: 1, page_size: 500, parent_id: -1 } })
    allCategories.value = res.data?.data?.list || []
  } catch {}
}

// 父分类选项：仅顶级分类可作父级（两级结构），编辑时排除自身
const parentOptions = computed(() => {
  const tops = allCategories.value.filter((c: any) => c.parent_id === 0 && c.id !== editingId.value)
  return [{ value: 0, label: tr('system.helpCategories.topCategory') }, ...tops.map((c: any) => ({ value: c.id, label: c.name }))]
})

// Create / Edit
const showDrawer = ref(false)
const editingId = ref<number | null>(null)
const formLoading = ref(false)
const form = reactive({ parent_id: 0, name: '', slug: '', description: '', sort_order: 0, icon: '' as string | undefined, is_visible: true as boolean })

function resetForm() { Object.assign(form, { parent_id: 0, name: '', slug: '', description: '', sort_order: 0, icon: '', is_visible: true }) }

function openCreate() { editingId.value = null; resetForm(); showDrawer.value = true }

function openEdit(row: any) {
  editingId.value = row.id
  Object.assign(form, { parent_id: row.parent_id || 0, name: row.name, slug: row.slug, description: row.description || '', sort_order: row.sort_order || 0, icon: row.icon || '', is_visible: row.is_visible !== false })
  showDrawer.value = true
}

async function handleSubmit() {
  if (!form.name.trim()) { Message.warning(tr('system.helpCategories.nameRequired')); return }
  if (!form.slug.trim()) { Message.warning(tr('system.helpCategories.slugRequired')); return }
  formLoading.value = true
  try {
    const payload = { ...form, icon: form.icon || '' }
    if (editingId.value) { await request.put(`/admin/help-categories/${editingId.value}`, payload); Message.success(tr('system.common.updated')) }
    else { await request.post('/admin/help-categories', payload); Message.success(tr('system.common.created')) }
    showDrawer.value = false; fetchList(); fetchAllCategories()
  } catch {} finally { formLoading.value = false }
}

async function deleteCategory(row: any) {
  Modal.confirm({ title: tr('system.common.confirmDelete'), content: tr('system.helpCategories.deleteConfirm', { name: row.name }), okText: tr('monitor.action.del'), cancelText: tr('common.action.cancel'), onOk: async () => {
    try { await request.delete(`/admin/help-categories/${row.id}`); Message.success(tr('system.common.deleted')); fetchList(); fetchAllCategories() } catch {}
  }})
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminHelpCategories' })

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

onMounted(() => { fetchList(); fetchAllCategories() })
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.helpCategories')" :description="$t('system.helpCategories.desc')">
      <template #actions>
        <AButton v-if="canEdit" type="primary" @click="openCreate">{{ $t('system.helpCategories.create') }}</AButton>
      </template>
    </PageHeader>
    <ACard :bordered="false">
      <ResponsiveTable :columns="columns" :data="categories" :loading="loading" row-key="id" :scroll="{ x: 1200 }" card-title-key="name" card-subtitle-key="slug" card-badge-key="is_visible" :card-fields="['parent_id', 'description', 'sort_order', 'article_count', 'created_at']" />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" show-page-size @change="fetchList" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchList() }" />
      </div>
    </ACard>

    <ADrawer v-model:visible="showDrawer" :title="editingId ? $t('system.helpCategories.editTitle') : $t('system.helpCategories.create')" :width="480" :mask-closable="false" :footer="true" unmount-on-close>
      <AForm :model="form" :auto-label-width="true" layout="vertical">
        <AFormItem :label="$t('channel.list.colName')" required><AInput v-model="form.name" :placeholder="$t('system.helpCategories.namePlaceholder')" /></AFormItem>
        <AFormItem :label="$t('system.helpCategories.colParent')">
          <ASelect v-model="form.parent_id" :options="parentOptions" :placeholder="$t('system.helpCategories.parentPlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('system.helpCategories.colSlug')" required><AInput v-model="form.slug" :placeholder="$t('system.helpCategories.slugPlaceholder')" /></AFormItem>
        <AFormItem :label="$t('tenant.tx.colDescription')"><ATextarea v-model="form.description" :auto-size="{ minRows: 2, maxRows: 4 }" :placeholder="$t('system.helpCategories.descPlaceholder')" /></AFormItem>
        <AFormItem :label="$t('system.helpCategories.colSort')"><AInputNumber v-model="form.sort_order" :min="0" placeholder="0" class="w-full" /></AFormItem>
        <AFormItem :label="$t('system.helpCategories.labelIcon')"><ASelect v-model="form.icon" :options="iconOptions" allow-clear :placeholder="$t('system.helpCategories.iconPlaceholder')" /></AFormItem>
        <AFormItem :label="$t('system.helpCategories.labelPublic')"><ASwitch v-model="form.is_visible" /></AFormItem>
      </AForm>
      <template #footer>
        <Space><AButton @click="showDrawer = false">{{ $t('common.action.cancel') }}</AButton><AButton type="primary" :loading="formLoading" @click="handleSubmit">{{ $t('common.action.confirm') }}</AButton></Space>
      </template>
    </ADrawer>
  </div>
</template>
