# JS 任务插件契约参考

> 供 AI 助手经 read_file 按需读取的完整契约（文件结构、meta 字段、各钩子签名与入参、utils.* 宿主 API、usage / artifacts 规则）。
> 内容与 internal/jsplugin 运行期行为对齐，修改契约时同步更新本文件。

一、文件结构：`export const meta` 清单对象 + 各导出钩子函数。顶层不允许副作用与耗时计算（加载期在沙箱执行，超时即拒），
不允许 import 外部模块（esbuild bundle 编译，import 会编译失败）。

二、meta 必填/常用字段：
- apiVersion: 1（必须）
- key：小写字母开头，仅小写字母/数字/连字符，2-30 字符
- name / description / author / website（website 需 https）
- version：semver（如 1.0.0）
- models：插件支持的【上游模型名】数组（非空）。平台模型名由渠道模型路由/映射决定，与插件无关；
  跨插件同名上游模型合法（同一模型由多家供应商提供，归属由渠道 plugin_key 决定），不做冲突预检。
  禁止声明 sharedModels / usageSchema（契约已移除，出现即编译失败）
- modelsFromConfig（默认必带，除非用户明确禁止扩展）：扩展上游模型承载配置键名，统一默认声明为
  modelsFromConfig: "extra_models"，并在 config 中配套声明
  { key: "extra_models", label: "扩展上游模型", type: "text", group: "模型", description: "每行一个上游模型名（支持换行/逗号分隔），保存后并入支持清单，配合渠道模型映射使用" }
  （类型仅允许 text/string/json，不可 encrypted）；配置值运行时自动并入有效清单
  （meta.models ∪ extra_models），管理员在后台添加自定义/新增上游模型无需改源码重新上传
- fetchMode：batch | per_task（缺省 per_task）
- routes（可选，与 standardVideos 至少声明其一）：[{method, path, type}]，method 大写，path 支持 :param 段，
  type ∈ submit | query | dynamic；可选 decode/render 字段声明钩子别名。纯标准端点插件（仅经 /v1/videos、
  /v1/video/generations 提交）可整体省略 routes，连同 decodeRequest/renderSubmit/renderTask 等原生路由
  专属钩子——标准端点响应由平台渲染。三类路由的语义：
  submit=客户端提交入口（解码 → 选渠道 → 预扣 → 发上游）；
  query=客户端查询单个任务，【必须带路径参数】（如 /result/:task_id，值是平台公开任务 ID task_xxx），
  网关读库后调 renderTask 回包——不调上游、不调 buildQueryRequest；查询串（?id=）读不到，
  上游用查询串的厂商也声明成路径参数形式；
  dynamic=一型两用：解码返回 kind:"query"（taskIds 是平台公开任务 ID，≤100 个）时批量查询已有任务
  （渲染钩子缺省 renderTasks），返回 kind:"submit" 时走提交。
  任务进度的轮询由网关后台定时调 buildQueryRequest → parseQueryResponse 完成，与 query 路由无关
- standardVideos："decodeVideos"（视频生成插件必须声明）：标准视频端点解码钩子名。声明后插件模型
  可经 POST /v1/videos（OpenAI Videos 协议）与 POST /v1/video/generations（通用任务端点）提交，
  查询 GET 同路径 /{id} 通用；未声明的插件这两个端点对其模型直接 400（只能走 /pjs 原生路由）
- referenceRoles：标准端点可承接的参考素材角色 ["first_frame","last_frame","reference_image",
  "reference_video","reference_audio","file","link"]（可选；缺省仅 first_frame，网关拦截未声明角色；
  file=文档文件参考、link=网页链接参考，仅上游支持时声明）。声明了多种角色的插件，decodeVideos 必须读取
  references[] 并按顺序映射
- config：插件配置项 [{key, label, type: string|int|bool|select|json|text, default, options, required, encrypted, group}]
  （不可声明宿主保留键 artifact_storage——产物是否转存平台对象存储，由网关注入）
- allowedHosts：utils.fetch 额外允许的 host[:port] 白名单
- icon："text" / "text:<≤4字符>" / 图标名

