<script setup lang="ts">
import { ref, reactive, computed, onMounted, onActivated, h } from 'vue'
import { useRouter } from 'vue-router'
import {
  Tag, Button, Space, Message,
} from '@arco-design/web-vue'
import { IconSearch, IconSync, IconDownload } from '@arco-design/web-vue/es/icon'
import type { TableColumnData, FormInstance } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import request from '@/utils/request'
import { useExport } from '@/composables/useExport'
import { useTableColumns } from '@/composables/useTableColumns'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import TableColumnSetting from '@/components/TableColumnSetting.vue'
import { displayCurrency, formatBilling } from '@/composables/useCurrency'
import { tr } from '@/i18n'

const router = useRouter()

const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showPageSize: true,
  pageSizeOptions: [10, 20, 50],
})

const filterStatus = ref<string | null>(null)
const filterSearch = ref('')
const filterTag = ref('')
const filterLevel = ref<number | null>(null)

const statusOptions = [
  { label: tr('tenant.list.statusAll'), value: '' },
  { label: tr('tenant.enum.tenantStatusActive'), value: 'active' },
  { label: tr('tenant.enum.tenantStatusSuspended'), value: 'suspended' },
  { label: tr('tenant.enum.tenantStatusClosed'), value: 'closed' },
]

const statusTagColor: Record<string, string> = {
  active: 'green',
  suspended: 'orangered',
  closed: undefined,
}
const statusTagLabel: Record<string, string> = {
  active: tr('tenant.enum.tenantStatusActive'),
  suspended: tr('tenant.enum.tenantStatusSuspended'),
  closed: tr('tenant.enum.tenantStatusClosed'),
}

// Level config options
const levelOptions = ref<any[]>([])

// Edit modal
const showModal = ref(false)
const modalTitle = ref(tr('tenant.list.edit'))
const formRef = ref<FormInstance | null>(null)
const formLoading = ref(false)
const editingId = ref<number | null>(null)
const editingVersion = ref(0)

const form = reactive({
  name: '',
  max_members: null as number | null,
  max_concurrency: null as number | null,
  level: null as number | null,
  tags: [] as string[],
  remark: '',
})

// Create modal
const showCreateModal = ref(false)
const createFormRef = ref<FormInstance | null>(null)
const createFormLoading = ref(false)

const createForm = reactive({
  tenant_name: '',
  tenant_code: '',
  username: '',
  email: '',
  password: '',
  max_members: 10 as number | null,
  max_concurrency: 0 as number | null,
  tags: [] as string[],
  remark: '',
})

function openCreate() {
  createForm.tenant_name = ''
  createForm.tenant_code = ''
  createForm.username = ''
  createForm.email = ''
  createForm.password = ''
  createForm.max_members = null
  createForm.max_concurrency = null
  createForm.tags = []
  createForm.remark = ''
  showCreateModal.value = true
}

async function handleCreateSubmit(done: () => void) {
  try {
    const errors = await createFormRef.value?.validate()
    if (errors) return
  } catch {
    return
  }

  createFormLoading.value = true
  try {
    const payload: Record<string, any> = {
      tenant_name: createForm.tenant_name,
      tenant_code: createForm.tenant_code,
      username: createForm.username,
      email: createForm.email,
      password: createForm.password,
      tags: createForm.tags,
      remark: createForm.remark,
    }
    if (createForm.max_members != null) payload.max_members = createForm.max_members
    if (createForm.max_concurrency != null) payload.max_concurrency = createForm.max_concurrency
    await request.post('/admin/tenants', payload)
    Message.success(tr('tenant.list.created'))
    done()
    fetchData()
  } catch {
    return false
  } finally {
    createFormLoading.value = false
  }
}

