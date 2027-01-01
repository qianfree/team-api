<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, h } from 'vue'
import { Message } from '@arco-design/web-vue'
import { I18nT } from 'vue-i18n'
import type { TableColumnData } from '@arco-design/web-vue'
import ResponsiveTable from '@/components/ResponsiveTable.vue'
import request from '@/utils/request'
import { hasPermission } from '@/utils/permission'
import { useIsMobile } from '@/composables/useIsMobile'
import { displayCurrency, currencySymbol, formatBilling } from '@/composables/useCurrency'
import { tr } from '@/i18n'

const props = defineProps<{
  tenantId: string
  active: boolean
}>()

const emit = defineEmits<{
  'refresh-detail': []
}>()

const isMobile = useIsMobile()

// 本位币符号：bil 层表单（调整余额/预警阈值）输入前缀跟随本位币，输入值仍为存储原值不折算

// 线下充值入账弹窗文案：收款恒为人民币（银行转账），到账按本位币分支说明
const offlineRechargeIntro = computed(() =>
  displayCurrency.value === 'CNY'
    ? tr('tenant.wallet.offlineIntroCny')
    : tr('tenant.wallet.offlineIntroUsd'),
)
const offlineRechargeNote = computed(() =>
  displayCurrency.value === 'CNY'
    ? tr('tenant.wallet.offlineNoteCny')
    : tr('tenant.wallet.offlineNoteUsd'),
)

// === 钱包信息 ===
const walletInfo = ref<any>(null)
const walletLoading = ref(false)

const showRechargeModal = ref(false)
const rechargeForm = reactive({ amount: 0, description: '' })
const rechargeLoading = ref(false)
const showOfflineRechargeModal = ref(false)
const offlineRechargeForm = reactive({ amount: 0, transaction_no: '', description: '' })
const offlineRechargeLoading = ref(false)
const showThresholdModal = ref(false)
const thresholdForm = reactive({ threshold: 0 })
const thresholdLoading = ref(false)

async function fetchWalletInfo() {
  try {
    const res: any = await request.get(`/admin/wallets/${props.tenantId}`)
    walletInfo.value = res.data?.data || null
  } catch {
  }
}

// === 冻结明细（预扣追踪，按笔释放）===
const frozenItems = ref<any[]>([])
const frozenLoading = ref(false)
const showReleaseModal = ref(false)
const releaseTarget = ref<any>(null)
const releaseForm = reactive({ reason: '' })
const releaseLoading = ref(false)

function formatFrozenAge(seconds: number): string {
  if (seconds < 60) return `${seconds} ${tr('tenant.wallet.seconds')}`
  if (seconds < 3600) return `${Math.floor(seconds / 60)} ${tr('tenant.wallet.minutes')}`
  return tr('tenant.wallet.hoursMinutes', { hours: Math.floor(seconds / 3600), minutes: Math.floor((seconds % 3600) / 60) })
}

const frozenColumns: TableColumnData[] = [
  { title: tr('tenant.wallet.colRequestId'), dataIndex: 'request_id', width: 300, ellipsis: true, tooltip: true },
  {
    title: tr('monitor.col.model'), dataIndex: 'model_name', width: 160,
    render({ record }) { return record.model_name || '--' },
  },
  {
    title: tr('tenant.wallet.colFrozenAmount'), dataIndex: 'amount', width: 130,
    render({ record }) {
      return h('span', { style: { color: 'rgb(var(--orange-6))', fontWeight: 600 } }, formatBilling(parseFloat(record.amount) || 0, 6))
    },
  },
  { title: tr('tenant.wallet.colFrozenAt'), dataIndex: 'created_at', width: 280 },
  {
    title: tr('tenant.wallet.colFrozenAge'), dataIndex: 'age_seconds', width: 110,
    render({ record }) { return formatFrozenAge(record.age_seconds) },
  },
  { title: tr('monitor.col.status'), slotName: 'frozenStatus' },
  { title: tr('monitor.col.actions'), slotName: 'frozenAction', width: 110 },
]

