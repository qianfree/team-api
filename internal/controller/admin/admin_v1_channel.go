package admin

import (
	"context"

	"github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/service"
)

func (c *ControllerV1) ChannelList(ctx context.Context, req *v1.ChannelListReq) (res *v1.ChannelListRes, err error) {
	return service.Admin().ListChannels(ctx, req)
}
func (c *ControllerV1) ChannelCreate(ctx context.Context, req *v1.ChannelCreateReq) (res *v1.ChannelCreateRes, err error) {
	return service.Admin().CreateChannel(ctx, req)
}
func (c *ControllerV1) ChannelUpdate(ctx context.Context, req *v1.ChannelUpdateReq) (res *v1.ChannelUpdateRes, err error) {
	return service.Admin().UpdateChannel(ctx, req)
}
func (c *ControllerV1) ChannelDelete(ctx context.Context, req *v1.ChannelDeleteReq) (res *v1.ChannelDeleteRes, err error) {
	return service.Admin().DeleteChannel(ctx, req)
}
func (c *ControllerV1) ChannelDetail(ctx context.Context, req *v1.ChannelDetailReq) (res *v1.ChannelDetailRes, err error) {
	return service.Admin().GetChannelDetail(ctx, req)
}
func (c *ControllerV1) ChannelKeyCreate(ctx context.Context, req *v1.ChannelKeyCreateReq) (res *v1.ChannelKeyCreateRes, err error) {
	return service.Admin().AddChannelKey(ctx, req)
}
func (c *ControllerV1) ChannelKeyDelete(ctx context.Context, req *v1.ChannelKeyDeleteReq) (res *v1.ChannelKeyDeleteRes, err error) {
	return service.Admin().DeleteChannelKey(ctx, req)
}
func (c *ControllerV1) ChannelAbilityBatch(ctx context.Context, req *v1.ChannelAbilityBatchReq) (res *v1.ChannelAbilityBatchRes, err error) {
	return service.Admin().SetChannelAbilities(ctx, req)
}
func (c *ControllerV1) ProviderDefaultURL(ctx context.Context, req *v1.ProviderDefaultURLReq) (res *v1.ProviderDefaultURLRes, err error) {
	return service.Admin().GetProviderDefaultURLs(ctx, req)
}
func (c *ControllerV1) ChannelKeyList(ctx context.Context, req *v1.ChannelKeyListReq) (res *v1.ChannelKeyListRes, err error) {
	return service.Admin().GetChannelKeys(ctx, req)
}
func (c *ControllerV1) ChannelAbilitiesGet(ctx context.Context, req *v1.ChannelAbilitiesGetReq) (res *v1.ChannelAbilitiesGetRes, err error) {
	return service.Admin().GetChannelAbilities(ctx, req)
}
func (c *ControllerV1) ChannelHealthTrend(ctx context.Context, req *v1.ChannelHealthTrendReq) (res *v1.ChannelHealthTrendRes, err error) {
	return service.Admin().GetChannelHealthTrend(ctx, req)
}
func (c *ControllerV1) ChannelExport(ctx context.Context, req *v1.ChannelExportReq) (res *v1.ChannelExportRes, err error) {
	return service.Admin().ExportChannels(ctx, req)
}
func (c *ControllerV1) ChannelClone(ctx context.Context, req *v1.ChannelCloneReq) (res *v1.ChannelCloneRes, err error) {
	return service.Admin().CloneChannel(ctx, req)
}
func (c *ControllerV1) ChannelResetHealth(ctx context.Context, req *v1.ChannelResetHealthReq) (res *v1.ChannelResetHealthRes, err error) {
	return service.Admin().ResetChannelHealth(ctx, req)
}
func (c *ControllerV1) ChannelOptions(ctx context.Context, req *v1.ChannelOptionsReq) (res *v1.ChannelOptionsRes, err error) {
	return service.Admin().ListChannelOptions(ctx, req)
}
func (c *ControllerV1) ChannelKeyUpdate(ctx context.Context, req *v1.ChannelKeyUpdateReq) (res *v1.ChannelKeyUpdateRes, err error) {
	return service.Admin().UpdateChannelKey(ctx, req)
}
func (c *ControllerV1) ChannelKeyModelsSet(ctx context.Context, req *v1.ChannelKeyModelsSetReq) (res *v1.ChannelKeyModelsSetRes, err error) {
	return service.Admin().SetChannelKeyModels(ctx, req)
}
func (c *ControllerV1) ChannelKeyModelsGet(ctx context.Context, req *v1.ChannelKeyModelsGetReq) (res *v1.ChannelKeyModelsGetRes, err error) {
	return service.Admin().GetChannelKeyModels(ctx, req)
}
func (c *ControllerV1) ChannelKeyModelDelete(ctx context.Context, req *v1.ChannelKeyModelDeleteReq) (res *v1.ChannelKeyModelDeleteRes, err error) {
	return service.Admin().DeleteChannelKeyModel(ctx, req)
}
func (c *ControllerV1) ChannelModelMerge(ctx context.Context, req *v1.ChannelModelMergeReq) (res *v1.ChannelModelMergeRes, err error) {
	return service.Admin().MergeChannelModels(ctx, req)
}
func (c *ControllerV1) ChannelProbeModels(ctx context.Context, req *v1.ChannelProbeModelsReq) (res *v1.ChannelProbeModelsRes, err error) {
	return service.Admin().ProbeUpstreamModels(ctx, req)
}
func (c *ControllerV1) ChannelModelProtocolsSet(ctx context.Context, req *v1.ChannelModelProtocolsSetReq) (res *v1.ChannelModelProtocolsSetRes, err error) {
	return service.Admin().ChannelModelProtocolsSet(ctx, req)
}
func (c *ControllerV1) ChannelProtocolsGet(ctx context.Context, req *v1.ChannelProtocolsGetReq) (res *v1.ChannelProtocolsGetRes, err error) {
	return service.Admin().ChannelProtocolsGet(ctx, req)
}
func (c *ControllerV1) ChannelProtocolsSet(ctx context.Context, req *v1.ChannelProtocolsSetReq) (res *v1.ChannelProtocolsSetRes, err error) {
	return service.Admin().ChannelProtocolsSet(ctx, req)
}
func (c *ControllerV1) ChannelEndpointProbe(ctx context.Context, req *v1.ChannelEndpointProbeReq) (res *v1.ChannelEndpointProbeRes, err error) {
	return service.Admin().ChannelEndpointProbe(ctx, req)
}
func (c *ControllerV1) ChannelKeyTrend(ctx context.Context, req *v1.ChannelKeyTrendReq) (res *v1.ChannelKeyTrendRes, err error) {
	return service.Admin().GetChannelKeyTrend(ctx, req)
}
