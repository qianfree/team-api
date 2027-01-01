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

const loading = ref(false)
const messages = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })

const typeFilter = ref<string | undefined>(undefined)
const typeOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('operation.messages.type.system'), value: 'system' },
  { label: tr('operation.messages.type.notification'), value: 'notification' },
  { label: tr('operation.messages.type.alert'), value: 'alert' },
]

const channelLabelMap: Record<string, string> = { email: tr('operation.common.channel.email'), in_app: tr('operation.common.channel.in_app'), sms: tr('operation.common.channel.sms'), webhook: tr('operation.common.channel.webhook') }
const typeColorMap: Record<string, string> = { system: 'arcoblue', notification: 'green', alert: 'orangered' }
const typeLabelMap: Record<string, string> = { system: tr('operation.messages.type.system'), notification: tr('operation.messages.type.notification'), alert: tr('operation.messages.type.alert') }

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('monitor.col.tenant'), dataIndex: 'tenant_name', width: 140, render({ record }) { return record.tenant_name || '-' } },
  { title: tr('tenant.tx.colUser'), dataIndex: 'user_name', width: 120, render({ record }) { return record.user_name || (record.user_id ? tr('operation.messages.userFallback', { id: record.user_id }) : tr('operation.messages.allUsers')) } },
  { title: tr('monitor.col.type'), dataIndex: 'type', width: 80, render({ record }) {
    return h(Tag, { color: typeColorMap[record.type] || undefined, size: 'small' }, () => typeLabelMap[record.type] || record.type)
  }},
  { title: tr('operation.common.colTitle'), dataIndex: 'title', width: 180, ellipsis: true, tooltip: true },
  { title: tr('operation.common.colChannel'), dataIndex: 'channel', width: 90, render({ record }) {
    return h(Tag, { size: 'small' }, () => channelLabelMap[record.channel] || record.channel)
  }},
  { title: tr('operation.messages.colRead'), dataIndex: 'is_read', width: 70, render({ record }) {
    return h(Tag, { color: record.is_read ? 'green' : undefined, size: 'small' }, () => record.is_read ? tr('operation.messages.readYes') : tr('operation.messages.readNo'))
  }},
  { title: tr('operation.messages.colBroadcast'), dataIndex: 'is_broadcast', width: 70, render({ record }) {
    return h(Tag, { color: record.is_broadcast ? 'orangered' : undefined, size: 'small' }, () => record.is_broadcast ? tr('operation.messages.broadcastTag') : '-')
  }},
  { title: tr('operation.common.colCreatedAt'), dataIndex: 'created_at', width: 170 },
]

async function fetchList() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (typeFilter.value) params.type = typeFilter.value
    const res = await request.get('/admin/notification/messages', { params })
    const data = res.data?.data
    messages.value = data?.list || []
    pagination.total = data?.total || 0
  } catch {
    // error auto-displayed by Axios interceptor
  } finally {
    loading.value = false
  }
}

// === Tenant selector (shared by send & broadcast modals) ===
const tenantOptions = ref<{ value: number; label: string }[]>([])
const tenantLoading = ref(false)
const tenantKeyword = ref('')
const tenantPage = ref(1)
const tenantHasMore = ref(false)

let tenantSearchTimer: ReturnType<typeof setTimeout> | null = null

async function fetchTenantOptions(reset = true) {
  tenantLoading.value = true
  try {
    const params: any = { page: tenantPage.value, page_size: 20 }
    if (tenantKeyword.value) params.keyword = tenantKeyword.value
    const res = await request.get('/admin/tenants/select', { params })
    const d = res.data?.data
    const list: { id: number; name: string; code: string }[] = d?.list || []
    const items = list.map(t => ({ value: t.id, label: `${t.name} (${t.code})` }))
    if (reset) {
      tenantOptions.value = items
    } else {
      tenantOptions.value = [...tenantOptions.value, ...items]
    }
    const total: number = d?.total || 0
    tenantHasMore.value = tenantOptions.value.length < total
  } catch {
    // ignore
  } finally {
    tenantLoading.value = false
  }
}

