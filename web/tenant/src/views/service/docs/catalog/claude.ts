import type { Category } from '../types'

/** Claude 协议（Anthropic Messages） */
export const claudeCategory: Category = {
	id: 'claude',
	label: 'Claude 协议',
	icon: 'star',
	pathAsLabel: true,
	endpoints: [
		{
			id: 'claude-messages',
			method: 'POST',
			path: '/v1/messages',
			title: 'Claude 消息对话',
			desc: 'Anthropic Claude Messages API 兼容接口，官方 SDK 将 base_url 指向站点根地址即可直连（SDK 自动拼接 /v1/messages）。支持扩展思维（Extended Thinking）、工具调用、流式响应。注意：本端点错误响应为 Claude 原生格式 {"type":"error","error":{...}}，与 OpenAI 格式不同。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID（如 claude-sonnet-4-20250514）', required: true },
				{ field: 'messages', type: 'array', desc: '消息数组，Claude 格式', required: true },
				{ field: 'system', type: 'string | array', desc: '系统提示词（字符串或内容块数组）' },
				{ field: 'max_tokens', type: 'integer', desc: '最大 Token 数（默认 4096）' },
				{ field: 'stream', type: 'boolean', desc: '是否启用流式响应' },
				{ field: 'temperature', type: 'number', desc: '采样温度 0-1' },
				{ field: 'top_p', type: 'number', desc: '核采样概率' },
				{ field: 'top_k', type: 'integer', desc: 'Top-K 采样参数' },
				{ field: 'stop_sequences', type: 'array', desc: '停止序列列表' },
				{ field: 'thinking', type: 'object', desc: '扩展思维配置，如 {"type":"enabled","budget_tokens":10000}' },
				{ field: 'tools', type: 'array', desc: '工具定义列表' },
				{ field: 'tool_choice', type: 'object', desc: '工具选择策略' },
			],
			example: {
				req: `{
  "model": "claude-sonnet-4-20250514",
  "max_tokens": 1024,
  "messages": [
    {"role": "user", "content": "Explain quantum entanglement."}
  ]
}`,
				resp: `{
  "id": "msg_abc123",
  "type": "message",
  "role": "assistant",
  "content": [
    {"type": "text", "text": "Quantum entanglement is a phenomenon..."}
  ],
  "model": "claude-sonnet-4-20250514",
  "stop_reason": "end_turn",
  "usage": {
    "input_tokens": 20,
    "output_tokens": 120
  }
}`,
			},
		},
		{
			id: 'claude-count-tokens',
			method: 'POST',
			path: '/v1/messages/count_tokens',
			title: '估算 Token 数',
			desc: '按 Claude count_tokens 协议估算输入 Token 数。网关本地估算（拉丁字符约 0.25 token/字符、中日韩字符约 0.6 token/字符，图片/文档固定 1600 token），不请求上游、不计费，结果为近似值，不保证与上游精确计数一致。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID', required: true },
				{ field: 'messages', type: 'array', desc: '消息数组（role + content，含图片/文档内容块）', required: true },
				{ field: 'system', type: 'string | array', desc: '系统提示词（可选）' },
				{ field: 'tools', type: 'array', desc: '工具定义列表（可选，参与估算）' },
			],
			example: {
				req: `{
  "model": "claude-sonnet-4-20250514",
  "messages": [
    {"role": "user", "content": "你好，帮我总结这段文字"}
  ]
}`,
				resp: `{
  "input_tokens": 18
}`,
			},
		},
	],
}
