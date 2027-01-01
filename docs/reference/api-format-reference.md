# API 接口格式参考

本文档是 CLAUDE.md 中 API 接口规范的详细参考资料，包含完整的 JSON 示例、响应格式、错误类型映射等。开发时按需查阅。

## 统一响应格式详细示例

**适用范围**：`/api/admin/*`、`/api/tenant/*`、`/api/payment/*`、`/api/open/*`、`/api/status`。

### 字段说明

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | int | `0` = 成功，非 `0` = 错误。标准 HTTP 错误直接用状态码（400/401/403/404/409/500），业务错误用 >= 10000 的自定义码 |
| `message` | string | 用户可读提示。代码中用中文书写，响应出口按请求 `Accept-Language` 翻译（见下方「请求语言」）。成功时固定 `"ok"`，错误时描述具体原因，禁止暴露技术细节 |
| `data` | any | 成功时为业务数据（对象/数组/字符串），错误时为 `null` |
| `request_id` | string | 每个请求的唯一标识，贯穿全链路，用于日志追踪 |

### 响应示例

```json
// 成功（HTTP 200）
{"code": 0, "message": "ok", "data": {"id": 1, "name": "张三"}, "request_id": "req_abc123"}

// 参数错误（HTTP 400）
{"code": 400, "message": "用户名不能为空", "data": null, "request_id": "req_def456"}

// 业务错误（HTTP 422）
{"code": 10001, "message": "余额不足", "data": null, "request_id": "req_ghi789"}
```

### data 字段格式规范

| 接口类型 | data 结构 | 示例 |
|----------|----------|------|
| 分页列表 | `{list, total, page, page_size}` | `{"list": [...], "total": 100, "page": 1, "page_size": 20}` |
| 不分页列表 | `{list}` | `{"list": [...]}` |
| 创建资源 | `{id}` | `{"id": 42}` |
| 资源详情 | 直接返回对象 | `{"id": 1, "name": "张三", ...}` |
| 更新/删除 | `null` | `null` |

**规则**：
- 列表数据的数组字段名统一用 `list`，禁止使用 `data`、`items`、`records` 等其他名称
- 分页列表必须返回 `total`（总条数）和 `page`（当前页码），可选返回 `page_size`
- 创建操作只返回新资源的 `id`，不返回完整对象
- 更新/删除操作返回 `null`，前端通过 HTTP 200 + `code: 0` 判断成功
- 如果 list 内部可以为空，但是不能有 null 出现

### HTTP 状态码映射规则

| 业务场景 | HTTP 状态码 | code 值 | 说明 |
|----------|------------|---------|------|
| 成功 | 200 | `0` | 请求处理成功 |
| 参数校验失败 | 400 | `400` | 请求体格式错误、必填字段缺失、值不合法 |
| 未认证 | 401 | `401` | Token 缺失、过期、无效 |
| 无权限 | 403 | `403` | 已认证但无权访问该资源 |
| 资源不存在 | 404 | `404` | 查询的对象不存在 |
| 请求频率超限 | 429 | `429` | 触发限流 |
| 业务规则错误 | 422 | `>= 10000` | 业务逻辑不满足，使用自定义错误码（见 `consts.go`） |
| 服务器内部错误 | 500 | `500` | 未预期的异常 |

### 业务错误码定义（>= 10000）

业务错误码定义在 `internal/consts/consts.go` 中，每个错误码有对应的中文消息常量。新增业务错误时必须同时在 `consts.go` 中添加 `Code` 和 `Msg` 常量。

| 错误码 | 常量名 | 默认消息 |
|--------|--------|---------|
| 10001 | `CodeInsufficientBalance` | 余额不足 |
| 10002 | `CodeQuotaExceeded` | 额度已用完 |
| 10003 | `CodeChannelUnavailable` | 没有可用的渠道 |
| ... | 更多见 `consts.go` | ... |

## 请求语言（Accept-Language）

`/api/*` 管理类接口（管理后台、租户控制台、支付回调、验证码、文档、设置等）支持按请求 `Accept-Language` 头返回中英文 `message`。第一期仅支持 `zh-CN` 与 `en-US`。

**作用范围**：

