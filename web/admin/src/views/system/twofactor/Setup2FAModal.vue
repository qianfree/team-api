<script setup lang="ts">
import { ref, computed, watch, onUnmounted, nextTick } from 'vue'
import { Message } from '@arco-design/web-vue'
import { I18nT } from 'vue-i18n'
import { IconRefresh, IconCopy, IconRight, IconSafe, IconCheck } from '@arco-design/web-vue/es/icon'
import qrcode from 'qrcode-generator'
import request, { extractApiError } from '@/utils/request'
import { tr } from '@/i18n'
import { announce } from '@/utils/announce'
import BackupCodesPanel from './BackupCodesPanel.vue'

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{
	(e: 'update:visible', v: boolean): void
	(e: 'done'): void
}>()

// ── 步骤状态：1 扫码绑定 / 2 验证启用 / 3 保存恢复码 ──
const step = ref(1)
const setupLoading = ref(false)
const secret = ref('')
const otpauthUri = ref('')
const qrDataUrl = ref('')
const expiresAt = ref(0)
const now = ref(Date.now())
let timer: number | undefined

const countdownText = computed(() => {
	const left = Math.max(0, Math.floor((expiresAt.value - now.value) / 1000))
	return `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`
})
// pending secret 在后端 Redis 仅存 5 分钟，归零后需重新生成（后端覆盖旧键，安全）
const expired = computed(() => step.value === 1 && expiresAt.value > 0 && now.value >= expiresAt.value)

// 步骤内容是 v-if 整块替换，切换后焦点会掉到 body；把焦点送进新步骤容器并借 group 名播报步骤。
// 回退到前面的步骤（如 2→1）时，旧步骤卸载的 ref(null) 晚于新步骤挂载触发，
// 只记录非空值才能保证 stepEl 始终指向当前挂载的步骤
const stepEl = ref<HTMLElement | null>(null)
function setStepEl(el: unknown) {
	if (el) stepEl.value = el as HTMLElement
}
watch(step, async () => {
	await nextTick()
	stepEl.value?.focus()
})

// ── 步骤 2 ──
const code = ref('')
const password = ref('')
const verifyLoading = ref(false)
const verifyError = ref('')

// ── 步骤 3 ──
const backupCodes = ref<string[]>([])
const savedConfirmed = ref(false)

function startTimer() {
	stopTimer()
	timer = window.setInterval(() => {
		now.value = Date.now()
	}, 1000)
}
function stopTimer() {
	if (timer !== undefined) {
		window.clearInterval(timer)
		timer = undefined
	}
}

function reset() {
	step.value = 1
	secret.value = ''
	otpauthUri.value = ''
	qrDataUrl.value = ''
	expiresAt.value = 0
	code.value = ''
	password.value = ''
	verifyError.value = ''
	backupCodes.value = []
	savedConfirmed.value = false
}

async function copyText(text: string, label = tr('system.twofactor.copied')) {
	try {
		await navigator.clipboard.writeText(text)
		Message.success(label)
		announce(label)
	} catch {
		Message.error(tr('system.twofactor.copyFailed'))
		announce(tr('system.twofactor.copyFailed'))
	}
}

async function fetchSetup() {
	setupLoading.value = true
	try {
		const { data } = await request.post('/admin/security/2fa/setup', {}, { _suppressErrorMsg: true })
		secret.value = data.data.secret
		otpauthUri.value = data.data.uri
		// 本地渲染二维码：otpauth URI 内嵌密钥，绝不能提交给第三方 QR 图片服务
		const qr = qrcode(0, 'M')
		qr.addData(otpauthUri.value)
		qr.make()
		qrDataUrl.value = qr.createDataURL(6, 8)
		expiresAt.value = Date.now() + 300_000
	} catch (e) {
		const msg = extractApiError(e)?.message || tr('system.twofactor.genFailed')
		Message.error(msg)
		announce(msg)
		closeModal()
	} finally {
		setupLoading.value = false
	}
}

watch(
	() => props.visible,
	(v) => {
		if (v) {
			reset()
			startTimer()
			fetchSetup()
		} else {
			stopTimer()
		}
	},
)
onUnmounted(stopTimer)

function closeModal() {
	emit('update:visible', false)
}

function goStep2() {
	step.value = 2
}

function goStep1() {
	// 上一步：密钥仍在有效期，无需重新 setup
	step.value = 1
	verifyError.value = ''
}

