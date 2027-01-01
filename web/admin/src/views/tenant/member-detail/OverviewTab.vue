<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useIsMobile } from '@/composables/useIsMobile'
import { formatBilling } from '@/composables/useCurrency'
import { hasPermission } from '@/utils/permission'
import { tr } from '@/i18n'

const props = defineProps<{
  detail: any
}>()

const router = useRouter()
const isMobile = useIsMobile()

const roleTagColor: Record<string, string> = {
  owner: 'arcoblue',
  admin: 'green',
  member: 'gray',
}
const roleTagLabel: Record<string, string> = {
  owner: tr('tenant.enum.roleOwner'),
  admin: tr('tenant.enum.roleAdmin'),
  member: tr('tenant.enum.roleMember'),
}

const statusTagColor: Record<string, string> = {
  active: 'green',
  disabled: 'orangered',
  locked: 'red',
}
const statusTagLabel: Record<string, string> = {
  active: tr('tenant.enum.memberStatusActive'),
  disabled: tr('tenant.enum.memberStatusDisabled'),
  locked: tr('tenant.enum.memberStatusLocked'),
}

const tenantStatusColor: Record<string, string> = {
  active: 'green',
  suspended: 'orangered',
  closed: 'red',
}
const tenantStatusLabel: Record<string, string> = {
  active: tr('tenant.enum.tenantStatusActive'),
  suspended: tr('tenant.enum.tenantStatusSuspendedFull'),
  closed: tr('tenant.enum.tenantStatusClosed'),
}

const quotaTypeLabel: Record<string, string> = {
  none: tr('tenant.enum.quotaNone'),
  total: tr('tenant.enum.quotaTotal'),
  periodic: tr('tenant.enum.quotaPeriodic'),
}
const periodLabel: Record<string, string> = {
  day: tr('tenant.enum.periodDay'),
  week: tr('tenant.enum.periodWeek'),
  month: tr('tenant.enum.periodMonth'),
}

const categoryColor: Record<string, string> = {
  chat: 'arcoblue',
  embedding: 'purple',
  image: 'orange',
  audio: 'green',
  video: 'magenta',
  rerank: 'gray',
}

const isLocked = computed(() => {
  if (!props.detail?.locked_until) return false
  return new Date(props.detail.locked_until).getTime() > Date.now()
})

const effectiveStatusKey = computed(() => {
  return isLocked.value ? 'locked' : (props.detail?.status || 'active')
})

const quotaPercent = computed(() => {
  const d = props.detail
  if (!d || d.quota_type === 'none' || !d.quota_limit || d.quota_limit <= 0) return 0
  return Math.min((d.quota_used / d.quota_limit) * 100, 100)
})

const quotaProgressStatus = computed(() => {
  const p = quotaPercent.value
  if (p >= 100) return 'danger'
  if (p >= 80) return 'warning'
  return 'normal'
})

const tenantBalanceNum = computed(() => Number(props.detail?.tenant_wallet_balance ?? 0))

function goTenantDetail() {
  if (!props.detail?.tenant_id) return
  router.push({ name: 'AdminTenantDetail', params: { id: props.detail.tenant_id } })
}

function goUsageLogs() {
  router.push({ name: 'AdminUsageLogs', query: { user_id: String(props.detail.id) } })
}

function goRequestAuditLogs() {
  router.push({ name: 'AdminRequestAuditLogs', query: { user_id: String(props.detail.id) } })
}

function goTaskLogs() {
  router.push({ name: 'AdminTaskLogs', query: { user_id: String(props.detail.id) } })
}

function goFiles() {
  router.push({ name: 'AdminFiles', query: { user_id: String(props.detail.id) } })
}
</script>

