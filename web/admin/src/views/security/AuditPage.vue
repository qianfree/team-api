<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import {
  Tag, Button,
} from '@arco-design/web-vue'
import { IconSearch } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { formatDateTime } from '@/utils/format'
import { useExport } from '@/composables/useExport'

// Helper: parse detail JSONB field
function parseDetail(record: any): any {
  if (record.detail && typeof record.detail === 'string') {
    try { return JSON.parse(record.detail) } catch { return {} }
  }
  return record.detail || {}
}

// ============================================================
// Tab 1: Operation Logs
// ============================================================
const opLoading = ref(false)
const opData = ref<any[]>([])
const opPagination = reactive({
  current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50],
})
const opFilter = reactive({
  user_id: '',
  action: '',
  date_range: [] as string[],
})

// 操作日志 action 英文编码 → 中文可读文案映射
const ACTION_LABELS: Record<string, string> = {
  login_auth: tr('security.audit.actions.login_auth'),
  logout_auth: tr('security.audit.actions.logout_auth'),
  test_channel: tr('security.audit.actions.test_channel'),
  create_channel: tr('security.audit.actions.create_channel'),
  update_channel: tr('security.audit.actions.update_channel'),
  delete_channel: tr('security.audit.actions.delete_channel'),
  create_model: tr('security.audit.actions.create_model'),
  update_model: tr('security.audit.actions.update_model'),
  delete_model: tr('security.audit.actions.delete_model'),
  create_user: tr('security.audit.actions.create_user'),
  update_user: tr('security.audit.actions.update_user'),
  delete_user: tr('security.audit.actions.delete_user'),
  create_tenant: tr('security.audit.actions.create_tenant'),
  update_tenant: tr('security.audit.actions.update_tenant'),
  delete_tenant: tr('security.audit.actions.delete_tenant'),
  create_role: tr('security.audit.actions.create_role'),
  update_role: tr('security.audit.actions.update_role'),
  delete_role: tr('security.audit.actions.delete_role'),
  update_settings: tr('security.audit.actions.update_settings'),
  update_setting: tr('security.audit.actions.update_setting'),
}

function formatActionLabel(action: string): string {
  if (!action) return '-'
  return ACTION_LABELS[action] || action
}

const opColumns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: tr('security.audit.colUserId'), dataIndex: 'user_id', width: 80 },
  {
    title: tr('monitor.col.type'), dataIndex: 'user_type', width: 70,
    render({ record }) {
      const color = record.user_type === 'admin' ? 'arcoblue' : 'green'
      const label = record.user_type === 'admin' ? tr('security.audit.userTypeAdmin') : tr('security.audit.userTypeTenant')
      return h(Tag, { color, size: 'small' }, () => label)
    },
  },
  {
    title: tr('security.audit.colAction'), dataIndex: 'action', width: 140, ellipsis: true, tooltip: true,
    render({ record }) { return formatActionLabel(record.action) },
  },
  {
    title: tr('security.audit.colResource'), dataIndex: 'resource_type', width: 100,
    render({ record }) {
      if (!record.resource_type) return h('span', { style: 'color:var(--color-text-4)' }, '-')
      const label = record.resource_type
      const id = record.resource_id ? ` #${record.resource_id}` : ''
      return h(Tag, { size: 'small' }, () => label + id)
    },
  },
  {
    title: tr('security.common.colPath'), dataIndex: 'detail', width: 220, ellipsis: true,
    render({ record }) {
      const d = parseDetail(record)
      return h('span', {}, d.path || '-')
    },
  },
  { title: 'IP', dataIndex: 'ip_address', width: 130 },
  {
    title: tr('monitor.col.time'), dataIndex: 'created_at', width: 170,
    render({ record }) { return formatDateTime(record.created_at) },
  },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 64, fixed: 'right',
    render({ record }) {
      return h(Button, {
        size: 'mini', type: 'text',
        onClick: () => { opDetailRecord.value = record; showOpDetail.value = true },
      }, () => tr('security.common.detail'))
    },
  },
]

