<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount, computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NInput, NInputNumber, NModal } from 'naive-ui'
import { useRoute } from 'vue-router'
import Icon from '@/components/common/Icon.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import { renderBadge, tableScrollX } from '@/utils/renderUtils'
import { sanitizeHtml } from '@/utils/sanitize'
import request, { extractApiError } from '@/utils/request'
import { dispatchPayment } from '@/utils/payment'
import { formatBilling, formatOrder, displayCurrency, currencySymbol, displayToCny, cnyToDisplay } from '@/composables/useCurrency'
import { createPoller } from '@/composables/usePolling'

const route = useRoute()
const wallet = ref<any>(null)
const walletLoading = ref(true)

// Recharge
// rechargeAmount 统一存"用户输入/选择的显示货币金额"（本位币）；提交与折扣匹配前折回 CNY
const rechargeAmount = ref<number | null>(null)
const customAmount = ref<number | null>(null)
// 当前选中的预设档位（CNY 原面额），自定义输入时清空，仅用于档位选中态展示
const selectedPresetCny = ref<number | null>(null)
const rechargeLoading = ref(false)
const selectedChannel = ref('')
const selectedPaymentMethod = ref('')
const paymentInfo = ref<any>(null)
const paymentLoading = ref(true)

// Promo（充值优惠码）：promoResult 为后端预检结果（CNY 口径），仅作展示预览；下单后端行锁重验为权威
const promoCode = ref('')
const promoChecking = ref(false)
const promoResult = ref<{ type: string; discount: number; final_amount: number } | null>(null)
const promoError = ref('')

// Pay result notification
const payResult = ref<'success' | 'fail' | 'processing' | ''>('')

// Frozen items
const showFrozenModal = ref(false)
const frozenItems = ref<any[]>([])
const frozenLoading = ref(false)
// 冻结明细轮询：仅弹窗打开期间运行；页面隐藏时暂停，恢复可见时按剩余时间续排
const frozenPoller = createPoller(fetchFrozenItems, 10000)

// Redeem
const showRedeemModal = ref(false)
const redeemCode = ref('')
const redeemLoading = ref(false)
const redeemResult = ref<any>(null)
const redeemHistory = ref<any[]>([])
const redeemHistoryLoading = ref(false)
const redeemTypeLabels: Record<string, string> = { quota: '额度', plan: '套餐', duration: '时长' }
const redeemTypeBadgeClasses: Record<string, string> = { quota: 'badge-success', plan: 'badge-primary', duration: 'badge-warning' }

// Warning threshold
const showThresholdModal = ref(false)
const thresholdInput = ref<number | null>(null)
const thresholdSaving = ref(false)

// Computed: preset amounts from payment settings
const presetAmounts = computed(() => {
	if (paymentInfo.value?.amount_options?.length) {
		return paymentInfo.value.amount_options
	}
	return [10, 50, 100, 500]
})

// Computed: flattened pay methods from all channels
const payMethods = computed(() => {
	if (!paymentInfo.value?.channels) return []
	const methods: { channel: string; type: string; name: string; color: string }[] = []
	for (const ch of paymentInfo.value.channels) {
		if (ch.pay_methods?.length) {
			for (const m of ch.pay_methods) {
				methods.push({
					channel: ch.channel,
					type: m.type,
					name: m.name,
					color: m.color || '',
				})
			}
		}
	}
	return methods
})

const minimumAmount = computed(() => Number(paymentInfo.value?.min_topup) || 1)

// 单笔充值上限：锚定 CNY 100000（后端 RechargeCreate 同口径校验），输入框上限换算为显示货币
const MAX_RECHARGE_CNY = 100000
const displayMaxAmount = computed(() => cnyToDisplay(MAX_RECHARGE_CNY))

// 充值页显示口径换算：minimumAmount 是 CNY 门槛，输入框的最小值需换算为显示货币
const displayMinAmount = computed(() => cnyToDisplay(minimumAmount.value))

// 提交口径：显示货币金额折回 CNY 订单金额（与 handleRecharge 提交值一致，折扣/门槛校验同口径）
const rechargeCnyAmount = computed(() => (rechargeAmount.value != null ? displayToCny(rechargeAmount.value) : 0))

const thresholdActive = computed(() => Number(wallet.value?.warning_threshold) > 0)

const thresholdValidationError = computed(() => {
	const val = Number(thresholdInput.value)
	if (thresholdInput.value === null || isNaN(val)) return '请输入有效金额'
	if (val < 0) return '阈值不能为负数'
	return ''
})

const selectedDiscount = computed(() => {
	// 折扣档位仅整数金额精确命中（与后端 RechargeCreate 口径一致）：
	// 100.99 不享受 100 档折扣，避免前端展示与实际计价不符
	// 折扣锚定 CNY 整数面额：预设档位（CNY 锚定）可命中，自定义输入折算后非整数不命中（预期行为）
	const cny = rechargeCnyAmount.value
	if (!cny || !Number.isInteger(cny)) return 1
	return Number(paymentInfo.value?.amount_discount?.[cny]) || 1
})

// 实付金额 = 显示货币金额 × 折扣（显示口径，展示时直接用 formatBilling）；
// 已验证优惠码时以后端预检实付金额（CNY）折算回显示货币展示（后端口径为权威）
const finalPayAmount = computed(() => {
	if (promoResult.value) return cnyToDisplay(promoResult.value.final_amount)
	return (rechargeAmount.value || 0) * selectedDiscount.value
})

// 档位折扣或优惠码任一生效即视为有折扣（控制划线原价与到账提示的展示）
const hasPayDiscount = computed(() => selectedDiscount.value < 1 || !!promoResult.value)

const rechargeValidationMessage = computed(() => {
	if (!rechargeAmount.value) return ''
	if (rechargeCnyAmount.value < minimumAmount.value) return `最低充值金额为 ${formatOrder(minimumAmount.value, 2)}`
	if (rechargeCnyAmount.value > MAX_RECHARGE_CNY) return `单笔充值金额不能超过 ${formatOrder(MAX_RECHARGE_CNY, 0)}，更大额度请联系客服走线下充值`
	return ''
})

const rechargeReady = computed(() =>
	!!rechargeAmount.value
	&& rechargeCnyAmount.value >= minimumAmount.value
	&& rechargeCnyAmount.value <= MAX_RECHARGE_CNY
	&& !!selectedChannel.value
	&& !!selectedPaymentMethod.value,
)

async function fetchWallet() {
	walletLoading.value = true
	try {
		const res: any = await request.get('/tenant/wallet')
		wallet.value = res.data?.data
	} catch {
		wallet.value = null
	} finally {
		walletLoading.value = false
	}
}

