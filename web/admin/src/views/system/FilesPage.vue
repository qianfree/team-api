<script setup lang="ts">
import { ref, reactive, computed, onMounted, onActivated, onUnmounted, h } from 'vue'
import { useRoute } from 'vue-router'
import { Tag, Button, Modal, Message, Checkbox, Space } from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import {
  IconFile, IconImage, IconArchive, IconStorage, IconSettings, IconExport,
} from '@arco-design/web-vue/es/icon'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import FilterBar, { type FilterChip } from '@/components/FilterBar.vue'
import { FilterItem } from '@/components/filter-grid'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { hasPermission } from '@/utils/permission'

// ============================================================
// Helpers
// ============================================================
function formatNumber(val: any) {
  const n = Number(val)
  if (!n && n !== 0) return '0'
  return n.toLocaleString()
}

function formatBytes(val: any) {
  const n = Number(val)
  if (!n || n < 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  let i = 0
  let size = n
  while (size >= 1024 && i < units.length - 1) {
    size /= 1024
    i++
  }
  return `${size.toFixed(i === 0 ? 0 : 2)} ${units[i]}`
}

const CATEGORY_META: Record<string, { label: string; color: string }> = {
  image: { label: tr('system.files.catImage'), color: 'arcoblue' },
  export: { label: tr('system.files.catExport'), color: 'orange' },
  other: { label: tr('system.files.catOther'), color: 'gray' },
}

// ============================================================
// Stats (KPI)
// ============================================================
const statsLoading = ref(false)
const stats = ref<any>({ total_count: 0, total_bytes: 0, by_category: [], by_provider: [], top_tenants: [] })

function categoryStat(cat: string) {
  return (stats.value.by_category || []).find((c: any) => c.category === cat) || { count: 0, bytes: 0 }
}

const metricCards = computed(() => [
  {
    label: tr('system.files.filesTotal'), value: formatNumber(stats.value.total_count),
    icon: IconFile, gradient: 'linear-gradient(135deg,#6366f1,#8b5cf6)',
  },
  {
    label: tr('system.files.totalSize'), value: formatBytes(stats.value.total_bytes),
    icon: IconStorage, gradient: 'linear-gradient(135deg,#0ea5e9,#22d3ee)',
  },
  {
    label: tr('system.files.aiImages'), value: `${formatNumber(categoryStat('image').count)} · ${formatBytes(categoryStat('image').bytes)}`,
    icon: IconImage, gradient: 'linear-gradient(135deg,#10b981,#34d399)',
  },
  {
    label: tr('system.files.exportFiles'), value: `${formatNumber(categoryStat('export').count)} · ${formatBytes(categoryStat('export').bytes)}`,
    icon: IconArchive, gradient: 'linear-gradient(135deg,#f59e0b,#fbbf24)',
  },
])

async function fetchStats() {
  statsLoading.value = true
  try {
    const res: any = await request.get('/admin/files/stats', { params: { top_n: 10 } })
    stats.value = res.data?.data || stats.value
  } catch {
    // interceptor already toasts
  } finally {
    statsLoading.value = false
  }
}

// ============================================================
// File list
// ============================================================
const loading = ref(false)
const data = ref<any[]>([])
const pagination = reactive({
  current: 1, pageSize: 20, total: 0, showPageSize: true, pageSizeOptions: [10, 20, 50],
})
const filter = reactive({
	tenant_id: undefined as number | undefined,
	user_id: undefined as number | undefined,
	provider: '',
	category: '',
	keyword: '',
	date_range: [] as string[],
})

const providerOptions = [
  { label: tr('system.files.allProviders'), value: '' },
  { label: 'AWS S3', value: 's3' },
  { label: 'MinIO', value: 'minio' },
  { label: 'Cloudflare R2', value: 'r2' },
  { label: tr('system.files.providerOss'), value: 'oss' },
  { label: tr('system.files.providerCos'), value: 'cos' },
]
const categoryOptions = [
  { label: tr('system.files.allCategories'), value: '' },
  { label: tr('system.files.catImage'), value: 'image' },
  { label: tr('system.files.catExport'), value: 'export' },
  { label: tr('system.files.catOther'), value: 'other' },
]

const columns: TableColumnData[] = [
  { title: 'ID', dataIndex: 'id', width: 70 },
  { title: tr('monitor.col.tenant'), dataIndex: 'tenant_id', width: 80 },
  { title: tr('system.files.colUploader'), dataIndex: 'user_id', width: 80 },
  { title: tr('system.files.colFileName'), dataIndex: 'original_name', ellipsis: true, tooltip: true, minWidth: 180 },
  {
    title: tr('system.files.colCategory'), dataIndex: 'category', width: 80,
    render({ record }) {
      const m = CATEGORY_META[record.category] || CATEGORY_META.other
      return h(Tag, { color: m.color, size: 'small' }, () => m.label)
    },
  },
  { title: 'MIME', dataIndex: 'mime_type', width: 140, ellipsis: true },
  {
    title: tr('system.files.colSize'), dataIndex: 'size', width: 100,
    render({ record }) { return formatBytes(record.size) },
  },
  { title: tr('system.files.colProvider'), dataIndex: 'storage_provider', width: 90 },
  { title: tr('system.common.colCreatedAt'), dataIndex: 'created_at', width: 170 },
  {
    title: tr('monitor.col.actions'), dataIndex: 'actions', width: 130, fixed: 'right',
    render({ record }) {
      const first = isImage(record)
        ? h(Button, { size: 'mini', type: 'text', onClick: () => openPreview(record) }, () => tr('system.files.preview'))
        : h(Button, { size: 'mini', type: 'text', onClick: () => downloadOriginal(record) }, () => tr('system.files.download'))
      const nodes = [
        first,
        // 删除为破坏性操作，按 file:delete 权限渲染（super_admin 直接放行）。
        hasPermission('file:delete')
          ? h(Button, { size: 'mini', type: 'text', status: 'danger', onClick: () => deleteFile(record) }, () => tr('monitor.action.del'))
          : null,
      ].filter(Boolean)
      return h('div', { style: 'display:flex;gap:4px' }, nodes)
    },
  },
]

async function fetchList() {
  loading.value = true
  try {
    const params: Record<string, any> = {
      page: pagination.current,
      page_size: pagination.pageSize,
    }
    if (filter.tenant_id) params.tenant_id = filter.tenant_id
    if (filter.user_id) params.user_id = filter.user_id
    if (filter.provider) params.provider = filter.provider
    if (filter.category) params.category = filter.category
    if (filter.keyword) params.keyword = filter.keyword.trim()
    if (filter.date_range.length === 2) {
      params.start_date = filter.date_range[0]
      params.end_date = filter.date_range[1]
    }
    const res: any = await request.get('/admin/files', { params })
    const raw = res.data?.data
    data.value = (raw?.list || []).filter(Boolean)
    pagination.total = Number(raw?.total) || 0
  } catch {
    data.value = []
    pagination.total = 0
  } finally {
    loading.value = false
  }
}

function search() {
  pagination.current = 1
  fetchList()
}

function resetFilter() {
  filter.tenant_id = undefined
  filter.user_id = undefined
  filter.provider = ''
  filter.category = ''
  filter.keyword = ''
  filter.date_range = []
  search()
}

// 已生效的筛选条件胶囊（grid 模式按 FilterItem name 关联：收起态可见的条件不出胶囊，移动端显示全部）
const filterChips = computed<FilterChip[]>(() => {
  const chips: FilterChip[] = []
  if (filter.tenant_id) {
    chips.push({
      key: 'tenant_id',
      label: tr('system.files.chipTenantId'),
      value: filter.tenant_id,
      onRemove: () => { filter.tenant_id = ''; search() },
    })
  }
  if (filter.user_id) {
    chips.push({
      key: 'user_id',
      label: tr('system.files.chipUploaderId'),
      value: filter.user_id,
      onRemove: () => { filter.user_id = ''; search() },
    })
  }
  if (filter.provider) {
    const opt = providerOptions.find(o => o.value === filter.provider)
    chips.push({
      key: 'provider',
      label: tr('system.files.colProvider'),
      value: opt?.label || filter.provider,
      onRemove: () => { filter.provider = ''; search() },
    })
  }
  if (filter.category) {
    const opt = categoryOptions.find(o => o.value === filter.category)
    chips.push({
      key: 'category',
      label: tr('system.files.colCategory'),
      value: opt?.label || filter.category,
      onRemove: () => { filter.category = ''; search() },
    })
  }
  if (filter.keyword.trim()) {
    chips.push({
      key: 'keyword',
      label: tr('system.files.chipKeyword'),
      value: filter.keyword.trim(),
      onRemove: () => { filter.keyword = ''; search() },
    })
  }
  return chips
})

// 移动端抽屉草稿：打开时快照，取消或点击外部时回滚（date_range 单独拷贝，避免浅拷贝共用引用）
function snapshotFilters() {
  return { ...filter, date_range: [...filter.date_range] }
}
function restoreFilters(s: ReturnType<typeof snapshotFilters>) {
  Object.assign(filter, s)
}

// ============================================================
// 预览 / 下载
// ============================================================
const previewVisible = ref(false)
const previewLoading = ref(false)
const previewRecord = ref<any>(null)
const previewThumbUrl = ref('')
const previewError = ref(false)
// local 存储模式下预览图需转为 ObjectURL（serve 端点走 Auth header，不能直接 <img src>），
// 该 ObjectURL 需手动释放避免内存泄漏。
const previewObjectURL = ref('')
function revokePreviewURL() {
  if (previewObjectURL.value) {
    URL.revokeObjectURL(previewObjectURL.value)
    previewObjectURL.value = ''
  }
}
onUnmounted(revokePreviewURL)
// 判断下载 URL 是否为可直接访问的 http(s) 链接（OSS 预签名）；否则是 local serve 相对路径，
// 需用 axios blob 请求（携带 Authorization header）再转 ObjectURL。
function isDirectURL(url: string) {
  return /^https?:\/\//i.test(url) || url.startsWith('//')
}
async function fetchServeBlob(url: string): Promise<Blob> {
  const res: any = await request.get(url, { responseType: 'blob', timeout: 300000 })
  return res.data instanceof Blob ? res.data : new Blob([res.data])
}

function isImage(record: any) {
  return record?.category === 'image' || String(record?.mime_type || '').startsWith('image/')
}

// 预览图片：弹窗内展示服务端缩略图（小图，加载快），原图仅在点「下载原图」时请求。
async function openPreview(record: any) {
  previewRecord.value = record
  revokePreviewURL()
  previewThumbUrl.value = ''
  previewError.value = false
  previewVisible.value = true
  previewLoading.value = true
  try {
    const res: any = await request.get(`/admin/files/${record.id}/download`, {
      params: { variant: 'thumb', width: 600 },
    })
    const url = res.data?.data?.url || ''
    if (!url) {
      Message.warning(tr('system.files.previewNoUrl'))
      return
    }
    if (isDirectURL(url)) {
      // OSS 预签名 URL，可直接 <img src>
      previewThumbUrl.value = url
    } else {
      // local serve 相对 URL，取 blob 转 ObjectURL
      const blob = await fetchServeBlob(url)
      const objURL = URL.createObjectURL(blob)
      previewObjectURL.value = objURL
      previewThumbUrl.value = objURL
    }
  } catch {
    // interceptor toasts
  } finally {
    previewLoading.value = false
  }
}

// 下载/打开原图：OSS 走预签名 URL 新标签打开；local 走 serve 端点 blob 下载（携带 Auth header）。
async function downloadOriginal(record: any) {
  if (!record) return
  try {
    const res: any = await request.get(`/admin/files/${record.id}/download`)
    const url = res.data?.data?.url
    if (!url) {
      Message.warning(tr('system.files.downloadNoUrl'))
      return
    }
    if (isDirectURL(url)) {
      window.open(url, '_blank')
      return
    }
    // local serve 相对 URL：blob 下载
    const blob = await fetchServeBlob(url)
    const objURL = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = objURL
    a.download = record.original_name || `file_${record.id}`
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(objURL)
  } catch {
    // interceptor toasts
  }
}

function deleteFile(record: any) {
  Modal.confirm({
    title: tr('system.files.deleteTitle'),
    content: tr('system.files.deleteContent', { name: record.original_name || record.id }),
    okText: tr('monitor.action.del'), cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.delete(`/admin/files/${record.id}`)
        Message.success(tr('system.common.deleted'))
        fetchList()
        fetchStats()
      } catch {}
    },
  })
}

