<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import { Message, Tag, Button, Space } from '@arco-design/web-vue'
import { IconRefresh } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { formatDateTime } from '@/utils/format'

const loading = ref(false)
const jobs = ref<any[]>([])

// Execution history for expanded row
const expandedKeys = ref<string[]>([])
const execLoading = ref<Record<string, boolean>>({})
const execData = ref<Record<string, any[]>>({})
const execPagination = reactive<Record<string, { current: number; total: number }>>({})

function formatDuration(ms: number): string {
  if (ms < 1000) return `${ms}ms`
  return `${(ms / 1000).toFixed(1)}s`
}

const columns: TableColumnData[] = [
  {
    title: tr('monitor.cron.colName'),
    dataIndex: 'name',
    width: 200,
    render({ record }: { record: any }) {
      return h('span', record.display_name || record.name)
    },
  },
  {
    title: tr('monitor.cron.colSchedule'),
    dataIndex: 'schedule',
    width: 140,
    render({ record }: { record: any }) {
      return h('span', { style: 'font-family: monospace; font-size: 13px' }, record.schedule)
    },
  },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'is_running',
    width: 100,
    render({ record }: { record: any }) {
      if (record.is_running) {
        return h(Tag, { color: 'blue', size: 'small' }, () => tr('monitor.cron.running'))
      }
      return h(Tag, { color: 'gray', size: 'small' }, () => tr('monitor.cron.idle'))
    },
  },
  {
    title: tr('monitor.cron.colLastStatus'),
    dataIndex: 'last_status',
    width: 100,
    render({ record }: { record: any }) {
      if (!record.last_status) return h('span', { style: 'color: var(--color-text-4)' }, '-')
      const color = record.last_status === 'succeeded' ? 'green' : 'red'
      const label = record.last_status === 'succeeded' ? tr('monitor.rt.succeeded') : tr('monitor.rt.failed')
      return h(Tag, { color, size: 'small' }, () => label)
    },
  },
  {
    title: tr('monitor.cron.colLastDuration'),
    dataIndex: 'last_duration_ms',
    width: 100,
    render({ record }: { record: any }) {
      if (!record.last_duration_ms) return '-'
      return formatDuration(record.last_duration_ms)
    },
  },
  {
    title: tr('monitor.cron.colLastStarted'),
    dataIndex: 'last_started_at',
    width: 180,
    render({ record }: { record: any }) {
      if (!record.last_started_at) return '-'
      return formatDateTime(record.last_at || record.last_started_at)
    },
  },
  {
    title: tr('monitor.cron.colStats'),
    dataIndex: 'stats',
    width: 160,
    render({ record }: { record: any }) {
      if (!record.total_executions) return '-'
      const failColor = record.total_failures > 0 ? '#f53f3f' : 'var(--color-text-2)'
      return h('span', [
        tr('monitor.cron.execCount', { count: record.total_executions }),
        h('span', { style: `color: ${failColor}; margin-left: 8px` }, tr('monitor.cron.failCount', { count: record.total_failures })),
      ])
    },
  },
  {
    title: tr('monitor.col.actions'),
    width: 100,
    fixed: 'right',
    render({ record }: { record: any }) {
      return h(
        Button,
        {
          size: 'small',
          type: 'text',
          onClick: () => triggerJob(record.name),
        },
        () => tr('monitor.cron.trigger'),
      )
    },
  },
]

const execColumns: TableColumnData[] = [
  {
    title: tr('monitor.col.status'),
    dataIndex: 'status',
    width: 80,
    render({ record }: { record: any }) {
      const color = record.status === 'succeeded' ? 'green' : 'red'
      const label = record.status === 'succeeded' ? tr('monitor.rt.succeeded') : tr('monitor.rt.failed')
      return h(Tag, { color, size: 'small' }, () => label)
    },
  },
  {
    title: tr('monitor.cron.colDuration'),
    dataIndex: 'duration_ms',
    width: 100,
    render({ record }: { record: any }) {
      return formatDuration(record.duration_ms)
    },
  },
  {
    title: tr('monitor.cron.colTriggerBy'),
    dataIndex: 'triggered_by',
    width: 100,
    render({ record }: { record: any }) {
      const label = record.triggered_by === 'manual' ? tr('monitor.cron.manual') : tr('monitor.cron.auto')
      const color = record.triggered_by === 'manual' ? 'arcoblue' : 'gray'
      return h(Tag, { color, size: 'small' }, () => label)
    },
  },
  {
    title: tr('monitor.cron.colError'),
    dataIndex: 'error_message',
    ellipsis: true,
  },
  {
    title: tr('monitor.cron.colExecAt'),
    dataIndex: 'started_at',
    width: 180,
    render({ record }: { record: any }) {
      return formatDateTime(record.started_at)
    },
  },
]

