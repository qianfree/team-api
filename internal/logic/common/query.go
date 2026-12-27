package common

import "strings"

// EscapeLikePattern 转义 PostgreSQL LIKE 模式中的特殊字符（\、%、_），
// 使其作为字面量参与匹配。配合 WhereLike(col, "%"+EscapeLikePattern(s)+"%") 使用。
//
// 背景：用户输入直接拼到 LIKE 模式时，输入中的 % 与 _ 会被当作通配符，
// 既影响搜索结果，也可能被构造用于探测数据。统一用反斜杠转义（PostgreSQL 默认 ESCAPE 字符）。
func EscapeLikePattern(s string) string {
	if s == "" {
		return ""
	}
	// 反斜杠必须先转义，否则会破坏后续转义序列
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// IlikePattern 构造 PostgreSQL ILIKE 不区分大小写模糊匹配模式（%keyword%）。
// 通配符经 EscapeLikePattern 转义，用户输入的 \ % _ 作为字面量参与匹配；
// PostgreSQL 默认 ESCAPE 字符即反斜杠，无需显式 ESCAPE 子句。
// 用法：query.Where("username ILIKE ?", common.IlikePattern(kw))
func IlikePattern(s string) string {
	return "%" + EscapeLikePattern(s) + "%"
}