// 列定义为 computed：钱包余额列头币种跟随本位币（配置异步加载后自动更新）
const baseColumns = computed<TableColumnData[]>(() => [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: tr('tenant.list.colName'), dataIndex: 'name', width: 160, ellipsis: true },
  { title: tr('tenant.list.colCode'), dataIndex: 'code', width: 120 },
  { title: tr('tenant.list.colOwner'), dataIndex: 'owner_name', width: 100, ellipsis: true },
  {
    title: tr('tenant.list.colMembers'),
    dataIndex: 'member_count',
    width: 100,
    render({ record }) {
      const limit = record.effective_max_members ?? record.max_members
      return `${record.member_count || 0}/${limit ? limit : tr('tenant.common.unlimited')}`
    },
  },
  {
    title: tr('tenant.list.colConcurrency'),
    dataIndex: 'effective_max_concurrency',
    width: 110,
    render({ record }) {
      const val = record.effective_max_concurrency ?? record.max_concurrency
      const text = val ? `${val}` : tr('tenant.common.unlimited')
      if (record.max_concurrency != null) {
        return h(Space, { size: 4 }, () => [
          h('span', text),
          h(Tag, { color: 'arcoblue', size: 'small' }, () => tr('tenant.common.customTag')),
        ])
      }
      return text
    },
  },
  {
    title: tr('tenant.list.colLevel'),
    dataIndex: 'level',
    width: 130,
    render({ record }) {
      const lv = record.level
      const lvConfig = levelOptions.value.find((o: any) => o.level === lv)
      const name = lvConfig?.name || (lv != null ? `LV${lv}` : '-')
      const tags = [
        h(Tag, { color: 'blue', size: 'small' }, () => name),
      ]
      if (lvConfig && lvConfig.price_multiplier != null && lvConfig.price_multiplier < 1) {
        const discount = Math.round((1 - lvConfig.price_multiplier) * 100)
        tags.push(h(Tag, { color: 'green', size: 'small' }, () => tr('tenant.list.discountTag', { discount })))
      }
      return h(Space, { size: 4 }, () => tags)
    },
  },
  {
    title: tr('tenant.list.colWalletBalance', { currency: displayCurrency.value }),
    dataIndex: 'wallet_balance',
    width: 120,
    render({ record }) {
      const val = parseFloat(record.wallet_balance || '0')
      return formatBilling(val, 2)
    },
  },
  {
    title: tr('tenant.list.colTotalConsumed', { currency: displayCurrency.value }),
    dataIndex: 'total_consumed',
    width: 130,
    render({ record }) {
      const val = parseFloat(record.total_consumed || '0')
      return formatBilling(val, 2)
    },
  },
  {
    title: tr('tenant.list.colTags'),
    dataIndex: 'tags',
    width: 140,
    render({ record }) {
      const tags: string[] = record.tags || []
      if (!tags.length) return '-'
      return h(Space, { size: 4, wrap: 'wrap' }, () => tags.slice(0, 3).map((t) =>
        h(Tag, { color: 'arcoblue', size: 'small' }, () => t),
      ).concat(tags.length > 3 ? [h('span', { class: 'text-xs text-gray-400' }, `+${tags.length - 3}`)] : []))
    },
  },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'status',
    width: 80,
    render({ record }) {
      return h(Tag, { color: statusTagColor[record.status], size: 'small' }, () => statusTagLabel[record.status] || record.status)
    },
  },
  { title: tr('tenant.common.createdAt'), dataIndex: 'created_at', width: 170 },
  {
    title: tr('monitor.col.actions'),
    dataIndex: 'actions',
    width: 140,
    fixed: 'right',
    render({ record }) {
      return h(Space, { size: 4 }, () => [
        h(Button, { size: 'small', type: 'primary', onClick: () => openDetail(record) }, () => tr('channel.action.detail')),
        h(Button, { size: 'small', onClick: () => openEdit(record) }, () => tr('monitor.action.edit')),
      ])
    },
  },
])

// 表格列控制：列显隐/排序/固定/列宽记忆 + 密度切换，持久化到 localStorage；
// baseColumns 为 computed（钱包余额列头币种异步变更），composable 内部 watch 会自动同步元数据
const {
  columns,
  scrollX,
  tableSize,
  columnResizable,
  columnSettings,
  isCustomized,
  setTableSize,
  setColumnResizable,
  setColumnVisible,
  setAllVisible,
  reorderColumns,
  setColumnWidth,
  setColumnFixed,
  resetColumns,
} = useTableColumns('admin_tenants', baseColumns)