| 端点 | 是否翻译 |
|------|---------|
| `/api/admin/*` `/api/tenant/*` `/api/payment/*` `/api/captcha/*` `/api/docs/*` `/api/settings/*` `/api/setup/*` | ✅ 按请求语言翻译 |
| `/api/open/*` 开放平台 | ❌ 固定中文（HMAC 契约，供程序消费） |
| `/v1/*` `/v1beta/*` `/v2/*` `/suno/*` 代理端点 | ❌ 固定中文（错误透传供应商原生格式，见下方「错误处理实现规范」） |

**匹配规则**（`internal/i18n.ParseAcceptLanguage`）：

- 按 RFC q 值排序取首个可匹配项；`zh*`（含 `zh`、`zh-TW` 等）→ `zh-CN`，`en*` → `en-US`
- 其他语言（如 `ja`）跳过，继续匹配后续候选；无候选、`*` 或缺省头 → 兜底 `zh-CN`
- 译文未命中时回落中文原文（词典 key 即中文原文，保证永不出现空 message）

**响应头**：翻译范围内的接口统一追加 `Vary: Accept-Language`，中间层缓存按语言区分副本。

**示例**（同一请求不同语言头）：

```bash
# 中文（缺省兜底亦为中文）
curl -s -H 'Accept-Language: zh-CN' https://gw.example.com/api/captcha/send
{"code":10022,"message":"请完成滑块验证","data":null,"request_id":"..."}

# 英文
curl -s -H 'Accept-Language: en-US' https://gw.example.com/api/captcha/send
{"code":10022,"message":"Complete the slider verification","data":null,"request_id":"..."}
```

**客户端约定**：`message` 仅供人读，语言随请求头变化；**流程判断一律依据 `code`（或稳定标识），不得匹配 `message` 文案内容**。错误 `message` 在代码中用中文书写，由响应出口按请求语言翻译（详见 `docs/国际化多语言开发方案.md`）。

## 大模型代理接口格式（`/v1/*`、`/v1beta/*`、`/v2/*`、`/suno/*`）

### 已注册的代理端点

| 方法 | 路径 | 功能 | 请求格式 | 流式支持 |
|------|------|------|---------|---------|
| POST | `/v1/chat/completions` | Chat Completions | OpenAI | SSE |
| POST | `/v1/completions` | Text Completions | OpenAI | SSE |
| POST | `/v1/embeddings` | 文本向量 | OpenAI | 否 |
| POST | `/v1/images/generations` | 图像生成 | OpenAI | 否 |
| POST | `/v1/images/edits` | 图像编辑 | OpenAI | 否 |
| POST | `/v1/messages` | Claude Messages | Claude | SSE |
| POST | `/v1/responses` | OpenAI Responses | OpenAI | SSE |
| POST | `/v1/audio/speech` | 语音合成 | OpenAI | 否 |
| POST | `/v1/audio/transcriptions` | 语音转文字 | OpenAI | 否 |
| POST | `/v1/audio/translations` | 语音翻译 | OpenAI | 否 |
| POST | `/v1/rerank` | 重排序 | OpenAI | 否 |
| POST | `/v1/moderations` | 内容审核 | OpenAI | 否 |
| GET | `/v1/models` | 模型列表 | — | 否 |
| GET | `/v1/models/{model_id}` | 模型详情 | — | 否 |
| GET | `/v1/realtime` | 实时对话（WebSocket） | OpenAI | WebSocket |
| POST | `/v1/video/generations` | 视频生成（异步任务） | 自定义 | 否 |
| GET | `/v1/video/generations/{task_id}` | 视频生成任务查询 | — | 否 |
| POST | `/v1/videos` | OpenAI Videos 视频生成（multipart/JSON） | OpenAI | 否 |
| GET | `/v1/videos/{video_id}` | OpenAI Videos 任务查询 | — | 否 |
| GET | `/v1/videos/{video_id}/content` | OpenAI Videos 成品下载 | — | 否 |
| DELETE | `/v1/videos/{video_id}` | OpenAI Videos 任务删除（终态软删） | — | 否 |
| GET | `/v1beta/models` | Gemini 模型列表 | Gemini | 否 |
| GET | `/v1beta/models/{model}` | Gemini 模型详情 | Gemini | 否 |
| POST | `/v1beta/models/{model}` | Gemini 内容生成 | Gemini | SSE |
| POST | `/suno/submit/{action}` | Suno 音乐生成提交 | 自定义 | 否 |
| POST | `/suno/fetch` | Suno 批量查询 | 自定义 | 否 |
| GET | `/suno/fetch/{task_id}` | Suno 任务查询 | — | 否 |
| POST | `/v2/video_generation` | MiniMax H3 视频生成（官方协议 v2） | MiniMax | 否 |
| GET | `/v2/query/video_generation/{task_id}` | MiniMax H3 任务查询（v2） | — | 否 |
| DELETE | `/v2/video_generation/{task_id}` | MiniMax H3 任务取消（仅排队中，v2） | — | 否 |
| POST | `/v1/video_generation` | MiniMax Hailuo 视频生成（官方协议 v1，四形态共用） | MiniMax | 否 |
| GET | `/v1/query/video_generation?task_id=` | MiniMax Hailuo 任务查询（v1，query 参数） | — | 否 |

