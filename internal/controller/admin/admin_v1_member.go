package admin

import (
	"context"

	"github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/service"
)

func (c *ControllerV1) AdminMemberGet(ctx context.Context, req *v1.AdminMemberGetReq) (res *v1.AdminMemberGetRes, err error) {
	return service.Admin().GetMember(ctx, req)
}
func (c *ControllerV1) AdminMemberApiKeys(ctx context.Context, req *v1.AdminMemberApiKeysReq) (res *v1.AdminMemberApiKeysRes, err error) {
	return service.Admin().ListMemberApiKeys(ctx, req)
}
func (c *ControllerV1) AdminMemberApiKeyStatus(ctx context.Context, req *v1.AdminMemberApiKeyStatusReq) (res *v1.AdminMemberApiKeyStatusRes, err error) {
	return service.Admin().UpdateMemberApiKeyStatus(ctx, req)
}
func (c *ControllerV1) AdminMemberSessions(ctx context.Context, req *v1.AdminMemberSessionsReq) (res *v1.AdminMemberSessionsRes, err error) {
	return service.Admin().ListMemberSessions(ctx, req)
}
func (c *ControllerV1) AdminMemberSessionRevoke(ctx context.Context, req *v1.AdminMemberSessionRevokeReq) (res *v1.AdminMemberSessionRevokeRes, err error) {
	return service.Admin().RevokeMemberSession(ctx, req)
}
func (c *ControllerV1) AdminMemberSessionsRevokeAll(ctx context.Context, req *v1.AdminMemberSessionsRevokeAllReq) (res *v1.AdminMemberSessionsRevokeAllRes, err error) {
	return service.Admin().RevokeAllMemberSessions(ctx, req)
}
