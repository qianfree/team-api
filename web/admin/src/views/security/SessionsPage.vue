<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import {
  Tag, Button, Popconfirm, Message,
} from '@arco-design/web-vue'
import { IconSearch } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { useAuthStore } from '@/stores/auth'

const authStore = useAuthStore()

const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
})

const searchForm = reactive({
  username: '',
  ip_address: '',
})

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 80 },
  {
    title: tr('tenant.tx.colUser'),
    dataIndex: 'username',
    width: 160,
    render({ record }) {
      const name = record.display_name || record.username
      const suffix = record.display_name ? ` (${record.username})` : ''
      return h('span', {}, [
        name,
        suffix ? h('span', { style: 'color: var(--ta-text-tertiary)' }, suffix) : null,
      ])
    },
  },
  { title: tr('security.loginCommon.colIp'), dataIndex: 'ip_address', width: 140 },
  {
    title: tr('security.sessions.colDeviceBrowser'),
    dataIndex: 'device_info',
    ellipsis: true,
    render({ record }) {
      try {
        const info = JSON.parse(record.device_info || '{}')
        return info.user_agent || record.device_info || tr('security.sessions.unknown')
      } catch {
        return record.device_info || tr('security.sessions.unknown')
      }
    },
  },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'is_current',
    width: 100,
    render({ record }) {
      if (record.is_current) {
        return h(Tag, { color: 'green', size: 'small' }, () => tr('security.sessions.statusCurrent'))
      }
      return h(Tag, { size: 'small' }, () => tr('security.sessions.statusActive'))
    },
  },
  { title: tr('security.common.colCreatedAt'), dataIndex: 'created_at', width: 180 },
  { title: tr('security.sessions.colExpiresAt'), dataIndex: 'expires_at', width: 180 },
  {
    title: tr('monitor.col.actions'),
    dataIndex: 'actions',
    width: 100,
    fixed: 'right',
    render({ record }) {
      if (record.is_current) return null
      // 超管会话仅账号本人可撤销（后端 assertCanOperateSessions 同规则兜底），其他人只能查看
      if (record.role === 'super_admin' && record.user_id !== authStore.user?.id) return null
      return h(Popconfirm, {
        content: tr('security.sessions.revokeConfirm'),
        onOk: () => revokeSession(record.id),
      }, () => h(Button, { size: 'small', status: 'danger' }, () => tr('security.sessions.revoke')))
    },
  },
]

async function fetchSessions() {
  loading.value = true
  try {
    const params: Record<string, any> = {
      page: pagination.current,
      page_size: pagination.pageSize,
    }
    if (searchForm.username) params.username = searchForm.username
    if (searchForm.ip_address) params.ip_address = searchForm.ip_address

    const res: any = await request.get('/admin/auth/sessions', { params })
    if (res.data?.code === 0) {
      data.value = res.data.data.list || []
      pagination.total = res.data.data.total || 0
    }
  } catch {
    data.value = []
  } finally {
    loading.value = false
  }
}

async function revokeSession(sessionId: number) {
  try {
    await request.delete(`/admin/auth/sessions/${sessionId}`)
    Message.success(tr('security.sessions.revokedMsg'))
    fetchSessions()
  } catch {
    // error toast shown by interceptor
  }
}

function onSearch() {
  pagination.current = 1
  fetchSessions()
}

function onReset() {
  searchForm.username = ''
  searchForm.ip_address = ''
  pagination.current = 1
  fetchSessions()
}

function onPageChange(page: number) {
  pagination.current = page
  fetchSessions()
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminSessions' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchSessions()
})

onMounted(() => {
  fetchSessions()
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.sessions')" :description="$t('security.sessions.desc')">
      <template #actions>
        <AButton size="small" @click="fetchSessions">{{ $t('security.common.refresh') }}</AButton>
      </template>
    </PageHeader>

    <ACard :bordered="false" style="margin-bottom: 16px">
      <AForm :model="searchForm" layout="inline" @submit="onSearch">
        <AFormItem :label="$t('security.sessions.labelUsername')">
          <AInput v-model="searchForm.username" :placeholder="$t('security.loginCommon.usernamePlaceholder')" allow-clear style="width: 160px" />
        </AFormItem>
        <AFormItem :label="$t('security.loginCommon.colIp')">
          <AInput v-model="searchForm.ip_address" :placeholder="$t('security.loginCommon.ipPlaceholder')" allow-clear style="width: 160px" />
        </AFormItem>
        <AFormItem class="filter-actions-item">
          <ASpace>
            <AButton type="primary" html-type="submit"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</AButton>
            <AButton @click="onReset">{{ $t('monitor.action.reset') }}</AButton>
          </ASpace>
        </AFormItem>
      </AForm>
    </ACard>

    <ACard :bordered="false">
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        :bordered="false"
        :stripe="true"
        row-key="id"
        :row-class="(record: any) => record?.is_current ? 'current-session-row' : ''"
        card-title-key="username"
        card-subtitle-key="ip_address"
        card-badge-key="is_current"
        :card-fields="['device_info', 'created_at', 'expires_at']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination
          v-model:current="pagination.current"
          v-model:page-size="pagination.pageSize"
          :total="pagination.total"
          :page-size-options="[10, 20, 50]"
          show-page-size
          @change="onPageChange"
          @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchSessions() }"
        />
      </div>
    </ACard>
  </div>
</template>

<style scoped>
/* 搜索按钮组：脱离输入流靠右（AForm inline 布局下 form-item 横向排布，末项 margin-left:auto） */
:deep(.filter-actions-item.arco-form-item) {
  margin-left: auto;
  margin-right: 0;
}

:deep(.current-session-row td) {
  background-color: rgba(16, 185, 129, 0.04);
}
</style>
