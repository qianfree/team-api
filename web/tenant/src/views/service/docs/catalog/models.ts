import type { Category } from '../types'
import { L } from '../L'

/** 模型查询 */
export const modelsCategory: Category = {
	id: 'models',
	label: L('模型查询', 'Model queries'),
	icon: 'search',
	endpoints: [
		{
			id: 'list-models',
			method: 'GET',
			path: '/v1/models',
			title: L('获取模型列表', 'List models'),
			desc: L('获取当前 API Key 可用的所有模型列表。除 OpenAI 标准字段外，每条记录附带扩展字段（model_name、category、context_window、max_output_tokens、capabilities、modalities），便于客户端按能力筛选模型。', 'Lists all models available to the current API key. Beyond the standard OpenAI fields, each entry carries extension fields (model_name, category, context_window, max_output_tokens, capabilities, modalities) so clients can filter models by capability.'),
			params: [],
			example: {
				resp: `{
  "object": "list",
  "data": [
    {
      "id": "gpt-4o",
      "object": "model",
      "created": 0,
      "owned_by": "platform",
      "model_name": "GPT-4o",
      "category": "chat",
      "context_window": 128000,
      "max_output_tokens": 16384,
      "capabilities": { "vision": true },
      "modalities": { "input": ["text", "image"], "output": ["text"] }
    },
    {
      "id": "claude-sonnet-4-20250514",
      "object": "model",
      "created": 0,
      "owned_by": "platform",
      "model_name": "Claude Sonnet 4",
      "category": "chat",
      "capabilities": { "vision": true, "pdf_input": true }
    }
  ]
}`,
			},
		},
		{
			id: 'get-model',
			method: 'GET',
			path: '/v1/models/{model_id}',
			title: L('获取模型详情', 'Get model details'),
			desc: L('获取指定模型的详细信息，在列表字段基础上另含 description、status、deprecated。模型不存在返回 404（model_not_found），当前 Key 无权访问返回 403（permission_denied）。', 'Returns details of one model, adding description, status and deprecated on top of the list fields. Unknown model returns 404 (model_not_found); the current key without access returns 403 (permission_denied).'),
			params: [
				{ field: 'model_id', type: 'string', desc: L('模型 ID（路径参数）', 'Model ID (path parameter)'), required: true },
			],
			example: {
				resp: `{
  "id": "gpt-4o",
  "object": "model",
  "created": 0,
  "owned_by": "platform",
  "model_name": "GPT-4o",
  "category": "chat",
  "description": "${L('OpenAI GPT-4o 多模态对话模型', 'OpenAI GPT-4o multimodal chat model')}",
  "status": "active",
  "deprecated": false,
  "context_window": 128000
}`,
			},
		},
	],
}
