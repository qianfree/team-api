package tenant

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "github.com/qianfree/team-api/api/tenant/v1"
	"github.com/qianfree/team-api/internal/consts"
	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/logic/billing"
	"github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/middleware"
	do "github.com/qianfree/team-api/internal/model/do"
	"github.com/qianfree/team-api/internal/model/entity"
	"github.com/qianfree/team-api/internal/utility/crypto"
)

// GetRegisterRateLimitStatus 查询当前 IP 的注册限流状态（注册页提示用，公开端点，只读不计数）。
func (s *sTenant) GetRegisterRateLimitStatus(ctx context.Context, _ *v1.TenantRegisterRateLimitReq) (*v1.TenantRegisterRateLimitRes, error) {
	status := common.GetRegisterRateLimitStatus(ctx, g.RequestFromCtx(ctx).GetClientIp())
	return &v1.TenantRegisterRateLimitRes{
		HourlyLimit:        status.HourlyLimit,
		HourlyRemaining:    status.HourlyRemaining,
		HourlyResetSeconds: status.HourlyResetSeconds,
		DailyLimit:         status.DailyLimit,
		DailyRemaining:     status.DailyRemaining,
		DailyResetSeconds:  status.DailyResetSeconds,
	}, nil
}

// Register handles tenant registration.
func (s *sTenant) Register(ctx context.Context, req *v1.TenantRegisterReq) (*v1.TenantRegisterRes, error) {
	// Check if registration is enabled
	if !common.Config().GetBool(ctx, "register_enabled") {
		return nil, common.NewBusinessError(consts.CodeRegistrationDisabled, consts.MsgRegistrationDisabled)
	}

	email := strings.TrimSpace(strings.ToLower(req.Email))

	tenantCode := strings.TrimSpace(strings.ToLower(req.TenantCode))
	username := strings.TrimSpace(req.Username)
	tenantName := strings.TrimSpace(req.TenantName)

	// 简化注册：组织信息可选，留空时后端自动生成（个人模式，team_enabled=false）
	userProvidedCode := tenantCode != ""
	userProvidedName := tenantName != ""

	// 先校验用户名禁用词：命中禁用词时优先返回更准确的提示，
	// 避免被用户名格式校验的「不能包含特殊字符或中文」遮盖真实原因
	if err := common.ValidateForbiddenWords(ctx, username, "用户名"); err != nil {
		return nil, common.NewBusinessError(consts.CodeForbiddenWord, err.Error())
	}

	// 组织代码：留空则自动生成（org-<base36>）；用户显式传入才校验禁用词
	if !userProvidedCode {
		generated, err := generateUniqueTenantCode(ctx)
		if err != nil {
			return nil, err
		}
		tenantCode = generated
	} else {
		if err := common.ValidateForbiddenWords(ctx, tenantCode, "组织代码"); err != nil {
			return nil, common.NewBusinessError(consts.CodeForbiddenWord, err.Error())
		}
	}

	// 组织名称：留空则直接用用户名；用户显式传入才校验禁用词
	if !userProvidedName {
		// 用户名较长时可能超出组织名称显示宽度上限，按宽度截断兜底
		tenantName = common.TruncateToDisplayWidth(username, common.TenantNameMaxDisplayWidth)
	} else {
		if err := common.ValidateTenantName(tenantName); err != nil {
			return nil, common.NewBusinessError(consts.CodeInvalidTenantName, err.Error())
		}
		if err := common.ValidateForbiddenWords(ctx, tenantName, "组织名称"); err != nil {
			return nil, common.NewBusinessError(consts.CodeForbiddenWord, err.Error())
		}
	}

	// Validate username format
	if err := common.ValidateUsername(username); err != nil {
		return nil, common.NewBusinessError(consts.CodeInvalidUsername, err.Error())
	}

	// Check register rate limit (IP + global)
	ipAddress := g.RequestFromCtx(ctx).GetClientIp()
	if err := common.CheckRegisterRateLimit(ctx, ipAddress); err != nil {
		return nil, err
	}

	// 根据配置选择验证方式
	emailVerificationEnabled := common.Config().GetBool(ctx, "register_email_verification")
	if emailVerificationEnabled {
		// 邮箱验证模式：要求邮箱验证码
		if req.Code == "" {
			return nil, common.NewBusinessError(consts.CodeVerifyCodeInvalid, consts.MsgVerifyCodeInvalid)
		}
		err := common.VerifyCode(ctx, email, req.Code, "register")
		if err != nil {
			return nil, err
		}
	} else {
		// 人机验证：Turnstile 启用时只验 Turnstile，否则用滑块验证
		turnstileEnabled := common.Config().GetBool(ctx, "turnstile_enabled")
		if turnstileEnabled {
			if err := common.CheckTurnstileRequired(ctx, req.TurnstileToken); err != nil {
				return nil, err
			}
		} else {
			if err := common.CheckCaptchaRequired(ctx, "tenant_register", req.CaptchaKey, req.CaptchaX); err != nil {
				return nil, err
			}
		}
	}

	// 全局用户名查重：注册创建的是新租户，(tenant_id, username) 复合唯一约束
	// 拦不住跨租户重名，需在应用层保证系统内用户名未被使用
	usernameCount, err := dao.TntUsers.Ctx(ctx).
		Where("username", username).Count()
	if err != nil {
		return nil, err
	}
	if usernameCount > 0 {
		return nil, common.NewBusinessError(consts.CodeUsernameExists, consts.MsgUsernameExists)
	}

	// 全局邮箱查重：owner 邮箱是 admin 登录与找回密码的全局检索键，重复会导致
	// 登录/重置命中错误账户；放在人机验证之后，与防枚举策略一致
	emailCount, err := dao.TntUsers.Ctx(ctx).
		Where("email", email).Count()
	if err != nil {
		return nil, err
	}
	if emailCount > 0 {
		return nil, common.NewBusinessError(consts.CodeEmailExists, consts.MsgEmailExists)
	}

	// Check tenant code uniqueness（仅用户显式传入时；自动生成的已在生成时查重）
	if userProvidedCode {
		count, err := dao.TntTenants.Ctx(ctx).
			Where("code", tenantCode).Count()
		if err != nil {
			return nil, err
		}
		if count > 0 {
			return nil, common.NewBusinessError(consts.CodeTenantCodeExists, consts.MsgTenantCodeExists)
		}
	}

	// Validate password policy
	if err := common.ValidatePassword(req.Password); err != nil {
		return nil, common.NewBusinessError(consts.CodePasswordTooWeak, consts.MsgPasswordTooWeak)
	}

	passwordHash, err := crypto.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	var tenantID, ownerUserID int64

	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// Create tenant
		tenantResult, err := dao.TntTenants.Ctx(ctx).Data(do.TntTenants{
			Name: tenantName,
			Code: tenantCode,
			// MaxMembers/MaxConcurrency: nil = 跟随等级配置
			// Level 1 defaults will apply
			Level:       1,
			Settings:    "{}",
			TeamEnabled: userProvidedCode, // 显式传入组织代码 = 激活团队功能（与组织设置页「设置 code 即激活」语义一致）；系统分配随机码则保持个人模式
		}).Insert()
		if err != nil {
			return gerror.Wrapf(err, "create tenant")
		}
		tenantID, err = tenantResult.LastInsertId()
		if err != nil {
			return gerror.Wrapf(err, "get tenant id")
		}

		// Create owner user
		userResult, err := dao.TntUsers.Ctx(ctx).Data(do.TntUsers{
			TenantId:     tenantID,
			Username:     username,
			Email:        email,
			PasswordHash: passwordHash,
			DisplayName:  username,
			Role:         "owner",
		}).Insert()
		if err != nil {
			return gerror.Wrapf(err, "create user")
		}
		ownerUserID, err = userResult.LastInsertId()
		if err != nil {
			return gerror.Wrapf(err, "get user id")
		}

		// Update tenant owner
		_, err = dao.TntTenants.Ctx(ctx).
			Where("id", tenantID).
			Data(do.TntTenants{
				OwnerUserId: ownerUserID,
			}).
			Update()
		if err != nil {
			return gerror.Wrapf(err, "set owner")
		}

		// Create wallet for tenant
		warningThreshold := billing.Zero // 预警阈值默认 0 = 关闭，用户可自行开启
		_, err = dao.BilWallets.Ctx(ctx).Data(do.BilWallets{
			TenantId:         tenantID,
			Balance:          0,
			FrozenBalance:    0,
			WarningThreshold: &warningThreshold,
			Currency:         billing.Currency(ctx),
		}).Insert()
		if err != nil {
			return gerror.Wrapf(err, "create wallet")
		}

		// Assign default model groups
		var defaultGroups []struct {
			Id int64
		}
		if err := dao.MdlModelGroups.Ctx(ctx).
			Where("is_default", true).Where("status", "active").
			Fields("id").Scan(&defaultGroups); err == nil && len(defaultGroups) > 0 {
			insertData := make([]do.MdlTenantGroups, 0, len(defaultGroups))
			for _, dg := range defaultGroups {
				insertData = append(insertData, do.MdlTenantGroups{
					TenantId: tenantID,
					GroupId:  dg.Id,
				})
			}
			if _, err := dao.MdlTenantGroups.Ctx(ctx).
				Batch(len(insertData)).Insert(insertData); err != nil {
				g.Log().Warningf(ctx, "assign default model groups failed: %v", err)
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	// Generate tokens
	refreshToken, err := common.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}
	refreshTokenHash := common.HashRefreshToken(refreshToken)

	deviceInfo := common.ExtractDeviceInfo(ctx)
	jti := common.GenerateJti()
	sessionID, err := common.CreateSession(ctx, "tenant", ownerUserID, tenantID, refreshTokenHash, ipAddress, deviceInfo, jti)
	if err != nil {
		return nil, gerror.Wrapf(err, "create session")
	}
	refreshToken = common.BindSessionIDToRefreshToken(refreshToken, sessionID)

	tokenPair, err := common.GenerateTokenPair(ctx, ownerUserID, "tenant", "owner", tenantID, sessionID, jti)
	if err != nil {
		return nil, err
	}

	res := &v1.TenantRegisterRes{
		AccessToken:  tokenPair.AccessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    tokenPair.ExpiresAt.Format(time.RFC3339),
	}
	res.Tenant.ID = tenantID
	res.Tenant.Name = tenantName
	res.Tenant.Code = tenantCode
	res.Tenant.TeamEnabled = userProvidedCode
	res.User.ID = ownerUserID
	res.User.Username = username
	res.User.Role = "owner"

	// 检查待接受协议
	if common.Config().GetBool(ctx, "agreement_enabled") {
		if pending, err := common.GetPendingAgreements(ctx, "tenant", ownerUserID); err == nil && len(pending) > 0 {
			items := make([]*v1.TenantLoginPendingAgreement, 0, len(pending))
			for _, a := range pending {
				items = append(items, &v1.TenantLoginPendingAgreement{
					Id:      a.Id,
					Code:    a.Code,
					Title:   a.Title,
					Version: a.Version,
				})
			}
			res.PendingAgreements = items
		}
	}

	return res, nil
}

// Login handles tenant user login.
func (s *sTenant) Login(ctx context.Context, req *v1.TenantLoginReq) (*v1.TenantLoginRes, error) {
	account := strings.TrimSpace(req.Account)

	// Check captcha: Turnstile takes priority; slider captcha is fallback
	turnstileEnabled := common.Config().GetBool(ctx, "turnstile_enabled")
	if turnstileEnabled {
		if err := common.CheckTurnstileRequired(ctx, req.TurnstileToken); err != nil {
			return nil, err
		}
	} else {
		if err := common.CheckCaptchaRequired(ctx, "tenant_login", req.CaptchaKey, req.CaptchaX); err != nil {
			return nil, err
		}
	}

	// Get client info early for login history recording
	ipAddress := g.RequestFromCtx(ctx).GetClientIp()
	ua := g.RequestFromCtx(ctx).Header.Get("User-Agent")
	deviceFP := common.DeviceFingerprint(req.DeviceId, ua)

	var tenant *entity.TntTenants
	var user *entity.TntUsers

	if req.Type == "admin" {
		// Admin login: account is email, find owner user by email
		email := strings.TrimSpace(strings.ToLower(account))
		err := dao.TntUsers.Ctx(ctx).
			Where("email", email).
			Where("role", "owner").
			Scan(&user)
		if err != nil {
			return nil, err
		}
		if user == nil {
			_ = common.RecordLoginHistory(ctx, "tenant", 0, 0, "password", ipAddress, ua, deviceFP, false, "用户不存在")
			return nil, common.NewBusinessError(consts.CodeInvalidCredentials, consts.MsgInvalidCredentials)
		}

		// Find tenant
		err = dao.TntTenants.Ctx(ctx).
			Where("id", user.TenantId).Scan(&tenant)
		if err != nil {
			return nil, err
		}
		if tenant == nil {
			_ = common.RecordLoginHistory(ctx, "tenant", user.Id, user.TenantId, "password", ipAddress, ua, deviceFP, false, "租户不存在")
			return nil, common.NewBusinessError(consts.CodeInvalidCredentials, consts.MsgInvalidCredentials)
		}
	} else {
		// RAM login: account is username@tenant_code
		parts := strings.SplitN(account, "@", 2)
		if len(parts) != 2 {
			_ = common.RecordLoginHistory(ctx, "tenant", 0, 0, "password", ipAddress, ua, deviceFP, false, "账号格式错误")
			return nil, common.NewBadRequestError("账号格式错误，应为 用户名@组织代码")
		}
		username := parts[0]
		tenantCode := strings.ToLower(parts[1])

		// Find tenant
		err := dao.TntTenants.Ctx(ctx).
			Where("code", tenantCode).Scan(&tenant)
		if err != nil {
			return nil, err
		}
		if tenant == nil {
			_ = common.RecordLoginHistory(ctx, "tenant", 0, 0, "password", ipAddress, ua, deviceFP, false, "租户不存在")
			return nil, common.NewBusinessError(consts.CodeInvalidCredentials, consts.MsgInvalidCredentials)
		}

		// Find user
		err = dao.TntUsers.Ctx(ctx).
			Where("tenant_id", tenant.Id).
			Where("username", username).
			Scan(&user)
		if err != nil {
			return nil, err
		}
		if user == nil {
			_ = common.RecordLoginHistory(ctx, "tenant", 0, tenant.Id, "password", ipAddress, ua, deviceFP, false, "用户不存在")
			return nil, common.NewBusinessError(consts.CodeInvalidCredentials, consts.MsgInvalidCredentials)
		}
	}

	if tenant.Status != "active" {
		_ = common.RecordLoginHistory(ctx, "tenant", user.Id, tenant.Id, "password", ipAddress, ua, deviceFP, false, "租户已停用")
		return nil, common.NewBusinessError(consts.CodeTenantSuspended, consts.MsgTenantSuspended)
	}

	// Check account lockout
	if user.LockedUntil != nil {
		if time.Now().Before(user.LockedUntil.Time) {
			// 仍在锁定期内
			remaining := time.Until(user.LockedUntil.Time).Minutes()
			_ = common.RecordLoginHistory(ctx, "tenant", user.Id, tenant.Id, "password", ipAddress, ua, deviceFP, false, "账号已锁定")
			// 向上取整：剩余 0.9 分钟应显示「1 分钟」而非「0 分钟」，避免误导用户立即重试又失败
			return nil, common.NewBusinessError(consts.CodeAccountLocked,
				fmt.Sprintf("账号已被锁定，%d 分钟后重试", int(math.Ceil(remaining))))
		}
		// 锁定已过期：重置失败计数，给用户重新 5 次机会（方案A）
		_, err := dao.TntUsers.Ctx(ctx).
			Where("id", user.Id).
			Data(map[string]interface{}{
				"failed_attempts": 0,
				"locked_until":    nil,
			}).Update()
		if err != nil {
			g.Log().Errorf(ctx, "重置租户账号锁定状态失败: %v", err)
		}
		// 同步更新内存对象，避免后续密码校验仍读到旧的失败计数
		user.FailedAttempts = 0
		user.LockedUntil = nil
	}

	// Check status
	if user.Status != "active" {
		_ = common.RecordLoginHistory(ctx, "tenant", user.Id, tenant.Id, "password", ipAddress, ua, deviceFP, false, "账号已禁用")
		return nil, common.NewBusinessError(consts.CodeInvalidCredentials, consts.MsgInvalidCredentials)
	}

	// Check IP whitelist
	if !CheckIPWhitelist(ctx, tenant.Id, ipAddress) {
		_ = common.RecordLoginHistory(ctx, "tenant", user.Id, tenant.Id, "password", ipAddress, ua, deviceFP, false, "IP不在白名单")
		return nil, common.NewBusinessError(consts.CodeIpRestricted, consts.MsgIpRestricted)
	}

	// Verify password
	if !crypto.VerifyPassword(req.Password, user.PasswordHash) {
		_ = common.RecordLoginHistory(ctx, "tenant", user.Id, tenant.Id, "password", ipAddress, ua, deviceFP, false, "密码错误")

		// 原子递增失败次数；锁定阈值与时长取自安全配置（sys_options）
		updateData := do.TntUsers{FailedAttempts: gdb.Raw("failed_attempts + 1")}
		failedAttempts := user.FailedAttempts + 1
		maxAttempts, lockoutMinutes := common.LoginLockoutPolicy(ctx)

		if failedAttempts >= maxAttempts {
			lockedUntil := time.Now().Add(time.Duration(lockoutMinutes) * time.Minute)
			updateData.LockedUntil = gtime.NewFromTime(lockedUntil)
			_, err := dao.TntUsers.Ctx(ctx).
				Where("id", user.Id).
				Data(updateData).Update()
			if err != nil {
				g.Log().Errorf(ctx, "更新账号锁定状态失败: %v", err)
			}
			return nil, common.NewBusinessError(consts.CodeAccountLocked,
				fmt.Sprintf("连续 %d 次密码错误，账号已锁定 %d 分钟", maxAttempts, lockoutMinutes))
		}

		_, err := dao.TntUsers.Ctx(ctx).
			Where("id", user.Id).
			Data(updateData).Update()
		if err != nil {
			g.Log().Errorf(ctx, "更新登录失败次数失败: %v", err)
		}

		return nil, common.NewBusinessError(consts.CodeInvalidCredentials, consts.MsgInvalidCredentials)
	}

	// Reset failed attempts on successful login
	if user.FailedAttempts > 0 {
		_, err := dao.TntUsers.Ctx(ctx).
			Where("id", user.Id).
			Data(map[string]interface{}{
				"failed_attempts": 0,
				"locked_until":    nil,
			}).Update()
		if err != nil {
			g.Log().Errorf(ctx, "重置登录失败次数失败: %v", err)
		}
	}

	// Check if 2FA is enabled → return provisional token
	if user.TotpEnabled {
		provisionalToken, err := common.GenerateProvisionalToken(ctx, user.Id, "tenant", user.Role, tenant.Id)
		if err != nil {
			return nil, err
		}

		_ = common.RecordLoginHistory(ctx, "tenant", user.Id, tenant.Id, "password", ipAddress, ua, deviceFP, true, "")

		res := &v1.TenantLoginRes{
			TotpRequired:     true,
			ProvisionalToken: provisionalToken,
		}
		res.Tenant.ID = tenant.Id
		res.Tenant.Name = tenant.Name
		res.Tenant.Code = tenant.Code
		res.Tenant.TeamEnabled = tenant.TeamEnabled
		res.User.ID = user.Id
		res.User.Username = user.Username
		res.User.Role = user.Role
		return res, nil
	}

	// Generate tokens
	refreshToken, err := common.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}
	refreshTokenHash := common.HashRefreshToken(refreshToken)

	// ipAddress already declared above for 2FA check
	deviceInfo := common.ExtractDeviceInfo(ctx)
	jti := common.GenerateJti()
	sessionID, err := common.CreateSession(ctx, "tenant", user.Id, tenant.Id, refreshTokenHash, ipAddress, deviceInfo, jti)
	if err != nil {
		return nil, gerror.Wrapf(err, "create session")
	}
	refreshToken = common.BindSessionIDToRefreshToken(refreshToken, sessionID)

	tokenPair, err := common.GenerateTokenPair(ctx, user.Id, "tenant", user.Role, tenant.Id, sessionID, jti)
	if err != nil {
		return nil, err
	}

	// Update last login
	_, err = dao.TntUsers.Ctx(ctx).
		Where("id", user.Id).
		Data(do.TntUsers{
			LastLoginAt: gtime.Now(),
			LastLoginIp: ipAddress,
		}).Update()
	if err != nil {
		g.Log().Errorf(ctx, "更新最后登录时间失败: %v", err)
	}

	_ = common.RecordLoginHistory(ctx, "tenant", user.Id, tenant.Id, "password", ipAddress, ua, deviceFP, true, "")

	res := &v1.TenantLoginRes{
		AccessToken:  tokenPair.AccessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    tokenPair.ExpiresAt.Format(time.RFC3339),
	}
	res.Tenant.ID = tenant.Id
	res.Tenant.Name = tenant.Name
	res.Tenant.Code = tenant.Code
	res.Tenant.TeamEnabled = tenant.TeamEnabled
	res.User.ID = user.Id
	res.User.Username = user.Username
	res.User.Role = user.Role

	// Check maintenance mode
	maintenanceMode := common.Config().GetBool(ctx, "maintenance_mode")
	if maintenanceMode {
		res.MaintenanceInfo = &v1.LoginMaintenanceInfo{
			Enabled:  true,
			Message:  common.Config().GetString(ctx, "maintenance_message"),
			Duration: common.Config().GetString(ctx, "maintenance_duration"),
		}
	}

	// 检查待接受协议
	if common.Config().GetBool(ctx, "agreement_enabled") {
		if pending, err := common.GetPendingAgreements(ctx, "tenant", user.Id); err == nil && len(pending) > 0 {
			items := make([]*v1.TenantLoginPendingAgreement, 0, len(pending))
			for _, a := range pending {
				items = append(items, &v1.TenantLoginPendingAgreement{
					Id:      a.Id,
					Code:    a.Code,
					Title:   a.Title,
					Version: a.Version,
				})
			}
			res.PendingAgreements = items
		}
	}

	return res, nil
}

