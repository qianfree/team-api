// 启动引导：只做词典加载与旧分片自愈监听，应用装配在 bootstrap.ts（动态导入）
// 关键顺序：i18n 词典必须先于 router/业务模块加载，模块级常量在 import 时即调用 tr()
import { setupI18n } from '@/i18n'
import { reloadOnStaleChunk, clearStaleChunkFlag } from './chunkReload'
import './styles/main.css'

declare const __APP_VERSION__: string

console.log(
	'%c Team-API %c ' + __APP_VERSION__ + ' %c Tenant ',
	'background: #7b8ff5; color: white; padding: 4px 8px; border-radius: 4px 0 0 4px; font-weight: bold;',
	'background: #6d80f0; color: white; padding: 4px 8px;',
	'background: #4b58c0; color: white; padding: 4px 8px; border-radius: 0 4px 4px 0;',
)
console.log(
	'%cAGPL-3.0-or-later 开源协议',
	'color: #666;',
)
console.log(
	'%cCopyright © 2026 qianfree',
	'color: #666;',
)
console.log(
	'%chttps://github.com/qianfree/team-api',
	'color: #666;',
)

// 监听必须先于下方动态导入注册
window.addEventListener('vite:preloadError', (event) => {
	event.preventDefault()
	reloadOnStaleChunk()
})

async function start() {
	await setupI18n()
	const { mountApp } = await import('./bootstrap')
	mountApp()
	clearStaleChunkFlag()
}
start().catch((e) => console.error('[Bootstrap]', e))
