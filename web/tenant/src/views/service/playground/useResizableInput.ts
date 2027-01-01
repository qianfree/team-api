import { ref, onBeforeUnmount } from 'vue'

interface Options {
	/** 输入框（textarea）最小高度，px */
	min: number
	/** 输入框最大高度，px */
	max: number
	/** 读取 textarea 当前实际高度：自动增高模式下，拖拽起点取自它 */
	getCurrent: () => number
	/** 动态上限（如随容器高度收缩）；最终上限取 max 与它的较小者，且不低于 min */
	getCeiling?: () => number
	/** 传入后把手动高度持久化到 localStorage，刷新后保留 */
	storageKey?: string
}

/** 键盘方向键每次调整的步长，px */
const KEY_STEP = 24

/**
 * 拖拽输入框上边缘调整高度。
 *
 * height 为 null 表示「自动高度」（随内容增长，由 PromptInput 的 autosize 负责）；
 * 一旦手动拖拽/键盘调整，就变为固定像素值，内容超出时在框内滚动；reset() 回到自动高度。
 * 用 Pointer Events + setPointerCapture：鼠标拖出热区、触屏拖动都不会丢事件。
 */
export function useResizableInput(opts: Options) {
	const { min, max } = opts

	function restore(): number | null {
		if (!opts.storageKey) return null
		try {
			const raw = localStorage.getItem(opts.storageKey)
			if (!raw) return null
			const n = Number(raw)
			return Number.isFinite(n) ? Math.min(max, Math.max(min, Math.round(n))) : null
		} catch {
			return null
		}
	}

	function persist() {
		if (!opts.storageKey) return
		try {
			if (height.value == null) localStorage.removeItem(opts.storageKey)
			else localStorage.setItem(opts.storageKey, String(height.value))
		} catch {
			// localStorage 不可用（隐私模式等）时静默忽略，仅本次会话有效
		}
	}

	const height = ref<number | null>(restore())
	const isDragging = ref(false)

	/** 当前允许的上限：固定上限与动态上限取小，且不低于下限 */
	function ceiling(): number {
		const dynamic = opts.getCeiling?.() ?? max
		return Math.max(min, Math.min(max, dynamic))
	}

	function clamp(v: number): number {
		return Math.round(Math.min(ceiling(), Math.max(min, v)))
	}

	let startY = 0
	let startH = 0
	let prevUserSelect = ''
	let prevCursor = ''

	function lockPage() {
		// 拖拽期间禁止选中文字并固定光标，避免划过消息区时选中一大片文本
		prevUserSelect = document.body.style.userSelect
		prevCursor = document.body.style.cursor
		document.body.style.userSelect = 'none'
		document.body.style.cursor = 'row-resize'
	}

	function unlockPage() {
		document.body.style.userSelect = prevUserSelect
		document.body.style.cursor = prevCursor
	}

	function onPointerDown(e: PointerEvent) {
		if (e.button !== 0) return
		e.preventDefault()
		;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
		startY = e.clientY
		startH = opts.getCurrent()
		isDragging.value = true
		lockPage()
	}

	function onPointerMove(e: PointerEvent) {
		if (!isDragging.value) return
		// 向上拖 = 变高：起点 Y 减当前 Y 为正
		height.value = clamp(startH + (startY - e.clientY))
	}

	function endDrag() {
		if (!isDragging.value) return
		isDragging.value = false
		unlockPage()
		persist()
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return
		e.preventDefault()
		const base = height.value ?? opts.getCurrent()
		height.value = clamp(base + (e.key === 'ArrowUp' ? KEY_STEP : -KEY_STEP))
		persist()
	}

	function reset() {
		height.value = null
		persist()
	}

	onBeforeUnmount(() => {
		if (isDragging.value) unlockPage()
	})

	return {
		height,
		isDragging,
		min,
		max,
		onPointerDown,
		onPointerMove,
		onPointerUp: endDrag,
		onPointerCancel: endDrag,
		onKeydown,
		reset,
	}
}
