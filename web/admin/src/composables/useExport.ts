import { ref } from 'vue'
import { Message } from '@arco-design/web-vue'
import request from '@/utils/request'
import { tr } from '@/i18n'

// 同步导出超限需转后台异步导出的业务码（后端 consts.CodeExportRequiresAsync）
const EXPORT_REQUIRES_ASYNC_CODE = 10420

interface UseExportOptions {
	url: string
	getFilters?: () => Record<string, any>
}

export type ExportFileResult = 'ok' | 'fallback_async' | 'error'

export function useExport(options: UseExportOptions) {
	const exporting = ref(false)

	async function exportFile(format: 'csv' | 'xlsx', silentFallbackError = false): Promise<ExportFileResult> {
		exporting.value = true
		try {
			const params: Record<string, any> = {
				format,
				...options.getFilters?.(),
			}
			const response = await request.get(options.url, {
				params,
				responseType: 'blob',
				timeout: 300000,
				// 超限引导等错误体是 JSON：由下方自行解析提示，避免拦截器把 Blob 当网络异常盲报
				_suppressErrorMsg: true,
			} as any)

			const blob = response.data instanceof Blob
				? response.data
				: new Blob([response.data])

			// Check if server returned JSON error instead of file
			if (blob.type && blob.type.includes('application/json')) {
				const text = await blob.text()
				try {
					const json = JSON.parse(text)
					const msg: string = json.message || tr('layout.export.failed')
					// 凭业务码判断转异步导出（多语言下错误文案会变，不能按文案匹配）
					if (json.code === EXPORT_REQUIRES_ASYNC_CODE) {
						if (!silentFallbackError) Message.info(msg)
						return 'fallback_async'
					}
					Message.error(msg)
				} catch {
					Message.error(tr('layout.export.failed'))
				}
				return 'error'
			}

			// Extract filename from Content-Disposition
			const disposition = response.headers?.['content-disposition']
			let filename = `export.${format === 'xlsx' ? 'xlsx' : 'csv'}`
			if (disposition) {
				const match = disposition.match(/filename\*=UTF-8''([^;\n]+)/)
				if (match) {
					filename = decodeURIComponent(match[1])
				} else {
					const simpleMatch = disposition.match(/filename="?([^";\n]+)"?/)
					if (simpleMatch) filename = simpleMatch[1]
				}
			}

			// Trigger download
			const url = URL.createObjectURL(blob)
			const a = document.createElement('a')
			a.href = url
			a.download = filename
			document.body.appendChild(a)
			a.click()
			document.body.removeChild(a)
			URL.revokeObjectURL(url)

			Message.success(tr('layout.export.success'))
			return 'ok'
		} catch (err: any) {
			// responseType:'blob' 时非 2xx 的响应体是 Blob 而非解析后的 JSON，需读文本解析统一响应体
			let msg = ''
			let errCode: unknown = undefined
			const errData = err?.response?.data
			if (errData instanceof Blob) {
				try {
					const parsed = JSON.parse(await errData.text())
					msg = parsed?.message || ''
					errCode = parsed?.code
				} catch {
					// 非 JSON 响应体，走通用提示
				}
			} else if (errData?.message) {
				msg = String(errData.message)
				errCode = errData?.code
			}
			if (errCode === EXPORT_REQUIRES_ASYNC_CODE) {
				return 'fallback_async'
			}
			Message.error(msg || tr('layout.export.failed'))
			return 'error'
		} finally {
			exporting.value = false
		}
	}

	return { exporting, exportFile }
}
