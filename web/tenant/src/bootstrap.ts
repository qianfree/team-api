// 应用装配与挂载：由 main.ts 在词典就绪后动态加载，保证路由/业务模块
// 在 import 时（模块级常量、meta.title 求值）即可调用 tr()
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createHead } from '@unhead/vue'
import naive from 'naive-ui'
import App from './App.vue'
import router from './router'
import { i18n } from '@/i18n'
import { reloadOnStaleChunk } from './chunkReload'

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
	app.use(createHead())
	app.use(createPinia())
	app.use(router)
	app.use(naive)
	app.mount('#app')
}
