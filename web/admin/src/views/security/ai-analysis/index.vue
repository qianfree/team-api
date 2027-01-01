<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, h } from 'vue'
import {
  Tag, Button, Space, Popconfirm, Tooltip, Progress,
} from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import { IconSettings } from '@arco-design/web-vue/es/icon'
import PageHeader from '@/components/PageHeader.vue'
import TableStats from '@/components/TableStats.vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import ResponsiveRangePicker from '@/components/ResponsiveRangePicker.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { hasPermission } from '@/utils/permission'
import { useTenantOptions } from '@/composables/useTenantOptions'
import AnalyzeModal from './AnalyzeModal.vue'
import ReportDetailDrawer from './ReportDetailDrawer.vue'
import ConfigDrawer from './ConfigDrawer.vue'

// AI请求分析页面入口：筛选 + 报告/任务双 Tab + 弹层协调。
// 弹层组件内聚各自逻辑（发起分析 / 报告详情 / 分析配置），本文件只管列表与状态。
//
// 权限：页面挂在 ai_analysis:view 下；发起分析/删除按 analyze、分析配置按 config。

const canAnalyze = computed(() => hasPermission('ai_analysis:analyze'))
const canConfig = computed(() => hasPermission('ai_analysis:config'))

// ── 标签映射 ────────────────────────────────────────────────────────────────

const riskLabel: Record<string, string> = {
  high: tr('security.aiAnalysis.risk.high'), medium: tr('security.aiAnalysis.risk.medium'), low: tr('security.aiAnalysis.risk.low'), clean: tr('security.aiAnalysis.risk.clean'), unknown: tr('security.aiAnalysis.risk.unknown'),
}
const riskColor: Record<string, string> = {
  high: 'red', medium: 'orange', low: 'arcoblue', clean: 'green', unknown: 'gray',
}
const sourceLabel: Record<string, string> = { manual: tr('security.aiAnalysis.source.manual'), patrol: tr('security.aiAnalysis.source.patrol') }
const jobStatusLabel: Record<string, string> = {
  pending: tr('security.aiAnalysis.jobStatus.pending'), running: tr('security.aiAnalysis.jobStatus.running'), completed: tr('security.aiAnalysis.jobStatus.completed'), failed: tr('security.aiAnalysis.jobStatus.failed'),
}
const jobStatusColor: Record<string, string> = {
  pending: 'arcoblue', running: 'orange', completed: 'green', failed: 'red',
}

// 后端时间为 Asia/Shanghai 墙钟字符串，截取前 19 位统一展示（避免浏览器时区二次换算）
function fmtTime(s?: string | null): string {
  if (!s) return '-'
  return String(s).replace('T', ' ').slice(0, 19)
}

// ── 弹层状态 ────────────────────────────────────────────────────────────────

const analyzeVisible = ref(false)
const configVisible = ref(false)
const detailReportId = ref<number | null>(null)
const detailVisible = ref(false)

function openDetail(id: number) {
  detailReportId.value = id
  detailVisible.value = true
}

// ── 报告列表 ────────────────────────────────────────────────────────────────

const activeTab = ref<'reports' | 'jobs'>('reports')
const reports = ref<any[]>([])
const reportLoading = ref(false)
const reportPage = ref(1)
const reportPageSize = ref(20)
const reportTotal = ref(0)

const { tenantOptions, fetchTenantOptions, handleTenantSearch } = useTenantOptions()

const reportFilter = ref({
  tenant_id: undefined as number | undefined,
  source: '',
  risk_level: '',
  start_date: '',
  end_date: '',
})

const riskOptions = [
  { label: tr('security.aiAnalysis.allRisk'), value: '' },
  { label: tr('security.aiAnalysis.risk.high'), value: 'high' },
  { label: tr('security.aiAnalysis.risk.medium'), value: 'medium' },
  { label: tr('security.aiAnalysis.risk.low'), value: 'low' },
  { label: tr('security.aiAnalysis.risk.clean'), value: 'clean' },
]
const sourceOptions = [
  { label: tr('security.aiAnalysis.allSource'), value: '' },
  { label: tr('security.aiAnalysis.source.manual'), value: 'manual' },
  { label: tr('security.aiAnalysis.source.patrol'), value: 'patrol' },
]

