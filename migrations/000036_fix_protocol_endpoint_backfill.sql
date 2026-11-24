-- +goose Up

-- 修复迁移 000034 规则 6c（P2a 收编派生）未生效的缺陷。
--
-- 原因：000034 的 6c 对 settings 用单次 jsonb_set 写两级路径
--   '{protocol_endpoints,responses}'
-- 而这些渠道的 settings 中父键 protocol_endpoints 不存在。PostgreSQL 的 jsonb_set
-- 只能创建路径的最后一级，中间层缺失时整个调用静默返回原值（不报错）——该规则自始至终
-- 是 no-op，被收编渠道至今未拿到 responses 端点。
--
-- 后果：这些渠道未「启用新裁决链」（default_protocol 与 protocol_endpoints 均空），
-- responses 入站直连完全依赖旧标志位臂（UseResponsesAPI / UpstreamSpeaksResponses），
-- 一旦按 P2b 删码将静默降级为转 chat（带 previous_response_id 的请求直接报错）。
--
-- 修复：先建父键再建子键。只补端点、不写 default_protocol——
--   进新链后 responses 入站由裁决①（native_protocols ∋ responses + 端点已配，6a 已派生）承接，
--   等价替换旧臂；chat 入站因 MainProtocolKey 为空仍交回存量逻辑，行为与修复前完全一致。
-- 仅在 responses 端点缺失时写入，不覆盖运营已显式配置的端点（幂等，可重复执行）。
UPDATE chn_channels
   SET settings = jsonb_set(
         jsonb_set(COALESCE(settings, '{}'::jsonb), '{protocol_endpoints}', '{}'::jsonb, true),
         '{protocol_endpoints,responses}',
         '{"mode":"default","auth":"bearer"}'::jsonb, true)
 WHERE EXISTS (SELECT 1 FROM chn_abilities a
                WHERE a.channel_id = chn_channels.id
                  AND (a.supports_responses OR a.chat_via_responses))
   AND NOT jsonb_exists(coalesce(settings->'protocol_endpoints', '{}'::jsonb), 'responses');

-- +goose Down

-- +goose StatementBegin
-- 只回滚本次补写的 responses 端点；已由运营显式编辑过的端点无从区分，随本规则一并移除
--（回滚后这些渠道回到「仅靠旧标志位臂」的状态——P2b 删码前该状态可用，删码后不可用）。
UPDATE chn_channels
   SET settings = settings #- '{protocol_endpoints,responses}'::text[]
 WHERE EXISTS (SELECT 1 FROM chn_abilities a
                WHERE a.channel_id = chn_channels.id
                  AND (a.supports_responses OR a.chat_via_responses));
-- +goose StatementEnd
