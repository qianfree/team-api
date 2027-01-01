package common

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"github.com/qianfree/team-api/internal/consts"
	"github.com/qianfree/team-api/internal/i18n"
)

// NewBusinessError creates a business error with code and message.
// message 为静态中文文案，出口（response.Error）按请求语言做整句精确匹配翻译。
func NewBusinessError(code int, message string) error {
	return gerror.NewCode(gcode.New(code, message, nil), message)
}

// NewBusinessErrorf creates a business error with a parameterized message.
// tpl 是中文 fmt 模板（同时也是词典 key），args 中的 i18n.Term 会被翻译；
// Message 放入 gcode detail，出口据此按请求语言渲染（见 response.Error）。
func NewBusinessErrorf(code int, tpl string, args ...any) error {
	m := &i18n.Message{Template: tpl, Args: args}
	return gerror.NewCode(gcode.New(code, m.Text(), m), m.Text())
}

// NewNotFoundError creates a 404 Not Found error.
// resource 包装为 Term：中文渲染与原拼接逐字一致（"%s不存在"），
// 英文渲染为 "resource not found"（词典分别登记 "%s不存在" 模板与资源名词条）。
func NewNotFoundError(resource string) error {
	m := &i18n.Message{Template: "%s不存在", Args: []any{i18n.Term(resource)}}
	return gerror.NewCode(
		gcode.New(consts.CodeNotFound, m.Text(), m),
		m.Text(),
	)
}

// NewForbiddenError creates a 403 Forbidden error.
func NewForbiddenError(message string) error {
	return gerror.NewCode(
		gcode.New(consts.CodeForbidden, message, nil),
		message,
	)
}

// NewForbiddenErrorf creates a 403 Forbidden error with a parameterized message.
func NewForbiddenErrorf(tpl string, args ...any) error {
	m := &i18n.Message{Template: tpl, Args: args}
	return gerror.NewCode(
		gcode.New(consts.CodeForbidden, m.Text(), m),
		m.Text(),
	)
}

// NewBadRequestError creates a 400 Bad Request error.
func NewBadRequestError(message string) error {
	return gerror.NewCode(
		gcode.New(consts.CodeBadRequest, message, nil),
		message,
	)
}

// NewBadRequestErrorf creates a 400 Bad Request error with a parameterized message.
func NewBadRequestErrorf(tpl string, args ...any) error {
	m := &i18n.Message{Template: tpl, Args: args}
	return gerror.NewCode(
		gcode.New(consts.CodeBadRequest, m.Text(), m),
		m.Text(),
	)
}

// NewUnauthorizedError creates a 401 Unauthorized error.
func NewUnauthorizedError(message string) error {
	return gerror.NewCode(
		gcode.New(consts.CodeUnauthorized, message, nil),
		message,
	)
}

// AsBusinessError wraps err as a business error, preserving the original message
// and any *i18n.Message carried in the gcode detail (用于代替
// NewBusinessError(code, err.Error()) 的场景，避免丢失带参数文案的翻译能力).
func AsBusinessError(code int, err error) error {
	var detail any
	var gerr *gerror.Error
	if errors.As(err, &gerr) {
		if m, ok := gerr.Code().Detail().(*i18n.Message); ok {
			detail = m
		}
	}
	return gerror.NewCode(gcode.New(code, err.Error(), detail), err.Error())
}

// IgnoreScanNoRows normalizes sql.ErrNoRows to nil.
// GoFrame's Scan(&struct) returns sql.ErrNoRows when no record is found,
// but callers typically check the zero-value result afterwards.
func IgnoreScanNoRows(err error) error {
	if err != nil && errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// IsDuplicateKeyError reports whether err is a PostgreSQL unique-constraint
// violation (SQLSTATE 23505). Used to convert race-condition insert failures
// into friendly business errors at the data layer's last line of defense.
//
// Uses string matching on the driver error message. Switch to a typed assertion
// (pq.Error / pgconn.PgError) if a Postgres driver becomes a direct dependency.
func IsDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "23505") || strings.Contains(err.Error(), "duplicate key")
}