// ============================================================
// Retention settings + manual cleanup
// ============================================================
const retentionLoading = ref(false)
const retentionSaving = ref(false)
const cleanupLoading = ref(false)
const retentionEnabled = ref(true)
const imageRetentionDays = ref<number>(0)
const jsArtifactRetentionDays = ref<number>(0)

async function fetchRetention() {
  retentionLoading.value = true
  try {
    const res: any = await request.get('/admin/settings/data_governance')
    const list = res.data?.data?.list || []
    for (const item of list) {
      if (item.key === 'file_image_retention_days') imageRetentionDays.value = Number(item.value ?? item.default ?? 0)
      if (item.key === 'js_artifact_retention_days') jsArtifactRetentionDays.value = Number(item.value ?? item.default ?? 0)
      if (item.key === 'file_retention_enabled') retentionEnabled.value = String(item.value ?? item.default) === 'true'
    }
  } catch {
  } finally {
    retentionLoading.value = false
  }
}

async function saveRetention() {
  retentionSaving.value = true
  try {
    await request.put('/admin/settings/data_governance', {
      settings: {
        file_image_retention_days: String(imageRetentionDays.value ?? 0),
        js_artifact_retention_days: String(jsArtifactRetentionDays.value ?? 0),
        file_retention_enabled: String(retentionEnabled.value),
      },
    })
    Message.success(tr('system.files.policySavedMsg'))
  } catch {
  } finally {
    retentionSaving.value = false
  }
}

