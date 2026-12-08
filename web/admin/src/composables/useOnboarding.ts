import { ref } from 'vue'
import { useAuthStore } from '@/stores/auth'

// 引导内容版本：步骤/文案有大改时递增，可让所有管理员重新看一次
const GUIDE_VERSION = 1

const STORAGE_PREFIX = 'admin_onboarding:'

// 模块级单例：布局（首次自动弹出）与用户下拉菜单（手动重开）共享同一份可见状态
const guideVisible = ref(false)

interface StoredOnboarding {
	version: number
	dismissed: boolean
}

// localStorage 读写带 try/catch 兜底（隐私模式等场景下静默降级），模式对齐 stores/theme.ts
function readStored(userId: number): StoredOnboarding | null {
	try {
		const raw = localStorage.getItem(STORAGE_PREFIX + userId)
		if (!raw) return null
		const parsed = JSON.parse(raw)
		if (typeof parsed?.version !== 'number') return null
		return parsed as StoredOnboarding
	} catch {
		return null
	}
}

function currentUserId(): number | null {
	const auth = useAuthStore()
	return auth.user?.id ?? null
}

/** 是否需要自动弹出：从未看过，或看的是旧版本引导 */
function isFirstVisit(userId?: number): boolean {
	const uid = userId ?? currentUserId()
	if (uid == null) return false
	const stored = readStored(uid)
	return !stored || stored.version < GUIDE_VERSION
}

/** 任意关闭（跳过/X/ESC/遮罩点击）都视为“看过了”，之后不再自动弹出 */
function markDismissed(userId?: number): void {
	const uid = userId ?? currentUserId()
	if (uid == null) return
	try {
		localStorage.setItem(
			STORAGE_PREFIX + uid,
			JSON.stringify({ version: GUIDE_VERSION, dismissed: true }),
		)
	} catch {
		// 存不进去就只影响下次还会再弹，无伤大雅
	}
}

function openGuide(): void {
	guideVisible.value = true
}

function closeGuide(): void {
	guideVisible.value = false
}

export function useOnboarding() {
	return { guideVisible, isFirstVisit, markDismissed, openGuide, closeGuide }
}
