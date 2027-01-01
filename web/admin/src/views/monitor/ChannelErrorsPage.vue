<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h, computed } from 'vue'
import { Message, Modal, Tag, Button, Select, Input } from '@arco-design/web-vue'
import { IconDelete, IconSearch } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { formatDateTime } from '@/utils/format'
import { hasPermission } from '@/utils/permission'

const loading = ref(false)
const data = ref<any[]>([])
const total = ref(0)
const pagination = reactive({ current: 1, pageSize: 20 })

// Filters
const filterChannelId = ref<number | undefined>(undefined)
const filterCategory = ref('')
const filterStatusCode = ref<number | undefined>(undefined)
const filterDateRange = ref<string[] | undefined>(undefined)
const filterKeyword = ref('')

// Stats
const stats = ref<any>(null)
const statsLoading = ref(false)

// Category options
const categoryOptions = ref<any[]>([])
const hoursRange = ref(24)

// Error category display
const categoryColorMap: Record<string, string> = {
  rate_limit: 'orange',
  auth_error: 'red',
  timeout: 'purple',
  upstream_error: 'arcoblue',
  server_error: 'red',
  network_error: 'magenta',
  unknown: 'gray',
}
const categoryLabelMap: Record<string, string> = {
  rate_limit: tr('monitor.chErrors.cat.rate_limit'),
  auth_error: tr('monitor.chErrors.cat.auth_error'),
  timeout: tr('monitor.chErrors.cat.timeout'),
  upstream_error: tr('monitor.chErrors.cat.upstream_error'),
  server_error: tr('monitor.chErrors.cat.server_error'),
  network_error: tr('monitor.chErrors.cat.network_error'),
  unknown: tr('monitor.chErrors.cat.unknown'),
}

const columns: TableColumnData[] = [
  {
    title: tr('monitor.col.time'),
    dataIndex: 'created_at',
    width: 160,
    render({ record }: { record: any }) {
      return formatDateTime(record.created_at)
    },
  },
  {
    title: tr('monitor.col.channel'),
    dataIndex: 'channel_name',
    width: 120,
    ellipsis: true,
  },
  {
    title: tr('monitor.col.provider'),
    dataIndex: 'provider',
    width: 90,
  },
  {
    title: tr('monitor.col.model'),
    dataIndex: 'model_name',
    width: 140,
    ellipsis: true,
  },
  {
    title: tr('monitor.chErrors.colCategory'),
    dataIndex: 'error_category',
    width: 100,
    render({ record }: { record: any }) {
      const tag = h(Tag, { color: categoryColorMap[record.error_category] || 'gray', size: 'small' }, () => categoryLabelMap[record.error_category] || record.error_category)
      // 疑似能力缺失（4xx + 规格/参数关键词，查询时派生）：提示去渠道「规格限制」补配声明
      if (record.suspected_capability_mismatch) {
        return h('span', { style: 'display: inline-flex; gap: 4px; align-items: center' }, [
          tag,
          h(Tag, {
            color: 'orange',
            size: 'small',
            title: tr('monitor.chErrors.capMismatchTip'),
          }, () => tr('monitor.chErrors.capMismatch')),
        ])
      }
      return tag
    },
  },
  {
    title: tr('monitor.chErrors.colStatusCode'),
    dataIndex: 'status_code',
    width: 80,
    render({ record }: { record: any }) {
      const color = record.status_code >= 500 ? 'red' : record.status_code >= 400 ? 'orange' : 'blue'
      return h(Tag, { color, size: 'small' }, () => String(record.status_code))
    },
  },
  {
    title: tr('monitor.chErrors.colLatency'),
    dataIndex: 'latency_ms',
    width: 80,
    render({ record }: { record: any }) {
      if (!record.latency_ms) return '-'
      return `${Math.round(record.latency_ms)}ms`
    },
  },
  {
    title: tr('monitor.chErrors.colMessage'),
    dataIndex: 'error_message',
    ellipsis: true,
    tooltip: true,
  },
  {
    title: tr('monitor.chErrors.colRetry'),
    dataIndex: 'attempt',
    width: 80,
    render({ record }: { record: any }) {
      const text = record.is_final ? tr('monitor.chErrors.attemptFinal', { n: record.attempt + 1 }) : tr('monitor.chErrors.attempt', { n: record.attempt + 1 })
      const color = record.is_final ? 'red' : 'orange'
      return h(Tag, { color, size: 'small' }, () => text)
    },
  },
  {
    title: tr('monitor.chErrors.colRequestId'),
    dataIndex: 'request_id',
    width: 140,
    ellipsis: true,
    tooltip: true,
  },
]

