package aiassistant

import "encoding/json"

// PluginCodeTools 插件生成工作台的模型工具集（Codex 式 agent loop）：模型通过工具按需读取资料、
// 登记计划、分段写入与定点修改代码，宿主（前端状态机）执行并把结果以 role=tool 消息回传续轮。
// 工具即协议——取代此前的四反引号围栏文本协议，结构化参数杜绝"模型输出一堆反引号"的解析歧义。
//
// 四类原语：
//   - 探索/读取  list_files / read_file / search_text / outline_code
//     虚拟文件空间：工作区 plugin.js、用户附件 attachments/*、只读参考资料 reference/*
//     （契约全文、golden 模板、仓库内置真实插件）。按行切片 + 行号前缀，不再整份塞进上下文
//   - 规划      update_plan（步骤清单与状态，界面渲染为进度卡）
//   - 写入/编辑  write_code / append_code / edit_code / replace_lines（只作用于工作区 plugin.js；
//     append 分段写入天然不受单次输出上限约束，replace_lines 解决 old_text 匹配失败）
//   - 验证      validate_code（跑上传同款 dry-run 校验，报告带行号）
var PluginCodeTools = []ToolDef{
	{
		Type: "function",
		Function: ToolDefFunc{
			Name: "list_files",
			Description: "列出当前可读取的全部文件：工作区 plugin.js（含行数、是否待续写）、用户上传的附件 attachments/*、" +
				"内置真实厂商插件 reference/<厂商>/plugin.js。完整契约与 golden 模板已在系统提示词里给出，不在此列。",
			Parameters: json.RawMessage(`{"type":"object","properties":{},"required":[]}`),
		},
	},
	{
		Type: "function",
		Function: ToolDefFunc{
			Name: "read_file",
			Description: "按行切片读取文件，每行带 L001: 行号前缀，单次最多 200 行（有后续会提示下一次的 start_line）。" +
				"path 如 plugin.js、attachments/<附件文件名>、reference/<厂商>/plugin.js；互不依赖的读取放在同一条回复里一起发起。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"path": {"type": "string", "description": "文件路径（见 list_files）"},
					"start_line": {"type": "integer", "description": "起始行（1 起始，默认 1）"},
					"end_line": {"type": "integer", "description": "结束行（含；默认读到 200 行上限）"}
				},
				"required": ["path"]
			}`),
		},
	},
	{
		Type: "function",
		Function: ToolDefFunc{
			Name: "search_text",
			Description: "在指定文件或全部可读文件里检索关键词（不区分大小写）或正则，返回 path:L行号: 片段。" +
				"查阅长文档 / 参考插件时先用它定位，再 read_file 精读。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"pattern": {"type": "string", "description": "关键词或正则表达式"},
					"path": {"type": "string", "description": "限定检索的文件；省略则检索全部文件"},
					"is_regex": {"type": "boolean", "description": "是否按正则解释 pattern（默认 false，纯文本不区分大小写）"},
					"max_hits": {"type": "integer", "description": "最多显示的命中数（默认 20）"}
				},
				"required": ["pattern"]
			}`),
		},
	},
	{
		Type: "function",
		Function: ToolDefFunc{
			Name: "outline_code",
			Description: "查看 JS 文件的结构概览：meta 摘要（key / version / models 等）与全部顶层声明（钩子函数、常量）的行号范围。" +
				"升级已有插件时先调它看结构，再 read_file 精读要改的钩子。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {"path": {"type": "string", "description": "JS 文件路径，如 plugin.js 或 reference/hailuo/plugin.js"}},
				"required": ["path"]
			}`),
		},
	},
	{
		Type: "function",
		Function: ToolDefFunc{
			Name:        "update_plan",
			Description: "登记或更新当前任务的步骤清单与状态（整体替换）。任务超过两步时使用，完成一步就更新一步；用户会在界面上看到进度。与其它工具调用同轮发起即可，不必单独占一轮。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"steps": {
						"type": "array",
						"items": {
							"type": "object",
							"properties": {
								"title": {"type": "string", "description": "步骤标题（一句话）"},
								"status": {"type": "string", "enum": ["pending", "in_progress", "done", "failed"], "description": "步骤状态"}
							},
							"required": ["title", "status"]
						},
						"description": "完整步骤列表（同一时间至多一个 in_progress）"
					}
				},
				"required": ["steps"]
			}`),
		},
	},
	{
		Type: "function",
		Function: ToolDefFunc{
			Name:        "write_code",
			Description: "全量写入 plugin.js 源码（新建文件或整体重写，产生新版本）。code 必须是完整文件内容，不要省略任何部分；单次不超过约 300 行（约 5k token，输出预算含思考），更大的插件改为首段 write_code（meta、常量与辅助函数）+ 后续 append_code 分段写入。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {"code": {"type": "string", "description": "完整的 plugin.js 源码"}},
				"required": ["code"]
			}`),
		},
	},
	{
		Type: "function",
		Function: ToolDefFunc{
			Name:        "append_code",
			Description: "向当前源码末尾追加一段（长文件分次写，每段 150–250 行）。每段是文件的连续切片，末尾不带解释文字；最后一段带 done=true（宿主随即自动校验）。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"code": {"type": "string", "description": "追加的源码片段"},
					"done": {"type": "boolean", "description": "本段之后文件是否已完整（默认 false）"}
				},
				"required": ["code"]
			}`),
		},
	},
	{
		Type: "function",
		Function: ToolDefFunc{
			Name:        "edit_code",
			Description: "精确修改现有源码：old_text 必须与当前源码中的片段逐字一致（含空白与缩进）且唯一出现，将被 new_text 原样替换。修复校验错误时优先用本工具，不要重写整个文件；长片段或匹配失败时改用 replace_lines。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"old_text": {"type": "string", "description": "要替换的原文片段（须在当前源码中唯一匹配）"},
					"new_text": {"type": "string", "description": "替换后的内容"}
				},
				"required": ["old_text", "new_text"]
			}`),
		},
	},
	{
		Type: "function",
		Function: ToolDefFunc{
			Name:        "replace_lines",
			Description: "按行号区间替换 plugin.js 的源码（1 起始、闭区间，行号以 read_file 的 L 前缀为准）。适合大段替换或 old_text 难以逐字匹配的场合；替换后行号会变化，再改之前重新 read_file。",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"start_line": {"type": "integer", "description": "起始行（1 起始，含）"},
					"end_line": {"type": "integer", "description": "结束行（含）"},
					"new_text": {"type": "string", "description": "替换后的内容（空字符串表示删除该区间）"}
				},
				"required": ["start_line", "end_line", "new_text"]
			}`),
		},
	},
	{
		Type: "function",
		Function: ToolDefFunc{
			Name:        "validate_code",
			Description: "对当前完整源码运行与插件上传同款的校验（编译/契约/试运行，不落库），报告带行号。write_code / append_code(done=true) / edit_code / replace_lines 执行后宿主会自动校验并把报告附在结果里，通常不需要单独调用；仅在多次 append 中途或自动校验不可用时使用。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{},"required":[]}`),
		},
	},
}

// ToolDefByName 按函数名取工具定义（测试与调试用；不存在返回 nil）。
func ToolDefByName(name string) *ToolDef {
	for i := range PluginCodeTools {
		if PluginCodeTools[i].Function.Name == name {
			return &PluginCodeTools[i]
		}
	}
	return nil
}