### MiniMax 官方视频协议（`/v2/*`，MiniMax-H3/H3-Max）

对 MiniMax v2 视频协议的原生接入：官方 SDK 把 base_url 指向网关即可直连。协议规格见 `docs/modeldocs/minimax/video/`。

**提交** `POST /v2/video_generation`（Bearer 平台 API Key）：

```json
{
  "model": "MiniMax-H3",
  "content": [{ "type": "text", "text": "海浪拍打礁石，慢镜头。" }],
  "resolution": "768P",
  "duration": 6,
  "ratio": "16:9"
}
```

- `model` / `content`（含非空 text 项）/ `resolution` / `duration` 四项必填；`ratio` 文生视频时必填（不能为 `adaptive`）
- `callback_url` **会被剥离**：网关按自身任务体系轮询计费，上游回调携带的上游 task_id 与网关公开 ID 不互通
- 提交响应为官方形态：`{"task_id": "task_xxx"}`（网关公开任务 ID，非上游 ID）

**查询** `GET /v2/query/video_generation/{task_id}` → `{"task": {官方 VideoTask}}`：
状态机 `queued/running/succeeded/failed`（上游取消的任务回放为 `failed`）。`content.url` 为上游限时直链；
`usage/resolution/duration/ratio` 从最近一次上游查询响应回放，任务提交后首拍轮询前（≤15s）可能缺失。

**取消** `DELETE /v2/video_generation/{task_id}`：仅支持取消**排队中**（queued）的任务，取消结果以远程返回为准——
网关调用上游 DELETE，上游确认 `action=cancelled` 才向客户端返回成功
（`{"task_id": "...", "action": "cancelled", "status": "cancelled"}`）；上游拒绝时（如任务已进入 running）
原样透传上游错误。**不支持删除任务记录**（终态任务不可删，软删也不做，任务数据保留用于计费与审计；错误码 `task_not_cancellable`）。
取消确认后本地状态由轮询循环在下一拍（≤15s）对账收敛为 failed，预扣随之退款。

错误响应为 OpenAI 风格 OaiError（`{"error": {"type": "...", "message": "..."}}`），与官方 v2 一致。

**OpenAI 协议互通**：同一渠道下 `POST /v1/videos`（OpenAI Videos 协议）与 `POST /v1/video/generations`（通用任务体）可直接调用 MiniMax 视频模型（H3 与 Hailuo 系列按模型自动分派 v2/v1 上游协议）。`size` 只借 OpenAI 协议的字段形态、**值原样透传不换算**——请直接传目标供应商的原生分辨率词汇（H3：`768P`/`2K`/`480P`；Hailuo 2.x：`768P`/`1080P`）；非官方档位值会原样送达上游（上游 400 则任务提交失败、预扣全额退款）。时长取 `seconds`/`duration`/`metadata.duration`（缺省 6 秒），首帧图取 `references[].first_frame`（任务体兼容字段 `images[0]`，v1 转为 `first_frame_image`），纯文生视频时 v2 ratio 默认 `16:9`。`references[]`（`[{role, url|file_id}]`，role ∈ first_frame / last_frame / reference_image / reference_video / reference_audio）按原序映射为 v2 `content[]` 带 role 的项（H3 家族：参考合计 ≤12、图 ≤9 / 视频 ≤3 / 音频 ≤3，H3-Lite 参考模式须显式 aspect_ratio）；v1 仅承接首/尾帧（S2V-01 的单张 reference_image 映射为 subject_reference）。字段契约见 `docs/design/OpenAI-Videos协议扩展-参考素材设计方案-v1.md`。

### MiniMax 官方视频协议 v1（`/v1/video_generation`，Hailuo 系列）

Hailuo 2.x 及旧型号（T2V/I2V/S2V-01，传入即转发不拦截）走 v1 扁平字段协议：

