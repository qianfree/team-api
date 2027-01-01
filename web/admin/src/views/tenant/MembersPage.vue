<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import { useRouter } from 'vue-router'
import {
  Tag, Button, Space, Message, Modal, Link,
} from '@arco-design/web-vue'
import { IconSearch } from '@arco-design/web-vue/es/icon'
import type { TableColumnData, FormInstance } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import request from '@/utils/request'
import { useExport } from '@/composables/useExport'
import { hasPermission } from '@/utils/permission'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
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
const filterRole = ref<string | null>(null)
const filterSearch = ref('')
const filterTenantId = ref<string | null>(null)
const filterTenantOptions = ref<{ label: string; value: number }[]>([])

async function fetchFilterTenantOptions(keyword: string) {
  try {
    const res: any = await request.get('/admin/tenants', {
      params: { page: 1, page_size: 20, keyword, status: 'active' },
    })
    const list = res.data?.data?.list || res.data?.list || []
    filterTenantOptions.value = list.map((t: any) => ({
      label: `${t.name}（${t.code}）`,
      value: t.id,
    }))
  } catch { /* ignore */ }
}

// Create member
const showCreateModal = ref(false)
const createFormRef = ref<FormInstance | null>(null)
const createFormLoading = ref(false)
const tenantOptions = ref<{ label: string; value: number }[]>([])

const createForm = reactive({
  tenant_id: null as number | null,
  username: '',
  email: '',
  password: '',
  display_name: '',
  role: 'member' as string,
})

const createRoleOptions = [
  { label: tr('tenant.enum.roleAdmin'), value: 'admin' },
  { label: tr('tenant.enum.roleMember'), value: 'member' },
]

async function fetchTenantOptions(keyword: string) {
  try {
    const res: any = await request.get('/admin/tenants', {
      params: { page: 1, page_size: 20, keyword, status: 'active' },
    })
    const list = res.data?.data?.list || res.data?.list || []
    tenantOptions.value = list.map((t: any) => ({
      label: `${t.name}（${t.code}）`,
      value: t.id,
    }))
  } catch { /* ignore */ }
}

function openCreate() {
  createForm.tenant_id = null
  createForm.username = ''
  createForm.email = ''
  createForm.password = ''
  createForm.display_name = ''
  createForm.role = 'member'
  fetchTenantOptions('')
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
    await request.post('/admin/members', createForm)
    Message.success(tr('tenant.members.created'))
    done()
    fetchData()
  } catch {
    return false
  } finally {
    createFormLoading.value = false
  }
}

const statusOptions = [
  { label: tr('tenant.members.statusAll'), value: '' },
  { label: tr('tenant.enum.memberStatusActive'), value: 'active' },
  { label: tr('tenant.enum.memberStatusDisabled'), value: 'disabled' },
  { label: tr('tenant.enum.memberStatusLocked'), value: 'locked' },
]

const roleOptions = [
  { label: tr('tenant.members.roleAll'), value: '' },
  { label: tr('tenant.enum.roleOwner'), value: 'owner' },
  { label: tr('tenant.enum.roleAdmin'), value: 'admin' },
  { label: tr('tenant.enum.roleMember'), value: 'member' },
]

const roleTagColor: Record<string, string> = {
  owner: 'arcoblue',
  admin: 'green',
  member: undefined,
}
const roleTagLabel: Record<string, string> = {
  owner: tr('tenant.enum.roleOwner'),
  admin: tr('tenant.enum.roleAdmin'),
  member: tr('tenant.enum.roleMember'),
}

