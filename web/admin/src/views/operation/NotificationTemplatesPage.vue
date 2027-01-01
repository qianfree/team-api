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
const templates = ref<any[]>([])
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50] })

const channelFilter = ref<string | undefined>(undefined)
const channelOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('operation.common.channel.email'), value: 'email' },
  { label: tr('operation.common.channel.in_app'), value: 'in_app' },
  { label: tr('operation.common.channel.sms'), value: 'sms' },
  { label: tr('operation.common.channel.webhook'), value: 'webhook' },
]

const columns: TableColumnData[] = [
  { title: tr('operation.templates.colCode'), dataIndex: 'code', width: 180, render({ record }) { return h('span', { class: 'font-mono text-xs' }, record.code) } },
  { title: tr('operation.common.colSubject'), dataIndex: 'subject', width: 200 },
  { title: tr('operation.common.colChannel'), dataIndex: 'channel', width: 100, render({ record }) {
    const map: Record<string, string> = { email: 'arcoblue', in_app: 'green', sms: 'orangered', webhook: 'purple' }
    const labelMap: Record<string, string> = { email: tr('operation.common.channel.email'), in_app: tr('operation.common.channel.in_app'), sms: tr('operation.common.channel.sms'), webhook: tr('operation.common.channel.webhook') }
    return h(Tag, { color: map[record.channel] || undefined, size: 'small' }, () => labelMap[record.channel] || record.channel)
  }},
  { title: tr('monitor.col.status'), dataIndex: 'status', width: 90, render({ record }) {
    return h(Tag, { color: record.status === 'active' ? 'green' : undefined, size: 'small' }, () => record.status === 'active' ? tr('monitor.state.enabled') : tr('monitor.state.disabled'))
  }},
  { title: tr('operation.common.colUpdatedAt'), dataIndex: 'updated_at', width: 180 },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 160, fixed: 'right',
    render({ record }) {
      return h(Space, { size: 'small' }, () => [
        h(Button, { size: 'small', type: 'text', onClick: () => openEditModal(record) }, () => tr('monitor.action.edit')),
        h(Button, { size: 'small', type: 'text', onClick: () => openTestModal(record) }, () => tr('monitor.action.test')),
      ])
    },
  },
]

async function fetchTemplates() {
  loading.value = true
  try {
    const params: any = { page: pagination.current, page_size: pagination.pageSize }
    if (channelFilter.value) params.channel = channelFilter.value
    const res = await request.get('/admin/notification/templates', { params })
    const data = res.data?.data
    templates.value = data?.list || data?.data || []
    pagination.total = data?.total || 0
  } catch {
    // error auto-displayed by Axios interceptor
  } finally {
    loading.value = false
  }
}

// Edit modal
const showEditModal = ref(false)
const editLoading = ref(false)
const editingCode = ref('')
const editForm = reactive({
  subject: '',
  body_template: '',
  channel: 'email',
})

function openEditModal(row: any) {
  editingCode.value = row.code
  editForm.subject = row.subject || ''
  editForm.body_template = row.body_template || ''
  editForm.channel = row.channel || 'email'
  showEditModal.value = true
}

async function handleEditSubmit(done: () => void) {
  if (!editForm.subject.trim()) {
    Message.warning(tr('operation.templates.subjectRequired'))
    return
  }
  editLoading.value = true
  try {
    await request.put(`/admin/notification/templates/${editingCode.value}`, {
      subject: editForm.subject,
      body_template: editForm.body_template,
      channel: editForm.channel,
    })
    Message.success(tr('operation.common.updated'))
    done()
    fetchTemplates()
  } catch {
    return false
  } finally {
    editLoading.value = false
  }
}

// Test modal
const showTestModal = ref(false)
const testLoading = ref(false)
const testingCode = ref('')
const testVariables = ref('{\n  \n}')
const testResult = ref('')
const testSubject = ref('')
// 变量示例（JSON 结构为语法示例，示例人名走词典）
const varsPlaceholder = `{"name": "${tr('operation.templates.exampleName')}", "amount": "100.00"}`

function openTestModal(row: any) {
  testingCode.value = row.code
  testVariables.value = '{\n  \n}'
  testResult.value = ''
  testSubject.value = ''
  showTestModal.value = true
}

