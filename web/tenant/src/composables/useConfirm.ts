import { createDiscreteApi } from 'naive-ui'
import { themeOverrides } from './../utils/naiveTheme'
import { tr } from '@/i18n'

interface ConfirmOptions {
	title?: string
	message: string
	confirmText?: string
	cancelText?: string
	danger?: boolean
}

// createDiscreteApi 使 dialog 可在任意非组件上下文调用，且随 configProviderProps 对齐主题
const { dialog } = createDiscreteApi(['dialog'], {
	configProviderProps: { themeOverrides },
})

export function useConfirm() {
	/** 弹出确认框，返回 Promise：确认 resolve(true)，取消/关闭 resolve(false) */
	function confirm(opts: ConfirmOptions | string): Promise<boolean> {
		const options: ConfirmOptions = typeof opts === 'string' ? { message: opts } : opts
		return new Promise((resolve) => {
			const base = {
				title: options.title ?? tr('layout.confirm.defaultTitle'),
				content: options.message,
				positiveText: options.confirmText ?? tr('common.action.confirm'),
				negativeText: options.cancelText ?? tr('common.action.cancel'),
				onPositiveClick: () => resolve(true),
				onNegativeClick: () => resolve(false),
				onClose: () => resolve(false),
			}
			// danger 用 error 预设（红色确认按钮），否则用 warning 预设（黄色提示）
			if (options.danger) {
				dialog.error(base)
			} else {
				dialog.warning(base)
			}
		})
	}

	return { confirm }
}