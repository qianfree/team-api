package admin

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	do "github.com/qianfree/team-api/internal/model/do"

	"github.com/gogf/gf/v2/frame/g"
	v1 "github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/i18n"
	"github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/plugin"
)

// predefinedPermissionGroups defines all available permission points grouped by module.
var predefinedPermissionGroups = []v1.PermissionGroup{
	{
		Name:  "tenant",
		Label: "租户管理",
		Permissions: []string{
			"tenant:view", "tenant:create", "tenant:edit", "tenant:delete",
			"tenant:suspend", "tenant:close",
		},
	},
	{
		Name:  "user",
		Label: "用户管理",
		Permissions: []string{
			"user:view", "user:create", "user:edit", "user:delete",
		},
	},
	{
		Name:  "channel",
		Label: "渠道管理",
		Permissions: []string{
			"channel:view", "channel:create", "channel:edit", "channel:delete",
			"channel:test",
		},
	},
	{
		Name:  "model",
		Label: "模型管理",
		Permissions: []string{
			"model:view", "model:create", "model:edit", "model:delete",
		},
	},
	{
		Name:  "billing",
		Label: "计费管理",
		Permissions: []string{
			"billing:view", "billing:export", "billing:refund",
		},
	},
	{
		Name:  "plan",
		Label: "套餐管理",
		Permissions: []string{
			"plan:view", "plan:create", "plan:edit", "plan:delete",
		},
	},
	{
		Name:  "order",
		Label: "订单管理",
		Permissions: []string{
			"order:view", "order:refund",
		},
	},
	{
		Name:  "payment",
		Label: "支付渠道",
		Permissions: []string{
			// 渠道配置含商户密钥明文，独立于 system:* 权限点：必须显式授予才能
			// 查看/修改支付渠道，避免"能进系统设置就能拿到收款密钥"
			"payment:view", "payment:edit",
		},
	},
	{
		Name:  "audit",
		Label: "审计日志",
		Permissions: []string{
			"audit:view", "audit:export", "audit:read_sensitive", "audit:clear",
		},
	},
	{
		Name:  "ai_analysis",
		Label: "AI请求分析",
		Permissions: []string{
			"ai_analysis:view", "ai_analysis:analyze", "ai_analysis:config",
		},
	},
	{
		Name:  "ai_assistant",
		Label: "AI助手",
		Permissions: []string{
			"ai_assistant:use", "ai_assistant:config",
		},
	},
	{
		Name:  "operation",
		Label: "内容运营",
		Permissions: []string{
			"operation:view", "operation:edit",
		},
	},
	{
		Name:  "support",
		Label: "客户支持",
		Permissions: []string{
			"support:view", "support:reply", "support:edit",
		},
	},
	{
		Name:  "monitor",
		Label: "监控告警",
		Permissions: []string{
			"monitor:view", "monitor:edit",
		},
	},
	{
		Name:  "system",
		Label: "系统设置",
		Permissions: []string{
			// 注：在线自更新无权限点 —— 整个 update 域硬性限定超管（superAdminOnlyRules）
			"system:view", "system:edit", "system:plugin",
			// JS 任务插件两权分立：上传即执行，upload 默认只授超管；manage 控制启停/激活/删除
			"plugin:upload", "plugin:manage",
		},
	},
	{
		Name:  "dashboard",
		Label: "仪表盘",
		Permissions: []string{
			"dashboard:view",
		},
	},
	{
		Name:  "task",
		Label: "任务管理",
		Permissions: []string{
			"task:view", "task:edit",
		},
	},
	{
		Name:  "promo",
		Label: "优惠码管理",
		Permissions: []string{
			"promo:view", "promo:create", "promo:edit",
		},
	},
	{
		Name:  "invoice",
		Label: "发票管理",
		Permissions: []string{
			"invoice:view", "invoice:manage",
		},
	},
	{
		Name:  "member",
		Label: "成员管理",
		Permissions: []string{
			"member:view", "member:import", "member:manage", "member:model_scope",
		},
	},
	{
		Name:  "redemption",
		Label: "兑换码管理",
		Permissions: []string{
			"redemption:view", "redemption:create", "redemption:edit",
		},
	},
	{
		Name:  "file",
		Label: "文件管理",
		Permissions: []string{
			"file:view", "file:delete", "file:cleanup",
		},
	},
}

// PermissionGroups 返回全部预定义权限点分组。
// 供 middleware 的权限规则覆盖测试校验「规则引用的权限点确实存在」，
// 避免规则里的拼写错误造成接口对所有非超管角色永久 403。
func PermissionGroups() []v1.PermissionGroup {
	return predefinedPermissionGroups
}

