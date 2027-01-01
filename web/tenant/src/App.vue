<template>
	<n-config-provider :theme="naiveTheme" :theme-overrides="naiveOverrides" :locale="naiveLocale" :date-locale="naiveDateLocale">
		<n-message-provider>
			<n-dialog-provider>
				<n-modal-provider>
					<TopProgress />
					<router-view />
				</n-modal-provider>
			</n-dialog-provider>
		</n-message-provider>
	</n-config-provider>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { zhCN, dateZhCN, enUS, dateEnUS, darkTheme } from 'naive-ui'
import TopProgress from '@/components/common/TopProgress.vue'
import { themeOverrides, darkThemeOverrides } from '@/utils/naiveTheme'
import { useThemeStore } from '@/stores/theme'
import { currentLocale } from '@/i18n'

const themeStore = useThemeStore()
// 挂载前同步一次主题（正常路径 index.html 防闪烁脚本已挂好 body[data-theme]，
// 这里补上系统偏好监听，auto 模式下系统切换主题实时生效）
themeStore.init()

// naive-ui 组件库暗色：darkTheme + 暗色专属 overrides（面板/表头对齐青绿暗色系）
const naiveTheme = computed(() => (themeStore.isDark ? darkTheme : null))
const naiveOverrides = computed(() => (themeStore.isDark ? darkThemeOverrides : themeOverrides))

// 组件库语言跟随 i18n（切换语言 = 整页刷新，普通求值即可，无需响应式）
const isEn = currentLocale() === 'en-US'
const naiveLocale = isEn ? enUS : zhCN
const naiveDateLocale = isEn ? dateEnUS : dateZhCN
</script>
