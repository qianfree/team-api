package common

// 本地校验换渠道（P1 防漏配）：选渠道阶段的适配器/插件 ValidateRequest 预检失败时，
// 「渠道能力类」错误换下一候选可能翻转结果（不同渠道能力子集不同）；请求级错误
// （模型缺失/参数形态非法）换渠道结果相同，直接失败不遍历。

// ErrCodeUnsupportedParameters 全候选渠道因规格能力不匹配被排除的错误码
// （400 invalid_request_error，同步与异步任务路径共用）。
const ErrCodeUnsupportedParameters = "unsupported_parameters"

// IsCapabilityClassTaskError 判定本地校验错误是否「渠道能力类」。
// P1 保守口径：
//   - reference_not_supported：统一词汇（ErrCodeReferenceNotSupported，由
//     RejectUnsupportedReferences / RejectFileLinkRoles / JS ReferenceRoleError 产出），
//     典型场景是渠道声明漏配或模型代际差异
//   - invalid_references：数量/搭配约束（volcengine/minimax 本地词汇），跨代际模型
//     （如 Seedance 1.x→2.x、MiniMax v1→v2）约束不同，换渠道可能翻转
func IsCapabilityClassTaskError(taskErr *TaskError) bool {
	if taskErr == nil {
		return false
	}
	switch taskErr.ErrCode {
	case ErrCodeReferenceNotSupported, "invalid_references":
		return true
	}
	return false
}

// TaskLocalValidationError 选渠道阶段的本地校验最终失败（全部候选不通过或超出换选上限），
// 透传适配器/插件的 400 语义给客户端（状态码与 ErrCode 保真）。
type TaskLocalValidationError struct {
	StatusCode int
	Message    string
	ErrCode    string
}

func (e *TaskLocalValidationError) Error() string { return e.Message }
