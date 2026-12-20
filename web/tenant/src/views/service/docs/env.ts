// 中继接口与控制台同源部署，示例中的 API 地址直接取当前站点真实域名
export const apiBaseUrl = window.location.origin

/** HTTP 方法语义色 class（method-post / method-get / ...） */
export const methodTone: Record<string, string> = {
	POST: 'method-post',
	GET: 'method-get',
	PUT: 'method-put',
	DELETE: 'method-delete',
}
