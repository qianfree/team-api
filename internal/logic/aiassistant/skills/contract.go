package skills

import _ "embed"

// js_plugin 完整契约（文件结构 / meta 字段 / 钩子签名与入参 / utils.* 宿主 API / usage 与
// artifacts 规则），供 AI 助手经 read_file 工具按需读取。此前全量注入系统提示词（连同 golden
// 模板约 35KB 每轮重发），现只保留硬规则与工作流在提示词里，细则按需读取。
//
//go:embed js_plugin_contract.md
var contractMD string

// ContractSource 返回 JS 插件完整契约全文（虚拟文件 reference/contract.md 的内容）。
func ContractSource() string { return contractMD }