function manualCleanup() {
  Modal.confirm({
    title: tr('system.files.cleanupBtn'),
    content: tr('system.files.cleanupContent'),
    okText: tr('system.files.cleanupOk'), cancelText: tr('common.action.cancel'),
    onOk: async () => {
      cleanupLoading.value = true
      try {
        const res: any = await request.post('/admin/files/cleanup')
        const r = res.data?.data || {}
        Message.success(tr('system.files.cleanupDoneMsg', { exports: r.exports_deleted || 0, images: r.images_deleted || 0 }))
        fetchList()
        fetchStats()
      } catch {
      } finally {
        cleanupLoading.value = false
      }
    },
  })
}

// ============================================================
// 数据导出触发
// ============================================================
const exportVisible = ref(false)
const exportLoading = ref(false)
const exportForm = reactive<{ tenant_id: number | undefined; scopes: string[] }>({
  tenant_id: undefined,
  scopes: ['members', 'usage', 'billing', 'logs'],
})

const SCOPE_OPTIONS = [
  { label: tr('system.files.scopeMembers'), value: 'members' },
  { label: tr('system.files.scopeUsage'), value: 'usage' },
  { label: tr('system.files.scopeBilling'), value: 'billing' },
  { label: tr('system.files.scopeLogs'), value: 'logs' },
]