// GetUserPermissions returns permission points and data scopes for an admin user.
func (s *sAdmin) GetUserPermissions(ctx context.Context, req *v1.AdminPermissionListReq) (*v1.AdminPermissionListRes, error) {
	// Get permission points
	var perms []struct {
		PermissionPoint string `json:"permission_point" orm:"permission_point"`
	}
	err := dao.SysAdminRolePerms.Ctx(ctx).
		Where("admin_user_id", req.Id).
		Scan(&perms)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}

	permissions := make([]string, len(perms))
	for i, p := range perms {
		permissions[i] = p.PermissionPoint
	}

	// Get data scopes
	var scopes []struct {
		ID         int64  `json:"id" orm:"id"`
		ScopeType  string `json:"scope_type" orm:"scope_type"`
		ScopeValue string `json:"scope_value" orm:"scope_value"`
	}
	err = dao.SysAdminDataScopes.Ctx(ctx).
		Where("admin_user_id", req.Id).
		Scan(&scopes)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}

	dataScopes := make([]v1.DataScopeItem, len(scopes))
	for i, sc := range scopes {
		dataScopes[i] = v1.DataScopeItem{
			ID:         sc.ID,
			ScopeType:  sc.ScopeType,
			ScopeValue: sc.ScopeValue,
		}
	}

	return &v1.AdminPermissionListRes{
		Permissions: permissions,
		DataScopes:  dataScopes,
	}, nil
}

// UpdateUserPermissions updates permission points for an admin user.
func (s *sAdmin) UpdateUserPermissions(ctx context.Context, req *v1.AdminPermissionUpdateReq) (*v1.AdminPermissionUpdateRes, error) {
	// Check if target is super_admin
	var user *struct {
		Role string `json:"role"`
	}
	err := dao.SysAdminUsers.Ctx(ctx).
		Where("id", req.Id).Scan(&user)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}
	if user == nil {
		return nil, common.NewNotFoundError("用户")
	}
	if user.Role == "super_admin" {
		return nil, common.NewBadRequestError("超级管理员无需配置权限")
	}
	if err := assertCanManageAdminUser(ctx, req.Id, user.Role); err != nil {
		return nil, err
	}

	// 特批权限与角色权限一样进有效权限的并集，因此必须走同一道 sanitize：
	// 校验权限点存在 + 去重排序 + 禁止授予自己不具备的权限。
	// 此前这里只做「权限点是否存在」的校验，一个拿到 user:edit 的账号可以给自己
	// 特批 system:plugin / billing:refund，绕开「角色管理仅超管」的全部管控。
	perms, err := sanitizeGrantedPermissions(ctx, req.Permissions)
	if err != nil {
		return nil, err
	}

	// 事务采用 ctx 传播式写法：闭包内统一使用 dao.Xxx.Ctx(ctx)，事务由 ctx 自动挂载。
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// Delete existing permissions
		_, err := dao.SysAdminRolePerms.Ctx(ctx).
			Where("admin_user_id", req.Id).
			Delete()
		if err != nil {
			return err
		}

		// Insert new permissions
		if len(perms) > 0 {
			data := make([]do.SysAdminRolePerms, len(perms))
			for i, p := range perms {
				data[i] = do.SysAdminRolePerms{
					AdminUserId:     req.Id,
					PermissionPoint: p,
				}
			}
			_, err = dao.SysAdminRolePerms.Ctx(ctx).Data(data).Insert()
			if err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	// 特批权限参与有效权限计算，变更后必须让该用户的权限缓存失效
	InvalidateUserPermCache(ctx, req.Id)

	return nil, nil
}

// tierLabels 是档位的中文标签，随元数据下发给前端，避免前端硬编码一份。
var tierLabels = map[string]string{
	TierNone:    "无",
	TierRead:    "只读",
	TierOperate: "操作",
	TierFull:    "完全",
}

