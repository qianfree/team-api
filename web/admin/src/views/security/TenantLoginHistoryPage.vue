<script setup lang="ts">
import { ref, reactive, computed, onMounted, onActivated, h } from 'vue'
import { Tag } from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import FilterBar, { type FilterChip } from '@/components/FilterBar.vue'
import { FilterItem } from '@/components/filter-grid'
import request from '@/utils/request'
import { tr } from '@/i18n'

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
	date_range: [] as string[],
})

const successOptions = [
  { label: tr('channel.status.all'), value: undefined },
  { label: tr('security.loginCommon.success'), value: true },
  { label: tr('security.loginCommon.failed'), value: false },
]

const methodOptions = [
  { label: tr('channel.status.all'), value: '' },
  { label: tr('security.loginCommon.method.password'), value: 'password' },
  { label: tr('security.loginCommon.method.totp'), value: 'totp' },
  { label: tr('security.loginCommon.method.sso'), value: 'sso' },
  { label: tr('security.loginCommon.method.backup_code'), value: 'backup_code' },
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

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminTenantLoginHistory' })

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
    if (searchForm.date_range.length === 2) {
      params.start_time = searchForm.date_range[0]
      params.end_time = searchForm.date_range[1]
    }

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
  searchForm.date_range = []
  pagination.current = 1
  fetchData()
}

