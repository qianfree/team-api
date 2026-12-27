package admin

import (
	"context"
	"strings"

	v1 "github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/logic/common"
)

// imageFileSQLCond 匹配图片文件：MIME 为 image/*，或存量记录 MIME 缺失/为 application/octet-stream 但文件名扩展名为常见图片格式。
// 所有列均使用 COALESCE，保证在 PostgreSQL 中恒为 TRUE/FALSE（不会产生 NULL 导致 NOT 漏行）。
const imageFileSQLCond = "(COALESCE(mime_type,'') LIKE 'image/%' OR (" +
	"COALESCE(mime_type,'') IN ('', 'application/octet-stream') AND (" +
	"COALESCE(LOWER(original_name),'') LIKE '%.png' OR COALESCE(LOWER(original_name),'') LIKE '%.jpg' OR " +
	"COALESCE(LOWER(original_name),'') LIKE '%.jpeg' OR COALESCE(LOWER(original_name),'') LIKE '%.gif' OR " +
	"COALESCE(LOWER(original_name),'') LIKE '%.webp' OR COALESCE(LOWER(original_name),'') LIKE '%.bmp' OR " +
	"COALESCE(LOWER(original_name),'') LIKE '%.svg' OR COALESCE(LOWER(original_name),'') LIKE '%.ico' OR " +
	"COALESCE(LOWER(original_name),'') LIKE '%.avif' OR COALESCE(LOWER(original_name),'') LIKE '%.heic' OR " +
	"COALESCE(LOWER(original_name),'') LIKE '%.heif')))"

// deriveFileCategory 由存储路径、原始文件名与 MIME 类型推导文件分类：export / image / other。
func deriveFileCategory(storagePath, originalName, mimeType string) string {
	if strings.HasPrefix(storagePath, "exports/") {
		return "export"
	}
	if strings.HasPrefix(common.NormalizeContentType(mimeType, originalName), "image/") {
		return "image"
	}
	return "other"
}

// adminFileService 从数据库配置构造 FileService。
//
// 对象存储未配置时，NewFileServiceFromConfig 自动降级到本地磁盘 provider，
// 因此本函数几乎不返回 error；仅当存储 provider 构造本身失败（如本地目录不可写、
// OSS 配置畸形）时返回错误。local 模式下 GetDownloadURL 返回应用层 serve URL，
// FileDownload/FileDelete 自动适配，无需调用方分支。
func adminFileService(ctx context.Context) (*common.FileService, error) {
	svc, err := common.NewFileServiceFromConfig(ctx)
	if err != nil {
		return nil, common.NewBadRequestError("存储初始化失败，请检查系统设置中的存储配置")
	}
	return svc, nil
}

