// 通用词条：跨页面复用的按钮、状态、提示。含义会随页面变化的词不放这里
export default {
	action: {
		confirm: '确定',
		cancel: '取消',
	},
	tableSettings: {
		title: '表格设置',
		reset: '重置',
		density: '表格密度',
		densityMini: '紧凑',
		densitySmall: '偏小',
		densityMedium: '默认',
		densityLarge: '宽松',
		resizable: '允许调整列宽',
		columns: '列展示与排序',
		dragHint: '拖拽调序',
		pinLeft: '固定到左侧',
		unpinLeft: '取消左侧固定',
		pinRight: '固定到右侧',
		unpinRight: '取消右侧固定',
		moveUp: '上移',
		moveDown: '下移',
	},
	table: {
		totalPrefix: '共',
		totalSuffix: '条',
		empty: '暂无数据',
	},
	request: {
		authExpired: '登录状态已失效，请重新登录',
		failed: '请求失败',
		timeout: '请求超时，请稍后重试',
		network: '网络连接异常，请检查后端服务是否正常',
		serverFailed: '服务器请求失败（{status}）',
	},
	language: {
		switch: '切换语言',
		followBrowser: '跟随浏览器',
		confirmSwitch: '切换语言会刷新页面，未保存的内容将丢失',
	},
}
