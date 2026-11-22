-- +goose Up

-- 渠道多 Key 一期（《渠道供应商化重构方案-A讨论稿》多 Key 子集，协议层改动在二期单独迁移）：
--   1) 解除「一渠道一 Key」唯一索引封印
--   2) Key 选取优先级
--   3) Key×模型绑定表（调度过滤的事实层）
--   4) 凭证级归因列（错误事件 / 用量日志）
--   5) 自动禁用后的自动恢复状态列（S4c，代码随后跟上）

-- 1) 解除「一渠道一 Key」封印：唯一索引换普通组合索引
--    （多 Key 的调度过滤由 chn_channel_key_models 承担，无记录的 Key 视为服务渠道全部模型）
DROP INDEX IF EXISTS uk_chn_channel_keys_channel_id;
CREATE INDEX IF NOT EXISTS idx_chn_channel_keys_channel_status
    ON chn_channel_keys (channel_id, status);

-- 2) Key 选取优先级：大者优先；相同则按 id 升序（=「第一个可用」，与单 Key 存量行为一致）
ALTER TABLE chn_channel_keys
    ADD COLUMN IF NOT EXISTS priority INTEGER DEFAULT 0 NOT NULL;
COMMENT ON COLUMN chn_channel_keys.priority IS
    '同渠道内 Key 选取优先级：大者优先；相同时按 id 升序。空/0 即默认「选第一个可用」';

-- 3) Key 的模型范围（Key×模型绑定，调度过滤的唯一依据）
--    model_name=''：拉取到但尚未映射到平台模型的占位行（事实，不参与调度）
--    该 Key 无任何记录：服务渠道全部模型（通配，兼容存量单 Key，行为逐字节一致）
CREATE TABLE IF NOT EXISTS chn_channel_key_models (
    id                BIGSERIAL PRIMARY KEY,
    key_id            BIGINT NOT NULL,
    channel_id        BIGINT NOT NULL,
    model_name        VARCHAR(100) DEFAULT '' NOT NULL,
    upstream_model    VARCHAR(200) DEFAULT '' NOT NULL,
    upstream_protocol VARCHAR(20)  DEFAULT '' NOT NULL,
    enabled           BOOLEAN DEFAULT TRUE NOT NULL,
    created_at        TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at        TIMESTAMPTZ DEFAULT now() NOT NULL
);
-- 已映射行按 (key, 平台模型) 唯一（调度完整性）；未映射行允许多条、按 (key, 上游名) 去重（拉取幂等）
CREATE UNIQUE INDEX IF NOT EXISTS uk_chn_key_models_mapped
    ON chn_channel_key_models (key_id, model_name) WHERE model_name <> '';
CREATE UNIQUE INDEX IF NOT EXISTS uk_chn_key_models_upstream
    ON chn_channel_key_models (key_id, upstream_model) WHERE upstream_model <> '';
CREATE INDEX IF NOT EXISTS idx_chn_key_models_channel_model
    ON chn_channel_key_models (channel_id, model_name);

COMMENT ON TABLE chn_channel_key_models IS '渠道 Key 的模型范围：该 Key 实际能服务的模型；无记录表示服务渠道全部模型（兼容存量单 Key）；model_name 为空串表示拉取到但尚未映射到平台模型的占位行（不参与调度）';
COMMENT ON COLUMN chn_channel_key_models.key_id IS '所属渠道 Key（chn_channel_keys.id）；Key 删除时代码级级联清理本表';
COMMENT ON COLUMN chn_channel_key_models.channel_id IS '冗余渠道 ID，调度加载按 (channel_id, model_name) 一次查全，避免 join keys';
COMMENT ON COLUMN chn_channel_key_models.model_name IS '平台模型名（上架目录口径）；空串=未映射占位行';
COMMENT ON COLUMN chn_channel_key_models.upstream_model IS '按 Key 覆盖上游模型名（同一平台模型在不同分组的上游名可能不同）；空=沿用 chn_abilities.upstream_model';
COMMENT ON COLUMN chn_channel_key_models.upstream_protocol IS '按 Key×模型覆盖主协议：空=继承 chn_abilities 主协议；非空=覆盖。一期仅存储不消费，二期（模型级协议）启用';
COMMENT ON COLUMN chn_channel_key_models.enabled IS '该 Key 是否服务该模型（false=此 Key 不发它，不影响渠道级上架）';

