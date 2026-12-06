package v1

import "github.com/gogf/gf/v2/frame/g"

// AdminMemberGetReq 获取成员详情（管理后台）
type AdminMemberGetReq struct {
	g.Meta `path:"/members/{id}" method:"get" mime:"json" tags:"管理后台-成员" summary:"成员详情"`
	Id     int64 `json:"id" in:"path" v:"required|min:1" dc:"成员ID"`
}

// AdminMemberModelBrief 成员可用模型简要信息
type AdminMemberModelBrief struct {
	ID        int64  `json:"id"`
	ModelID   string `json:"model_id"`
	ModelName string `json:"model_name"`
	Category  string `json:"category"`
}

// AdminMemberOAuthItem 成员绑定的第三方 OAuth 账号
type AdminMemberOAuthItem struct {
	Provider         string `json:"provider"`
	ProviderUsername string `json:"provider_username"`
	Email            string `json:"email"`
	CreatedAt        string `json:"created_at"`
}

// AdminMemberGetRes 成员详情响应
type AdminMemberGetRes struct {
	ID                  int64  `json:"id"`
	TenantID            int64  `json:"tenant_id"`
	TenantName          string `json:"tenant_name"`
	TenantCode          string `json:"tenant_code"`
	TenantStatus        string `json:"tenant_status"`
	TenantWalletBalance string `json:"tenant_wallet_balance"`
	Username            string `json:"username"`
	Email               string `json:"email"`
	DisplayName         string `json:"display_name"`
	Role                string `json:"role"`
	Status              string `json:"status"`
	TotpEnabled         bool   `json:"totp_enabled"`
	LastLoginAt         string `json:"last_login_at"`
	LastLoginIP         string `json:"last_login_ip"`
	FailedAttempts      int    `json:"failed_attempts"`
	LockedUntil         string `json:"locked_until"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`

	// 成员额度（只读）
	QuotaType    string  `json:"quota_type"`
	QuotaLimit   float64 `json:"quota_limit"`
	QuotaUsed    float64 `json:"quota_used"`
	QuotaPeriod  string  `json:"quota_period"`
	QuotaResetAt string  `json:"quota_reset_at"`
	NextResetAt  string  `json:"next_reset_at"`

	// 可用模型范围（只读）：all=继承租户全部可用模型 / none=禁止所有模型 / custom=限定白名单
	ModelScopeMode string                  `json:"model_scope_mode"`
	Models         []AdminMemberModelBrief `json:"models"`

	// 第三方 OAuth 绑定
	OAuthIdentities []AdminMemberOAuthItem `json:"oauth_identities"`

	// 资源计数摘要
	ActiveApiKeyCount  int `json:"active_api_key_count"`
	TotalApiKeyCount   int `json:"total_api_key_count"`
	ActiveSessionCount int `json:"active_session_count"`
}

// AdminMemberApiKeysReq 获取成员名下 API Key 列表
type AdminMemberApiKeysReq struct {
	g.Meta   `path:"/members/{id}/api-keys" method:"get" mime:"json" tags:"管理后台-成员" summary:"成员API Key列表"`
	Id       int64  `json:"id" in:"path" v:"required|min:1" dc:"成员ID"`
	Page     int    `json:"page" in:"query" d:"1" dc:"页码"`
	PageSize int    `json:"page_size" in:"query" d:"20" dc:"每页数量"`
	Status   string `json:"status" in:"query" dc:"状态筛选：active/disabled/expired"`
}

// AdminMemberApiKeyItem 成员 API Key 列表项（严禁返回明文密钥）
type AdminMemberApiKeyItem struct {
	ID                   int64    `json:"id"`
	Name                 string   `json:"name"`
	KeyPrefix            string   `json:"key_prefix"`
	KeyType              string   `json:"key_type"`
	ProjectID            *int64   `json:"project_id"`
	ProjectName          string   `json:"project_name"`
	Scope                string   `json:"scope"`
	Status               string   `json:"status"`
	ExpiresAt            string   `json:"expires_at"`
	RateLimitQps         *int     `json:"rate_limit_qps"`
	RateLimitConcurrency *int     `json:"rate_limit_concurrency"`
	IpWhitelist          []string `json:"ip_whitelist"`
	TotalQuota           *float64 `json:"total_quota"`
	UsedQuota            float64  `json:"used_quota"`
	ModelCount           int      `json:"model_count"`
	CreatedAt            string   `json:"created_at"`
	UpdatedAt            string   `json:"updated_at"`
}

// AdminMemberApiKeysRes 成员 API Key 列表响应
type AdminMemberApiKeysRes struct {
	List     []AdminMemberApiKeyItem `json:"list"`
	Total    int                     `json:"total"`
	Page     int                     `json:"page"`
	PageSize int                     `json:"page_size"`
}

// AdminMemberApiKeyStatusReq 更新成员单个 API Key 状态（紧急禁用/启用）
type AdminMemberApiKeyStatusReq struct {
	g.Meta `path:"/members/{id}/api-keys/{key_id}/status" method:"put" mime:"json" tags:"管理后台-成员" summary:"更新成员API Key状态"`
	Id     int64  `json:"id" in:"path" v:"required|min:1" dc:"成员ID"`
	KeyId  int64  `json:"key_id" in:"path" v:"required|min:1" dc:"API Key ID"`
	Status string `json:"status" v:"required|in:active,disabled#请选择状态|仅支持 active 或 disabled" dc:"目标状态：active/disabled"`
}

// AdminMemberApiKeyStatusRes 更新成员 API Key 状态响应
type AdminMemberApiKeyStatusRes struct{}

// AdminMemberSessionsReq 获取成员活跃会话列表
type AdminMemberSessionsReq struct {
	g.Meta `path:"/members/{id}/sessions" method:"get" mime:"json" tags:"管理后台-成员" summary:"成员活跃会话列表"`
	Id     int64 `json:"id" in:"path" v:"required|min:1" dc:"成员ID"`
}

// AdminMemberSessionItem 活跃会话项
type AdminMemberSessionItem struct {
	ID         int64  `json:"id"`
	DeviceInfo string `json:"device_info"`
	IpAddress  string `json:"ip_address"`
	CreatedAt  string `json:"created_at"`
	ExpiresAt  string `json:"expires_at"`
}

// AdminMemberSessionsRes 成员活跃会话列表响应
type AdminMemberSessionsRes struct {
	List []AdminMemberSessionItem `json:"list"`
}

// AdminMemberSessionRevokeReq 吊销成员单个活跃会话
type AdminMemberSessionRevokeReq struct {
	g.Meta    `path:"/members/{id}/sessions/{session_id}" method:"delete" mime:"json" tags:"管理后台-成员" summary:"吊销成员单个会话"`
	Id        int64 `json:"id" in:"path" v:"required|min:1" dc:"成员ID"`
	SessionId int64 `json:"session_id" in:"path" v:"required|min:1" dc:"会话ID"`
}

// AdminMemberSessionRevokeRes 吊销单个会话响应
type AdminMemberSessionRevokeRes struct{}

// AdminMemberSessionsRevokeAllReq 强制下线（吊销成员全部活跃会话）
type AdminMemberSessionsRevokeAllReq struct {
	g.Meta `path:"/members/{id}/sessions" method:"delete" mime:"json" tags:"管理后台-成员" summary:"强制下线（吊销全部会话）"`
	Id     int64 `json:"id" in:"path" v:"required|min:1" dc:"成员ID"`
}

// AdminMemberSessionsRevokeAllRes 吊销全部会话响应
type AdminMemberSessionsRevokeAllRes struct{}