async function fetchFrozenItems() {
  frozenLoading.value = true
  try {
    const res: any = await request.get(`/admin/wallets/${props.tenantId}/frozen-items`)
    frozenItems.value = res.data?.data?.list || []
  } catch {
  } finally {
    frozenLoading.value = false
  }
}

function openRelease(item: any) {
  releaseTarget.value = item
  releaseForm.reason = ''
  showReleaseModal.value = true
}

async function handleRelease(done: (closed: boolean) => void) {
  if (!releaseForm.reason.trim()) { Message.warning(tr('tenant.wallet.reasonRequired')); return }
  releaseLoading.value = true
  try {
    const res: any = await request.post(`/admin/wallets/${props.tenantId}/frozen-items/release`, {
      request_id: releaseTarget.value.request_id,
      force: !!releaseTarget.value.need_force,
      reason: releaseForm.reason.trim(),
    })
    const amt = parseFloat(res.data?.data?.released_amount || 0)
    Message.success(tr('tenant.wallet.released', { amount: formatBilling(amt, 6) }))
    done(true)
    await refreshAll()
  } catch {
    return false
  } finally {
    releaseLoading.value = false
  }
}

// === 一键释放全部冻结 ===
const showReleaseAllModal = ref(false)
const releaseAllForm = reactive({ reason: '', force: false })
const releaseAllLoading = ref(false)

function openReleaseAll() {
  releaseAllForm.reason = ''
  releaseAllForm.force = false
  showReleaseAllModal.value = true
}

async function handleReleaseAll(done: (closed: boolean) => void) {
  if (!releaseAllForm.reason.trim()) { Message.warning(tr('tenant.wallet.reasonRequired')); return }
  releaseAllLoading.value = true
  try {
    const res: any = await request.post(`/admin/wallets/${props.tenantId}/frozen-items/release-all`, {
      force: releaseAllForm.force,
      reason: releaseAllForm.reason.trim(),
    })
    const data = res.data?.data || {}
    const amt = parseFloat(data.released_amount || 0)
    const skipped = parseInt(data.skipped_count || 0, 10)
    Message.success(tr('tenant.wallet.releaseAllDone', { count: data.released_count || 0, amount: formatBilling(amt, 6) })
      + (skipped ? tr('tenant.wallet.releaseAllSkipped', { count: skipped }) : ''))
    if (skipped) {
      Message.warning(tr('tenant.wallet.skipReasons', { reasons: (data.skipped_reasons || []).join('；') }))
    }
    done(true)
    await refreshAll()
  } catch {
    return false
  } finally {
    releaseAllLoading.value = false
  }
}

// === 调整余额 ===
function openRecharge() {
  rechargeForm.amount = 0
  rechargeForm.description = ''
  showRechargeModal.value = true
}

async function handleRecharge(done: (closed: boolean) => void) {
  if (rechargeForm.amount === 0) { Message.warning(tr('tenant.wallet.amountZero')); return }
  rechargeLoading.value = true
  try {
    await request.post(`/admin/wallets/${props.tenantId}/adjust`, {
      amount: rechargeForm.amount,
      description: rechargeForm.description || (rechargeForm.amount > 0 ? tr('tenant.wallet.defaultIncreaseNote') : tr('tenant.wallet.defaultDecreaseNote')),
    })
    Message.success(rechargeForm.amount > 0 ? tr('tenant.wallet.balanceIncreased') : tr('tenant.wallet.balanceDecreased'))
    done(true)
    await refreshAll()
    // 余额变动需同步父级 detail（页头/信息 Tab 的余额展示）
    emit('refresh-detail')
  } catch {
    return false
  } finally {
    rechargeLoading.value = false
  }
}

// === 线下充值入账 ===
function openOfflineRecharge() {
  offlineRechargeForm.amount = 0
  offlineRechargeForm.transaction_no = ''
  offlineRechargeForm.description = ''
  showOfflineRechargeModal.value = true
}

