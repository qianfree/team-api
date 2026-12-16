import type { Category } from '../types'

/**
 * 厂商官方协议直连：MiniMax / 阿里 DashScope / Suno 官方 SDK 换 base_url 即可直连的端点。
 * 与通用端点并存：同一模型通常既能走 /v1/videos（OpenAI 协议收敛），也能走官方原生协议。
 */
export const officialCategory: Category = {
	id: 'official',
	label: '厂商官方协议直连',
	icon: 'externalLink',
	endpoints: [
		{
			id: 'minimax-v2-submit',
			method: 'POST',
			path: '/v2/video_generation',
			title: 'MiniMax 提交视频（v2）',
			desc: 'MiniMax 官方视频协议 v2 入口（H3 系列），官方 SDK 替换 base_url 即可直连。提交排队任务后轮询查询接口取结果。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID', required: true },
				{ field: 'content', type: 'array', desc: '内容数组，须含至少一个非空 text 项（首项 text 作为提示词；可携带图片等元素）', required: true },
				{ field: 'resolution', type: 'string', desc: '分辨率（官方档位词汇）', required: true },
				{ field: 'duration', type: 'string | number', desc: '时长（秒，正整数，字符串与数字均可）', required: true },
				{ field: 'ratio', type: 'string', desc: '画面比例' },
				{ field: 'aigc_watermark', type: 'boolean', desc: '是否添加 AI 生成水印' },
			],
			example: {
				req: `{
  "model": "MiniMax-H3",
  "content": [
    {"type": "text", "text": "航拍雪山日出，电影质感"},
    {"type": "image_url", "image_url": {"url": "https://cdn.example.com/first-frame.png"}}
  ],
  "resolution": "1080p",
  "duration": 5,
  "ratio": "16:9"
}`,
				resp: `{
  "task_id": "task_abc123"
}`,
			},
		},
		{
			id: 'minimax-v2-query',
			method: 'GET',
			path: '/v2/query/video_generation/{task_id}',
			title: 'MiniMax 查询视频（v2）',
			desc: '查询 MiniMax v2 视频任务，返回 {"task": {...}} 官方 VideoTask 形态。status 枚举：queued / running / succeeded / failed；失败附 error 对象，成功附 content.url 交付地址与 usage 用量。',
			params: [
				{ field: 'task_id', type: 'string', desc: '任务 ID（路径参数）', required: true },
			],
			example: {
				resp: `{
  "task": {
    "id": "task_abc123",
    "model": "MiniMax-H3",
    "status": "succeeded",
    "created_at": 1717100000,
    "updated_at": 1717100030,
    "content": { "url": "https://cdn.example.com/video/abc123.mp4" },
    "resolution": "1080p",
    "duration": 5,
    "ratio": "16:9",
    "usage": { "completion_tokens": 38000, "total_tokens": 38000 }
  }
}`,
			},
		},
		{
			id: 'minimax-v2-cancel',
			method: 'DELETE',
			path: '/v2/video_generation/{task_id}',
			title: 'MiniMax 取消视频（v2）',
			desc: '取消仍在排队（queued）的 MiniMax v2 任务，不删除任务记录（网关保留计费与审计）。仅排队中可取消，已运行或已终结返回 400（task_not_cancellable）；取消结果以上游确认为准。',
			params: [
				{ field: 'task_id', type: 'string', desc: '任务 ID（路径参数）', required: true },
			],
			example: {
				resp: `{
  "task_id": "task_abc123",
  "action": "cancelled",
  "status": "cancelled"
}`,
			},
		},
		{
			id: 'minimax-v1-submit',
			method: 'POST',
			path: '/v1/video_generation',
			title: 'MiniMax 提交视频（v1）',
			desc: 'MiniMax 官方视频协议 v1 入口（Hailuo 系列，扁平字段形态），文生 / 图生 / 首尾帧 / 主体参考四形态共用。model 与（prompt / first_frame_image / subject_reference 至少其一）必填；callback_url 不参与任务体。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID', required: true },
				{ field: 'prompt', type: 'string', desc: '提示词（文生视频）' },
				{ field: 'first_frame_image', type: 'string', desc: '首帧图 URL（图生视频）' },
				{ field: 'last_frame_image', type: 'string', desc: '尾帧图 URL（首尾帧，搭配 first_frame_image）' },
				{ field: 'subject_reference', type: 'string', desc: '主体参考图 URL（主体参考）' },
				{ field: 'duration', type: 'integer', desc: '时长（秒）' },
				{ field: 'resolution', type: 'string', desc: '分辨率' },
				{ field: 'prompt_optimizer', type: 'boolean', desc: '是否启用提示词优化' },
				{ field: 'fast_pretreatment', type: 'boolean', desc: '是否启用快速预处理' },
				{ field: 'aigc_watermark', type: 'boolean', desc: '是否添加 AI 生成水印' },
			],
			example: {
				req: `{
  "model": "hailuo-02",
  "prompt": "画面中的橘猫伸懒腰后跳下窗台，慢动作",
  "duration": 6,
  "resolution": "768P"
}`,
				resp: `{
  "task_id": "task_abc123",
  "base_resp": {
    "status_code": 0,
    "status_msg": "success"
  }
}`,
			},
		},
		{
			id: 'minimax-v1-query',
			method: 'GET',
			path: '/v1/query/video_generation',
			title: 'MiniMax 查询视频（v1）',
			desc: '按 task_id 查询 MiniMax v1 视频任务（官方无独立详情路径，经查询参数传递）。status 枚举：Preparing / Queueing / Processing / Success / Fail；成功时附 file_id 与 download_url（网关增补的平台交付地址）。',
			params: [
				{ field: 'task_id', type: 'string', desc: '任务 ID（查询参数）', required: true },
			],
			example: {
				resp: `{
  "task_id": "task_abc123",
  "status": "Success",
  "file_id": "file-xyz",
  "video_width": 1920,
  "video_height": 1080,
  "download_url": "https://cdn.example.com/video/abc123.mp4",
  "base_resp": {
    "status_code": 0,
    "status_msg": "success"
  }
}`,
			},
		},
		{
			id: 'ali-video-submit',
			method: 'POST',
			path: '/v1/services/aigc/video-generation/video-synthesis',
			title: '阿里提交视频（DashScope）',
			desc: '阿里 DashScope 官方视频协议入口（wan2.x / wan3.0 系列），阿里 SDK 替换 base_url 即可直连。model 与 input.prompt / input.media 至少其一必填。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID（如 wan3.0-video）', required: true },
				{ field: 'input', type: 'object', desc: '输入：{ prompt, negative_prompt, audio_url, media: [{type, url}] }', required: true },
				{ field: 'parameters', type: 'object', desc: '参数：{ resolution, ratio, size, duration（-1=智能时长）, audio, seed, prompt_extend, watermark }' },
			],
			example: {
				req: `{
  "model": "wan3.0-video",
  "input": {
    "prompt": "航拍镜头缓缓掠过云海之上的雪山日出",
    "media": [
      {"type": "image", "url": "https://cdn.example.com/first-frame.png"}
    ]
  },
  "parameters": {
    "resolution": "1080P",
    "ratio": "16:9",
    "duration": 5,
    "audio": true
  }
}`,
				resp: `{
  "output": {
    "task_status": "PENDING",
    "task_id": "task_abc123"
  },
  "request_id": "req-server-side"
}`,
			},
		},
		{
			id: 'ali-video-query',
			method: 'GET',
			path: '/v1/tasks/{task_id}',
			title: '阿里查询视频（DashScope）',
			desc: '查询 DashScope 视频任务，回放缓存的上游响应形态。output.task_status 枚举：PENDING / RUNNING / SUCCEEDED / FAILED；成功时附 output.video_url 交付地址，失败附 output.code / output.message。',
			params: [
				{ field: 'task_id', type: 'string', desc: '任务 ID（路径参数）', required: true },
			],
			example: {
				resp: `{
  "output": {
    "task_id": "task_abc123",
    "task_status": "SUCCEEDED",
    "video_url": "https://cdn.example.com/video/abc123.mp4",
    "submit_time": "2026-12-10 10:00:00",
    "end_time": "2026-12-10 10:02:30"
  },
  "usage": { "video_count": 1 },
  "request_id": "req-server-side"
}`,
			},
		},
		{
			id: 'suno-submit',
			method: 'POST',
			path: '/suno/submit/{action}',
			title: 'Suno 提交音乐任务',
			desc: 'Suno 音乐生成任务提交。action 从路径透传（如 music / lyrics，默认 music），请求体按 Suno 官方格式原样透传任务管线，不走通用视频端点的参数收敛。',
			params: [
				{ field: 'action', type: 'string', desc: '任务动作（路径参数，Suno 官方词汇）', required: true },
			],
			example: {
				req: `// POST /suno/submit/music
{
  "prompt": "an upbeat lo-fi hip hop track about late night coding",
  "custom_mode": false,
  "instrumental": true
}`,
				resp: `{
  "id": "task_abc123",
  "status": "SUBMITTED",
  "model": "suno-music",
  "created_at": 1717100000
}`,
			},
		},
		{
			id: 'suno-fetch',
			method: 'POST',
			path: '/suno/fetch',
			title: 'Suno 查询任务（批量）',
			desc: '按 task_id 查询单个 Suno 任务（body 传 task_id），响应形态与通用任务查询一致。',
			params: [
				{ field: 'task_id', type: 'string', desc: '任务 ID（请求体字段）', required: true },
			],
		},
		{
			id: 'suno-fetch-one',
			method: 'GET',
			path: '/suno/fetch/{task_id}',
			title: 'Suno 查询任务',
			desc: '查询指定 Suno 任务的结果，响应形态与通用任务查询一致（status / progress / url / usage）。',
			params: [
				{ field: 'task_id', type: 'string', desc: '任务 ID（路径参数）', required: true },
			],
		},
	],
}