async function fetchData() {
  loading.value = true
  try {
    const params: Record<string, any> = {
      page: pagination.current,
      page_size: pagination.pageSize,
    }
    if (filterStatus.value) params.status = filterStatus.value
    if (filterSearch.value) params.keyword = filterSearch.value
    if (filterTag.value.trim()) params.tag = filterTag.value.trim()
    if (filterLevel.value != null) params.level = filterLevel.value

    const res: any = await request.get('/admin/tenants', { params })
    data.value = res.data?.data?.list || res.data?.list || []
    pagination.total = res.data?.data?.total || res.data?.total || 0
  } catch {
    data.value = []
    pagination.total = 0
  } finally {
    loading.value = false
  }
}

function handleFilter() {
  pagination.current = 1
  fetchData()
}

function openEdit(row: any) {
  modalTitle.value = tr('tenant.list.edit')
  editingId.value = row.id
  editingVersion.value = row.version || 0
  form.name = row.name
  form.max_members = row.max_members ?? null
  form.max_concurrency = row.max_concurrency ?? null
  form.level = row.level ?? null
  form.tags = Array.isArray(row.tags) ? [...row.tags] : []
  form.remark = row.remark || ''
  showModal.value = true
}

async function handleSubmit(done: () => void) {
  try {
    const errors = await formRef.value?.validate()
    if (errors) return
  } catch {
    return
  }

  formLoading.value = true
  try {
    await request.put(`/admin/tenants/${editingId.value}`, {
      name: form.name,
      max_members: form.max_members,
      max_concurrency: form.max_concurrency,
      level: form.level,
      tags: form.tags,
      remark: form.remark,
    })
    Message.success(tr('tenant.list.updated'))
    done()
    fetchData()
  } catch {
    return false
  } finally {
    formLoading.value = false
  }
}

function openDetail(row: any) {
  router.push({ name: 'AdminTenantDetail', params: { id: row.id } })
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminTenants' })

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
  fetchLevelConfigs()
})

async function fetchLevelConfigs() {
  try {
    const res: any = await request.get('/admin/tenant-level-configs')
    levelOptions.value = res.data?.data?.list || res.data?.list || res.data?.data || []
  } catch {
    levelOptions.value = []
  }
}

