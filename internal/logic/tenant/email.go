package tenant

import (
	"context"
	"fmt"
	"html"
	"strings"

	v1 "github.com/qianfree/team-api/api/tenant/v1"
	"github.com/qianfree/team-api/internal/consts"
	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/i18n"
	"github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/middleware"
	do "github.com/qianfree/team-api/internal/model/do"
	"github.com/qianfree/team-api/internal/model/entity"
	"github.com/qianfree/team-api/internal/utility/crypto"
)

// SendCode sends a verification code email.
func (s *sTenant) SendCode(ctx context.Context, req *v1.TenantSendCodeReq) (*v1.TenantSendCodeRes, error) {
	email := strings.TrimSpace(strings.ToLower(req.Email))

	switch common.VerifyPurpose(req.Purpose) {
	case common.VerifyPurposeRegister:
		// Check if email verification is enabled for registration
		if !common.Config().GetBool(ctx, "register_email_verification") {
			return nil, common.NewBusinessError(consts.CodeEmailVerificationDisabled, consts.MsgEmailVerificationDisabled)
		}
	case common.VerifyPurposeResetPwd:
		// Require slider captcha before sending a reset code. Non-consuming:
		// the verified flag is left intact for the consuming check at
		// ResetPassword. (register/change_email intentionally not gated here.)
		if err := common.IsCaptchaVerified(ctx, req.CaptchaKey, req.CaptchaX); err != nil {
			return nil, err
		}
		// 仅主用户（owner）可通过邮箱重置密码；校验邮箱是否属于某个 owner 账号。
		// 放在滑块验证之后，避免未通过人机验证就枚举哪些邮箱是主账号。
		var owner *entity.TntUsers
		err := dao.TntUsers.Ctx(ctx).
			Where("email", email).
			Where("role", "owner").
			Scan(&owner)
		if err = common.IgnoreScanNoRows(err); err != nil {
			return nil, err
		}
		// 防枚举：邮箱不存在/非主账号/状态异常一律按成功响应（静默不发信），
		// 与真实发送路径的响应完全一致，避免借此探测哪些邮箱是 owner 账号
		if owner == nil || owner.Status != "active" {
			return nil, nil
		}
	case common.VerifyPurposeChangeEmail:
		// 公开发码端点不受理修改邮箱用途：该流程必须经登录态调用
		// SendChangeEmailCode（带新邮箱占用预检），此处放行会允许匿名对任意邮箱
		// 触发验证码邮件（邮件轰炸/钓鱼铺垫）
		return nil, common.NewBadRequestError("修改邮箱请登录后在安全设置中操作")
	default:
		return nil, common.NewBadRequestError("无效的验证码用途")
	}

	err := common.SendVerifyCode(ctx, email, common.VerifyPurpose(req.Purpose))
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// ResetPassword handles password reset.
func (s *sTenant) ResetPassword(ctx context.Context, req *v1.TenantResetPasswordReq) (*v1.TenantResetPasswordRes, error) {

	// Check captcha if required
	if err := common.CheckCaptchaRequired(ctx, "tenant_reset_password", req.CaptchaKey, req.CaptchaX); err != nil {
		return nil, err
	}
	email := strings.TrimSpace(strings.ToLower(req.Email))

	// Verify code
	err := common.VerifyCode(ctx, email, req.Code, "reset_password")
	if err != nil {
		return nil, err
	}

	// Find owner (主用户) by email — only owners may reset by email.
	// Members are managed by the owner/admin and do not self-reset via email.
	var user *entity.TntUsers
	err = dao.TntUsers.Ctx(ctx).
		Where("email", email).
		Where("role", "owner").
		Scan(&user)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}
	if user == nil {
		return nil, common.NewBadRequestError("该邮箱未注册或非主账号，无法重置密码")
	}

	if user.Status != "active" {
		return nil, common.NewBadRequestError("账号状态异常")
	}

	// Validate password
	if err := common.ValidatePassword(req.Password); err != nil {
		return nil, common.NewBusinessError(10015, "密码不符合策略")
	}

	passwordHash, err := crypto.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	// Update password
	_, err = dao.TntUsers.Ctx(ctx).
		Where("id", user.Id).
		Data(map[string]interface{}{
			"password_hash":   passwordHash,
			"failed_attempts": 0,
			"locked_until":    nil,
		}).Update()
	if err != nil {
		return nil, err
	}

	// Revoke all sessions
	common.RevokeAllSessions(ctx, "tenant", user.Id)

	return nil, nil
}