async function fetchPaymentInfo() {
	paymentLoading.value = true
	try {
		const res: any = await request.get('/tenant/payment-info')
		paymentInfo.value = res.data?.data
	} catch {
		paymentInfo.value = null
	} finally {
		paymentLoading.value = false
		const firstMethod = payMethods.value[0]
		if (firstMethod && !selectedPaymentMethod.value) {
			selectPayMethod(firstMethod)
		}
	}
}

function selectPresetAmount(amount: number) {
	// amount 为 CNY 原面额：选中态与折扣匹配锚定 CNY，rechargeAmount 存换算后的显示货币金额
	selectedPresetCny.value = amount
	rechargeAmount.value = cnyToDisplay(amount)
	customAmount.value = null
	resetPromo()
}

function onCustomInput() {
	// 自定义输入按显示货币理解（本位币 USD 时即 USD 金额），提交时统一折回 CNY
	selectedPresetCny.value = null
	const val = customAmount.value ?? 0
	rechargeAmount.value = val <= 0 ? null : val
	resetPromo()
}

// 优惠码折扣依赖充值金额：金额变化后已验证结果失效，需重新验证
function resetPromo() {
	promoResult.value = null
	promoError.value = ''
}

function selectPayMethod(method: { channel: string; type: string }) {
	selectedChannel.value = method.channel
	selectedPaymentMethod.value = method.type
}

function discountText(amount: number): string {
	const ratio = Number(paymentInfo.value?.amount_discount?.[amount]) || 1
	return ratio < 1 ? `省 ${Math.round((1 - ratio) * 100)}%` : ''
}

async function handleValidatePromo() {
	const code = promoCode.value.trim()
	if (!code || promoChecking.value) return
	promoChecking.value = true
	promoError.value = ''
	promoResult.value = null
	try {
		// 静默调用：验证失败内联展示（不打全局 toast）；amount 传充值原价 CNY 口径，
		// 后端先应用档位折扣再计算优惠码折扣，返回的 final_amount 即预期实付
		const res: any = await request.post('/tenant/promo-codes/validate', {
			code,
			amount: displayToCny(rechargeAmount.value || 0),
		}, { _suppressErrorMsg: true })
		promoResult.value = res.data?.data
	} catch (err) {
		promoError.value = extractApiError(err)?.message || '优惠码验证失败，请稍后再试'
	} finally {
		promoChecking.value = false
	}
}

function clearPromo() {
	promoCode.value = ''
	promoResult.value = null
	promoError.value = ''
}

async function handleRecharge() {
	if (!rechargeReady.value || !rechargeAmount.value) return

	rechargeLoading.value = true
	try {
		const res: any = await request.post('/tenant/recharge/create', {
			// 订单层恒 CNY：用户输入的显示货币金额折算为 CNY 下单金额（本位币 CNY 时原样）
			amount: displayToCny(rechargeAmount.value),
			payment_channel: selectedChannel.value,
			payment_method: selectedPaymentMethod.value,
			// 已验证的优惠码随单提交；后端下单时行锁重验为权威，前端结果仅预览
			promo_code: promoResult.value ? promoCode.value.trim() : '',
		})
		const data = res.data?.data
		if (data?.payment_url) {
			dispatchPayment(data)
			return
		}
	} catch {
		// interceptor handles error toast
	} finally {
		rechargeLoading.value = false
	}
}

// Frozen items
async function fetchFrozenItems() {
	frozenLoading.value = true
	try {
		const res: any = await request.get('/tenant/wallet/frozen-items')
		frozenItems.value = res.data?.data?.items || []
	} catch {
		frozenItems.value = []
	} finally {
		frozenLoading.value = false
	}
}

function openFrozenModal() {
	showFrozenModal.value = true
	fetchFrozenItems()
	frozenPoller.start()
}

function closeFrozenModal() {
	showFrozenModal.value = false
	frozenPoller.stop()
}

async function openRedeemModal() {
	showRedeemModal.value = true
	redeemCode.value = ''
	redeemResult.value = null
	await fetchRedeemHistory()
}

function closeRedeemModal() {
	showRedeemModal.value = false
}

async function handleRedeem() {
	if (!redeemCode.value.trim()) return
	redeemLoading.value = true
	redeemResult.value = null
	try {
		const res: any = await request.post('/tenant/redemptions/redeem', { code: redeemCode.value.trim() })
		redeemResult.value = res.data?.data
		redeemCode.value = ''
		await fetchRedeemHistory()
		fetchWallet()
	} catch {
		// interceptor handles error toast
	} finally {
		redeemLoading.value = false
	}
}

async function fetchRedeemHistory() {
	redeemHistoryLoading.value = true
	try {
		const res: any = await request.get('/tenant/redemptions/usages', {
			params: { page: 1, page_size: 10 },
		})
		redeemHistory.value = res.data?.data?.list || []
	} catch {
		redeemHistory.value = []
	} finally {
		redeemHistoryLoading.value = false
	}
}

// 兑换记录表格列
const redeemHistoryColumns = computed<DataTableColumns<any>>(() => [
	{
		title: '兑换码',
		key: 'code',
		width: 180,
		render: (row) => h('span', { class: 'font-mono text-xs' }, row.code || '-'),
	},
	{
		title: '兑换类型',
		key: 'type',
		width: 110,
		render: (row) => renderBadge(row.type, redeemTypeLabels, redeemTypeBadgeClasses),
	},
	{
		title: '面值',
		key: 'value',
		width: 130,
		// 兑换码面值属 bil 层（本位币），兑换入账恒为正数
		render: (row) =>
			row.type === 'quota'
				? h('span', { class: 'font-mono' }, formatBilling(row.value, 6, true))
				: h('span', { class: 'font-mono' }, '-'),
	},
	{
		title: '时间',
		key: 'created_at',
		width: 170,
		render: (row) => h('span', { class: 'text-ink-3 text-xs' }, row.created_at?.substring(0, 16)),
	},
])

// Warning threshold
function openThresholdModal() {
	thresholdInput.value = wallet.value?.warning_threshold ? Number(wallet.value.warning_threshold) : 0
	showThresholdModal.value = true
}

function closeThresholdModal() {
	showThresholdModal.value = false
}