- **提交** `POST /v1/video_generation`：文生（`prompt` 必填）/ 图生（`first_frame_image` 必填，支持 URL 或 data URI）/ 首尾帧（`last_frame_image`，仅 Hailuo-02）/ 主体参考（`subject_reference`，S2V-01）四形态共用；`duration`（默认 6，768P 支持 10）/`resolution`（Hailuo 2.x 默认 `768P`，旧型号默认 `720P`）可选；`prompt_optimizer`/`fast_pretreatment`/`aigc_watermark` 透传；`callback_url` 剥离。响应为官方 `{task_id, base_resp}` 形态（task_id 为网关公开 ID）
- **查询** `GET /v1/query/video_generation?task_id=`：官方 `{task_id, status, file_id, video_width, video_height, base_resp}` 形态，状态机 `Preparing/Queueing/Processing/Success/Fail`；**增补字段** `download_url`（网关轮询时经官方 files/retrieve 二跳解析的限时直链，官方查询响应无此字段）与 `error`（失败原因）
- **成品二跳由网关代取**：官方流程「file_id → GET /v1/files/retrieve → download_url」在轮询时链式完成，`download_url` 落任务记录并回放到查询响应；不暴露 files/retrieve 代理端点
- **取消/删除**：v1 上游无此能力，端点不提供（v2 的 DELETE 端点对 v1 任务返回 400）
- v1 无 usage 返回，计费按请求规格（per_second 矩阵 × 时长），与 v2 口径一致

### 视频任务扩展字段 `extra`（`/v1/videos`、`/v1/video/generations`）

两个视频提交端点均接受顶层 `extra` 对象，是厂商参数的**唯一通道**（metadata 字段已并入）。提交前网关做**已知键提升**：`extra` 中网关认识的键（`mode`/`negative_prompt`/`cfg_scale`/`camera_control`/`image_tail`/`seed`/`watermark`/`return_last_frame`/`audio_url`/`prompt_extend`/音频开关 `sound`("on"/"off")/`generate_audio`(bool)——/v1/videos 已移除同名顶层字段（`watermark` 同样拒绝顶层直传、命中 400），厂商音频/水印控制唯一入口即 extra；`/v1/video/generations` 另有顶层 `watermark` 收敛词汇）搬进任务体 metadata 由适配器映射到上游正确位置并联动计费（如可灵 `mode=pro` 3.5x），并从 `extra` 剔除；其余键在适配器构建上游请求体后解包平铺、深合并（对象递归合并、数组/标量整体替换、`null` 删除该键，merge-patch 语义），`extra` 原键名不下发上游。

- **编码**：JSON body 传对象；`/v1/videos` multipart 下传 JSON 字符串（与 `references` 同口径；`/v1/video/generations` 仅接受对象形态）
- **未知键路径为上游请求体词汇**：阿里 `input.*` / `parameters.*`，Gemini `parameters.*`（`instances` 为数组只支持整体替换），其余渠道为顶层字段
- **计费保护**：`model`、`callback_url` 与各渠道计费规格字段（时长/分辨率/档位/张数，如可灵 `duration`、Seedance `duration`/`frames`/`resolution`、阿里 `parameters.duration`/`parameters.resolution`）禁止经未知键改写，命中 400 `extra_field_protected`（预扣前拒绝，无资金副作用）；可灵 `mode` 是已知键走提升通道、计费自动联动，不受此限；控制计费规格请用标准字段（`duration` / `resolution` / `aspect_ratio`）
- **形态校验**：非对象 / 非 JSON 返回 400 `invalid_extra`
- **与顶层收敛词汇的冲突**：`/v1/video/generations` 顶层 `watermark` 与 `extra.watermark` 同传时归一后须一致，否则 400（错误码 `field_conflict`，不静默覆盖）
- **JS 插件渠道**：`extra` 原样留在任务体内由插件解码钩子自读（已知键已在 metadata），网关不合并

```json
{ "model": "wan3.0-video", "prompt": "小猫奔跑", "seconds": "5",
  "extra": { "input": { "negative_prompt": "模糊" }, "parameters": { "shot_type": "multi" } } }
```

### 通用任务端点 `/v1/video/generations` 参数契约（已收敛）