async function fetchCategories() {
  try {
    const res = await request.get('/admin/monitor/channel-errors/categories')
    categoryOptions.value = res.data?.data || []
  } catch {
    categoryOptions.value = []
  }
}

async function fetchStats() {
  statsLoading.value = true
  try {
    const res = await request.get('/admin/monitor/channel-errors/stats', {
      params: { hours: hoursRange.value },
    })
    stats.value = res.data?.data || null
  } catch {
    stats.value = null
  } finally {
    statsLoading.value = false
  }
}

async function fetchData() {
  loading.value = true
  try {
    const params: any = {
      page: pagination.current,
      page_size: pagination.pageSize,
    }
    if (filterChannelId.value) params.channel_id = filterChannelId.value
    if (filterCategory.value) params.error_category = filterCategory.value
    if (filterStatusCode.value) params.status_code = filterStatusCode.value
    if (filterKeyword.value) params.keyword = filterKeyword.value
    if (filterDateRange.value && filterDateRange.value.length === 2) {
      params.start_date = filterDateRange.value[0]
      params.end_date = filterDateRange.value[1]
    }

    const res = await request.get('/admin/monitor/channel-errors', { params })
    data.value = res.data?.data?.list || []
    total.value = res.data?.data?.total || 0
  } catch {
    data.value = []
    total.value = 0
  } finally {
    loading.value = false
  }
}

function handleSearch() {
  pagination.current = 1
  fetchData()
  fetchStats()
}

function handleReset() {
  filterChannelId.value = undefined
  filterCategory.value = ''
  filterStatusCode.value = undefined
  filterDateRange.value = undefined
  filterKeyword.value = ''
  pagination.current = 1
  fetchData()
  fetchStats()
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

// 清空全部渠道错误事件（硬删除）：错误风暴时事件表堆积很快，需二次确认。
function clearErrors() {
  Modal.confirm({
    title: tr('monitor.chErrors.clearTitle'),
    content: tr('monitor.chErrors.clearContent'),
    okText: tr('monitor.action.clear'),
    okButtonProps: { status: 'danger' },
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.delete('/admin/monitor/channel-errors/clear')
        Message.success(tr('monitor.chErrors.cleared'))
        pagination.current = 1
        fetchData()
        fetchStats()
      } catch {
        // error auto-shown by Axios interceptor
      }
    },
  })
}

const statsCards = computed(() => {
  if (!stats.value) return []
  const rateLimitCount = stats.value.by_category?.find((c: any) => c.error_category === 'rate_limit')?.count || 0
  const serverErrorCount = stats.value.by_category?.find((c: any) => c.error_category === 'server_error')?.count || 0
  const topChannel = stats.value.top_channels?.[0]?.channel_name || '-'
  return [
    { label: tr('monitor.chErrors.statTotal', { hours: hoursRange.value }), value: stats.value.total || 0, color: '#f53f3f' },
    { label: tr('monitor.chErrors.cat.rate_limit'), value: rateLimitCount, color: '#ff7d00' },
    { label: tr('monitor.chErrors.cat.server_error'), value: serverErrorCount, color: '#f53f3f' },
    { label: tr('monitor.chErrors.statTopChannel'), value: topChannel, color: '#722ed1' },
  ]
})

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminChannelErrors' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchData()
  fetchStats()
})