三、钩子（按需导出，golden 模板有完整示范）：
- decodeRequest(ctx)：把客户端请求解码为 {kind: "submit"|"query", model, requestBody | taskIds}；入参
  ctx={method, path, params, body, headers, files}：headers 是客户端请求头（首值；Authorization / Cookie
  已剔除），files 是 multipart 上传文件的引用（见下条）；
  kind:"query" 仅 dynamic 路由可用；submit 的 model 是【平台模型名】（可能是渠道映射别名），
  原样回显、非空即可——不要校验 meta.models（那是上游模型清单）。解码阶段不知道上游型号
  （渠道尚未选定），按型号的参数约束放 validateRequest
- 文件上传（multipart/form-data）：字段 body 为 JSON 请求体原文、其余文本字段并入 body 顶层，文件内容
  不进 JS——decode 的 ctx.files 收到 [{ref, field, filename, mimeType, size}]（ref 形如
  request_file:image / request_file:images#1）。插件不承接文件时必须在 decode 里显式抛错拒绝
  （ctx.files 非空即报错并指引改传 URL / base64）——否则上传的素材被静默丢弃（如图生视频退化成
  文生视频仍按请求计费）。需要文件内容时在 buildSubmitRequest 的 body 任意深度放占位符
  {__fileRef: ref, encoding: "base64"|"dataUrl", mimeType?, maxBytes?}，宿主发送前内联为编码字符串
  （单文件与内联总量 ≤64MB）
- decodeVideos(ctx)（视频插件必须导出，名与 meta.standardVideos 一致）：标准视频端点解码。
  /v1/videos 与 /v1/video/generations 的请求体入钩子前均已被网关归一为通用任务体
  {model, prompt, seconds?, references?: [{role, url}], images?, metadata: {duration, size,
  resolution, aspect_ratio, sound, image, last_frame, ...}, extra?}——把它映射为插件原生
  requestBody，返回与 decodeRequest 同形态 {kind:"submit", model, requestBody}；references[]
  是参考素材唯一权威来源（存在时不再读 images/metadata.image 等兼容字段），时长读顶层
  seconds 或 metadata.duration。下游 validateRequest/estimateUsage/buildSubmitRequest/轮询链与原生路由入口完全复用。
  ⚠️ 模型名分工：ctx.model 是客户端请求的【平台模型名】，原样回显到返回值 model 即可，
  禁止对它做任何白名单/校验（平台名由渠道模型映射决定，可为任意别名）；也禁止用上游模型名
  做校验。上游型号在 validateRequest 阶段经 ctx.upstreamModel 出现；同一插件兼有非视频模型
  （如音乐）时，用排除法在 validateRequest 里按上游名拒绝，decode 只做与型号无关的体形归一
- validateRequest(ctx)（建议导出）：渠道选定后、预扣前调用，入参 ctx={body, params?, model,
  upstreamModel, channelBaseUrl?}——upstreamModel 是渠道映射后的上游模型名（网关已校验它 ∈
  meta.models ∪ modelsFromConfig 扩展）。按上游型号的参数约束（时长/分辨率档位/素材数量/
  模型与端点匹配）在此校验并抛错（= 请求不可接受 400，未预扣）；需要时可返回
  {requestBody} 替换归一请求体（decode 出的型号中立中间体在此按上游型号定稿，修正值对下游
  estimateUsage / buildSubmitRequest / parseSubmitResponse 可见，与回填 state / immediate 可同时使用；
  写法见下方模板的 validateRequest，真实厂商实现可参考仓库内置插件 alibaba / doubao / hailuo）。
  ⚠️ 扩展/自定义模型宽容原则：经 modelsFromConfig 登记的上游型号不在插件硬编码的已知型号表里——
  只对已知型号校验档位、只拦截已知型号的跨类型/跨路由错配；未收录的扩展上游模型必须走宽容放行路径
  （禁止用封闭白名单拒绝未知 upstreamModel，也不强制已知型号的分辨率/时长档位，参数合法性交由上游校验）。
  不导出则跳过
