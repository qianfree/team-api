package jsplugin

// errs.go — JS 插件校验错误的双语出口（T4.9）。
//
// 管理端插件管理 API（上传/激活/启停/删除/配置）会把带 10419 业务码的校验错误
// 原样透给前端（response.Error 对 >=10000 的码直接返回 message），因此这些文案
// 必须能按请求语言渲染。机制与 internal/logic/common/errors.go 的 NewBusinessErrorf
// 同构：pluginOpError 直接携带 *i18n.Message；组合型错误（"前缀: 内层"）在带请求
// 语言 ctx 的最上层构造点（Upload/UpdateConfig）经 localizePluginErr 预渲染后以
// 业务码透出。中文输出与改造前逐字一致；英文按词典渲染、未命中逐段回落中文。
// 启动装载等内部链路只调 Error()，恒为中文，不受影响。

import (
	"context"
	"errors"

	"github.com/gogf/gf/v2/errors/gerror"

	"github.com/qianfree/team-api/internal/i18n"
	"github.com/qianfree/team-api/internal/jsplugin/contract"
)

// localizePluginErr 按请求语言渲染校验错误文案：contract.ValidationError 构造的
// 错误按 ctx 语言渲染（英文按词典、未命中回落中文原文），携带 *i18n.Message 的
// 业务错误（pluginOpError）同此；其余（goja/esbuild 原生错误、JSON 解析错误等）原样输出。
func localizePluginErr(ctx context.Context, err error) string {
	var le contract.LocalizedMessage
	if errors.As(err, &le) {
		return le.LocalizedText(ctx)
	}
	var gerr *gerror.Error
	if errors.As(err, &gerr) {
		if m, ok := gerr.Code().Detail().(*i18n.Message); ok && m != nil {
			return m.Localize(ctx)
		}
	}
	return err.Error()
}

// pluginOpCodeError 按请求语言渲染内层校验文案并以 10419 业务码透出，对应原
// gerror.WrapCode(pluginOpCode(), err) 无前缀形态（对管理员展示的文案即内层错误）。
func pluginOpCodeError(ctx context.Context, err error) error {
	text := localizePluginErr(ctx, err)
	return gerror.NewCode(pluginOpCode(), text)
}

// pluginWrapError 组合「前缀: 内层」校验错误，对应 gerror.WrapCode(pluginOpCode(), err, 前缀)：
// 中文输出与原 WrapCode 逐字一致（"前缀: 内层"），英文按词条分别渲染前缀与内层。
// prefix 是中文模板（可带 %s 占位），内层按 localizePluginErr 渲染。
func pluginWrapError(ctx context.Context, err error, prefix string, args ...any) error {
	m := &i18n.Message{Template: prefix, Args: args}
	text := m.Localize(ctx) + ": " + localizePluginErr(ctx, err)
	return gerror.NewCode(pluginOpCode(), text)
}