async function saveThreshold() {
	if (thresholdValidationError.value) return
	const threshold = Number(thresholdInput.value)
	thresholdSaving.value = true
	try {
		await request.put('/tenant/wallet/warning-threshold', { threshold })
		// 拦截器在 code !== 0 时已 reject 并提示错误，走到这里即成功；更新本地展示
		if (wallet.value) wallet.value.warning_threshold = threshold
		showThresholdModal.value = false
	} catch {
		// 拦截器已提示错误
	} finally {
		thresholdSaving.value = false
	}
}

function formatTime(unix: number): string {
	if (!unix) return '-'
	return new Date(unix * 1000).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

function formatRemaining(seconds: number): string {
	if (seconds <= 0) return '即将到期'
	const m = Math.floor(seconds / 60)
	const s = seconds % 60
	return m > 0 ? `${m}分${s}秒` : `${s}秒`
}

// ===== 未支付订单提醒（继续支付 / 取消）=====
// 与挂起订单上限（后端 5 笔）配合：提示用户处理存量 pending 订单，释放下单名额
const pendingOrders = ref<any[]>([])
const resumingOrderId = ref(0)
const cancellingOrderId = ref(0)

const pendingTotalCny = computed(() =>
	pendingOrders.value.reduce((sum, o) => sum + (Number(o.final_amount) || 0), 0),
)

async function fetchPendingOrders() {
	try {
		// 静默拉取：提示条加载失败不打扰用户
		const res: any = await request.get('/tenant/orders', {
			params: { status: 'pending', page: 1, page_size: 5 },
			_suppressErrorMsg: true,
		})
		const raw = res.data?.data
		pendingOrders.value = Array.isArray(raw) ? raw : (raw?.list || [])
	} catch {
		pendingOrders.value = []
	}
}

// 剩余支付时间（expired_at 兼容时间戳与 gtime 字符串两种形态；Safari 不认空格分隔，替换为 T）
function orderRemainingText(order: any): string {
	const v = order?.expired_at
	if (!v) return ''
	const ts = typeof v === 'number' ? v : Math.floor(new Date(String(v).replace(' ', 'T')).getTime() / 1000)
	if (!ts || Number.isNaN(ts)) return ''
	const minutes = Math.ceil((ts - Date.now() / 1000) / 60)
	return minutes <= 0 ? '即将过期' : `剩余 ${minutes} 分钟`
}

// 继续支付：后端 OrderPay 对 pending 订单重新生成支付表单并整页跳转收银台
async function handleResumePay(order: any) {
	if (resumingOrderId.value) return
	resumingOrderId.value = order.id
	try {
		// 支付方式优先用充值卡片当前选中（页面加载后自动选中第一个），其次订单留存的渠道
		const res: any = await request.post(`/tenant/orders/${order.id}/pay`, {
			payment_channel: selectedChannel.value || order.payment_channel || '',
			payment_method: selectedPaymentMethod.value || order.payment_method || '',
		})
		const data = res.data?.data
		if (data?.payment_url) {
			dispatchPayment(data)
			return
		}
		fetchPendingOrders()
	} catch {
		// interceptor handles error toast
	} finally {
		resumingOrderId.value = 0
	}
}

async function handlePendingCancel(order: any) {
	if (cancellingOrderId.value) return
	cancellingOrderId.value = order.id
	try {
		await request.post(`/tenant/orders/${order.id}/cancel`)
		await fetchPendingOrders()
	} catch {
		// interceptor handles error toast
	} finally {
		cancellingOrderId.value = 0
	}
}

onMounted(() => {
	fetchWallet()
	fetchPaymentInfo()
	fetchPendingOrders()

	// Handle pay result from return URL
	const pay = route.query.pay as string
	if (pay === 'success' || pay === 'fail' || pay === 'processing') {
		payResult.value = pay
		if (pay === 'success') {
			setTimeout(() => { payResult.value = '' }, 5000)
			fetchWallet()
			fetchPendingOrders()
		} else if (pay === 'processing') {
			// 异步回调可能仍在途：延迟刷新余额，到账后自动更新；超时后提示联系客服
			fetchWallet()
			setTimeout(fetchWallet, 3000)
			setTimeout(fetchWallet, 8000)
			setTimeout(() => { payResult.value = '' }, 12000)
		} else {
			setTimeout(() => { payResult.value = '' }, 5000)
		}
	}
})

onBeforeUnmount(() => {
	frozenPoller.stop()
})
</script>

<template>
	<div class="wallet-page space-y-6">
		<!-- Page Header -->
		<div class="page-header flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
			<div class="min-w-0">
				<h1 class="page-title">钱包</h1>
				<p class="page-description">查看余额并为账户充值</p>
			</div>
			<button class="btn btn-secondary flex-shrink-0 self-start lg:self-auto" @click="openRedeemModal">
				<Icon name="gift" size="sm" />
				兑换码
			</button>
		</div>

		<!-- Pay Result Banner -->
		<transition name="fade">
			<div v-if="payResult === 'success'" class="pay-banner pay-banner-success">
				<div class="pay-banner-icon">
					<Icon name="checkCircle" size="sm" />
				</div>
				<div class="flex-1">
					<p class="text-sm font-semibold">充值成功</p>
					<p class="text-xs opacity-80 mt-0.5">余额已更新，请查看钱包余额</p>
				</div>
				<button class="opacity-60 hover:opacity-100 transition-opacity p-1" aria-label="关闭支付结果提示" @click="payResult = ''">
					<Icon name="x" size="sm" />
				</button>
			</div>
			<div v-else-if="payResult === 'fail'" class="pay-banner pay-banner-fail">
				<div class="pay-banner-icon">
					<Icon name="xCircle" size="sm" />
				</div>
				<div class="flex-1">
					<p class="text-sm font-semibold">支付未完成</p>
					<p class="text-xs opacity-80 mt-0.5">如果已扣款请联系客服处理</p>
				</div>
				<button class="opacity-60 hover:opacity-100 transition-opacity p-1" aria-label="关闭支付结果提示" @click="payResult = ''">
					<Icon name="x" size="sm" />
				</button>
			</div>
			<div v-else-if="payResult === 'processing'" class="pay-banner pay-banner-processing">
				<div class="pay-banner-icon">
					<Icon name="infoCircle" size="sm" />
				</div>
				<div class="flex-1">
					<p class="text-sm font-semibold">支付结果确认中</p>
					<p class="text-xs opacity-80 mt-0.5">正在等待到账，余额会在确认后自动更新</p>
				</div>
				<button class="opacity-60 hover:opacity-100 transition-opacity p-1" aria-label="关闭支付结果提示" @click="payResult = ''">
					<Icon name="x" size="sm" />
				</button>
			</div>
		</transition>

		<!-- Pending Orders：未支付订单提醒（继续支付 / 取消），与挂起订单上限联动 -->
		<div v-if="pendingOrders.length" class="card border-amber-200 bg-amber-50/60 p-4 sm:p-5">
			<div class="flex items-center gap-2.5">
				<div class="flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-lg bg-amber-100 text-amber-600">
					<Icon name="exclamationTriangle" size="md" />
				</div>
				<div class="min-w-0">
					<p class="text-sm font-semibold text-amber-900">
						您有 {{ pendingOrders.length }} 笔未支付订单（合计 ¥{{ pendingTotalCny.toFixed(2) }}）
					</p>
					<p class="mt-0.5 text-xs text-amber-700">订单 30 分钟未支付将自动过期；处理完未支付订单后才能发起新的充值，如有问题可提交站内工单</p>
				</div>
			</div>
			<div class="mt-3 space-y-2">
				<div
					v-for="order in pendingOrders"
					:key="order.id"
					class="flex flex-wrap items-center gap-2.5 rounded-xl bg-surface/80 px-3.5 py-2.5"
				>
					<span class="font-mono text-xs text-ink-3">{{ order.order_no }}</span>
					<span class="text-sm font-semibold text-ink">¥{{ Number(order.final_amount || 0).toFixed(2) }}</span>
					<span v-if="orderRemainingText(order)" class="badge badge-warning">{{ orderRemainingText(order) }}</span>
					<span class="flex-1"></span>
					<button
						class="btn btn-primary btn-sm"
						:disabled="resumingOrderId === order.id"
						@click="handleResumePay(order)"
					>
						<Icon v-if="resumingOrderId === order.id" name="refresh" size="xs" class="animate-spin" />
						继续支付
					</button>
					<button
						class="btn btn-secondary btn-sm"
						:disabled="cancellingOrderId === order.id"
						@click="handlePendingCancel(order)"
					>
						{{ cancellingOrderId === order.id ? '取消中...' : '取消订单' }}
					</button>
				</div>
			</div>
		</div>

		<section class="grid grid-cols-1 gap-5 lg:grid-cols-[minmax(280px,.72fr)_minmax(0,1.28fr)]">
			<div class="card wallet-card balance-card p-5 sm:p-6">
				<div v-if="walletLoading" class="space-y-5">
					<div class="flex items-center justify-between">
						<div class="skeleton h-10 w-36 rounded-xl"></div>
						<div class="skeleton h-6 w-14 rounded-full"></div>
					</div>
					<div class="skeleton h-12 w-52 rounded-xl"></div>
					<div class="skeleton h-16 rounded-xl"></div>
				</div>

				<template v-else>
					<div class="flex items-start justify-between gap-4">
						<div class="flex items-center gap-3">
							<div class="balance-icon"><Icon name="wallet" size="md" /></div>
							<div>
								<h2 class="text-base font-semibold text-ink">账户余额</h2>
								<p class="mt-0.5 text-xs text-ink-3">当前可用于模型调用</p>
							</div>
						</div>
						<span class="currency-badge">{{ displayCurrency }}</span>
					</div>

					<div class="mt-8">
						<p class="text-xs font-medium text-ink-3">余额</p>
						<div class="mt-1 flex items-baseline gap-1.5">
							<strong class="balance-value">{{ formatBilling(wallet?.balance, 2) }}</strong>
						</div>
					</div>

					<button class="frozen-balance-row mt-8" @click="openFrozenModal">
						<div class="flex items-center gap-2.5">
							<span class="h-2 w-2 rounded-full bg-amber-400"></span>
							<span class="text-sm text-ink-3">冻结金额</span>
						</div>
						<div class="flex items-center gap-2">
							<strong class="text-sm font-semibold tabular-nums text-ink-2">{{ formatBilling(wallet?.frozen_balance, 2) }}</strong>
							<Icon name="chevronRight" size="xs" class="text-ink-weak" />
						</div>
					</button>

					<button class="threshold-row mt-3" @click="openThresholdModal">
						<div class="flex items-center gap-2.5">
							<span class="h-2 w-2 rounded-full" :class="thresholdActive ? 'bg-primary-400' : 'bg-slate-300'"></span>
							<span class="text-sm text-ink-3">余额预警</span>
						</div>
						<div class="flex items-center gap-2">
							<strong v-if="thresholdActive" class="text-sm font-semibold tabular-nums text-ink-2">{{ formatBilling(wallet?.warning_threshold, 2) }}</strong>
							<span v-else class="text-sm text-ink-3">已关闭</span>
							<Icon name="chevronRight" size="xs" class="text-ink-weak" />
						</div>
					</button>

					<!-- 支付说明（管理员配置，支持纯文本或 HTML） -->
					<div v-if="paymentInfo?.payment_notice" class="payment-notice mt-3">
						<Icon name="infoCircle" size="xs" class="mt-0.5 flex-shrink-0" />
						<!-- 内容由平台管理员配置，支持 HTML 渲染；仍过白名单净化兜底 -->
						<div v-html="sanitizeHtml(paymentInfo.payment_notice)" class="payment-notice-content"></div>
					</div>
				</template>
			</div>

			<div class="card wallet-card overflow-hidden">
				<div class="border-b border-line-soft/80 px-5 py-4 sm:px-6">
					<div class="flex min-w-0 items-center gap-3">
						<div class="recharge-icon"><Icon name="plus" size="md" /></div>
						<div class="min-w-0">
							<h2 class="text-base font-semibold text-ink">钱包充值</h2>
							<p class="mt-0.5 text-xs text-ink-3">选择金额和支付方式后前往收银台</p>
						</div>
					</div>
				</div>

				<div v-if="paymentLoading" class="space-y-5 p-5 sm:p-6">
					<div class="skeleton h-24 rounded-xl"></div>
					<div class="skeleton h-20 rounded-xl"></div>
					<div class="skeleton h-12 rounded-xl"></div>
				</div>

				<div v-else class="p-5 sm:p-6">
					<div>
						<div class="flex items-center justify-between">
							<label class="text-xs font-semibold text-ink-2">充值金额</label>
							<span class="text-[11px] text-ink-3">最低 {{ formatOrder(minimumAmount, 2) }} · 最高 {{ formatOrder(MAX_RECHARGE_CNY, 0) }}</span>
						</div>
						<div class="mt-3 grid grid-cols-2 gap-2.5 sm:grid-cols-4">
							<button
								v-for="amount in presetAmounts"
								:key="amount"
								class="amount-pill"
								:class="{ 'amount-pill-active': selectedPresetCny === amount && !customAmount }"
								@click="selectPresetAmount(amount)"
							>
								<!-- amount 为 CNY 原面额：本位币 USD 时按汇率折算展示 -->
								<span><small>{{ currencySymbol }}</small>{{ cnyToDisplay(amount) }}</span>
								<em v-if="discountText(amount)">{{ discountText(amount) }}</em>
							</button>
						</div>
						<div class="relative mt-3">
							<span class="absolute left-3.5 top-1/2 -translate-y-1/2 text-sm font-semibold text-ink-3">{{ currencySymbol }}</span>
							<n-input-number
								v-model:value="customAmount"
								:min="displayMinAmount"
								:max="displayMaxAmount"
								:step="0.01"
								:status="rechargeValidationMessage ? 'error' : undefined"
								placeholder="输入其他金额"
								style="width: 100%; padding-left: 1.75rem"
								@update:value="onCustomInput"
							/>
						</div>
						<p v-if="rechargeValidationMessage" class="mt-1.5 text-xs text-red-500">{{ rechargeValidationMessage }}</p>
					</div>

					<div class="my-5 border-t border-line-soft"></div>

					<div>
						<label class="text-xs font-semibold text-ink-2">支付方式</label>
						<div v-if="payMethods.length" class="mt-3 grid grid-cols-1 gap-2.5 sm:grid-cols-3">
							<button
								v-for="method in payMethods"
								:key="`${method.channel}-${method.type}`"
								class="pay-method-card"
								:class="{ 'pay-method-card-active': selectedChannel === method.channel && selectedPaymentMethod === method.type }"
								@click="selectPayMethod(method)"
							>
								<span class="pay-method-icon" :class="{
									'pay-method-icon-alipay': method.type === 'alipay',
									'pay-method-icon-wxpay': method.type === 'wxpay',
									'pay-method-icon-default': method.type !== 'alipay' && method.type !== 'wxpay',
								}">
									{{ method.type === 'alipay' ? '支' : method.type === 'wxpay' ? '微' : method.name.substring(0, 1) }}
								</span>
								<span class="min-w-0 flex-1 truncate text-left text-sm font-medium text-ink-2">{{ method.name }}</span>
								<Icon v-if="selectedChannel === method.channel && selectedPaymentMethod === method.type" name="checkCircle" size="sm" class="text-primary-500" />
							</button>
						</div>
						<div v-else class="mt-3 rounded-xl border border-dashed border-line px-4 py-8 text-center text-sm text-ink-3">
							暂无可用支付渠道
						</div>
					</div>

					<div class="my-5 border-t border-line-soft"></div>

					<div>
						<div class="flex items-center justify-between">
							<label class="text-xs font-semibold text-ink-2">优惠码</label>
							<span class="text-[11px] text-ink-3">可选</span>
						</div>
						<div class="mt-3 flex gap-2.5">
							<div class="min-w-0 flex-1">
								<n-input
									v-model:value="promoCode"
									placeholder="输入优惠码享受折扣"
									class="font-mono"
									:maxlength="64"
									:disabled="!!promoResult"
									@keyup.enter="handleValidatePromo"
									@update:value="promoError = ''"
								/>
							</div>
							<button v-if="!promoResult" class="btn btn-secondary flex-shrink-0" :disabled="!promoCode.trim() || promoChecking" @click="handleValidatePromo">
								<Icon v-if="promoChecking" name="refresh" size="sm" class="animate-spin" />
								{{ promoChecking ? '验证中' : '验证' }}
							</button>
							<button v-else class="btn btn-secondary flex-shrink-0" @click="clearPromo">
								<Icon name="x" size="sm" />
								清除
							</button>
						</div>
						<p v-if="promoError" class="mt-1.5 text-xs text-red-500">{{ promoError }}</p>
						<div v-if="promoResult" class="mt-2 inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-3 py-1 text-xs font-medium text-emerald-600">
							<Icon name="checkCircle" size="xs" />
							已抵扣 {{ formatOrder(promoResult.discount, 2) }}
						</div>
						<p v-else class="mt-1.5 text-[11px] text-ink-3">折扣作用于实付金额，到账金额不受影响</p>
					</div>

					<div class="recharge-summary mt-5">
						<div class="min-w-0">
							<p class="text-[11px] text-ink-3">本次实付</p>
							<div class="mt-0.5 flex items-baseline gap-2">
								<strong class="text-xl font-bold tabular-nums text-ink">{{ formatBilling(finalPayAmount, 2) }}</strong>
								<span v-if="hasPayDiscount" class="text-xs text-ink-3 line-through">{{ formatBilling(rechargeAmount, 2) }}</span>
							</div>
							<p v-if="promoResult" class="mt-0.5 text-[11px] text-emerald-600">优惠码已抵扣 {{ formatOrder(promoResult.discount, 2) }}</p>
							<p v-if="hasPayDiscount" class="mt-0.5 text-[11px] text-emerald-600">到账仍按 {{ formatBilling(rechargeAmount, 2) }} 全额折算</p>
						</div>
						<button class="btn btn-primary min-w-32" :disabled="!rechargeReady || rechargeLoading" @click="handleRecharge">
							<Icon v-if="rechargeLoading" name="refresh" size="sm" class="animate-spin" />
							<Icon v-else name="creditCard" size="sm" />
							{{ rechargeLoading ? '处理中' : '确认充值' }}
						</button>
					</div>

					<div class="recharge-note mt-3">
						<Icon name="infoCircle" size="xs" class="mt-0.5 flex-shrink-0" />
						<p v-if="displayCurrency === 'CNY'">支付金额为人民币，直接入账钱包。</p>
						<p v-else>支付金额为人民币，到账后按平台汇率换算为美元钱包余额。</p>
					</div>
				</div>
			</div>
		</section>

		<!-- ============================================ -->
		<!-- Frozen Items Modal -->
		<!-- ============================================ -->
		<n-modal
			v-model:show="showFrozenModal"
			preset="card"
			title="冻结明细"
			:style="{ width: '640px' }"
			@update:show="(v: boolean) => { if (!v) closeFrozenModal() }"
		>
			<!-- Loading -->
			<div v-if="frozenLoading && frozenItems.length === 0" class="space-y-3">
				<div v-for="i in 3" :key="i" class="h-14 bg-surface-3 rounded-xl animate-pulse"></div>
			</div>
			<!-- Empty -->
			<div v-else-if="frozenItems.length === 0" class="py-10 text-center">
				<div class="inline-flex items-center justify-center w-12 h-12 rounded-full bg-surface-2 mb-3">
					<Icon name="checkCircle" size="lg" class="text-ink-weak" />
				</div>
				<p class="text-ink-3 text-sm">当前没有冻结的资金</p>
			</div>
			<!-- Items list -->
			<div v-else class="space-y-2">
				<div v-for="item in frozenItems" :key="item.request_id"
					class="flex items-center justify-between p-3.5 bg-surface-2/80 rounded-xl hover:bg-surface-3/80 transition-colors">
					<div class="min-w-0 flex-1">
						<p class="text-sm font-medium text-ink truncate">{{ item.model_name || '未知模型' }}</p>
						<p class="text-xs text-ink-3 truncate mt-0.5">
							{{ item.request_id.substring(0, 16) }}...
							<span class="ml-2">{{ formatTime(item.created_at) }}</span>
						</p>
					</div>
					<div class="text-right ml-3 flex-shrink-0">
						<p class="text-sm font-semibold text-amber-600">{{ formatBilling(item.amount, 4) }}</p>
						<p class="text-xs text-ink-3">剩余 {{ formatRemaining(item.remaining) }}</p>
					</div>
				</div>
			</div>
			<template #footer>
				<div class="flex items-center justify-between gap-3">
					<p class="text-xs text-ink-3 flex-1 flex items-center gap-1.5">
						<span class="w-1.5 h-1.5 rounded-full bg-primary-400 animate-pulse"></span>
						自动刷新中 · 每 10 秒更新
					</p>
					<button @click="closeFrozenModal" class="btn btn-secondary btn-sm">关闭</button>
				</div>
			</template>
		</n-modal>

		<!-- ============================================ -->
		<!-- Redeem Code Modal -->
		<!-- ============================================ -->
		<n-modal
			v-model:show="showRedeemModal"
			preset="card"
			title="兑换码"
			:style="{ width: '640px' }"
			@update:show="(v: boolean) => { if (!v) closeRedeemModal() }"
		>
			<!-- Redeem input -->
			<div>
				<p class="text-sm text-ink-3 mb-3">输入兑换码领取额度、套餐时长等福利</p>
				<div class="flex gap-3">
					<div class="flex-1">
						<n-input
							v-model:value="redeemCode"
							type="text"
							class="font-mono"
							placeholder="请输入兑换码"
							:maxlength="32"
							@keyup.enter="handleRedeem"
						/>
					</div>
					<button
						class="btn btn-primary"
						:disabled="redeemLoading || !redeemCode.trim()"
						@click="handleRedeem"
					>
						<Icon v-if="redeemLoading" name="refresh" size="sm" class="animate-spin" />
						<Icon v-else name="check" size="sm" />
						{{ redeemLoading ? '兑换中...' : '兑换' }}
					</button>
				</div>

				<!-- Success -->
				<div v-if="redeemResult" class="mt-3 flex items-center gap-2 text-sm text-emerald-700 bg-emerald-50 rounded-lg px-3 py-2">
					<Icon name="checkCircle" size="sm" />
					兑换成功！
					<span v-if="redeemResult.type === 'quota'" class="font-medium">
						获得 {{ redeemResult.credited?.toLocaleString() }} 额度
					</span>
					<span v-else-if="redeemResult.type === 'plan'" class="font-medium">
						获得 {{ redeemResult.months }} 个月套餐
					</span>
					<span v-else-if="redeemResult.type === 'duration'" class="font-medium">
						账户有效期延长 {{ redeemResult.extended_days }} 天
					</span>
				</div>
			</div>

			<!-- Divider -->
			<div class="border-t border-line-soft"></div>

			<!-- Redeem history -->
			<div>
				<h4 class="text-sm font-semibold text-ink mb-3">兑换记录</h4>

				<!-- History table -->
				<ResponsiveDataTable
					:show-pagination="false"
					:loading="redeemHistoryLoading"
					:columns="redeemHistoryColumns"
					:scroll-x="tableScrollX(redeemHistoryColumns)"
					:data="redeemHistory"
					:row-key="(row: any) => row.id"
					card-title-key="code"
					card-badge-key="type"
					card-subtitle-key="created_at"
					:card-fields="['value']"
				>
					<template #empty>
						<div class="flex flex-col items-center justify-center py-8 text-center">
							<div class="mb-3 text-ink-weak">
								<Icon name="document" size="lg" />
							</div>
							<p class="text-sm text-ink-3">暂无兑换记录</p>
						</div>
					</template>
				</ResponsiveDataTable>
			</div>
			<template #footer>
				<div class="flex justify-end gap-3">
					<button @click="closeRedeemModal" class="btn btn-secondary btn-sm">关闭</button>
				</div>
			</template>
		</n-modal>

		<!-- ============================================ -->
		<!-- Warning Threshold Modal -->
		<!-- ============================================ -->
		<n-modal
			v-model:show="showThresholdModal"
			preset="card"
			title="余额预警"
			:style="{ width: '480px' }"
			@update:show="(v: boolean) => { if (!v) closeThresholdModal() }"
		>
			<div class="space-y-4">
				<div class="threshold-note">
					<Icon name="infoCircle" size="sm" class="mt-0.5 flex-shrink-0 text-primary-500" />
					<p>当可用余额低于预警线时，向组织 owner / admin 发送通知。设为 0 可关闭预警。</p>
				</div>
				<div>
					<label class="text-xs font-semibold text-ink-2">预警阈值（{{ displayCurrency }}）</label>
					<div class="relative mt-3">
						<span class="absolute left-3.5 top-1/2 -translate-y-1/2 text-sm font-semibold text-ink-3">{{ currencySymbol }}</span>
						<n-input-number
							v-model:value="thresholdInput"
							:min="0"
							:step="0.01"
							:status="thresholdValidationError ? 'error' : undefined"
							placeholder="例如 1.00"
							style="width: 100%; padding-left: 1.75rem"
							@keyup.enter="saveThreshold"
						/>
					</div>
					<p v-if="thresholdValidationError" class="mt-1.5 text-xs text-red-500">{{ thresholdValidationError }}</p>
					<p v-else class="mt-1.5 text-xs text-ink-3">设为 0 表示关闭预警</p>
				</div>
				<div class="flex flex-wrap gap-2">
					<!-- 快捷按钮展示跟随本位币，thresholdInput 表单值保持存储币种原值不变 -->
					<button type="button" class="threshold-quick" :class="{ 'threshold-quick-active': Number(thresholdInput) === 0 }" @click="thresholdInput = 0">关闭</button>
					<button type="button" class="threshold-quick" :class="{ 'threshold-quick-active': Number(thresholdInput) === 1 }" @click="thresholdInput = 1">{{ formatBilling(1) }}</button>
					<button type="button" class="threshold-quick" :class="{ 'threshold-quick-active': Number(thresholdInput) === 5 }" @click="thresholdInput = 5">{{ formatBilling(5) }}</button>
					<button type="button" class="threshold-quick" :class="{ 'threshold-quick-active': Number(thresholdInput) === 10 }" @click="thresholdInput = 10">{{ formatBilling(10) }}</button>
				</div>
			</div>
			<template #footer>
				<div class="flex justify-end gap-3">
					<button @click="closeThresholdModal" class="btn btn-secondary btn-sm">取消</button>
					<button class="btn btn-primary btn-sm" :disabled="thresholdSaving || !!thresholdValidationError" @click="saveThreshold">
						<Icon v-if="thresholdSaving" name="refresh" size="sm" class="animate-spin" />
						<Icon v-else name="check" size="sm" />
						{{ thresholdSaving ? '保存中...' : '保存' }}
					</button>
				</div>
			</template>
		</n-modal>
	</div>
