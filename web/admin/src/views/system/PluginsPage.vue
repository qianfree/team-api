<script setup lang="ts">
import { ref, onMounted, h } from 'vue'
import {
  Tag, Button, Space, Popconfirm, Message, Tooltip,
} from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import PluginConfigModal from '@/components/PluginConfigModal.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'

const loading = ref(false)
const data = ref<any[]>([])

const filterCategory = ref<string>('')
const filterStatus = ref<string>('')

const categoryOptions = [
  { label: tr('system.plugins.allCategories'), value: '' },
  { label: tr('system.plugins.catRelay'), value: 'relay' },
  { label: tr('system.plugins.catMiddleware'), value: 'middleware' },
  { label: tr('system.plugins.catBilling'), value: 'billing' },
  { label: tr('system.plugins.catNotification'), value: 'notification' },
  { label: tr('system.plugins.catExtension'), value: 'extension' },
]

const statusOptions = [
  { label: tr('system.plugins.allStatus'), value: '' },
  { label: tr('system.plugins.statusRegistered'), value: 'registered' },
  { label: tr('system.plugins.statusInstalled'), value: 'installed' },
  { label: tr('system.plugins.statusEnabled'), value: 'enabled' },
  { label: tr('system.plugins.statusDisabled'), value: 'disabled' },
  { label: tr('system.plugins.statusError'), value: 'error' },
]

const categoryTagColor: Record<string, string> = {
  relay: 'arcoblue',
  middleware: 'purple',
  billing: 'green',
  notification: 'orangered',
  extension: 'gray',
}

const categoryTagLabel: Record<string, string> = {
  relay: tr('system.plugins.catRelay'),
  middleware: tr('system.plugins.catMiddleware'),
  billing: tr('system.plugins.catBilling'),
  notification: tr('system.plugins.catNotification'),
  extension: tr('system.plugins.catExtension'),
}

const statusTagColor: Record<string, string | undefined> = {
  registered: 'arcoblue',
  installed: 'cyan',
  enabled: 'green',
  disabled: undefined,
  error: 'red',
}

const statusTagLabel: Record<string, string> = {
  registered: tr('system.plugins.statusRegistered'),
  installed: tr('system.plugins.statusInstalled'),
  enabled: tr('system.plugins.statusEnabled'),
  disabled: tr('system.plugins.statusDisabled'),
  error: tr('system.plugins.statusError'),
}

// --- Config modal（渲染与逻辑在通用组件 PluginConfigModal，此处只保留开关状态） ---
const showConfigModal = ref(false)
const configPluginName = ref('')

async function fetchData() {
  loading.value = true
  try {
    const params: Record<string, any> = {}
    if (filterCategory.value) params.category = filterCategory.value
    if (filterStatus.value) params.status = filterStatus.value

    const res: any = await request.get('/admin/plugins', { params })
    data.value = res.data?.data?.list || res.data?.list || []
  } catch {
    data.value = []
  } finally {
    loading.value = false
  }
}

function handleFilter() {
  fetchData()
}

// --- Actions ---

async function doAction(action: string, name: string, extra?: Record<string, any>) {
  try {
    await request.post(`/admin/plugins/${name}/${action}`, extra)
    Message.success(tr('system.common.opSuccess'))
    fetchData()
  } catch {
    // error handled by interceptor
  }
}

async function openConfig(name: string) {
  configPluginName.value = name
  showConfigModal.value = true
}

// --- Columns ---