const { exporting, exportFile } = useExport({
  url: '/admin/tenants/export',
  getFilters: () => ({
    status: filterStatus.value,
    keyword: filterSearch.value,
    tag: filterTag.value.trim() || undefined,
    level: filterLevel.value ?? undefined,
  }),
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.tenants')" :description="$t('tenant.list.desc')">
      <template #actions>
        <AButton type="primary" @click="openCreate">{{ $t('tenant.list.create') }}</AButton>
      </template>
    </PageHeader>

    <!-- Filters -->
    <ACard :bordered="false" class="mb-4">
      <div class="filter-bar">
        <ASelect
          v-model="filterStatus"
          :options="statusOptions"
          :placeholder="$t('monitor.col.status')"
          allow-clear
          style="width: 120px"
          @change="handleFilter"
        />
        <ASelect
          v-model="filterLevel"
          :placeholder="$t('tenant.list.colLevel')"
          allow-clear
          style="width: 140px"
          @change="handleFilter"
        >
          <AOption v-for="opt in levelOptions" :key="opt.level" :value="opt.level">
            {{ opt.name }}
          </AOption>
        </ASelect>
        <AInput
          v-model="filterSearch"
          :placeholder="$t('tenant.list.searchPlaceholder')"
          allow-clear
          style="width: 220px"
          @keydown.enter="handleFilter"
          @clear="handleFilter"
        />
        <AInput
          v-model="filterTag"
          :placeholder="$t('tenant.list.tagPlaceholder')"
          allow-clear
          style="width: 160px"
          @keydown.enter="handleFilter"
          @clear="handleFilter"
        />
        <div class="filter-actions">
          <AButton type="primary" @click="handleFilter"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</AButton>
        </div>
      </div>
    </ACard>

    <!-- Table -->
    <ACard :bordered="false" :body-style="{ padding: '8px 16px 14px' }">
      <!-- 表格工具栏：左刷新，右导出报表 + 表格设置（列显隐/排序/固定/密度） -->
      <div class="mb-2 flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-1)] pb-1.5">
        <AButton
          type="text"
          size="small"
          class="!h-6 !px-2 !text-xs !text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]"
          :loading="loading"
          @click="fetchData"
        >
          <template #icon><IconSync /></template>
          {{ $t('tenant.common.refresh') }}
        </AButton>
        <div class="flex items-center gap-0.5">
          <ADropdown trigger="hover">
            <AButton
              type="text"
              size="small"
              class="!h-6 !px-2 !text-xs !text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]"
              :loading="exporting"
            >
              <template #icon><IconDownload /></template>
              {{ $t('tenant.list.exportReport') }}
            </AButton>
            <template #content>
              <ADoption @click="exportFile('csv')">{{ $t('channel.list.exportCsv') }}</ADoption>
              <ADoption @click="exportFile('xlsx')">{{ $t('channel.list.exportExcel') }}</ADoption>
            </template>
          </ADropdown>
          <TableColumnSetting
            button-type="text"
            button-size="mini"
            :items="columnSettings"
            :size="tableSize"
            :resizable="columnResizable"
            :customized="isCustomized"
            @update:size="setTableSize"
            @update:resizable="setColumnResizable"
            @toggle-visible="setColumnVisible"
            @toggle-all="setAllVisible"
            @toggle-fixed="setColumnFixed"
            @reorder="reorderColumns"
            @reset="resetColumns"
          />
        </div>
      </div>
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        :scroll="{ x: scrollX }"
        :stripe="true"
        :size="tableSize"
        :column-resizable="columnResizable"
        row-key="id"
        card-title-key="name"
        card-subtitle-key="code"
        card-badge-key="status"
        :card-fields="['owner_name', 'member_count', 'level', 'wallet_balance', 'total_consumed']"
        @column-resize="setColumnWidth"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination
          v-model:current="pagination.current"
          v-model:page-size="pagination.pageSize"
          :total="pagination.total"
          :page-size-options="pagination.pageSizeOptions"
          show-page-size
          @change="fetchData"
          @page-size-change="(size: number) => { pagination.pageSize = size; pagination.current = 1; fetchData() }"
        />
      </div>
    </ACard>

    <!-- Edit Modal -->
    <AModal
      v-model:visible="showModal"
      :title="modalTitle"
      :mask-closable="false"
      :width="540"
      :on-before-ok="handleSubmit"
      :ok-loading="formLoading"
    >
      <AForm ref="formRef" :model="form" :auto-label-width="true" layout="vertical">
        <AFormItem field="name" :label="$t('tenant.list.name')" :rules="[{ required: true, message: $t('tenant.list.nameRequired') }]">
          <AInput v-model="form.name" :placeholder="$t('tenant.list.nameRequired')" />
        </AFormItem>
        <AFormItem field="level" :label="$t('tenant.list.level')">
          <ASelect
            v-model="form.level"
            :placeholder="$t('tenant.list.levelPlaceholder')"
            allow-clear
            class="w-full"
          >
            <AOption v-for="opt in levelOptions" :key="opt.level" :value="opt.level">
              {{ opt.name }}{{ $t('tenant.common.levelPercent', { percent: opt.price_multiplier != null ? Math.round((1 - opt.price_multiplier) * 100) : 0 }) }}
            </AOption>
          </ASelect>
        </AFormItem>
        <ASpace :size="16" class="w-full">
          <AFormItem field="max_members" :label="$t('tenant.list.maxMembers')" :extra="$t('tenant.list.followLevelExtra')" class="flex-1">
            <AInputNumber v-model="form.max_members" :min="1" :max="10000" :placeholder="$t('tenant.list.maxMembers')" allow-clear class="w-full" />
          </AFormItem>
          <AFormItem field="max_concurrency" :label="$t('tenant.list.concurrency')" :extra="$t('tenant.list.followLevelExtra')" class="flex-1">
            <AInputNumber v-model="form.max_concurrency" :min="0" :placeholder="$t('tenant.list.concurrency')" allow-clear class="w-full" />
          </AFormItem>
        </ASpace>
        <AFormItem field="tags" :label="$t('tenant.list.tags')" :extra="$t('tenant.list.tagsExtra')">
          <AInputTag v-model="form.tags" :max-tag-count="10" :placeholder="$t('tenant.list.tagsPlaceholder')" allow-clear />
        </AFormItem>
        <AFormItem field="remark" :label="$t('tenant.list.remark')" :extra="$t('tenant.list.remarkExtra')">
          <ATextarea v-model="form.remark" :placeholder="$t('tenant.list.remarkPlaceholder')" :max-length="1000" show-word-limit :auto-size="{ minRows: 2, maxRows: 5 }" />
        </AFormItem>
      </AForm>
    </AModal>

    <!-- Create Tenant Modal -->
    <AModal
      v-model:visible="showCreateModal"
      :title="$t('tenant.list.create')"
      :mask-closable="false"
      :width="560"
      :on-before-ok="handleCreateSubmit"
      :ok-loading="createFormLoading"
    >
      <AForm ref="createFormRef" :model="createForm" :auto-label-width="true" layout="vertical">
        <AFormItem field="tenant_name" :label="$t('tenant.list.name')" :rules="[{ required: true, message: $t('tenant.list.nameRequired') }, { minLength: 2, maxLength: 100, message: $t('tenant.list.nameLength') }]">
          <AInput v-model="createForm.tenant_name" :placeholder="$t('tenant.create.namePlaceholder')" />
        </AFormItem>
        <AFormItem field="tenant_code" :label="$t('tenant.create.code')" :rules="[{ required: true, message: $t('tenant.create.codeRequired') }, { minLength: 3, maxLength: 30, message: $t('tenant.create.codeLength') }, { match: /^[a-z0-9][a-z0-9-]*[a-z0-9]$/, message: $t('tenant.create.codeRule') }]">
          <AInput v-model="createForm.tenant_code" :placeholder="$t('tenant.create.codePlaceholder')" />
        </AFormItem>
        <AFormItem field="username" :label="$t('tenant.create.ownerUsername')" :rules="[{ required: true, message: $t('tenant.create.ownerUsernameRequired') }, { minLength: 3, maxLength: 50, message: $t('tenant.create.ownerUsernameLength') }]">
          <AInput v-model="createForm.username" :placeholder="$t('tenant.create.ownerUsernamePlaceholder')" />
        </AFormItem>
        <AFormItem field="email" :label="$t('tenant.create.ownerEmail')" :rules="[{ required: true, message: $t('tenant.create.emailRequired') }, { type: 'email', message: $t('tenant.create.emailInvalid') }]">
          <AInput v-model="createForm.email" :placeholder="$t('tenant.create.ownerEmail')" />
        </AFormItem>
        <AFormItem field="password" :label="$t('tenant.create.ownerPassword')" :rules="[{ required: true, message: $t('tenant.create.passwordRequired') }, { minLength: 8, maxLength: 64, message: $t('tenant.create.passwordLength') }]">
          <AInput v-model="createForm.password" type="password" :placeholder="$t('tenant.create.passwordPlaceholder')" />
        </AFormItem>
        <ASpace :size="16" class="w-full">
          <AFormItem field="max_members" :label="$t('tenant.list.maxMembers')" :extra="$t('tenant.list.followLevelExtra')" class="flex-1">
            <AInputNumber v-model="createForm.max_members" :min="1" :max="10000" :placeholder="$t('tenant.list.followLevelExtra')" allow-clear class="w-full" />
          </AFormItem>
          <AFormItem field="max_concurrency" :label="$t('tenant.list.concurrency')" :extra="$t('tenant.list.followLevelExtra')" class="flex-1">
            <AInputNumber v-model="createForm.max_concurrency" :min="0" :placeholder="$t('tenant.list.followLevelExtra')" allow-clear class="w-full" />
          </AFormItem>
        </ASpace>
        <AFormItem field="tags" :label="$t('tenant.list.tags')" :extra="$t('tenant.list.tagsExtra')">
          <AInputTag v-model="createForm.tags" :max-tag-count="10" :placeholder="$t('tenant.list.tagsPlaceholder')" allow-clear />
        </AFormItem>
        <AFormItem field="remark" :label="$t('tenant.list.remark')" :extra="$t('tenant.list.remarkExtra')">
          <ATextarea v-model="createForm.remark" :placeholder="$t('tenant.list.remarkPlaceholder')" :max-length="1000" show-word-limit :auto-size="{ minRows: 2, maxRows: 5 }" />
        </AFormItem>
      </AForm>
    </AModal>
  </div>
</template>

<style scoped>
/* 表格工具栏与底部统计/分页布局由全局 .page-table 样式接管 */
</style>
