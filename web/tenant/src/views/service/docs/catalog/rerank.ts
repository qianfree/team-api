import type { Category } from '../types'

/** 重排序（Cohere / Jina 风格协议） */
export const rerankCategory: Category = {
	id: 'rerank',
	label: '重排序',
	icon: 'trendingUp',
	endpoints: [
		{
			id: 'rerank',
			method: 'POST',
			path: '/v1/rerank',
			title: '文档重排序',
			desc: '文档重排序。根据查询文本对一组文档进行相关性排序，广泛用于 RAG（检索增强生成）场景中的检索结果优化。兼容 Cohere / Jina Rerank API 格式；模型需属于 rerank 分类。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID（如 jina-reranker-v2-base-multilingual）', required: true },
				{ field: 'query', type: 'string', desc: '查询文本（非空）', required: true },
				{ field: 'documents', type: 'array', desc: '待排序的文档列表（字符串数组，元素也可为含 text 字段的对象）', required: true },
				{ field: 'top_n', type: 'integer', desc: '返回前 N 个结果（>= 0）' },
				{ field: 'return_documents', type: 'boolean', desc: '是否在响应中返回文档原文' },
				{ field: 'max_chunks_per_doc', type: 'integer', desc: '每个文档最大分块数（>= 1）' },
				{ field: 'overlap_tokens', type: 'integer', desc: '分块重叠 Token 数（>= 0）' },
			],
			example: {
				req: `{
  "model": "jina-reranker-v2-base-multilingual",
  "query": "什么是量子计算？",
  "documents": [
    "量子计算是一种利用量子力学原理进行计算的技术...",
    "机器学习是人工智能的一个分支...",
    "量子比特是量子计算的基本单位..."
  ],
  "top_n": 3,
  "return_documents": true
}`,
				resp: `{
  "model": "jina-reranker-v2-base-multilingual",
  "results": [
    {"index": 0, "relevance_score": 0.95, "document": {"text": "量子计算是一种利用量子力学原理进行计算的技术..."}},
    {"index": 2, "relevance_score": 0.87, "document": {"text": "量子比特是量子计算的基本单位..."}},
    {"index": 1, "relevance_score": 0.12, "document": {"text": "机器学习是人工智能的一个分支..."}}
  ],
  "usage": {
    "prompt_tokens": 210,
    "total_tokens": 210
  }
}`,
			},
		},
	],
}
