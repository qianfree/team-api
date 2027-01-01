package i18n

import (
	"context"
	"testing"
)

// withTestEntry 白盒注入测试词条（真实词典由 coverage_test.go 校验完整性）。
func withTestEntry(t *testing.T, zh, en string) {
	t.Helper()
	orig, existed := enUS[zh]
	enUS[zh] = en
	t.Cleanup(func() {
		if existed {
			enUS[zh] = orig
		} else {
			delete(enUS, zh)
		}
	})
}

func TestParseAcceptLanguage(t *testing.T) {
	cases := []struct {
		name   string
		header string
		want   Lang
	}{
		{"空头", "", ZhCN},
		{"仅空白", "   ", ZhCN},
		{"星号", "*", ZhCN},
		{"星号带 q", "*;q=0.8", ZhCN},
		{"zh", "zh", ZhCN},
		{"zh-CN", "zh-CN", ZhCN},
		{"zh-TW 归并", "zh-TW", ZhCN},
		{"zh-HK 带 q", "zh-HK;q=0.9", ZhCN},
		{"ZH 大写", "ZH-CN", ZhCN},
		{"en", "en", EnUS},
		{"en-US", "en-US", EnUS},
		{"en-GB", "en-GB", EnUS},
		{"首选 en", "en-US,zh-CN;q=0.9", EnUS},
		{"首选 zh", "zh-CN,en-US;q=0.5", ZhCN},
		{"q 值排序逆转出现顺序", "zh-CN;q=0.3,en;q=0.8", EnUS},
		{"同 q 保持出现顺序", "zh-CN;q=0.5,en;q=0.5", ZhCN},
		{"不支持的语言跳过", "ja,fr;q=0.9,en-US;q=0.8", EnUS},
		{"不支持的语言全跳过", "ja,fr,de", ZhCN},
		{"不支持语言 + 星号", "ja,*,en;q=0.1", EnUS},
		{"带空格", " en-US ; q=0.9 ", EnUS},
		{"缺省 q 为 1", "ja,zh", ZhCN},
		{"非法 q 按缺省处理", "zh;q=abc,en", ZhCN},
		{"空条目忽略", ",,en-US,,", EnUS},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ParseAcceptLanguage(c.header); got != c.want {
				t.Fatalf("ParseAcceptLanguage(%q) = %q, want %q", c.header, got, c.want)
			}
		})
	}
}

func TestFromCtx(t *testing.T) {
	if got := FromCtx(context.Background()); got != ZhCN {
		t.Fatalf("未设置时应返回中文，got %q", got)
	}
	if got := FromCtx(nil); got != ZhCN {
		t.Fatalf("nil ctx 应返回中文，got %q", got)
	}
	ctx := WithLang(context.Background(), EnUS)
	if got := FromCtx(ctx); got != EnUS {
		t.Fatalf("WithLang 后应返回 en-US，got %q", got)
	}
	// WithoutCancel 派生协程可读取（结算/发信等异步路径依赖此性质）
	derived := context.WithoutCancel(ctx)
	if got := FromCtx(derived); got != EnUS {
		t.Fatalf("WithoutCancel 派生 ctx 应保留语言，got %q", got)
	}
}

func TestT(t *testing.T) {
	withTestEntry(t, "系统维护中", "System under maintenance")
	zh := context.Background()
	en := WithLang(context.Background(), EnUS)

	if got := T(zh, "系统维护中"); got != "系统维护中" {
		t.Fatalf("中文 ctx 应原样返回，got %q", got)
	}
	if got := T(en, "系统维护中"); got != "System under maintenance" {
		t.Fatalf("英文 ctx 应翻译，got %q", got)
	}
	if got := T(en, "词典里没有的句子"); got != "词典里没有的句子" {
		t.Fatalf("未命中应回落原文，got %q", got)
	}
	// 空译文视为未翻译
	withTestEntry(t, "空译文词条", "")
	if got := T(en, "空译文词条"); got != "空译文词条" {
		t.Fatalf("空译文应回落原文，got %q", got)
	}
}

func TestMessage(t *testing.T) {
	withTestEntry(t, "模型 %s 不存在", "Model %s not found")
	withTestEntry(t, "%s不能为空", "%s is required")
	withTestEntry(t, "渠道", "channel")

	zh := context.Background()
	en := WithLang(context.Background(), EnUS)

	// 中文：Term 原样输出
	m := &Message{Template: "模型 %s 不存在", Args: []any{"gpt-4o"}}
	if got := m.Text(); got != "模型 gpt-4o 不存在" {
		t.Fatalf("中文渲染不符，got %q", got)
	}
	if got := m.Localize(zh); got != "模型 gpt-4o 不存在" {
		t.Fatalf("中文 ctx 渲染不符，got %q", got)
	}
	if got := m.Localize(en); got != "Model gpt-4o not found" {
		t.Fatalf("英文渲染不符，got %q", got)
	}

	// Term 参数翻译；普通 string 参数（用户输入）原样
	m2 := &Message{Template: "%s不能为空", Args: []any{Term("渠道")}}
	if got := m2.Text(); got != "渠道不能为空" {
		t.Fatalf("中文 Term 应原样，got %q", got)
	}
	if got := m2.Localize(en); got != "channel is required" {
		t.Fatalf("英文 Term 应翻译，got %q", got)
	}
	// Term 未命中词典时保持原文
	m3 := &Message{Template: "%s不能为空", Args: []any{Term("未登记的名词")}}
	if got := m3.Localize(en); got != "未登记的名词 is required" {
		t.Fatalf("Term 未命中应原样，got %q", got)
	}

	// 模板词典未命中回落中文
	m4 := &Message{Template: "没登记的模板 %s", Args: []any{"x"}}
	if got := m4.Localize(en); got != "没登记的模板 x" {
		t.Fatalf("模板未命中应回落中文，got %q", got)
	}

	// 序号占位符支持英文语序调整（Go fmt 风格 %[n]s）
	withTestEntry(t, "将 %s 从 %s 移除", "remove %[1]s from the %[2]s scope")
	m5 := &Message{Template: "将 %s 从 %s 移除", Args: []any{"key-a", "proj"}}
	if got := m5.Text(); got != "将 key-a 从 proj 移除" {
		t.Fatalf("中文渲染不符，got %q", got)
	}
	if got := m5.Localize(en); got != "remove key-a from the proj scope" {
		t.Fatalf("序号占位符渲染不符，got %q", got)
	}
}

func TestDictionaryLoads(t *testing.T) {
	// 嵌入词典可被解析（损坏会在包初始化 panic，走不到这里）
	if enUS == nil {
		t.Fatal("嵌入词典未初始化")
	}
}
