// Package i18n 提供服务端文案的多语言支持。
//
// 设计要点（见 docs/国际化多语言开发方案.md 第 5 章）：
//   - 中文原文即词典 key：业务代码照常写中文，英文词典缺失时自然回落中文
//   - 本包是叶子包，只依赖标准库，不得引用项目内其他包，避免循环依赖
//   - 词典通过 go:embed 打进二进制，发布单文件不丢资源
//   - 日志、审计始终写中文原文；翻译只发生在响应出口（response 包）
package i18n

import (
	"context"
	"sort"
	"strconv"
	"strings"
)

// Lang 支持的语言。第一期只有简体中文和英文。
type Lang string

const (
	ZhCN Lang = "zh-CN"
	EnUS Lang = "en-US"
)

// Fallback 兜底语言。后端服务的是不带语言头的程序调用，保持中文。
const Fallback = ZhCN

type langCtxKey struct{}

// WithLang 把语言写入 ctx，供 controller/logic 及 WithoutCancel 派生协程读取。
func WithLang(ctx context.Context, l Lang) context.Context {
	return context.WithValue(ctx, langCtxKey{}, l)
}

// FromCtx 读取 ctx 中的语言，未设置时返回中文。
func FromCtx(ctx context.Context) Lang {
	if ctx != nil {
		if l, ok := ctx.Value(langCtxKey{}).(Lang); ok && l != "" {
			return l
		}
	}
	return ZhCN
}

// matchTag 单个语言标签匹配：所有 zh* 归并 zh-CN，所有 en* 归并 en-US。
func matchTag(tag string) (Lang, bool) {
	s := strings.TrimSpace(strings.ToLower(tag))
	if s == "" {
		return "", false
	}
	if s == "zh" || strings.HasPrefix(s, "zh-") {
		return ZhCN, true
	}
	if s == "en" || strings.HasPrefix(s, "en-") {
		return EnUS, true
	}
	return "", false
}

// acceptEntry Accept-Language 头中的一个条目（去除了 q 参数的原始串 + 权重）。
type acceptEntry struct {
	tag string
	q   float64
}

// ParseAcceptLanguage 解析 Accept-Language 请求头，返回匹配到的语言。
// 规则：按 q 值降序尝试（同 q 保持出现顺序）；所有 zh* → zh-CN，所有 en* → en-US；
// 其他语言（如 ja）跳过继续看下一个候选；`*`、空头、全不匹配 → 兜底语言中文。
func ParseAcceptLanguage(header string) Lang {
	header = strings.TrimSpace(header)
	if header == "" {
		return Fallback
	}
	entries := make([]acceptEntry, 0, 4)
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		e := acceptEntry{tag: part, q: 1.0}
		if idx := strings.IndexByte(part, ';'); idx >= 0 {
			e.tag = strings.TrimSpace(part[:idx])
			for _, param := range strings.Split(part[idx+1:], ";") {
				param = strings.TrimSpace(param)
				if v, ok := strings.CutPrefix(param, "q="); ok {
					if q, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
						e.q = q
					}
				}
			}
		}
		if e.tag == "*" {
			// * 表示任意语言：只剩兜底可选，等价于不命中，交由后续候选或兜底
			continue
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return Fallback
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].q > entries[j].q })
	for _, e := range entries {
		if lang, ok := matchTag(e.tag); ok {
			return lang
		}
	}
	return Fallback
}

// T 按 ctx 语言对整句做精确匹配翻译；非英文语言或词典未命中时原样返回。
// 只用于系统固定文案，人工填写的内容（备注、公告标题等）不得调用。
func T(ctx context.Context, text string) string {
	return TL(FromCtx(ctx), text)
}

// TL 按指定语言翻译（无 ctx 场景：异步任务按载荷恢复语言、导出引擎内部固定词）。
// 语义与 T 一致：非英文语言或词典未命中时原样返回；零值语言按中文处理。
func TL(l Lang, text string) string {
	if l != EnUS {
		return text
	}
	if en, ok := lookupEnUS(text); ok {
		return en
	}
	return text
}
