<script setup lang="ts">
import { ref, reactive, onMounted, onActivated, h } from 'vue'
import { Message, Tag, Button, Space, Popconfirm } from '@arco-design/web-vue'
import { IconPlus, IconSearch } from '@arco-design/web-vue/es/icon'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { formatDateTime } from '@/utils/format'

const loading = ref(false)
const data = ref<any[]>([])
const total = ref(0)
const pagination = reactive({ current: 1, pageSize: 20 })

const filterMetricType = ref('')
const filterLevel = ref('')
const filterEnabled = ref('')

const showModal = ref(false)
const modalTitle = ref(tr('monitor.rules.createTitle'))
const editingId = ref<number | null>(null)
const editingVersion = ref(1)
const formLoading = ref(false)

const form = reactive({
  name: '',
  metric_type: 'system.cpu_percent',
  condition: 'gte',
  threshold: 85,
  duration_seconds: 120,
  notification_methods: ['email', 'in_app'] as string[],
  webhook_url: '',
  level: 'warning',
  cooldown_seconds: 300,
  notify_user_ids: [] as number[],
  version: 1,
})

const metricTypeOptions = ref<any[]>([])
const conditionOptions = ref<any[]>([])
const levelOptions = ref<any[]>([])
const adminUsers = ref<any[]>([])

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 60 },
  { title: tr('monitor.rules.colName'), dataIndex: 'name', width: 160 },
  { title: tr('monitor.rules.colMetric'), dataIndex: 'metric_type_label', width: 160 },
  {
    title: tr('monitor.rules.colCondition'),
    dataIndex: 'condition',
    width: 150,
    render({ record }: { record: any }) {
      const cond = record.condition_label || record.condition
      return `${cond} ${Number(record.threshold).toFixed(2)}`
    },
  },
  {
    title: tr('monitor.rules.colLevel'),
    dataIndex: 'level',
    width: 80,
    render({ record }: { record: any }) {
      const colorMap: any = { info: 'arcoblue', warning: 'orange', critical: 'red' }
      const labelMap: any = { info: tr('monitor.level.info'), warning: tr('monitor.level.warning'), critical: tr('monitor.level.critical') }
      return h(Tag, { color: colorMap[record.level] || 'blue', size: 'small' }, () => labelMap[record.level] || record.level)
    },
  },
  {
    title: tr('monitor.state.enabled'),
    dataIndex: 'is_enabled',
    width: 80,
    render({ record }: { record: any }) {
      return h('span', { style: { color: record.is_enabled ? '#00b42a' : '#c9cdd4' } }, record.is_enabled ? tr('monitor.state.enabled') : tr('monitor.state.disabled'))
    },
  },
  {
    title: tr('monitor.rules.colLastTrigger'),
    dataIndex: 'last_triggered_at',
    width: 160,
    render({ record }: { record: any }) {
      return formatDateTime(record.last_triggered_at)
    },
  },
  {
    title: tr('monitor.col.actions'),
    width: 200,
    fixed: 'right',
    render({ record }: { record: any }) {
      return h(Space, { size: 4 }, () => [
        h(Button, { size: 'small', onClick: () => openEdit(record) }, () => tr('monitor.action.edit')),
        h(Button, { size: 'small', type: record.is_enabled ? 'outline' : 'primary', onClick: () => toggleRule(record) }, () => record.is_enabled ? tr('monitor.state.disabled') : tr('monitor.state.enabled')),
        h(Button, { size: 'small', status: 'success', onClick: () => testRule(record) }, () => tr('monitor.action.test')),
        h(Popconfirm, { content: tr('monitor.rules.deleteConfirm'), onOk: () => deleteRule(record) }, () => h(Button, { size: 'small', status: 'danger' }, () => tr('monitor.action.del'))),
      ])
    },
  },
]

async function fetchData() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (filterMetricType.value) params.metric_type = filterMetricType.value
    if (filterLevel.value) params.level = filterLevel.value
    if (filterEnabled.value) params.enabled = filterEnabled.value
    const res = await request.get('/admin/alert/rules', { params })
    data.value = res.data?.data?.list || []
    total.value = res.data?.data?.total || 0
  } catch {
    // error auto-shown by Axios interceptor
  } finally {
    loading.value = false
  }
}