async function fetchOperationLogs() {
  opLoading.value = true
  try {
    const params: Record<string, any> = {
      page: opPagination.current,
      page_size: opPagination.pageSize,
    }
    if (opFilter.user_id) params.user_id = parseInt(opFilter.user_id)
    if (opFilter.action) params.action = opFilter.action
    if (opFilter.date_range.length === 2) {
      params.start_date = opFilter.date_range[0]
      params.end_date = opFilter.date_range[1]
    }
    const res: any = await request.get('/admin/audit/operation-logs', { params })
    const raw = res.data?.data
    opData.value = (raw?.list || []).filter(Boolean)
    opPagination.total = Number(raw?.total) || 0
  } catch {
    opData.value = []
    opPagination.total = 0
  } finally {
    opLoading.value = false
  }
}

function resetOpFilter() {
  opFilter.user_id = ''
  opFilter.action = ''
  opFilter.date_range = []
  opPagination.current = 1
  fetchOperationLogs()
}

// ============================================================
// Tab 2: Sensitive Access Logs
// ============================================================
const sensLoading = ref(false)
const sensData = ref<any[]>([])
const sensPagination = reactive({
  current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50],
})
const sensFilter = reactive({
  user_id: '',
  resource_type: '',
  date_range: [] as string[],
})

const sensColumns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 100 },
  { title: tr('security.audit.colUserId'), dataIndex: 'user_id', width: 90 },
  {
    title: tr('security.audit.colUserType'), dataIndex: 'user_type', width: 100,
    render({ record }) {
      const color = record.user_type === 'admin' ? 'arcoblue' : 'green'
      const label = record.user_type === 'admin' ? tr('security.audit.userTypeAdmin') : tr('security.audit.userTypeTenant')
      return h(Tag, { color, size: 'small' }, () => label)
    },
  },
  { title: tr('security.audit.colResourceType'), dataIndex: 'resource_type', width: 120 },
  { title: tr('security.audit.colActionData'), dataIndex: 'action', width: 140, ellipsis: true },
  { title: tr('security.audit.colReason'), dataIndex: 'reason', width: 180, ellipsis: true },
  { title: tr('security.loginCommon.colIp'), dataIndex: 'ip_address', width: 140 },
  { title: tr('security.common.colCreatedAt'), dataIndex: 'created_at', width: 180 },
]

async function fetchSensitiveLogs() {
  sensLoading.value = true
  try {
    const params: Record<string, any> = {
      page: sensPagination.current,
      page_size: sensPagination.pageSize,
    }
    if (sensFilter.user_id) params.user_id = parseInt(sensFilter.user_id)
    if (sensFilter.resource_type) params.resource_type = sensFilter.resource_type
    if (sensFilter.date_range.length === 2) {
      params.start_date = sensFilter.date_range[0]
      params.end_date = sensFilter.date_range[1]
    }
    const res: any = await request.get('/admin/audit/sensitive-logs', { params })
    const raw = res.data?.data
    sensData.value = (raw?.list || []).filter(Boolean)
    sensPagination.total = Number(raw?.total) || 0
  } catch {
    sensData.value = []
    sensPagination.total = 0
  } finally {
    sensLoading.value = false
  }
}

function resetSensFilter() {
  sensFilter.user_id = ''
  sensFilter.resource_type = ''
  sensFilter.date_range = []
  sensPagination.current = 1
  fetchSensitiveLogs()
}

// ============================================================
// Active tab tracking
// ============================================================
const activeTab = ref('logs')

// Operation log detail drawer
const showOpDetail = ref(false)
const opDetailRecord = ref<any>(null)

function onTabChange(key: string | number) {
  if (key === 'sensitive' && sensData.value.length === 0) {
    fetchSensitiveLogs()
  }
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminAudit' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchOperationLogs()
})

onMounted(() => {
  fetchOperationLogs()
})