async function fetchReports() {
  reportLoading.value = true
  try {
    const params: Record<string, any> = {
      page: reportPage.value, page_size: reportPageSize.value,
    }
    if (reportFilter.value.tenant_id) params.tenant_id = reportFilter.value.tenant_id
    if (reportFilter.value.source) params.source = reportFilter.value.source
    if (reportFilter.value.risk_level) params.risk_level = reportFilter.value.risk_level
    if (reportFilter.value.start_date) params.start_date = reportFilter.value.start_date
    if (reportFilter.value.end_date) params.end_date = reportFilter.value.end_date

    const res: any = await request.get('/admin/ai-analysis/reports', { params })
    const raw = res.data?.data
    reports.value = raw?.list || []
    reportTotal.value = raw?.total || 0
  } catch {
    reports.value = []
    reportTotal.value = 0
  } finally {
    reportLoading.value = false
  }
}

function handleReportFilter() {
  reportPage.value = 1
  fetchReports()
}

async function deleteReport(id: number) {
  try {
    await request.delete(`/admin/ai-analysis/reports/${id}`)
    reports.value = reports.value.filter((r) => r.id !== id)
    reportTotal.value = Math.max(0, reportTotal.value - 1)
    fetchReports()
  } catch {
    // 拦截器已提示
  }
}

const reportColumns: TableColumnData[] = [
  {
    title: tr('security.aiAnalysis.labelRiskLevel'),
    dataIndex: 'risk_level',
    width: 110,
    render: ({ record }) =>
      h(Tag, { color: riskColor[record.risk_level] || 'gray', size: 'small' },
        () => riskLabel[record.risk_level] || record.risk_level),
  },
  {
    title: tr('monitor.col.tenant'),
    dataIndex: 'tenant_name',
    width: 140,
    render: ({ record }) => h('span', {}, record.tenant_name || `#${record.tenant_id}`),
  },
  {
    title: tr('security.aiAnalysis.colTarget'),
    dataIndex: 'target_username',
    width: 110,
    render: ({ record }) => h('span', {}, record.target_username || tr('security.aiAnalysis.allMembers')),
  },
  {
    title: tr('security.aiAnalysis.labelSource'),
    dataIndex: 'source',
    width: 90,
    render: ({ record }) => h(Tag, { size: 'small' }, () => sourceLabel[record.source] || record.source),
  },
  {
    title: tr('security.aiAnalysis.colWindow'),
    dataIndex: 'time_start',
    width: 280,
    render: ({ record }) => h('span', { style: 'font-size:12px;white-space:nowrap;' },
      `${fmtTime(record.time_start)} ~ ${fmtTime(record.time_end)}`),
  },
  {
    title: tr('security.aiAnalysis.colFindings'),
    dataIndex: 'finding_count',
    width: 80,
    render: ({ record }) => {
      if (!record.finding_count) return h('span', { style: 'color: var(--color-text-3);' }, '0')
      return h(Tooltip, { content: tr('security.aiAnalysis.clickDetail') }, () =>
        h(Tag, { color: record.risk_level === 'high' ? 'red' : 'orange', size: 'small' },
          () => tr('security.aiAnalysis.findingsCount', { count: record.finding_count })))
    },
  },
  {
    title: tr('security.common.colCreatedAt'),
    dataIndex: 'created_at',
    width: 160,
    render: ({ record }) => h('span', { style: 'font-size:12px;' }, fmtTime(record.created_at)),
  },
  {
    title: tr('monitor.col.actions'),
    dataIndex: 'actions',
    width: 140,
    fixed: 'right',
    render: ({ record }) => {
      const btns: any[] = [
        h(Button, { size: 'small', type: 'primary', onClick: () => openDetail(record.id) }, () => tr('security.common.detail')),
      ]
      if (canAnalyze.value) {
        btns.push(
          h(Popconfirm, { content: tr('security.report.deleteConfirm'), onOk: () => deleteReport(record.id) },
            () => h(Button, { size: 'small', status: 'danger' }, () => tr('monitor.action.del'))),
        )
      }
      return h(Space, { size: 4 }, () => btns)
    },
  },
]

// ── 任务列表 ────────────────────────────────────────────────────────────────

const jobs = ref<any[]>([])
const jobLoading = ref(false)
const jobPage = ref(1)
const jobPageSize = ref(20)
const jobTotal = ref(0)

const jobStatusOptions = [
  { label: tr('security.aiAnalysis.allJobStatus'), value: '' },
  { label: tr('security.aiAnalysis.jobStatus.pending'), value: 'pending' },
  { label: tr('security.aiAnalysis.jobStatus.running'), value: 'running' },
  { label: tr('security.aiAnalysis.jobStatus.completed'), value: 'completed' },
  { label: tr('security.aiAnalysis.jobStatus.failed'), value: 'failed' },
]
const jobFilterStatus = ref('')