// Logout handles tenant user logout.
func (s *sTenant) Logout(ctx context.Context, req *v1.TenantLogoutReq) (*v1.TenantLogoutRes, error) {
	jti := middleware.GetJti(ctx)
	sessionID := middleware.GetSessionID(ctx)
	common.MarkSessionRevoked(ctx, jti)
	err := common.RevokeSession(ctx, "tenant", sessionID)
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// Refresh handles token refresh for tenant users.
func (s *sTenant) Refresh(ctx context.Context, req *v1.TenantRefreshReq) (*v1.TenantRefreshRes, error) {
	// 定位会话并做重放检测：已轮换的旧令牌再次出现时，会话在内部被整体吊销
	session, replayed, err := common.GetSessionByRefreshToken(ctx, req.RefreshToken)
	if err != nil {
		return nil, common.NewUnauthorizedError("会话不存在")
	}
	if replayed {
		return nil, common.NewUnauthorizedError("登录状态已失效，请重新登录")
	}
	if session == nil {
		return nil, common.NewUnauthorizedError("会话已过期或不存在")
	}
	if session.UserType != "tenant" {
		return nil, common.NewUnauthorizedError("令牌类型不匹配")
	}
	if common.IsSessionRevoked(ctx, session.Jti) {
		return nil, common.NewBusinessError(consts.CodeTokenRevoked, consts.MsgTokenRevoked)
	}

	principal, err := common.LoadTenantPrincipal(ctx, session.UserId, session.TenantId)
	if err != nil {
		return nil, err
	}
	if err = common.ValidateTenantPrincipal(principal); err != nil {
		if err == consts.ErrTenantSuspended {
			return nil, common.NewBusinessError(consts.CodeTenantSuspended, consts.MsgTenantSuspended)
		}
		return nil, common.NewUnauthorizedError(consts.MsgUnauthorized)
	}

	// 轮换令牌（新令牌内嵌会话 ID，供下次重放检测定位）
	ipAddress := g.RequestFromCtx(ctx).GetClientIp()
	deviceInfo := common.ExtractDeviceInfo(ctx)
	newRefreshToken, err := common.RotateSessionRefreshToken(ctx, session.Id, req.RefreshToken, ipAddress, deviceInfo)
	if err != nil {
		return nil, err
	}

	tokenPair, err := common.GenerateTokenPair(ctx, session.UserId, "tenant", principal.Role, session.TenantId, session.Id, session.Jti)
	if err != nil {
		return nil, err
	}

	return &v1.TenantRefreshRes{
		AccessToken:  tokenPair.AccessToken,
		RefreshToken: newRefreshToken,
		ExpiresAt:    tokenPair.ExpiresAt.Format(time.RFC3339),
	}, nil
}

// ChangePassword handles tenant user password change.
func (s *sTenant) ChangePassword(ctx context.Context, req *v1.TenantChangePasswordReq) (*v1.TenantChangePasswordRes, error) {
	userID := middleware.GetUserID(ctx)

	var user *entity.TntUsers
	err := dao.TntUsers.Ctx(ctx).
		Where("id", userID).Scan(&user)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}
	if user == nil {
		return nil, common.NewBusinessError(consts.CodeInvalidCredentials, consts.MsgInvalidCredentials)
	}

	if !crypto.VerifyPassword(req.OldPassword, user.PasswordHash) {
		return nil, common.NewBusinessError(consts.CodeOldPasswordWrong, consts.MsgOldPasswordWrong)
	}

	if err := common.ValidatePassword(req.NewPassword); err != nil {
		return nil, common.NewBusinessError(consts.CodePasswordTooWeak, consts.MsgPasswordTooWeak)
	}

	newHash, err := crypto.HashPassword(req.NewPassword)
	if err != nil {
		return nil, err
	}

	_, err = dao.TntUsers.Ctx(ctx).
		Where("id", userID).
		Data(do.TntUsers{
			PasswordHash: newHash,
		}).Update()
	if err != nil {
		return nil, err
	}

	common.RevokeAllSessions(ctx, "tenant", userID)
	return nil, nil
}

