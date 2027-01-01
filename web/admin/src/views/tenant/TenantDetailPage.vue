<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { formatBilling } from '@/composables/useCurrency'
import { useRoute, useRouter } from 'vue-router'
import { Popconfirm, Message } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import request from '@/utils/request'
import { useIsMobile } from '@/composables/useIsMobile'
import { tr } from '@/i18n'
import InfoTab from './detail/InfoTab.vue'
import ModelsTab from './detail/ModelsTab.vue'
import WalletTab from './detail/WalletTab.vue'
import TransactionsTab from './detail/TransactionsTab.vue'

const route = useRoute()
const router = useRouter()
const isMobile = useIsMobile()

const loading = ref(false)
const detail = ref<any>(null)
const activeTab = ref('info')

const tenantId = route.params.id as string

// ModelsTab 实例引用，供 ATabs #extra「查看可用模型」按钮打开预览弹窗
const modelsTabRef = ref<InstanceType<typeof ModelsTab>>()

async function fetchDetail() {
  loading.value = true
  try {
    const res: any = await request.get(`/admin/tenants/${tenantId}`)
    detail.value = res.data?.data || res.data
  } catch {
  } finally {
    loading.value = false
  }
}

async function updateStatus(status: string) {
  try {
    await request.put(`/admin/tenants/${tenantId}/status`, { status })
    Message.success(tr('tenant.detail.statusUpdated'))
    fetchDetail()
  } catch {
  }
}

const statusTagColor: Record<string, string | undefined> = {
  active: 'green',
  suspended: 'orangered',
  closed: undefined,
}
const statusTagLabel: Record<string, string> = {
  active: tr('tenant.enum.tenantStatusActive'),
  suspended: tr('tenant.enum.tenantStatusSuspendedFull'),
  closed: tr('tenant.enum.tenantStatusClosed'),
}

// 成员占用百分比（用于 KPI 进度条），上限为 0/空时不展示
const memberPercent = computed(() => {
  const max = Number(detail.value?.effective_max_members || 0)
  if (!max) return null
  return Math.min(1, Number(detail.value?.member_count || 0) / max)
})

function goBack() {
  router.push({ name: 'AdminTenants' })
}

onMounted(fetchDetail)
</script>

