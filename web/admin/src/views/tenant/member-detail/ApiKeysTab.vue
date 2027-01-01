<script setup lang="ts">
import { ref, reactive, watch, h } from 'vue'
import { useRouter } from 'vue-router'
import { Tag, Button, Space, Popconfirm, Message } from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import TableStats from '@/components/TableStats.vue'
import request from '@/utils/request'
import { formatBilling } from '@/composables/useCurrency'
import { hasPermission } from '@/utils/permission'
import { tr } from '@/i18n'

const props = defineProps<{
  memberId: string
  active: boolean
}>()

const emit = defineEmits<{
  'refresh-detail': []
}>()

const router = useRouter()
const loading = ref(false)
const loaded = ref(false)
const list = ref<any[]>([])
const filterStatus = ref<string | undefined>(undefined)

const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showPageSize: true,
  pageSizeOptions: [10, 20, 50],
})

const statusOptions = [
  { label: tr('tenant.enum.keyStatusActive'), value: 'active' },
  { label: tr('tenant.enum.keyStatusDisabled'), value: 'disabled' },
  { label: tr('tenant.enum.keyStatusExpired'), value: 'expired' },
]

const statusColor: Record<string, string> = {
  active: 'green',
  disabled: 'orangered',
  expired: 'gray',
}
const statusLabel: Record<string, string> = {
  active: tr('tenant.enum.keyStatusActive'),
  disabled: tr('tenant.enum.keyStatusDisabled'),
  expired: tr('tenant.enum.keyStatusExpired'),
}

const scopeLabel: Record<string, string> = {
  full: tr('tenant.enum.scopeFull'),
  chat_only: tr('tenant.enum.scopeChatOnly'),
  embeddings_only: tr('tenant.enum.scopeEmbeddingsOnly'),
  images_only: tr('tenant.enum.scopeImagesOnly'),
  read_only: tr('tenant.enum.scopeReadOnly'),
  custom: tr('tenant.enum.scopeCustom'),
}

async function fetchKeys() {
  loading.value = true
  try {
    const params: Record<string, any> = {
      page: pagination.current,
      page_size: pagination.pageSize,
    }
    if (filterStatus.value) params.status = filterStatus.value

    const res: any = await request.get(`/admin/members/${props.memberId}/api-keys`, { params })
    const data = res.data?.data || res.data || {}
    list.value = data.list || []
    pagination.total = data.total || 0
    loaded.value = true
  } catch {
    list.value = []
    pagination.total = 0
  } finally {
    loading.value = false
  }
}

async function toggleKeyStatus(record: any) {
  const nextStatus = record.status === 'active' ? 'disabled' : 'active'
  try {
    await request.put(`/admin/members/${props.memberId}/api-keys/${record.id}/status`, {
      status: nextStatus,
    })
    Message.success(nextStatus === 'disabled' ? tr('tenant.apiKeys.disabledMsg') : tr('tenant.apiKeys.enabledMsg'))
    fetchKeys()
    emit('refresh-detail')
  } catch {
    // interceptor handles toast
  }
}