const columns: TableColumnData[] = [
  {
    title: tr('channel.list.colName'),
    dataIndex: 'name',
    width: 140,
    render({ record }) {
      return h('div', [
        h('div', { style: 'font-weight: 500' }, record.label || record.name),
        h('div', { style: 'font-size: 12px; color: var(--color-text-3)' }, record.name),
      ])
    },
  },
  {
    title: tr('tenant.tx.colDescription'),
    dataIndex: 'description',
    width: 220,
    ellipsis: true,
  },
  {
    title: tr('system.plugins.colVersion'),
    dataIndex: 'version',
    width: 80,
  },
  {
    title: tr('system.helpArticles.colCategory'),
    dataIndex: 'category',
    width: 100,
    render({ record }) {
      return h(Tag, { color: categoryTagColor[record.category], size: 'small' }, () => categoryTagLabel[record.category] || record.category)
    },
  },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'status',
    width: 100,
    render({ record }) {
      const children: any[] = [
        h(Tag, { color: statusTagColor[record.status], size: 'small' }, () => statusTagLabel[record.status] || record.status),
      ]
      if (record.status === 'error' && record.error_msg) {
        children.push(
          h(Tooltip, { content: record.error_msg }, () =>
            h('span', { style: 'font-size: 12px; color: var(--color-text-3); cursor: help; margin-left: 4px;' }, tr('system.plugins.viewReason'))
          )
        )
      }
      return h('span', { style: 'display: inline-flex; gap: 4px; align-items: center;' }, children)
    },
  },
  {
    title: tr('system.plugins.colAuthor'),
    dataIndex: 'author',
    width: 100,
  },
  {
    title: tr('monitor.col.actions'),
    dataIndex: 'actions',
    width: 260,
    fixed: 'right',
    render({ record }) {
      const btns: any[] = []
      const s = record.status

      if (s === 'registered') {
        btns.push(
          h(Popconfirm, { content: tr('system.plugins.installConfirm', { name: record.label }), onOk: () => doAction('install', record.name) },
            () => h(Button, { size: 'small', type: 'primary' }, () => tr('system.plugins.install'))
          )
        )
      }

      if (s === 'installed' || s === 'disabled') {
        btns.push(
          h(Popconfirm, { content: tr('system.plugins.enableConfirm', { name: record.label }), onOk: () => doAction('enable', record.name) },
            () => h(Button, { size: 'small', type: 'primary' }, () => tr('system.plugins.enable'))
          )
        )
      }

      if (s === 'installed' || s === 'disabled') {
        btns.push(
          h(Popconfirm, { content: tr('system.plugins.uninstallConfirm', { name: record.label }), onOk: () => doAction('uninstall', record.name) },
            () => h(Button, { size: 'small', status: 'danger' }, () => tr('system.plugins.uninstall'))
          )
        )
      }

      if (s === 'enabled') {
        btns.push(
          h(Popconfirm, { content: tr('system.plugins.disableConfirm', { name: record.label }), onOk: () => doAction('disable', record.name) },
            () => h(Button, { size: 'small' }, () => tr('system.plugins.disable'))
          )
        )
        btns.push(
          h(Button, { size: 'small', type: 'outline', onClick: () => openConfig(record.name) }, () => tr('system.plugins.config'))
        )
        btns.push(
          h(Popconfirm, { content: tr('system.plugins.upgradeConfirm', { name: record.label }), onOk: () => doAction('upgrade', record.name) },
            () => h(Button, { size: 'small', type: 'outline' }, () => tr('system.plugins.upgrade'))
          )
        )
      }

      if (s === 'error') {
        btns.push(
          h(Popconfirm, { content: tr('system.plugins.disableConfirm', { name: record.label }), onOk: () => doAction('disable', record.name) },
            () => h(Button, { size: 'small' }, () => tr('system.plugins.disable'))
          )
        )
        btns.push(
          h(Popconfirm, { content: tr('system.plugins.uninstallConfirm', { name: record.label }), onOk: () => doAction('uninstall', record.name) },
            () => h(Button, { size: 'small', status: 'danger' }, () => tr('system.plugins.uninstall'))
          )
        )
      }

      return h(Space, { size: 4 }, () => btns)
    },
  },
]

onMounted(() => {
  fetchData()
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.plugins')" :description="$t('system.plugins.desc')" />

    <!-- Filters -->
    <ACard :bordered="false" class="mb-4">
      <ASpace>
        <ASelect
          v-model="filterCategory"
          :options="categoryOptions"
          :placeholder="$t('system.helpArticles.colCategory')"
          allow-clear
          style="width: 140px"
          @change="handleFilter"
        />
        <ASelect
          v-model="filterStatus"
          :options="statusOptions"
          :placeholder="$t('monitor.col.status')"
          allow-clear
          style="width: 120px"
          @change="handleFilter"
        />
        <AButton @click="handleFilter">{{ $t('system.common.refresh') }}</AButton>
      </ASpace>
    </ACard>

    <!-- Table -->
    <ACard :bordered="false">
      <ResponsiveTable
        :columns="columns"
        :data="data"
        :loading="loading"
        :scroll="{ x: 1000 }"
        :bordered="false"
        :stripe="true"
        row-key="name"
        card-title-key="name"
        card-subtitle-key="description"
        card-badge-key="status"
        :card-fields="['category', 'version', 'author']"
      />
      <AEmpty v-if="!loading && data.length === 0" style="margin-top: 40px">
        <template #description>{{ $t('system.plugins.emptyText') }}</template>
      </AEmpty>
      <div class="table-footer">
        <TableStats :total="data.length" />
      </div>
    </ACard>

    <!-- Config Modal（通用组件，配置渲染与保存逻辑内聚在组件内） -->
    <PluginConfigModal
      v-model:visible="showConfigModal"
      :plugin-name="configPluginName"
      @saved="fetchData"
    />
  </div>
</template>

<style scoped>
.table-footer {
  display: flex;
  justify-content: flex-end;
  padding-top: 16px;
}
</style>
