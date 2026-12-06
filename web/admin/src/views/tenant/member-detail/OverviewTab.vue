<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useIsMobile } from '@/composables/useIsMobile'
import { formatBilling } from '@/composables/useCurrency'
import { hasPermission } from '@/utils/permission'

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
  owner: 'Owner',
  admin: 'Admin',
  member: 'Member',
}

const statusTagColor: Record<string, string> = {
  active: 'green',
  disabled: 'orangered',
  locked: 'red',
}
const statusTagLabel: Record<string, string> = {
  active: '正常',
  disabled: '禁用',
  locked: '锁定',
}

const tenantStatusColor: Record<string, string> = {
  active: 'green',
  suspended: 'orangered',
  closed: 'red',
}
const tenantStatusLabel: Record<string, string> = {
  active: '正常',
  suspended: '已暂停',
  closed: '已关闭',
}

const quotaTypeLabel: Record<string, string> = {
  none: '不限制',
  total: '总额度',
  periodic: '周期性',
}
const periodLabel: Record<string, string> = {
  day: '按天',
  week: '按周',
  month: '按月',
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
      <ACard :bordered="false" title="账号档案">
        <ADescriptions :column="isMobile ? 1 : 2" bordered size="medium">
          <ADescriptionsItem label="成员 ID">{{ detail.id }}</ADescriptionsItem>
          <ADescriptionsItem label="用户名">
            <span class="font-mono">{{ detail.username }}</span>
          </ADescriptionsItem>
          <ADescriptionsItem label="显示名称">{{ detail.display_name || '-' }}</ADescriptionsItem>
          <ADescriptionsItem label="邮箱">{{ detail.email || '-' }}</ADescriptionsItem>
          <ADescriptionsItem label="角色">
            <ATag :color="roleTagColor[detail.role]" size="small">
              {{ roleTagLabel[detail.role] || detail.role }}
            </ATag>
          </ADescriptionsItem>
          <ADescriptionsItem label="账号状态">
            <ATag :color="statusTagColor[effectiveStatusKey]" size="small">
              {{ statusTagLabel[effectiveStatusKey] || detail.status }}
            </ATag>
          </ADescriptionsItem>
          <ADescriptionsItem label="双因素认证 (2FA)">
            <ATag :color="detail.totp_enabled ? 'green' : 'gray'" size="small">
              {{ detail.totp_enabled ? '已开启' : '未开启' }}
            </ATag>
          </ADescriptionsItem>
          <ADescriptionsItem label="连续失败次数">
            <span :class="detail.failed_attempts > 0 ? 'text-amber-600 font-medium' : ''">
              {{ detail.failed_attempts || 0 }} 次
            </span>
          </ADescriptionsItem>
          <ADescriptionsItem v-if="isLocked" label="锁定截止时间" :span="isMobile ? 1 : 2">
            <span class="text-red-500 font-medium">{{ detail.locked_until }}</span>
          </ADescriptionsItem>
          <ADescriptionsItem label="最后登录时间">{{ detail.last_login_at || '-' }}</ADescriptionsItem>
          <ADescriptionsItem label="最后登录 IP">
            <span class="font-mono">{{ detail.last_login_ip || '-' }}</span>
          </ADescriptionsItem>
          <ADescriptionsItem label="创建时间">{{ detail.created_at || '-' }}</ADescriptionsItem>
          <ADescriptionsItem label="更新时间">{{ detail.updated_at || '-' }}</ADescriptionsItem>
        </ADescriptions>
      </ACard>

      <ACard :bordered="false" title="所属租户">
        <template #extra>
          <AButton
            v-if="hasPermission('tenant:view')"
            type="text"
            size="small"
            @click="goTenantDetail"
          >
            查看租户详情
          </AButton>
        </template>
        <ADescriptions :column="isMobile ? 1 : 2" bordered size="medium">
          <ADescriptionsItem label="租户名称">{{ detail.tenant_name || '-' }}</ADescriptionsItem>
          <ADescriptionsItem label="租户代码">
            <ATag size="small">{{ detail.tenant_code || '-' }}</ATag>
          </ADescriptionsItem>
          <ADescriptionsItem label="租户状态">
            <ATag :color="tenantStatusColor[detail.tenant_status]" size="small">
              {{ tenantStatusLabel[detail.tenant_status] || detail.tenant_status || '-' }}
            </ATag>
          </ADescriptionsItem>
          <ADescriptionsItem label="租户钱包余额">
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
          所属租户当前为「{{ tenantStatusLabel[detail.tenant_status] || detail.tenant_status }}」状态，该成员的 API 调用将受到影响。
        </AAlert>
        <AAlert
          v-else-if="tenantBalanceNum <= 0"
          type="warning"
          class="mt-3"
        >
          所属租户钱包余额不足（{{ formatBilling(detail.tenant_wallet_balance, 2) }}），可能无法正常发起计费请求。
        </AAlert>
      </ACard>
    </div>

    <!-- 右栏：额度 + 可用模型 + OAuth + 快捷排查 -->
    <div class="flex flex-col gap-4">
      <ACard :bordered="false" title="成员额度（只读）">
        <div v-if="!detail.quota_type || detail.quota_type === 'none'" class="text-sm text-[var(--color-text-3)]">
          未设置成员级额度上限（受所属租户钱包余额及 Key 额度约束）。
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
            <span>已使用 {{ quotaPercent.toFixed(1) }}%</span>
            <span v-if="detail.quota_type === 'periodic' && detail.next_reset_at">
              下次重置（UTC）：{{ detail.next_reset_at }}
            </span>
          </div>
        </div>
      </ACard>

      <ACard :bordered="false" title="可用模型范围（只读）">
        <div v-if="detail.model_scope_mode === 'all'" class="text-sm text-[var(--color-text-3)]">
          不限制 — 继承所属租户的全部可用模型。
        </div>
        <div v-else-if="detail.model_scope_mode === 'none'">
          <AAlert type="error">已禁止该成员访问所有模型。</AAlert>
        </div>
        <div v-else class="space-y-2">
          <div class="text-xs text-[var(--color-text-3)]">
            已限定白名单（共 {{ detail.models?.length || 0 }} 个模型）：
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

      <ACard :bordered="false" title="第三方账号绑定 (OAuth)">
        <div v-if="!detail.oauth_identities?.length" class="text-sm text-[var(--color-text-3)]">
          暂未绑定第三方登录账号。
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

      <ACard :bordered="false" title="快捷排查入口">
        <ASpace wrap>
          <AButton v-if="hasPermission('billing:view')" size="small" type="outline" @click="goUsageLogs">
            查看用量日志
          </AButton>
          <AButton v-if="hasPermission('audit:view')" size="small" type="outline" @click="goRequestAuditLogs">
            查看请求审计日志
          </AButton>
          <AButton v-if="hasPermission('task:view')" size="small" type="outline" @click="goTaskLogs">
            查看异步任务
          </AButton>
          <AButton v-if="hasPermission('file:view')" size="small" type="outline" @click="goFiles">
            查看上传文件
          </AButton>
        </ASpace>
      </ACard>
    </div>
  </div>
</template>

<style scoped>
@import '../detail/common.css';
</style>