function openExportDialog() {
  exportForm.tenant_id = undefined
  exportForm.scopes = ['members', 'usage', 'billing', 'logs']
  exportVisible.value = true
}

async function submitExport() {
  if (!exportForm.tenant_id || exportForm.tenant_id <= 0) {
    Message.warning(tr('system.files.tenantRequired'))
    return
  }
  if (exportForm.scopes.length === 0) {
    Message.warning(tr('system.files.scopeRequired'))
    return
  }
  exportLoading.value = true
  try {
    const res: any = await request.post('/admin/data-governance/export', {
      tenant_id: exportForm.tenant_id,
      scopes: exportForm.scopes,
    })
    const taskID = res.data?.data?.task_id
    Message.success(tr('system.files.exportCreatedMsg', { id: taskID }))
    exportVisible.value = false
  } catch {
    // interceptor toasts
  } finally {
    exportLoading.value = false
  }
}

// 组件名与路由名一致：keep-alive 按名字缓存本页（AdminLayout 的 include 由路由 meta 派生）
defineOptions({ name: 'AdminFiles' })

// keep-alive 返回本页时静默刷新：保留筛选/分页/排序，只重拉数据；
// 首次激活紧跟 onMounted（其中已拉取过），跳过避免双拉
let skipFirstActivate = true
onActivated(() => {
  if (skipFirstActivate) {
    skipFirstActivate = false
    return
  }
  fetchStats()
  fetchList()
})

