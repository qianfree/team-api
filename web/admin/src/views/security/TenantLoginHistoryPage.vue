<script setup lang="ts">
import { ref, reactive, onMounted, h } from 'vue'
import { Tag } from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveDatePicker from '@/components/ResponsiveDatePicker.vue'
import request from '@/utils/request'

const list = ref<any[]>([])
const loading = ref(false)
const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showTotal: true,
})

const searchForm = reactive({
  tenant_id: undefined as number | undefined,
  username: '',
  ip_address: '',
  success: undefined as boolean | undefined,
  login_method: '',
  start_time: '',
  end_time: '',
})

const successOptions = [
  { label: '全部', value: undefined },
  { label: '成功', value: true },
  { label: '失败', value: false },
]

const methodOptions = [
  { label: '全部', value: '' },
  { label: '密码', value: 'password' },
  { label: '双因素', value: 'totp' },
  { label: '单点登录', value: 'sso' },
  { label: '恢复码', value: 'backup_code' },
]

const tenantOptions = ref<{ label: string; value: number }[]>([])

async function fetchTenantOptions(keyword: string) {
  try {
    const res: any = await request.get('/admin/tenants', {
      params: { page: 1, page_size: 20, keyword, status: 'active' },
    })
    const list = res.data?.data?.list || res.data?.list || []
    tenantOptions.value = list.map((t: any) => ({
      label: `${t.name}（${t.code}）`,
      value: t.id,
    }))
  } catch { /* ignore */ }
}

onMounted(() => {
  fetchTenantOptions('')
  fetchData()
})

async function fetchData() {
  loading.value = true
  try {
    const params: Record<string, any> = {
      page: pagination.current,
      page_size: pagination.pageSize,
    }
    if (searchForm.tenant_id) params.tenant_id = searchForm.tenant_id
    if (searchForm.username) params.username = searchForm.username
    if (searchForm.ip_address) params.ip_address = searchForm.ip_address
    if (searchForm.success !== undefined) params.success = searchForm.success
    if (searchForm.login_method) params.login_method = searchForm.login_method
    if (searchForm.start_time) params.start_time = searchForm.start_time
    if (searchForm.end_time) params.end_time = searchForm.end_time

    const res = await request.get('/admin/security/tenant-login-history', { params })
    if (res.data?.code === 0) {
      list.value = res.data.data.list || []
      pagination.total = res.data.data.total || 0
    }
  } finally {
    loading.value = false
  }
}

function onPageChange(page: number) {
  pagination.current = page
  fetchData()
}

function onSearch() {
  pagination.current = 1
  fetchData()
}

function onReset() {
  searchForm.tenant_id = undefined
  searchForm.username = ''
  searchForm.ip_address = ''
  searchForm.success = undefined
  searchForm.login_method = ''
  searchForm.start_time = ''
  searchForm.end_time = ''
  pagination.current = 1
  fetchData()
}

function methodLabel(method: string) {
  const map: Record<string, string> = {
    password: '密码',
    totp: '双因素',
    sso: '单点登录',
    backup_code: '恢复码',
  }
  return map[method] || method
}

function methodColor(method: string) {
  const map: Record<string, string> = {
    password: 'blue',
    totp: 'green',
    sso: 'purple',
    backup_code: 'orange',
  }
  return map[method] || 'gray'
}

function onDateChange(dateString: string | undefined, type: 'start' | 'end') {
  if (type === 'start') {
    searchForm.start_time = dateString || ''
  } else {
    searchForm.end_time = dateString || ''
  }
}

