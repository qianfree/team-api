-- +goose Up
-- ============================================================
-- 请求规格元数据列（用量日志 / 任务日志 / 请求审计日志同构 JSONB）
--
-- 记录图片/视频生成最常用的 8 个纯标量规格（resolution / size /
-- aspect_ratio / quality / count / duration / has_ref_image / has_ref_video），
-- 不含 prompt/URL/base64，管理端与租户端均可安全展示。
-- aud_request_logs 在脱敏/截断前写入，不受审计级别与 2KiB 截断影响。
-- 注：若部署启用了独立审计库（database.audit.link），需在审计库同步执行
-- aud_request_logs 的 ALTER TABLE。
-- ============================================================

ALTER TABLE bil_usage_logs ADD COLUMN IF NOT EXISTS request_meta JSONB;
COMMENT ON COLUMN bil_usage_logs.request_meta IS '请求规格元数据 JSONB（resolution/size/aspect_ratio/quality/count/duration/has_ref_image/has_ref_video）；无规格时为 NULL';

ALTER TABLE tsk_model_tasks ADD COLUMN IF NOT EXISTS request_meta JSONB;
COMMENT ON COLUMN tsk_model_tasks.request_meta IS '任务请求规格元数据 JSONB（resolution/size/aspect_ratio/quality/count/duration/has_ref_image/has_ref_video），终态有上游实际计量时覆盖更新；无规格时为 NULL';

ALTER TABLE aud_request_logs ADD COLUMN IF NOT EXISTS request_meta JSONB;
COMMENT ON COLUMN aud_request_logs.request_meta IS '请求规格元数据 JSONB（与用量/任务日志同口径，在脱敏/截断前提取，不受审计级别影响）；无规格时为 NULL';

-- +goose Down
ALTER TABLE aud_request_logs DROP COLUMN IF EXISTS request_meta;
ALTER TABLE tsk_model_tasks DROP COLUMN IF EXISTS request_meta;
ALTER TABLE bil_usage_logs DROP COLUMN IF EXISTS request_meta;