async function onEnable() {
	if (!/^\d{6}$/.test(code.value)) {
		verifyError.value = tr('system.twofactor.code6Required')
		return
	}
	if (!password.value) {
		verifyError.value = tr('system.profile.currentPasswordRequired')
		return
	}
	verifyLoading.value = true
	verifyError.value = ''
	try {
		const { data } = await request.post(
			'/admin/security/2fa/enable',
			{ code: code.value, password: password.value },
			{ _suppressErrorMsg: true },
		)
		backupCodes.value = data.data.backup_codes ?? []
		step.value = 3
	} catch (e) {
		const apiErr = extractApiError(e)
		const msg = apiErr?.message || tr('system.twofactor.enableFailed')
		// pending secret 已过期（后端 Redis 无暂存）→ 回步骤 1 重新生成密钥。
		// 凭错误码判断（多语言下错误文案会变，不能按文案匹配）
		if (apiErr?.code === 10421 /* CodeTotpSetupExpired */) {
			Message.warning(tr('system.twofactor.expiredRegen'))
			announce(tr('system.twofactor.expiredRegen'))
			step.value = 1
			code.value = ''
			password.value = ''
			fetchSetup()
		} else {
			verifyError.value = msg
		}
	} finally {
		verifyLoading.value = false
	}
}

function finish() {
	closeModal()
	emit('done')
}
</script>

<template>
	<a-modal
		:visible="props.visible"
		:title="$t('system.twofactor.enableBtn')"
		:width="640"
		:mask-closable="false"
		:footer="false"
		@update:visible="(v: boolean) => emit('update:visible', v)"
	>
		<div class="setup-wizard">
			<a-steps :current="step" size="small" class="wizard-steps" change-on-click>
				<a-step>{{ $t('system.twofactor.step1') }}</a-step>
				<a-step>{{ $t('system.twofactor.step2') }}</a-step>
				<a-step>{{ $t('system.twofactor.step3') }}</a-step>
			</a-steps>

			<!-- 步骤 1：扫码绑定（左右分栏） -->
			<div v-if="step === 1" :ref="setStepEl" tabindex="-1" role="group" :aria-label="$t('system.twofactor.ariaStep1')" class="step-body step-body--row">
				<div class="qr-col">
					<div class="qr-box" :class="{ 'is-expired': expired }">
						<a-spin v-if="setupLoading" />
						<img v-else-if="qrDataUrl" :src="qrDataUrl" :alt="$t('system.twofactor.qrAlt')" />
						<div v-if="expired" role="status" class="qr-mask">
							<div class="qr-mask__text">{{ $t('system.twofactor.qrExpired') }}</div>
							<a-button size="small" type="primary" :loading="setupLoading" @click="fetchSetup"><template #icon><IconRefresh /></template>{{ $t('system.twofactor.regenSecret') }}</a-button>
						</div>
					</div>
					<div class="qr-countdown">{{ $t('system.twofactor.countdown', { time: countdownText }) }}</div>
				</div>
				<div class="secret-col">
					<p class="hint">
						<I18nT keypath="system.twofactor.hintScan" tag="span" scope="global">
							<template #app><b>{{ $t('system.twofactor.hintScanApp') }}</b></template>
						</I18nT>
					</p>
					<div class="secret-box">
						<code>{{ secret }}</code>
						<a-button size="mini" @click="copyText(secret, tr('system.twofactor.copiedSecret'))"><template #icon><IconCopy /></template>{{ $t('system.common.copy') }}</a-button>
					</div>
					<p class="hint dim">{{ $t('system.twofactor.hintBind') }}</p>
				</div>
			</div>

			<!-- 步骤 2：验证启用（单列表单） -->
			<div v-if="step === 2" :ref="setStepEl" tabindex="-1" role="group" :aria-label="$t('system.twofactor.ariaStep2')" class="step-body">
				<a-alert type="info">
					{{ $t('system.twofactor.verifyInfo') }}
				</a-alert>
				<a-form layout="vertical">
					<a-form-item :label="$t('system.twofactor.labelTotpCode')">
						<a-input
							v-model="code"
							:placeholder="$t('system.twofactor.codePlaceholder')"
							:max-length="6"
							:input-attrs="{ inputmode: 'numeric', autocomplete: 'one-time-code' }"
						/>
					</a-form-item>
					<a-form-item :label="$t('system.profile.labelCurrentPassword')">
						<a-input-password v-model="password" :placeholder="$t('system.profile.currentPasswordRequired')" allow-clear />
					</a-form-item>
				</a-form>
				<div v-if="verifyError" role="alert" class="field-error">{{ verifyError }}</div>
			</div>

			<!-- 步骤 3：保存恢复码（单列） -->
			<div v-if="step === 3" :ref="setStepEl" tabindex="-1" role="group" :aria-label="$t('system.twofactor.ariaStep3')" class="step-body">
				<a-alert type="success" :title="$t('system.twofactor.enabledOnMsg')">
					{{ $t('system.twofactor.successText') }}
				</a-alert>
				<BackupCodesPanel :codes="backupCodes" />
				<a-checkbox v-model="savedConfirmed" class="saved-check">{{ $t('system.twofactor.savedCheck') }}</a-checkbox>
			</div>

			<div class="wizard-footer">
				<template v-if="step === 1">
					<a-button @click="closeModal">{{ $t('common.action.cancel') }}</a-button>
					<a-button type="primary" :disabled="expired || setupLoading || !qrDataUrl" @click="goStep2">
						<template #icon><IconRight /></template>
						{{ $t('system.twofactor.next') }}
					</a-button>
				</template>
				<template v-else-if="step === 2">
					<a-button @click="goStep1">{{ $t('system.twofactor.prev') }}</a-button>
					<a-button type="primary" :loading="verifyLoading" @click="onEnable"><template #icon><IconSafe /></template>{{ $t('system.twofactor.confirmEnable') }}</a-button>
				</template>
				<template v-else>
					<a-button type="primary" :disabled="!savedConfirmed" @click="finish"><template #icon><IconCheck /></template>{{ $t('system.twofactor.finish') }}</a-button>
				</template>
			</div>
		</div>
	</a-modal>
