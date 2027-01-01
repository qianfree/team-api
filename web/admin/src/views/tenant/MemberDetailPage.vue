<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Message, Modal } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import request from '@/utils/request'
import { useIsMobile } from '@/composables/useIsMobile'
import { formatBilling } from '@/composables/useCurrency'
import { hasPermission } from '@/utils/permission'
import { tr } from '@/i18n'
import OverviewTab from './member-detail/OverviewTab.vue'
import ApiKeysTab from './member-detail/ApiKeysTab.vue'
import RecentUsageTab from './member-detail/RecentUsageTab.vue'
import SecurityTab from './member-detail/SecurityTab.vue'

const route = useRoute()
const router = useRouter()
const isMobile = useIsMobile()

const memberId = computed(() => String(route.params.id))
const canManage = hasPermission('member:manage')
const canViewBilling = hasPermission('billing:view')

const loading = ref(false)
const detail = ref<any>(null)
const activeTab = ref('overview')

const usageKpi = ref<{
  todayRequests: number | null
  monthRequests: number | null
  monthCost: number | null
  monthOutputTokens: number | null
}>({
  todayRequests: null,
  monthRequests: null,
  monthCost: null,
  monthOutputTokens: null,
})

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

const isLocked = computed(() => {
  if (!detail.value?.locked_until) return false
  return new Date(detail.value.locked_until).getTime() > Date.now()
})

const effectiveStatusKey = computed(() => {
  return isLocked.value ? 'locked' : (detail.value?.status || 'active')
})

const quotaPercent = computed(() => {
  const d = detail.value
  if (!d || d.quota_type === 'none' || !d.quota_limit || d.quota_limit <= 0) return null
  return Math.min((d.quota_used / d.quota_limit) * 100, 100)
})