</template>

<style scoped>
/* ==========================================
   Pay Result Banners
   ========================================== */
.pay-banner {
	border-radius: 1rem;
	padding: 0.875rem 1.25rem;
	display: flex;
	align-items: center;
	gap: 0.75rem;
}
.pay-banner-success {
	background-color: #ecfdf5;
	border: 1px solid rgba(167, 243, 208, 0.6);
	color: #065f46;
}
.pay-banner-success .pay-banner-icon {
	height: 2rem; width: 2rem; border-radius: 9999px;
	background-color: #d1fae5;
	display: flex; align-items: center; justify-content: center;
	flex-shrink: 0; color: #059669;
}
.pay-banner-fail {
	background-color: #fef2f2;
	border: 1px solid rgba(254, 202, 202, 0.6);
	color: #991b1b;
}
.pay-banner-fail .pay-banner-icon {
	height: 2rem; width: 2rem; border-radius: 9999px;
	background-color: #fee2e2;
	display: flex; align-items: center; justify-content: center;
	flex-shrink: 0; color: #dc2626;
}
.pay-banner-processing {
	background-color: #fffbeb;
	border: 1px solid rgba(252, 211, 77, 0.6);
	color: #92400e;
}
.pay-banner-processing .pay-banner-icon {
	height: 2rem; width: 2rem; border-radius: 9999px;
	background-color: #fef3c7;
	display: flex; align-items: center; justify-content: center;
	flex-shrink: 0; color: #d97706;
}

