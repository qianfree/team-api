import { ref } from 'vue'

/**
 * 文档页复制反馈状态：同页多个复制按钮各持一个 key，
 * 复制成功后对应 key 保持「已复制」2 秒再自动复位。
 */
export function useCopyKey() {
	const copiedKey = ref('')
	let timer: ReturnType<typeof setTimeout> | undefined

	async function copy(text: string, key = text) {
		try {
			await navigator.clipboard.writeText(text)
			copiedKey.value = key
			clearTimeout(timer)
			timer = setTimeout(() => { copiedKey.value = '' }, 2000)
		} catch (e) {
			console.error(e)
		}
	}

	return { copiedKey, copy }
}
