-- +goose Up
-- ============================================================
-- 日志请求规格元数据 + 渠道级上游协议（合并自原 32~36 迁移的净效果，
-- 原渠道×模型能力路由 chn_abilities.capabilities 加列→改语义→删列已整体
-- 废弃，不再引入；本文件只保留两块存续变更）
--
--   A. bil_usage_logs / tsk_model_tasks / aud_request_logs 新增 request_meta
--   B. chn_channels.settings 新增渠道级 upstream_protocol 并按旧能力标记回填
-- ============================================================

-- ---- A. 请求规格元数据列（用量日志 / 任务日志 / 请求审计日志同构 JSONB）----
--
-- 记录图片/视频生成最常用的 8 个纯标量规格（resolution / size /
-- aspect_ratio / quality / count / duration / has_ref_image / has_ref_video），
-- 不含 prompt/URL/base64，管理端与租户端均可安全展示。
-- aud_request_logs 在脱敏/截断前写入，不受审计级别与 2KiB 截断影响。
-- 注：若部署启用了独立审计库（database.audit.link），需在审计库同步执行
-- aud_request_logs 的 ALTER TABLE。
ALTER TABLE bil_usage_logs ADD COLUMN IF NOT EXISTS request_meta JSONB;
COMMENT ON COLUMN bil_usage_logs.request_meta IS '请求规格元数据 JSONB（resolution/size/aspect_ratio/quality/count/duration/has_ref_image/has_ref_video）；无规格时为 NULL';

ALTER TABLE tsk_model_tasks ADD COLUMN IF NOT EXISTS request_meta JSONB;
COMMENT ON COLUMN tsk_model_tasks.request_meta IS '任务请求规格元数据 JSONB（resolution/size/aspect_ratio/quality/count/duration/has_ref_image/has_ref_video），终态有上游实际计量时覆盖更新；无规格时为 NULL';

ALTER TABLE aud_request_logs ADD COLUMN IF NOT EXISTS request_meta JSONB;
COMMENT ON COLUMN aud_request_logs.request_meta IS '请求规格元数据 JSONB（与用量/任务日志同口径，在脱敏/截断前提取，不受审计级别影响）；无规格时为 NULL';

-- ---- B. 渠道级「上游协议」chn_channels.settings.upstream_protocol ----
--
-- 枚举 chat / responses / dual，取代迁移 000015 引入的 chn_abilities
-- 渠道×模型级 supports_responses / chat_via_responses 两开关——两布尔实际
-- 编码同一个三态概念，收敛为渠道级枚举后由调度目录派生
-- （internal/dispatchadapter.protocolFlagsOf），relay 管线继续读派生值、零改动。
--
-- 回填 = 行为保持策略：按渠道已有能力标记推导（取最强能力）——
--   任一模型 chat_via_responses=true  → responses（逐字保留原 (T,T) 行为）
--   否则任一 supports_responses=true  → dual（保留原 (T,F) 行为）
--   全 false                           → chat（保留原 (F,F) 行为）
-- Codex（type=35）结构性 responses-only（adaptor 仅接受 Responses 模式），统一锁定
-- responses——同时修复其 flags 未设置时 responses 入站被错误转换为 chat 的潜在断链。
-- chn_abilities 两列保留不删（仅弃读）：Down 后旧列值原样生效，可精确还原。
UPDATE chn_channels c
SET settings = COALESCE(c.settings, '{}'::jsonb) || jsonb_build_object('upstream_protocol', v.proto)
FROM (
    SELECT a.channel_id,
           CASE WHEN bool_or(a.chat_via_responses)  THEN 'responses'
                WHEN bool_or(a.supports_responses) THEN 'dual'
                ELSE 'chat' END AS proto
    FROM chn_abilities a
    GROUP BY a.channel_id
) v
WHERE c.id = v.channel_id;
UPDATE chn_channels
SET settings = COALESCE(settings, '{}'::jsonb) || '{"upstream_protocol":"responses"}'::jsonb
WHERE type = 35;

-- +goose Down
-- ---- B 还原：移除渠道级协议键即可还原（chn_abilities 两列从未被触碰，回退到旧代码后按原列值继续调度）----
UPDATE chn_channels SET settings = settings - 'upstream_protocol';

-- ---- A 还原：删除请求规格元数据列 ----
ALTER TABLE aud_request_logs DROP COLUMN IF EXISTS request_meta;
ALTER TABLE tsk_model_tasks DROP COLUMN IF EXISTS request_meta;
ALTER TABLE bil_usage_logs DROP COLUMN IF EXISTS request_meta;
