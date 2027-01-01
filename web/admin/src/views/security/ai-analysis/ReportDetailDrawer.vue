<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { Message } from '@arco-design/web-vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import ConversationDrawer from '@/views/security/ConversationDrawer.vue'

// 报告详情抽屉：概览（风险/来源/数据级别/去重统计）+ 发现明细 + 会话还原。
// 访问报告证据属敏感读取（后端已写敏感访问日志）；会话还原复用审计端
// ConversationDrawer，数据走插件自己的端点（不依赖 audit:view 权限）。

const props = defineProps<{
  visible: boolean
  reportId: number | null
  canDelete?: boolean
}>()
const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
  (e: 'deleted'): void
}>()

const loading = ref(false)
const deleting = ref(false)
const detail = ref<any>(null)

watch(
  () => [props.visible, props.reportId] as const,
  ([visible, id]) => {
    if (visible && id) fetchDetail(id)
    if (!visible) detail.value = null
  },
)

async function fetchDetail(id: number) {
  loading.value = true
  detail.value = null
  try {
    const res: any = await request.get(`/admin/ai-analysis/reports/${id}`)
    detail.value = res.data?.data || null
  } catch {
    detail.value = null
    Message.error(tr('security.report.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function handleDelete() {
  if (!detail.value) return
  deleting.value = true
  try {
    await request.delete(`/admin/ai-analysis/reports/${detail.value.id}`)
    Message.success(tr('security.report.deletedMsg'))
    emit('update:visible', false)
    emit('deleted')
  } catch {
    // 拦截器已提示
  } finally {
    deleting.value = false
  }
}

// ── 标签映射 ────────────────────────────────────────────────────────────────

const riskLabel: Record<string, string> = {
  high: tr('security.aiAnalysis.risk.high'), medium: tr('security.aiAnalysis.risk.medium'), low: tr('security.aiAnalysis.risk.low'), clean: tr('security.aiAnalysis.risk.clean'), unknown: tr('security.aiAnalysis.risk.unknown'),
}
const riskColor: Record<string, string> = {
  high: 'red', medium: 'orange', low: 'arcoblue', clean: 'green', unknown: 'gray',
}
const sourceLabel: Record<string, string> = { manual: tr('security.aiAnalysis.source.manual'), patrol: tr('security.aiAnalysis.source.patrol') }
const auditLevelLabel: Record<string, string> = {
  full: tr('security.report.auditLevel.full'), full_text: tr('security.report.auditLevel.full_text'), masked: tr('security.report.auditLevel.masked'), question_only: tr('security.report.auditLevel.question_only'), meta_only: tr('security.report.auditLevel.meta_only'), none: tr('security.report.auditLevel.none'),
}
const severityLabel: Record<string, string> = { high: tr('security.report.severity.high'), medium: tr('security.report.severity.medium'), low: tr('security.report.severity.low') }
const severityColor: Record<string, string> = { high: 'red', medium: 'orange', low: 'arcoblue' }
const dimensionLabel: Record<string, string> = { compliance: tr('security.report.dimension.compliance'), leakage: tr('security.report.dimension.leakage') }
const dimensionColor: Record<string, string> = { compliance: 'orangered', leakage: 'purple' }
const categoryLabel: Record<string, string> = {
  phishing: tr('security.report.category.phishing'), fraud: tr('security.report.category.fraud'), malware: tr('security.report.category.malware'), illegal_content: tr('security.report.category.illegal_content'),
  evasion: tr('security.report.category.evasion'), credential_leak: tr('security.report.category.credential_leak'), source_code_leak: tr('security.report.category.source_code_leak'),
  pii_leak: tr('security.report.category.pii_leak'), internal_doc_leak: tr('security.report.category.internal_doc_leak'), other: tr('security.report.category.other'),
}

function fmtTime(s?: string | null): string {
  if (!s) return '-'
  return String(s).replace('T', ' ').slice(0, 19)
}

// 去重率：1 - 分析单元数/原始日志数（无日志或无压缩空间时不展示）
const dedupRatio = computed(() => {
  const d = detail.value
  if (!d || !d.log_count) return null
  const units = (d.session_count || 0) + (d.standalone_count || 0)
  if (!units || units >= d.log_count) return null
  return `${Math.round((1 - units / d.log_count) * 100)}%`
})

// ── 会话还原（数据端点指向插件自己的会话接口，finding_id 作为记录定位） ────

const convVisible = ref(false)
const convFindingId = ref<number | null>(null)
const convFetchUrl = computed(() => {
  const reportId = detail.value?.id
  return (findingId: number) =>
    `/admin/ai-analysis/reports/${reportId}/conversation?finding_id=${findingId}`
})

function openConversation(findingId: number) {
  convFindingId.value = findingId
  convVisible.value = true
}
</script>

<template>
  <ADrawer
    :visible="visible"
    :title="$t('security.report.title')"
    :width="720"
    unmount-on-close
    @update:visible="emit('update:visible', $event)"
    @cancel="emit('update:visible', false)"
  >
    <ASpin :loading="loading" style="width: 100%">
      <template v-if="detail">
        <!-- 概览 -->
        <div class="detail-header">
          <div class="detail-tags">
            <ATag :color="riskColor[detail.risk_level]" size="large">
              {{ riskLabel[detail.risk_level] || detail.risk_level }}
            </ATag>
            <ATag>{{ sourceLabel[detail.source] || detail.source }}</ATag>
            <ATag v-if="detail.target_username">{{ $t('security.report.memberTag', { name: detail.target_username }) }}</ATag>
            <ATag v-else>{{ $t('security.aiAnalysis.allMembers') }}</ATag>
            <ATag color="gray">{{ $t('security.report.dataLevel', { level: auditLevelLabel[detail.audit_level] || detail.audit_level || '-' }) }}</ATag>
          </div>
          <div class="detail-window">
            {{ detail.tenant_name }} · {{ fmtTime(detail.time_start) }} ~ {{ fmtTime(detail.time_end) }}
          </div>
          <div class="detail-summary">{{ detail.summary }}</div>
          <div class="detail-stats">
            <span>{{ $t('security.report.statRawLogs', { count: detail.log_count }) }}</span>
            <span>{{ $t('security.report.statSessions', { count: detail.session_count }) }}</span>
            <span>{{ $t('security.report.statStandalone', { count: detail.standalone_count }) }}</span>
            <span v-if="dedupRatio">{{ $t('security.report.statDedup', { ratio: dedupRatio }) }}</span>
            <span>{{ $t('security.report.statTokens', { tokens: detail.ai_tokens_used, model: detail.ai_model }) }}</span>
          </div>
          <AAlert v-if="['masked', 'question_only', 'meta_only'].includes(detail.audit_level)"
            type="warning" :closable="false">
            {{ detail.audit_level === 'meta_only'
              ? $t('security.report.metaOnlyAlert')
              : $t('security.report.partialAlert', { level: auditLevelLabel[detail.audit_level] }) }}
          </AAlert>
        </div>

        <!-- 发现明细 -->
        <div class="findings-title">{{ $t('security.report.findingsTitle', { count: detail.findings?.length || 0 }) }}</div>
        <AEmpty v-if="!detail.findings?.length" :description="$t('security.report.noFindings')" />
        <div v-for="f in detail.findings" :key="f.id" class="finding-card">
          <div class="finding-head">
            <ATag :color="dimensionColor[f.dimension]" size="small">
              {{ dimensionLabel[f.dimension] || f.dimension }}
            </ATag>
            <ATag :color="severityColor[f.severity]" size="small">
              {{ severityLabel[f.severity] || f.severity }}
            </ATag>
            <ATag size="small">{{ categoryLabel[f.category] || f.category }}</ATag>
            <ATag v-if="f.unit_type === 'session'" color="cyan" size="small">{{ $t('security.report.unitSessionTag') }}</ATag>
            <AButton size="mini" type="text" @click="openConversation(f.id)">{{ $t('security.requestAudit.viewConversation') }}</AButton>
          </div>
          <pre class="finding-evidence">{{ f.evidence }}</pre>
          <div class="finding-explanation">{{ f.explanation }}</div>
        </div>
      </template>
    </ASpin>

    <template #footer>
      <ASpace>
        <AButton @click="emit('update:visible', false)">{{ $t('security.common.close') }}</AButton>
        <AButton v-if="canDelete && detail" status="danger" :loading="deleting" @click="handleDelete">
          {{ $t('security.report.deleteReport') }}
        </AButton>
      </ASpace>
    </template>

    <!-- 会话还原抽屉（复用审计会话组件，数据走插件端点） -->
    <ConversationDrawer
      v-model:visible="convVisible"
      :record-id="convFindingId"
      :fetch-url="convFetchUrl"
    />
  </ADrawer>
</template>

<style scoped>
.detail-header {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--color-border-2);
  margin-bottom: 16px;
}
.detail-tags {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  align-items: center;
}
.detail-window {
  font-size: 13px;
  color: var(--color-text-2);
}
.detail-summary {
  font-size: 13px;
  line-height: 1.7;
  color: var(--color-text-2);
  background: var(--color-fill-1);
  border-radius: 4px;
  padding: 10px 12px;
}
.detail-stats {
  display: flex;
  gap: 14px;
  flex-wrap: wrap;
  font-size: 12px;
  color: var(--color-text-3);
}
.findings-title {
  font-weight: 600;
  margin-bottom: 10px;
}
.finding-card {
  border: 1px solid var(--color-border-2);
  border-radius: 6px;
  padding: 12px;
  margin-bottom: 10px;
}
.finding-head {
  display: flex;
  gap: 6px;
  align-items: center;
  flex-wrap: wrap;
  margin-bottom: 8px;
}
.finding-evidence {
  background: var(--color-fill-2);
  border-radius: 4px;
  padding: 8px 10px;
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
  margin: 0 0 6px;
  max-height: 200px;
  overflow-y: auto;
}
.finding-explanation {
  font-size: 12px;
  color: var(--color-text-3);
}
</style>