async function fetchJobs() {
  jobLoading.value = true
  try {
    const params: Record<string, any> = { page: jobPage.value, page_size: jobPageSize.value }
    if (jobFilterStatus.value) params.status = jobFilterStatus.value
    const res: any = await request.get('/admin/ai-analysis/jobs', { params })
    const raw = res.data?.data
    jobs.value = raw?.list || []
    jobTotal.value = raw?.total || 0
  } catch {
    jobs.value = []
    jobTotal.value = 0
  } finally {
    jobLoading.value = false
  }
}

// 有排队/执行中任务且处于任务 Tab 时轮询刷新进度
let jobTimer: ReturnType<typeof setInterval> | null = null
function hasActiveJob(): boolean {
  return jobs.value.some((j) => j.status === 'pending' || j.status === 'running')
}

const jobColumns: TableColumnData[] = [
  {
    title: tr('monitor.col.status'),
    dataIndex: 'status',
    width: 100,
    render: ({ record }) =>
      h(Tag, { color: jobStatusColor[record.status] || 'gray', size: 'small' },
        () => jobStatusLabel[record.status] || record.status),
  },
  {
    title: tr('monitor.col.tenant'),
    dataIndex: 'tenant_id',
    width: 100,
    render: ({ record }) => h('span', {}, `#${record.tenant_id}`),
  },
  {
    title: tr('security.aiAnalysis.labelSource'),
    dataIndex: 'source',
    width: 90,
    render: ({ record }) => h(Tag, { size: 'small' }, () => sourceLabel[record.source] || record.source),
  },
  {
    title: tr('security.aiAnalysis.colWindow'),
    dataIndex: 'time_start',
    width: 270,
    render: ({ record }) => h('span', { style: 'font-size:12px;white-space:nowrap;' },
      `${fmtTime(record.time_start)} ~ ${fmtTime(record.time_end)}`),
  },
  {
    title: tr('security.aiAnalysis.colProgress'),
    dataIndex: 'progress',
    width: 160,
    render: ({ record }) => {
      if (record.status === 'failed') {
        // 长错误信息（含内容审查拦截明细）完整展示：限宽换行，不截断
        return h(Tooltip, {
          content: () => h('div', { class: 'err-detail' }, record.error_msg || tr('security.common.unknownReason')),
        }, () => h(Tag, { color: 'red', size: 'small' }, () => tr('security.loginCommon.colFailReason')))
      }
      const pct = record.status === 'completed' ? 100 : (record.progress || 0)
      return h(Progress, {
        size: 'small', percent: pct / 100, showText: true,
        status: record.status === 'completed' ? 'success' : 'normal',
      })
    },
  },
  {
    title: tr('security.common.colCreatedAt'),
    dataIndex: 'created_at',
    width: 160,
    render: ({ record }) => h('span', { style: 'font-size:12px;' }, fmtTime(record.created_at)),
  },
]

// ── 生命周期 ────────────────────────────────────────────────────────────────

onMounted(() => {
  fetchTenantOptions()
  fetchReports()
  fetchJobs()
  jobTimer = setInterval(() => {
    if (hasActiveJob() && activeTab.value === 'jobs') fetchJobs()
  }, 5000)
})

onUnmounted(() => {
  if (jobTimer) clearInterval(jobTimer)
})

function onAnalyzeSubmitted() {
  activeTab.value = 'jobs'
  jobPage.value = 1
  fetchJobs()
}
</script>