/* 支付说明（管理员配置，支持 HTML） */
.payment-notice {
	display: flex;
	align-items: flex-start;
	gap: 0.5rem;
	border-radius: 0.75rem;
	background: #fffbeb;
	border: 1px solid rgba(252, 211, 77, 0.6);
	padding: 0.75rem 1rem;
	color: #92400e;
}
.payment-notice-content {
	flex: 1;
	min-width: 0;
	font-size: 0.8125rem;
	line-height: 1.6;
}
.payment-notice-content :deep(p) { margin: 0 0 0.5rem; }
.payment-notice-content :deep(p:last-child) { margin-bottom: 0; }
.payment-notice-content :deep(a) { color: inherit; text-decoration: underline; }
.payment-notice-content :deep(strong) { font-weight: 600; }

.wallet-card {
	background: rgba(255, 255, 255, 0.94);
}

.balance-icon,
.recharge-icon {
	display: flex;
	flex-shrink: 0;
	align-items: center;
	justify-content: center;
	height: 2.5rem;
	width: 2.5rem;
	border-radius: 0.75rem;
}

.balance-icon {
	background: #eef2ff;
	color: #6558d9;
}

.recharge-icon {
	background: #ecfeff;
	color: #0891b2;
}

.currency-badge {
	flex-shrink: 0;
	border: 1px solid var(--color-line);
	border-radius: 9999px;
	background: var(--color-surface-2);
	padding: 0.25rem 0.55rem;
	color: var(--color-ink-3);
	font-size: 0.6875rem;
	font-weight: 700;
}