function handleTenantSearch(val: string) {
  if (tenantSearchTimer) clearTimeout(tenantSearchTimer)
  tenantSearchTimer = setTimeout(() => {
    tenantKeyword.value = val
    tenantPage.value = 1
    fetchTenantOptions(true)
  }, 300)
}

function handleTenantScrollReachEdge(e: Event) {
  if (!tenantHasMore.value || tenantLoading.value) return
  const el = e.target as HTMLElement
  const bottom = el.scrollHeight - el.scrollTop - el.clientHeight
  if (bottom < 30) {
    tenantPage.value++
    fetchTenantOptions(false)
  }
}

function openTenantDropdown() {
  if (tenantOptions.value.length === 0) {
    tenantKeyword.value = ''
    tenantPage.value = 1
    fetchTenantOptions(true)
  }
}

// === User selector (for send modal, depends on tenant) ===
const userOptions = ref<{ value: number; label: string }[]>([])
const userLoading = ref(false)
const userKeyword = ref('')
const userPage = ref(1)
const userHasMore = ref(false)

let userSearchTimer: ReturnType<typeof setTimeout> | null = null

async function fetchUserOptions(tenantId: number, reset = true) {
  userLoading.value = true
  try {
    const params: any = { page: userPage.value, page_size: 20, tenant_id: tenantId }
    if (userKeyword.value) params.keyword = userKeyword.value
    const res = await request.get('/admin/members', { params })
    const d = res.data?.data
    const list: { id: number; username: string; display_name: string; email: string }[] = d?.list || []
    const items = list.map(u => ({ value: u.id, label: u.display_name ? `${u.display_name} (${u.username})` : u.username }))
    if (reset) {
      userOptions.value = items
    } else {
      userOptions.value = [...userOptions.value, ...items]
    }
    const total: number = d?.total || 0
    userHasMore.value = userOptions.value.length < total
  } catch {
    // ignore
  } finally {
    userLoading.value = false
  }
}

function handleUserSearch(val: string) {
  if (!sendForm.tenant_id) return
  if (userSearchTimer) clearTimeout(userSearchTimer)
  userSearchTimer = setTimeout(() => {
    userKeyword.value = val
    userPage.value = 1
    fetchUserOptions(sendForm.tenant_id!, true)
  }, 300)
}

function handleUserScrollReachEdge(e: Event) {
  if (!sendForm.tenant_id || !userHasMore.value || userLoading.value) return
  const el = e.target as HTMLElement
  const bottom = el.scrollHeight - el.scrollTop - el.clientHeight
  if (bottom < 30) {
    userPage.value++
    fetchUserOptions(sendForm.tenant_id, false)
  }
}

function handleSendTenantChange(val: number | undefined) {
  sendForm.user_id = undefined
  userOptions.value = []
  userKeyword.value = ''
  userPage.value = 1
  if (val) {
    fetchUserOptions(val, true)
  }
}

function openUserDropdown() {
  if (sendForm.tenant_id && userOptions.value.length === 0) {
    userKeyword.value = ''
    userPage.value = 1
    fetchUserOptions(sendForm.tenant_id, true)
  }
}

// Send message modal
const showSendModal = ref(false)
const sendLoading = ref(false)
const sendForm = reactive({
  tenant_id: undefined as number | undefined,
  user_id: undefined as number | undefined,
  title: '',
  content: '',
  channel: 'in_app',
})

const channelOptions = [
  { label: tr('operation.common.channel.in_app'), value: 'in_app' },
  { label: tr('operation.common.channel.email'), value: 'email' },
  { label: tr('operation.common.channel.sms'), value: 'sms' },
]

