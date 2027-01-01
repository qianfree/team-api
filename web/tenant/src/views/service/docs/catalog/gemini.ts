import type { Category } from '../types'
import { L } from '../L'

/** Gemini 协议（Google GenerateContent） */
export const geminiCategory: Category = {
	id: 'gemini',
	label: L('Gemini 协议', 'Gemini protocol'),
	icon: 'cube',
	pathAsLabel: true,
	endpoints: [
		{
			id: 'gemini-generate',
			method: 'POST',
			path: '/v1beta/models/{model}:generateContent',
			title: L('Gemini 生成内容', 'Gemini generate content'),
			desc: L('Google Gemini GenerateContent 兼容接口，支持 Gemini 系列模型的多模态内容生成。操作名以 :action 形式拼在路径段末尾：:generateContent 非流式、:streamGenerateContent 流式（SSE）。注意 :countTokens 不受支持。错误响应为 Gemini 原生格式 {"error":{"code","message","status"}}。', 'Google Gemini GenerateContent compatible endpoint for multimodal generation with Gemini models. The operation is appended to the path segment as :action: :generateContent for non-streaming, :streamGenerateContent for streaming (SSE). Note: :countTokens is not supported. Errors use the native Gemini format {"error":{"code","message","status"}}.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID（路径参数，如 gemini-2.0-flash）', 'Model ID (path parameter, e.g. gemini-2.0-flash)'), required: true },
				{ field: 'contents', type: 'array', desc: L('对话内容数组，Gemini 格式（role + parts）', 'Conversation contents in Gemini format (role + parts)'), required: true },
				{ field: 'system_instruction', type: 'object', desc: L('系统指令', 'System instruction') },
				{ field: 'generation_config', type: 'object', desc: L('生成配置（temperature、topP、maxOutputTokens 等，camelCase）', 'Generation config (temperature, topP, maxOutputTokens, etc., camelCase)') },
				{ field: 'safety_settings', type: 'array', desc: L('安全过滤配置', 'Safety filter settings') },
				{ field: 'tools', type: 'array', desc: L('工具定义列表', 'Tool definition list') },
			],
			example: {
				req: `// POST /v1beta/models/gemini-2.0-flash:generateContent
{
  "contents": [{
    "role": "user",
    "parts": [{"text": "Explain quantum computing simply."}]
  }],
  "generationConfig": {
    "temperature": 0.7,
    "maxOutputTokens": 256
  }
}`,
				resp: `{
  "candidates": [{
    "content": {
      "parts": [{"text": "Quantum computing uses quantum bits..."}],
      "role": "model"
    },
    "finishReason": "STOP"
  }],
  "usageMetadata": {
    "promptTokenCount": 10,
    "candidatesTokenCount": 50,
    "totalTokenCount": 60
  }
}`,
			},
		},
		{
			id: 'gemini-list-models',
			method: 'GET',
			path: '/v1beta/models',
			title: L('Gemini 模型列表', 'Gemini list models'),
			desc: L('获取 Gemini 格式的可用模型列表。每条记录含 name（models/{id}）、displayName 与 supportedGenerationMethods。', 'Lists available models in the Gemini format. Each entry has name (models/{id}), displayName and supportedGenerationMethods.'),
			params: [],
			example: {
				resp: `{
  "models": [
    {
      "name": "models/gemini-2.0-flash",
      "baseModelId": "",
      "displayName": "Gemini 2.0 Flash",
      "supportedGenerationMethods": ["generateContent", "countTokens"]
    }
  ]
}`,
			},
		},
		{
			id: 'gemini-get-model',
			method: 'GET',
			path: '/v1beta/models/{model}',
			title: L('Gemini 模型详情', 'Gemini model details'),
			desc: L('获取 Gemini 格式的指定模型详情（含 description、inputTokenLimit、outputTokenLimit）。模型不存在返回 404，无权访问返回 403。', 'Returns details of one model in the Gemini format (including description, inputTokenLimit, outputTokenLimit). Unknown model returns 404; no access returns 403.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID（路径参数）', 'Model ID (path parameter)'), required: true },
			],
			example: {
				resp: `{
  "name": "models/gemini-2.0-flash",
  "displayName": "Gemini 2.0 Flash",
  "description": "Fast, versatile multimodal model",
  "inputTokenLimit": 1048576,
  "outputTokenLimit": 8192,
  "supportedGenerationMethods": ["generateContent", "countTokens"]
}`,
			},
		},
	],
}
