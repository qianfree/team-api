import type { Category } from '../types'
import { L } from '../L'

/** 图像生成（同步 + 异步） */
export const imagesCategory: Category = {
	id: 'images',
	label: L('图像生成', 'Image generation'),
	icon: 'photo',
	endpoints: [
		{
			id: 'images-generations',
			method: 'POST',
			path: '/v1/images/generations',
			title: L('生成图像', 'Generate images'),
			desc: L('AI 图像生成。根据文本描述生成图像，兼容 OpenAI Images API 格式。Gemini 系模型（Nano Banana）另支持原生分辨率档位、透明背景与任务式生成（放大 / 分层 SVG）；Gemini 渠道返回 b64_json + content_type（无 url 形态），OpenAI 兼容渠道按上游返回 url 或 b64_json。', 'AI image generation from a text description, compatible with the OpenAI Images API. Gemini models (Nano Banana) additionally support native resolution tiers, transparent backgrounds and task-style generation (upscale / layered SVG); Gemini channels return b64_json + content_type (no url form), while OpenAI-compatible channels return url or b64_json per the upstream.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID（如 dall-e-3、gemini-nano-banana-3）', 'Model ID (e.g. dall-e-3, gemini-nano-banana-3)'), required: true },
				{ field: 'prompt', type: 'string', desc: L('图像描述提示词', 'Image description prompt'), required: true },
				{ field: 'n', type: 'integer', desc: L('生成数量（默认 1；Gemini 原生生图模型仅支持 1，传大于 1 返回 400）', 'Number of images (default 1; Gemini native image models support only 1, values above 1 return 400)') },
				{ field: 'size', type: 'string', desc: L('图像尺寸（如 1024x1024、1792x1024）。Gemini 模型可直接传宽高比（如 16:9、1:1，含 ":" 时原样透传）；OpenAI 尺寸自动映射最接近的宽高比，未识别时回落 1:1', 'Image size (e.g. 1024x1024, 1792x1024). Gemini models accept an aspect ratio directly (e.g. 16:9, 1:1; values containing ":" are passed through as-is); OpenAI sizes are mapped to the closest aspect ratio, falling back to 1:1 when unrecognized') },
				{ field: 'quality', type: 'string', desc: L('图像质量。Gemini 原生档位 256 / 512 / 1K / 2K / 4K / 8K（大小写不敏感，8K 仅 Nano Banana 3）；OpenAI 值 standard 保持默认、hd / high 映射 2K，其余非空值一律按 1K 处理', 'Image quality. Gemini native tiers 256 / 512 / 1K / 2K / 4K / 8K (case-insensitive, 8K only on Nano Banana 3); OpenAI value standard keeps the default, hd / high map to 2K, and any other non-empty value is treated as 1K') },
				{ field: 'background', type: 'string', desc: L('背景控制（Gemini Nano Banana 3）：transparent 透明抠图（输出 4 通道 RGBA PNG）/ opaque 不透明 / auto，其他值返回 400', 'Background control (Gemini Nano Banana 3): transparent cutout (outputs 4-channel RGBA PNG) / opaque / auto; other values return 400') },
				{ field: 'task', type: 'string', desc: L('任务类型（Gemini Nano Banana 3）：upscale 直接放大 / svg_layering 生成可编辑分层 SVG，其他值返回 400', 'Task type (Gemini Nano Banana 3): upscale direct enlargement / svg_layering editable layered SVG; other values return 400') },
				{ field: 'response_format', type: 'string', desc: L('返回格式（url / b64_json，取决于模型支持）', 'Response format (url / b64_json, depending on model support)') },
				{ field: 'style', type: 'string', desc: L('风格（vivid / natural，dall-e 系）', 'Style (vivid / natural, dall-e series)') },
				{ field: 'output_format', type: 'string', desc: L('输出格式（png / jpg / webp）', 'Output format (png / jpg / webp)') },
				{ field: 'user', type: 'string', desc: L('用户标识', 'User identifier') },
			],
			example: {
				reqs: [
					{
						key: 't2i',
						label: L('文生图', 'Text to image'),
						desc: L('标准 OpenAI 协议请求。', 'Standard OpenAI protocol request.'),
						req: `{
  "model": "dall-e-3",
  "prompt": "A white siamese cat wearing sunglasses",
  "n": 1,
  "size": "1024x1024",
  "quality": "hd"
}`,
					},
					{
						key: 'transparent',
						label: L('透明素材', 'Transparent asset'),
						desc: L('Nano Banana 3：quality 直传原生档位，background=transparent 输出 4 通道 RGBA PNG（透明抠图 / 图层分解用素材），响应为 b64_json + content_type。', 'Nano Banana 3: quality passes a native tier directly and background=transparent outputs a 4-channel RGBA PNG (cutout / layer-separation asset); the response is b64_json + content_type.'),
						req: `{
  "model": "gemini-nano-banana-3",
  "prompt": "${L('一只戴墨镜的暹罗猫，纯主体素材，无背景', 'A siamese cat wearing sunglasses, isolated subject, no background')}",
  "quality": "2K",
  "background": "transparent"
}`,
					},
					{
						key: 'svg-layering',
						label: L('分层 SVG', 'Layered SVG'),
						desc: L('task=svg_layering 文生分层 SVG：返回两条数据（content_type 分别为 image/svg+xml 与 image/png），SVG 内嵌光栅图层并保留可编辑文本元素，适合海报/封面类设计稿。', 'task=svg_layering generates a layered SVG from text: two data entries are returned (content_type image/svg+xml and image/png); the SVG embeds raster layers and keeps editable text elements, suited to poster / cover design drafts.'),
						req: `{
  "model": "gemini-nano-banana-3",
  "prompt": "${L('电商促销海报：标题「年终大促」用大字号，副标题「全场 5 折起」，背景与前景文字分离为可编辑图层', 'E-commerce promo poster: headline Year-End Mega Sale in large type, subheadline Everything 50 percent off, with background and foreground text separated into editable layers')}",
  "task": "svg_layering",
  "quality": "2K"
}`,
					},
				],
				resp: `{
  "created": 1717100000,
  "data": [{
    "url": "https://cdn.example.com/img/abc123.png",
    "revised_prompt": "A siamese cat with striking blue eyes..."
  }]
}

// Gemini 系模型返回 b64 形态：
// { "created": 0, "data": [{ "b64_json": "<${L('图片 Base64', 'image Base64')}>", "content_type": "image/png" }] }`,
			},
		},
		{
			id: 'images-edits',
			method: 'POST',
			path: '/v1/images/edits',
			title: L('编辑图像', 'Edit images'),
			desc: L('图像编辑接口。基于源图像和文本描述进行编辑或局部修改，支持蒙版遮罩与多参考图。Gemini 系模型（Nano Banana）经本接口支持软编辑、二元蒙版编辑（边界受控的局部重绘）与直接放大（task=upscale）。image/images/mask 支持 multipart 文件、data URI 或裸 Base64（Gemini 模型不支持 http(s) 图片 URL，需自行转 Base64）。Gemini 渠道响应为 b64_json + content_type。', 'Image editing endpoint. Edits or partially modifies a source image based on a text description, with mask support and multiple reference images. Gemini models (Nano Banana) support soft editing, binary-mask editing (boundary-controlled inpainting) and direct upscaling (task=upscale) here. image / images / mask accept multipart files, data URIs or raw Base64 (Gemini models do not accept http(s) image URLs; convert to Base64 yourself). Gemini channels respond with b64_json + content_type.'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID（如 gemini-nano-banana-3）', 'Model ID (e.g. gemini-nano-banana-3)'), required: true },
				{ field: 'image', type: 'file | string | string[]', desc: L('源图像（multipart 文件、data URI 或 Base64）；二元蒙版编辑时为底图（不透明 PNG）', 'Source image (multipart file, data URI or Base64); for binary-mask editing it is the base image (opaque PNG)'), required: true },
				{ field: 'prompt', type: 'string', desc: L('编辑描述（task=upscale 时不可携带，其余场景必填）', 'Edit description (must not be sent with task=upscale; required otherwise)'), required: true },
				{ field: 'mask', type: 'file | string', desc: L('蒙版图像：Gemini 二元蒙版为无损 PNG（白色=编辑区、黑色=保留区，须与底图尺寸完全一致，上限 2K）；dall-e 系语义为透明区域=编辑区', 'Mask image: the Gemini binary mask is a lossless PNG (white = edit area, black = keep area, exactly matching the base image size, up to 2K); dall-e semantics treat transparent areas as the edit area') },
				{ field: 'images', type: 'string[]', desc: L('多张参考图（软编辑 / 风格参考 / 多图合成，与 image 按传入顺序合并）', 'Multiple reference images (soft editing / style reference / multi-image composition, merged with image in the given order)') },
				{ field: 'task', type: 'string', desc: L('任务类型（Gemini Nano Banana 3）：upscale 直接放大（不带 prompt）/ svg_layering 图生分层 SVG', 'Task type (Gemini Nano Banana 3): upscale direct enlargement (no prompt) / svg_layering image-to-layered-SVG') },
				{ field: 'quality', type: 'string', desc: L('输出分辨率档位（Gemini：1K / 2K / 4K / 8K；upscale 仅接受 2K / 4K / 8K，8K 需输入约 2K 以上）', 'Output resolution tier (Gemini: 1K / 2K / 4K / 8K; upscale accepts only 2K / 4K / 8K, and 8K needs input of roughly 2K or more)') },
				{ field: 'background', type: 'string', desc: L('背景控制（transparent / opaque / auto）', 'Background control (transparent / opaque / auto)') },
				{ field: 'n', type: 'integer', desc: L('生成数量（默认 1；Gemini 原生生图模型仅支持 1）', 'Number of images (default 1; Gemini native image models support only 1)') },
				{ field: 'size', type: 'string', desc: L('输出尺寸或宽高比（如 1024x1024、16:9）', 'Output size or aspect ratio (e.g. 1024x1024, 16:9)') },
				{ field: 'response_format', type: 'string', desc: L('返回格式（url / b64_json）', 'Response format (url / b64_json)') },
				{ field: 'user', type: 'string', desc: L('用户标识', 'User identifier') },
			],
			example: {
				reqs: [
					{
						key: 'soft-edit',
						label: L('软编辑', 'Soft edit'),
						desc: L('传参考图 + 编辑描述（不带 mask）：适合日常局部编辑与多图合成，周围光影由模型自由协调。', 'Reference images plus an edit description (no mask): suited to everyday partial edits and multi-image composition; the model freely harmonizes the surrounding light and shadows.'),
						req: `{
  "model": "gemini-nano-banana-3",
  "prompt": "${L('把沙发换成皮质沙发，保持房间布局不变', 'Replace the sofa with a leather one, keeping the room layout unchanged')}",
  "image": "data:image/png;base64,<${L('参考图 Base64', 'reference image Base64')}>",
  "quality": "2K"
}`,
					},
					{
						key: 'mask-json',
						label: L('蒙版编辑', 'Mask edit'),
						desc: L('二元蒙版编辑：image 为底图、mask 为同尺寸无损 PNG（白=编辑、黑=保留），修改严格限制在蒙版范围内、边界柔和混合，适合产品修图 / 虚拟试穿等需要精确空间边界的场景。上限 2K，输出尺寸跟随底图。', 'Binary-mask editing: image is the base image and mask is a lossless PNG of the same size (white = edit, black = keep); changes are strictly confined to the mask with soft edge blending, suited to product retouching / virtual try-on and other cases needing precise spatial boundaries. Up to 2K; output size follows the base image.'),
						req: `{
  "model": "gemini-nano-banana-3",
  "prompt": "${L('仅将蒙版区域内的衬衫替换为深蓝色西装', 'Replace only the shirt inside the masked area with a navy suit')}",
  "image": "data:image/png;base64,<${L('底图 Base64', 'base image Base64')}>",
  "mask": "data:image/png;base64,<${L('二元蒙版 Base64', 'binary mask Base64')}>
}`,
					},
					{
						key: 'mask-multipart',
						label: L('SDK 调用', 'SDK call'),
						desc: L('官方 OpenAI SDK 的 images.edit() 走 multipart 表单，image / mask 直接传文件句柄，网关自动归一化。蒙版可用任意画笔工具制作：涂抹区域导出为白底 PNG，其余涂黑。', 'The official OpenAI SDK images.edit() uses a multipart form; pass file handles for image / mask and the gateway normalizes them. Make the mask with any painting tool: export the painted area as a white-on-transparent PNG and fill the rest black.'),
						req: `from openai import OpenAI

client = OpenAI(base_url="https://<网关地址>/v1", api_key="<API Key>")

result = client.images.edit(
    model="gemini-nano-banana-3",
    image=open("base.png", "rb"),   # ${L('底图（不透明 PNG）', 'base image (opaque PNG)')}
    mask=open("mask.png", "rb"),    # ${L('二元蒙版：白=编辑、黑=保留（与底图同尺寸）', 'binary mask: white = edit, black = keep (same size as the base image)')}
    prompt="${L('把蒙版区域内的旧沙发换成米色布艺沙发', 'Replace the old sofa in the masked area with a beige fabric one')}",
    n=1,
)`,
					},
					{
						key: 'upscale',
						label: L('放大', 'Upscale'),
						desc: L('task=upscale 直接放大：不携带 prompt，quality 指定目标档位（2K/4K/8K；放大到 8K 需输入约 2K 以上，更小输入需先放大到 2K 再二次放大）。输出跟随输入的透明性：透明输入出 PNG、不透明输入出 JPEG。', 'task=upscale enlarges directly: no prompt, quality sets the target tier (2K/4K/8K; upscaling to 8K needs input of roughly 2K or more, smaller inputs should be upscaled to 2K first, then again). Output transparency follows the input: transparent input yields PNG, opaque input yields JPEG.'),
						req: `{
  "model": "gemini-nano-banana-3",
  "task": "upscale",
  "quality": "4K",
  "image": "data:image/png;base64,<${L('待放大图片 Base64', 'image to upscale Base64')}>
}`,
					},
				],
				resp: `{
  "created": 0,
  "data": [{
    "b64_json": "<${L('图片 Base64', 'image Base64')}>",
    "content_type": "image/png"
  }]
}`,
			},
		},
		{
			id: 'images-generations-async-submit',
			method: 'POST',
			path: '/v1/images/generations/async',
			title: L('异步生成图像', 'Generate images async'),
			desc: L('异步图像生成任务提交，请求体与同步接口一致（顶层 n 需为 1~10 的整数）。适用场景：阿里云百炼任务式图像上游（通义万相 wanx、qwen-image 等）始终走本接口；部分同步厂商在平台开启开关后也可异步化。不支持的模型返回 400（image_async_disabled，提示改用同步接口）。', 'Submits an async image generation task; the request body matches the sync endpoint (top-level n must be an integer from 1 to 10). Use cases: Alibaba Bailian task-style image upstreams (Tongyi Wanxiang wanx, qwen-image, etc.) always go through this endpoint; some sync vendors can be made async after the platform enables a switch. Unsupported models return 400 (image_async_disabled, suggesting the sync endpoint).'),
			params: [
				{ field: 'model', type: 'string', desc: L('模型 ID（如 wanx2.1-t2i-turbo、qwen-image）', 'Model ID (e.g. wanx2.1-t2i-turbo, qwen-image)'), required: true },
				{ field: 'prompt', type: 'string', desc: L('图像描述提示词', 'Image description prompt'), required: true },
				{ field: 'size', type: 'string', desc: L('图像尺寸（如 1024x1024）', 'Image size (e.g. 1024x1024)') },
				{ field: 'n', type: 'integer', desc: L('生成数量（1~10，默认 1）', 'Number of images (1-10, default 1)') },
			],
			example: {
				req: `{
  "model": "wanx2.1-t2i-turbo",
  "prompt": "A white siamese cat wearing sunglasses",
  "size": "1024x1024"
}`,
				resp: `{
  "id": "task_abc123",
  "status": "SUBMITTED",
  "model": "wanx2.1-t2i-turbo",
  "created_at": 1717100000
}`,
			},
		},
		{
			id: 'images-generations-async-fetch',
			method: 'GET',
			path: '/v1/images/generations/async/{task_id}',
			title: L('获取生图进度', 'Get image task progress'),
			desc: L('查询异步图像生成任务结果。轮询本接口直到 status 为 SUCCESS（含图片结果）或 FAILURE（含 error）。建议轮询间隔 2~3 秒。状态流转：SUBMITTED / QUEUED / IN_PROGRESS → SUCCESS / FAILURE；同步厂商异步化的任务成功时另附 data 数组（OpenAI ImageResponse 形态）。', 'Queries an async image generation task. Poll this endpoint until status is SUCCESS (with image results) or FAILURE (with error). A 2-3 second polling interval is recommended. Status flow: SUBMITTED / QUEUED / IN_PROGRESS → SUCCESS / FAILURE; async-ified sync-vendor tasks also attach a data array on success (OpenAI ImageResponse shape).'),
			params: [
				{ field: 'task_id', type: 'string', desc: L('任务 ID（路径参数，task_ 前缀）', 'Task ID (path parameter, task_ prefix)'), required: true },
			],
			example: {
				resp: `{
  "id": "task_abc123",
  "status": "SUCCESS",
  "model": "wanx2.1-t2i-turbo",
  "created_at": 1717100000,
  "completed_at": 1717100030,
  "url": "https://cdn.example.com/img/abc123.png"
}`,
			},
		},
	],
}
