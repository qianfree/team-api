// 构建发版后旧 hash chunk 失效时自动整页刷新加载新版本；标记防止刷新死循环
const CHUNK_RELOAD_KEY = 'spa_stale_chunk_reloaded'

export function reloadOnStaleChunk() {
	if (!sessionStorage.getItem(CHUNK_RELOAD_KEY)) {
		sessionStorage.setItem(CHUNK_RELOAD_KEY, '1')
		window.location.reload()
	}
}

/** 页面成功启动后清除标记，后续每次发版仍可各自动刷新一次 */
export function clearStaleChunkFlag() {
	sessionStorage.removeItem(CHUNK_RELOAD_KEY)
}