</template>

<style scoped>
.wizard-steps {
	margin-bottom: 20px;
}
/* 步骤内容容器：默认纵向单列 —— 步骤 2/3 都是「提示 + 单列表单/面板」。
   若沿用横向 flex（步骤 1 的分栏写法），alert 会被压成左侧窄条、复选框被挤到
   只剩十几像素宽，文字逐字换行。只有步骤 1 需要左右分栏，故拆出 --row 修饰符。 */
.step-body {
	display: flex;
	flex-direction: column;
	gap: 14px;
	min-height: 240px;
}
.step-body--row {
	flex-direction: row;
	gap: 20px;
}
.step-body:focus {
	/* tabindex=-1 仅接受程序化聚焦（步骤切换时移动焦点），不参与 Tab 序，去掉焦点环不影响键盘用户 */
	outline: none;
}
.qr-col {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 8px;
	flex-shrink: 0;
}
.qr-box {
	position: relative;
	width: 200px;
	height: 200px;
	display: flex;
	align-items: center;
	justify-content: center;
	background: var(--ta-bg-card);
	border: 1px solid var(--ta-border-light);
	border-radius: 8px;
	overflow: hidden;
}
.qr-box img {
	width: 184px;
	height: 184px;
}
.qr-mask {
	position: absolute;
	inset: 0;
	display: flex;
	flex-direction: column;
	align-items: center;
	justify-content: center;
	gap: 10px;
	background: rgba(255, 255, 255, 0.92);
}
.qr-mask__text {
	font-size: 13px;
	color: var(--ta-text-secondary, var(--ta-text-tertiary));
}
.qr-countdown {
	font-size: 12px;
	color: var(--ta-text-tertiary);
}
.secret-col {
	flex: 1;
	min-width: 0;
}
.hint {
	font-size: 13px;
	line-height: 1.7;
	color: var(--ta-text-secondary, var(--ta-text-secondary));
	margin: 0 0 12px;
}
.hint.dim {
	color: var(--ta-text-tertiary);
}
.secret-box {
	display: flex;
	align-items: center;
	gap: 8px;
	padding: 10px 12px;
	background: var(--color-fill-1);
	border-radius: 6px;
	margin-bottom: 12px;
}
.secret-box code {
	flex: 1;
	font-size: 13px;
	word-break: break-all;
	user-select: all;
}
.field-error {
	margin-top: 4px;
	font-size: 13px;
	color: rgb(var(--danger-6));
}
.saved-check {
	display: flex;
	align-items: center;
	padding: 10px 12px;
	background: var(--ta-bg-secondary);
	border-radius: 8px;
	font-size: 13px;
}
.wizard-footer {
	display: flex;
	justify-content: flex-end;
	gap: 8px;
	margin-top: 16px;
	padding-top: 16px;
	border-top: 1px solid var(--ta-border-lighter);
}

@media (max-width: 600px) {
	.step-body--row {
		flex-direction: column;
		align-items: center;
	}
}
</style>