<template>
  <div class="tenant-detail-page">
    <PageHeader :title="detail ? detail.name : $t('route.tenantDetail')" :description="detail ? $t('tenant.detail.codeLabel', { code: detail.code }) : ''">
      <template #actions>
        <ASpace :wrap="isMobile" :size="isMobile ? 'small' : 'medium'">
          <AButton @click="goBack">{{ $t('channel.detail.backToList') }}</AButton>
          <template v-if="detail">
            <Popconfirm
              v-if="detail.status === 'active'"
              :content="$t('tenant.detail.confirmSuspend')"
              @ok="updateStatus('suspended')"
            >
              <AButton status="warning">{{ $t('tenant.detail.suspend') }}</AButton>
            </Popconfirm>
            <Popconfirm
              v-if="detail.status === 'suspended'"
              :content="$t('tenant.detail.confirmResume')"
              @ok="updateStatus('active')"
            >
              <AButton status="success">{{ $t('tenant.detail.resume') }}</AButton>
            </Popconfirm>
            <Popconfirm
              v-if="detail.status !== 'closed'"
              :content="$t('tenant.detail.confirmClose')"
              @ok="updateStatus('closed')"
            >
              <AButton status="danger">{{ $t('tenant.detail.close') }}</AButton>
            </Popconfirm>
          </template>
        </ASpace>
      </template>
    </PageHeader>

    <ASpin :loading="loading" class="w-full">
      <template v-if="detail">
        <!-- 身份状态条：状态 / 代码 / 所有者 / 标签，一眼确认租户身份 -->
        <ACard :bordered="false" class="mb-4">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <ASpace wrap>
              <ATag :color="statusTagColor[detail.status]" size="medium">
                {{ statusTagLabel[detail.status] || detail.status }}
              </ATag>
              <ATag size="medium">{{ detail.code }}</ATag>
              <span class="text-sm text-[var(--color-text-2)]">{{ $t('tenant.detail.ownerLabel', { name: detail.owner_name || '-' }) }}</span>
              <template v-if="detail.tags?.length">
                <ATag v-for="t in detail.tags" :key="t" size="small" color="arcoblue">{{ t }}</ATag>
              </template>
            </ASpace>
            <span class="text-xs text-[var(--color-text-3)]">
              {{ $t('tenant.detail.createdAtLine', { id: detail.id, time: detail.created_at }) }}
            </span>
          </div>
        </ACard>

        <!-- KPI 指标卡 -->
        <div class="mb-4 grid grid-cols-2 gap-4 lg:grid-cols-4">
          <ACard :bordered="false" class="kpi-card">
            <div class="kpi-label">{{ $t('tenant.common.walletBalance') }}</div>
            <div class="kpi-value money">{{ formatBilling(detail.wallet_balance, 2) }}</div>
            <div class="kpi-sub">{{ $t('tenant.detail.kpiWalletSub') }}</div>
          </ACard>
          <ACard :bordered="false" class="kpi-card">
            <div class="kpi-label">{{ $t('tenant.common.totalConsumed') }}</div>
            <div class="kpi-value">{{ formatBilling(detail.total_consumed, 2) }}</div>
            <div class="kpi-sub">{{ $t('tenant.detail.kpiConsumedSub') }}</div>
          </ACard>
          <ACard :bordered="false" class="kpi-card">
            <div class="kpi-label">{{ $t('tenant.detail.kpiMembers') }}</div>
            <div class="kpi-value">
              {{ detail.member_count || 0 }}
              <span class="kpi-unit">/ {{ detail.effective_max_members || $t('tenant.common.unlimited') }}</span>
            </div>
            <AProgress
              v-if="memberPercent != null"
              :percent="memberPercent"
              :show-text="false"
              size="small"
              :status="memberPercent >= 1 ? 'danger' : memberPercent >= 0.8 ? 'warning' : 'normal'"
              class="mt-2"
            />
          </ACard>
          <ACard :bordered="false" class="kpi-card">
            <div class="kpi-label">{{ $t('tenant.detail.kpiLevelConcurrency') }}</div>
            <div class="kpi-value">{{ detail.level_name || (detail.level ? `Lv.${detail.level}` : '-') }}</div>
            <div class="kpi-sub">{{ $t('tenant.detail.kpiConcurrencySub', { count: detail.effective_max_concurrency || $t('tenant.common.unlimited') }) }}</div>
          </ACard>
        </div>

        <!-- lazy-load：未激活的 Tab 不渲染，各 Tab 组件自管数据加载 -->
        <ATabs v-model:active-key="activeTab" lazy-load>
          <template #extra>
            <AButton v-if="activeTab === 'models'" type="outline" size="small" @click="modelsTabRef?.openPreviewModal()">{{ $t('tenant.detail.viewAvailableModels') }}</AButton>
          </template>
          <ATabPane key="info" :title="$t('tenant.detail.tabInfo')">
            <InfoTab :tenant-id="tenantId" :detail="detail" @refresh-detail="fetchDetail" />
          </ATabPane>
          <ATabPane key="models" :title="$t('tenant.detail.tabModels')">
            <ModelsTab ref="modelsTabRef" :tenant-id="tenantId" :active="activeTab === 'models'" />
          </ATabPane>
          <ATabPane key="wallet" :title="$t('tenant.detail.tabWallet')">
            <WalletTab :tenant-id="tenantId" :active="activeTab === 'wallet'" @refresh-detail="fetchDetail" />
          </ATabPane>
          <ATabPane key="transactions" :title="$t('tenant.tx.title')">
            <TransactionsTab :tenant-id="tenantId" :active="activeTab === 'transactions'" />
          </ATabPane>
        </ATabs>
      </template>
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
.kpi-unit {
  font-size: 14px;
  font-weight: 400;
  color: var(--color-text-3);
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
