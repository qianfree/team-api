<script setup lang="ts">
import { reactive, ref } from 'vue'
import { Message } from '@arco-design/web-vue'
import request from '@/utils/request'
import { tr } from '@/i18n'

// JSON 示例中的支付方式名称（示例值，与占位提示共用同一组词条）
const payMethodNameAlipay = tr('finance.epay.exampleAlipay')
const payMethodNameWxpay = tr('finance.epay.exampleWxpay')
// 单行 JSON 样例（错误提示用）
const PAY_METHODS_EXAMPLE = `[{"name":"${payMethodNameAlipay}","type":"alipay","color":"#1677FF"}]`

// 易支付渠道配置卡片：单例配置（每种渠道类型全平台一份），经
// PUT /admin/payment-channels/epay 整体覆盖保存
const props = defineProps<{
	initialConfig: {
		is_enabled: boolean
		pay_address: string
		merchant_id: string
		merchant_key: string
		pay_methods: { name: string; type: string; color: string }[]
		submit_method?: string
	}
}>()

const saving = ref(false)

// 本地编辑副本：保存成功前不影响后端已生效配置
const form = reactive({
	is_enabled: props.initialConfig.is_enabled ?? false,
	pay_address: props.initialConfig.pay_address ?? '',
	merchant_id: props.initialConfig.merchant_id ?? '',
	merchant_key: props.initialConfig.merchant_key ?? '',
	submit_method: props.initialConfig.submit_method ?? 'post',
})

const submitMethodOptions = [
	{ label: tr('finance.epay.methodPost'), value: 'post' },
	{ label: tr('finance.epay.methodGet'), value: 'get' },
]

// 支付方式以 JSON 编辑：各上游网关的 type 取值不一（alipay/wxpay 或站点自定义值），
// 固定下拉无法穷举，直接编辑 JSON 数组最灵活
const payMethodsJSON = ref(formatPayMethods(props.initialConfig.pay_methods))

// 占位示例与错误提示共用同一份 JSON 样例
const payMethodsPlaceholder = `[
  { "name": "${tr('finance.epay.exampleAlipay')}", "type": "alipay", "color": "#1677FF" },
  { "name": "${tr('finance.epay.exampleWxpay')}", "type": "wxpay", "color": "#00C250" }
]`

function formatPayMethods(methods: unknown): string {
	return JSON.stringify(Array.isArray(methods) ? methods : [], null, 2)
}

// 解析并校验支付方式 JSON，非法时弹出对应错误提示并返回 null
function parsePayMethods(): { name: string; type: string; color: string }[] | null {
	let parsed: any
	const text = payMethodsJSON.value.trim()
	try {
		parsed = text === '' ? [] : JSON.parse(text)
	} catch {
		Message.error(tr('finance.epay.jsonInvalid'))
		return null
	}
	if (!Array.isArray(parsed)) {
		Message.error(tr('finance.epay.jsonMustBeArray', { example: PAY_METHODS_EXAMPLE }))
		return null
	}
	for (let i = 0; i < parsed.length; i++) {
		const m = parsed[i]
		if (!m || typeof m !== 'object' || !String(m.name ?? '').trim() || !String(m.type ?? '').trim()) {
			Message.error(tr('finance.epay.jsonItemMissing', { index: i + 1 }))
			return null
		}
	}
	return parsed.map((m: any) => ({
		name: String(m.name).trim(),
		type: String(m.type).trim(),
		color: typeof m.color === 'string' ? m.color : '',
	}))
}

async function save() {
	if (form.is_enabled) {
		if (!form.pay_address.trim() || !form.merchant_id.trim() || !form.merchant_key.trim()) {
			Message.error(tr('finance.epay.enableIncomplete'))
			return
		}
	}
	const methods = parsePayMethods()
	if (!methods) return
	saving.value = true
	try {
		await request.put('/admin/payment-channels/epay', {
			config: JSON.stringify({ ...form, pay_methods: methods }),
		})
		Message.success(tr('finance.epay.saved'))
		// 回填规范化后的 JSON，让界面与实际提交内容保持一致
		payMethodsJSON.value = formatPayMethods(methods)
	} catch {
		// 错误提示由拦截器统一弹出（如启用时回调地址未配置的后端校验）
	} finally {
		saving.value = false
	}
}
</script>