async function handleTestSubmit() {
  let vars: Record<string, any>
  try {
    vars = JSON.parse(testVariables.value)
  } catch {
    Message.warning(tr('operation.templates.varsInvalid'))
    return
  }
  testLoading.value = true
  testResult.value = ''
  testSubject.value = ''
  try {
    const res = await request.post(`/admin/notification/templates/${testingCode.value}/test`, { variables: vars })
    testSubject.value = res.data?.data?.subject || ''
    testResult.value = res.data?.data?.rendered_body || res.data?.data?.body || ''
    Message.success(tr('operation.templates.renderSuccess'))
  } catch {
    // error auto-displayed by Axios interceptor
  } finally {
    testLoading.value = false
  }
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminNotificationTemplates' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchTemplates()
})

onMounted(fetchTemplates)
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.notificationTemplates')" :description="$t('operation.templates.desc')">
      <template #actions>
        <ASelect v-model="channelFilter" :options="channelOptions" style="width: 120px" allow-clear :placeholder="$t('operation.common.channelFilter')" @change="() => { pagination.current = 1; fetchTemplates() }" />
      </template>
    </PageHeader>

    <ACard :bordered="false">
      <ResponsiveTable
        :columns="columns"
        :data="templates"
        :loading="loading"
        row-key="code"
        :scroll="{ x: 1000 }"
        card-title-key="code"
        card-subtitle-key="subject"
        card-badge-key="channel"
        :card-fields="['status', 'updated_at']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination v-model:current="pagination.current" v-model:page-size="pagination.pageSize" :total="pagination.total" :page-size-options="pagination.pageSizeOptions" show-page-size @change="fetchTemplates" @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchTemplates() }" />
      </div>
    </ACard>

    <!-- Edit Modal -->
    <AModal v-model:visible="showEditModal" :title="$t('operation.templates.editTitle')" :width="600" :mask-closable="false" :on-before-ok="handleEditSubmit" :ok-loading="editLoading">
      <AForm :model="editForm" :auto-label-width="true" layout="vertical">
        <AFormItem :label="$t('operation.templates.colCode')">
          <AInput :model-value="editingCode" disabled />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colChannel')">
          <ASelect v-model="editForm.channel" :options="channelOptions.filter(o => o.value)" />
        </AFormItem>
        <AFormItem :label="$t('operation.common.colSubject')" required>
          <AInput v-model="editForm.subject" :placeholder="$t('operation.templates.subjectPlaceholder', { var: '{{.name}}' })" />
        </AFormItem>
        <AFormItem :label="$t('operation.templates.bodyLabel')">
          <ATextarea v-model="editForm.body_template" :auto-size="{ minRows: 6, maxRows: 16 }" :placeholder="$t('operation.templates.bodyPlaceholder')" />
        </AFormItem>
      </AForm>
    </AModal>

    <!-- Test Modal -->
    <AModal v-model:visible="showTestModal" :title="$t('operation.templates.testTitle')" :width="650" :footer="false">
      <AForm :model="{ code: testingCode, variables: testVariables }" layout="vertical">
        <AFormItem :label="$t('operation.templates.colCode')">
          <AInput :model-value="testingCode" disabled />
        </AFormItem>
        <AFormItem :label="$t('operation.templates.varsLabel')">
          <ATextarea v-model="testVariables" :auto-size="{ minRows: 4, maxRows: 10 }" :placeholder="varsPlaceholder" />
        </AFormItem>
        <AFormItem>
          <AButton type="primary" :loading="testLoading" @click="handleTestSubmit">{{ $t('operation.templates.renderTest') }}</AButton>
        </AFormItem>
      </AForm>
      <div v-if="testSubject || testResult" class="mt-2">
        <ADivider />
        <div v-if="testSubject" class="mb-3">
          <div class="text-xs text-gray-500 mb-1">{{ $t('operation.templates.renderedSubject') }}</div>
          <ACard :bordered="true" size="small">{{ testSubject }}</ACard>
        </div>
        <div v-if="testResult">
          <div class="text-xs text-gray-500 mb-1">{{ $t('operation.templates.renderedResult') }}</div>
          <ACard :bordered="true" size="small">
            <pre class="whitespace-pre-wrap text-sm m-0">{{ testResult }}</pre>
          </ACard>
        </div>
      </div>
    </AModal>
  </div>
</template>