function openSendModal() {
  Object.assign(sendForm, { tenant_id: undefined, user_id: undefined, title: '', content: '', channel: 'in_app' })
  tenantKeyword.value = ''
  tenantPage.value = 1
  tenantOptions.value = []
  userOptions.value = []
  userKeyword.value = ''
  userPage.value = 1
  showSendModal.value = true
}

async function handleSendSubmit(done: () => void) {
  if (!sendForm.tenant_id) {
    Message.warning(tr('operation.messages.tenantRequired'))
    return
  }
  if (!sendForm.title.trim()) {
    Message.warning(tr('operation.common.titleRequired'))
    return
  }
  if (!sendForm.content.trim()) {
    Message.warning(tr('operation.common.contentRequired'))
    return
  }
  sendLoading.value = true
  try {
    const payload: any = {
      tenant_id: sendForm.tenant_id,
      title: sendForm.title,
      content: sendForm.content,
      channel: sendForm.channel,
    }
    if (sendForm.user_id) payload.user_id = sendForm.user_id
    await request.post('/admin/notification/messages/send', payload)
    Message.success(tr('operation.messages.sentMsg'))
    done()
    fetchList()
  } catch {
    return false
  } finally {
    sendLoading.value = false
  }
}

// Broadcast modal
const showBroadcastModal = ref(false)
const broadcastLoading = ref(false)
const broadcastForm = reactive({
  tenant_id: undefined as number | undefined,
  title: '',
  content: '',
  target_roles: [] as string[],
})

const targetRoleOptions = [
  { label: tr('operation.messages.roleOwner'), value: 'owner' },
  { label: tr('operation.messages.roleAdmin'), value: 'admin' },
  { label: tr('operation.messages.roleMember'), value: 'member' },
]

function openBroadcastModal() {
  Object.assign(broadcastForm, { tenant_id: undefined, title: '', content: '', target_roles: [] })
  tenantKeyword.value = ''
  tenantPage.value = 1
  tenantOptions.value = []
  showBroadcastModal.value = true
}

