// 语言匹配纯函数（不依赖任何应用模块，便于单测）
// 规则与后端 internal/i18n 保持一致：
//   所有 zh* → zh-CN；所有 en* → en-US；其他语言交给下一个候选；都不匹配用兜底语言
export const SUPPORTED = ['zh-CN', 'en-US'] as const
export type Locale = (typeof SUPPORTED)[number]
export const FALLBACK: Locale = 'zh-CN'

/** 单个语言标签匹配；不支持的标签返回 null */
export function matchLocale(tag: string): Locale | null {
	const s = tag.trim().toLowerCase()
	if (s === 'zh' || s.startsWith('zh-')) return 'zh-CN'
	if (s === 'en' || s.startsWith('en-')) return 'en-US'
	return null
}

/** 本地选择 > 浏览器偏好列表 > 兜底语言 */
export function resolveLocale(stored: string | null, browser: readonly string[]): Locale {
	if (stored && (SUPPORTED as readonly string[]).includes(stored)) return stored as Locale
	for (const tag of browser) {
		const hit = matchLocale(tag)
		if (hit) return hit
	}
	return FALLBACK
}
