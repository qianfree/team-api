-- +goose Up
-- ============================================================
--   bil_usage_logs 新增 usage_detail JSONB（用量明细三明治文档）
--   改造背景见《docs/大模型Usage用量字段调研-2026年12月.md》与
--   《docs/用量JSON字段改造开发计划.md》：三协议 usage 字段持续膨胀
--   （缓存写入 TTL 分桶、模态细分、工具按次），标量列每接一个新字段
--   都要加列+迁移；本列承载完整用量明细，标量列保留作索引与聚合。
-- ============================================================
--
-- 文档结构（v=1）：
--   {
--     "v": 1,
--     "semantic": "anthropic|openai|gemini",     -- 快照方言语义（决定口径规则）
--     "source": "claude_messages|oai_chat|...",   -- 快照来源端点
--     "estimated": false,                          -- 含估算成分（流中断补全等）
--     "normalized": { ... },                       -- 归一层：现行计费引擎口径
--       （含缓存总输入 prompt_tokens、cache_included_in_prompt 口径标志、
--         prompt_tokens_details 双桶 TTL/模态细分、tools 按次、facts 非 token 计量）
--     "snapshot": { ... },                         -- 上游原生方言快照（对账真相源）
--       （openai_usage / claude_usage / gemini_usage_metadata 三选一）
--     "raw": { ... }                               -- 上游 usage JSON 原样（8KB 截断保护）
--   }
--
-- 第一阶段（对账双轨）快照只写不读：nightly 对账 cron 从 snapshot 重算费用
-- 与标量列/actual_cost 比对；对账稳定后结算入口再切换到快照解码。
ALTER TABLE bil_usage_logs ADD COLUMN IF NOT EXISTS usage_detail JSONB;
COMMENT ON COLUMN bil_usage_logs.usage_detail IS '用量明细三明治 JSONB：normalized 归一层（计费口径）+ snapshot 上游方言快照（对账真相）+ raw 原文（截断）；无可用用量明细时为 NULL';

-- +goose Down
ALTER TABLE bil_usage_logs DROP COLUMN IF EXISTS usage_detail;