-- 4) 凭证级归因：合并渠道后多个分组 Key 共用一个 channel_id，出问题需定位到 Key
--    （0=未知：存量数据 / 未归因路径；首期不加索引，有按 Key 报表需求再加）
ALTER TABLE chn_error_events
    ADD COLUMN IF NOT EXISTS channel_key_id BIGINT DEFAULT 0 NOT NULL;
COMMENT ON COLUMN chn_error_events.channel_key_id IS '报错的渠道 Key（chn_channel_keys.id）；0=未知（存量/未归因）';

ALTER TABLE bil_usage_logs
    ADD COLUMN IF NOT EXISTS channel_key_id BIGINT DEFAULT 0 NOT NULL;
COMMENT ON COLUMN bil_usage_logs.channel_key_id IS '本次请求实际使用的渠道 Key（chn_channel_keys.id）；0=未知（存量）';

-- 5) 自动禁用后的自动恢复状态（S4c：10 分钟冷静期 + 指数退避 + 5 次上限）
--    last_recovered_at 是「稳定 24h 清零 attempts」的计时锚点：
--    updated_at 会被任意编辑刷新、auto_disabled_at 恢复时置 NULL，都不能当锚点
ALTER TABLE chn_channels
    ADD COLUMN IF NOT EXISTS auto_disabled_at      TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS auto_recover_attempts SMALLINT DEFAULT 0 NOT NULL,
    ADD COLUMN IF NOT EXISTS auto_recover_next_at  TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_recovered_at     TIMESTAMPTZ;

COMMENT ON COLUMN chn_channels.auto_disabled_at IS '何时被自动禁用（恢复 cron 的冷静期计时起点；人工停用必须同时置 auto_disabled=0 防止 cron 拉起）';
COMMENT ON COLUMN chn_channels.auto_recover_attempts IS '自动恢复累计尝试次数，达上限（5）后停止自动恢复转人工；稳定 24h 后由维护 cron 清零';
COMMENT ON COLUMN chn_channels.auto_recover_next_at IS '下次允许自动恢复探测的时间（指数退避：5/15/30/60/120 分钟）';
COMMENT ON COLUMN chn_channels.last_recovered_at IS '最近一次自动恢复成功时刻；「稳定 24h 清零 attempts」的计时锚点';

-- 部分索引：恢复 cron 只扫「自动禁用且到探测时间」的渠道（auto_disabled 为 SMALLINT，=1 写法合法）
CREATE INDEX IF NOT EXISTS idx_chn_channels_auto_recover
    ON chn_channels (auto_recover_next_at)
    WHERE auto_disabled = 1;

-- +goose Down

-- 回退说明：一旦渠道已存在多行 Key，「一渠道一 Key」的唯一索引在语义上不可恢复；
-- Down 只回收本期新增结构，channel_id 上重建的是普通索引（放弃唯一约束）。
DROP TABLE IF EXISTS chn_channel_key_models;
ALTER TABLE chn_channel_keys DROP COLUMN IF EXISTS priority;
ALTER TABLE chn_error_events DROP COLUMN IF EXISTS channel_key_id;
ALTER TABLE bil_usage_logs DROP COLUMN IF EXISTS channel_key_id;
ALTER TABLE chn_channels
    DROP COLUMN IF EXISTS auto_disabled_at,
    DROP COLUMN IF EXISTS auto_recover_attempts,
    DROP COLUMN IF EXISTS auto_recover_next_at,
    DROP COLUMN IF EXISTS last_recovered_at;
DROP INDEX IF EXISTS idx_chn_channels_auto_recover;
DROP INDEX IF EXISTS idx_chn_channel_keys_channel_status;
CREATE INDEX IF NOT EXISTS idx_chn_channel_keys_channel_id_plain ON chn_channel_keys (channel_id);