// ChangeEmail handles email change for a tenant user.
func (s *sTenant) ChangeEmail(ctx context.Context, req *v1.TenantChangeEmailReq) (*v1.TenantChangeEmailRes, error) {
	tenantID := middleware.GetTenantID(ctx)
	userID := middleware.GetUserID(ctx)
	newEmail := strings.TrimSpace(strings.ToLower(req.NewEmail))

	// Reject no-op: block if the new email equals the user's current email.
	if err := rejectSameEmail(ctx, userID, newEmail); err != nil {
		return nil, err
	}

	// Verify code for new email
	err := common.VerifyCode(ctx, newEmail, req.Code, "change_email")
	if err != nil {
		return nil, err
	}

	// Check if new email is already taken in the same tenant
	count, err := dao.TntUsers.Ctx(ctx).
		Where("tenant_id", tenantID).
		Where("email", newEmail).
		Where("id != ?", userID).
		Count()
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, common.NewBadRequestError("该邮箱已被其他成员使用")
	}

	// Get old email for notification
	var user *entity.TntUsers
	err = dao.TntUsers.Ctx(ctx).
		Where("id", userID).Where("tenant_id", tenantID).Scan(&user)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}
	if user == nil {
		return nil, common.NewNotFoundError("用户")
	}
	oldEmail := user.Email

	// Update email
	_, err = dao.TntUsers.Ctx(ctx).
		Where("id", userID).
		Data(do.TntUsers{
			Email: newEmail,
		}).Update()
	if err != nil {
		return nil, err
	}

	// Send notification emails (fire and forget)
	// WithoutCancel：脱离请求取消但保留 request_id 等链路值
	bgCtx := context.WithoutCancel(ctx)
	go func() {
		emailCfg, err := common.EmailConfigFromOptions(bgCtx)
		if err != nil {
			return
		}
		sender := common.NewEmailSender(emailCfg)

		// Notify old email
		subject, body := changeEmailNotifyOldText(bgCtx, newEmail)
		sender.Send(bgCtx, &common.EmailMessage{
			To:       oldEmail,
			Subject:  subject,
			BodyHTML: body,
			TenantID: tenantID,
			UserID:   userID,
		})

		// Notify new email
		subject, body = changeEmailConfirmText(bgCtx)
		sender.Send(bgCtx, &common.EmailMessage{
			To:       newEmail,
			Subject:  subject,
			BodyHTML: body,
			TenantID: tenantID,
			UserID:   userID,
		})
	}()

	return nil, nil
}

// SendChangeEmailCode sends a verification code for setting/changing email.
// Authenticated (unlike the public send-code): pre-checks that newEmail is not
// already taken by another member in the same tenant before sending, so we don't
// waste a code (and an email) on an address the user can't actually use.
func (s *sTenant) SendChangeEmailCode(ctx context.Context, req *v1.TenantSendChangeEmailCodeReq) (*v1.TenantSendChangeEmailCodeRes, error) {
	tenantID := middleware.GetTenantID(ctx)
	userID := middleware.GetUserID(ctx)
	newEmail := strings.TrimSpace(strings.ToLower(req.NewEmail))

	// Reject no-op: block if the new email equals the user's current email.
	if err := rejectSameEmail(ctx, userID, newEmail); err != nil {
		return nil, err
	}

	// Pre-check: reject early if the email is already used by another member in this tenant.
	count, err := dao.TntUsers.Ctx(ctx).
		Where("tenant_id", tenantID).
		Where("email", newEmail).
		Where("id <> ?", userID).
		Count()
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, common.NewBadRequestError("该邮箱已被其他成员使用")
	}

	if err := common.SendVerifyCode(ctx, newEmail, common.VerifyPurposeChangeEmail); err != nil {
		return nil, err
	}
	return nil, nil
}

// rejectSameEmail blocks a no-op email change: if newEmail equals the user's
// current email there's nothing to do, so refuse before sending a code (and a
// pointless notification email) or performing an identical update. A user with
// no email yet (NULL/empty) may still set any valid address.
func rejectSameEmail(ctx context.Context, userID int64, newEmail string) error {
	if newEmail == "" {
		return nil
	}
	var me struct {
		Email string `json:"email"`
	}
	if err := dao.TntUsers.Ctx(ctx).Where("id", userID).Fields("email").Scan(&me); err != nil {
		if err = common.IgnoreScanNoRows(err); err != nil {
			return err
		}
	}
	if me.Email != "" && me.Email == newEmail {
		return common.NewBadRequestError("新邮箱与当前邮箱一致，无需修改")
	}
	return nil
}

// changeEmailNotifyOldText 按操作人请求语言返回「旧邮箱变更通知」邮件的主题与正文。
// 与 verifyCodeEmailText 同构：邮件是服务端直出文本（不走响应出口翻译），bgCtx 由
// WithoutCancel 派生、语言随请求 ctx 保留；新邮箱地址以 %s 参数拼入并做 HTML 转义
// （正常地址不含 HTML 特殊字符，中文输出与原拼接逐字一致）。
func changeEmailNotifyOldText(ctx context.Context, newEmail string) (subject, body string) {
	addr := html.EscapeString(newEmail)
	if i18n.FromCtx(ctx) != i18n.EnUS {
		return "邮箱变更通知", fmt.Sprintf("<p>您的账号邮箱已变更为 %s。如非本人操作，请立即联系管理员。</p>", addr)
	}
	return "Email Change Notification",
		fmt.Sprintf("<p>The email address of your account has been changed to %s. If this was not done by you, please contact your administrator immediately.</p>", addr)
}

// changeEmailConfirmText 按操作人请求语言返回「新邮箱变更确认」邮件的主题与正文。
func changeEmailConfirmText(ctx context.Context) (subject, body string) {
	if i18n.FromCtx(ctx) != i18n.EnUS {
		return "邮箱变更确认", "<p>您的账号邮箱已成功变更为本邮箱。</p>"
	}
	return "Email Change Confirmation", "<p>Your account email has been successfully changed to this address.</p>"
}