<template>
  <div class="page-table">
    <PageHeader :title="$t('route.aiAnalysis')" :description="$t('security.aiAnalysis.desc')">
      <template #actions>
        <AButton v-if="canConfig" @click="configVisible = true">
          <template #icon><IconSettings /></template>
          {{ $t('security.aiAnalysis.configBtn') }}
        </AButton>
        <AButton v-if="canAnalyze" type="primary" @click="analyzeVisible = true">{{ $t('security.aiAnalysis.analyzeBtn') }}</AButton>
      </template>
    </PageHeader>

    <!-- 筛选 -->
    <ACard :bordered="false" class="mb-4">
      <div class="filter-bar">
        <ASelect
          v-model="reportFilter.tenant_id"
          :options="tenantOptions"
          :placeholder="$t('monitor.col.tenant')"
          allow-search allow-clear
          :filter-option="false"
          style="width: 200px"
          @search="handleTenantSearch"
          @change="handleReportFilter"
          @clear="handleReportFilter"
        />
        <ASelect v-model="reportFilter.source" :options="sourceOptions" :placeholder="$t('security.aiAnalysis.labelSource')"
          allow-clear style="width: 120px" @change="handleReportFilter" @clear="handleReportFilter" />
        <ASelect v-model="reportFilter.risk_level" :options="riskOptions" :placeholder="$t('security.aiAnalysis.labelRiskLevel')"
          allow-clear style="width: 130px" @change="handleReportFilter" @clear="handleReportFilter" />
        <ResponsiveRangePicker
          v-model="reportFilter.range"
          style="width: 280px"
          value-format="YYYY-MM-DD"
          @change="(v: any) => {
            reportFilter.start_date = v?.[0] || ''
            reportFilter.end_date = v?.[1] || ''
            handleReportFilter()
          }"
        />
        <div class="filter-actions">
          <AButton @click="fetchReports">{{ $t('security.common.refresh') }}</AButton>
        </div>
      </div>
    </ACard>

    <ACard :bordered="false">
      <ATabs v-model:active-key="activeTab" @change="(key: any) => key === 'jobs' && fetchJobs()">
        <ATabPane key="reports" :title="$t('security.aiAnalysis.tabReports')">
          <ResponsiveTable
            :columns="reportColumns"
            :data="reports"
            :loading="reportLoading"
            :scroll="{ x: 1100 }"
            :stripe="true"
            row-key="id"
            card-title-key="tenant_name"
            card-subtitle-key="time_start"
            card-badge-key="risk_level"
            :card-fields="['source', 'target_username', 'finding_count', 'created_at']"
          />
          <AEmpty v-if="!reportLoading && reports.length === 0" style="margin-top: 40px">
            <template #description>
              {{ $t('security.aiAnalysis.emptyReports') }}{{ canConfig ? $t('security.aiAnalysis.configHint') : '' }}
            </template>
          </AEmpty>
          <div class="table-footer">
            <TableStats :total="reportTotal" :page="reportPage" :page-size="reportPageSize" />
            <APagination
              v-model:current="reportPage"
              v-model:page-size="reportPageSize"
              :total="reportTotal"
              show-page-size
              @change="fetchReports"
              @page-size-change="handleReportFilter"
            />
          </div>
        </ATabPane>

        <ATabPane key="jobs" :title="$t('security.aiAnalysis.tabJobs')">
          <ResponsiveTable
            :columns="jobColumns"
            :data="jobs"
            :loading="jobLoading"
            :scroll="{ x: 900 }"
            :stripe="true"
            row-key="id"
            card-title-key="tenant_id"
            card-badge-key="status"
            :card-fields="['source', 'progress', 'time_start', 'created_at']"
          />
          <AEmpty v-if="!jobLoading && jobs.length === 0" style="margin-top: 40px">
            <template #description>{{ $t('security.aiAnalysis.emptyJobs') }}</template>
          </AEmpty>
          <div class="table-footer">
            <div class="job-filter">
              <ASelect v-model="jobFilterStatus" :options="jobStatusOptions" :placeholder="$t('security.aiAnalysis.labelJobStatus')"
                allow-clear style="width: 120px"
                @change="() => { jobPage = 1; fetchJobs() }" @clear="() => { jobPage = 1; fetchJobs() }" />
              <AButton size="small" @click="fetchJobs">{{ $t('security.common.refresh') }}</AButton>
            </div>
            <APagination
              v-model:current="jobPage"
              v-model:page-size="jobPageSize"
              :total="jobTotal"
              show-total
              @change="fetchJobs"
            />
          </div>
        </ATabPane>
      </ATabs>
  </ACard>

    <!-- 弹层：发起分析 / 报告详情 / 分析配置 -->
    <AnalyzeModal v-model:visible="analyzeVisible" @submitted="onAnalyzeSubmitted" />
    <ReportDetailDrawer
      v-model:visible="detailVisible"
      :report-id="detailReportId"
      :can-delete="canAnalyze"
      @deleted="fetchReports"
    />
    <ConfigDrawer v-model:visible="configVisible" />
  </div>
</template>

<style scoped>
/* 筛选栏样式统一由全局 .filter-bar / .filter-actions 提供（src/styles/components.css） */
.table-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-top: 16px;
  gap: 12px;
  flex-wrap: wrap;
}
.job-filter {
  display: flex;
  gap: 8px;
  align-items: center;
}
</style>

<!-- 非 scoped：tooltip 挂载在 body，样式需全局生效 -->
<style>
.err-detail {
  max-width: 420px;
  white-space: pre-wrap;
  word-break: break-all;
  line-height: 1.6;
}
</style>