const statusTagColor: Record<string, string> = {
  active: 'green',
  disabled: 'orangered',
  locked: 'red',
}
const statusTagLabel: Record<string, string> = {
  active: tr('tenant.enum.memberStatusActive'),
  disabled: tr('tenant.enum.memberStatusDisabled'),
  locked: tr('tenant.enum.memberStatusLocked'),
}

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  {
    title: tr('tenant.members.colUsername'),
    dataIndex: 'username',
    width: 130,
    ellipsis: true,
    render({ record }) {
      return h(Link, {
        onClick: () => goDetail(record.id),
      }, () => record.username)
    },
  },
  { title: tr('tenant.members.colDisplayName'), dataIndex: 'display_name', width: 100, ellipsis: true, render({ record }) { return record.display_name || '-' } },
  { title: tr('tenant.members.colEmail'), dataIndex: 'email', width: 180, ellipsis: true, render({ record }) { return record.email || '-' } },
  {
    title: tr('tenant.members.colRole'),
    dataIndex: 'role',
    width: 80,
    render({ record }) {
      return h(Tag, { color: roleTagColor[record.role], size: 'small' }, () => roleTagLabel[record.role] || record.role)
    },
  },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'status',
    width: 70,
    render({ record }) {
      const locked = !!record.locked_until && new Date(record.locked_until) > new Date()
      const key = locked ? 'locked' : record.status
      return h(Tag, { color: statusTagColor[key], size: 'small' }, () => statusTagLabel[key] || record.status)
    },
  },
  { title: tr('tenant.members.colTenant'), dataIndex: 'tenant_name', width: 130, ellipsis: true },
  { title: tr('tenant.members.colTenantCode'), dataIndex: 'tenant_code', width: 100 },
  { title: tr('tenant.members.colLastLogin'), dataIndex: 'last_login_at', width: 180 },
  { title: tr('tenant.members.colLoginIp'), dataIndex: 'last_login_ip', width: 130 },
  { title: tr('tenant.common.createdAt'), dataIndex: 'created_at', width: 180 },
  {
    title: tr('monitor.col.actions'),
    dataIndex: 'actions',
    width: 230,
    fixed: 'right',
    render({ record }) {
      const actions: any[] = [
        h(Button, {
          type: 'outline',
          size: 'mini',
          onClick: () => goDetail(record.id),
        }, () => tr('channel.action.detail')),
      ]
      // 禁用/启用/改密/解锁四个动作在后端要求 member:manage（只读的 member:view
      // 只能看列表与详情）。无权限时不渲染写操作按钮，避免点了才拿到 403。
      if (hasPermission('member:manage')) {
        const isDisabled = record.status === 'disabled'
        const locked = !!record.locked_until && new Date(record.locked_until) > new Date()
        actions.push(
          h(Button, {
            type: 'outline',
            size: 'mini',
            status: isDisabled ? 'success' : 'warning',
            onClick: () => handleToggleStatus(record),
          }, () => isDisabled ? tr('tenant.enum.memberActionEnable') : tr('tenant.enum.memberActionDisable')),
          h(Button, {
            type: 'outline',
            size: 'mini',
            onClick: () => handleResetPassword(record),
          }, () => tr('tenant.members.resetPassword')),
        )
        if (locked) {
          actions.push(h(Button, {
            type: 'outline',
            size: 'mini',
            status: 'success',
            onClick: () => handleUnlock(record),
          }, () => tr('tenant.members.unlock')))
        }
      }
      return h(Space, { size: 4 }, () => actions)
    },
  },
]

async function fetchData() {
  loading.value = true
  try {
    const params: Record<string, any> = {
      page: pagination.current,
      page_size: pagination.pageSize,
    }
    if (filterStatus.value) params.status = filterStatus.value
    if (filterRole.value) params.role = filterRole.value
    if (filterSearch.value) params.keyword = filterSearch.value
    if (filterTenantId.value) params.tenant_id = filterTenantId.value

    const res: any = await request.get('/admin/members', { params })
    data.value = res.data?.data?.list || res.data?.list || []
    pagination.total = res.data?.data?.total || res.data?.total || 0
  } catch {
    // error toast already shown by interceptor
    data.value = []
    pagination.total = 0
  } finally {
    loading.value = false
  }
}

