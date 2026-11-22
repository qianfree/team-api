-- +goose Up

-- 任务链路凭证归一（《渠道多Key一期执行计划》M2）：
-- 任务受理时持久化调度选中的渠道 Key，轮询与产物下载按它取凭证。
-- 多 Key 渠道下不同分组 Key 互相看不到对方的任务——提交用 Key A、轮询用 Key B
-- 会 404「任务不存在」并误判失败；0=未知（存量任务，回退主 Key）。
ALTER TABLE tsk_model_tasks
    ADD COLUMN IF NOT EXISTS channel_key_id BIGINT DEFAULT 0 NOT NULL;
COMMENT ON COLUMN tsk_model_tasks.channel_key_id IS
    '提交时调度选中的渠道 Key（chn_channel_keys.id）；轮询/产物下载按它取凭证，避免多 Key 分组错配；0=未知（存量，回退主 Key）';

-- +goose Down

ALTER TABLE tsk_model_tasks DROP COLUMN IF EXISTS channel_key_id;
