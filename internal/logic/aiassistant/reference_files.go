package aiassistant

import (
	"strings"

	"github.com/qianfree/team-api/internal/jsplugin"
)

// ReferenceFile 插件生成工作台的只读参考文件（虚拟文件空间 reference/* 下的条目）：
// 仓库内置的真实厂商插件，模型经 read_file / search_text / outline_code 按需查阅。
// 完整契约与 golden 模板每次生成必用，直接随附在系统提示词里（见 skills.JSPluginSkill.Reference），
// 不在此列——让模型花一轮去取必然要用的内容是纯浪费。
type ReferenceFile struct {
	Path    string `json:"path"`    // 虚拟路径，如 reference/hailuo/plugin.js
	Purpose string `json:"purpose"` // 一句话用途
	Lines   int    `json:"lines"`
	Bytes   int    `json:"bytes"`
	Content string `json:"content"`
}

// builtinPurposes 内置真实厂商插件的一句话用途（key → 说明）。
var builtinPurposes = map[string]string{
	"alibaba": "阿里云百炼图片与视频生成（万相、千问图像、Z-Image）：签名类鉴权与标准端点的真实实现",
	"doubao":  "火山引擎豆包 Seedance 视频与 Seedream 图片生成：标准端点接入的真实实现",
	"hailuo":  "MiniMax 海螺视频生成（文生视频、图生视频、H3 多模态参考）：文件参考与标准端点双入口的真实实现",
	"teamapi": "级联上游 Team-API 实例（OpenAI 兼容 /v1/videos 协议）：与网关自家任务接口对接的参考实现",
}

// ReferenceFiles 返回全部只读参考文件（内置真实厂商插件，按 key 字母序）。
// 内容随二进制分发、进程内不变，可由前端会话级缓存。
func ReferenceFiles() []ReferenceFile {
	keys := jsplugin.BuiltinKeys()
	out := make([]ReferenceFile, 0, len(keys))
	for _, key := range keys {
		source, err := jsplugin.BuiltinSource(key)
		if err != nil {
			continue // 内置插件随二进制分发，读取失败属发布缺陷（单测覆盖），此处不中断整份清单
		}
		purpose := builtinPurposes[key]
		if purpose == "" {
			purpose = "仓库内置真实厂商插件 " + key
		}
		out = append(out, ReferenceFile{
			Path:    "reference/" + key + "/plugin.js",
			Purpose: purpose,
			Lines:   countLines(source),
			Bytes:   len(source),
			Content: source,
		})
	}
	return out
}

// countLines 文本行数（空文本为 0，与前端 pluginWorkspace 的口径一致）。
func countLines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}