function handleToggleStatus(record: any) {
  const isDisabled = record.status === 'disabled'
  Modal.warning({
    title: isDisabled ? tr('tenant.members.confirmEnableTitle') : tr('tenant.members.confirmDisableTitle'),
    content: isDisabled ? tr('tenant.members.confirmEnable', { username: record.username }) : tr('tenant.members.confirmDisable', { username: record.username }),
    hideCancel: false,
    okText: tr('common.action.confirm'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        const endpoint = isDisabled
          ? `/admin/members/${record.id}/enable`
          : `/admin/members/${record.id}/disable`
        await request.put(endpoint)
        Message.success(isDisabled ? tr('tenant.members.enableSuccess') : tr('tenant.members.disableSuccess'))
        fetchData()
      } catch {
        // error toast already shown by interceptor
      }
    },
  })
}

function handleUnlock(record: any) {
  Modal.warning({
    title: tr('tenant.members.confirmUnlockTitle'),
    content: tr('tenant.members.confirmUnlock', { username: record.username }),
    hideCancel: false,
    okText: tr('common.action.confirm'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.put(`/admin/members/${record.id}/unlock`)
        Message.success(tr('tenant.members.unlockSuccess'))
        fetchData()
      } catch {
        // error toast already shown by interceptor
      }
    },
  })
}

function handleResetPassword(record: any) {
  Modal.warning({
    title: tr('tenant.members.confirmResetTitle'),
    content: tr('tenant.members.confirmReset', { username: record.username }),
    hideCancel: false,
    okText: tr('tenant.members.okReset'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        const res: any = await request.put(`/admin/members/${record.id}/reset-password`)
        const newPassword = res.data?.data?.new_password
        if (newPassword) {
          Modal.success({
            title: tr('tenant.members.resetDoneTitle'),
            content: tr('tenant.members.resetDone', { username: record.username, password: newPassword }),
            okText: tr('tenant.members.okGotIt'),
          })
        } else {
          Message.success(tr('tenant.members.resetSuccess'))
        }
      } catch {
        // error toast already shown by interceptor
      }
    },
  })
}

function goDetail(id: number) {
  router.push({ name: 'AdminMemberDetail', params: { id } })
}

function handleFilter() {
  pagination.current = 1
  fetchData()
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminMembers' })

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
  fetchFilterTenantOptions('')
  fetchData()
})