// ListSessions returns active sessions for the current tenant user.
func (s *sTenant) ListSessions(ctx context.Context, req *v1.TenantSessionListReq) (*v1.TenantSessionListRes, error) {
	userID := middleware.GetUserID(ctx)
	currentSessionID := middleware.GetSessionID(ctx)

	sessions, err := common.ListSessions(ctx, "tenant", userID)
	if err != nil {
		return nil, err
	}

	items := make([]v1.TenantSessionItem, len(sessions))
	for i, sess := range sessions {
		items[i] = v1.TenantSessionItem{
			ID:         sess.ID,
			IpAddress:  sess.IpAddress,
			DeviceInfo: sess.DeviceInfo,
			IsCurrent:  sess.ID == currentSessionID,
		}
		if sess.ExpiresAt != nil {
			items[i].ExpiresAt = sess.ExpiresAt.Format("Y-m-d H:i:s")
		}
		if sess.CreatedAt != nil {
			items[i].CreatedAt = sess.CreatedAt.Format("Y-m-d H:i:s")
		}
	}

	return &v1.TenantSessionListRes{List: items}, nil
}

// RevokeSession revokes a specific session (only own sessions).
func (s *sTenant) RevokeSession(ctx context.Context, req *v1.TenantRevokeSessionReq) (*v1.TenantRevokeSessionRes, error) {
	userID := middleware.GetUserID(ctx)

	// 查找 session 并验证归属
	sess, err := common.GetSessionByID(ctx, "tenant", req.Id)
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, common.NewNotFoundError("会话")
	}
	if sess.UserId != userID {
		return nil, common.NewForbiddenError("只能撤销自己的会话")
	}

	common.MarkSessionRevoked(ctx, sess.Jti)
	err = common.RevokeSession(ctx, "tenant", req.Id)
	if err != nil {
		return nil, err
	}
	return nil, nil
}
