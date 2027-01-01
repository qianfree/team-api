package i18n

// coverage_test.go — 词典完整性检查（go/parser 语法分析，不用正则）。
//
// 检查项（规则见 docs/国际化多语言开发方案.md 6.5）：
//   1. 已迁移目录（migratedDirs）中每条固定文案（业务错误构造、i18n.Message/
//      T/Term 字面量、consts.Msg*、v: 标签提示）都必须有英文译文
//   2. 词典全部条目的 fmt 占位符（动词类型与数量）必须一致，支持 %[n]s 显式序号
//   3. 报告仍在用 Sprintf/字符串拼接/err.Error() 构造业务错误的位置（提示，不阻断；
//      属阶段 4 的迁移对象）
//
// 迁移清单按任务登记：T4.x 完成一个目录就加一个，未登记目录只统计不校验。

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// migratedDirs 已完成翻译迁移的后端目录（相对仓库根）。
// 注意：api/open 不登记——开放平台契约固定中文（其路径不经过 Locale 中间件，
// 出口 T 对其恒等）；api/v1、api/payment/v1 为空目录。
var migratedDirs = []string{
	// T4.2：参数校验提示全量入典
	"api/admin/v1",
	"api/tenant/v1",
	"api/captcha/v1",
	"api/docs/v1",
	"api/settings/v1",
	// T4.3：业务错误全量入典（err.Error() 透传与 gerror 内部错误不收集，天然豁免）
	"internal/logic/common",
	"internal/logic/tenant",
	"internal/logic/payment",
	"internal/logic/billing",
	"internal/logic/open",
	// T4.4：admin 与 monitor（alert_notify/capability_drift 为后台告警保持中文，
	// 其中文不出现在错误构造调用中，不参与收集）
	"internal/logic/admin",
	"internal/logic/monitor",
}

// errorCtors 业务错误构造函数（按 Sel.Name 匹配，common.Xxx / 直接调用均可）
var errorCtors = map[string]bool{
	"NewBusinessError":     true,
	"NewBusinessErrorf":    true,
	"NewBadRequestError":   true,
	"NewBadRequestErrorf":  true,
	"NewForbiddenError":    true,
	"NewForbiddenErrorf":   true,
	"NewUnauthorizedError": true,
	"NewNotFoundError":     true, // 首参是资源名（Term 词条）
	"AsBusinessError":      true,
}

// literal 一条待校验的固定文案及其来源
type literal struct {
	text string
	pos  string
}

// collector 收集结果：literals 按（目录内）出现顺序去重；dynamic 为动态构造报告
type collector struct {
	literals map[string][]literal
	dynamic  []string
}

func newCollector() *collector {
	return &collector{literals: make(map[string][]literal)}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate repo root")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// walkDir 解析目录下全部非测试 Go 文件并收集固定文案
func (c *collector) walkDir(root, dir string) error {
	return filepath.WalkDir(filepath.Join(root, dir), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// 跳过生成目录（内容不手写）与 vendored/node_modules 类目录
			name := d.Name()
			if name == "dao" || name == "model" || name == "controller" || name == "service" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		astFile, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			return fmt.Errorf("parse %s: %w", path, perr)
		}
		rel, _ := filepath.Rel(root, path)
		c.walkFile(astFile, fset, rel)
		return nil
	})
}

func (c *collector) add(text, rel string, pos token.Pos, fset *token.FileSet) {
	if !containsHan(text) {
		return // 只关心中文文案
	}
	c.literals[text] = append(c.literals[text], literal{
		text: text,
		pos:  fmt.Sprintf("%s:%d", rel, fset.Position(pos).Line),
	})
}

func (c *collector) walkFile(f *ast.File, fset *token.FileSet, rel string) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			sel, ok := node.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch {
			case errorCtors[sel.Sel.Name]:
				// 错误构造函数：收集静态文案；动态构造记入报告。
				// 参数位次：NewNotFoundError(resource) 在 Args[0]；其余构造均为
				// (code, message/tpl) 文案在 Args[1]（f 变体模板同样在 Args[1]）
				argIdx := 1
				if sel.Sel.Name == "NewNotFoundError" {
					argIdx = 0
				}
				if argIdx < len(node.Args) {
					c.collectArg(node.Args[argIdx], rel, fset)
				}
			case sel.Sel.Name == "T" || sel.Sel.Name == "Term":
				// i18n.T(ctx, "文案") / i18n.Term("字段名")：取最后的字符串实参
				for _, arg := range node.Args {
					c.collectArg(arg, rel, fset)
				}
			}
		case *ast.CompositeLit:
			// i18n.Message{Template: "..."}：收集 Template 字面量
			for _, elt := range node.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if !ok || key.Name != "Template" {
					continue
				}
				c.collectArg(kv.Value, rel, fset)
			}
		case *ast.Field:
			// v:"required#提示" 参数校验标签：提取中文提示
			if node.Tag == nil {
				return true
			}
			for _, msg := range extractVTagMessages(litValue(node.Tag)) {
				c.add(msg, rel, node.Tag.Pos(), fset)
			}
		}
		return true
	})
}