async function handleBroadcastSubmit(done: () => void) {
  if (!broadcastForm.tenant_id) {
    Message.warning(tr('operation.messages.tenantRequired'))
    return
  }
  if (!broadcastForm.title.trim()) {
    Message.warning(tr('operation.common.titleRequired'))
    return
  }
  if (!broadcastForm.content.trim()) {
    Message.warning(tr('operation.common.contentRequired'))
    return
  }
  broadcastLoading.value = true
  try {
    await request.post('/admin/notification/messages/broadcast', {
      tenant_id: broadcastForm.tenant_id,
      title: broadcastForm.title,
      content: broadcastForm.content,
      target_roles: broadcastForm.target_roles.length > 0 ? broadcastForm.target_roles.join(',') : '',
    })
    Message.success(tr('operation.messages.broadcastMsg'))
    done()
    fetchList()
  } catch {
    return false
  } finally {
    broadcastLoading.value = false
  }
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminMessages' })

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
    <PageHeader :title="$t('route.messages')" :description="$t('operation.messages.desc')">
      <template #actions>
        <Space>
          <AButton @click="openSendModal">{{ $t('operation.messages.send') }}</AButton>
          <AButton type="primary" @click="openBroadcastModal">{{ $t('operation.messages.broadcast') }}</AButton>
        </Space>
      </template>
    </PageHeader>

    <ACard :bordered="false">
      <template #title>
        <div class="flex items-center justify-between w-full">
          <span>{{ $t('operation.messages.listTitle') }}</span>
          <ASelect v-model="typeFilter" :options="typeOptions" style="width: 120px" allow-clear :placeholder="$t('operation.common.typeFilter')" @change="() => { pagination.current = 1; fetchList() }" />
        </div>
      </template>
      <ResponsiveTable
        :columns="columns"
        :data="messages"
        :loading="loading"
        row-key="id"
        :scroll="{ x: 1100 }"
        card-title-key="title"
        card-subtitle-key="tenant_name"
        card-badge-key="type"
        :card-fields="['user_name', 'channel', 'is_read', 'is_broadcast', 'created_at']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchList" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchList() }" />
      </div>
    </ACard>

    <!-- Send Message Modal -->
    <AModal v-model:visible="showSendModal" :title="$t('operation.messages.send')" :width="520" :mask-closable="false" :on-before-ok="handleSendSubmit" :ok-loading="sendLoading">
      <AForm :model="sendForm" :auto-label-width="true" layout="vertical">
        <AFormItem :label="$t('monitor.col.tenant')" required>
          <ASelect
            v-model="sendForm.tenant_id"
            :options="tenantOptions"
            :loading="tenantLoading"
            :placeholder="$t('operation.messages.tenantSearchPlaceholder')"
            allow-search
            allow-clear
            :filter-option="false"
            :fallback-option="true"
            @change="handleSendTenantChange"
            @search="handleTenantSearch"
            @popup-visible-change="(visible: boolean) => { if (visible) openTenantDropdown() }"
            @scroll-reach-edge="handleTenantScrollReachEdge"
          />
        </AFormItem>
        <AFormItem :label="$t('tenant.tx.colUser')" :extra="$t('operation.messages.userExtra')">
          <ASelect
            v-model="sendForm.user_id"
            :options="userOptions"
            :loading="userLoading"
            :disabled="!sendForm.tenant_id"
            :placeholder="$t('operation.messages.userPlaceholder')"
            allow-search
            allow-clear
            :filter-option="false"
            :fallback-option="true"
            @search="handleUserSearch"
            @popup-visible-change="(visible: boolean) => { if (visible) openUserDropdown() }"
            @scroll-reach-edge="handleUserScrollReachEdge"
          />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colTitle')" required>
          <AInput v-model="sendForm.title" :placeholder="$t('operation.messages.titlePlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colContent')" required>
          <ATextarea v-model="sendForm.content" :auto-size="{ minRows: 3, maxRows: 8 }" :placeholder="$t('operation.messages.contentPlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colChannel')">
          <ASelect v-model="sendForm.channel" :options="channelOptions" />
        </AFormItem>
      </AForm>
    </AModal>

    <!-- Broadcast Modal -->
    <AModal v-model:visible="showBroadcastModal" :title="$t('operation.messages.broadcast')" :width="520" :mask-closable="false" :on-before-ok="handleBroadcastSubmit" :ok-loading="broadcastLoading">
      <AForm :model="broadcastForm" :auto-label-width="true" layout="vertical">
        <AFormItem :label="$t('monitor.col.tenant')" required>
          <ASelect
            v-model="broadcastForm.tenant_id"
            :options="tenantOptions"
            :loading="tenantLoading"
            :placeholder="$t('operation.messages.tenantSearchPlaceholder')"
            allow-search
            allow-clear
            :filter-option="false"
            :fallback-option="true"
            @search="handleTenantSearch"
            @popup-visible-change="(visible: boolean) => { if (visible) openTenantDropdown() }"
            @scroll-reach-edge="handleTenantScrollReachEdge"
          />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colTitle')" required>
          <AInput v-model="broadcastForm.title" :placeholder="$t('operation.messages.broadcastTitlePlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colContent')" required>
          <ATextarea v-model="broadcastForm.content" :auto-size="{ minRows: 3, maxRows: 8 }" :placeholder="$t('operation.messages.broadcastContentPlaceholder')" />
        </AFormItem>
        <AFormItem :label="$t('operation.messages.targetRoles')" :extra="$t('operation.messages.targetRolesExtra')">
          <ASelect v-model="broadcastForm.target_roles" :options="targetRoleOptions" multiple allow-clear :placeholder="$t('operation.messages.rolesPlaceholder')" />
        </AFormItem>
      </AForm>
    </AModal>
  </div>
</template>
