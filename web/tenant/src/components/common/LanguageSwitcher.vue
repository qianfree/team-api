<template>
	<div ref="rootRef" class="relative">
		<button
			type="button"
			class="flex h-10 w-10 items-center justify-center rounded-full transition-colors hover:bg-surface-3"
			:title="tr('common.language.switch')"
			:aria-label="tr('common.language.switch')"
			aria-haspopup="menu"
			:aria-expanded="open"
			@click="open = !open"
		>
			<Icon name="language" size="md" />
		</button>
		<transition name="fade">
			<div
				v-if="open"
				class="absolute right-0 z-50 mt-2 w-48 rounded-xl border border-line-soft bg-surface-1 py-1.5 shadow-lg"
				role="menu"
			>
				<button
					v-for="opt in options"
					:key="opt.value ?? 'auto'"
					type="button"
					role="menuitemradio"
					:aria-checked="opt.value === selected"
					class="flex w-full items-center justify-between rounded-lg px-3 py-2 text-left text-sm transition-colors hover:bg-surface-3"
					:class="opt.value === selected ? 'font-medium text-primary-600' : 'text-ink-2'"
					@click="choose(opt.value)"
				>
					<span>{{ opt.label }}</span>
					<Icon v-if="opt.value === selected" name="check" size="sm" class="text-primary-600" />
				</button>
			</div>
		</transition>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useDialog } from 'naive-ui'
import Icon from '@/components/common/Icon.vue'
import { getStoredLocale, switchLocale, tr } from '@/i18n'
import type { Locale } from '@/i18n/locale'

// 登录后的顶栏传 confirm：切换会整页刷新，先确认避免丢失未保存内容；登录前页面直接切换
const props = withDefaults(defineProps<{ confirm?: boolean }>(), { confirm: false })

const dialog = useDialog()
const open = ref(false)
const rootRef = ref<HTMLElement | null>(null)

// 当前选中项 = 本地偏好；未设置时选中「跟随浏览器」（生效语言由浏览器决定）
const selected = computed<Locale | null>(() => (getStoredLocale() as Locale | null) ?? null)

// 语言名称按规范不翻译，始终显示原文
const options = computed(() => [
	{ value: null, label: tr('common.language.followBrowser') },
	{ value: 'zh-CN' as const, label: '简体中文' },
	{ value: 'en-US' as const, label: 'English' },
])

function onDocClick(e: MouseEvent) {
	if (rootRef.value && !rootRef.value.contains(e.target as Node)) open.value = false
}
onMounted(() => document.addEventListener('click', onDocClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocClick))

function choose(next: Locale | null) {
	open.value = false
	if (next === selected.value) return
	if (props.confirm) {
		dialog.warning({
			title: tr('common.language.switch'),
			content: tr('common.language.confirmSwitch'),
			positiveText: tr('common.action.confirm'),
			negativeText: tr('common.action.cancel'),
			onPositiveClick: () => switchLocale(next),
		})
		return
	}
	switchLocale(next)
}
</script>
