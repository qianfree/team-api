-- +goose Up

-- 渠道模型级协议二期（A 稿 §3.1 二期部分 + §3.3.7 收编「派生」步）：
--   1) chn_abilities 模型级协议：upstream_protocol（主协议/转换目标）+ native_protocols（可原生直连集合）
--   2) 存量 41/42：default_protocol + 完整端点映射（迁入新裁决链，multinative 退役前置）
--   3) supports_responses / chat_via_responses 收编（P2a 派生，范围全部渠道类型）

-- 1) 模型级协议（P2 裁决链数据层）
ALTER TABLE chn_abilities
    ADD COLUMN IF NOT EXISTS upstream_protocol VARCHAR(20) DEFAULT '' NOT NULL,
    ADD COLUMN IF NOT EXISTS native_protocols  JSONB DEFAULT '[]'::jsonb NOT NULL;

COMMENT ON COLUMN chn_abilities.upstream_protocol IS
    '模型主协议（转换目标）：空=继承渠道 default_protocol；openai_chat/claude_messages/gemini/responses';
COMMENT ON COLUMN chn_abilities.native_protocols IS
    '模型额外支持的原生协议集合（JSONB 数组，openai_chat/claude_messages/gemini/responses）；入站协议命中且端点已配则同协议直连，否则转主协议。空数组=仅主协议';

-- 2) 存量 41/42：默认协议 + 完整端点映射（含鉴权）。迁移后即在新裁决链上运行
--    （「default_protocol/protocol_endpoints 任一非空=已启用新配置」为惰性边界判据）
UPDATE chn_channels
   SET settings = jsonb_set(
         jsonb_set(COALESCE(settings, '{}'::jsonb),
                   '{default_protocol}', '"openai_chat"'),
         '{protocol_endpoints}',
         '{"openai_chat":{"mode":"default","auth":"bearer"},
           "responses":{"mode":"default","auth":"bearer"}}'::jsonb)
 WHERE type IN (41, 42);

-- 3) supports_responses / chat_via_responses 收编（§3.3.7 第一步「派生」，P2a）：
--    3a) responses 入站直连 → native_protocols（范围：全部渠道类型，两布尔对任意渠道可配）
UPDATE chn_abilities
   SET native_protocols = '["responses"]'::jsonb
 WHERE (supports_responses OR chat_via_responses)
   AND jsonb_array_length(COALESCE(native_protocols, '[]'::jsonb)) = 0;
--    3b) chat 入站桥 responses → upstream_protocol
UPDATE chn_abilities
   SET upstream_protocol = 'responses'
 WHERE chat_via_responses
   AND upstream_protocol = '';
--    3c) 被收编渠道必须同时拿到 responses 端点，否则裁决链第④步会把它们排除出候选
--        （流量直接无候选——收编最容易踩的坑，A 稿 §3.3.7）
UPDATE chn_channels c
   SET settings = jsonb_set(COALESCE(c.settings, '{}'::jsonb),
                            '{protocol_endpoints,responses}',
                            '{"mode":"default","auth":"bearer"}'::jsonb)
 WHERE EXISTS (SELECT 1 FROM chn_abilities a
                WHERE a.channel_id = c.id
                  AND (a.supports_responses OR a.chat_via_responses));

-- +goose Down

-- +goose StatementBegin
-- Down 说明：行为字段回滚后，代码若未删（P2a 阶段）会经「取或回落」继续生效，
-- 行为可还原；P2b（删列删码）后本 Down 不可用。
ALTER TABLE chn_abilities
    DROP COLUMN IF EXISTS upstream_protocol,
    DROP COLUMN IF EXISTS native_protocols;
UPDATE chn_channels
   SET settings = settings - 'default_protocol' - 'protocol_endpoints'
 WHERE type IN (41, 42);
UPDATE chn_channels
   SET settings = settings #- '{protocol_endpoints,responses}'::text[];
-- +goose StatementEnd