async function fetchJobs() {
  loading.value = true
  try {
    const res = await request.get('/admin/cron-jobs')
    jobs.value = res.data?.data?.list || []
  } catch {
    // error auto-shown
  } finally {
    loading.value = false
  }
}

async function fetchExecutions(jobName: string) {
  if (!execPagination[jobName]) {
    execPagination[jobName] = { current: 1, total: 0 }
  }
  execLoading.value[jobName] = true
  try {
    const res = await request.get(`/admin/cron-jobs/${jobName}/executions`, {
      params: {
        page: execPagination[jobName].current,
        page_size: 10,
      },
    })
    execData.value[jobName] = res.data?.data?.list || []
    execPagination[jobName].total = res.data?.data?.total || 0
  } catch {
    // error auto-shown
  } finally {
    execLoading.value[jobName] = false
  }
}

async function triggerJob(name: string) {
  try {
    await request.post(`/admin/cron-jobs/${name}/trigger`)
    Message.success(tr('monitor.cron.triggeredMsg'))
    // Refresh after a short delay to pick up the running status
    setTimeout(() => fetchJobs(), 1000)
  } catch {
    // error auto-shown
  }
}

function handleExpand(keys: string[]) {
  const added = keys.find(k => !expandedKeys.value.includes(k))
  const removed = expandedKeys.value.find(k => !keys.includes(k))
  expandedKeys.value = keys
  if (added) {
    execPagination[added] = { current: 1, total: 0 }
    fetchExecutions(added)
  }
  if (removed) {
    delete execData.value[removed]
    delete execPagination[removed]
  }
}

function handleExecPageChange(jobName: string, page: number) {
  execPagination[jobName].current = page
  fetchExecutions(jobName)
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminCronJobs' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchJobs()
})

onMounted(() => {
  fetchJobs()
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.cronJobs')" :description="$t('monitor.cron.desc')">
      <template #actions>
        <a-button @click="fetchJobs"><template #icon><IconRefresh /></template>{{ $t('monitor.cron.refresh') }}</a-button>
      </template>
    </PageHeader>

    <a-card :bordered="false">
      <ResponsiveTable
        :data="jobs"
        :columns="columns"
        :loading="loading"
        :bordered="false"
        :stripe="true"
        row-key="name"
        :expanded-keys="expandedKeys"
        card-title-key="name"
        card-subtitle-key="schedule"
        card-badge-key="is_running"
        :card-fields="['last_status', 'last_duration_ms', 'last_started_at', { key: 'stats', full: true }]"
        @expanded-change="handleExpand"
      >
        <template #expand-row="{ record }">
          <div style="padding: 8px 16px 16px 48px">
            <a-table
              :data="execData[record.name] || []"
              :columns="execColumns"
              :loading="execLoading[record.name] || false"
              :pagination="false"
              :bordered="true"
              size="small"
              row-key="id"
            />
            <div v-if="execPagination[record.name]" style="display: flex; justify-content: flex-end; margin-top: 8px">
              <a-pagination
                :current="execPagination[record.name].current"
                :page-size="10"
                :total="execPagination[record.name].total"
                size="small"
                @change="(page: number) => handleExecPageChange(record.name, page)"
              />
            </div>
          </div>
        </template>
      </ResponsiveTable>
      <div class="table-footer">
        <TableStats :total="jobs.length" />
      </div>
    </a-card>
  </div>
</template>