<template>
	<div class="channel-card">
		<div class="channel-head">
			<div>
				<div class="channel-name">{{ $t('finance.payChannels.epay') }}</div>
				<div class="channel-desc">{{ $t('finance.epay.desc') }}</div>
			</div>
			<div class="channel-switch">
				<span class="switch-text">{{ form.is_enabled ? $t('finance.epay.enabledOn') : $t('finance.epay.enabledOff') }}</span>
				<ASwitch v-model="form.is_enabled" />
			</div>
		</div>

		<div class="channel-body">
			<div class="form-grid">
				<AFormItem :label="$t('finance.epay.labelPayAddress')" :help="$t('finance.epay.helpPayAddress')" class="field-full">
					<AInput v-model="form.pay_address" placeholder="https://pay.example.com" allow-clear />
				</AFormItem>
				<AFormItem :label="$t('finance.epay.labelMerchantId')" :help="$t('finance.epay.helpMerchantId')">
					<AInput v-model="form.merchant_id" :placeholder="$t('finance.epay.placeholderMerchantId')" allow-clear />
				</AFormItem>
				<AFormItem :label="$t('finance.epay.labelMerchantKey')" :help="$t('finance.epay.helpMerchantKey')">
					<AInputPassword v-model="form.merchant_key" :placeholder="$t('finance.epay.placeholderMerchantKey')" allow-clear />
				</AFormItem>
				<AFormItem
					:label="$t('finance.epay.labelSubmitMethod')"
					:help="$t('finance.epay.helpSubmitMethod')"
				>
					<ASelect v-model="form.submit_method" :options="submitMethodOptions" />
				</AFormItem>
				<AFormItem
					:label="$t('finance.epay.labelPayMethods')"
					:help="$t('finance.epay.helpPayMethods')"
					class="field-full"
				>
					<ATextarea
						v-model="payMethodsJSON"
						:auto-size="{ minRows: 4, maxRows: 12 }"
						class="pay-methods-json"
						:placeholder="payMethodsPlaceholder"
					/>
				</AFormItem>
			</div>

			<div class="channel-footer">
				<AButton type="primary" :loading="saving" @click="save">{{ $t('finance.epay.save') }}</AButton>
			</div>
		</div>
	</div>
</template>

<style scoped>
.channel-card {
	border: 1px solid var(--color-border-2);
	border-radius: 4px;
	background: var(--color-bg-2);
}

.channel-head {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	padding: 14px 20px;
	border-bottom: 1px solid var(--color-fill-2);
}

.channel-name {
	font-size: 15px;
	font-weight: 600;
	color: var(--color-text-1);
}

.channel-desc {
	font-size: 12px;
	color: var(--color-text-3);
	margin-top: 2px;
}

.channel-switch {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-shrink: 0;
}

.switch-text {
	font-size: 12px;
	color: var(--color-text-3);
}

.channel-body {
	padding: 20px;
}

.form-grid {
	display: grid;
	grid-template-columns: repeat(2, 1fr);
	gap: 16px 28px;
}

.field-full {
	grid-column: 1 / -1;
}

/* JSON 编辑区用等宽字体，多行结构更易读 */
.pay-methods-json :deep(textarea) {
	font-family: ui-monospace, SFMono-Regular, Consolas, 'Courier New', monospace;
	font-size: 13px;
}

.channel-footer {
	display: flex;
	justify-content: flex-end;
	margin-top: 16px;
	padding-top: 14px;
	border-top: 1px solid var(--color-fill-2);
}

/* 移动端：表单字段单列堆叠，头部说明与开关换行，避免内容被挤压 */
@media (max-width: 768px) {
	.channel-head {
		flex-direction: column;
		align-items: flex-start;
	}
	.form-grid {
		grid-template-columns: 1fr;
		gap: 12px;
	}
}
</style>