const { exporting, exportFile } = useExport({
  url: '/admin/tenants/members/export',
  getFilters: () => ({
    status: filterStatus.value,
    role: filterRole.value,
    keyword: filterSearch.value,
    tenant_id: filterTenantId.value,
  }),
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.members')" :description="$t('tenant.members.desc')">
      <template #actions>
        <AButton type="primary" @click="openCreate">{{ $t('tenant.members.add') }}</AButton>
        <ADropdown trigger="hover">
          <AButton :loading="exporting">{{ $t('tenant.members.export') }}</AButton>
          <template #content>
            <ADoption @click="exportFile('csv')">{{ $t('channel.list.exportCsv') }}</ADoption>
            <ADoption @click="exportFile('xlsx')">{{ $t('channel.list.exportExcel') }}</ADoption>
          </template>
        </ADropdown>
      </template>
    </PageHeader>

    <!-- Filters -->
    <ACard :bordered="false" class="mb-4">
      <div class="filter-bar">
        <ASelect
          v-model="filterTenantId"
          :options="filterTenantOptions"
          :placeholder="$t('tenant.members.selectTenant')"
          allow-clear
          allow-search
          :filter-option="false"
          style="width: 220px"
          @search="fetchFilterTenantOptions"
          @change="handleFilter"
          @clear="handleFilter"
        />
        <ASelect
          v-model="filterStatus"
          :options="statusOptions"
          :placeholder="$t('monitor.col.status')"
          allow-clear
          style="width: 120px"
          @change="handleFilter"
        />
        <ASelect
          v-model="filterRole"
          :options="roleOptions"
          :placeholder="$t('tenant.members.rolePlaceholder')"
          allow-clear
          style="width: 120px"
          @change="handleFilter"
        />
        <AInput
          v-model="filterSearch"
          :placeholder="$t('tenant.members.searchPlaceholder')"
          allow-clear
          style="width: 200px"
          @keydown.enter="handleFilter"
          @clear="handleFilter"
        />
        <div class="filter-actions">
          <AButton type="primary" @click="handleFilter"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</AButton>
        </div>
      </div>
    </ACard>

    <!-- Table -->
    <ACard :bordered="false">
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        :scroll="{ x: 1500 }"
        :stripe="true"
        row-key="id"
        card-title-key="username"
        card-subtitle-key="tenant_name"
        card-badge-key="status"
        :card-fields="['display_name', 'role', 'email', 'last_login_at']"
      >
        <!-- 卡片操作栏：移动端用 small outline（比桌面列 render 的 mini 更易点）；桌面端表格走列 render 的 outline 按钮 -->
        <template #card-actions="{ row }">
          <AButton size="small" type="outline" @click="goDetail(row.id)">
            {{ $t('channel.action.detail') }}
          </AButton>
          <template v-if="hasPermission('member:manage')">
            <AButton
              size="small"
              type="outline"
              :status="row.status === 'disabled' ? 'success' : 'warning'"
              @click="handleToggleStatus(row)"
            >
              {{ row.status === 'disabled' ? $t('tenant.enum.memberActionEnable') : $t('tenant.enum.memberActionDisable') }}
            </AButton>
            <AButton size="small" type="outline" @click="handleResetPassword(row)">
              {{ $t('tenant.members.resetPassword') }}
            </AButton>
            <AButton
              v-if="row.locked_until && new Date(row.locked_until) > new Date()"
              size="small"
              type="outline"
              status="success"
              @click="handleUnlock(row)"
            >
              {{ $t('tenant.members.unlock') }}
            </AButton>
          </template>
        </template>
      </ResponsiveTable>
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

    <!-- Create Member Modal -->
    <AModal
      v-model:visible="showCreateModal"
      :title="$t('tenant.members.add')"
      :mask-closable="false"
      :width="520"
      :on-before-ok="handleCreateSubmit"
      :ok-loading="createFormLoading"
    >
      <AForm ref="createFormRef" :model="createForm" :auto-label-width="true" layout="vertical">
        <AFormItem field="tenant_id" :label="$t('tenant.members.formTenant')" :rules="[{ required: true, message: $t('tenant.members.formTenantRequired') }]">
          <ASelect
            v-model="createForm.tenant_id"
            :options="tenantOptions"
            :placeholder="$t('tenant.members.formTenantPlaceholder')"
            allow-search
            :filter-option="false"
            @search="fetchTenantOptions"
          />
        </AFormItem>
        <AFormItem field="username" :label="$t('tenant.members.formUsername')" :rules="[{ required: true, message: $t('tenant.members.formUsernameRequired') }, { minLength: 3, maxLength: 50, message: $t('tenant.members.formUsernameLength') }]">
          <AInput v-model="createForm.username" :placeholder="$t('tenant.members.formUsernamePlaceholder')" />
        </AFormItem>
        <AFormItem field="email" :label="$t('tenant.members.formEmail')" :rules="[{ required: true, message: $t('tenant.members.formEmailRequired') }, { type: 'email', message: $t('tenant.members.formEmailInvalid') }]">
          <AInput v-model="createForm.email" :placeholder="$t('tenant.members.formEmailPlaceholder')" />
        </AFormItem>
        <AFormItem field="password" :label="$t('tenant.members.formPassword')" :rules="[{ required: true, message: $t('tenant.members.formPasswordRequired') }, { minLength: 8, maxLength: 64, message: $t('tenant.members.formPasswordLength') }]">
          <AInput v-model="createForm.password" type="password" :placeholder="$t('tenant.members.formPasswordPlaceholder')" />
        </AFormItem>
        <AFormItem field="display_name" :label="$t('tenant.members.formDisplayName')">
          <AInput v-model="createForm.display_name" :placeholder="$t('tenant.members.formDisplayNamePlaceholder')" />
        </AFormItem>
        <AFormItem field="role" :label="$t('tenant.members.formRole')" :rules="[{ required: true, message: $t('tenant.members.formRoleRequired') }]">
          <ASelect v-model="createForm.role" :options="createRoleOptions" />
        </AFormItem>
      </AForm>
    </AModal>
  </div>
</template>

<style scoped>
.table-footer {
  display: flex;
  justify-content: flex-end;
  padding-top: 16px;
}
</style>
