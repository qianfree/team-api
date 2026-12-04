import type { GlobalThemeOverrides } from 'naive-ui'

/**
 * Naive UI 主题覆盖——对齐租户端现有品牌视觉（styles/main.css 的 @theme 主色）。
 * 主色沿用青绿系：#14b8a6（primary-500）→ #0d9488（hover）→ #0f766e（pressed）。
 * 控制件圆角沿用现有 rounded-lg（0.5rem）/ 卡片 rounded-xl（0.75rem）。
 */
export const themeOverrides: GlobalThemeOverrides = {
	common: {
		primaryColor: '#14b8a6',
		primaryColorHover: '#0d9488',
		primaryColorPressed: '#0f766e',
		primaryColorSuppl: '#14b8a6',
		infoColor: '#3B82F6',
		successColor: '#10B981',
		warningColor: '#F59E0B',
		errorColor: '#EF4444',
		borderRadius: '8px',
		borderRadiusSmall: '6px',
		fontWeightStrong: '600',
	},
	// 弹窗卡片（NModal preset=card / NDialog）细化为更大的卡片圆角
	Card: {
		borderRadius: '12px',
	},
	Dialog: {
		borderRadius: '12px',
	},
	Button: {
		borderRadiusMedium: '8px',
		borderRadiusLarge: '10px',
	},
	Select: {
		borderRadius: '8px',
	},
	Pagination: {
		borderRadius: '8px',
	},
	Message: {
		borderRadius: '10px',
	},
}

/**
 * 暗色专属覆盖：naive-ui darkTheme 自带的面板/表头是中性黑（#18181c 系），
 * 与页面深空靛蓝暗色（main.css 的 --color-surface / --color-line）不搭，
 * 暗色模式下把卡片、弹层、表格统一对齐到靛蓝面板色。
 * 亮色模式继续用 themeOverrides，不受这里影响。
 */
export const darkThemeOverrides: GlobalThemeOverrides = {
	...themeOverrides,
	common: {
		...themeOverrides.common,
		cardColor: '#0e1223',
		modalColor: '#0e1223',
		popoverColor: '#141a2e',
		tableColor: 'rgba(255, 255, 255, 0.02)',
		tableHeaderColor: 'rgba(148, 163, 184, 0.07)',
	},
	Card: {
		...themeOverrides.Card,
		color: '#0e1223',
	},
	DataTable: {
		thColor: 'rgba(148, 163, 184, 0.07)',
		tdColor: 'rgba(255, 255, 255, 0.02)',
		tdColorHover: 'rgba(148, 163, 184, 0.07)',
		borderColor: '#232b47',
		thTextColor: '#cbd5e1',
		tdTextColor: '#cbd5e1',
	},
}