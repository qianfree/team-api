<script setup lang="ts">
import { computed } from 'vue'
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
import { tr } from '@/i18n'
const values = useFormValues()

// 计算 CNY→USD（直接读取存储值）
const computedCnyToUsd = computed(() => {
	const cnyToUsd = Number(values['payment_exchange_rate_cny_to_usd'])
	return cnyToUsd > 0 ? cnyToUsd : 0
})

// 同步 USD→CNY 到底层存储的 CNY→USD
function updateCnyToUsd(usdToCny: number | undefined) {
	if (!usdToCny || usdToCny <= 0) {
		values['payment_exchange_rate_cny_to_usd'] = 0
		return
	}
	// 存储倒数（CNY→USD = 1 / USD→CNY）
	values['payment_exchange_rate_cny_to_usd'] = 1 / usdToCny
}

// 充值折扣 JSON 示例（纯 ASCII，随词条占位符注入帮助文案）
const DISCOUNT_EXAMPLE = '{"100":0.9}'
</script>

<template>
	<div class="tab-content">
		<!-- 基础设置 -->
		<SettingsSection :title="$t('system.settingsPayment.sectionBasic')" size="half">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsPayment.labelCurrency')" :help="$t('system.settingsPayment.helpCurrency')">
					<AInput :model-value="values['billing_currency'] || 'USD'" disabled style="width: 100%" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsPayment.labelMinTopup')">
					<AInputNumber
						:model-value="values['payment_min_topup'] as number"
						@change="(v: number | undefined) => values['payment_min_topup'] = v"
						:min="1" style="width: 100%"
					/>
				</AFormItem>
				<AFormItem :label="$t('system.settingsPayment.labelCallbackUrl')" :help="$t('system.settingsPayment.helpCallbackUrl')" class="field-full">
					<AInput v-model="values['payment_callback_base_url']" placeholder="https://api.example.com" />
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 货币兑换 -->
		<SettingsSection :title="$t('system.settingsPayment.sectionExchange')" size="half">
			<div class="section-grid">
				<AFormItem label="USD → CNY" :help="$t('system.settingsPayment.helpUsdToCny')">
					<AInputNumber
						:model-value="(1 / (values['payment_exchange_rate_cny_to_usd'] as number || 0.14)) as number"
						@change="updateCnyToUsd"
						:min="0.01" :max="1000" :step="0.01" :precision="4"
						style="width: 100%"
					/>
				</AFormItem>
				<AFormItem label="CNY → USD" :help="$t('system.settingsPayment.helpCnyToUsd')">
					<AInput :model-value="computedCnyToUsd.toFixed(6)" disabled style="width: 100%" />
				</AFormItem>
				<div class="field-full exchange-hint">
					{{ $t('system.settingsPayment.exchangeHint') }}
				</div>
			</div>
		</SettingsSection>

		<!-- 充值选项 -->
		<SettingsSection :title="$t('system.settingsPayment.sectionTopupOptions')">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsPayment.labelAmountOptions')" :help="$t('system.settingsPayment.helpAmountOptions')" class="field-full">
					<ATextarea
						v-model="values['payment_amount_options']"
						:auto-size="{ minRows: 2, maxRows: 4 }"
						placeholder='[10, 20, 50, 100, 200, 500]'
					/>
				</AFormItem>
				<AFormItem :label="$t('system.settingsPayment.labelDiscount')" :help="$t('system.settingsPayment.helpDiscount', { example: DISCOUNT_EXAMPLE })" class="field-full">
					<ATextarea
						v-model="values['payment_amount_discount']"
						:auto-size="{ minRows: 2, maxRows: 4 }"
						placeholder='{"100": 0.9, "500": 0.85}'
					/>
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 支付说明 -->
		<SettingsSection :title="$t('system.settingsPayment.sectionNotice')">
			<div class="section-grid">
				<AFormItem
					:label="$t('system.settingsPayment.labelNotice')"
					:help="$t('system.settingsPayment.helpNotice')"
					class="field-full"
				>
					<ATextarea
						v-model="values['payment_notice']"
						:auto-size="{ minRows: 3, maxRows: 10 }"
						:placeholder="$t('system.settingsPayment.placeholderNotice')"
					/>
				</AFormItem>
			</div>
		</SettingsSection>
	</div>
</template>

<style scoped>
@import './common.css';
.exchange-hint {
	font-size: 12px;
	color: var(--ta-text-tertiary);
	line-height: 1.6;
}
</style>