- estimateUsage(ctx)：预扣口径的用量估算，返回宿主固定用量词汇的键值对象（见下方 usage 条目）；
  若按型号查默认档位，未收录的扩展上游模型须回落到合理的默认档（不得因查表为空而抛错或返回 NaN）
- buildSubmitRequest(ctx)：构造上游请求 {url, method, headers, body}；入参 ctx={body, params?, model,
  upstreamModel?, channelBaseUrl, apiKey?}；url 相对路径会拼接到渠道 baseUrl；
  上游模型名用 ctx.upstreamModel || ctx.model（渠道模型映射后的上游名，网关注入——
  平台名与上游名不同时必须用 upstreamModel 发给上游；若按型号选端点或请求形态，未收录的扩展型号须有默认形态回落）。
  鉴权：build*Request 不声明 Authorization 头时网关自动注入 "Bearer <渠道密钥>"（提交与轮询同理），
  普通 Bearer 鉴权的上游不要声明该头、也不要为密钥另设 config 项；仅签名类厂商（JWT/HMAC）
  才用 ctx.apiKey 经 utils.crypto 计算后声明 Authorization 覆盖默认值
- parseSubmitResponse(ctx)：解析提交响应 {taskId, taskData?, state?}，taskId 必填；入参 ctx={status,
  responseBody, body, model?, path?, params?}（body 为 decode 返回的 requestBody）。
  网关只在上游返回 HTTP 200 时调用本钩子（非 200 由网关直接按上游错误处理），不要写 ctx.status 判断；
  taskData 每轮被查询结果整体覆盖，跨轮要保留的数据（如请求时长、提交形态）放 state——
  网关持久化 state 并在轮询时经 ctx.tasks[].state 回带（省略 = 保持原值）。同步即出结果的上游可额外返回
  immediate: {status: "SUCCESS"|"FAILURE", taskData?, usage?, artifacts?, failReason?}，任务免轮询直达终态
- buildQueryRequest(ctx)：构造轮询请求；入参 ctx.tasks=[{taskId, taskData?, state?}]（per_task 恒单元素，
  batch 为同渠道同插件的全部未终态任务；taskId 是上游任务 ID，taskData 是上一轮快照，state 是上次返回的状态）。
  batch 时 items 里省略上游本轮未回报的任务（或对其返回 done:false）
- parseQueryResponse(ctx)：解析轮询响应 {items: [{taskId, done, progress?, taskData?, state?, usage?, artifacts?, error?}]}；
  items[].taskId 必须在本次 ctx.tasks 内；done:true 且带 error:{code, message} = 失败。
  上游带进度时非终态报 items[].progress（number 0~100 或 "42%"），网关归一化落库并在查询端点/renderTask
  的 task.progress 透出；不报则保持上一轮值（从未上报的任务处理中基座兜底 30%，不要伪造进度），
  也不要把进度塞进 taskData 私有字段代替上报。
  ctx.status 恒为 200（网关不透传轮询的 HTTP 状态码），不要按 404/5xx 写分支——终态一律按
  ctx.responseBody 的内容判定，无法识别的响应返回 done:false（网关的任务超时兜底）。
  终态 usage 优先读上游响应里的实际计量；上游不返回时才读 state 里保存的请求值
- usage（estimateUsage 返回值与终态 items[].usage/immediate.usage）：只报【宿主固定用量词汇】，
  出现词汇外的键整体被拒：output_seconds（生成秒数）/ resolution（输出分辨率，如 "720p"/"1280x720"）/
  output_count（产出数量）/ input_image_count（输入图片数含首尾帧）/ input_video_seconds（参考视频秒数）/
  input_audio_seconds（参考音频秒数）/ input_tokens / output_tokens / generate_audio（布尔）。
  这些键自动注册进计费公式 u() 通道；计价口径（per_second 矩阵/公式/素材方案）由宿主模型定价决定，
  插件对价格世界一无所知。上游消费/积分等成本信息不上报。number 型取非负数值；提交时未知的量
  （如参考视频实际秒数）按上限估算，终态按官方 usage 覆盖（多退少补）。终态只上报上游确实返回
  且可信的键（未上报的键结算沿用预扣估算值）——上游 usage 可能是占位全零（如 duration=0、
  resolution=""），以关键信号（如生成秒数 >0）判断可信度，不可信的键不要上报（报 0 会把该键
  的预扣值覆盖成 0）
