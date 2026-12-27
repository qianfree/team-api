-- +goose Up
-- ============================================================
--   bil_usage_logs 新增 usage JSONB（统一精简用量明细文档）
--   后续新增用量维度（新模态、新 TTL 档、新观测字段、非 token 计量）
--   一律写入本列，避免标量列持续膨胀。
-- ============================================================
--
-- 文档结构（v=1）：
--   {
--     "v": 1,
--     "semantic": "anthropic|openai|gemini",     -- 上游方言语义（决定口径规则）
--     "source": "claude_messages|oai_chat|...",  -- 来源端点
--     "estimated": false,                        -- 含估算成分（流中断补全等，omitempty）
--     "input": {
--       "tokens": 12000,                         -- 总输入（含缓存与 Gemini tool_loop，恒输出）
--       "uncached": 5000,                        -- 不含缓存的纯输入（恒输出，下限 0）
--       "cache_read": 4000,                      -- 缓存读取（恒输出）
--       "cache_write": {                         -- 写入明细（无写入省略，保留 4 桶 TTL）
--         "total": 3000,
--         "ttl_5m": 0, "ttl_30m": 2000, "ttl_1h": 0, "ttl_12h": 1000
--       },
--       "tool_loop": 512,                        -- Gemini toolUsePromptTokenCount（>0 输出）
--       "modalities": { "text": 8000 },          -- 输入模态细分（开放枚举）
--       "cached_modalities": { "text": 4000 }    -- 缓存命中模态细分
--     },
--     "output": {
--       "tokens": 65,                            -- 总输出（含推理，恒输出）
--       "reasoning": 0,                          -- 推理/思考 token（>0 输出）
--       "modalities": { "text": 65 }             -- 输出模态细分（开放枚举）
--     },
--     "tools": { "web_search": 3 },              -- 服务端工具调用次数（费用在 tool_surcharge_cost
--                                               -- 列与 billing_snapshot.tool_surcharges，不入此文档）
--     "facts": { "audio_seconds": 12.5 },        -- 非 token 旁路计量
--     "meta": { "service_tier": "flex" }         -- 观测型扩展字段
--   }
--
-- 内存态 common.Usage.Dialect 侧车保持独立，继续服务在线跨协议转换。
ALTER TABLE bil_usage_logs ADD COLUMN IF NOT EXISTS usage JSONB;
COMMENT ON COLUMN bil_usage_logs.usage IS '统一精简用量明细 JSONB：input{tokens,uncached,cache_read,cache_write,tool_loop,modalities} + output{tokens,reasoning,modalities} + tools + facts + meta；无可用用量明细时为 NULL';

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
ALTER TABLE bil_usage_logs DROP COLUMN IF EXISTS usage;