// collectArg 静态字符串字面量入册；Sprintf/拼接/err.Error() 记为动态构造
func (c *collector) collectArg(expr ast.Expr, rel string, fset *token.FileSet) {
	switch v := expr.(type) {
	case *ast.BasicLit:
		if v.Kind == token.STRING {
			c.add(unquote(v.Value), rel, v.Pos(), fset)
		}
	case *ast.CallExpr:
		if sel, ok := v.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Sprintf" {
			c.dynamic = append(c.dynamic, fmt.Sprintf("%s:%d", rel, fset.Position(v.Pos()).Line))
		} else if id, ok := v.Fun.(*ast.Ident); ok && id.Name == "fmt.Sprintf" {
			c.dynamic = append(c.dynamic, fmt.Sprintf("%s:%d", rel, fset.Position(v.Pos()).Line))
		} else if sel, ok := v.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Error" {
			c.dynamic = append(c.dynamic, fmt.Sprintf("%s:%d", rel, fset.Position(v.Pos()).Line))
		}
	case *ast.BinaryExpr:
		c.dynamic = append(c.dynamic, fmt.Sprintf("%s:%d", rel, fset.Position(v.Pos()).Line))
	case *ast.Ident:
		// consts.MsgXxx 引用在 consts 扫描中统一收集，此处不重复
	}
}

// litValue 提取标签/字符串字面量内容（含反引号原始串）
func litValue(expr ast.Expr) string {
	if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		return unquote(lit.Value)
	}
	return ""
}

func unquote(s string) string {
	if len(s) >= 2 {
		if s[0] == '`' && s[len(s)-1] == '`' {
			return s[1 : len(s)-1]
		}
		if v, err := strconv.Unquote(s); err == nil {
			return v
		}
	}
	return s
}

// extractVTagMessages 提取 v:"..." 标签中的中文提示。
// 标签形态 "rule1#msg1|rule2#msg2"，规则本身可能含 | 与 #（如 in:1|2），
// 因此先按 | 拆段、每段取首个 # 后的部分，仅保留含中文的段（提示才是中文）。
func extractVTagMessages(tag string) []string {
	var out []string
	if tag == "" {
		return out
	}
	// 支持多个 tag（json:"..." v:"..."）：仅取 v:"..." 的值
	vIdx := strings.Index(tag, `v:"`)
	if vIdx < 0 {
		return out
	}
	rest := tag[vIdx+3:]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return out
	}
	rules := rest[:end]
	for _, seg := range strings.Split(rules, "|") {
		if hash := strings.Index(seg, "#"); hash >= 0 {
			msg := strings.TrimSpace(seg[hash+1:])
			if containsHan(msg) {
				out = append(out, msg)
			}
		}
	}
	return out
}

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// fmtVerbs 统计 fmt 动词的多重集（按动词字母），%%（字面百分号）忽略，
// 显式序号 %[n]s 按动词字母计数（重排不改变多重集，天然支持语序调整）。
func fmtVerbs(s string) map[string]int {
	out := make(map[string]int)
	i := 0
	for i < len(s) {
		if s[i] != '%' {
			i++
			continue
		}
		j := i + 1
		if j < len(s) && s[j] == '%' {
			i = j + 1
			continue
		}
		// 跳过 [n]、旗标、宽度、精度
		for j < len(s) && (s[j] == '[' || s[j] == ']' || s[j] == '+' || s[j] == '-' ||
			s[j] == '#' || s[j] == ' ' || s[j] == '0' || s[j] == '.' ||
			(s[j] >= '0' && s[j] <= '9')) {
			j++
		}
		if j < len(s) {
			verb := s[j]
			if (verb >= 'a' && verb <= 'z') || (verb >= 'A' && verb <= 'Z') {
				out[string(verb)]++
			}
			i = j + 1
		} else {
			i = j
		}
	}
	return out
}

