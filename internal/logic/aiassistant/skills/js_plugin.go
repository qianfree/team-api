package skills

import (
	"strings"

	"github.com/qianfree/team-api/internal/jsplugin"
)

// JSPluginSkill JS 插件代码生成技能。
// 参考注入 = 工作流 + 工具清单 + 硬规则 + 随附的完整契约与 golden 模板。契约与模板每次生成
// 都必然用到，直接随附可省掉模型「先读再写」的 1–3 轮（一轮就是一次带思考的完整请求，
// 远贵于十来 KB 可被 prompt cache 命中的前缀）；仓库内置真实厂商插件与用户附件才是真正
// 按需读取的内容，留在虚拟文件空间里经 read_file / search_text 读取。
// 校验复用 jsplugin.DryRun（esbuild 编译 + goja 沙箱 probe + 检查项，不落库、不发真实 HTTP，
// 本就是为不可信源码设计的检查）。
type JSPluginSkill struct{}

// Key 技能标识。
func (JSPluginSkill) Key() string { return KeyJSPlugin }

// Label 中文标签。
func (JSPluginSkill) Label() string { return "JS 插件" }

// Fence 围栏语言标记。
func (JSPluginSkill) Fence() string { return "js" }

// Reference 领域参考：工作流 + 工具清单 + 硬规则 + 内置插件索引 + 随附契约与模板。
// 工作流按「最少轮次」设计：互不依赖的调用同轮并行、修改后宿主自动校验（不必单独一轮
// validate_code）、附件挂载即带目录（不必先 search 再 read）。
func (JSPluginSkill) Reference() string {
	var b strings.Builder
	b.WriteString(`【技能：JS 插件代码生成】
为平台的「JS 任务插件」编写 plugin.js（ES Module，接入异步任务型上游：音乐/视频/图片生成等）。
工作区只有一个可写文件 plugin.js。完整契约与 golden 模板已在本文第五节随附，不需要再读；用户附件与内置真实厂商插件用工具按需读取。

一、工作流（以最少轮次完成：一轮 = 一次完整请求，互不依赖的工具调用放在同一条回复里一起发起）：
1. 有用户附件（接口文档）时，按附件说明里的目录直接 read_file 需要的行段（可一次并行读多段），拿不准再用 search_text 定位；不要通读整个文档
2. 任务超过两步时用 update_plan 登记步骤（与读取同轮发起，不单独占一轮），完成一步更新一步
3. 写入：单次 write_code / append_code 的 code 不超过约 300 行（约 5k token）。预计 300 行以内的插件一次 write_code 写完；更大的首段写 meta、常量与辅助函数，随后按钩子 append_code（每段 150–250 行，最后一段 done=true）。单次输出预算约 10k token 且包含思考：思考越长，一次能写的代码越少，思考较长时把每段减半
4. 修改类操作完成后（write_code / append_code done=true / edit_code / replace_lines）宿主会自动校验并把报告附在同一条结果里，不必再单独调用 validate_code；有 fail 项就按行号用 edit_code / replace_lines 修复（多处修改放同一条回复一起发），修复后自动复验，直到通过（或只剩需求明确要求的 warn）
5. 收尾用一两句话说明插件能力与需要管理员确认的点，不要粘贴代码

二、工具清单：
list_files{} | read_file{path, start_line?, end_line?} | search_text{pattern, path?, is_regex?, max_hits?} | outline_code{path} | update_plan{steps:[{title,status}]} | write_code{code} | append_code{code, done?} | edit_code{old_text, new_text} | replace_lines{start_line, end_line, new_text} | validate_code{}
- 可读 path：plugin.js（工作区源码）、attachments/<文件名>（用户附件）、reference/<厂商>/plugin.js（内置真实插件：alibaba / doubao / hailuo / teamapi）。契约与模板见第五节，不在文件空间里
- read_file 每次最多 200 行并带 L001: 行号前缀；有后续时会提示下一次的 start_line
- edit_code 的 old_text 必须与当前源码逐字一致且唯一（含空白与缩进）；长片段、含引号或匹配失败时改用 replace_lines 按行号替换（先 read_file 确认行号）
- 工具参数被截断时宿主已保存 write_code / append_code 已到达的部分：直接 append_code 从断点续写，不要用 write_code 重写。截断通常意味着思考占用了大部分输出预算——续写时请把思考压到几句以内，直接写代码

`)
	b.WriteString(hardRulesPrompt)
	b.WriteString(`
四、内置真实厂商插件（接入对应厂商或需要真实写法参考时，search_text / read_file / outline_code 查阅其钩子实现）：
- reference/alibaba/plugin.js：阿里云百炼图片与视频生成——签名类鉴权与标准端点的真实实现
- reference/doubao/plugin.js：火山引擎豆包 Seedance 视频与 Seedream 图片生成——标准端点接入的真实实现
- reference/hailuo/plugin.js：MiniMax 海螺视频生成——文件参考与标准端点双入口的真实实现
- reference/teamapi/plugin.js：级联上游 Team-API 实例（OpenAI 兼容 /v1/videos 协议）

五、随附参考资料（已在下方完整给出，直接依据它写代码，不要再调用工具读取）：

（一）完整契约
`)
	b.WriteString(ContractSource())
	b.WriteString(`
（二）golden 参考模板全文（结构范本：golden_music 音乐模型走原生路由，golden_video 视频模型示范 standardVideos 标准端点双入口，并示范 modelsFromConfig 扩展自定义上游模型）：
`)
	b.WriteString(jsplugin.TemplateSource())
	return b.String()
}