// FileList 文件列表（分页 + 筛选）。
func (s *sAdmin) FileList(ctx context.Context, req *v1.FileListReq) (*v1.FileListRes, error) {
	page, pageSize := common.NormalizePagination(req.Page, req.PageSize)

	query := dao.FilFiles.Ctx(ctx)
	if req.TenantId > 0 {
		query = query.Where("tenant_id", req.TenantId)
	}
	if req.UserId > 0 {
		query = query.Where("user_id", req.UserId)
	}
	if req.Provider != "" {
		query = query.Where("storage_provider", req.Provider)
	}
	switch req.Category {
	case "export":
		query = query.Where("storage_path LIKE ?", "exports/%")
	case "image":
		query = query.Where(imageFileSQLCond).Where("storage_path NOT LIKE ?", "exports/%")
	case "other":
		query = query.Where("NOT "+imageFileSQLCond).Where("storage_path NOT LIKE ?", "exports/%")
	}
	if req.Keyword != "" {
		kw := common.IlikePattern(strings.TrimSpace(req.Keyword))
		query = query.Where("(original_name ILIKE ? OR storage_path ILIKE ?)", kw, kw)
	}
	if req.StartDate != "" {
		query = query.Where("created_at >= ?", req.StartDate+" 00:00:00")
	}
	if req.EndDate != "" {
		query = query.Where("created_at <= ?", req.EndDate+" 23:59:59")
	}

	var total int
	rows := make([]*v1.FileItem, 0)
	err := query.OrderDesc("created_at").
		Page(page, pageSize).
		ScanAndCount(&rows, &total, false)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		r.MimeType = common.NormalizeContentType(r.MimeType, r.OriginalName)
		r.Category = deriveFileCategory(r.StoragePath, r.OriginalName, r.MimeType)
	}

	return &v1.FileListRes{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

// FileStats 存储占用统计（KPI）。
func (s *sAdmin) FileStats(ctx context.Context, req *v1.FileStatsReq) (*v1.FileStatsRes, error) {
	res := &v1.FileStatsRes{
		ByProvider: make([]v1.FileProviderStat, 0),
		ByCategory: make([]v1.FileCategoryStat, 0),
		TopTenants: make([]v1.FileTenantStat, 0),
	}

	// 总量
	var totals struct {
		Count int64 `json:"count"`
		Bytes int64 `json:"bytes"`
	}
	if err := dao.FilFiles.Ctx(ctx).
		Fields("COUNT(*) AS count, COALESCE(SUM(size),0) AS bytes").
		Scan(&totals); err != nil {
		return nil, err
	}
	res.TotalCount = totals.Count
	res.TotalBytes = totals.Bytes

	// 按供应商
	if err := dao.FilFiles.Ctx(ctx).
		Fields("storage_provider AS provider, COUNT(*) AS count, COALESCE(SUM(size),0) AS bytes").
		Group("storage_provider").
		Scan(&res.ByProvider); err != nil {
		return nil, err
	}

	// 按分类（export / image / other）
	for _, cat := range []string{"export", "image", "other"} {
		count, bytes, err := s.fileCategoryStat(ctx, cat)
		if err != nil {
			return nil, err
		}
		res.ByCategory = append(res.ByCategory, v1.FileCategoryStat{Category: cat, Count: count, Bytes: bytes})
	}

	// Top 租户占用
	topN := req.TopN
	if topN <= 0 {
		topN = 10
	}
	if err := dao.FilFiles.Ctx(ctx).
		Fields("tenant_id, COUNT(*) AS count, COALESCE(SUM(size),0) AS bytes").
		Group("tenant_id").
		Order("bytes DESC").
		Limit(topN).
		Scan(&res.TopTenants); err != nil {
		return nil, err
	}

	return res, nil
}

// fileCategoryStat 统计单个分类的文件数与字节数。
func (s *sAdmin) fileCategoryStat(ctx context.Context, category string) (int64, int64, error) {
	m := dao.FilFiles.Ctx(ctx)
	switch category {
	case "export":
		m = m.Where("storage_path LIKE ?", "exports/%")
	case "image":
		m = m.Where(imageFileSQLCond).Where("storage_path NOT LIKE ?", "exports/%")
	default: // other
		m = m.Where("NOT "+imageFileSQLCond).Where("storage_path NOT LIKE ?", "exports/%")
	}
	var r struct {
		Count int64 `json:"count"`
		Bytes int64 `json:"bytes"`
	}
	if err := m.Fields("COUNT(*) AS count, COALESCE(SUM(size),0) AS bytes").Scan(&r); err != nil {
		return 0, 0, err
	}
	return r.Count, r.Bytes, nil
}

// FileDownload 生成临时预览下载链接。
func (s *sAdmin) FileDownload(ctx context.Context, req *v1.FileDownloadReq) (*v1.FileDownloadRes, error) {
	count, err := dao.FilFiles.Ctx(ctx).Where("id", req.Id).Count()
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, common.NewNotFoundError("文件")
	}

	svc, err := adminFileService(ctx)
	if err != nil {
		return nil, err
	}
	var url string
	if req.Variant == "thumb" {
		url, err = svc.GetThumbnailURL(ctx, req.Id, req.Width, 0)
	} else {
		url, err = svc.GetDownloadURL(ctx, req.Id, 0)
	}
	if err != nil {
		return nil, err
	}
	return &v1.FileDownloadRes{Url: url}, nil
}

// FileDelete 删除单个文件（存储对象 + 记录）。
func (s *sAdmin) FileDelete(ctx context.Context, req *v1.FileDeleteReq) (*v1.FileDeleteRes, error) {
	count, err := dao.FilFiles.Ctx(ctx).Where("id", req.Id).Count()
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, common.NewNotFoundError("文件")
	}

	svc, err := adminFileService(ctx)
	if err != nil {
		return nil, err
	}
	if err := svc.Delete(ctx, req.Id, 0); err != nil {
		return nil, err
	}
	return &v1.FileDeleteRes{}, nil
}

// FileCleanup 手动触发一次保留期清理（导出 + 图片 + JS 插件产物）。
func (s *sAdmin) FileCleanup(ctx context.Context, req *v1.FileCleanupReq) (*v1.FileCleanupRes, error) {
	result, err := RunFileRetentionNow(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.FileCleanupRes{
		ExportsDeleted:   result.ExportsDeleted,
		ImagesDeleted:    result.ImagesDeleted,
		ArtifactsDeleted: result.ArtifactsDeleted,
	}, nil
}
