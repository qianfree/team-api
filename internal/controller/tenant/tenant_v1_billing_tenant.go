package tenant

import (
	"context"

	"github.com/qianfree/team-api/api/tenant/v1"
	"github.com/qianfree/team-api/internal/service"
)

func (c *ControllerV1) TenantUsageLogs(ctx context.Context, req *v1.TenantUsageLogsReq) (res *v1.TenantUsageLogsRes, err error) {
	return service.Tenant().UsageLogs(ctx, req)
}
func (c *ControllerV1) TenantUsageLogsExport(ctx context.Context, req *v1.TenantUsageLogsExportReq) (res *v1.TenantUsageLogsExportRes, err error) {
	return service.Tenant().ExportUsageLogs(ctx, req)
}
func (c *ControllerV1) TenantUsageLogsSummary(ctx context.Context, req *v1.TenantUsageLogsSummaryReq) (res *v1.TenantUsageLogsSummaryRes, err error) {
	return service.Tenant().UsageLogsSummary(ctx, req)
}
func (c *ControllerV1) TenantUsageLogDetail(ctx context.Context, req *v1.TenantUsageLogDetailReq) (res *v1.TenantUsageLogDetailRes, err error) {
	return service.Tenant().UsageLogDetail(ctx, req)
}
func (c *ControllerV1) TenantUsageLogsExportTaskCreate(ctx context.Context, req *v1.TenantUsageLogsExportTaskCreateReq) (res *v1.TenantUsageLogsExportTaskCreateRes, err error) {
	return service.Tenant().CreateUsageLogExportTask(ctx, req)
}
func (c *ControllerV1) TenantUsageLogsExportTaskList(ctx context.Context, req *v1.TenantUsageLogsExportTaskListReq) (res *v1.TenantUsageLogsExportTaskListRes, err error) {
	return service.Tenant().ListUsageLogExportTasks(ctx, req)
}
func (c *ControllerV1) TenantUsageLogsExportTaskCancel(ctx context.Context, req *v1.TenantUsageLogsExportTaskCancelReq) (res *v1.TenantUsageLogsExportTaskCancelRes, err error) {
	return service.Tenant().CancelUsageLogExportTask(ctx, req)
}
func (c *ControllerV1) TenantUsageLogsExportTaskDownload(ctx context.Context, req *v1.TenantUsageLogsExportTaskDownloadReq) (res *v1.TenantUsageLogsExportTaskDownloadRes, err error) {
	return service.Tenant().DownloadUsageLogExportTask(ctx, req)
}
