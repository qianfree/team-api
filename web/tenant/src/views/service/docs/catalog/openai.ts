import type { Category } from '../types'

/** OpenAI 协议：对话补全 / 文本补全 + Responses 家族（三大主流协议之一） */
export const openaiCategory: Category = {
	id: 'openai',
	label: 'OpenAI 协议',
	icon: 'chat',
	pathAsLabel: true,
	endpoints: [
		{
			id: 'chat-completions',
			method: 'POST',
			path: '/v1/chat/completions',
			title: '聊天补全',
			desc: '创建聊天补全，兼容 OpenAI API 格式。支持流式和非流式响应、工具调用、JSON 模式等高级功能。注意：请求的模型不存在时返回 400（request_error）；账户余额不足返回 402（insufficient_quota）。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID（如 gpt-4o、claude-sonnet-4-20250514）', required: true },
				{ field: 'messages', type: 'array', desc: '消息数组，每项包含 role（system/user/assistant/tool）和 content', required: true },
				{ field: 'stream', type: 'boolean', desc: '是否启用流式响应（默认 false）' },
				{ field: 'temperature', type: 'number', desc: '采样温度 0-2（默认 1）' },
				{ field: 'max_tokens', type: 'integer', desc: '最大生成 Token 数' },
				{ field: 'max_completion_tokens', type: 'integer', desc: '最大补全 Token 数（新参数，优先于 max_tokens）' },
				{ field: 'top_p', type: 'number', desc: '核采样概率（默认 1）' },
				{ field: 'top_k', type: 'integer', desc: 'Top-K 采样参数' },
				{ field: 'n', type: 'integer', desc: '生成候选数量（默认 1）' },
				{ field: 'frequency_penalty', type: 'number', desc: '频率惩罚 -2 ~ 2' },
				{ field: 'presence_penalty', type: 'number', desc: '存在惩罚 -2 ~ 2' },
				{ field: 'stop', type: 'string | array', desc: '停止生成的字符串序列' },
				{ field: 'tools', type: 'array', desc: '可用工具列表（函数调用定义）' },
				{ field: 'tool_choice', type: 'string | object', desc: '工具选择策略（auto/none/required 或指定函数）' },
				{ field: 'response_format', type: 'object', desc: '响应格式（如 {"type": "json_object"}）' },
				{ field: 'seed', type: 'integer', desc: '随机种子，用于可复现输出' },
				{ field: 'user', type: 'string', desc: '用户标识，用于监控和限流' },
			],
			example: {
				req: `{
  "model": "gpt-4o",
  "messages": [
    {"role": "system", "content": "You are a helpful assistant."},
    {"role": "user", "content": "Explain quantum computing in one sentence."}
  ],
  "temperature": 0.7,
  "max_tokens": 256
}`,
				resp: `{
  "id": "chatcmpl-abc123",
  "object": "chat.completion",
  "created": 1717100000,
  "model": "gpt-4o",
  "choices": [{
    "index": 0,
    "message": {
      "role": "assistant",
      "content": "Quantum computing harnesses quantum mechanical phenomena..."
    },
    "finish_reason": "stop"
  }],
  "usage": {
    "prompt_tokens": 22,
    "completion_tokens": 36,
    "total_tokens": 58
  }
}`,
			},
		},
		{
			id: 'completions',
			method: 'POST',
			path: '/v1/completions',
			title: '文本补全',
			desc: '文本补全接口，给定提示词续写文本。兼容 OpenAI Completions API 格式，请求经模型映射后透传上游。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID', required: true },
				{ field: 'prompt', type: 'string | array', desc: '提示词文本', required: true },
				{ field: 'max_tokens', type: 'integer', desc: '最大生成 Token 数' },
				{ field: 'temperature', type: 'number', desc: '采样温度 0-2（默认 1）' },
				{ field: 'top_p', type: 'number', desc: '核采样概率（默认 1）' },
				{ field: 'n', type: 'integer', desc: '生成候选数量（默认 1）' },
				{ field: 'stream', type: 'boolean', desc: '是否启用流式响应' },
				{ field: 'stop', type: 'string | array', desc: '停止生成的字符串序列' },
				{ field: 'suffix', type: 'string', desc: '补全后缀文本' },
				{ field: 'echo', type: 'boolean', desc: '是否回显提示词' },
				{ field: 'frequency_penalty', type: 'number', desc: '频率惩罚 -2 ~ 2' },
				{ field: 'presence_penalty', type: 'number', desc: '存在惩罚 -2 ~ 2' },
				{ field: 'user', type: 'string', desc: '用户标识' },
			],
			example: {
				req: `{
  "model": "gpt-4o",
  "prompt": "Once upon a time in a galaxy far, far away",
  "max_tokens": 64,
  "temperature": 0.8
}`,
			},
		},
		{
			id: 'openai-responses',
			method: 'POST',
			path: '/v1/responses',
			title: '创建响应',
			desc: 'OpenAI Responses API 兼容接口。支持多轮对话管理、推理配置、工具调用和流式响应，可替代 Chat Completions 用于更复杂的对话场景。previous_response_id / store 等生命周期能力要求渠道原生支持 Responses 协议（chat 兼容渠道按对话补全转换处理）。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID', required: true },
				{ field: 'input', type: 'string | array', desc: '输入内容（文本或消息数组）' },
				{ field: 'instructions', type: 'string', desc: '系统级指令（替代 system message）' },
				{ field: 'max_output_tokens', type: 'integer', desc: '最大输出 Token 数' },
				{ field: 'temperature', type: 'number', desc: '采样温度' },
				{ field: 'top_p', type: 'number', desc: '核采样概率' },
				{ field: 'stream', type: 'boolean', desc: '是否启用流式响应' },
				{ field: 'tools', type: 'array', desc: '工具定义列表' },
				{ field: 'tool_choice', type: 'string | object', desc: '工具选择策略' },
				{ field: 'reasoning', type: 'object', desc: '推理配置，如 {"effort":"high","summary":"auto"}' },
				{ field: 'previous_response_id', type: 'string', desc: '关联上一次响应 ID，用于多轮对话（需渠道原生支持 Responses 协议）' },
				{ field: 'store', type: 'boolean', desc: '是否存储响应以供后续引用（需渠道原生支持 Responses 协议）' },
				{ field: 'user', type: 'string', desc: '用户标识' },
			],
			example: {
				req: `{
  "model": "gpt-4o",
  "input": "What is the capital of France?",
  "instructions": "Answer concisely.",
  "max_output_tokens": 128,
  "temperature": 0.5
}`,
			},
		},
		{
			id: 'openai-responses-compact',
			method: 'POST',
			path: '/v1/responses/compact',
			title: '创建精简响应',
			desc: 'Compact 版本的 Responses API。渠道原生支持 Responses 协议时转发到上游 compact 端点返回精简格式响应，其余渠道与标准 /v1/responses 行为一致。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID', required: true },
				{ field: 'input', type: 'string | array', desc: '输入内容' },
			],
		},
		{
			id: 'openai-responses-retrieve',
			method: 'GET',
			path: '/v1/responses/{response_id}',
			title: '查询响应',
			desc: '查询已存储的 Response 对象。网关按 response_id 从路由表还原渠道后透传上游；仅在直连转发（渠道原生 Responses 协议且响应已存储）时可查，否则返回 404（invalid_request_error: Response not found）。上游响应原样透传。',
			params: [
				{ field: 'response_id', type: 'string', desc: '响应 ID（路径参数，创建时返回）', required: true },
			],
		},
		{
			id: 'openai-responses-cancel',
			method: 'POST',
			path: '/v1/responses/{response_id}/cancel',
			title: '取消响应',
			desc: '取消进行中的响应任务。与查询端点同链路：路由表还原渠道后在 URL 后拼 /cancel 透传，上游响应原样透传。',
			params: [
				{ field: 'response_id', type: 'string', desc: '响应 ID（路径参数）', required: true },
			],
		},
		{
			id: 'openai-responses-delete',
			method: 'DELETE',
			path: '/v1/responses/{response_id}',
			title: '删除响应',
			desc: '删除已存储的响应。上游返回 2xx 后网关同步清除路由记录，此后查询该 response_id 返回 404。',
			params: [
				{ field: 'response_id', type: 'string', desc: '响应 ID（路径参数）', required: true },
			],
		},
	],
}