function methodLabel(method: string) {
  const map: Record<string, string> = {
    password: tr('security.loginCommon.method.password'),
    totp: tr('security.loginCommon.method.totp'),
    sso: tr('security.loginCommon.method.sso'),
    backup_code: tr('security.loginCommon.method.backup_code'),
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

// 已生效的筛选条件胶囊（grid 模式按 FilterItem name 关联：收起态可见的条件不出胶囊，移动端显示全部）
const filterChips = computed<FilterChip[]>(() => {
  const chips: FilterChip[] = []
  if (searchForm.tenant_id) {
    const opt = tenantOptions.value.find(o => o.value === searchForm.tenant_id)
    chips.push({
      key: 'tenant_id',
      label: tr('monitor.col.tenant'),
      value: opt?.label || `#${searchForm.tenant_id}`,
      onRemove: () => { searchForm.tenant_id = undefined; onSearch() },
    })
  }
  if (searchForm.username) {
    chips.push({
      key: 'username',
      label: tr('security.loginCommon.usernamePrefix'),
      value: searchForm.username,
      onRemove: () => { searchForm.username = ''; onSearch() },
    })
  }
  if (searchForm.ip_address) {
    chips.push({
      key: 'ip_address',
      label: 'IP',
      value: searchForm.ip_address,
      onRemove: () => { searchForm.ip_address = ''; onSearch() },
    })
  }
  if (searchForm.success !== undefined) {
    chips.push({
      key: 'success',
      label: tr('monitor.col.status'),
      value: searchForm.success ? tr('security.loginCommon.success') : tr('security.loginCommon.failed'),
      onRemove: () => { searchForm.success = undefined; onSearch() },
    })
  }
  if (searchForm.login_method) {
    const opt = methodOptions.find(o => o.value === searchForm.login_method)
    chips.push({
      key: 'login_method',
      label: tr('security.loginCommon.colMethod'),
      value: opt?.label || searchForm.login_method,
      onRemove: () => { searchForm.login_method = ''; onSearch() },
    })
  }
  return chips
})

// 移动端抽屉草稿：打开时快照，取消或点击外部时回滚
function snapshotFilters() {
  return {
    tenantId: searchForm.tenant_id, username: searchForm.username, ip: searchForm.ip_address,
    success: searchForm.success, method: searchForm.login_method,
  }
}
function restoreFilters(s: ReturnType<typeof snapshotFilters>) {
  searchForm.tenant_id = s.tenantId
  searchForm.username = s.username
  searchForm.ip_address = s.ip
  searchForm.success = s.success
  searchForm.login_method = s.method
}

const columns: TableColumnData[] = [
  { title: tr('monitor.col.time'), dataIndex: 'created_at', width: 180 },
  { title: tr('security.tenantLoginHistory.colTenantId'), dataIndex: 'tenant_id', width: 90 },
  {
    title: tr('tenant.tx.colUser'),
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
    title: tr('security.loginCommon.colMethod'),
    dataIndex: 'login_method',
    width: 110,
    render({ record }: any) {
      return h(Tag, { color: methodColor(record.login_method), size: 'small' }, () => methodLabel(record.login_method))
    },
  },
  { title: tr('security.loginCommon.colIp'), dataIndex: 'ip_address', width: 150 },
  { title: tr('security.loginCommon.colDevice'), dataIndex: 'user_agent', width: 200, ellipsis: true },
  {
    title: tr('monitor.col.status'),
    dataIndex: 'success',
    width: 80,
    render({ record }: any) {
      return h(Tag, { color: record.success ? 'green' : 'red', size: 'small' }, () => record.success ? tr('security.loginCommon.success') : tr('security.loginCommon.failed'))
    },
  },
  {
    title: tr('security.loginCommon.newDevice'),
    dataIndex: 'is_new_device',
    width: 80,
    render({ record }: any) {
      return record.is_new_device ? h(Tag, { color: 'orangered', size: 'small' }, () => tr('security.loginCommon.newDevice')) : '-'
    },
  },
  {
    title: tr('security.loginCommon.colFailReason'),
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
    <PageHeader :title="$t('route.tenantLoginHistory')" :description="$t('security.tenantLoginHistory.desc')" />

    <ACard :bordered="false" style="margin-bottom: 16px" :body-style="{ padding: '12px 16px' }">
      <FilterBar
        layout="grid"
        storage-key="admin-tenant-login-history"
        :chips="filterChips"
        :loading="loading"
        :snapshot="snapshotFilters"
        :restore="restoreFilters"
        @search="onSearch"
        @reset="onReset"
      >
        <!-- 统一栅格：时间/租户/用户名/状态为高频（primary），登录方式与 IP 跟随补满收起行 -->
        <template #default="{ apply }">
          <FilterItem :span="2" primary name="time">
            <ResponsiveRangePicker
              v-model="searchForm.date_range"
              format="YYYY-MM-DD"
              :placeholder="[$t('layout.range.startDate'), $t('layout.range.endDate')]"
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix">{{ $t('monitor.col.time') }}</span>
              </template>
            </ResponsiveRangePicker>
          </FilterItem>

          <FilterItem primary name="tenant_id" :mobile-span="2">
            <ASelect
              v-model="searchForm.tenant_id"
              :options="tenantOptions"
              :placeholder="$t('channel.status.all')"
              allow-clear
              allow-search
              :filter-option="false"
              @search="fetchTenantOptions"
              @change="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': searchForm.tenant_id !== undefined }">{{ $t('monitor.col.tenant') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem primary name="username" :mobile-span="2">
            <AInput
              v-model="searchForm.username"
              :placeholder="$t('security.loginCommon.usernamePlaceholder')"
              allow-clear
              @keydown.enter="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!searchForm.username }">{{ $t('security.loginCommon.usernamePrefix') }}</span>
              </template>
            </AInput>
          </FilterItem>

          <FilterItem primary name="success">
            <ASelect
              v-model="searchForm.success"
              :options="successOptions"
              :placeholder="$t('channel.status.all')"
              allow-clear
              @change="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': searchForm.success !== undefined }">{{ $t('monitor.col.status') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem name="login_method">
            <ASelect
              v-model="searchForm.login_method"
              :options="methodOptions"
              :placeholder="$t('channel.status.all')"
              allow-clear
              @change="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!searchForm.login_method }">{{ $t('security.loginCommon.methodPrefix') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem name="ip_address">
            <AInput
              v-model="searchForm.ip_address"
              :placeholder="$t('security.loginCommon.ipPlaceholder')"
              allow-clear
              @keydown.enter="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!searchForm.ip_address }">IP</span>
              </template>
            </AInput>
          </FilterItem>
        </template>
      </FilterBar>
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

<style scoped>
/* 筛选区已由 FilterBar layout="grid" 统一栅格接管 */
</style>
