import type { Category } from '../types'
import { L } from '../L'

/** 向量嵌入 */
export const embeddingsCategory: Category = {
	id: 'embeddings',
	label: L('向量嵌入', 'Embeddings'),
	icon: 'link',
	endpoints: [
		{
			id: 'embeddings',
			method: 'POST',
			path: '/v1/embeddings',
			title: L('创建向量嵌入', 'Create embeddings'),
			desc: L('创建文本向量嵌入。将文本转换为高维向量，用于语义搜索、文本分类、聚类等场景。兼容 OpenAI Embeddings API 格式；模型需属于 embedding 分类。', 'Creates text embeddings, turning text into high-dimensional vectors for semantic search, classification, clustering and more. Compatible with the OpenAI Embeddings API; the model must belong to the embedding category.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID（如 text-embedding-3-small）', 'Model ID (e.g. text-embedding-3-small)'), required: true },
				{ field: 'input', type: 'string | array', desc: L('要嵌入的文本或文本数组（批量总长度受模型限制）', 'Text or array of texts to embed (batch total length limited by the model)'), required: true },
				{ field: 'encoding_format', type: 'string', desc: L('编码格式（float / base64）', 'Encoding format (float / base64)') },
				{ field: 'dimensions', type: 'integer', desc: L('输出向量维度（如 512、1536）', 'Output vector dimensions (e.g. 512, 1536)') },
				{ field: 'user', type: 'string', desc: L('用户标识', 'User identifier') },
			],
			example: {
				req: `{
  "model": "text-embedding-3-small",
  "input": "The quick brown fox jumps over the lazy dog"
}`,
				resp: `{
  "object": "list",
  "data": [{
    "object": "embedding",
    "index": 0,
    "embedding": [0.0023, -0.0094, 0.0151, ...]
  }],
  "model": "text-embedding-3-small",
  "usage": {
    "prompt_tokens": 10,
    "total_tokens": 10
  }
}`,
			},
		},
	],
}