客户端参数收敛为固定词汇集，网关归一成与 `/v1/videos` 同构的通用任务体后走同一管线：

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `model` | string | ✅ | |
| `prompt` | string | ✅ | 必填但可传空串（纯图生视频场景） |
| `duration` | integer | | 时长（秒）；-1 = 智能时长（wan3.0）。统一词汇，归一层转换 |
| `resolution` | string | | 分辨率档位（厂商原生词汇，如 `720P`/`2K`/`1080p`） |
| `aspect_ratio` | string | | 画面比例（`16:9`/`9:16`） |
| `sound` | string | | `"on"`/`"off"`（宽松兼容 bool） |
| `watermark` | bool | | 水印开关（宽松兼容 `"on"`/`"off"`/`"true"`/`"false"`）；归一进 `metadata.watermark`，各适配器映射到上游原生词汇（火山 `watermark`、阿里 `parameters.watermark`、MiniMax `aigc_watermark`、可灵 `watermark_info.enabled`；Sora/Veo 上游无此参数、忽略）。与 `extra.watermark` 同传时归一后须一致，否则 400 |
| `references[]` | array | | 参考素材唯一通道 `[{role, url|file_id, duration?}]`，role ∈ first_frame / last_frame / reference_image / reference_video / reference_audio / **file** / **link**（file=文档文件参考、link=网页链接参考，万相 wan3.0 原生词汇：各 ≤1 且互斥、可与 reference_* 组合、与首尾帧互斥，仅 wan3 类模型支持）；file_id 网关解析为签名 URL（link 不接受 file_id；file 不限内容类型）；`duration`（number，秒）为 reference_video 可选声明——网关不探测视频元数据，客户端声明后随任务体透传给适配器按需消费 |
| `extra` | object | | **厂商参数唯一通道**（metadata 已并入）：已知键直接写键名（可灵 `mode`(std/pro，计费联动)/`negative_prompt`/`cfg_scale`/`camera_control`/`image_tail`、火山 `seed`/`watermark`/`return_last_frame`、阿里 `negative_prompt`/`audio_url`/`prompt_extend`/`watermark`/`seed`），网关映射到上游正确位置；其余键按上游原生路径平铺深合并（见上节） |

**废弃字段直接 400**（错误码 `field_deprecated`，message 给出替代指引），不静默忽略——丢弃参考素材/时长会「按请求计费、按默认档生成」：

- 顶层：`images` `seconds` `mode` `size` `ratio` `generate_audio` `first_frame_image` `last_frame_image` `subject_reference` `media` `content` `prompt_optimizer` `fast_pretreatment` `aigc_watermark` `metadata`（厂商参数并入 extra）

MiniMax/阿里原生直传形态由各自官方端点（`/v2/video_generation` 等）承接；JS 插件解码钩子收到的是归一后的通用任务体（`seconds`/兼容双写 `images[]`/`metadata` 形态不变，见 `docs/plugin-api/v1.md`）。

**查询响应的 usage 对象**（`GET /v1/video/generations/{task_id}`，status=SUCCESS 时按渠道上报附加）：各渠道官方 usage 的归一并集——`input_video_seconds` / `output_video_seconds` / `total_seconds` / `input_image_count` / `input_audio_seconds` / `resolution`（渠道原生词汇，如火山 `720p`、wan3.0/MiniMax `768P`）/ `prompt_tokens` / `completion_tokens` / `total_tokens`。没有的数据不返回该字段（如火山无素材计量、wan3.0 无 token；火山输入 token 恒 0 属官方口径、照常透出）。用量从任务终态快照按需恢复，不参与计费，历史已完成任务同样可回放。

### OpenAI 格式端点响应

**非流式响应**直接透传上游 JSON，典型结构：

```json
// Chat Completions 响应
{
  "id": "chatcmpl-abc123",
  "object": "chat.completion",
  "created": 1677652288,
  "model": "gpt-4o",
  "choices": [
    {
      "index": 0,
      "message": {"role": "assistant", "content": "Hello!"},
      "finish_reason": "stop"
    }
  ],
  "usage": {
    "prompt_tokens": 9,
    "completion_tokens": 12,
    "total_tokens": 21
  }
}
```

```json
// Embeddings 响应
{
  "object": "list",
  "data": [
    {"object": "embedding", "embedding": [0.1, 0.2, ...], "index": 0}
  ],
  "model": "text-embedding-3-small",
  "usage": {"prompt_tokens": 5, "total_tokens": 5}
}
```

**流式响应**使用 SSE（Server-Sent Events），`Content-Type: text/event-stream`：