onMounted(() => {
  fetchCategories()
  fetchData()
  fetchStats()
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.channelErrors')" :description="$t('monitor.chErrors.desc')">
      <template #actions>
        <a-button v-if="hasPermission('monitor:edit')" status="danger" @click="clearErrors">
          <template #icon><IconDelete /></template>
          {{ $t('monitor.chErrors.clearBtn') }}
        </a-button>
      </template>
    </PageHeader>

    <!-- Stats Cards -->
    <div class="stats-row">
      <div v-for="(card, idx) in statsCards" :key="idx" class="stat-card">
        <div class="stat-value" :style="{ color: card.color }">{{ card.value }}</div>
        <div class="stat-label">{{ card.label }}</div>
      </div>
      <div class="stat-card">
        <div class="stat-label">{{ $t('monitor.chErrors.timeRange') }}</div>
        <Select v-model="hoursRange" size="small" style="width: 100px" @change="fetchStats">
          <Select.Option :value="1">{{ $t('monitor.chErrors.h1') }}</Select.Option>
          <Select.Option :value="6">{{ $t('monitor.chErrors.h6') }}</Select.Option>
          <Select.Option :value="24">{{ $t('monitor.chErrors.h24') }}</Select.Option>
          <Select.Option :value="168">{{ $t('monitor.chErrors.h7d') }}</Select.Option>
        </Select>
      </div>
    </div>

    <!-- Filters -->
    <ACard :bordered="false" class="filter-card">
      <div class="filter-bar">
        <Input
          v-model="filterKeyword"
          :placeholder="$t('monitor.chErrors.searchPlaceholder')"
          style="width: 220px"
          allow-clear
          @press-enter="handleSearch"
        />
        <Select
          v-model="filterCategory"
          :placeholder="$t('monitor.chErrors.filterCategory')"
          allow-clear
          style="width: 140px"
        >
          <Select.Option v-for="opt in categoryOptions" :key="opt.value" :value="opt.value">
            {{ opt.label }}
          </Select.Option>
        </Select>
        <Input
          :model-value="filterStatusCode != null ? String(filterStatusCode) : undefined"
          :placeholder="$t('monitor.chErrors.colStatusCode')"
          style="width: 100px"
          allow-clear
          @input="(val: string) => filterStatusCode = val ? Number(val) : undefined"
        />
        <ResponsiveRangePicker
          v-model="filterDateRange"
          style="width: 240px"
          format="YYYY-MM-DD"
        />
        <div class="filter-actions">
          <Button type="primary" @click="handleSearch"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</Button>
          <Button @click="handleReset">{{ $t('monitor.action.reset') }}</Button>
        </div>
      </div>
    </ACard>

    <!-- Table -->
    <ACard :bordered="false">
      <ResponsiveTable
        :data="data"
        :loading="loading"
        :columns="columns"
        row-key="id"
        :scroll="{ x: 1400 }"
        card-title-key="channel_name"
        card-subtitle-key="model_name"
        card-badge-key="error_category"
        :card-fields="[
          'provider',
          'status_code',
          'latency_ms',
          'attempt',
          'created_at',
          { key: 'error_message', full: true },
        ]"
      />
      <div class="table-footer">
        <TableStats :total="total" />
        <APagination
          v-model:current="pagination.current"
          v-model:page-size="pagination.pageSize"
          :total="total"
          :page-size-options="[10, 20, 50]"
          show-page-size
          @change="handlePageChange"
          @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchData() }"
        />
      </div>
    </ACard>
  </div>
</template>

<style scoped>
.page-container {
  padding: 20px;
}

.stats-row {
  display: flex;
  gap: 16px;
  margin-bottom: 16px;
  flex-wrap: wrap;
}

.stat-card {
  background: var(--color-bg-2);
  border: 1px solid var(--color-border-2);
  border-radius: 8px;
  padding: 16px 24px;
  min-width: 160px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.stat-value {
  font-size: 24px;
  font-weight: 600;
  line-height: 1.2;
}

.stat-label {
  font-size: 13px;
  color: var(--color-text-3);
}

.filter-card {
  margin-bottom: 16px;
}
</style>
