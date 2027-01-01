// 应用装配与挂载：由 main.ts 在词典就绪后动态加载，保证路由/业务模块
// 在 import 时（模块级常量、meta.title 求值）即可调用 tr()
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ArcoVue, { addI18nMessages, useLocale } from '@arco-design/web-vue'
import arcoEnUS from '@arco-design/web-vue/es/locale/lang/en-us'
import App from './App.vue'
import router from './router'
import { i18n, currentLocale } from '@/i18n'
import { reloadOnStaleChunk } from './chunkReload'

// Arco 命令式组件（Modal.confirm / Message 等）不走 ConfigProvider，
// 需全局注册英文语言包；组件树内的语言见 App.vue 的 :locale
if (currentLocale() === 'en-US') {
	addI18nMessages({ 'en-US': arcoEnUS })
	useLocale('en-US')
}

router.onError((error) => {
	const msg = String(error instanceof Error ? error.message : error)
	if (/Failed to fetch dynamically imported module|Importing a module script failed|error loading dynamically imported module/i.test(msg)) {
		reloadOnStaleChunk()
	}
})

export function mountApp() {
	const app = createApp(App)
	app.config.errorHandler = (error, _instance, info) => {
		console.error('[VueError]', info, error)
	}
	app.use(i18n)
	app.use(createPinia())
	app.use(ArcoVue)
	app.use(router)
	app.mount('#app')
}
