package i18n

import (
	"context"
	"fmt"
)

// Message 带参数的文案。Template 是中文 fmt 模板（如 "模型 %s 不存在"），同时也是词典 key；
// 英文语序不同时可使用序号占位符（如 "%[1]s not found"），词典只需保证占位符一致。
type Message struct {
	Template string
	Args     []any
}

// Text 渲染中文原文（日志、审计与中文响应使用）。
func (m *Message) Text() string {
	return render(m.Template, m.Args, ZhCN)
}

// Localize 按 ctx 语言渲染。词典未命中时回落中文原文。
func (m *Message) Localize(ctx context.Context) string {
	return m.localize(FromCtx(ctx))
}

func (m *Message) localize(lang Lang) string {
	if lang != EnUS {
		return m.Text()
	}
	tpl, ok := lookupEnUS(m.Template)
	if !ok {
		return m.Text()
	}
	return render(tpl, m.Args, lang)
}

// Render 按 ctx 语言渲染「模板 + 已格式化字符串参数」，是 Message.Localize 的
// 字符串参数版：服务于「缓存只存模板与参数、出口按请求语言渲染」的场景
// （如工作台收集结果的共享缓存 —— 缓存翻译后的成品会让全管理员看到同一种语言）。
//
// 约定：args 必须是收集端已用 fmt.Sprintf 格式化好的字符串（数字/金额等先转字符串，
// 模板只用 %s 占位）—— 缓存要过 JSON 往返，原始数值类型会在反序列化后失真。
// 中文直接 Sprintf 原文（与改造前逐字一致）；英文先按整段模板查 en-US 词典
// （未命中回落中文原文）再 Sprintf。参数本身不翻译（用户输入、名称等数据原样输出）。
func Render(ctx context.Context, tpl string, args []string) string {
	lang := FromCtx(ctx)
	anyArgs := make([]any, len(args))
	for i, a := range args {
		anyArgs[i] = a
	}
	if lang != EnUS {
		return render(tpl, anyArgs, lang)
	}
	tplEn, ok := lookupEnUS(tpl)
	if !ok {
		return render(tpl, anyArgs, lang)
	}
	return render(tplEn, anyArgs, lang)
}

// Term 标记"参数本身也是需要翻译的系统固定文案"，如错误消息里的字段名、资源名
// （NewNotFoundError(ctx, Term("渠道"))）。普通 string 参数（用户输入、模型名、
// 上游错误原文）永远原样输出，不得包装为 Term。
type Term string

// render 用指定语言渲染模板。Term 参数在该语言下查词典（未命中原样输出），
// 其余参数（含用户输入）原样传入 fmt。
func render(tpl string, args []any, lang Lang) string {
	if len(args) == 0 {
		return tpl
	}
	prepared := make([]any, len(args))
	for i, a := range args {
		if t, ok := a.(Term); ok && lang == EnUS {
			prepared[i] = translateTerm(string(t))
		} else {
			prepared[i] = a
		}
	}
	return fmt.Sprintf(tpl, prepared...)
}

// translateTerm 翻译 Term 词条（字段名/资源名等短语）。与整句共用一个词典：
// 短语作为 key 精确匹配，未命中保持原文。
func translateTerm(term string) string {
	if en, ok := lookupEnUS(term); ok {
		return en
	}
	return term
}