async function fetchOptions() {
  try {
    const res = await request.get('/admin/alert/options')
    const d = res.data?.data || {}
    metricTypeOptions.value = d.metric_types || []
    conditionOptions.value = d.conditions || []
    levelOptions.value = d.levels || []
    adminUsers.value = d.admin_users || []
  } catch { /* ignore */ }
}

function openCreate() {
  editingId.value = null
  modalTitle.value = tr('monitor.rules.createTitle')
  Object.assign(form, {
    name: '', metric_type: 'system.cpu_percent', condition: 'gte', threshold: 85,
    duration_seconds: 120, notification_methods: ['email', 'in_app'], webhook_url: '',
    level: 'warning', cooldown_seconds: 300, notify_user_ids: [], version: 1,
  })
  showModal.value = true
}

function openEdit(record: any) {
  editingId.value = record.id
  editingVersion.value = record.version
  modalTitle.value = tr('monitor.rules.editTitle')
  Object.assign(form, {
    name: record.name,
    metric_type: record.metric_type,
    condition: record.condition,
    threshold: Number(record.threshold),
    duration_seconds: record.duration_seconds,
    notification_methods: record.notification_methods || ['email', 'in_app'],
    webhook_url: record.webhook_url || '',
    level: record.level,
    cooldown_seconds: record.cooldown_seconds,
    notify_user_ids: record.notify_user_ids || [],
    version: record.version,
  })
  showModal.value = true
}

async function handleSubmit(done: (closed: boolean) => void) {
  if (!form.name) { Message.warning(tr('monitor.rules.nameRequired')); done(false); return }
  formLoading.value = true
  try {
    if (editingId.value) {
      await request.put(`/admin/alert/rules/${editingId.value}`, { ...form, version: editingVersion.value })
      Message.success(tr('monitor.rules.updated'))
    } else {
      await request.post('/admin/alert/rules', form)
      Message.success(tr('monitor.rules.created'))
    }
    done(true)
    fetchData()
  } catch {
    done(false)
  } finally {
    formLoading.value = false
  }
}

async function toggleRule(record: any) {
  try {
    await request.put(`/admin/alert/rules/${record.id}/toggle`)
    Message.success(record.is_enabled ? tr('monitor.rules.disabledMsg') : tr('monitor.rules.enabledMsg'))
    fetchData()
  } catch {
    // error auto-shown by Axios interceptor
  }
}

async function testRule(record: any) {
  try {
    await request.post(`/admin/alert/rules/${record.id}/test`)
    Message.success(tr('monitor.rules.testSent'))
  } catch {
    // error auto-shown by Axios interceptor
  }
}

async function deleteRule(record: any) {
  try {
    await request.delete(`/admin/alert/rules/${record.id}`)
    Message.success(tr('monitor.rules.deleted'))
    fetchData()
  } catch {
    // error auto-shown by Axios interceptor
  }
}

