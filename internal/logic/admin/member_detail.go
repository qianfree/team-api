package admin

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	v1 "github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/consts"
	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/logic/relay"
	do "github.com/qianfree/team-api/internal/model/do"
	"github.com/qianfree/team-api/internal/model/entity"
)

// GetMember returns detailed profile, quota, model scope, OAuth bindings, and resource counts for a tenant member.
func (s *sAdmin) GetMember(ctx context.Context, req *v1.AdminMemberGetReq) (*v1.AdminMemberGetRes, error) {
	var row *struct {
		Id                  int64       `json:"id"`
		TenantId            int64       `json:"tenant_id"`
		TenantName          string      `json:"tenant_name"`
		TenantCode          string      `json:"tenant_code"`
		TenantStatus        string      `json:"tenant_status"`
		TenantWalletBalance string      `json:"tenant_wallet_balance"`
		Username            string      `json:"username"`
		Email               string      `json:"email"`
		DisplayName         string      `json:"display_name"`
		Role                string      `json:"role"`
		Status              string      `json:"status"`
		TotpEnabled         bool        `json:"totp_enabled"`
		LastLoginAt         *gtime.Time `json:"last_login_at"`
		LastLoginIp         string      `json:"last_login_ip"`
		FailedAttempts      int         `json:"failed_attempts"`
		LockedUntil         *gtime.Time `json:"locked_until"`
		CreatedAt           *gtime.Time `json:"created_at"`
		UpdatedAt           *gtime.Time `json:"updated_at"`
		QuotaType           string      `json:"quota_type"`
		QuotaLimit          float64     `json:"quota_limit"`
		QuotaUsed           float64     `json:"quota_used"`
		QuotaPeriod         string      `json:"quota_period"`
		QuotaResetAt        *time.Time  `json:"quota_reset_at"`
	}

	err := dao.TntUsers.Ctx(ctx).
		LeftJoin("tnt_tenants t ON tnt_users.tenant_id = t.id").
		LeftJoin("bil_wallets w ON tnt_users.tenant_id = w.tenant_id").
		Fields("tnt_users.id, tnt_users.tenant_id, t.name as tenant_name, t.code as tenant_code, t.status as tenant_status, COALESCE(w.balance::text, '0') as tenant_wallet_balance, tnt_users.username, tnt_users.email, tnt_users.display_name, tnt_users.role, tnt_users.status, tnt_users.totp_enabled, tnt_users.last_login_at, tnt_users.last_login_ip, tnt_users.failed_attempts, tnt_users.locked_until, tnt_users.created_at, tnt_users.updated_at, tnt_users.quota_type, tnt_users.quota_limit, tnt_users.quota_used, tnt_users.quota_period, tnt_users.quota_reset_at").
		Where("tnt_users.id", req.Id).
		Scan(&row)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}
	if row == nil {
		return nil, common.NewNotFoundError("成员")
	}

	// 可用模型范围
	var scopeRows []struct {
		ModelID int64 `json:"model_id" orm:"model_id"`
	}
	err = dao.TntMemberModelScopes.Ctx(ctx).
		Where("tenant_id", row.TenantId).
		Where("user_id", row.Id).
		Scan(&scopeRows)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}

	modelScopeMode := "all"
	models := make([]v1.AdminMemberModelBrief, 0)
	if len(scopeRows) > 0 {
		posIDs := make([]int64, 0, len(scopeRows))
		for _, sr := range scopeRows {
			if sr.ModelID > 0 {
				posIDs = append(posIDs, sr.ModelID)
			}
		}
		if len(posIDs) == 0 {
			// 存在哨兵记录（model_id = -1），表示禁止所有模型
			modelScopeMode = "none"
		} else {
			modelScopeMode = "custom"
			var mdlRows []entity.MdlModels
			err = dao.MdlModels.Ctx(ctx).
				Fields("id, model_id, model_name, category").
				WhereIn("id", posIDs).
				OrderAsc("category, model_id").
				Scan(&mdlRows)
			if err = common.IgnoreScanNoRows(err); err != nil {
				return nil, err
			}
			for _, m := range mdlRows {
				models = append(models, v1.AdminMemberModelBrief{
					ID:        m.Id,
					ModelID:   m.ModelId,
					ModelName: m.ModelName,
					Category:  m.Category,
				})
			}
		}
	}

	// OAuth 绑定
	var oauthRows []entity.TntOauthIdentities
	err = dao.TntOauthIdentities.Ctx(ctx).
		Fields("provider, provider_username, email, created_at").
		Where("user_id", row.Id).
		OrderAsc("id").
		Scan(&oauthRows)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}
	oauthItems := make([]v1.AdminMemberOAuthItem, 0, len(oauthRows))
	for _, o := range oauthRows {
		createdAt := ""
		if o.CreatedAt != nil {
			createdAt = o.CreatedAt.Format("Y-m-d H:i:s")
		}
		oauthItems = append(oauthItems, v1.AdminMemberOAuthItem{
			Provider:         o.Provider,
			ProviderUsername: o.ProviderUsername,
			Email:            o.Email,
			CreatedAt:        createdAt,
		})
	}

	// API Key 统计
	totalKeyCount, err := dao.ApiKeys.Ctx(ctx).Where("user_id", row.Id).Count()
	if err != nil {
		return nil, err
	}
	activeKeyCount, err := dao.ApiKeys.Ctx(ctx).
		Where("user_id", row.Id).
		Where("status", "active").
		Where("(expires_at IS NULL OR expires_at > NOW())").
		Count()
	if err != nil {
		return nil, err
	}

	// 活跃会话统计
	activeSessionCount, err := dao.SysSessions.Ctx(ctx).
		Where("user_type", "tenant").
		Where("user_id", row.Id).
		Where("expires_at > NOW()").
		Count()
	if err != nil {
		return nil, err
	}

	quotaType := row.QuotaType
	if quotaType == "" {
		quotaType = "none"
	}

	res := &v1.AdminMemberGetRes{
		ID:                  row.Id,
		TenantID:            row.TenantId,
		TenantName:          row.TenantName,
		TenantCode:          row.TenantCode,
		TenantStatus:        row.TenantStatus,
		TenantWalletBalance: row.TenantWalletBalance,
		Username:            row.Username,
		Email:               row.Email,
		DisplayName:         row.DisplayName,
		Role:                row.Role,
		Status:              row.Status,
		TotpEnabled:         row.TotpEnabled,
		LastLoginIP:         row.LastLoginIp,
		FailedAttempts:      row.FailedAttempts,
		QuotaType:           quotaType,
		QuotaLimit:          row.QuotaLimit,
		QuotaUsed:           row.QuotaUsed,
		QuotaPeriod:         row.QuotaPeriod,
		ModelScopeMode:      modelScopeMode,
		Models:              models,
		OAuthIdentities:     oauthItems,
		ActiveApiKeyCount:   int(activeKeyCount),
		TotalApiKeyCount:    int(totalKeyCount),
		ActiveSessionCount:  int(activeSessionCount),
	}

	if row.LastLoginAt != nil {
		res.LastLoginAt = row.LastLoginAt.Format("Y-m-d H:i:s")
	}
	if row.LockedUntil != nil {
		res.LockedUntil = row.LockedUntil.Format("Y-m-d H:i:s")
	}
	if row.CreatedAt != nil {
		res.CreatedAt = row.CreatedAt.Format("Y-m-d H:i:s")
	}
	if row.UpdatedAt != nil {
		res.UpdatedAt = row.UpdatedAt.Format("Y-m-d H:i:s")
	}
	if row.QuotaResetAt != nil {
		res.QuotaResetAt = row.QuotaResetAt.Format("2006-01-02 15:04:05")
	}
	if quotaType == "periodic" && row.QuotaPeriod != "" {
		if nextReset := calcMemberNextReset(row.QuotaResetAt, row.QuotaPeriod); nextReset != nil {
			res.NextResetAt = nextReset.Format("2006-01-02 15:04:05")
		}
	}

	return res, nil
}

