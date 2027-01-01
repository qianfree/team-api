/**
 * 错误码与错误响应格式。
 * 与后端实现对齐：/v1/* 走 OpenAI 兼容信封（code/param 恒为 null）；
 * /v1/messages 走 Claude 原生信封；/api/* 管理端走统一 code/message/data/request_id 信封。
 */

import { L } from '../L'

export interface ErrorCodeRow {
	/** HTTP 状态码 */
	status: number
	/** error.type 取值（中继端点） */
	type: string
	desc: string
	example: string
}

/** 中继端点（/v1/*）错误码一览，与 relay/constant/errors.go 及鉴权中间件的实际行为一致 */
export const relayErrorCodes: ErrorCodeRow[] = [
	{ status: 400, type: 'invalid_request_error / request_error', desc: L('请求参数缺失、格式错误或值不合法；对话补全类端点请求的模型不存在也返回 400（model not found）', 'Missing, malformed or invalid request parameters; a missing model on chat-completion style endpoints also returns 400 (model not found)'), example: 'model not found: gpt-4-nonexistent' },
	{ status: 401, type: 'authentication_error / auth_error', desc: L('API Key 缺失、无效或已过期；Key 未开通该接口调用范围（chat 路径）', 'API key missing, invalid or expired; or the key is not authorized for this call scope (chat path)'), example: 'invalid API key' },
	{ status: 402, type: 'insufficient_quota', desc: L('账户余额不足，或 API Key / 成员额度已耗尽，请充值或调整额度后重试', 'Insufficient balance, or the API key / member quota is exhausted; top up or adjust the quota and retry'), example: 'insufficient balance' },
	{ status: 403, type: 'permission_error', desc: L('API Key 已禁用、租户被暂停或所属项目未激活；模型详情端点无权访问该模型也返回 403', 'API key disabled, tenant suspended or the project inactive; the model detail endpoint also returns 403 when the key has no access to that model'), example: 'API key is disabled' },
	{ status: 404, type: 'model_not_found', desc: L('资源不存在（如 GET /v1/models/{id} 查询不到该模型、任务 / 响应记录不存在）', 'Resource not found (e.g. GET /v1/models/{id} has no such model, or the task / response record does not exist)'), example: 'The model gpt-4-x does not exist' },
	{ status: 410, type: 'model_gone', desc: L('模型已下线（sunset），请改用替代模型', 'The model has been sunset; switch to a replacement model'), example: 'The model ... has been sunset' },
	{ status: 429, type: 'rate_limit_error', desc: L('请求频率或并发超过限流阈值，响应附 X-RateLimit-Limit / Remaining / Reset 头', 'Request rate or concurrency exceeds the limit; the response carries X-RateLimit-Limit / Remaining / Reset headers'), example: 'Rate limit exceeded. Please retry after 60s' },
	{ status: 500, type: 'internal_error', desc: L('平台内部错误（如计费故障），请联系技术支持并提供 request_id', 'Platform internal error (e.g. a billing fault); contact support with the request_id'), example: 'internal error' },
	{ status: 503, type: 'channel_error', desc: L('没有可用的上游渠道：租户未启用该模型，或全部渠道调用失败', 'No upstream channel available: the tenant has not enabled the model, or all channels failed'), example: L('当前模型暂时不可用', 'The current model is temporarily unavailable') },
]

/** /v1/* 中继端点错误响应示例（OpenAI 兼容格式，code / param 恒为 null） */
export const relayErrorResponse = `{
  "error": {
    "message": "Rate limit exceeded. Please retry after 60s.",
    "type": "rate_limit_error",
    "param": null,
    "code": null
  }
}`

/** /v1/messages（Claude 协议）错误响应示例：Claude 原生信封，附 x-should-retry 响应头 */
export const claudeErrorResponse = `{
  "type": "error",
  "error": {
    "type": "rate_limit_error",
    "message": "Rate limit exceeded. Please retry after 60s."
  }
}`

/** /api/* 管理类端点统一响应格式：业务码 >= 10000 一律映射 HTTP 422 */
export const mgmtErrorResponse = `{
  "code": 10001,
  "message": "${L('余额不足', 'Insufficient balance')}",
  "data": null,
  "request_id": "c0a80164f8b300000000000000000000"
}`
