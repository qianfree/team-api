import type { Category } from '../types'

/** Gemini 协议（Google GenerateContent） */
export const geminiCategory: Category = {
	id: 'gemini',
	label: 'Gemini 协议',
	icon: 'cube',
	pathAsLabel: true,
	endpoints: [
		{
			id: 'gemini-generate',
			method: 'POST',
			path: '/v1beta/models/{model}:generateContent',
			title: 'Gemini 生成内容',
			desc: 'Google Gemini GenerateContent 兼容接口，支持 Gemini 系列模型的多模态内容生成。操作名以 :action 形式拼在路径段末尾：:generateContent 非流式、:streamGenerateContent 流式（SSE）。注意 :countTokens 不受支持。错误响应为 Gemini 原生格式 {"error":{"code","message","status"}}。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID（路径参数，如 gemini-2.0-flash）', required: true },
				{ field: 'contents', type: 'array', desc: '对话内容数组，Gemini 格式（role + parts）', required: true },
				{ field: 'system_instruction', type: 'object', desc: '系统指令' },
				{ field: 'generation_config', type: 'object', desc: '生成配置（temperature、topP、maxOutputTokens 等，camelCase）' },
				{ field: 'safety_settings', type: 'array', desc: '安全过滤配置' },
				{ field: 'tools', type: 'array', desc: '工具定义列表' },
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
			title: 'Gemini 模型列表',
			desc: '获取 Gemini 格式的可用模型列表。每条记录含 name（models/{id}）、displayName 与 supportedGenerationMethods。',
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
			title: 'Gemini 模型详情',
			desc: '获取 Gemini 格式的指定模型详情（含 description、inputTokenLimit、outputTokenLimit）。模型不存在返回 404，无权访问返回 403。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID（路径参数）', required: true },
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
