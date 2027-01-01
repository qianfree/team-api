import type { Category } from '../types'
import { L } from '../L'

/** 重排序（Cohere / Jina 风格协议） */
export const rerankCategory: Category = {
	id: 'rerank',
	label: L('重排序', 'Rerank'),
	icon: 'trendingUp',
	endpoints: [
		{
			id: 'rerank',
			method: 'POST',
			path: '/v1/rerank',
			title: L('文档重排序', 'Rerank documents'),
			desc: L('文档重排序。根据查询文本对一组文档进行相关性排序，广泛用于 RAG（检索增强生成）场景中的检索结果优化。兼容 Cohere / Jina Rerank API 格式；模型需属于 rerank 分类。', 'Reranks a set of documents by relevance to a query, widely used to improve retrieval results in RAG (retrieval-augmented generation). Compatible with the Cohere / Jina Rerank API; the model must belong to the rerank category.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID（如 jina-reranker-v2-base-multilingual）', 'Model ID (e.g. jina-reranker-v2-base-multilingual)'), required: true },
				{ field: 'query', type: 'string', desc: L('查询文本（非空）', 'Query text (non-empty)'), required: true },
				{ field: 'documents', type: 'array', desc: L('待排序的文档列表（字符串数组，元素也可为含 text 字段的对象）', 'Documents to rank (string array; items may also be objects with a text field)'), required: true },
				{ field: 'top_n', type: 'integer', desc: L('返回前 N 个结果（>= 0）', 'Return the top N results (>= 0)') },
				{ field: 'return_documents', type: 'boolean', desc: L('是否在响应中返回文档原文', 'Whether to return the document text in the response') },
				{ field: 'max_chunks_per_doc', type: 'integer', desc: L('每个文档最大分块数（>= 1）', 'Max chunks per document (>= 1)') },
				{ field: 'overlap_tokens', type: 'integer', desc: L('分块重叠 Token 数（>= 0）', 'Overlapping tokens between chunks (>= 0)') },
			],
			example: {
				req: `{
  "model": "jina-reranker-v2-base-multilingual",
  "query": "${L('什么是量子计算？', 'What is quantum computing?')}",
  "documents": [
    "${L('量子计算是一种利用量子力学原理进行计算的技术...', 'Quantum computing is a technology that computes using quantum mechanics...')}",
    "${L('机器学习是人工智能的一个分支...', 'Machine learning is a branch of artificial intelligence...')}",
    "${L('量子比特是量子计算的基本单位...', 'The qubit is the basic unit of quantum computing...')}"
  ],
  "top_n": 3,
  "return_documents": true
}`,
				resp: `{
  "model": "jina-reranker-v2-base-multilingual",
  "results": [
    {"index": 0, "relevance_score": 0.95, "document": {"text": "${L('量子计算是一种利用量子力学原理进行计算的技术...', 'Quantum computing is a technology that computes using quantum mechanics...')}"}},
    {"index": 2, "relevance_score": 0.87, "document": {"text": "${L('量子比特是量子计算的基本单位...', 'The qubit is the basic unit of quantum computing...')}"}},
    {"index": 1, "relevance_score": 0.12, "document": {"text": "${L('机器学习是人工智能的一个分支...', 'Machine learning is a branch of artificial intelligence...')}"}}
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
