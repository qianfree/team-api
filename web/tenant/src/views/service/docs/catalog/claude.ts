import type { Category } from '../types'
import { L } from '../L'

/** Claude 协议（Anthropic Messages） */
export const claudeCategory: Category = {
	id: 'claude',
	label: L('Claude 协议', 'Claude protocol'),
	icon: 'star',
	pathAsLabel: true,
	endpoints: [
		{
			id: 'claude-messages',
			method: 'POST',
			path: '/v1/messages',
			title: L('Claude 消息对话', 'Claude messages'),
			desc: L('Anthropic Claude Messages API 兼容接口，官方 SDK 将 base_url 指向站点根地址即可直连（SDK 自动拼接 /v1/messages）。支持扩展思维（Extended Thinking）、工具调用、流式响应。注意：本端点错误响应为 Claude 原生格式 {"type":"error","error":{...}}，与 OpenAI 格式不同。', 'Anthropic Claude Messages API compatible endpoint. Point the official SDK base_url at the site root to connect directly (the SDK appends /v1/messages automatically). Supports Extended Thinking, tool calling and streaming. Note: errors use the native Claude format {"type":"error","error":{...}}, unlike the OpenAI format.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID（如 claude-sonnet-4-20250514）', 'Model ID (e.g. claude-sonnet-4-20250514)'), required: true },
				{ field: 'messages', type: 'array', desc: L('消息数组，Claude 格式', 'Message array in Claude format'), required: true },
				{ field: 'system', type: 'string | array', desc: L('系统提示词（字符串或内容块数组）', 'System prompt (string or content block array)') },
				{ field: 'max_tokens', type: 'integer', desc: L('最大 Token 数（默认 4096）', 'Maximum tokens (default 4096)') },
				{ field: 'stream', type: 'boolean', desc: L('是否启用流式响应', 'Enable streaming response') },
				{ field: 'temperature', type: 'number', desc: L('采样温度 0-1', 'Sampling temperature 0-1') },
				{ field: 'top_p', type: 'number', desc: L('核采样概率', 'Nucleus sampling probability') },
				{ field: 'top_k', type: 'integer', desc: L('Top-K 采样参数', 'Top-K sampling parameter') },
				{ field: 'stop_sequences', type: 'array', desc: L('停止序列列表', 'Stop sequence list') },
				{ field: 'thinking', type: 'object', desc: L('扩展思维配置，如 {"type":"enabled","budget_tokens":10000}', 'Extended Thinking configuration, e.g. {"type":"enabled","budget_tokens":10000}') },
				{ field: 'tools', type: 'array', desc: L('工具定义列表', 'Tool definition list') },
				{ field: 'tool_choice', type: 'object', desc: L('工具选择策略', 'Tool choice strategy') },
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
			title: L('估算 Token 数', 'Count tokens'),
			desc: L('按 Claude count_tokens 协议估算输入 Token 数。网关本地估算（拉丁字符约 0.25 token/字符、中日韩字符约 0.6 token/字符，图片/文档固定 1600 token），不请求上游、不计费，结果为近似值，不保证与上游精确计数一致。', 'Estimates input token count per the Claude count_tokens protocol. The gateway estimates locally (Latin chars about 0.25 token/char, CJK chars about 0.6 token/char, images/documents a flat 1600 tokens); no upstream request, no billing. The result is approximate and may differ from exact upstream counts.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID', 'Model ID'), required: true },
				{ field: 'messages', type: 'array', desc: L('消息数组（role + content，含图片/文档内容块）', 'Message array (role + content, including image/document content blocks)'), required: true },
				{ field: 'system', type: 'string | array', desc: L('系统提示词（可选）', 'System prompt (optional)') },
				{ field: 'tools', type: 'array', desc: L('工具定义列表（可选，参与估算）', 'Tool definition list (optional, included in the estimate)') },
			],
			example: {
				req: `{
  "model": "claude-sonnet-4-20250514",
  "messages": [
    {"role": "user", "content": "${L('你好，帮我总结这段文字', 'Hello, please summarize this text for me')}"}
  ]
}`,
				resp: `{
  "input_tokens": 18
}`,
			},
		},
	],
}
