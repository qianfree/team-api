package contract

// i18n_error.go — manifest 契约校验错误的双语出口（T4.9）。
//
// 契约校验错误（manifest/route/配置声明）经 jsplugin.Upload 以 10419 业务码透出给
// 管理员（response.Error 对 >=10000 的码直接返回 message），因此文案必须能按请求
// 语言渲染。机制与 internal/logic/common/errors.go 的 NewBusinessErrorf 同构：
// 错误携带 *i18n.Message（中文模板即 en-US 词典 key），jsplugin 出口
// （localizePluginErr）识别 LocalizedMessage 接口按请求语言渲染——
// 中文输出与改造前逐字一致，英文按词典渲染、未命中逐段回落中文。
// 启动装载等内部链路只调 Error()，恒为中文，不受影响。

import (
	"context"
	"errors"

	"github.com/qianfree/team-api/internal/i18n"
)

// LocalizedMessage 可按请求语言渲染的错误消息（jsplugin 管理端双语出口识别该接口）。
type LocalizedMessage interface {
	error
	// LocalizedText 按 ctx 语言渲染文案；中文渲染与 Error() 逐字一致。
	LocalizedText(ctx context.Context) string
}

// ValidationError 创建契约校验错误（对应原 gerror.New/Newf 的固定文案）：
// format 为中文模板（词典 key），args 原样传入 fmt（i18n.Term 参数会按语言翻译）。
func ValidationError(format string, args ...any) error {
	return &validationMessageError{msg: &i18n.Message{Template: format, Args: args}}
}

// WrapValidationError 以固定前缀包装内层校验错误（对应原 gerror.Wrap/Wrapf）：
// Error() 输出 "prefix: inner" 与 gerror.Wrap 逐字一致；prefix 需预先格式化
// （静态中文前缀按整段查词典，无中文前缀原样保留），inner 按 ctx 语言渲染。
func WrapValidationError(prefix string, inner error) error {
	return &validationWrapError{prefix: &i18n.Message{Template: prefix}, inner: inner}
}

// validationMessageError 叶子校验错误：模板化文案。
type validationMessageError struct{ msg *i18n.Message }

func (e *validationMessageError) Error() string { return e.msg.Text() }

func (e *validationMessageError) LocalizedText(ctx context.Context) string {
	return e.msg.Localize(ctx)
}

// validationWrapError 带前缀的包装校验错误："prefix: inner"。
type validationWrapError struct {
	prefix *i18n.Message
	inner  error
}

func (e *validationWrapError) Error() string { return e.prefix.Text() + ": " + e.inner.Error() }

func (e *validationWrapError) Unwrap() error { return e.inner }

func (e *validationWrapError) LocalizedText(ctx context.Context) string {
	return e.prefix.Localize(ctx) + ": " + localizeInner(ctx, e.inner)
}

// localizeInner 按请求语言渲染内层文案：LocalizedMessage 按 ctx 语言渲染，其余原样。
func localizeInner(ctx context.Context, err error) string {
	var le LocalizedMessage
	if errors.As(err, &le) {
		return le.LocalizedText(ctx)
	}
	return err.Error()
}