function formatDateYMD(d: Date): string {
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

async function fetchDetail() {
  loading.value = true
  try {
    const res: any = await request.get(`/admin/members/${memberId.value}`)
    detail.value = res.data?.data || res.data || null
  } catch {
    detail.value = null
  } finally {
    loading.value = false
  }
}

async function fetchUsageKpi() {
  if (!canViewBilling) return
  const now = new Date()
  const todayStr = formatDateYMD(now)
  const monthStartStr = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-01`
  const uid = Number(memberId.value)

  try {
    const [todayRes, monthRes, summaryRes]: any[] = await Promise.all([
      request.get('/admin/usage-logs', {
        params: { page: 1, page_size: 1, user_id: uid, start_date: todayStr },
      }),
      request.get('/admin/usage-logs', {
        params: { page: 1, page_size: 1, user_id: uid, start_date: monthStartStr },
      }),
      request.get('/admin/usage-logs/summary', {
        params: { user_id: uid, start_date: monthStartStr },
      }),
    ])
    usageKpi.value = {
      todayRequests: todayRes.data?.data?.total ?? 0,
      monthRequests: monthRes.data?.data?.total ?? 0,
      monthCost: summaryRes.data?.data?.total_cost ?? 0,
      monthOutputTokens: summaryRes.data?.data?.total_output_tokens ?? 0,
    }
  } catch {
    // 指标卡静默降级显示 —
  }
}

function handleToggleStatus() {
  if (!detail.value) return
  const isDisabled = detail.value.status === 'disabled'
  Modal.warning({
    title: isDisabled ? tr('tenant.members.confirmEnableTitle') : tr('tenant.members.confirmDisableTitle'),
    content: isDisabled
      ? tr('tenant.members.confirmEnable', { username: detail.value.username })
      : tr('tenant.member.confirmDisable', { username: detail.value.username }),
    hideCancel: false,
    okText: tr('common.action.confirm'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        const endpoint = isDisabled
          ? `/admin/members/${detail.value.id}/enable`
          : `/admin/members/${detail.value.id}/disable`
        await request.put(endpoint)
        Message.success(isDisabled ? tr('tenant.members.enableSuccess') : tr('tenant.members.disableSuccess'))
        fetchDetail()
      } catch { /* interceptor */ }
    },
  })
}

function handleUnlock() {
  if (!detail.value) return
  Modal.warning({
    title: tr('tenant.members.confirmUnlockTitle'),
    content: tr('tenant.members.confirmUnlock', { username: detail.value.username }),
    hideCancel: false,
    okText: tr('common.action.confirm'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        await request.put(`/admin/members/${detail.value.id}/unlock`)
        Message.success(tr('tenant.members.unlockSuccess'))
        fetchDetail()
      } catch { /* interceptor */ }
    },
  })
}

function handleResetPassword() {
  if (!detail.value) return
  Modal.warning({
    title: tr('tenant.members.confirmResetTitle'),
    content: tr('tenant.members.confirmReset', { username: detail.value.username }),
    hideCancel: false,
    okText: tr('tenant.members.okReset'),
    cancelText: tr('common.action.cancel'),
    onOk: async () => {
      try {
        const res: any = await request.put(`/admin/members/${detail.value.id}/reset-password`)
        const newPassword = res.data?.data?.new_password
        if (newPassword) {
          Modal.success({
            title: tr('tenant.members.resetDoneTitle'),
            content: tr('tenant.members.resetDone', { username: detail.value.username, password: newPassword }),
            okText: tr('tenant.members.okGotIt'),
          })
        } else {
          Message.success(tr('tenant.members.resetSuccess'))
        }
      } catch { /* interceptor */ }
    },
  })
}

function goBack() {
  router.push({ name: 'AdminMembers' })
}

function goTenant() {
  if (!detail.value?.tenant_id) return
  router.push({ name: 'AdminTenantDetail', params: { id: detail.value.tenant_id } })
}

onMounted(() => {
  fetchDetail()
  fetchUsageKpi()
})
</script>

<template>
  <div class="member-detail-page">
    <PageHeader
      :title="detail ? (detail.display_name || detail.username) : $t('route.memberDetail')"
      :description="detail ? `${detail.username} · ${detail.email || $t('tenant.member.noEmail')}` : ''"
    >
      <template #actions>
        <ASpace :wrap="isMobile" :size="isMobile ? 'small' : 'medium'">
          <AButton @click="goBack">{{ $t('channel.detail.backToList') }}</AButton>
          <template v-if="detail && canManage">
            <AButton
              :status="detail.status === 'disabled' ? 'success' : 'warning'"
              @click="handleToggleStatus"
            >
              {{ detail.status === 'disabled' ? $t('tenant.enum.memberActionEnable') : $t('tenant.enum.memberActionDisable') }}
            </AButton>
            <AButton v-if="isLocked" status="success" @click="handleUnlock">
              {{ $t('tenant.members.unlock') }}
            </AButton>
            <AButton @click="handleResetPassword">{{ $t('tenant.members.resetPassword') }}</AButton>
          </template>
        </ASpace>
      </template>
    </PageHeader>

    <ASpin :loading="loading" class="w-full">
      <template v-if="detail">
        <!-- 身份状态条 -->
        <ACard :bordered="false" class="mb-4">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <ASpace wrap>
              <ATag :color="roleTagColor[detail.role]" size="medium">
                {{ roleTagLabel[detail.role] || detail.role }}
              </ATag>
              <ATag :color="statusTagColor[effectiveStatusKey]" size="medium">
                {{ statusTagLabel[effectiveStatusKey] || detail.status }}
              </ATag>
              <ATag :color="detail.totp_enabled ? 'green' : 'gray'" size="medium">
                2FA {{ detail.totp_enabled ? $t('channel.status.opened') : $t('channel.status.closed') }}
              </ATag>
              <span class="text-sm text-[var(--color-text-2)]">
                {{ $t('tenant.member.tenantLabel') }}
                <ALink v-if="hasPermission('tenant:view')" @click="goTenant">
                  {{ detail.tenant_name }} ({{ detail.tenant_code }})
                </ALink>
                <span v-else>{{ detail.tenant_name }} ({{ detail.tenant_code }})</span>
              </span>
              <ATag v-if="detail.tenant_status && detail.tenant_status !== 'active'" color="red" size="small">
                {{ detail.tenant_status === 'suspended' ? $t('tenant.member.tenantSuspendedTag') : $t('tenant.member.tenantClosedTag') }}
              </ATag>
              <ATag v-if="Number(detail.tenant_wallet_balance ?? 0) <= 0" color="orangered" size="small">
                {{ $t('tenant.member.tenantBalanceTag', { amount: formatBilling(detail.tenant_wallet_balance, 2) }) }}
              </ATag>
            </ASpace>
            <span class="text-xs text-[var(--color-text-3)]">
              {{ $t('tenant.member.lastLoginLabel') }}{{ detail.last_login_at || $t('tenant.member.neverLoggedIn') }}
              <template v-if="detail.last_login_ip"> ({{ detail.last_login_ip }})</template>
            </span>
          </div>
        </ACard>

        <!-- KPI 指标卡 -->
        <div class="mb-4 grid grid-cols-2 gap-4 lg:grid-cols-5">
          <ACard :bordered="false" class="kpi-card">
            <div class="kpi-label">{{ $t('tenant.member.kpiTodayRequests') }}</div>
            <div class="kpi-value">
              {{ usageKpi.todayRequests != null ? usageKpi.todayRequests.toLocaleString() : '—' }}
            </div>
            <div class="kpi-sub">{{ $t('tenant.member.unitTimes') }}</div>
          </ACard>

          <ACard :bordered="false" class="kpi-card">
            <div class="kpi-label">{{ $t('tenant.member.kpiMonthRequests') }}</div>
            <div class="kpi-value">
              {{ usageKpi.monthRequests != null ? usageKpi.monthRequests.toLocaleString() : '—' }}
            </div>
            <div class="kpi-sub">
              {{ $t('tenant.member.outputTokensLabel') }} {{ usageKpi.monthOutputTokens != null ? usageKpi.monthOutputTokens.toLocaleString() : '—' }}
            </div>
          </ACard>

          <ACard :bordered="false" class="kpi-card">
            <div class="kpi-label">{{ $t('tenant.member.kpiMonthCost') }}</div>
            <div class="kpi-value money">
              {{ usageKpi.monthCost != null ? formatBilling(usageKpi.monthCost, 4) : '—' }}
            </div>
            <div class="kpi-sub">{{ $t('tenant.member.kpiMonthCostSub') }}</div>
          </ACard>

          <ACard :bordered="false" class="kpi-card">
            <div class="kpi-label">{{ $t('tenant.member.kpiQuotaProgress') }}</div>
            <div class="kpi-value">
              {{ quotaPercent != null ? `${quotaPercent.toFixed(1)}%` : $t('tenant.common.unlimited') }}
            </div>
            <div class="kpi-sub">
              <template v-if="quotaPercent != null">
                {{ formatBilling(detail.quota_used, 2) }} / {{ formatBilling(detail.quota_limit, 2) }}
              </template>
              <template v-else>{{ $t('tenant.member.quotaNotSet') }}</template>
            </div>
          </ACard>

          <ACard :bordered="false" class="kpi-card col-span-2 lg:col-span-1">
            <div class="kpi-label">{{ $t('tenant.member.kpiKeysSessions') }}</div>
            <div class="kpi-value">
              {{ detail.active_api_key_count }} / {{ detail.active_session_count }}
            </div>
            <div class="kpi-sub">
              {{ $t('tenant.member.kpiKeysSub', { count: detail.total_api_key_count }) }}
            </div>
          </ACard>
        </div>

        <!-- Tabs 懒加载 -->
        <ATabs v-model:active-key="activeTab" lazy-load>
          <ATabPane key="overview" :title="$t('tenant.member.tabOverview')">
            <OverviewTab :detail="detail" />
          </ATabPane>
          <ATabPane key="api-keys" :title="$t('tenant.member.tabApiKeys', { count: detail.total_api_key_count })">
            <ApiKeysTab
              :member-id="memberId"
              :active="activeTab === 'api-keys'"
              @refresh-detail="fetchDetail"
            />
          </ATabPane>
          <ATabPane key="usage" :title="$t('tenant.member.tabUsage')">
            <RecentUsageTab
              :member-id="memberId"
              :active="activeTab === 'usage'"
            />
          </ATabPane>
          <ATabPane key="security" :title="$t('tenant.member.tabSecurity', { count: detail.active_session_count })">
            <SecurityTab
              :member-id="memberId"
              :active="activeTab === 'security'"
              @refresh-detail="fetchDetail"
            />
          </ATabPane>
        </ATabs>
      </template>

      <AEmpty v-else-if="!loading" :description="$t('tenant.member.notFound')" class="py-16" />
    </ASpin>
  </div>
</template>

<style scoped>
.kpi-card :deep(.arco-card-body) {
  padding: 16px;
}
.kpi-label {
  font-size: 12px;
  color: var(--color-text-3);
  margin-bottom: 6px;
}
.kpi-value {
  font-size: 22px;
  font-weight: 700;
  color: var(--color-text-1);
  line-height: 1.2;
}
.kpi-value.money {
  color: var(--color-success-6);
}
.kpi-sub {
  margin-top: 6px;
  font-size: 12px;
  color: var(--color-text-3);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