async function handleOfflineRecharge(done: (closed: boolean) => void) {
  if (!offlineRechargeForm.amount || offlineRechargeForm.amount <= 0) { Message.warning(tr('tenant.wallet.amountRequired')); return }
  if (!offlineRechargeForm.description.trim()) { Message.warning(tr('tenant.wallet.offlineNoteRequired')); return }
  offlineRechargeLoading.value = true
  try {
    const res: any = await request.post(`/admin/wallets/${props.tenantId}/offline-recharge`, {
      amount: offlineRechargeForm.amount,
      transaction_no: offlineRechargeForm.transaction_no || undefined,
      description: offlineRechargeForm.description,
    })
    const data = res.data?.data || {}
    // credited_usd 为 bil 层本位币金额，按本位币符号展示（汇率信息保留）
    Message.success(tr('tenant.wallet.offlineDone', { amount: formatBilling(data.credited_usd, 2), rate: data.rate }))
    done(true)
    await refreshAll()
    emit('refresh-detail')
  } catch {
    return false
  } finally {
    offlineRechargeLoading.value = false
  }
}

// === 预警阈值 ===
function openThreshold() {
  thresholdForm.threshold = walletInfo.value?.warning_threshold ? parseFloat(walletInfo.value.warning_threshold) : 0
  showThresholdModal.value = true
}

async function handleThreshold(done: (closed: boolean) => void) {
  thresholdLoading.value = true
  try {
    await request.put(`/admin/wallets/${props.tenantId}/warning-threshold`, { threshold: thresholdForm.threshold })
    Message.success(tr('tenant.wallet.thresholdUpdated'))
    done(true)
    await refreshAll()
  } catch {
    return false
  } finally {
    thresholdLoading.value = false
  }
}

// 刷新钱包信息 + 冻结明细（交易流水由 TransactionsTab 自管）
async function refreshAll() {
  walletLoading.value = true
  try {
    await Promise.all([fetchWalletInfo(), fetchFrozenItems()])
  } finally {
    walletLoading.value = false
  }
}

// 首挂拉取一次；之后每次切回该 Tab 都刷新（保持原 onTabChange 语义）
onMounted(refreshAll)
watch(() => props.active, (v) => { if (v) refreshAll() })
</script>

