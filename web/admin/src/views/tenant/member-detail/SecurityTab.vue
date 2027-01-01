<script setup lang="ts">
import { ref, reactive, watch, h } from 'vue'
import { Tag, Button, Popconfirm, Message } from '@arco-design/web-vue'
import { I18nT } from 'vue-i18n'
import type { TableColumnData } from '@arco-design/web-vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import TableStats from '@/components/TableStats.vue'
import request from '@/utils/request'
import { hasPermission } from '@/utils/permission'
import { tr } from '@/i18n'

const props = defineProps<{
  memberId: string
  active: boolean
}>()

const emit = defineEmits<{
  'refresh-detail': []
}>()

const canManage = hasPermission('member:manage')
const canViewAudit = hasPermission('audit:view')

const loaded = ref(false)

// === 活跃会话 ===
const sessionsLoading = ref(false)
const sessions = ref<any[]>([])

function formatDeviceInfo(raw: string): string {
  if (!raw) return '-'
  try {
    const obj = JSON.parse(raw)
    const parts = [obj.os, obj.browser, obj.device].filter(Boolean)
    return parts.length > 0 ? parts.join(' · ') : raw
  } catch {
    return raw
  }
}

async function fetchSessions() {
  sessionsLoading.value = true
  try {
    const res: any = await request.get(`/admin/members/${props.memberId}/sessions`)
    const data = res.data?.data || res.data || {}
    sessions.value = data.list || []
  } catch {
    sessions.value = []
  } finally {
    sessionsLoading.value = false
  }
}

async function revokeSession(sessionId: number) {
  try {
    await request.delete(`/admin/members/${props.memberId}/sessions/${sessionId}`)
    Message.success(tr('tenant.security.sessionRevoked'))
    fetchSessions()
    emit('refresh-detail')
  } catch {
    // interceptor handles toast
  }
}

async function revokeAllSessions() {
  try {
    await request.delete(`/admin/members/${props.memberId}/sessions`)
    Message.success(tr('tenant.security.allRevoked'))
    fetchSessions()
    emit('refresh-detail')
  } catch {
    // interceptor handles toast
  }
}

const sessionColumns: TableColumnData[] = [
  { title: tr('tenant.security.colSessionId'), dataIndex: 'id', width: 90 },
  {
    title: tr('tenant.security.colDevice'),
    dataIndex: 'device_info',
    ellipsis: true,
    render({ record }) {
      return formatDeviceInfo(record.device_info)
    },
  },
  {
    title: tr('tenant.security.colIp'),
    dataIndex: 'ip_address',
    width: 150,
    render({ record }) {
      return h('span', { class: 'font-mono text-xs' }, record.ip_address || '-')
    },
  },
  { title: tr('tenant.security.colLoginTime'), dataIndex: 'created_at', width: 170 },
  { title: tr('tenant.security.colExpiresAt'), dataIndex: 'expires_at', width: 170 },
  {
    title: tr('monitor.col.actions'),
    dataIndex: 'actions',
    width: 100,
    fixed: 'right',
    render({ record }) {
      if (!canManage) return h('span', { style: 'color: var(--color-text-3)' }, '—')
      return h(Popconfirm, {
        content: tr('tenant.security.confirmRevoke'),
        onOk: () => revokeSession(record.id),
      }, {
        default: () => h(Button, { type: 'outline', size: 'mini', status: 'danger' }, () => tr('tenant.security.kickOffline')),
      })
    },
  },
]

// === 登录历史 ===
const historyLoading = ref(false)
const historyList = ref<any[]>([])
const historyPagination = reactive({
  current: 1,
  pageSize: 15,
  total: 0,
})

const methodLabel: Record<string, string> = {
  password: tr('tenant.enum.loginPassword'),
  totp: tr('tenant.enum.loginTotp'),
  sso: tr('tenant.enum.loginSso'),
  backup_code: tr('tenant.enum.loginBackupCode'),
}

async function fetchLoginHistory() {
  if (!canViewAudit) return
  historyLoading.value = true
  try {
    const res: any = await request.get('/admin/security/tenant-login-history', {
      params: {
        page: historyPagination.current,
        page_size: historyPagination.pageSize,
        user_id: Number(props.memberId),
      },
    })
    const data = res.data?.data || res.data || {}
    historyList.value = data.list || []
    historyPagination.total = data.total || 0
  } catch {
    historyList.value = []
    historyPagination.total = 0
  } finally {
    historyLoading.value = false
  }
}