// GetAllPermissions returns all predefined permission groups plus tier metadata.
//
// 同时返回权限点分组（高级模式用）与「模块 × 档位」元数据（默认配置界面用）：
// 二者是同一份数据的两个视图，由后端统一给出，避免前端复刻一份档位定义造成漂移。
//
// 已启用插件声明的分组与模块档位（PermissionProvider）一并合并下发：
// 前端零改动即可在角色配置界面看到插件模块。只合并「已启用」的插件——
// 未启用插件的路由被默认拒绝，把它的模块摆上授权界面只会造成「授了权却不生效」的困惑。
func (s *sAdmin) GetAllPermissions(ctx context.Context, _ *v1.AdminAllPermissionsReq) (*v1.AdminAllPermissionsRes, error) {
	modules := make([]v1.PermissionModuleMeta, 0, len(predefinedPermissionGroups))
	for _, grp := range predefinedPermissionGroups {
		tiers := ModuleTiers(grp.Name)
		opts := make([]v1.TierOption, 0, len(tiers))
		for _, tier := range tiers {
			opts = append(opts, v1.TierOption{
				Tier:        tier,
				Label:       i18n.T(ctx, tierLabels[tier]),
				Permissions: TierPermissions(grp.Name, tier),
			})
		}
		modules = append(modules, v1.PermissionModuleMeta{
			Module: grp.Name,
			Label:  i18n.T(ctx, grp.Label),
			Tiers:  opts,
		})
	}

	// 分组名属接口固定文案：复制后做出口翻译，不回写全局 predefinedPermissionGroups
	//（此前 groups 在无插件分组时直接别名全局切片，这里统一改为副本，顺带消除别名风险）。
	groups := make([]v1.PermissionGroup, 0, len(predefinedPermissionGroups))
	for _, grp := range predefinedPermissionGroups {
		grp.Label = i18n.T(ctx, grp.Label)
		groups = append(groups, grp)
	}
	// 插件声明的分组名属插件文案，原样透传（词典未命中时 T 自然回落原文）
	groups = append(groups, plugin.EnabledPermissionGroups()...)
	if enabledModules := plugin.EnabledPermissionModules(); len(enabledModules) > 0 {
		modules = append(modules, enabledModules...)
	}

	// 高危权限原因同样复制翻译，不改写全局 dangerousPermissions
	dangerous := make(map[string]string, len(dangerousPermissions))
	for perm, reason := range dangerousPermissions {
		dangerous[perm] = i18n.T(ctx, reason)
	}

	return &v1.AdminAllPermissionsRes{
		Groups:    groups,
		Modules:   modules,
		Dangerous: dangerous,
	}, nil
}

// HasPermission checks if an admin user has a specific permission point.
//
// 有效权限 = ∪(已启用角色的权限) ∪ 用户特批权限，详见 GetEffectivePermissions。
// 结果走 300s 双层缓存：鉴权在每个请求上都跑，此前每次一条 COUNT 查询。
//
// 签名保持不变，middleware/rbac.go 无需改动。
// super_admin 直接放行，不查表也不进缓存。
func HasPermission(ctx context.Context, userID int64, role string, permission string) bool {
	if role == "super_admin" {
		return true
	}

	perms, err := GetEffectivePermissions(ctx, userID, role)
	if err != nil {
		// 查询失败时 fail-closed：宁可误拒也不误放，鉴权失败不应静默放行
		return false
	}
	for _, p := range perms {
		if p == permission {
			return true
		}
	}
	return false
}

// GetDataScopes returns data scopes for an admin user.
// super_admin always returns "all".
//
// ⚠️ 当前无调用方：数据范围只被存储与回显，没有任何查询按它过滤，配置了也不生效。
// 写接口已随之下线（见 api/admin/v1/permission.go）。要让这个特性真正成立，
// 必须先把它接进各列表查询的 WHERE 条件，再恢复配置入口 —— 在那之前不要仅凭
// 本函数存在就认为数据范围已被强制执行。
func GetDataScopes(ctx context.Context, userID int64, role string) ([]v1.DataScopeItem, error) {
	if role == "super_admin" {
		return []v1.DataScopeItem{{ScopeType: "all"}}, nil
	}

	var scopes []struct {
		ID         int64  `json:"id" orm:"id"`
		ScopeType  string `json:"scope_type" orm:"scope_type"`
		ScopeValue string `json:"scope_value" orm:"scope_value"`
	}
	err := dao.SysAdminDataScopes.Ctx(ctx).
		Where("admin_user_id", userID).
		Scan(&scopes)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}

	result := make([]v1.DataScopeItem, len(scopes))
	for i, sc := range scopes {
		result[i] = v1.DataScopeItem{
			ID:         sc.ID,
			ScopeType:  sc.ScopeType,
			ScopeValue: sc.ScopeValue,
		}
	}
	return result, nil
}

// buildValidPermissionSet returns a set of all valid permission points.
//
// 除核心预定义分组外，合并全部【已注册】插件（PermissionProvider）声明的权限点，
// 刻意不限安装/启用状态：插件是编译期注册的，其权限点随二进制恒为「已定义」；
// 若按启用状态收缩，插件禁用/卸载后仍持有其权限点的角色会在下一次保存时被判为
// 无效权限点而无法保存。插件未启用时路由本来就被默认拒绝，保留有效性无放行风险。
func buildValidPermissionSet() map[string]bool {
	set := make(map[string]bool)
	for _, g := range predefinedPermissionGroups {
		for _, p := range g.Permissions {
			set[p] = true
		}
	}
	for _, g := range plugin.RegisteredPermissionGroups() {
		for _, p := range g.Permissions {
			set[p] = true
		}
	}
	return set
}