const { exporting, exportFile } = useExport({
  url: '/admin/audit/operation-logs/export',
  getFilters: () => ({
    user_id: opFilter.user_id || undefined,
    action: opFilter.action || undefined,
    start_date: opFilter.date_range[0] || undefined,
    end_date: opFilter.date_range[1] || undefined,
  }),
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.audit')" :description="$t('security.audit.desc')">
      <template #actions>
        <ADropdown trigger="hover">
          <AButton :loading="exporting">{{ $t('channel.action.export') }}</AButton>
          <template #content>
            <ADoption @click="exportFile('csv')">{{ $t('channel.list.exportCsv') }}</ADoption>
            <ADoption @click="exportFile('xlsx')">{{ $t('channel.list.exportExcel') }}</ADoption>
          </template>
        </ADropdown>
      </template>
    </PageHeader>

    <ATabs v-model:active-key="activeTab" type="line" @change="onTabChange">
      <!-- Tab 1: Operation Logs -->
      <ATabPane key="logs" :title="$t('route.audit')">
        <ACard :bordered="false" class="mt-4">
          <div class="mb-4">
            <div class="filter-bar">
              <AInput
                v-model="opFilter.user_id"
                :placeholder="$t('security.audit.colUserId')"
                allow-clear
                style="width: 120px"
              />
              <AInput
                v-model="opFilter.action"
                :placeholder="$t('security.audit.actionTypePlaceholder')"
                allow-clear
                style="width: 140px"
              />
              <ResponsiveRangePicker
                v-model="opFilter.date_range"
                style="width: 260px"
                format="YYYY-MM-DD"
              />
              <div class="filter-actions">
                <AButton type="primary" @click="() => { opPagination.current = 1; fetchOperationLogs() }"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</AButton>
                <AButton @click="resetOpFilter">{{ $t('monitor.action.reset') }}</AButton>
              </div>
            </div>
          </div>

          <ResponsiveTable
            :columns="opColumns"
            :data="opData"
            :loading="opLoading"
            :scroll="{ x: 1100 }"
            :bordered="false"
            :stripe="true"
            size="small"
            row-key="id"
            card-title-key="action"
            card-subtitle-key="ip_address"
            card-badge-key="user_type"
            :card-fields="['user_id', 'resource_type', 'detail', 'created_at']"
          />
          <div class="table-footer">
            <TableStats :total="opPagination.total" />
            <APagination
              v-model:current="opPagination.current"
              v-model:page-size="opPagination.pageSize"
              :total="opPagination.total"
              :page-size-options="opPagination.pageSizeOptions"
              show-page-size
              @change="fetchOperationLogs"
              @page-size-change="(s: number) => { opPagination.pageSize = s; opPagination.current = 1; fetchOperationLogs() }"
            />
          </div>
        </ACard>
      </ATabPane>

      <!-- Tab 2: Sensitive Access Logs -->
      <ATabPane key="sensitive" :title="$t('security.audit.tabSensitive')">
        <ACard :bordered="false" class="mt-4">
          <div class="mb-4">
            <div class="filter-bar">
              <AInput
                v-model="sensFilter.user_id"
                :placeholder="$t('security.audit.colUserId')"
                allow-clear
                style="width: 120px"
              />
              <AInput
                v-model="sensFilter.resource_type"
                :placeholder="$t('security.audit.colResourceType')"
                allow-clear
                style="width: 140px"
              />
              <ResponsiveRangePicker
                v-model="sensFilter.date_range"
                style="width: 260px"
                format="YYYY-MM-DD"
              />
              <div class="filter-actions">
                <AButton type="primary" @click="() => { sensPagination.current = 1; fetchSensitiveLogs() }"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</AButton>
                <AButton @click="resetSensFilter">{{ $t('monitor.action.reset') }}</AButton>
              </div>
            </div>
          </div>

          <ResponsiveTable
            :columns="sensColumns"
            :data="sensData"
            :loading="sensLoading"
            :scroll="{ x: 1200 }"
            :bordered="false"
            :stripe="true"
            size="small"
            row-key="id"
            card-title-key="action"
            card-subtitle-key="resource_type"
            card-badge-key="user_type"
            :card-fields="['user_id', 'reason', 'ip_address', 'created_at']"
          />
          <div class="table-footer">
            <TableStats :total="sensPagination.total" />
            <APagination
              v-model:current="sensPagination.current"
              v-model:page-size="sensPagination.pageSize"
              :total="sensPagination.total"
              :page-size-options="sensPagination.pageSizeOptions"
              show-page-size
              @change="fetchSensitiveLogs"
              @page-size-change="(s: number) => { sensPagination.pageSize = s; sensPagination.current = 1; fetchSensitiveLogs() }"
            />
          </div>
        </ACard>
      </ATabPane>
    </ATabs>

    <!-- Operation Log Detail Drawer -->
    <ADrawer v-model:visible="showOpDetail" :width="500" :title="$t('security.audit.detailTitle')">
      <template v-if="opDetailRecord">
        <ADescriptions :column="1" bordered size="medium">
          <ADescriptionsItem :label="$t('security.audit.labelAction')">{{ opDetailRecord.action }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('security.audit.labelResource')">{{ opDetailRecord.resource_type || '-' }} {{ opDetailRecord.resource_id ? '#' + opDetailRecord.resource_id : '' }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.tx.colUser')">{{ opDetailRecord.user_type }} #{{ opDetailRecord.user_id }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('security.audit.labelIp')">{{ opDetailRecord.ip_address }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('monitor.col.time')">{{ opDetailRecord.created_at }}</ADescriptionsItem>
        </ADescriptions>
        <div v-if="parseDetail(opDetailRecord).path" class="mt-4">
          <h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.audit.requestInfo') }}</h4>
          <ADescriptions :column="1" bordered size="small">
            <ADescriptionsItem :label="$t('security.common.colPath')">{{ parseDetail(opDetailRecord).path }}</ADescriptionsItem>
            <ADescriptionsItem :label="$t('security.common.labelMethod')">{{ parseDetail(opDetailRecord).method }}</ADescriptionsItem>
            <ADescriptionsItem :label="$t('security.common.labelStatusCode')">{{ parseDetail(opDetailRecord).status_code }}</ADescriptionsItem>
            <ADescriptionsItem label="User-Agent">{{ parseDetail(opDetailRecord).user_agent }}</ADescriptionsItem>
            <ADescriptionsItem v-if="parseDetail(opDetailRecord).request_id" label="Request ID">{{ parseDetail(opDetailRecord).request_id }}</ADescriptionsItem>
          </ADescriptions>
        </div>
        <div v-if="opDetailRecord.changes_json" class="mt-4">
          <h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.audit.labelChanges') }}</h4>
          <pre style="background:var(--color-fill-2);padding:12px;border-radius:6px;font-size:12px;max-height:300px;overflow:auto;white-space:pre-wrap;word-break:break-all">{{ typeof opDetailRecord.changes_json === 'string' ? opDetailRecord.changes_json : JSON.stringify(opDetailRecord.changes_json, null, 2) }}</pre>
        </div>
        <div v-else-if="parseDetail(opDetailRecord).request_body" class="mt-4">
          <h4 style="margin-bottom:8px;color:var(--ta-text-primary)">{{ $t('security.common.labelRequestBody') }}</h4>
          <pre style="background:var(--color-fill-2);padding:12px;border-radius:6px;font-size:12px;max-height:300px;overflow:auto;white-space:pre-wrap;word-break:break-all">{{ parseDetail(opDetailRecord).request_body }}</pre>
        </div>
      </template>
    </ADrawer>

  </div>
</template>

<style scoped>
.table-footer {
  display: flex;
  justify-content: flex-end;
  padding-top: 16px;
}
</style>
