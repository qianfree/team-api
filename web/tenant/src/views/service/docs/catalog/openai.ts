import type { Category } from '../types'
import { L } from '../L'

/** OpenAI 协议：对话补全 / 文本补全 + Responses 家族（三大主流协议之一） */
export const openaiCategory: Category = {
	id: 'openai',
	label: L('OpenAI 协议', 'OpenAI protocol'),
	icon: 'chat',
	pathAsLabel: true,
	endpoints: [
		{
			id: 'chat-completions',
			method: 'POST',
			path: '/v1/chat/completions',
			title: L('聊天补全', 'Chat completions'),
			desc: L('创建聊天补全，兼容 OpenAI API 格式。支持流式和非流式响应、工具调用、JSON 模式等高级功能。注意：请求的模型不存在时返回 400（request_error）；账户余额不足返回 402（insufficient_quota）。', 'Creates a chat completion in the OpenAI API format. Supports streaming and non-streaming responses, tool calling, JSON mode and more. Note: a missing model returns 400 (request_error); insufficient balance returns 402 (insufficient_quota).'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID（如 gpt-4o、claude-sonnet-4-20250514）', 'Model ID (e.g. gpt-4o, claude-sonnet-4-20250514)'), required: true },
				{ field: 'messages', type: 'array', desc: L('消息数组，每项包含 role（system/user/assistant/tool）和 content', 'Message array; each item has role (system/user/assistant/tool) and content'), required: true },
				{ field: 'stream', type: 'boolean', desc: L('是否启用流式响应（默认 false）', 'Enable streaming response (default false)') },
				{ field: 'temperature', type: 'number', desc: L('采样温度 0-2（默认 1）', 'Sampling temperature 0-2 (default 1)') },
				{ field: 'max_tokens', type: 'integer', desc: L('最大生成 Token 数', 'Maximum tokens to generate') },
				{ field: 'max_completion_tokens', type: 'integer', desc: L('最大补全 Token 数（新参数，优先于 max_tokens）', 'Max completion tokens (newer parameter, takes priority over max_tokens)') },
				{ field: 'top_p', type: 'number', desc: L('核采样概率（默认 1）', 'Nucleus sampling probability (default 1)') },
				{ field: 'top_k', type: 'integer', desc: L('Top-K 采样参数', 'Top-K sampling parameter') },
				{ field: 'n', type: 'integer', desc: L('生成候选数量（默认 1）', 'Number of candidates to generate (default 1)') },
				{ field: 'frequency_penalty', type: 'number', desc: L('频率惩罚 -2 ~ 2', 'Frequency penalty -2 ~ 2') },
				{ field: 'presence_penalty', type: 'number', desc: L('存在惩罚 -2 ~ 2', 'Presence penalty -2 ~ 2') },
				{ field: 'stop', type: 'string | array', desc: L('停止生成的字符串序列', 'Sequences that stop generation') },
				{ field: 'tools', type: 'array', desc: L('可用工具列表（函数调用定义）', 'Available tools (function-call definitions)') },
				{ field: 'tool_choice', type: 'string | object', desc: L('工具选择策略（auto/none/required 或指定函数）', 'Tool choice strategy (auto/none/required or a named function)') },
				{ field: 'response_format', type: 'object', desc: L('响应格式（如 {"type": "json_object"}）', 'Response format (e.g. {"type": "json_object"})') },
				{ field: 'seed', type: 'integer', desc: L('随机种子，用于可复现输出', 'Random seed for reproducible output') },
				{ field: 'user', type: 'string', desc: L('用户标识，用于监控和限流', 'User identifier, used for monitoring and rate limiting') },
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
			title: L('文本补全', 'Text completions'),
			desc: L('文本补全接口，给定提示词续写文本。兼容 OpenAI Completions API 格式，请求经模型映射后透传上游。', 'Legacy text completion endpoint: continues a prompt. Compatible with the OpenAI Completions API; requests are mapped to a model and passed through upstream.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID', 'Model ID'), required: true },
				{ field: 'prompt', type: 'string | array', desc: L('提示词文本', 'Prompt text'), required: true },
				{ field: 'max_tokens', type: 'integer', desc: L('最大生成 Token 数', 'Maximum tokens to generate') },
				{ field: 'temperature', type: 'number', desc: L('采样温度 0-2（默认 1）', 'Sampling temperature 0-2 (default 1)') },
				{ field: 'top_p', type: 'number', desc: L('核采样概率（默认 1）', 'Nucleus sampling probability (default 1)') },
				{ field: 'n', type: 'integer', desc: L('生成候选数量（默认 1）', 'Number of candidates to generate (default 1)') },
				{ field: 'stream', type: 'boolean', desc: L('是否启用流式响应', 'Enable streaming response') },
				{ field: 'stop', type: 'string | array', desc: L('停止生成的字符串序列', 'Sequences that stop generation') },
				{ field: 'suffix', type: 'string', desc: L('补全后缀文本', 'Suffix text after the completion') },
				{ field: 'echo', type: 'boolean', desc: L('是否回显提示词', 'Echo the prompt in the output') },
				{ field: 'frequency_penalty', type: 'number', desc: L('频率惩罚 -2 ~ 2', 'Frequency penalty -2 ~ 2') },
				{ field: 'presence_penalty', type: 'number', desc: L('存在惩罚 -2 ~ 2', 'Presence penalty -2 ~ 2') },
				{ field: 'user', type: 'string', desc: L('用户标识', 'User identifier') },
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
			title: L('创建响应', 'Create response'),
			desc: L('OpenAI Responses API 兼容接口。支持多轮对话管理、推理配置、工具调用和流式响应，可替代 Chat Completions 用于更复杂的对话场景。previous_response_id / store 等生命周期能力要求渠道原生支持 Responses 协议（chat 兼容渠道按对话补全转换处理）。', 'OpenAI Responses API compatible endpoint. Supports multi-turn conversation state, reasoning configuration, tool calling and streaming; can replace Chat Completions for more complex scenarios. Lifecycle features such as previous_response_id / store require the channel to natively support the Responses protocol (chat-compatible channels convert to chat completions).'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID', 'Model ID'), required: true },
				{ field: 'input', type: 'string | array', desc: L('输入内容（文本或消息数组）', 'Input content (text or message array)') },
				{ field: 'instructions', type: 'string', desc: L('系统级指令（替代 system message）', 'System-level instructions (replaces the system message)') },
				{ field: 'max_output_tokens', type: 'integer', desc: L('最大输出 Token 数', 'Maximum output tokens') },
				{ field: 'temperature', type: 'number', desc: L('采样温度', 'Sampling temperature') },
				{ field: 'top_p', type: 'number', desc: L('核采样概率', 'Nucleus sampling probability') },
				{ field: 'stream', type: 'boolean', desc: L('是否启用流式响应', 'Enable streaming response') },
				{ field: 'tools', type: 'array', desc: L('工具定义列表', 'Tool definition list') },
				{ field: 'tool_choice', type: 'string | object', desc: L('工具选择策略', 'Tool choice strategy') },
				{ field: 'reasoning', type: 'object', desc: L('推理配置，如 {"effort":"high","summary":"auto"}', 'Reasoning configuration, e.g. {"effort":"high","summary":"auto"}') },
				{ field: 'previous_response_id', type: 'string', desc: L('关联上一次响应 ID，用于多轮对话（需渠道原生支持 Responses 协议）', 'Links the previous response ID for multi-turn conversations (requires the channel to natively support the Responses protocol)') },
				{ field: 'store', type: 'boolean', desc: L('是否存储响应以供后续引用（需渠道原生支持 Responses 协议）', 'Store the response for later reference (requires the channel to natively support the Responses protocol)') },
				{ field: 'user', type: 'string', desc: L('用户标识', 'User identifier') },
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
			title: L('创建精简响应', 'Create compact response'),
			desc: L('Compact 版本的 Responses API。渠道原生支持 Responses 协议时转发到上游 compact 端点返回精简格式响应，其余渠道与标准 /v1/responses 行为一致。', 'Compact variant of the Responses API. Channels that natively support the Responses protocol forward to the upstream compact endpoint and return the compact format; other channels behave like standard /v1/responses.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID', 'Model ID'), required: true },
				{ field: 'input', type: 'string | array', desc: L('输入内容', 'Input content') },
			],
		},
		{
			id: 'openai-responses-retrieve',
			method: 'GET',
			path: '/v1/responses/{response_id}',
			title: L('查询响应', 'Retrieve response'),
			desc: L('查询已存储的 Response 对象。网关按 response_id 从路由表还原渠道后透传上游；仅在直连转发（渠道原生 Responses 协议且响应已存储）时可查，否则返回 404（invalid_request_error: Response not found）。上游响应原样透传。', 'Retrieves a stored Response object. The gateway resolves the channel from the routing table by response_id and passes through upstream; only available for direct forwarding (channel with native Responses protocol and a stored response), otherwise returns 404 (invalid_request_error: Response not found). The upstream response is passed through as-is.'),
			params: [
				{ field: 'response_id', type: 'string', desc: L('响应 ID（路径参数，创建时返回）', 'Response ID (path parameter, returned at creation)'), required: true },
			],
		},
		{
			id: 'openai-responses-cancel',
			method: 'POST',
			path: '/v1/responses/{response_id}/cancel',
			title: L('取消响应', 'Cancel response'),
			desc: L('取消进行中的响应任务。与查询端点同链路：路由表还原渠道后在 URL 后拼 /cancel 透传，上游响应原样透传。', 'Cancels an in-progress response task. Same pipeline as the retrieve endpoint: the channel is resolved from the routing table, /cancel is appended to the URL and passed through; the upstream response is returned as-is.'),
			params: [
				{ field: 'response_id', type: 'string', desc: L('响应 ID（路径参数）', 'Response ID (path parameter)'), required: true },
			],
		},
		{
			id: 'openai-responses-delete',
			method: 'DELETE',
			path: '/v1/responses/{response_id}',
			title: L('删除响应', 'Delete response'),
			desc: L('删除已存储的响应。上游返回 2xx 后网关同步清除路由记录，此后查询该 response_id 返回 404。', 'Deletes a stored response. After the upstream returns 2xx the gateway clears its routing record; subsequent lookups of that response_id return 404.'),
			params: [
				{ field: 'response_id', type: 'string', desc: L('响应 ID（路径参数）', 'Response ID (path parameter)'), required: true },
			],
		},
	],
}