<template>
  <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
    <!-- 左栏：账号档案 + 所属租户 -->
    <div class="flex flex-col gap-4">
      <ACard :bordered="false" :title="$t('tenant.overview.profileTitle')">
        <ADescriptions :column="isMobile ? 1 : 2" bordered size="medium">
          <ADescriptionsItem :label="$t('tenant.overview.memberId')">{{ detail.id }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.username')">
            <span class="font-mono">{{ detail.username }}</span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.displayName')">{{ detail.display_name || '-' }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.email')">{{ detail.email || '-' }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.role')">
            <ATag :color="roleTagColor[detail.role]" size="small">
              {{ roleTagLabel[detail.role] || detail.role }}
            </ATag>
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.accountStatus')">
            <ATag :color="statusTagColor[effectiveStatusKey]" size="small">
              {{ statusTagLabel[effectiveStatusKey] || detail.status }}
            </ATag>
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.twoFa')">
            <ATag :color="detail.totp_enabled ? 'green' : 'gray'" size="small">
              {{ detail.totp_enabled ? $t('channel.status.opened') : $t('channel.status.closed') }}
            </ATag>
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.failedAttempts')">
            <span :class="detail.failed_attempts > 0 ? 'text-amber-600 font-medium' : ''">
              {{ detail.failed_attempts || 0 }} {{ $t('tenant.common.timesSuffix') }}
            </span>
          </ADescriptionsItem>
          <ADescriptionsItem v-if="isLocked" :label="$t('tenant.overview.lockedUntil')" :span="isMobile ? 1 : 2">
            <span class="text-red-500 font-medium">{{ detail.locked_until }}</span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.lastLoginAt')">{{ detail.last_login_at || '-' }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.lastLoginIp')">
            <span class="font-mono">{{ detail.last_login_ip || '-' }}</span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.common.createdAt')">{{ detail.created_at || '-' }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.common.updatedAt')">{{ detail.updated_at || '-' }}</ADescriptionsItem>
        </ADescriptions>
      </ACard>

      <ACard :bordered="false" :title="$t('tenant.overview.tenantTitle')">
        <template #extra>
          <AButton
            v-if="hasPermission('tenant:view')"
            type="text"
            size="small"
            @click="goTenantDetail"
          >
            {{ $t('tenant.overview.viewTenantDetail') }}
          </AButton>
        </template>
        <ADescriptions :column="isMobile ? 1 : 2" bordered size="medium">
          <ADescriptionsItem :label="$t('tenant.overview.tenantName')">{{ detail.tenant_name || '-' }}</ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.tenantCode')">
            <ATag size="small">{{ detail.tenant_code || '-' }}</ATag>
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.tenantStatus')">
            <ATag :color="tenantStatusColor[detail.tenant_status]" size="small">
              {{ tenantStatusLabel[detail.tenant_status] || detail.tenant_status || '-' }}
            </ATag>
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.overview.tenantWalletBalance')">
            <span :class="tenantBalanceNum <= 0 ? 'text-red-500 font-semibold' : 'money'">
              {{ formatBilling(detail.tenant_wallet_balance, 2) }}
            </span>
          </ADescriptionsItem>
        </ADescriptions>
        <AAlert
          v-if="detail.tenant_status && detail.tenant_status !== 'active'"
          type="warning"
          class="mt-3"
        >
          {{ $t('tenant.overview.tenantStatusAlert', { status: tenantStatusLabel[detail.tenant_status] || detail.tenant_status }) }}
        </AAlert>
        <AAlert
          v-else-if="tenantBalanceNum <= 0"
          type="warning"
          class="mt-3"
        >
          {{ $t('tenant.overview.balanceAlert', { amount: formatBilling(detail.tenant_wallet_balance, 2) }) }}
        </AAlert>
      </ACard>
    </div>

    <!-- 右栏：额度 + 可用模型 + OAuth + 快捷排查 -->
    <div class="flex flex-col gap-4">
      <ACard :bordered="false" :title="$t('tenant.overview.quotaTitle')">
        <div v-if="!detail.quota_type || detail.quota_type === 'none'" class="text-sm text-[var(--color-text-3)]">
          {{ $t('tenant.overview.quotaEmpty') }}
        </div>
        <div v-else class="space-y-3">
          <div class="flex items-center justify-between gap-2">
            <ATag :color="detail.quota_type === 'periodic' ? 'arcoblue' : 'orange'" size="small">
              {{ quotaTypeLabel[detail.quota_type] || detail.quota_type }}
              <template v-if="detail.quota_type === 'periodic' && detail.quota_period">
                · {{ periodLabel[detail.quota_period] || detail.quota_period }}
              </template>
            </ATag>
            <span class="text-sm font-mono">
              {{ formatBilling(detail.quota_used, 4) }} / {{ formatBilling(detail.quota_limit, 4) }}
            </span>
          </div>
          <AProgress
            :percent="Number((quotaPercent / 100).toFixed(4))"
            :status="quotaProgressStatus"
            :show-text="false"
          />
          <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--color-text-3)]">
            <span>{{ $t('tenant.overview.quotaUsed', { percent: quotaPercent.toFixed(1) }) }}</span>
            <span v-if="detail.quota_type === 'periodic' && detail.next_reset_at">
              {{ $t('tenant.overview.nextResetUtc', { time: detail.next_reset_at }) }}
            </span>
          </div>
        </div>
      </ACard>

      <ACard :bordered="false" :title="$t('tenant.overview.scopeTitle')">
        <div v-if="detail.model_scope_mode === 'all'" class="text-sm text-[var(--color-text-3)]">
          {{ $t('tenant.overview.scopeAll') }}
        </div>
        <div v-else-if="detail.model_scope_mode === 'none'">
          <AAlert type="error">{{ $t('tenant.overview.scopeNoneAlert') }}</AAlert>
        </div>
        <div v-else class="space-y-2">
          <div class="text-xs text-[var(--color-text-3)]">
            {{ $t('tenant.overview.scopeWhitelist', { count: detail.models?.length || 0 }) }}
          </div>
          <div class="flex flex-wrap gap-1.5">
            <ATag
              v-for="m in detail.models || []"
              :key="m.id"
              :color="categoryColor[m.category] || 'gray'"
              size="small"
            >
              {{ m.model_name || m.model_id }}
            </ATag>
          </div>
        </div>
      </ACard>

      <ACard :bordered="false" :title="$t('tenant.overview.oauthTitle')">
        <div v-if="!detail.oauth_identities?.length" class="text-sm text-[var(--color-text-3)]">
          {{ $t('tenant.overview.oauthEmpty') }}
        </div>
        <div v-else class="space-y-2">
          <div
            v-for="(o, idx) in detail.oauth_identities"
            :key="idx"
            class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--color-border-2)] px-3 py-2 text-sm"
          >
            <ASpace size="small">
              <ATag color="arcoblue" size="small">{{ o.provider }}</ATag>
              <span class="font-medium">{{ o.provider_username || '-' }}</span>
              <span v-if="o.email" class="text-xs text-[var(--color-text-3)]">({{ o.email }})</span>
            </ASpace>
            <span class="text-xs text-[var(--color-text-3)]">{{ o.created_at || '-' }}</span>
          </div>
        </div>
      </ACard>

      <ACard :bordered="false" :title="$t('tenant.overview.troubleshootTitle')">
        <ASpace wrap>
          <AButton v-if="hasPermission('billing:view')" size="small" type="outline" @click="goUsageLogs">
            {{ $t('tenant.overview.viewUsageLogs') }}
          </AButton>
          <AButton v-if="hasPermission('audit:view')" size="small" type="outline" @click="goRequestAuditLogs">
            {{ $t('tenant.overview.viewAuditLogs') }}
          </AButton>
          <AButton v-if="hasPermission('task:view')" size="small" type="outline" @click="goTaskLogs">
            {{ $t('tenant.overview.viewTasks') }}
          </AButton>
          <AButton v-if="hasPermission('file:view')" size="small" type="outline" @click="goFiles">
            {{ $t('tenant.overview.viewFiles') }}
          </AButton>
        </ASpace>
      </ACard>
    </div>
  </div>
</template>

<style scoped>
@import '../detail/common.css';
</style>