function handlePageChange(page: number) {
  pagination.current = page
  fetchData()
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminAlertRules' })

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
  fetchData()
  fetchOptions()
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.alertRules')" :description="$t('monitor.rules.desc')">
      <template #actions>
        <a-button type="primary" @click="openCreate"><template #icon><IconPlus /></template>{{ $t('monitor.rules.create') }}</a-button>
      </template>
    </PageHeader>

    <a-card :bordered="false" class="mb-4">
      <div class="filter-bar">
        <a-select v-model="filterMetricType" :options="metricTypeOptions" :placeholder="$t('monitor.rules.filterMetric')" allow-clear style="width: 180px" value-key="value" />
        <a-select v-model="filterLevel" :placeholder="$t('monitor.rules.colLevel')" allow-clear style="width: 120px">
          <a-option value="info">{{ $t('monitor.level.info') }}</a-option>
          <a-option value="warning">{{ $t('monitor.level.warning') }}</a-option>
          <a-option value="critical">{{ $t('monitor.level.critical') }}</a-option>
        </a-select>
        <a-select v-model="filterEnabled" :placeholder="$t('monitor.rules.filterStatus')" allow-clear style="width: 120px">
          <a-option value="true">{{ $t('monitor.state.enabled') }}</a-option>
          <a-option value="false">{{ $t('monitor.state.disabled') }}</a-option>
        </a-select>
        <div class="filter-actions">
          <a-button type="primary" @click="fetchData"><template #icon><IconSearch /></template>{{ $t('monitor.action.search') }}</a-button>
        </div>
      </div>
    </a-card>

    <a-card :bordered="false">
      <ResponsiveTable
        :data="data"
        :columns="columns"
        :loading="loading"
        row-key="id"
        card-title-key="name"
        card-subtitle-key="metric_type_label"
        card-badge-key="level"
        :card-fields="['condition', 'is_enabled', 'last_triggered_at']"
      />
      <div class="table-footer">
        <TableStats :total="total" />
        <a-pagination :current="pagination.current" :page-size="pagination.pageSize" :total="total" @change="handlePageChange" />
      </div>
    </a-card>

    <a-modal v-model:visible="showModal" :title="modalTitle" :mask-closable="false" :width="600" :on-before-ok="handleSubmit" :ok-loading="formLoading">
      <a-form :model="form" layout="vertical">
        <a-form-item field="name" :label="$t('monitor.rules.colName')" required>
          <a-input v-model="form.name" :placeholder="$t('monitor.rules.namePlaceholder')" />
        </a-form-item>
        <a-form-item field="metric_type" :label="$t('monitor.rules.filterMetric')" required>
          <a-select v-model="form.metric_type" :options="metricTypeOptions" value-key="value" />
        </a-form-item>
        <a-row :gutter="16">
          <a-col :span="8">
            <a-form-item field="condition" :label="$t('monitor.rules.colCondition')" required>
              <a-select v-model="form.condition" :options="conditionOptions" value-key="value" />
            </a-form-item>
          </a-col>
          <a-col :span="8">
            <a-form-item field="threshold" :label="$t('monitor.rules.threshold')" required>
              <a-input-number v-model="form.threshold" :precision="2" style="width: 100%" />
            </a-form-item>
          </a-col>
          <a-col :span="8">
            <a-form-item field="level" :label="$t('monitor.rules.colLevel')" required>
              <a-select v-model="form.level" :options="levelOptions" value-key="value" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-row :gutter="16">
          <a-col :span="12">
            <a-form-item field="duration_seconds" :label="$t('monitor.rules.durationSec')">
              <a-input-number v-model="form.duration_seconds" :min="0" style="width: 100%" />
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item field="cooldown_seconds" :label="$t('monitor.rules.cooldownSec')">
              <a-input-number v-model="form.cooldown_seconds" :min="0" style="width: 100%" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-form-item field="notification_methods" :label="$t('monitor.rules.notifyMethods')">
          <a-checkbox-group v-model="form.notification_methods">
            <a-checkbox value="email">{{ $t('monitor.rules.email') }}</a-checkbox>
            <a-checkbox value="in_app">{{ $t('monitor.rules.inApp') }}</a-checkbox>
            <a-checkbox value="webhook">Webhook</a-checkbox>
          </a-checkbox-group>
        </a-form-item>
        <a-form-item v-if="form.notification_methods.includes('webhook')" field="webhook_url" label="Webhook URL">
          <a-input v-model="form.webhook_url" placeholder="https://..." />
        </a-form-item>
        <a-form-item field="notify_user_ids" :label="$t('monitor.rules.notifyReceivers')">
          <a-select v-model="form.notify_user_ids" multiple :placeholder="$t('monitor.rules.selectAdmins')" value-key="id">
            <a-option v-for="u in adminUsers" :key="u.id" :value="u.id">{{ u.display_name || u.username }}</a-option>
          </a-select>
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

<style scoped>
.mb-4 { margin-bottom: 16px; }
</style>