```
data: {"id":"chatcmpl-abc123","object":"chat.completion.chunk","created":1677652288,"model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","content":""},"finish_reason":null}]}

data: {"id":"chatcmpl-abc123","object":"chat.completion.chunk","created":1677652288,"model":"gpt-4o","choices":[{"index":0,"delta":{"content":"Hello"},"finish_reason":null}]}

data: {"id":"chatcmpl-abc123","object":"chat.completion.chunk","created":1677652288,"model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":9,"completion_tokens":12,"total_tokens":21}}

data: [DONE]
```

**OpenAI 格式错误响应**：

```json
{
  "error": {
    "type": "invalid_request_error",
    "message": "余额不足，请联系管理员充值",
    "param": null,
    "code": null
  }
}
```

**错误类型映射**：

| 平台错误场景 | error.type | HTTP 状态码 |
|-------------|-----------|------------|
| 认证失败（API Key 无效） | `authentication_error` | 401 |
| 权限不足（Key 无权访问模型） | `permission_error` | 403 |
| 余额不足 / 额度耗尽 | `insufficient_quota` | 402 |
| 模型不存在 / 参数错误 | `invalid_request_error` | 400 |
| 请求频率超限 | `rate_limit_error` | 429 |
| 没有可用渠道 | `server_error` | 503 |
| 上游供应商错误 | 原样透传上游错误类型 | 上游状态码 |
| 平台内部错误 | `internal_error` | 500 |

### Claude 格式端点响应（`/messages`）

**非流式响应**：

```json
{
  "id": "msg_abc123",
  "type": "message",
  "role": "assistant",
  "content": [{"type": "text", "text": "Hello!"}],
  "model": "claude-sonnet-4-20250514",
  "stop_reason": "end_turn",
  "usage": {
    "input_tokens": 25,
    "output_tokens": 10
  }
}
```

**流式响应（SSE）**：

```
event: message_start
data: {"type":"message_start","message":{"id":"msg_abc123","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":25,"output_tokens":0}}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello!"}}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":10}}

event: message_stop
data: {"type":"message_stop"}
```

**Claude 格式错误响应**：

```json
{
  "type": "error",
  "error": {
    "type": "authentication_error",
    "message": "余额不足，请联系管理员充值"
  }
}
```

### Gemini 格式端点响应（`/v1beta/models/*`）

使用 Google Gemini API 原生格式透传，错误格式：

```json
{
  "error": {
    "code": 400,
    "message": "请求参数错误",
    "status": "INVALID_ARGUMENT"
  }
}
```

### 错误处理实现规范

- `WriteRelayError(w, err)` — 写入 OpenAI 格式错误，用于 `/v1/chat/completions`、`/v1/embeddings` 等 OpenAI 格式端点
- `WriteClaudeRelayError(w, err)` — 写入 Claude 格式错误，用于 `/v1/messages` 端点
- 平台级错误（余额不足、渠道不可用、频率限制）转换为供应商原生格式的错误类型，消息使用中文
- 上游供应商错误原样透传，不做二次包装
- 限流错误额外设置 `X-RateLimit-Limit`、`X-RateLimit-Remaining`、`X-RateLimit-Reset` 响应头

### chat 上游 → Claude / Responses 客户端的流式收尾语义

Claude Code / Codex 经 chat-only 渠道（GPT 系列）调用时，上游 chat SSE 的结束方式决定客户端眼中回答是「完整 / 被截断 / 失败」。转换层（`relaykit/relayconvert/internal/{oai_chat,oai_responses}`）与桥接层（`relay/relaykit_bridge/stream.go`）按下表收尾，**任何异常都不得包装成正常结束**：