<template>
  <ASpin :loading="walletLoading">
    <template v-if="walletInfo">
      <!-- 钱包信息卡 -->
      <ACard :bordered="false" :title="$t('tenant.wallet.walletInfo')" class="mb-4">
        <template #extra>
          <ASpace :wrap="isMobile" :size="isMobile ? 'small' : 'medium'">
            <!-- 三个动作在后端都要求 billing:refund（billing:view 只能看余额），按权限点渲染 -->
            <AButton v-if="hasPermission('billing:refund')" type="primary" @click="openRecharge">{{ $t('tenant.wallet.adjustBalance') }}</AButton>
            <AButton v-if="hasPermission('billing:refund')" status="success" @click="openOfflineRecharge">{{ $t('tenant.wallet.offlineRecharge') }}</AButton>
            <AButton v-if="hasPermission('billing:refund')" @click="openThreshold">{{ $t('tenant.wallet.alertSettings') }}</AButton>
          </ASpace>
        </template>
        <ADescriptions :column="isMobile ? 1 : 4" bordered size="medium" layout="inline-vertical">
          <ADescriptionsItem :label="$t('tenant.wallet.availableBalance')">
            <span class="money">{{ formatBilling(walletInfo.balance - walletInfo.frozen_balance, 6) }}</span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.wallet.totalBalance')">
            {{ formatBilling(walletInfo.balance, 6) }}
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.wallet.frozenBalance')">
            <span style="color: rgb(var(--orange-6))">{{ formatBilling(walletInfo.frozen_balance, 6) }}</span>
          </ADescriptionsItem>
          <ADescriptionsItem :label="$t('tenant.wallet.alertThreshold')">
            {{ walletInfo.warning_threshold > 0 ? formatBilling(walletInfo.warning_threshold, 6) : $t('tenant.wallet.alertOff') }}
          </ADescriptionsItem>
        </ADescriptions>
      </ACard>

      <!-- 冻结明细（预扣冻结明细，运维逃生舱） -->
      <ACard :bordered="false" class="mb-4" :title="$t('tenant.wallet.frozenTitle')" :body-style="{ minHeight: '200px' }">
        <template #extra>
          <ASpace>
            <ATooltip v-if="hasPermission('billing:refund')" :content="$t('tenant.wallet.releaseAllTip')">
              <AButton size="small" :disabled="!frozenItems.length" @click="openReleaseAll">{{ $t('tenant.wallet.releaseAll') }}</AButton>
            </ATooltip>
            <AButton size="small" @click="fetchFrozenItems">{{ $t('tenant.common.refresh') }}</AButton>
          </ASpace>
        </template>
        <AAlert v-if="frozenItems.length" type="warning" class="mb-3">
          {{ $t('tenant.wallet.frozenAlert') }}
        </AAlert>
        <!-- 冻结笔数多时卡片内滚动，不无限拉伸页面：桌面端走 ATable scroll.y（表头吸顶），移动端卡片列表靠该容器限高滚动 -->
        <div class="max-md:max-h-[480px] max-md:overflow-y-auto">
        <ResponsiveTable
          :columns="frozenColumns"
          :data="frozenItems"
          :loading="frozenLoading"
          :stripe="true"
          row-key="request_id"
          size="small"
          :scroll="{ y: 480 }"
          :card-fields="['amount', 'age_seconds', 'created_at']"
        >
          <!-- 桌面端：状态/操作列 slot 透传给内部 ATable -->
          <template #frozenStatus="{ record }">
            <ASpace size="mini">
              <ATag v-if="record.task_status" color="arcoblue" size="small">{{ $t('tenant.wallet.taskTag', { status: record.task_status }) }}</ATag>
              <span v-if="record.block_reason" style="color: var(--color-text-3); font-size: 12px">{{ record.block_reason }}</span>
              <ATag v-else-if="record.need_force" color="orangered" size="small">{{ $t('tenant.wallet.inProtection') }}</ATag>
              <ATag v-else color="green" size="small">{{ $t('tenant.wallet.releasable') }}</ATag>
            </ASpace>
          </template>
          <template #frozenAction="{ record }">
            <ATooltip v-if="hasPermission('billing:refund')" :content="record.block_reason || (record.need_force ? $t('tenant.wallet.releaseTipForce') : $t('tenant.wallet.releaseTipNormal'))">
              <AButton size="mini" :status="record.need_force ? 'danger' : 'warning'" :disabled="!record.releasable" @click="openRelease(record)">
                {{ record.need_force ? $t('tenant.wallet.forceRelease') : $t('tenant.wallet.release') }}
              </AButton>
            </ATooltip>
          </template>
          <!-- 移动端：头部展示请求ID+模型+状态，操作栏放释放按钮 -->
          <template #card-header="{ row }">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <div class="truncate font-mono text-sm text-[var(--color-text-1)]">{{ row.request_id }}</div>
                <div class="mt-0.5 truncate text-xs text-[var(--color-text-3)]">{{ row.model_name || $t('tenant.wallet.modelUnknown') }}</div>
              </div>
              <div class="flex flex-shrink-0 items-center">
                <ATag v-if="row.task_status" color="arcoblue" size="small">{{ $t('tenant.wallet.taskTag', { status: row.task_status }) }}</ATag>
                <ATag v-else-if="row.block_reason" color="gray" size="small">{{ $t('tenant.wallet.blocked') }}</ATag>
                <ATag v-else-if="row.need_force" color="orangered" size="small">{{ $t('tenant.wallet.protectionShort') }}</ATag>
                <ATag v-else color="green" size="small">{{ $t('tenant.wallet.releasable') }}</ATag>
              </div>
            </div>
            <div v-if="row.block_reason" class="mt-2 text-xs text-[var(--color-text-3)]">{{ row.block_reason }}</div>
          </template>
          <template #card-actions="{ row }">
            <AButton v-if="hasPermission('billing:refund')" size="small" :status="row.need_force ? 'danger' : 'warning'" :disabled="!row.releasable" @click="openRelease(row)">
              {{ row.need_force ? $t('tenant.wallet.forceRelease') : $t('tenant.wallet.release') }}
            </AButton>
          </template>
        </ResponsiveTable>
        </div>
      </ACard>
    </template>
  </ASpin>

  <!-- 调整余额弹窗 -->
  <AModal v-model:visible="showRechargeModal" :title="$t('tenant.wallet.adjustBalance')" :width="440" :on-before-ok="handleRecharge" :ok-loading="rechargeLoading">
    <div class="mb-3 text-sm leading-6" style="color: var(--ta-text-secondary)">
      {{ $t('tenant.wallet.adjustIntro', { currency: displayCurrency === 'USD' ? $t('tenant.wallet.currencyUsd') : $t('tenant.wallet.currencyCny') }) }}
      <br />
      {{ $t('tenant.wallet.totalBalance') }} <span class="money">{{ walletInfo ? formatBilling(walletInfo.balance, 6) : formatBilling(0, 6) }}</span>
      ｜ {{ $t('tenant.wallet.availableBalance') }} <span class="money">{{ walletInfo ? formatBilling(walletInfo.balance - walletInfo.frozen_balance, 6) : formatBilling(0, 6) }}</span>
      <span style="color: var(--ta-text-tertiary)">{{ $t('tenant.wallet.deductLimit') }}</span>
    </div>
    <AForm :model="rechargeForm" layout="vertical">
      <AFormItem :label="$t('tenant.wallet.adjustAmountLabel', { currency: displayCurrency })" required>
        <AInputNumber v-model="rechargeForm.amount" :precision="2" :step="1" :placeholder="$t('tenant.wallet.adjustAmountPlaceholder')" class="w-full">
          <template #prefix>{{ currencySymbol }}</template>
        </AInputNumber>
      </AFormItem>
      <AFormItem :label="$t('tenant.wallet.adjustNoteLabel')">
        <ATextarea v-model="rechargeForm.description" :placeholder="$t('tenant.wallet.adjustNotePlaceholder')" :auto-size="{ minRows: 2, maxRows: 4 }" />
      </AFormItem>
    </AForm>
    <div class="mt-2 text-xs" style="color: var(--ta-text-tertiary)">
      {{ $t('tenant.wallet.adjustHint') }}
    </div>
  </AModal>

  <!-- 线下充值入账弹窗 -->
  <AModal v-model:visible="showOfflineRechargeModal" :title="$t('tenant.wallet.offlineTitle')" :width="440" :on-before-ok="handleOfflineRecharge" :ok-loading="offlineRechargeLoading">
    <div class="mb-3 text-sm" style="color: var(--ta-text-tertiary)">
      {{ offlineRechargeIntro }}
    </div>
    <AForm :model="offlineRechargeForm" layout="vertical">
      <AFormItem :label="$t('tenant.wallet.offlineAmountLabel')" required>
        <AInputNumber v-model="offlineRechargeForm.amount" :min="0.01" :precision="2" :placeholder="$t('tenant.wallet.offlineAmountPlaceholder')" class="w-full">
          <template #prefix>¥</template>
        </AInputNumber>
      </AFormItem>
      <AFormItem :label="$t('tenant.wallet.txNoLabel')">
        <AInput v-model="offlineRechargeForm.transaction_no" :placeholder="$t('tenant.wallet.txNoPlaceholder')" />
      </AFormItem>
      <AFormItem :label="$t('tenant.wallet.offlineNoteLabel')" required>
        <ATextarea v-model="offlineRechargeForm.description" :placeholder="$t('tenant.wallet.offlineNotePlaceholder')" :auto-size="{ minRows: 2, maxRows: 4 }" />
      </AFormItem>
    </AForm>
    <div class="mt-2 text-xs" style="color: var(--ta-text-tertiary)">
      {{ offlineRechargeNote }}
    </div>
  </AModal>

  <!-- 预警阈值弹窗 -->
  <AModal v-model:visible="showThresholdModal" :title="$t('tenant.wallet.thresholdTitle')" :width="400" :on-before-ok="handleThreshold" :ok-loading="thresholdLoading">
    <div class="mb-3 text-sm" style="color: var(--ta-text-tertiary)">
      {{ $t('tenant.wallet.thresholdHint') }}
    </div>
    <AForm :model="thresholdForm" layout="vertical">
      <AFormItem :label="$t('tenant.wallet.alertThreshold')">
        <AInputNumber v-model="thresholdForm.threshold" :precision="2" :min="0" :placeholder="$t('tenant.wallet.thresholdPlaceholder')" class="w-full">
          <template #prefix>{{ currencySymbol }}</template>
        </AInputNumber>
      </AFormItem>
    </AForm>
  </AModal>

  <!-- 一键释放全部冻结弹窗 -->
  <AModal v-model:visible="showReleaseAllModal" :title="$t('tenant.wallet.releaseAllTitle')" :width="520" :on-before-ok="handleReleaseAll" :ok-loading="releaseAllLoading" :ok-button-props="{ status: 'danger' }" :ok-text="$t('tenant.wallet.releaseAllConfirm')">
    <AAlert type="warning" class="mb-3">
      <I18nT keypath="tenant.wallet.releaseAllAlert" tag="span" scope="global">
        <template #releasable><b>{{ $t('tenant.wallet.releasable') }}</b></template>
      </I18nT>
    </AAlert>
    <AForm :model="releaseAllForm" layout="vertical">
      <AFormItem :label="$t('tenant.wallet.releaseReasonLabel')" required>
        <ATextarea v-model="releaseAllForm.reason" :placeholder="$t('tenant.wallet.releaseReasonPlaceholder')" :auto-size="{ minRows: 2, maxRows: 4 }" />
      </AFormItem>
      <AFormItem>
        <ACheckbox v-model="releaseAllForm.force">{{ $t('tenant.wallet.releaseAllForceCheckbox') }}</ACheckbox>
      </AFormItem>
    </AForm>
    <div class="mt-2 text-xs" style="color: var(--ta-text-tertiary)">
      {{ $t('tenant.wallet.releaseAllIdempotent') }}
    </div>
  </AModal>

  <!-- 逐笔释放冻结弹窗 -->
  <AModal v-model:visible="showReleaseModal" :title="releaseTarget?.need_force ? $t('tenant.wallet.forceReleaseTitle') : $t('tenant.wallet.releaseTitle')" :width="460" :on-before-ok="handleRelease" :ok-loading="releaseLoading" :ok-button-props="{ status: releaseTarget?.need_force ? 'danger' : 'warning' }" :ok-text="releaseTarget?.need_force ? $t('tenant.wallet.confirmForceRelease') : $t('tenant.wallet.confirmRelease')">
    <template v-if="releaseTarget">
      <AAlert v-if="releaseTarget.need_force" type="error" class="mb-3">
        {{ $t('tenant.wallet.forceReleaseAlert', { age: formatFrozenAge(releaseTarget.age_seconds) }) }}
      </AAlert>
      <div class="mb-3 text-sm leading-6" style="color: var(--ta-text-secondary)">
        {{ $t('tenant.wallet.releaseInfoRequestId') }}<span style="font-family: monospace">{{ releaseTarget.request_id }}</span>
        <br />
        {{ $t('tenant.wallet.releaseInfoAmount') }}<span style="color: rgb(var(--orange-6)); font-weight: 600">{{ formatBilling(releaseTarget.amount, 6) }}</span>
        ｜ {{ $t('tenant.wallet.heldFor', { age: formatFrozenAge(releaseTarget.age_seconds) }) }}
      </div>
      <AForm :model="releaseForm" layout="vertical">
        <AFormItem :label="$t('tenant.wallet.releaseReasonLabel')" required>
          <ATextarea v-model="releaseForm.reason" :placeholder="$t('tenant.wallet.releaseReasonPlaceholder')" :auto-size="{ minRows: 2, maxRows: 4 }" />
        </AFormItem>
      </AForm>
      <div class="mt-2 text-xs" style="color: var(--ta-text-tertiary)">
        {{ $t('tenant.wallet.releaseIdempotent') }}
      </div>
    </template>
  </AModal>
</template>

<style scoped>
@import './common.css';
</style>
