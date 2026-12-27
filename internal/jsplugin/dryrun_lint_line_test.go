package jsplugin

import (
	"errors"
	"strings"
	"testing"
)

// TestBuiltinSourceAccessors 内置插件源码访问器（AI 助手参考文件 reference/<key>/plugin.js 用）：
// key 清单完整、源码可读、非法 key 与路径穿越被拒。
func TestBuiltinSourceAccessors(t *testing.T) {
	keys := BuiltinKeys()
	if strings.Join(keys, ",") != "alibaba,doubao,hailuo,teamapi" {
		t.Fatalf("内置插件 key 清单不符（应字母序 4 个）: %v", keys)
	}
	for _, k := range keys {
		src, err := BuiltinSource(k)
		if err != nil {
			t.Fatalf("读取内置插件 %s 源码失败: %v", k, err)
		}
		if !strings.Contains(src, "export const meta") {
			t.Fatalf("内置插件 %s 源码应包含 export const meta", k)
		}
	}
	for _, bad := range []string{"", "nope", ".", "..", "../alibaba", "alibaba/plugin.js", `alibaba\plugin.js`} {
		if _, err := BuiltinSource(bad); err == nil {
			t.Fatalf("非法 key %q 应返回错误", bad)
		}
	}
}

// TestDryRunLintReportsLineNumbers 静态检查报行号（模型据此 read_file 附近代码定点修）：
// 跨行块注释回填换行、不得把后续行号挤乱；检查项 Line 取首个命中处。
func TestDryRunLintReportsLineNumbers(t *testing.T) {
	src := strings.Join([]string{
		"export const meta = {};",
		"/* 多行注释",
		"   第二行 */",
		"const a = 1;",
		"export function f(ctx) {",
		"\tutils.sleep(1);",
		"\tutils.log(\"x\");",
		"}",
	}, "\n")
	c := dryRunLintHostAPI(src)
	if c.Line != 6 {
		t.Fatalf("首个命中应在第 6 行，实际 %d: %s", c.Line, c.Detail)
	}
	for _, want := range []string{"utils.sleep 不存在", "（第 6 行）", "utils.log 是对象", "（第 7 行）"} {
		if !strings.Contains(c.Detail, want) {
			t.Fatalf("detail 应逐条带行号，缺少 %q: %s", want, c.Detail)
		}
	}
	m := dryRunLintModuleState("const A = 1;\nlet cache = null;\n")
	if m.Line != 2 || !strings.Contains(m.Detail, "cache（第 2 行）") {
		t.Fatalf("模块状态检查应报第 2 行，实际 Line=%d: %s", m.Line, m.Detail)
	}
}

// TestDryRunCompileErrorCarriesLocation 编译失败的检查项带 esbuild 的行/列（结构化字段 + detail）。
func TestDryRunCompileErrorCarriesLocation(t *testing.T) {
	report := DryRun("const a = 1;\nconst b = 2;\nexport const broken = {{{")
	if len(report.Checks) != 1 || report.Checks[0].Name != "compile" {
		t.Fatalf("期望仅 compile 一条，实际 %+v", report.Checks)
	}
	chk := report.Checks[0]
	if chk.Line != 3 || chk.Column < 1 {
		t.Fatalf("编译错误应定位到第 3 行且列 ≥ 1，实际 Line=%d Column=%d: %s", chk.Line, chk.Column, chk.Detail)
	}
	if !strings.Contains(chk.Detail, "（第 3 行）") {
		t.Fatalf("detail 应附行号: %s", chk.Detail)
	}
	// Compile 直接返回类型化错误，调用方可 errors.As 取位置
	_, err := NewGojaEngine().Compile("export const broken = {{{")
	var ce *CompileError
	if !errors.As(err, &ce) || ce.Line != 1 {
		t.Fatalf("Compile 应返回带位置的 *CompileError，实际 %v", err)
	}
}
