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
  { label: '正常', value: 'active' },
  { label: '已禁用', value: 'disabled' },
  { label: '已过期', value: 'expired' },
]

const statusColor: Record<string, string> = {
  active: 'green',
  disabled: 'orangered',
  expired: 'gray',
}
const statusLabel: Record<string, string> = {
  active: '正常',
  disabled: '已禁用',
  expired: '已过期',
}

const scopeLabel: Record<string, string> = {
  full: '全部',
  chat_only: '仅对话',
  embeddings_only: '仅嵌入',
  images_only: '仅图像',
  read_only: '只读',
  custom: '自定义',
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
    Message.success(nextStatus === 'disabled' ? '已禁用该 API Key' : '已启用该 API Key')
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
  { title: '名称', dataIndex: 'name', width: 140, ellipsis: true },
  {
    title: 'Key 前缀',
    dataIndex: 'key_prefix',
    width: 140,
    render({ record }) {
      return h('span', { class: 'font-mono text-xs' }, `${record.key_prefix}...`)
    },
  },
  {
    title: '类型',
    dataIndex: 'key_type',
    width: 130,
    render({ record }) {
      const isProject = record.key_type === 'project'
      return h(Space, { size: 4 }, () => [
        h(Tag, { color: isProject ? 'arcoblue' : 'gray', size: 'small' }, () => isProject ? '项目' : '个人'),
        record.project_name ? h('span', { class: 'text-xs text-[var(--color-text-3)]' }, record.project_name) : null,
      ])
    },
  },
  {
    title: '状态',
    dataIndex: 'status',
    width: 90,
    render({ record }) {
      return h(Tag, { color: statusColor[record.status] || 'gray', size: 'small' }, () => statusLabel[record.status] || record.status)
    },
  },
  {
    title: '权限范围',
    dataIndex: 'scope',
    width: 110,
    render({ record }) {
      const label = scopeLabel[record.scope] || record.scope || '-'
      return record.model_count > 0 ? `${label} (${record.model_count}模型)` : label
    },
  },
  {
    title: '已用 / 额度',
    dataIndex: 'used_quota',
    width: 150,
    render({ record }) {
      const used = formatBilling(record.used_quota || 0, 4)
      const total = record.total_quota != null ? formatBilling(record.total_quota, 2) : '不限'
      return h('span', { class: 'font-mono text-xs' }, `${used} / ${total}`)
    },
  },
  {
    title: 'QPS / 并发',
    dataIndex: 'rate_limit_qps',
    width: 110,
    render({ record }) {
      const qps = record.rate_limit_qps ?? '默认'
      const conc = record.rate_limit_concurrency ?? '默认'
      return `${qps} / ${conc}`
    },
  },
  {
    title: '过期时间',
    dataIndex: 'expires_at',
    width: 170,
    render({ record }) {
      return record.expires_at || '永不过期'
    },
  },
  { title: '创建时间', dataIndex: 'created_at', width: 170 },
  {
    title: '操作',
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
              ? `确定立即禁用 API Key「${record.name}」？禁用后网关将立刻拦截该 Key 的请求。`
              : `确定重新启用 API Key「${record.name}」？`,
            onOk: () => toggleKeyStatus(record),
          }, {
            default: () => h(Button, {
              type: 'outline',
              size: 'mini',
              status: isActive ? 'warning' : 'success',
            }, () => isActive ? '禁用' : '启用'),
          }),
        )
      }
      if (hasPermission('billing:view')) {
        actions.push(
          h(Button, {
            type: 'outline',
            size: 'mini',
            onClick: () => goKeyUsage(record),
          }, () => '用量'),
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
          placeholder="状态筛选"
          allow-clear
          style="width: 140px"
          @change="handleFilter"
        />
        <AButton @click="fetchKeys">刷新</AButton>
      </ASpace>
      <span class="text-xs text-[var(--color-text-3)]">仅展示前缀，严禁暴露完整密钥</span>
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
