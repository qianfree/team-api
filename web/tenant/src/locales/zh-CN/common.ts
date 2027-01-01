// 通用词条：跨页面复用的按钮、状态、提示。含义会随页面变化的词不放这里
export default {
	action: {
		confirm: '确定',
		cancel: '取消',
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
