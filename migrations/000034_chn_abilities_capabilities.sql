-- +goose Up
-- ============================================================
--   chn_abilities 新增 capabilities：渠道×模型级规格能力声明
-- ============================================================
--
-- 同一平台模型在不同渠道仅支持能力子集（分辨率档位 / 时长区间 / 宽高比 /
-- 音频 / 参考素材角色及组合约束 profiles）。调度引擎（relaykit/dispatch）
-- 在 buildCandidates 阶段按请求规格对候选渠道做硬过滤，本列为声明数据源。
-- 语义：NULL 或 {} 表示不限制（向后兼容，存量渠道零迁移）；任一维度字段
-- 缺省 = 该维度不限制。结构定义见 relaykit/dispatch/capabilities.go。
-- 不建索引：调度目录为内存全量快照（5s 刷新 + pub/sub 失效），热路径不查 DB。
ALTER TABLE chn_abilities ADD COLUMN IF NOT EXISTS capabilities JSONB NULL;
COMMENT ON COLUMN chn_abilities.capabilities IS '渠道×模型级规格能力声明 JSONB（resolutions/min_duration/max_duration/smart_duration/aspect_ratios/support_audio/support_references/reference_roles/max_ref_*/profiles）；NULL 或 {} 表示不限制';

-- +goose Down
ALTER TABLE chn_abilities DROP COLUMN IF EXISTS capabilities;
