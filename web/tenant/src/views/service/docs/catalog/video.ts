import type { Category } from '../types'

/** 视频生成（OpenAI Videos 协议 + 通用任务端点） */
export const videoCategory: Category = {
	id: 'video',
	label: '视频生成',
	icon: 'film',
	endpoints: [
		{
			id: 'videos-create',
			method: 'POST',
			path: '/v1/videos',
			title: '生成视频（OpenAI）',
			desc: '创建视频生成任务，兼容 OpenAI Videos 协议（openai-python / openai-node SDK 的 client.videos.create），支持 multipart 表单与 JSON 两种请求编码。异步任务模式：提交后返回 Video 对象（status: queued），轮询 Retrieve 直到 completed。参考素材（含首帧图）统一经 references 扩展字段传递，支持多参考图、参考视频、参考音频与首尾帧（Seedance / MiniMax H3 / 万相 wan3.0 等多模态参考模型）；厂商音频开关、水印等私有参数经 extra 透传。历史字段 input_reference / sound / generate_audio / watermark 已移除，命中返回 400（field_deprecated）。参考素材参数错误返回 400，错误码：invalid_references / invalid_reference_role / invalid_reference_source / reference_mode_conflict / reference_file_not_found / reference_file_type_mismatch / too_many_references / reference_not_supported。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID（如 doubao-seedance-2-0-260128、MiniMax-H3、wan3.0-video）', required: true },
				{ field: 'prompt', type: 'string', desc: '视频描述提示词。多模态参考模型在提示词中按「图片N / 视频N / 音频N」引用素材（N 为同类素材在 references 中的顺序，从 1 起）', required: true },
				{ field: 'seconds', type: 'string | number', desc: '视频时长（秒），字符串与数字均可。各模型档位不同，缺省由模型决定' },
				{ field: 'size', type: 'string', desc: '分辨率。值原样透传，请传目标模型的官方档位词汇（如 Seedance 的 720p/1080p、MiniMax H3 的 768P/2K、wan3.0 的 720P/1080P）' },
				{ field: 'aspect_ratio', type: 'string', desc: '屏幕比例（扩展字段，如 16:9 / 9:16 / 1:1），原样透传，不传由模型取默认' },
				{ field: 'references', type: 'array', desc: '参考素材唯一通道：有序列表 [{role, url | file_id, duration?}]。role ∈ first_frame / last_frame / reference_image / reference_video / reference_audio / file / link（首帧用 first_frame；file=文档、link=网页仅万相 wan3.0 支持，各 ≤1 且互斥）；url 支持 http(s)、base64 data URL（MIME 须与角色匹配）、厂商素材 URI（asset:// / mm_file:// / oss://，仅对应厂商渠道有效）；file_id 为 /v1/files 上传的文件（形态 file-xxx，同租户，类型须与角色匹配，link 不接受 file_id），url 与 file_id 二选一；duration（秒，可选）用于声明 reference_video 时长以参与渠道能力路由。列表顺序即提示词「图片N/视频N/音频N」编号依据；首尾帧与 reference_* / file / link 互斥；协议层上限：总数 20、参考图 9、参考视频 3、参考音频 3，模型特有约束由模型侧校验。官方 SDK 经 extra_body 传入时须 JSON 字符串：extra_body={"references": JSON.stringify([...])}' },
				{ field: 'extra', type: 'object', desc: '厂商私有参数透传（扩展字段）：已知键（可灵 mode/negative_prompt/cfg_scale/camera_control/image_tail、火山 seed/watermark/return_last_frame、阿里 audio_url/prompt_extend、音频开关 sound("on"/"off")/generate_audio(bool) 等）直接写键名由网关映射并联动计费；其余键按上游原生路径平铺深合并' },
			],
			example: {
				reqs: [
					{
						key: 't2v',
						label: '文生视频',
						desc: '仅传提示词 prompt，不传 references；seconds / size / aspect_ratio 控制时长、分辨率与比例，音频/水印等厂商参数通过 extra 透传。',
						req: `{
  "model": "doubao-seedance-2-0-260128",
  "prompt": "航拍镜头缓缓掠过云海之上的雪山日出，金色阳光洒在山脊上，电影质感",
  "seconds": "5",
  "size": "720p",
  "aspect_ratio": "16:9",
  "extra": {
    "generate_audio": true,
    "watermark": false
  }
}`,
					},
					{
						key: 'first-frame',
						label: '首帧',
						desc: '通过 references 传入 1 张 role 为 first_frame 的起始帧图片（支持 http(s) URL、base64 data URL 或 /v1/files 上传后的 file_id）；首帧不可与 reference_* 混用。',
						req: `{
  "model": "doubao-seedance-2-0-260128",
  "prompt": "镜头缓缓拉远，画面中的橘猫伸懒腰后跳下窗台，窗外树叶随风轻晃",
  "seconds": "5",
  "size": "720p",
  "aspect_ratio": "16:9",
  "references": [
    {
      "role": "first_frame",
      "url": "https://cdn.example.com/cat-first-frame.png"
    }
  ]
}`,
					},
					{
						key: 'first-last-frame',
						label: '首尾帧',
						desc: '在 references 中成对传入 first_frame（首帧）与 last_frame（尾帧），生成两帧之间的过渡视频；尾帧需搭配首帧使用，且不可与 reference_* 混用。',
						req: `{
  "model": "doubao-seedance-2-0-260128",
  "prompt": "画面从清晨薄雾中的海面平滑过渡到傍晚金色晚霞，镜头保持缓慢推进",
  "seconds": "5",
  "size": "720p",
  "aspect_ratio": "16:9",
  "references": [
    {
      "role": "first_frame",
      "url": "https://cdn.example.com/sunrise.png"
    },
    {
      "role": "last_frame",
      "url": "https://cdn.example.com/sunset.png"
    }
  ]
}`,
					},
					{
						key: 'omni-ref',
						label: '全能参考',
						desc: '组合多模态参考素材（reference_image / reference_video / reference_audio，万相 wan3.0 另支持 file / link），在 prompt 中按同类素材顺序以「图片1 / 视频1 / 音频1」指代；大素材建议先经 POST /v1/files 上传换 file_id，参考视频可声明 duration（秒）辅助渠道能力路由。',
						req: `{
  "model": "doubao-seedance-2-0-260128",
  "prompt": "图片1中的人物在图片2的雨夜街头模仿视频1的运镜方式奔跑，背景配乐参考音频1的节奏",
  "seconds": "10",
  "size": "720p",
  "aspect_ratio": "16:9",
  "references": [
    {
      "role": "reference_image",
      "url": "https://cdn.example.com/hero.png"
    },
    {
      "role": "reference_image",
      "url": "https://cdn.example.com/rainy-street.png"
    },
    {
      "role": "reference_video",
      "file_id": "file-AbC123xyz",
      "duration": 6
    },
    {
      "role": "reference_audio",
      "file_id": "file-DeF456uvw"
    }
  ]
}`,
					},
				],
				resp: `{
  "id": "video_abc123",
  "object": "video",
  "created_at": 1717100000,
  "status": "queued",
  "progress": 0,
  "model": "doubao-seedance-2-0-260128"
}`,
			},
		},
		{
			id: 'videos-retrieve',
			method: 'GET',
			path: '/v1/videos/{video_id}',
			title: '获取视频进度（OpenAI）',
			desc: '查询视频任务，返回官方 Video 对象（status: queued / in_progress / completed / failed），任务仅对创建它的租户可见（不存在返回 404）。非终态响应携带 openai-poll-after-ms 轮询间隔建议头；生成失败以 status=failed + error 对象表达（HTTP 仍为 200）。completed 时附扩展字段 video_url：免 API Key 可直接播放/下载的交付链接，每次查询重新签发（有效期默认 24 小时，过期后重新查询即可）。产物已转存平台对象存储时 video_url 为对象存储预签名直链（客户端直连下载，支持 Range 拖动播放）；未转存（关闭转存 / 回源放行）时为平台签名链接，由平台代理回源输出。产物开启转存时，上游已完成但转存未完成期间保持 in_progress（progress=99），转存完成后才返回 completed + video_url（完成后超过 30 分钟仍未转存成功则放行 completed，链接改走实时回源）。',
			params: [
				{ field: 'video_id', type: 'string', desc: '视频任务 ID（路径参数，video_ 前缀）', required: true },
			],
			example: {
				resp: `{
  "id": "video_abc123",
  "object": "video",
  "created_at": 1717100000,
  "completed_at": 1717100300,
  "status": "completed",
  "progress": 100,
  "model": "doubao-seedance-2-0-260128",
  "prompt": "图片1的人物在视频1的场景中奔跑，背景音乐参考音频1",
  "seconds": "10",
  "video_url": "https://oss.example.com/bucket/tasks/video_abc123/video.mp4?Expires=1817103900&OSSAccessKeyId=...&Signature=..."
}`,
			},
		},
		{
			id: 'videos-content',
			method: 'GET',
			path: '/v1/videos/{video_id}/content',
			title: '下载视频（OpenAI）',
			desc: '下载已完成视频的二进制流（mp4），需 API Key 认证（官方 SDK 的 videos.download_content 走此端点）。仅 status=completed 且产物转存就绪可下载（进行中返回 video_not_ready）；平台代理输出字节，不暴露上游 CDN 直链，支持 HTTP Range 断点续传；也可直接使用查询响应中的 video_url 签名直链（免认证）。variant 仅支持默认 video。',
			params: [
				{ field: 'video_id', type: 'string', desc: '视频任务 ID（路径参数）', required: true },
				{ field: 'variant', type: 'string', desc: '内容变体（查询参数），仅支持 video（默认）' },
			],
			example: {
				resp: `// 200 OK
// Content-Type: video/mp4
<视频二进制流>`,
			},
		},
		{
			id: 'videos-delete',
			method: 'DELETE',
			path: '/v1/videos/{video_id}',
			title: '删除视频（OpenAI）',
			desc: '删除视频任务与产物（软删除，网关保留计费与审计记录，删除后查询与下载均返回 404）。仅 completed / failed 终态可删；计费尚未结算（billing_pending）时不可删。',
			params: [
				{ field: 'video_id', type: 'string', desc: '视频任务 ID（路径参数）', required: true },
			],
			example: {
				resp: `{
  "id": "video_abc123",
  "object": "video.deleted",
  "deleted": true
}`,
			},
		},
		{
			id: 'video-generations',
			method: 'POST',
			path: '/v1/video/generations',
			title: '生成视频（通用）',
			desc: '提交视频生成任务（通用任务端点，参数收敛为固定词汇）。历史重复词汇已废弃，命中直接返回 400（field_deprecated）并提示替代字段，废弃名单：seconds / size / ratio / images / media / content / metadata / mode / generate_audio / first_frame_image / last_frame_image / subject_reference / prompt_optimizer / fast_pretreatment / aigc_watermark。厂商参数统一经 extra 传递：网关认识的已知键（可灵 mode/cfg_scale/camera_control/image_tail、火山 seed/watermark/return_last_frame、阿里 negative_prompt/audio_url/prompt_extend、音频开关 sound("on"/"off")/generate_audio(bool)）直接写键名由网关映射并联动计费，其余键按上游原生路径平铺透传。顶层 watermark 与 extra.watermark 同传且值不一致返回 400（field_conflict）。',
			params: [
				{ field: 'model', type: 'string', desc: '模型 ID（如 kling-video-v1、doubao-seedance-2-0-260128、wan3.0-video）', required: true },
				{ field: 'prompt', type: 'string', desc: '视频描述提示词（字段必填，可传空串 ""；纯图生视频场景）', required: true },
				{ field: 'duration', type: 'integer', desc: '视频时长（整数秒）；-1 = 智能时长（部分模型支持）' },
				{ field: 'resolution', type: 'string', desc: '分辨率档位，传目标模型的原生词汇（如 720P / 2K / 1080p）' },
				{ field: 'aspect_ratio', type: 'string', desc: '画面比例，如 16:9 / 9:16 / 1:1' },
				{ field: 'sound', type: 'string', desc: '音频开关："on" / "off"（宽松兼容 bool，部分模型支持）' },
				{ field: 'watermark', type: 'boolean', desc: '水印开关（宽松兼容 "on" / "off" / "true" / "false"），映射到各上游原生水印字段；与 extra.watermark 同传时须一致' },
				{ field: 'references', type: 'array', desc: '参考素材列表 [{role, url|file_id, duration?}]，规则与 /v1/videos 一致：role ∈ first_frame / last_frame / reference_image / reference_video / reference_audio / file / link（file=文档文件参考、link=网页链接参考，万相 wan3.0 原生：各最多 1 个且互斥、可与 reference_* 组合）；file_id 为 /v1/files 上传文件的引用（link 不接受 file_id）；duration（秒，可选）用于声明 reference_video 时长以参与渠道能力路由' },
				{ field: 'extra', type: 'object', desc: '厂商参数唯一通道：已知键直接写键名，由网关映射到上游正确位置并联动计费；其余键按上游原生路径写（嵌套支持点路径深合并），model/callback_url 与计费规格字段受保护' },
			],
			example: {
				reqs: [
					{
						key: 't2v',
						label: '文生视频',
						desc: '仅传提示词 prompt，使用 duration / resolution / aspect_ratio / sound / watermark 等收敛字段；厂商私有参数（如可灵 mode）放入 extra。',
						req: `{
  "model": "kling-video-v1",
  "prompt": "航拍镜头缓缓掠过云海之上的雪山日出，金色阳光洒在山脊上，电影质感",
  "duration": 5,
  "resolution": "1080p",
  "aspect_ratio": "16:9",
  "sound": "on",
  "watermark": false,
  "extra": {
    "mode": "std"
  }
}`,
					},
					{
						key: 'first-frame',
						label: '首帧',
						desc: '通过 references 传 1 张 role 为 first_frame 的起始帧图片（支持 url 或 /v1/files 返回的 file_id）；纯图生视频场景下 prompt 必填但可传空串 ""。',
						req: `{
  "model": "kling-video-v1",
  "prompt": "画面中的橘猫伸懒腰后跳下窗台，慢动作，柔和自然光",
  "duration": 5,
  "resolution": "1080p",
  "aspect_ratio": "16:9",
  "references": [
    {
      "role": "first_frame",
      "url": "https://cdn.example.com/cat-first-frame.png"
    }
  ],
  "extra": {
    "mode": "std"
  }
}`,
					},
					{
						key: 'first-last-frame',
						label: '首尾帧',
						desc: '在 references 中成对传入 first_frame 与 last_frame 限定起止画面；首尾帧与 reference_* / file / link 互斥。',
						req: `{
  "model": "doubao-seedance-2-0-260128",
  "prompt": "画面从清晨薄雾中的海面平滑过渡到傍晚金色晚霞，镜头缓慢推进",
  "duration": 5,
  "resolution": "720p",
  "aspect_ratio": "16:9",
  "references": [
    {
      "role": "first_frame",
      "url": "https://cdn.example.com/sunrise.png"
    },
    {
      "role": "last_frame",
      "url": "https://cdn.example.com/sunset.png"
    }
  ]
}`,
					},
					{
						key: 'omni-ref',
						label: '全能参考',
						desc: '多模态组合参考（图片 / 视频 / 音频，万相 wan3.0 另支持 file 文档或 link 网页二选一）；参考视频可附 duration（秒）参与渠道能力路由，wan3.0 支持 duration=-1 智能时长。',
						req: `{
  "model": "wan3.0-video",
  "prompt": "图片1中的主角在雨夜街头模仿视频1的动作奔跑，背景音乐参考音频1",
  "duration": 10,
  "resolution": "720P",
  "aspect_ratio": "16:9",
  "sound": "on",
  "references": [
    {
      "role": "reference_image",
      "url": "https://cdn.example.com/hero.png"
    },
    {
      "role": "reference_video",
      "file_id": "file-AbC123xyz",
      "duration": 6
    },
    {
      "role": "reference_audio",
      "file_id": "file-DeF456uvw"
    }
  ],
  "extra": {
    "prompt_extend": true
  }
}`,
					},
				],
				resp: `{
  "id": "task_abc123",
  "status": "SUBMITTED",
  "model": "kling-video-v1",
  "created_at": 1717100000
}`,
			},
		},
		{
			id: 'video-fetch',
			method: 'GET',
			path: '/v1/video/generations/{task_id}',
			title: '获取视频进度（通用）',
			desc: '查询视频生成任务结果（task_id 需带 task_ 前缀）。返回任务状态与结果地址：成功（status=SUCCESS）时 url 为结果地址——JS 插件任务为平台统一内容链接（签名直链，可直接下载），其余平台为上游结果地址；上游已完成但产物仍在转存平台对象存储的 JS 插件任务保持 IN_PROGRESS（progress=99%），转存完成后才返回 SUCCESS + url。成功任务附 usage 用量对象（渠道上报了哪些字段才出现哪些）。',
			params: [
				{ field: 'task_id', type: 'string', desc: '任务 ID（路径参数，task_ 前缀）', required: true },
			],
			example: {
				resp: `{
  "id": "task_abc123",
  "status": "SUCCESS",
  "model": "kling-video-v1",
  "created_at": 1717100000,
  "progress": "100%",
  "url": "https://cdn.example.com/video/abc123.mp4",
  "completed_at": 1717100300,
  "usage": {
    "output_video_seconds": 5,
    "resolution": "1080p",
    "prompt_tokens": 0,
    "completion_tokens": 38000,
    "total_tokens": 38000
  }
}`,
			},
		},
		{
			id: 'tasks-content',
			method: 'GET',
			path: '/v1/tasks/{task_id}/content',
			title: '任务产物直链',
			desc: '异步任务产物的统一内容链接（免 API Key，链接本身即授权，供浏览器 / <video> 标签 / 下游直接拉取）：{站点}/v1/tasks/{task_id}/content?expires=<unix 时间戳>&signature=<HMAC 签名>。任务查询接口回填的交付链接优先为对象存储预签名直链（字节不过平台、支持 Range），不可直连时回落本平台签名链接由平台代理回源。签名有效期默认 24 小时（平台可配置），过期后重新查询任务即可获得新链接；仅 SUCCESS 任务可访问，保留期过后返回 410。',
			params: [
				{ field: 'task_id', type: 'string', desc: '任务 ID（路径参数）', required: true },
				{ field: 'artifact_key', type: 'string', desc: '子产物标识（可选路径参数，多产物任务指定具体工件，不传取主产物）' },
				{ field: 'expires / signature', type: 'string', desc: '签名参数（查询参数，由任务查询返回的链接自带，无需自行构造）' },
			],
			example: {
				resp: `// 200 OK
// Content-Type: video/mp4
<任务产物二进制流>`,
			},
		},
	],
}