const historyColumns: TableColumnData[] = [
  { title: tr('tenant.security.colLoginTime'), dataIndex: 'created_at', width: 170 },
  {
    title: tr('tenant.security.colResult'),
    dataIndex: 'success',
    width: 85,
    render({ record }) {
      return h(Tag, { color: record.success ? 'green' : 'red', size: 'small' }, () => record.success ? tr('tenant.enum.usageSuccess') : tr('tenant.enum.usageFailed'))
    },
  },
  {
    title: tr('tenant.security.colMethod'),
    dataIndex: 'login_method',
    width: 90,
    render({ record }) {
      return methodLabel[record.login_method] || record.login_method || '-'
    },
  },
  {
    title: tr('tenant.security.colIpAddress'),
    dataIndex: 'ip_address',
    width: 140,
    render({ record }) {
      return h('span', { class: 'font-mono text-xs' }, record.ip_address || '-')
    },
  },
  { title: tr('tenant.security.colLocation'), dataIndex: 'location', width: 130, ellipsis: true, render({ record }) { return record.location || '-' } },
  {
    title: tr('tenant.security.colNewDevice'),
    dataIndex: 'is_new_device',
    width: 80,
    render({ record }) {
      return record.is_new_device ? h(Tag, { color: 'orange', size: 'small' }, () => tr('tenant.security.newDeviceTag')) : '-'
    },
  },
  {
    title: tr('tenant.security.colFailReason'),
    dataIndex: 'fail_reason',
    width: 180,
    ellipsis: true,
    render({ record }) {
      return record.fail_reason ? h('span', { class: 'text-red-500 text-xs' }, record.fail_reason) : '-'
    },
  },
  { title: 'User-Agent', dataIndex: 'user_agent', ellipsis: true },
]

watch(() => props.active, (val) => {
  if (val && !loaded.value) {
    loaded.value = true
    fetchSessions()
    fetchLoginHistory()
  }
}, { immediate: true })
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- 活跃会话 -->
    <ACard :bordered="false" :title="$t('tenant.security.sessionsTitle')">
      <template #extra>
        <ASpace>
          <AButton size="small" @click="fetchSessions">{{ $t('tenant.common.refresh') }}</AButton>
          <Popconfirm
            v-if="canManage && sessions.length > 0"
            :content="$t('tenant.security.confirmRevokeAll')"
            @ok="revokeAllSessions"
          >
            <AButton size="small" status="danger">{{ $t('tenant.security.revokeAll') }}</AButton>
          </Popconfirm>
        </ASpace>
      </template>

      <ResponsiveTable
        :columns="sessionColumns"
        :data="sessions"
        :loading="sessionsLoading"
        :scroll="{ x: 800 }"
        :stripe="true"
        row-key="id"
        card-title-key="ip_address"
        card-subtitle-key="created_at"
        :card-fields="['device_info', 'expires_at']"
      />
    </ACard>

    <!-- 登录历史 -->
    <ACard :bordered="false" :title="$t('tenant.security.historyTitle')">
      <template #extra>
        <AButton v-if="canViewAudit" size="small" @click="fetchLoginHistory">{{ $t('tenant.common.refresh') }}</AButton>
      </template>

      <AAlert v-if="!canViewAudit" type="info">
        <I18nT keypath="tenant.security.noAuditPerm" tag="span" scope="global">
          <template #perm><code>audit:view</code></template>
        </I18nT>
      </AAlert>

      <template v-else>
        <ResponsiveTable
          :columns="historyColumns"
          :data="historyList"
          :loading="historyLoading"
          :scroll="{ x: 1050 }"
          :stripe="true"
          row-key="id"
          card-title-key="ip_address"
          card-subtitle-key="created_at"
          :card-fields="['login_method', 'location', 'fail_reason']"
        />

        <div class="table-footer">
          <TableStats :total="historyPagination.total" />
          <APagination
            v-model:current="historyPagination.current"
            v-model:page-size="historyPagination.pageSize"
            :total="historyPagination.total"
            @change="fetchLoginHistory"
          />
        </div>
      </template>
    </ACard>
  </div>
</template>

<style scoped>
@import '../detail/common.css';
</style>