// TestDictionaryPlaceholderConsistency 词典全部条目占位符一致（全局不变量）
func TestDictionaryPlaceholderConsistency(t *testing.T) {
	keys := make([]string, 0, len(enUS))
	for k := range enUS {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := enUS[k]
		want := fmtVerbs(k)
		got := fmtVerbs(v)
		if fmt.Sprint(want) == fmt.Sprint(got) {
			continue
		}
		t.Errorf("占位符不一致：%q(%v) → %q(%v)", k, want, v, got)
	}
}

// TestMigratedCoverage 已迁移目录的固定文案必须有英文译文
func TestMigratedCoverage(t *testing.T) {
	if len(migratedDirs) == 0 {
		t.Skip("尚无已迁移目录（T1.2/T4.x 完成后登记 migratedDirs）")
	}
	root := repoRoot(t)
	c := newCollector()
	for _, dir := range migratedDirs {
		if err := c.walkDir(root, dir); err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	// consts.Msg* 全量参与（常量与调用点无关，迁移即全量翻译）
	if err := c.walkDir(root, filepath.Join("internal", "consts")); err != nil {
		t.Fatalf("walk consts: %v", err)
	}
	missing := 0
	for text, lits := range c.literals {
		if _, ok := lookupEnUS(text); !ok {
			missing++
			t.Errorf("缺译文 [%s]：首次出现 %s（共 %d 处）", text, lits[0].pos, len(lits))
		}
	}
	if missing > 0 {
		t.Fatalf("共 %d 条固定文案缺英文译文", missing)
	}
}

// TestCollectorDetects 用合成源码验证收集器与校验的判定能力（防检查器本身失效）
func TestCollectorDetects(t *testing.T) {
	src := `package demo

import "fmt"

func f(resource string, err error) {
	_ = common.NewBusinessError(10001, "静态业务文案")
	_ = common.NewBusinessErrorf(10002, "带参数 %d 文案", 3)
	_ = common.NewNotFoundError("资源名甲")
	_ = common.NewBusinessError(10003, fmt.Sprintf("拼接 %s 文案", resource))
	_ = common.NewBusinessError(10004, "前缀"+resource)
	_ = common.AsBusinessError(10005, err)
	_ = i18n.T(ctx, "T 的文案")
	_ = i18n.Term("Term 的字段")
	_ = &i18n.Message{Template: "Message 的模板 %s", Args: nil}
}

type Req struct {
	Name string ` + "`v:\"required#名称不能为空|min-length:2#名称至少2个字符|in:1|2#选项无效\" json:\"name\"`" + `
}
`
	dir := t.TempDir()
	file := filepath.Join(dir, "demo.go")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	astFile, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := newCollector()
	c.walkFile(astFile, fset, "demo.go")

	for _, want := range []string{
		"静态业务文案", "带参数 %d 文案", "资源名甲", "T 的文案", "Term 的字段",
		"Message 的模板 %s", "名称不能为空", "名称至少2个字符",
	} {
		if _, ok := c.literals[want]; !ok {
			t.Errorf("收集器漏收：%q；实收 %v", want, keysOf(c.literals))
		}
	}
	// "选项无效" 不含中文？含——in:1|2 拆段后 "#选项无效" 应命中；不含中文的规则段不出现在结果
	if _, ok := c.literals["选项无效"]; !ok {
		t.Errorf("收集器漏收 v: 标签第三段：%q", "选项无效")
	}
	// 动态构造应报告 3 处（Sprintf / 拼接 / err 经 AsBusinessError 不算 dynamic——
	// AsBusinessError 首参是 code，其文案取自 err，属报告项而非漏翻项）
	if len(c.dynamic) != 2 {
		t.Errorf("动态构造报告数 = %d，want 2（Sprintf 与拼接）；实报 %v", len(c.dynamic), c.dynamic)
	}
}

// TestReportDynamicConstructions 全仓统计动态构造的业务错误（阶段 4 迁移对象，仅报告）
func TestReportDynamicConstructions(t *testing.T) {
	if testing.Short() {
		t.Skip("short 模式跳过全仓扫描")
	}
	root := repoRoot(t)
	c := newCollector()
	for _, dir := range []string{"internal/logic", "internal/middleware", "internal/handler", "internal/utility"} {
		if err := c.walkDir(root, dir); err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	t.Logf("动态构造（Sprintf/拼接/err.Error）业务错误共 %d 处，待阶段 4 迁移为 NewXxxErrorf", len(c.dynamic))
}

func keysOf(m map[string][]literal) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