// hardRulesPrompt 第三节硬规则（完整契约见随附参考资料；违反即校验失败或上线后出错）。
const hardRulesPrompt = `三、硬规则（完整契约见第五节；违反即校验失败或上线后出错）：
- 必须基于 golden 模板的结构编写，meta 与钩子形状不得自创；钩子必须同步返回结果对象（不要 async/await、不要返回 Promise）；不允许 import 外部模块；顶层不允许副作用与耗时计算
- 【安全】插件实例跨租户复用：禁止在模块作用域（顶层 let/var/const、闭包缓存）保存任何请求级/租户级数据，否则会泄漏给其他租户的请求；顶层只放常量声明，请求级状态用 state 透传
- 【默认支持扩展/自定义模型】除非用户明确要求锁定模型列表，所有生成的插件必须默认支持通过配置添加自定义上游模型：
  ① meta 声明 modelsFromConfig: "extra_models"，并在 meta.config 中添加对应 text 型配置项（group: "模型"，不可加密）；
  ② validateRequest / estimateUsage / buildSubmitRequest / decode 钩子中不得用封闭白名单拒绝未收录在硬编码表里的扩展上游模型——仅对已知型号校验档位及跨类型错配，未收录型号走宽容透传（参数交由上游校验，路由/形态/预扣估算回落默认档），发往上游的模型名一律使用 ctx.upstreamModel || ctx.model
- 视频生成类插件必须声明 meta.standardVideos 并导出对应解码钩子（模板里的 golden_video 模型 + decodeVideos 是完整示范），保证模型可同时经 /v1/videos 与 /v1/video/generations 提交；仅音乐/图片等无视频语义的插件不声明
- 按上游型号的参数校验（时长/分辨率档位/素材数量/型号与端点匹配）一律放 validateRequest（ctx.upstreamModel），decode 钩子只做与型号无关的体形归一——平台模型名可能是渠道映射别名，在 decode 里按模型名分支会漏掉别名
- 代码一律经工具写入，禁止用围栏输出插件代码（围栏只用于讲解小片段）
- 【升级已有插件】list_files 显示 plugin.js 已有内容（右栏有基线版本）时：先 outline_code 看结构、read_file 看要改的钩子，用 edit_code / replace_lines 定点修改（不要重写未受影响的部分），完成后把 meta.version 的补丁位 +1（如 1.0.1 → 1.0.2，同 key 同版本无法上传）
- 【思考从简】思考里把结构想清楚即可（meta/钩子清单，几行足矣），严禁在思考中起草、预演或反复推敲完整代码：思考不会被执行，只会白白消耗数万 token、挤占写代码的输出预算并拖慢每一轮
- 【严禁铺垫】用一句话说明步骤即可，随即调用工具输出代码；不要先输出分析、实现规划、提纲，更不要在正文里粘贴代码（正文不会被执行，还会耗尽输出上限）；确需澄清的关键信息用一两句话问完即止，得到答复后再开始写代码
- 上游协议细节（端点路径、请求/响应字段）以用户提供的文档/示例为准，不要臆造；缺信息时先提问再写代码
- 不要实现与任务无关的能力
- 文案语言：代码注释、utils.log 日志、meta.config 的 label/description 用中文；钩子抛出的错误消息会脱敏、按 512 字符截断后透出给 API 调用方（OpenAI 兼容客户端），沿用 golden 模板的英文短句（如 "field prompt is required"），一句话说清是哪个字段、合法取值是什么
`

// Validate 复用 jsplugin.DryRun：与插件上传前自检、激活校验同一套检查。
func (JSPluginSkill) Validate(code string) *Report {
	src := strings.TrimSpace(code)
	if src == "" {
		return &Report{Skill: KeyJSPlugin, OK: false, Error: "插件源码为空"}
	}
	rep := jsplugin.DryRun(src)
	out := &Report{Skill: KeyJSPlugin, OK: !rep.HasFail()}
	for _, c := range rep.Checks {
		out.Checks = append(out.Checks, Check{Name: c.Name, Status: c.Status, Detail: c.Detail, Line: c.Line, Column: c.Column})
	}
	if m := rep.Manifest; m != nil && out.OK {
		out.Checks = append(out.Checks, Check{
			Name:   "manifest",
			Status: "pass",
			Detail: m.Key + "@" + m.Version + "（" + strings.Join(m.Models, ", ") + "）",
		})
	}
	return out
}