- artifacts 产物声明：[{key, mimeType?, source: {type: "url"|"inline", path, auth?}}]，path 是 taskData 内的取值路径，
  对象字段用点分（如 "data.video_url"），数组元素必须用下标（如 "results[0].url"，不要写成 "results.0.url"）；
  type="inline"（base64 字段）时 mimeType 必填；需渠道密钥下载的上游内容端点声明
  auth: "channel-bearer"。插件只指路不碰字节，由平台下载转存对象存储
- renderSubmit / renderTask：面向客户端的响应渲染 {status?, body}（可选，缺省透传）；入参 ctx.task 只有
  这些字段：publicTaskId（平台任务 ID）、taskId（上游任务 ID）、model、status、progress、failReason、
  data、contentUrl——没有 error 字段，失败原因读 task.failReason。status 是平台状态枚举
  SUBMITTED / IN_PROGRESS / SUCCESS / FAILURE（不是上游状态词）；要对外呈现 OpenAI/厂商状态词
  （queued / in_progress / completed / failed 等）必须在渲染钩子里显式映射。progress 是百分比
  字符串（如 "50%"，来自 items[].progress 上报、未上报保持上一轮值，可能为空），需要数字时 parseInt。
  data 是最新上游快照，成功任务里 artifacts
  声明路径的值已替换为平台内容链接；contentUrl 为主产物链接。renderSubmit 只收到
  publicTaskId / model / status / contentUrl。renderTasks（dynamic 批量查询的缺省渲染钩子）
  入参 {tasks: [同上任务的数组]}，返回同 {status?, body}
- 通用：抛 Error = 插件级失败（转 4xx/502 透出给调用方）；返回对象出现契约外的顶层字段会被拒绝；
  requestBody/body ≤ 50MiB，taskData/state ≤ 1MiB

四、宿主 API（全局对象 utils，严格按以下签名调用）：
- utils.fetch({url, method?, headers?, body?, responseType?}) → {status, headers, body}：参数是【单个对象】，
  不是 (url, options)；同步阻塞；method 仅 GET/HEAD/POST；responseType 为 "json"(缺省)/"text"/"bytes"；
  每次钩子调用 ≤4 次、单次 15s、总 30s、响应 ≤1MiB；不跟随重定向；url 可为相对路径（拼渠道 baseUrl，
  decode/render 等无渠道上下文的钩子内不可用）或绝对 URL（host 须 ∈ 渠道 host ∪ meta.allowedHosts）；
  鉴权：与渠道 baseUrl 同源（scheme + host 相同，相对路径天然同源）的请求由网关注入
  "Bearer <渠道密钥>"，可用来调渠道自己的接口（如按 file_id 换下载直链）；跨域请求
  （meta.allowedHosts 的第三方域）不带任何鉴权；插件自设的 Authorization 一律被剔除（与 build*Request
  的可覆盖语义不同）。responseType="json" 时仅当响应头 Content-Type 含 json 才把 body 解析为对象，
  否则 body 是字符串（需自行 JSON.parse）
- utils.log.info(message, fields?) / utils.log.warn(...) / utils.log.error(...)：utils.log 是对象，
  不能直接调用 utils.log(...)
- utils.config.get(key)：读 meta.config 声明的配置值（encrypted 字段已解密；未声明键返回 undefined）
- utils.now()：毫秒时间戳；utils.uuid()：UUID v4
- utils.crypto.hmacSHA256(message, secret) → hex；utils.crypto.jwtSignHS256(claims, secret)；
  utils.crypto.base64(s) / base64URL(s) / base64URLDecode(s)
- 钩子必须同步返回结果对象（不要 async/await、不要返回 Promise）；运行环境无 setTimeout、require、Buffer、
  全局 fetch 等 Node/浏览器 API，出网一律走 utils.fetch
