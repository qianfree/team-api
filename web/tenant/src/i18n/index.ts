// 租户控制台 i18n 入口：语言检测、词典加载、切换
// 约束：本目录不得引用 request.ts / store / router，否则业务模块会在词典就绪前加载
import axios from 'axios'
import { createI18n } from 'vue-i18n'
import { FALLBACK, resolveLocale, type Locale } from './locale'

const STORAGE_KEY = 'tenant_locale'

// 动态导入：只下载当前语言的词典分片
const loaders = {
	'zh-CN': () => import('@/locales/zh-CN'),
	'en-US': () => import('@/locales/en-US'),
}

export const i18n = createI18n({
	legacy: false,
	globalInjection: true, // 模板里可用 $t
	locale: FALLBACK,
	fallbackLocale: FALLBACK,
	messages: {} as Record<string, any>,
})

/** 本地存储的语言偏好；null 表示跟随浏览器 */
export function getStoredLocale(): string | null {
	try {
		return localStorage.getItem(STORAGE_KEY)
	} catch {
		return null
	}
}

export function currentLocale(): Locale {
	return i18n.global.locale.value as Locale
}

/** 应用启动时调用：解析语言 → 加载词典 → 设置请求头。必须先于业务模块加载 */
export async function setupI18n(): Promise<void> {
	const locale = resolveLocale(getStoredLocale(), navigator.languages ?? [navigator.language])
	const mod = await loaders[locale]()
	i18n.global.setLocaleMessage(locale, mod.default)
	i18n.global.locale.value = locale
	document.documentElement.lang = locale
	// 此后创建的 axios 实例（request.ts、doRefresh、裸 axios.get）都会继承该默认头
	axios.defaults.headers.common['Accept-Language'] = locale
}

/** 切换语言：持久化偏好后整页刷新（模块级常量只计算一次，不做成响应式）。传 null 恢复跟随浏览器 */
export function switchLocale(next: Locale | null): void {
	try {
		if (next) localStorage.setItem(STORAGE_KEY, next)
		else localStorage.removeItem(STORAGE_KEY)
	} catch {
		// 存储不可用时本次切换无法保留，仍刷新以应用当次选择
	}
	window.location.reload()
}

/** 脚本中使用；模板中使用 $t。命名避开代码里大量存在的局部变量 t（tenant/task/tab） */
export const tr = i18n.global.t
