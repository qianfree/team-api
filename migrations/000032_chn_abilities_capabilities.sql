-- +goose Up
-- 渠道×模型级能力配置：参与调度按请求规格硬过滤（能力不匹配的渠道不进候选集）。
-- 空/NULL = 不限制（未配置的渠道行为不变，渐进 rollout）。
ALTER TABLE chn_abilities ADD COLUMN IF NOT EXISTS capabilities JSONB;
COMMENT ON COLUMN chn_abilities.capabilities IS '能力配置 JSONB：{"resolutions":["480P","768P"],"max_reference_video_seconds":15}。resolutions=支持的分辨率档位（厂商原生词汇，空=不限）；max_reference_video_seconds=参考视频最大时长秒（0/缺省=不限）。调度时按请求实际规格（metadata.resolution、references[].duration）硬过滤候选渠道';

-- +goose Down
ALTER TABLE chn_abilities DROP COLUMN IF EXISTS capabilities;