const columns: TableColumnData[] = [
  { title: '时间', dataIndex: 'created_at', width: 180 },
  { title: '租户ID', dataIndex: 'tenant_id', width: 90 },
  {
    title: '用户',
    dataIndex: 'username',
    width: 160,
    render({ record }: any) {
      return h('span', [
        record.display_name || record.username,
        record.display_name ? h('span', { style: 'color: var(--ta-text-tertiary); margin-left: 4px' }, `(${record.username})`) : null,
      ])
    },
  },
  {
    title: '登录方式',
    dataIndex: 'login_method',
    width: 110,
    render({ record }: any) {
      return h(Tag, { color: methodColor(record.login_method), size: 'small' }, () => methodLabel(record.login_method))
    },
  },
  { title: 'IP 地址', dataIndex: 'ip_address', width: 150 },
  { title: '设备', dataIndex: 'user_agent', width: 200, ellipsis: true },
  {
    title: '状态',
    dataIndex: 'success',
    width: 80,
    render({ record }: any) {
      return h(Tag, { color: record.success ? 'green' : 'red', size: 'small' }, () => record.success ? '成功' : '失败')
    },
  },
  {
    title: '新设备',
    dataIndex: 'is_new_device',
    width: 80,
    render({ record }: any) {
      return record.is_new_device ? h(Tag, { color: 'orangered', size: 'small' }, () => '新设备') : '-'
    },
  },
  {
    title: '失败原因',
    dataIndex: 'fail_reason',
    width: 180,
    ellipsis: true,
    render({ record }: any) {
      return record.fail_reason || '-'
    },
  },
]
</script>

<template>
  <div class="page-table">
    <PageHeader title="租户登录历史" description="查看所有租户用户的登录记录" />

    <ACard :bordered="false" style="margin-bottom: 16px">
      <AForm :model="searchForm" layout="inline" @submit="onSearch">
        <AFormItem label="租户">
          <ASelect
            v-model="searchForm.tenant_id"
            :options="tenantOptions"
            placeholder="选择租户"
            allow-clear
            allow-search
            :filter-option="false"
            style="width: 220px"
            @search="fetchTenantOptions"
          />
        </AFormItem>
        <AFormItem label="用户名">
          <AInput v-model="searchForm.username" placeholder="搜索用户名" allow-clear style="width: 140px" />
        </AFormItem>
        <AFormItem label="IP 地址">
          <AInput v-model="searchForm.ip_address" placeholder="搜索 IP" allow-clear style="width: 140px" />
        </AFormItem>
        <AFormItem label="状态">
          <ASelect v-model="searchForm.success" :options="successOptions" placeholder="全部" allow-clear style="width: 100px" />
        </AFormItem>
        <AFormItem label="登录方式">
          <ASelect v-model="searchForm.login_method" :options="methodOptions" placeholder="全部" allow-clear style="width: 120px" />
        </AFormItem>
        <AFormItem label="开始日期">
          <ResponsiveDatePicker v-model="searchForm.start_time" style="width: 150px" @change="(v: any) => onDateChange(v, 'start')" />
        </AFormItem>
        <AFormItem label="结束日期">
          <ResponsiveDatePicker v-model="searchForm.end_time" style="width: 150px" @change="(v: any) => onDateChange(v, 'end')" />
        </AFormItem>
        <AFormItem>
          <ASpace>
            <AButton type="primary" html-type="submit">搜索</AButton>
            <AButton @click="onReset">重置</AButton>
          </ASpace>
        </AFormItem>
      </AForm>
    </ACard>

    <ACard :bordered="false">
      <ResponsiveTable
        :data="list"
        :columns="columns"
        :loading="loading"
        :bordered="false"
        :stripe="true"
        row-key="id"
        card-title-key="username"
        card-subtitle-key="ip_address"
        card-badge-key="success"
        :card-fields="['tenant_id', 'login_method', 'is_new_device', 'created_at', { key: 'fail_reason', full: true }]"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination
          v-model:current="pagination.current"
          v-model:page-size="pagination.pageSize"
          :total="pagination.total"
          :page-size-options="[10, 20, 50]"
          show-page-size
          @change="onPageChange"
          @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchData() }"
        />
      </div>
    </ACard>
  </div>
</template>
