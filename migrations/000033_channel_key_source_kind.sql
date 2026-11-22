-- +goose Up

-- Key 来源标记（A 稿 §3.4.8）：同一平台模型可能由官方分组与逆向分组同时供应，
-- 运营排障时一眼看出主备关系与质量预期，不用回看 Key 名。仅展示与筛选，不参与调度。
ALTER TABLE chn_channel_keys
    ADD COLUMN IF NOT EXISTS source_kind VARCHAR(20) DEFAULT 'unknown' NOT NULL;
COMMENT ON COLUMN chn_channel_keys.source_kind IS
    'Key 来源：official=官方直连 reverse=逆向/第三方聚合 unknown=未标注。仅展示与筛选，不参与调度';

-- +goose Down

ALTER TABLE chn_channel_keys DROP COLUMN IF EXISTS source_kind;
