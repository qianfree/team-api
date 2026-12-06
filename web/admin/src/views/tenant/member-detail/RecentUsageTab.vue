<script setup lang="ts">
import { ref, reactive, watch, h } from 'vue'
import { useRouter } from 'vue-router'
import { Tag, Tooltip } from '@arco-design/web-vue'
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

const router = useRouter()
const canViewBilling = hasPermission('billing:view')

const loading = ref(false)
const loaded = ref(false)
const list = ref<any[]>([])
const filterStatus = ref<string>('')

const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showPageSize: true,
  pageSizeOptions: [10, 20, 50],
})

const statusColor: Record<string, string> = {
  success: 'green',
  failed: 'red',
  error: 'red',
  interrupted: 'orangered',
  timeout: 'orangered',
  cancelled: 'gray',
}
const statusLabel: Record<string, string> = {
  success: '成功',
  failed: '失败',
  error: '失败',
  interrupted: '中断',
  timeout: '超时',
  cancelled: '已取消',
}

const requestTypeLabel: Record<string, string> = {
  '1': '同步',
  '2': '流式',
  '3': '异步',
  '4': 'WebSocket',
}

function formatDateYMD(d: Date): string {
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

async function fetchLogs() {
  if (!canViewBilling) return
  loading.value = true
  try {
    const start = new Date()
    start.setDate(start.getDate() - 7)
    const params: Record<string, any> = {
      page: pagination.current,
      page_size: pagination.pageSize,
      user_id: Number(props.memberId),
      start_date: formatDateYMD(start),
    }
    if (filterStatus.value) params.status = filterStatus.value

    const res: any = await request.get('/admin/usage-logs', { params })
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

function goFullUsageLogs() {
  router.push({
    name: 'AdminUsageLogs',
    query: { user_id: String(props.memberId) },
  })
}

const columns: TableColumnData[] = [
  { title: '时间', dataIndex: 'created_at', width: 170 },
  {
    title: '模型',
    dataIndex: 'model',
    width: 180,
    ellipsis: true,
    render({ record }) {
      return h('span', { class: 'font-mono text-xs' }, record.model || '-')
    },
  },
  {
    title: '类型',
    dataIndex: 'request_type',
    width: 85,
    render({ record }) {
      return requestTypeLabel[String(record.request_type)] || '-'
    },
  },
  {
    title: '状态',
    dataIndex: 'status',
    width: 90,
    render({ record }) {
      const tag = h(Tag, { color: statusColor[record.status] || 'gray', size: 'small' }, () => statusLabel[record.status] || record.status)
      if (record.error_message) {
        return h(Tooltip, { content: record.error_message }, () => tag)
      }
      return tag
    },
  },
  {
    title: '输入 / 输出 Token',
    dataIndex: 'total_tokens',
    width: 150,
    render({ record }) {
      const inp = Number(record.input_tokens || 0).toLocaleString()
      const out = Number(record.output_tokens || 0).toLocaleString()
      return h('span', { class: 'font-mono text-xs' }, `${inp} / ${out}`)
    },
  },
  {
    title: '费用',
    dataIndex: 'total_cost',
    width: 110,
    render({ record }) {
      return h('span', { class: 'font-mono text-xs' }, formatBilling(record.total_cost || 0, 5))
    },
  },
  {
    title: '耗时',
    dataIndex: 'latency_ms',
    width: 90,
    render({ record }) {
      return record.latency_ms != null ? `${record.latency_ms} ms` : '-'
    },
  },
  {
    title: 'API Key',
    dataIndex: 'api_key_name',
    width: 130,
    ellipsis: true,
    render({ record }) {
      return record.api_key_name || record.api_key_prefix || '-'
    },
  },
  {
    title: '错误信息',
    dataIndex: 'error_message',
    width: 220,
    ellipsis: true,
    render({ record }) {
      if (!record.error_message) return '-'
      return h(Tooltip, { content: record.error_message }, () =>
        h('span', { class: 'text-red-500 text-xs' }, record.error_message),
      )
    },
  },
]

watch(() => props.active, (val) => {
  if (val && !loaded.value && canViewBilling) {
    fetchLogs()
  }
}, { immediate: true })

function handleStatusChange() {
  pagination.current = 1
  fetchLogs()
}
</script>

<template>
  <ACard :bordered="false">
    <AAlert v-if="!canViewBilling" type="info">
      当前账号缺少 <code>billing:view</code> 权限，无法查看调用日志。
    </AAlert>

    <template v-else>
      <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
        <ASpace>
          <ARadioGroup v-model="filterStatus" type="button" size="small" @change="handleStatusChange">
            <ARadio value="">近 7 天全部</ARadio>
            <ARadio value="error">仅失败</ARadio>
            <ARadio value="timeout">仅超时</ARadio>
          </ARadioGroup>
          <AButton size="small" @click="fetchLogs">刷新</AButton>
        </ASpace>
        <AButton type="outline" size="small" @click="goFullUsageLogs">
          在用量日志中查看全部
        </AButton>
      </div>

      <ResponsiveTable
        :columns="columns"
        :data="list"
        :loading="loading"
        :scroll="{ x: 1250 }"
        :stripe="true"
        row-key="id"
        card-title-key="model"
        card-subtitle-key="created_at"
        card-badge-key="status"
        :card-fields="['total_cost', 'latency_ms', 'api_key_name', 'error_message']"
      />

      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination
          v-model:current="pagination.current"
          v-model:page-size="pagination.pageSize"
          :total="pagination.total"
          :page-size-options="pagination.pageSizeOptions"
          show-page-size
          @change="fetchLogs"
          @page-size-change="(size: number) => { pagination.pageSize = size; pagination.current = 1; fetchLogs() }"
        />
      </div>
    </template>
  </ACard>
</template>

<style scoped>
@import '../detail/common.css';
</style>