onMounted(() => {
  const route = useRoute()
  if (route.query.user_id) {
    filter.user_id = String(route.query.user_id)
  }
  fetchStats()
  fetchList()
  // 保留策略读的是系统设置接口（system:view/system:edit 权限域），
  // 页面本身只要求 file:view —— 无权限时不请求，避免进页面就弹 403
  if (hasPermission('system:edit')) fetchRetention()
})
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.files')" :description="$t('system.files.desc')">
      <template #actions>
        <APopover v-if="hasPermission('system:edit')" trigger="click" position="br">
          <AButton>
            <template #icon><IconSettings /></template>
            {{ $t('system.files.retention') }}
          </AButton>
          <template #content>
            <div class="retention-pop">
              <div class="retention-pop__row">
                <span>{{ $t('system.files.retentionEnable') }}</span>
                <ASwitch v-model="retentionEnabled" :loading="retentionLoading" />
              </div>
              <div class="retention-pop__label">{{ $t('system.files.labelImageDays') }}</div>
              <AInputNumber v-model="imageRetentionDays" :min="0" :max="3650" style="width:100%" :placeholder="$t('system.files.placeholderZero')" />
              <div class="retention-pop__hint">{{ $t('system.files.imageDaysHint') }}</div>
              <div class="retention-pop__label">{{ $t('system.files.labelJsDays') }}</div>
              <AInputNumber v-model="jsArtifactRetentionDays" :min="0" :max="3650" style="width:100%" :placeholder="$t('system.files.placeholderZero')" />
              <div class="retention-pop__hint">{{ $t('system.files.jsDaysHint') }}</div>
              <AButton type="primary" long :loading="retentionSaving" @click="saveRetention">{{ $t('system.files.savePolicy') }}</AButton>
            </div>
          </template>
        </APopover>
        <AButton v-if="hasPermission('file:cleanup')" :loading="cleanupLoading" @click="manualCleanup">{{ $t('system.files.cleanupBtn') }}</AButton>
        <AButton v-if="hasPermission('system:edit')" type="primary" @click="openExportDialog">
          <template #icon><IconExport /></template>
          {{ $t('system.files.exportBtn') }}
        </AButton>
      </template>
    </PageHeader>

    <!-- 顶部统计条（紧凑单行） -->
    <ASpin :loading="statsLoading" style="display:block">
      <div class="stat-strip mb-4">
        <div v-for="(stat, idx) in metricCards" :key="idx" class="stat-strip__item">
          <div class="stat-strip__icon" :style="{ background: stat.gradient }">
            <component :is="stat.icon" :size="16" style="color:#fff" />
          </div>
          <div class="stat-strip__text">
            <div class="stat-strip__label">{{ stat.label }}</div>
            <div class="stat-strip__value">{{ stat.value }}</div>
          </div>
        </div>
      </div>
    </ASpin>

    <!-- 列表 -->
    <ACard :bordered="false">
      <FilterBar
        layout="grid"
        storage-key="admin-files"
        class="mb-4"
        :chips="filterChips"
        :loading="loading"
        :snapshot="snapshotFilters"
        :restore="restoreFilters"
        @search="search"
        @reset="resetFilter"
      >
        <!-- 统一栅格：关键词/时间/分类为高频（primary），供应商与精确 ID 跟随补满收起行 -->
        <template #default="{ apply }">
          <FilterItem primary name="keyword" :mobile-span="2">
            <AInput
              v-model="filter.keyword"
              :placeholder="$t('system.files.keywordPlaceholder')"
              allow-clear
              @keydown.enter="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filter.keyword.trim() }">{{ $t('system.files.prefixKeyword') }}</span>
              </template>
            </AInput>
          </FilterItem>

          <FilterItem :span="2" primary name="time">
            <ResponsiveRangePicker
              v-model="filter.date_range"
              format="YYYY-MM-DD"
              :placeholder="[$t('layout.range.startDate'), $t('layout.range.endDate')]"
              @change="apply"
            >
              <template #prefix>
                <span class="fb-prefix">{{ $t('monitor.col.time') }}</span>
              </template>
            </ResponsiveRangePicker>
          </FilterItem>

          <FilterItem primary name="category">
            <ASelect
              v-model="filter.category"
              :options="categoryOptions"
              :placeholder="$t('channel.status.all')"
              allow-clear
              @change="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filter.category }">{{ $t('system.files.prefixCategory') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem name="provider">
            <ASelect
              v-model="filter.provider"
              :options="providerOptions"
              :placeholder="$t('channel.status.all')"
              allow-clear
              @change="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filter.provider }">{{ $t('system.files.prefixStorage') }}</span>
              </template>
            </ASelect>
          </FilterItem>

          <FilterItem name="tenant_id">
            <AInputNumber
              v-model="filter.tenant_id"
              :placeholder="$t('channel.list.idPlaceholder')"
              :min="1"
              hide-button
              allow-clear
              @keydown.enter="apply"
              @change="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filter.tenant_id }">{{ $t('monitor.col.tenant') }}</span>
              </template>
            </AInputNumber>
          </FilterItem>

          <FilterItem name="user_id">
            <AInputNumber
              v-model="filter.user_id"
              :placeholder="$t('channel.list.idPlaceholder')"
              :min="1"
              hide-button
              allow-clear
              @keydown.enter="apply"
              @change="apply"
              @clear="apply"
            >
              <template #prefix>
                <span class="fb-prefix" :class="{ 'fb-prefix--active': !!filter.user_id }">{{ $t('system.files.prefixUploader') }}</span>
              </template>
            </AInputNumber>
          </FilterItem>
        </template>
      </FilterBar>

      <ResponsiveTable
        :columns="columns" :data="data" :loading="loading"
        :scroll="{ x: 1200 }" :bordered="false" :stripe="true" size="small"
        row-key="id"
        card-title-key="original_name"
        card-subtitle-key="size"
        card-badge-key="category"
        :card-fields="['tenant_id', 'user_id', 'mime_type', 'storage_provider', 'created_at']"
      />
      <div class="table-footer">
        <TableStats :total="pagination.total" />
        <APagination
          v-model:current="pagination.current"
          v-model:page-size="pagination.pageSize"
          :total="pagination.total"
          :page-size-options="pagination.pageSizeOptions"
          show-page-size
          @change="fetchList"
          @page-size-change="(s: number) => { pagination.pageSize = s; pagination.current = 1; fetchList() }"
        />
      </div>
    </ACard>

    <!-- 图片预览弹窗：展示缩略图，下载才取原图 -->
    <AModal
      v-model:visible="previewVisible"
      :title="$t('system.files.previewModalTitle')"
      :footer="false"
      :width="720"
      :body-style="{ padding: '16px' }"
    >
      <ASpin :loading="previewLoading" style="display:block">
        <div class="preview-box">
          <img v-if="previewThumbUrl && !previewError" :src="previewThumbUrl" class="preview-img" :alt="$t('system.files.preview')" @error="previewError = true" />
          <div v-else-if="previewThumbUrl && previewError" class="preview-error">
            <div class="preview-error__icon">😕</div>
            <div class="preview-error__text">{{ $t('system.files.previewFailed') }}</div>
          </div>
          <div v-else class="preview-empty">{{ $t('system.files.previewEmpty') }}</div>
        </div>
      </ASpin>
      <div v-if="previewRecord" class="preview-meta">
        <div class="preview-name" :title="previewRecord.original_name">{{ previewRecord.original_name }}</div>
        <div class="preview-sub">{{ formatBytes(previewRecord.size) }} · {{ previewRecord.mime_type }}</div>
      </div>
      <div class="preview-actions">
        <AButton @click="previewVisible = false">{{ $t('system.common.close') }}</AButton>
        <AButton type="primary" @click="downloadOriginal(previewRecord)">{{ $t('system.files.downloadOriginalBtn') }}</AButton>
      </div>
    </AModal>

    <!-- 数据导出弹窗 -->
    <AModal
      v-model:visible="exportVisible"
      :title="$t('system.files.exportBtn')"
      :ok-text="exportLoading ? $t('system.files.exportCreating') : $t('system.files.exportStart')"
      :ok-loading="exportLoading"
      @ok="submitExport"
      @cancel="exportVisible = false"
    >
      <AForm :model="exportForm" layout="vertical">
        <AFormItem :label="$t('system.files.labelTenantId')" required>
          <AInputNumber
            v-model="exportForm.tenant_id"
            :min="1"
            :placeholder="$t('system.files.tenantIdPlaceholder')"
            style="width:100%"
          />
        </AFormItem>
        <AFormItem :label="$t('system.files.labelScopes')" required>
          <Checkbox.Group v-model="exportForm.scopes">
            <Space direction="vertical">
              <Checkbox v-for="opt in SCOPE_OPTIONS" :key="opt.value" :value="opt.value">
                {{ opt.label }}
              </Checkbox>
            </Space>
          </Checkbox.Group>
        </AFormItem>
      </AForm>
      <div class="export-hint">
        {{ $t('system.files.exportHint') }}
      </div>
    </AModal>
  </div>
</template>

<style scoped>
.stat-strip {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  background: var(--color-bg-2);
  border: 1px solid var(--color-border-2);
  border-radius: 8px;
  padding: 12px 16px;
}
.stat-strip__item {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: 1 1 0;
  min-width: 160px;
}
.stat-strip__item + .stat-strip__item {
  border-left: 1px solid var(--color-border-2);
  padding-left: 16px;
}
.stat-strip__icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: 8px;
  flex-shrink: 0;
}
.stat-strip__text {
  min-width: 0;
}
.stat-strip__label {
  font-size: 12px;
  color: var(--color-text-3);
  line-height: 1.2;
}
.stat-strip__value {
  font-size: 17px;
  font-weight: 700;
  color: var(--color-text-1);
  letter-spacing: -0.01em;
  line-height: 1.3;
  white-space: nowrap;
}
.table-footer {
  display: flex;
  justify-content: flex-end;
}
.retention-pop {
  width: 260px;
}
.retention-pop__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 14px;
}
.retention-pop__label {
  font-size: 13px;
  color: var(--color-text-2);
  margin-bottom: 8px;
}
.retention-pop__hint {
  color: var(--color-text-3);
  font-size: 12px;
  margin: 6px 0 14px;
}
.preview-box {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 240px;
  max-height: 60vh;
  background: var(--color-fill-2);
  border-radius: 8px;
  overflow: auto;
}
.preview-img {
  max-width: 100%;
  max-height: 60vh;
  object-fit: contain;
  display: block;
}
.preview-error {
  text-align: center;
  padding: 40px 16px;
}
.preview-error__icon {
  font-size: 32px;
  margin-bottom: 8px;
}
.preview-error__text {
  color: var(--color-text-3);
  font-size: 13px;
}
.preview-empty {
  color: var(--color-text-3);
  font-size: 13px;
}
.preview-meta {
  margin-top: 12px;
}
.preview-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text-1);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.preview-sub {
  font-size: 12px;
  color: var(--color-text-3);
  margin-top: 2px;
}
.preview-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 16px;
}
.export-hint {
  font-size: 12px;
  color: var(--color-text-3);
  margin-top: 8px;
  padding: 8px 12px;
  background: var(--color-fill-2);
  border-radius: 6px;
  line-height: 1.5;
}
</style>
