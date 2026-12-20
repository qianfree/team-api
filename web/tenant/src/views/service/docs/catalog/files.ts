import type { Category } from '../types'

/** 文件素材（OpenAI Files 兼容） */
export const filesCategory: Category = {
	id: 'files',
	label: '文件素材',
	icon: 'paperclip',
	endpoints: [
		{
			id: 'files-upload',
			method: 'POST',
			path: '/v1/files',
			title: '上传文件',
			desc: '上传文件（multipart/form-data），返回 file_id 供视频参考素材等场景引用（references[].file_id）：网关在任务提交前自动把 file_id 替换为签名 URL（有效期至少 24 小时，覆盖上游排队时长）。仅平台对象存储模式可用；文件类型白名单、单文件大小与每租户存储配额由平台管理员配置，超限分别返回 400（file_type_not_allowed / storage_quota_exceeded）或 413（file_too_large）。',
			params: [
				{ field: 'file', type: 'file', desc: '要上传的文件（multipart 文件字段），不允许空文件', required: true },
				{ field: 'purpose', type: 'string', desc: '用途标记（OpenAI 词汇）：assistants / batch / fine-tune / fine-tuning / vision / user_data / evals，仅作元数据与列表过滤，不驱动网关行为', required: true },
			],
			example: {
				resp: `{
  "id": "file-AbC123xyz",
  "object": "file",
  "filename": "scene.mp4",
  "purpose": "user_data",
  "bytes": 4812389,
  "created_at": 1717100000,
  "status": "processed"
}`,
			},
		},
		{
			id: 'files-list',
			method: 'GET',
			path: '/v1/files',
			title: '文件列表',
			desc: '列出当前租户已上传的文件，按创建时间倒序。可用 purpose 过滤、limit 控制条数（默认 20，上限 100）。',
			params: [
				{ field: 'purpose', type: 'string', desc: '按用途标记过滤（查询参数）' },
				{ field: 'limit', type: 'integer', desc: '返回条数（默认 20，上限 100）' },
			],
			example: {
				resp: `{
  "object": "list",
  "data": [
    {
      "id": "file-AbC123xyz",
      "object": "file",
      "filename": "scene.mp4",
      "purpose": "user_data",
      "bytes": 4812389,
      "created_at": 1717100000,
      "status": "processed"
    }
  ]
}`,
			},
		},
		{
			id: 'files-retrieve',
			method: 'GET',
			path: '/v1/files/{file_id}',
			title: '文件详情',
			desc: '获取指定文件的元数据。附 url 字段时为对象存储预签名直链（临时可下载，默认有效期 60 分钟，可作调试预览；正式引用请使用 file_id 让网关自动替换）。',
			params: [
				{ field: 'file_id', type: 'string', desc: '文件 ID（路径参数，file- 前缀）', required: true },
			],
			example: {
				resp: `{
  "id": "file-AbC123xyz",
  "object": "file",
  "filename": "scene.mp4",
  "purpose": "user_data",
  "bytes": 4812389,
  "created_at": 1717100000,
  "status": "processed",
  "url": "https://oss.example.com/bucket/files/...?Expires=...&Signature=..."
}`,
			},
		},
		{
			id: 'files-content',
			method: 'GET',
			path: '/v1/files/{file_id}/content',
			title: '下载文件内容',
			desc: '流式下载文件原始内容（强制以附件形式返回，文件名经 RFC 5987 编码）。文件不存在返回 404（file_not_found）。',
			params: [
				{ field: 'file_id', type: 'string', desc: '文件 ID（路径参数）', required: true },
			],
			example: {
				resp: `// 200 OK
// Content-Type: video/mp4
// Content-Disposition: attachment; filename*=UTF-8''scene.mp4
<文件二进制流>`,
			},
		},
		{
			id: 'files-delete',
			method: 'DELETE',
			path: '/v1/files/{file_id}',
			title: '删除文件',
			desc: '删除指定文件。对象存储删除失败时记录保留待后台重试，但接口即返回成功；此后 file_id 引用将无法解析，请先确认没有进行中的任务依赖该文件。',
			params: [
				{ field: 'file_id', type: 'string', desc: '文件 ID（路径参数）', required: true },
			],
			example: {
				resp: `{
  "id": "file-AbC123xyz",
  "object": "file",
  "deleted": true
}`,
			},
		},
	],
}
