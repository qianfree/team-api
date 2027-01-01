<template>
	<ADropdown trigger="click" position="br" :popup-max-height="false" @select="choose">
		<button
			type="button"
			class="lang-switch-btn"
			:title="tr('common.language.switch')"
			:aria-label="tr('common.language.switch')"
			aria-haspopup="menu"
		>
			<IconLanguage class="lang-switch-icon" />
		</button>
		<template #content>
			<ADoption
				v-for="opt in options"
				:key="opt.value"
				:value="opt.value"
				:class="{ 'lang-switch-active': opt.value === selectedKey }"
			>
				<span>{{ opt.label }}</span>
				<IconCheck v-if="opt.value === selectedKey" class="lang-switch-check" />
			</ADoption>
		</template>
	</ADropdown>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Modal } from '@arco-design/web-vue'
import { IconLanguage, IconCheck } from '@arco-design/web-vue/es/icon'
import { getStoredLocale, switchLocale, tr } from '@/i18n'
import type { Locale } from '@/i18n/locale'

// 登录后的顶栏传 confirm：切换会整页刷新，先确认避免丢失未保存内容；登录前页面直接切换
const props = withDefaults(defineProps<{ confirm?: boolean }>(), { confirm: false })

// 当前选中项 = 本地偏好；未设置时选中「跟随浏览器」（生效语言由浏览器决定）
const selectedKey = computed(() => getStoredLocale() ?? 'auto')

// 语言名称按规范不翻译，始终显示原文
const options = computed(() => [
	{ value: 'auto', label: tr('common.language.followBrowser') },
	{ value: 'zh-CN', label: '简体中文' },
	{ value: 'en-US', label: 'English' },
])

function choose(value: string | number | Record<string, any> | undefined) {
	const key = String(value)
	if (key === selectedKey.value) return
	const next = key === 'auto' ? null : (key as Locale)
	if (props.confirm) {
		Modal.confirm({
			title: tr('common.language.switch'),
			content: tr('common.language.confirmSwitch'),
			okText: tr('common.action.confirm'),
			cancelText: tr('common.action.cancel'),
			onOk: () => switchLocale(next),
		})
		return
	}
	switchLocale(next)
}
</script>

<style scoped>
.lang-switch-btn {
	position: relative;
	display: inline-flex;
	align-items: center;
	justify-content: center;
	width: 34px;
	height: 34px;
	border: none;
	border-radius: 8px;
	color: var(--ta-text-secondary);
	cursor: pointer;
	transition: all var(--ta-duration-fast) var(--ta-ease);
	background: none;
}

.lang-switch-btn:hover {
	color: var(--ta-text-primary);
	background: var(--ta-bg-secondary);
}

.lang-switch-icon {
	font-size: 16px;
}

.lang-switch-active {
	color: rgb(var(--primary-6));
	font-weight: 500;
}

.lang-switch-check {
	margin-left: auto;
}
</style>