// ListMemberApiKeys returns a paginated list of API keys created by the specified member.
func (s *sAdmin) ListMemberApiKeys(ctx context.Context, req *v1.AdminMemberApiKeysReq) (*v1.AdminMemberApiKeysRes, error) {
	exists, err := dao.TntUsers.Ctx(ctx).Where("id", req.Id).Count()
	if err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, common.NewNotFoundError("成员")
	}

	page, pageSize := common.NormalizePagination(req.Page, req.PageSize)

	q := dao.ApiKeys.Ctx(ctx).Where("user_id", req.Id)
	switch req.Status {
	case "active":
		q = q.Where("status", "active").Where("(expires_at IS NULL OR expires_at > NOW())")
	case "disabled":
		q = q.Where("status", "disabled")
	case "expired":
		q = q.Where("(status = 'expired' OR (expires_at IS NOT NULL AND expires_at <= NOW()))")
	}

	type keyRow struct {
		Id                   int64      `json:"id"`
		Name                 string     `json:"name"`
		KeyPrefix            string     `json:"key_prefix"`
		KeyType              string     `json:"key_type"`
		ProjectId            *int64     `json:"project_id"`
		Scope                string     `json:"scope"`
		Status               string     `json:"status"`
		ExpiresAt            *time.Time `json:"expires_at"`
		RateLimitQps         *int       `json:"rate_limit_qps"`
		RateLimitConcurrency *int       `json:"rate_limit_concurrency"`
		IpWhitelist          []string   `json:"ip_whitelist"`
		TotalQuota           *float64   `json:"total_quota"`
		UsedQuota            float64    `json:"used_quota"`
		CreatedAt            *time.Time `json:"created_at"`
		UpdatedAt            *time.Time `json:"updated_at"`
	}

	var (
		rows  []keyRow
		total int
	)
	err = q.Fields("id, name, key_prefix, key_type, project_id, scope, status, expires_at, rate_limit_qps, rate_limit_concurrency, ip_whitelist, total_quota, used_quota, created_at, updated_at").
		OrderDesc("id").
		Page(page, pageSize).
		ScanAndCount(&rows, &total, false)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}

	keyIDs := make([]int64, 0, len(rows))
	projectIDSet := make(map[int64]struct{})
	for _, r := range rows {
		keyIDs = append(keyIDs, r.Id)
		if r.ProjectId != nil && *r.ProjectId > 0 {
			projectIDSet[*r.ProjectId] = struct{}{}
		}
	}

	// 批量查模型绑定数
	modelCountMap := make(map[int64]int, len(keyIDs))
	if len(keyIDs) > 0 {
		var cntRows []struct {
			ApiKeyId int64 `json:"api_key_id"`
			Cnt      int   `json:"cnt"`
		}
		if err = dao.ApiKeyModelScopes.Ctx(ctx).
			Fields("api_key_id, COUNT(*) as cnt").
			WhereIn("api_key_id", keyIDs).
			Group("api_key_id").
			Scan(&cntRows); err == nil {
			for _, c := range cntRows {
				modelCountMap[c.ApiKeyId] = c.Cnt
			}
		}
	}

	// 批量查项目名称
	projectNameMap := make(map[int64]string, len(projectIDSet))
	if len(projectIDSet) > 0 {
		projectIDs := make([]int64, 0, len(projectIDSet))
		for pid := range projectIDSet {
			projectIDs = append(projectIDs, pid)
		}
		var projects []struct {
			Id   int64  `json:"id"`
			Name string `json:"name"`
		}
		if err = dao.TntProjects.Ctx(ctx).
			Fields("id, name").
			WhereIn("id", projectIDs).
			Scan(&projects); err == nil {
			for _, p := range projects {
				projectNameMap[p.Id] = p.Name
			}
		}
	}

	now := time.Now()
	items := make([]v1.AdminMemberApiKeyItem, 0, len(rows))
	for _, r := range rows {
		effectiveStatus := r.Status
		if effectiveStatus == "active" && r.ExpiresAt != nil && !r.ExpiresAt.After(now) {
			effectiveStatus = "expired"
		}
		item := v1.AdminMemberApiKeyItem{
			ID:                   r.Id,
			Name:                 r.Name,
			KeyPrefix:            r.KeyPrefix,
			KeyType:              r.KeyType,
			ProjectID:            r.ProjectId,
			Scope:                r.Scope,
			Status:               effectiveStatus,
			RateLimitQps:         r.RateLimitQps,
			RateLimitConcurrency: r.RateLimitConcurrency,
			IpWhitelist:          r.IpWhitelist,
			TotalQuota:           r.TotalQuota,
			UsedQuota:            r.UsedQuota,
			ModelCount:           modelCountMap[r.Id],
		}
		if r.ProjectId != nil {
			item.ProjectName = projectNameMap[*r.ProjectId]
		}
		if r.ExpiresAt != nil {
			item.ExpiresAt = r.ExpiresAt.Format("2006-01-02 15:04:05")
		}
		if r.CreatedAt != nil {
			item.CreatedAt = r.CreatedAt.Format("2006-01-02 15:04:05")
		}
		if r.UpdatedAt != nil {
			item.UpdatedAt = r.UpdatedAt.Format("2006-01-02 15:04:05")
		}
		items = append(items, item)
	}

	return &v1.AdminMemberApiKeysRes{
		List:     items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// UpdateMemberApiKeyStatus toggles an API key's status (active/disabled) for a member and invalidates relay cache.
func (s *sAdmin) UpdateMemberApiKeyStatus(ctx context.Context, req *v1.AdminMemberApiKeyStatusReq) (*v1.AdminMemberApiKeyStatusRes, error) {
	var key *struct {
		Id        int64      `json:"id"`
		KeyPrefix string     `json:"key_prefix"`
		Status    string     `json:"status"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	err := dao.ApiKeys.Ctx(ctx).
		Fields("id, key_prefix, status, expires_at").
		Where("id", req.KeyId).
		Where("user_id", req.Id).
		Scan(&key)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}
	if key == nil {
		return nil, common.NewNotFoundError("API Key")
	}

	if req.Status == "active" {
		if key.Status == "expired" || (key.ExpiresAt != nil && !key.ExpiresAt.After(time.Now())) {
			return nil, common.NewBusinessError(consts.CodeBadRequest, "该 API Key 已过期，无法启用")
		}
	}

	_, err = dao.ApiKeys.Ctx(ctx).
		Where("id", req.KeyId).
		Where("user_id", req.Id).
		Data(do.ApiKeys{Status: req.Status}).
		Update()
	if err != nil {
		return nil, err
	}

	relay.InvalidateApiKey(ctx, key.KeyPrefix)
	return &v1.AdminMemberApiKeyStatusRes{}, nil
}

// ListMemberSessions returns all active tenant console sessions for the member.
func (s *sAdmin) ListMemberSessions(ctx context.Context, req *v1.AdminMemberSessionsReq) (*v1.AdminMemberSessionsRes, error) {
	exists, err := dao.TntUsers.Ctx(ctx).Where("id", req.Id).Count()
	if err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, common.NewNotFoundError("成员")
	}

	sessions, err := common.ListSessions(ctx, "tenant", req.Id)
	if err != nil {
		return nil, err
	}

	items := make([]v1.AdminMemberSessionItem, 0, len(sessions))
	for _, sess := range sessions {
		item := v1.AdminMemberSessionItem{
			ID:         sess.ID,
			DeviceInfo: sess.DeviceInfo,
			IpAddress:  sess.IpAddress,
		}
		if sess.CreatedAt != nil {
			item.CreatedAt = sess.CreatedAt.Format("Y-m-d H:i:s")
		}
		if sess.ExpiresAt != nil {
			item.ExpiresAt = sess.ExpiresAt.Format("Y-m-d H:i:s")
		}
		items = append(items, item)
	}

	return &v1.AdminMemberSessionsRes{List: items}, nil
}

// RevokeMemberSession revokes a single active session belonging to the member.
func (s *sAdmin) RevokeMemberSession(ctx context.Context, req *v1.AdminMemberSessionRevokeReq) (*v1.AdminMemberSessionRevokeRes, error) {
	var sess *entity.SysSessions
	err := dao.SysSessions.Ctx(ctx).
		Where("id", req.SessionId).
		Where("user_type", "tenant").
		Where("user_id", req.Id).
		Scan(&sess)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, common.NewNotFoundError("会话")
	}

	common.MarkSessionRevoked(ctx, sess.Jti)
	if err = common.RevokeSession(ctx, "tenant", req.SessionId); err != nil {
		return nil, err
	}
	return &v1.AdminMemberSessionRevokeRes{}, nil
}

// RevokeAllMemberSessions revokes all active sessions for the member (force logout).
func (s *sAdmin) RevokeAllMemberSessions(ctx context.Context, req *v1.AdminMemberSessionsRevokeAllReq) (*v1.AdminMemberSessionsRevokeAllRes, error) {
	exists, err := dao.TntUsers.Ctx(ctx).Where("id", req.Id).Count()
	if err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, common.NewNotFoundError("成员")
	}

	if err = common.RevokeAllSessions(ctx, "tenant", req.Id); err != nil {
		return nil, err
	}
	return &v1.AdminMemberSessionsRevokeAllRes{}, nil
}

// calcMemberNextReset computes the next UTC reset boundary for a periodic member quota.
func calcMemberNextReset(resetAt *time.Time, period string) *time.Time {
	now := time.Now().UTC()
	base := now
	if resetAt != nil {
		base = resetAt.UTC()
	}

	var next time.Time
	switch period {
	case "day":
		next = time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
		for next.Before(now) {
			next = next.AddDate(0, 0, 1)
		}
	case "week":
		weekday := int(base.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		mondayOfWeek := base.AddDate(0, 0, 1-weekday)
		next = time.Date(mondayOfWeek.Year(), mondayOfWeek.Month(), mondayOfWeek.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 7)
		for next.Before(now) {
			next = next.AddDate(0, 0, 7)
		}
	case "month":
		next = time.Date(base.Year(), base.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		for next.Before(now) {
			next = next.AddDate(0, 1, 0)
		}
	default:
		return nil
	}

	return &next
}
