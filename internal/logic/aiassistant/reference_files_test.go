package aiassistant

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/qianfree/team-api/internal/jsplugin"
)

// TestPluginCodeToolsShape 工具集形态：恰好 10 个工具、名称固定、参数都是合法的 JSON Schema 对象，
// 描述里必须体现分段写入与按需读取（提示词工作流与工具描述共用同一套工具名）。
func TestPluginCodeToolsShape(t *testing.T) {
	want := []string{
		"list_files", "read_file", "search_text", "outline_code", "update_plan",
		"write_code", "append_code", "edit_code", "replace_lines", "validate_code",
	}
	if len(PluginCodeTools) != len(want) {
		t.Fatalf("工具数量应为 %d，实际 %d", len(want), len(PluginCodeTools))
	}
	for i, tool := range PluginCodeTools {
		if tool.Type != "function" || tool.Function.Name != want[i] {
			t.Fatalf("工具 %d 应为 %s，实际 %s/%s", i, want[i], tool.Type, tool.Function.Name)
		}
		var schema struct {
			Type       string         `json:"type"`
			Properties map[string]any `json:"properties"`
			Required   []string       `json:"required"`
		}
		if err := json.Unmarshal(tool.Function.Parameters, &schema); err != nil || schema.Type != "object" {
			t.Fatalf("工具 %s 的 parameters 应为合法 JSON Schema 对象: %v", tool.Function.Name, err)
		}
		for _, r := range schema.Required {
			if _, ok := schema.Properties[r]; !ok {
				t.Fatalf("工具 %s 的 required 字段 %q 不在 properties 里", tool.Function.Name, r)
			}
		}
		if tool.Function.Description == "" {
			t.Fatalf("工具 %s 缺少描述", tool.Function.Name)
		}
	}
	// 按 path 读取的三个工具都要求 path；update_plan 的 steps 是数组
	for _, name := range []string{"read_file", "outline_code"} {
		if ToolDefByName(name) == nil {
			t.Fatalf("缺少工具 %s", name)
		}
	}
	if ToolDefByName("read_code") != nil {
		t.Fatal("read_code 已被 read_file / outline_code 取代，不应保留")
	}
	if ToolDefByName("nope") != nil {
		t.Fatal("不存在的工具应返回 nil")
	}
	if !strings.Contains(ToolDefByName("append_code").Function.Description, "分次写") ||
		!strings.Contains(ToolDefByName("write_code").Function.Description, "分段") {
		t.Fatal("写入类工具的描述应引导分段写入")
	}
}

// TestReferenceFiles 参考文件清单：只有 4 个内置真实插件（契约与 golden 模板随附在系统提示词里，
// 不再下发），内容与 embed 源一致、顺序固定。
func TestReferenceFiles(t *testing.T) {
	files := ReferenceFiles()
	if len(files) != len(jsplugin.BuiltinKeys()) {
		t.Fatalf("参考文件数量应为 %d 个内置插件，实际 %d", len(jsplugin.BuiltinKeys()), len(files))
	}
	byPath := map[string]ReferenceFile{}
	for _, f := range files {
		byPath[f.Path] = f
		if f.Content == "" || f.Lines <= 0 || f.Bytes != len(f.Content) || f.Purpose == "" {
			t.Fatalf("参考文件 %s 元信息不完整: %+v", f.Path, f)
		}
	}
	if len(files) > 0 && files[0].Path != "reference/"+jsplugin.BuiltinKeys()[0]+"/plugin.js" {
		t.Fatalf("参考文件应按内置插件 key 字母序，首项为 %s", files[0].Path)
	}
	for _, gone := range []string{"reference/contract.md", "reference/template/plugin.js"} {
		if _, ok := byPath[gone]; ok {
			t.Fatalf("%s 已随附在系统提示词里，不应再作为参考文件下发（重复 35KB）", gone)
		}
	}
	for _, key := range jsplugin.BuiltinKeys() {
		src, err := jsplugin.BuiltinSource(key)
		if err != nil || byPath["reference/"+key+"/plugin.js"].Content != src {
			t.Fatalf("内置插件 %s 参考文件内容不符: %v", key, err)
		}
	}
}
