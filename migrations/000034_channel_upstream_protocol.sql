-- +goose Up
-- 渠道级「上游协议」chn_channels.settings.upstream_protocol（chat / responses / dual），
-- 取代迁移 000015 引入的 chn_abilities 渠道×模型级 supports_responses / chat_via_responses
-- 两开关——两布尔实际编码同一个三态概念，收敛为渠道级枚举后由调度目录派生
-- （internal/dispatchadapter.protocolFlagsOf），relay 管线继续读派生值、零改动。
--
-- 回填 = 行为保持策略：按渠道已有能力标记推导（取最强能力）——
--   任一模型 chat_via_responses=true  → responses（逐字保留原 (T,T) 行为）
--   否则任一 supports_responses=true  → dual（保留原 (T,F) 行为）
--   全 false                           → chat（保留原 (F,F) 行为）
-- Codex（type=35）结构性 responses-only（adaptor 仅接受 Responses 模式），统一锁定
-- responses——同时修复其 flags 未设置时 responses 入站被错误转换为 chat 的潜在断链。
-- chn_abilities 两列保留不删（仅弃读）：代码回退 + Down 后旧列值原样生效，可精确还原。
UPDATE chn_channels c
SET settings = c.settings || jsonb_build_object('upstream_protocol', v.proto)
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
SET settings = settings || '{"upstream_protocol":"responses"}'::jsonb
WHERE type = 35;

-- +goose Down
-- 移除渠道级协议键即可还原：chn_abilities 两列从未被触碰，回退到旧代码后按原列值继续调度。
UPDATE chn_channels SET settings = settings - 'upstream_protocol';