| 上游 chat 流结束方式 | Claude 客户端 | Responses 客户端（Codex） | 宿主记账 |
|---|---|---|---|
| `finish_reason=stop/tool_calls` + `[DONE]` | `message_delta(stop_reason=end_turn/tool_use)` + `message_stop` | `response.completed`（status=completed） | 正常 |
| `finish_reason=length` | `stop_reason=max_tokens` | `response.incomplete`（status=incomplete，`incomplete_details.reason=max_output_tokens`，message 项 status=incomplete） | 正常 |
| `finish_reason=content_filter` | `stop_reason=refusal` | `response.incomplete`（reason=content_filter） | 正常 |
| 有 finish_reason 但省略 `[DONE]` | 按正常收尾 | 按正常收尾 | 正常 |
| 只有 `[DONE]` 没有 finish_reason | 按正常收尾（stop_reason=end_turn） | 按正常收尾（补齐 output_text.done 等收口事件） | 正常 |
| 200 + SSE 内嵌 `{"error":{...}}` | `event: error`（type=api_error，携带上游消息） | `response.failed` | `stream_end_reason=error`，502 上报调度 |
| 既无 finish_reason 也无 `[DONE]` 即 EOF（上游崩溃/代理切断） | `event: error` | `response.failed` | `stream_end_reason=upstream_truncated`（属流中断，按已转发部分结算），502 上报调度（`relayconvert.ErrUpstreamStreamTruncated`） |
| 两帧间隔超过 `streaming_timeout_seconds`（上游假死） | `event: error` | `response.failed`（code=upstream_timeout） | `stream_end_reason=timeout`，按流中断结算，504 上报调度 |

- 空闲超时由 `helper.IdleTimeoutReader` 实现（桥接路径与 Responses 直连透传共用），与 `StreamScannerHandler` 使用同一个 `streaming_timeout_seconds` 配置
- 请求侧：外格式的输出上限（Claude `max_tokens` / Responses `max_output_tokens` / Gemini `maxOutputTokens`）转 chat 时，目标为 GPT-5 / o 系列 / codex 模型写 `max_completion_tokens`，其余写 `max_tokens`（`shared.SetChatMaxTokens`）
- 转换器跳过的无法解析的 data 行经 `convmeta.SoftErrorRecorder` 记入 `StreamStatus` 软错误列表（此前静默 `continue`）

### Responses 上游的流式收尾语义（反方向 + 直连透传）

Responses 上游有两种落地：给 OpenAI chat 客户端（渠道级 `upstream_protocol=responses` 的 ChatViaResponses 桥接，或 `chat` 渠道的 Responses→chat 转换）与给 Responses 客户端的直连透传（codex 渠道 / 原生 Responses 上游）。

| 上游 Responses 流结束方式 | OpenAI chat 客户端 | Responses 客户端（直连透传） | 宿主记账 |
|---|---|---|---|
| `response.completed` | `finish_reason=stop`（纯工具调用为 `tool_calls`） | 原样透传 | 正常 |
| `response.incomplete`（reason=max_output_tokens） | `finish_reason=length` | 原样透传（视为合法终止态，不追加 failed） | 正常，usage 取 incomplete 事件携带值 |
| `response.incomplete`（reason=content_filter） | `finish_reason=content_filter` | 原样透传 | 正常 |
| 只有 `[DONE]` 无终止态事件 | 按正常 stop 收尾 | 按正常收尾 | 正常 |
| 无终止态事件且无 `[DONE]` 即 EOF | data 行 `{"error":{"code":"upstream_truncated",...}}` + `[DONE]`（不再发假 `finish_reason=stop`） | 补发 `response.failed`（code=upstream_truncated） | `stream_end_reason=upstream_truncated`，502 上报调度 |

- 非流式同理：`status=incomplete` → `finish_reason=length` / `content_filter`（`OpenAIResponsesResponse.TruncatedFinishReason`）
- chat 流式协议没有独立错误事件，中途失败约定为 data 行携带 `error` 对象（OpenAI 官方行为，SDK 据此抛错），桥接层 OpenAI 客户端方向转换失败统一按此补发，error.code 区分 `upstream_truncated` / `upstream_timeout` / `content_filter` / `upstream_error`

## 中间件配置差异

| 中间件 | 管理接口 | 代理接口 |
|--------|---------|---------|
| AdminAuth / TenantAuth（JWT） | 使用 | 不使用 |
| ApiKeyAuth（Bearer Token） | 不使用 | 使用 |
| MiddlewareHandlerResponse（统一响应） | 使用 | 不使用 |
| ErrorHandler | 使用（支付回调） | 不使用 |
| MaintenanceMode（维护模式） | 使用（租户） | 使用 |
| ContentFilter（内容过滤） | 不使用 | 使用 |
| OperationLog（操作日志） | 使用（管理后台） | 不使用 |
| OpenPlatformAuth（HMAC-SHA256） | 仅开放平台 | 不使用 |
| RBAC（权限校验） | 使用 | 不使用 |
| Idempotency（幂等性） | 按需使用 | 不使用 |
| RequestID 注入 | 使用 | 使用 |