.balance-value {
	max-width: 100%;
	overflow: hidden;
	color: #172033;
	font-size: 2.25rem;
	font-weight: 750;
	font-variant-numeric: tabular-nums;
	line-height: 1.1;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.frozen-balance-row {
	display: flex;
	align-items: center;
	justify-content: space-between;
	width: 100%;
	border: 1px solid var(--color-line);
	border-radius: 0.75rem;
	background: var(--color-surface-2);
	padding: 0.875rem 1rem;
	transition: border-color 180ms ease, background-color 180ms ease;
}

.frozen-balance-row:hover {
	border-color: #fde68a;
	background: #fffbeb;
}

.threshold-row {
	display: flex;
	align-items: center;
	justify-content: space-between;
	width: 100%;
	border: 1px solid var(--color-line);
	border-radius: 0.75rem;
	background: var(--color-surface-2);
	padding: 0.875rem 1rem;
	transition: border-color 180ms ease, background-color 180ms ease;
}
.threshold-row:hover {
	border-color: #99f6e4;
	background: #f0fdfa;
}

.threshold-note {
	display: flex;
	align-items: flex-start;
	gap: 0.5rem;
	border-radius: 0.75rem;
	background: #f0fdfa;
	padding: 0.65rem 0.75rem;
	color: #0f766e;
}
.threshold-note p {
	font-size: 0.75rem;
	line-height: 1.5;
}

.threshold-quick {
	border: 1px solid var(--color-line);
	border-radius: 0.5rem;
	background: rgba(255, 255, 255, 0.72);
	padding: 0.375rem 0.875rem;
	font-size: 0.8125rem;
	font-weight: 600;
	color: var(--color-ink-2);
	transition: border-color 180ms ease, background-color 180ms ease, color 180ms ease;
}
.threshold-quick:hover {
	border-color: #99f6e4;
	color: #0d9488;
}
.threshold-quick-active {
	border-color: #5eead4;
	background: #f0fdfa;
	color: #0d9488;
}

.amount-pill {
	display: flex;
	min-height: 3.75rem;
	flex-direction: column;
	align-items: center;
	justify-content: center;
	border: 1px solid var(--color-line);
	border-radius: 0.75rem;
	background: rgba(255, 255, 255, 0.72);
	color: var(--color-ink-2);
	font-size: 0.9375rem;
	font-weight: 700;
	transition: border-color 180ms ease, background-color 180ms ease, box-shadow 180ms ease, color 180ms ease;
}

.amount-pill small { margin-right: 0.125rem; font-size: 0.6875rem; font-weight: 500; }
.amount-pill em { margin-top: 0.15rem; color: #059669; font-size: 0.5625rem; font-style: normal; font-weight: 700; }
.amount-pill:hover { border-color: #99f6e4; color: #0d9488; }
.amount-pill-active {
	border-color: #5eead4;
	background: #f0fdfa;
	box-shadow: 0 0 0 3px rgba(20, 184, 166, 0.08);
	color: #0d9488;
}

.pay-method-card {
	display: flex;
	min-width: 0;
	min-height: 3.5rem;
	align-items: center;
	gap: 0.625rem;
	border: 1px solid var(--color-line);
	border-radius: 0.75rem;
	background: rgba(255, 255, 255, 0.72);
	padding: 0.625rem 0.75rem;
	transition: border-color 180ms ease, background-color 180ms ease, box-shadow 180ms ease;
}

.pay-method-card:hover { border-color: #99f6e4; }
.pay-method-card-active {
	border-color: #5eead4;
	background: #f0fdfa;
	box-shadow: 0 0 0 3px rgba(20, 184, 166, 0.08);
}

.pay-method-icon {
	display: flex;
	height: 2rem;
	width: 2rem;
	flex-shrink: 0;
	align-items: center;
	justify-content: center;
	border-radius: 0.625rem;
	color: white;
	font-size: 0.6875rem;
	font-weight: 700;
}

.pay-method-icon-alipay { background: #1677ff; }
.pay-method-icon-wxpay { background: #07c160; }
.pay-method-icon-default { background: #64748b; }

.recharge-summary {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 1rem;
	border-top: 1px solid var(--color-line-soft);
	padding-top: 1.25rem;
}

.recharge-note {
	display: flex;
	align-items: flex-start;
	gap: 0.5rem;
	border-radius: 0.75rem;
	background: var(--color-surface-2);
	padding: 0.65rem 0.75rem;
	color: var(--color-ink-3);
}

.recharge-note p { font-size: 0.6875rem; line-height: 1.5; }

/* ==========================================
   Transitions
   ========================================== */
.fade-enter-active { transition: all 0.3s ease-out; }
.fade-leave-active { transition: all 0.2s ease-in; }
.fade-enter-from, .fade-leave-to { opacity: 0; transform: translateY(-4px); }

/* ==========================================
   Page entrance animation
   ========================================== */
.wallet-page > * {
	animation: fade-in 0.4s ease-out both;
}
.wallet-page > *:nth-child(1) { animation-delay: 0ms; }
.wallet-page > *:nth-child(2) { animation-delay: 60ms; }
.wallet-page > *:nth-child(3) { animation-delay: 120ms; }

@keyframes fade-in {
	from { opacity: 0; transform: translateY(8px); }
	to { opacity: 1; transform: translateY(0); }
}

@media (prefers-reduced-motion: reduce) {
	.wallet-page > * { animation: none !important; }
}

/* ==========================================
   暗色主题：浅色实底（-50/-100 系）换半透明色块，文字提亮一档
   ========================================== */
body[data-theme='dark'] .balance-value { color: var(--color-ink); }

body[data-theme='dark'] .pay-banner-success {
	background-color: rgba(16, 185, 129, 0.1);
	border-color: rgba(16, 185, 129, 0.3);
	color: #6ee7b7;
}
body[data-theme='dark'] .pay-banner-success .pay-banner-icon {
	background-color: rgba(16, 185, 129, 0.2);
	color: #34d399;
}
body[data-theme='dark'] .pay-banner-fail {
	background-color: rgba(239, 68, 68, 0.1);
	border-color: rgba(239, 68, 68, 0.3);
	color: #fca5a5;
}
body[data-theme='dark'] .pay-banner-fail .pay-banner-icon {
	background-color: rgba(239, 68, 68, 0.2);
	color: #f87171;
}
body[data-theme='dark'] .pay-banner-processing {
	background-color: rgba(245, 158, 11, 0.1);
	border-color: rgba(245, 158, 11, 0.3);
	color: #fcd34d;
}
body[data-theme='dark'] .pay-banner-processing .pay-banner-icon {
	background-color: rgba(245, 158, 11, 0.2);
	color: #fbbf24;
}
body[data-theme='dark'] .payment-notice {
	background: rgba(245, 158, 11, 0.08);
	border-color: rgba(252, 211, 77, 0.25);
	color: #fcd34d;
}

body[data-theme='dark'] .wallet-card { background: var(--glass-bg); }
body[data-theme='dark'] .balance-icon {
	background: rgba(139, 92, 246, 0.15);
	color: #a78bfa;
}
body[data-theme='dark'] .recharge-icon {
	background: rgba(6, 182, 212, 0.15);
	color: #22d3ee;
}

body[data-theme='dark'] .frozen-balance-row:hover {
	border-color: rgba(245, 158, 11, 0.35);
	background: rgba(245, 158, 11, 0.08);
}
body[data-theme='dark'] .threshold-row:hover {
	border-color: rgba(45, 212, 191, 0.35);
	background: rgba(20, 184, 166, 0.08);
}
body[data-theme='dark'] .threshold-note {
	background: rgba(20, 184, 166, 0.08);
	color: #2dd4bf;
}
body[data-theme='dark'] .threshold-quick { background: var(--color-surface-2); }
body[data-theme='dark'] .threshold-quick:hover {
	border-color: rgba(45, 212, 191, 0.4);
	color: #2dd4bf;
}
body[data-theme='dark'] .threshold-quick-active {
	border-color: rgba(94, 234, 212, 0.5);
	background: rgba(20, 184, 166, 0.1);
	color: #2dd4bf;
}

body[data-theme='dark'] .amount-pill { background: var(--color-surface-2); }
body[data-theme='dark'] .amount-pill em { color: #34d399; }
body[data-theme='dark'] .amount-pill:hover {
	border-color: rgba(45, 212, 191, 0.4);
	color: #2dd4bf;
}
body[data-theme='dark'] .amount-pill-active {
	border-color: rgba(94, 234, 212, 0.5);
	background: rgba(20, 184, 166, 0.1);
	color: #2dd4bf;
}

body[data-theme='dark'] .pay-method-card { background: var(--color-surface-2); }
body[data-theme='dark'] .pay-method-card:hover { border-color: rgba(45, 212, 191, 0.4); }
body[data-theme='dark'] .pay-method-card-active {
	border-color: rgba(94, 234, 212, 0.5);
	background: rgba(20, 184, 166, 0.1);
}
</style>
