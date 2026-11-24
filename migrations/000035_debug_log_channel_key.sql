-- +goose Up

-- 渠道多 Key 的排障缺口：调试日志此前只记 channel_id，合并渠道后 5 个分组 Key 共用一个渠道，
-- 出问题无法定位是哪个 Key 报的错（bil_usage_logs / chn_error_events 早在 000031 已加该列）。
-- 这里补齐最后一张表，让「请求 → 渠道 → Key」在调试日志里可闭环。
ALTER TABLE chn_debug_logs
    ADD COLUMN IF NOT EXISTS channel_key_id BIGINT DEFAULT 0 NOT NULL;

COMMENT ON COLUMN chn_debug_logs.channel_key_id IS
    '本次尝试实际使用的渠道 Key（chn_channel_keys.id）；0=未知（存量记录 / 该渠道无 Key 快照）';

-- 列表默认按 (channel_id, id DESC) 翻页；按 Key 筛选时走这个索引
CREATE INDEX IF NOT EXISTS idx_chn_debug_logs_channel_key
    ON chn_debug_logs (channel_id, channel_key_id, id DESC);

-- +goose Down

-- +goose StatementBegin
DROP INDEX IF EXISTS idx_chn_debug_logs_channel_key;
ALTER TABLE chn_debug_logs DROP COLUMN IF EXISTS channel_key_id;
-- +goose StatementEnd