function goKeyUsage(record: any) {
  router.push({
    name: 'AdminUsageLogs',
    query: {
      user_id: String(props.memberId),
      api_key_id: String(record.id),
    },
  })
}

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: tr('tenant.apiKeys.colName'), dataIndex: 'name', width: 140, ellipsis: true },
  {
    title: tr('tenant.apiKeys.colKeyPrefix'),
    dataIndex: 'key_prefix',
    width: 140,
    render({ record }) {
      return h('span', { class: 'font-mono text-xs' }, `${record.key_prefix}...`)
    },
  },
  {
    title: tr('tenant.apiKeys.colType'),
    dataIndex: 'key_type',
    width: 130,
    render({ record }) {
      const isProject = record.key_type === 'project'
      return h(Space, { size: 4 }, () => [
        h(Tag, { color: isProject ? 'arcoblue' : 'gray', size: 'small' }, () => isProject ? tr('tenant.enum.keyTypeProject') : tr('tenant.enum.keyTypePersonal')),
        record.project_name ? h('span', { class: 'text-xs text-[var(--color-text-3)]' }, record.project_name) : null,
      ])
    },
  },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'status',
    width: 90,
    render({ record }) {
      return h(Tag, { color: statusColor[record.status] || 'gray', size: 'small' }, () => statusLabel[record.status] || record.status)
    },
  },
  {
    title: tr('tenant.apiKeys.colScope'),
    dataIndex: 'scope',
    width: 110,
    render({ record }) {
      const label = scopeLabel[record.scope] || record.scope || '-'
      return record.model_count > 0 ? `${label}${tr('tenant.apiKeys.scopeModelsSuffix', { count: record.model_count })}` : label
    },
  },
  {
    title: tr('tenant.apiKeys.colQuota'),
    dataIndex: 'used_quota',
    width: 150,
    render({ record }) {
      const used = formatBilling(record.used_quota || 0, 4)
      const total = record.total_quota != null ? formatBilling(record.total_quota, 2) : tr('tenant.common.unlimited')
      return h('span', { class: 'font-mono text-xs' }, `${used} / ${total}`)
    },
  },
  {
    title: tr('tenant.apiKeys.colRateLimit'),
    dataIndex: 'rate_limit_qps',
    width: 110,
    render({ record }) {
      const qps = record.rate_limit_qps ?? tr('tenant.apiKeys.rateDefault')
      const conc = record.rate_limit_concurrency ?? tr('tenant.apiKeys.rateDefault')
      return `${qps} / ${conc}`
    },
  },
  {
    title: tr('tenant.apiKeys.colExpiresAt'),
    dataIndex: 'expires_at',
    width: 170,
    render({ record }) {
      return record.expires_at || tr('tenant.apiKeys.neverExpires')
    },
  },
  { title: tr('tenant.common.createdAt'), dataIndex: 'created_at', width: 170 },
  {
    title: tr('monitor.col.actions'),
    dataIndex: 'actions',
    width: 160,
    fixed: 'right',
    render({ record }) {
      const actions: any[] = []
      if (hasPermission('member:manage') && record.status !== 'expired') {
        const isActive = record.status === 'active'
        actions.push(
          h(Popconfirm, {
            content: isActive
              ? tr('tenant.apiKeys.confirmDisable', { name: record.name })
              : tr('tenant.apiKeys.confirmEnable', { name: record.name }),
            onOk: () => toggleKeyStatus(record),
          }, {
            default: () => h(Button, {
              type: 'outline',
              size: 'mini',
              status: isActive ? 'warning' : 'success',
            }, () => isActive ? tr('tenant.enum.memberActionDisable') : tr('tenant.enum.memberActionEnable')),
          }),
        )
      }
      if (hasPermission('billing:view')) {
        actions.push(
          h(Button, {
            type: 'outline',
            size: 'mini',
            onClick: () => goKeyUsage(record),
          }, () => tr('tenant.apiKeys.actionUsage')),
        )
      }
      if (actions.length === 0) {
        return h('span', { style: 'color: var(--color-text-3)' }, '—')
      }
      return h(Space, { size: 4 }, () => actions)
    },
  },
]

watch(() => props.active, (val) => {
  if (val && !loaded.value) {
    fetchKeys()
  }
}, { immediate: true })

function handleFilter() {
  pagination.current = 1
  fetchKeys()
}
</script>

<template>
  <ACard :bordered="false">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
      <ASpace>
        <ASelect
          v-model="filterStatus"
          :options="statusOptions"
          :placeholder="$t('tenant.apiKeys.statusFilterPlaceholder')"
          allow-clear
          style="width: 140px"
          @change="handleFilter"
        />
        <AButton @click="fetchKeys">{{ $t('tenant.common.refresh') }}</AButton>
      </ASpace>
      <span class="text-xs text-[var(--color-text-3)]">{{ $t('tenant.apiKeys.prefixHint') }}</span>
    </div>

    <ResponsiveTable
      :columns="columns"
      :data="list"
      :loading="loading"
      :scroll="{ x: 1400 }"
      :stripe="true"
      row-key="id"
      card-title-key="name"
      card-subtitle-key="key_prefix"
      card-badge-key="status"
      :card-fields="['key_type', 'scope', 'expires_at', 'created_at']"
    />

    <div class="table-footer">
      <TableStats :total="pagination.total" />
      <APagination
        v-model:current="pagination.current"
        v-model:page-size="pagination.pageSize"
        :total="pagination.total"
        :page-size-options="pagination.pageSizeOptions"
        show-page-size
        @change="fetchKeys"
        @page-size-change="(size: number) => { pagination.pageSize = size; pagination.current = 1; fetchKeys() }"
      />
    </div>
  </ACard>
</template>

<style scoped>
@import '../detail/common.css';
</style>
