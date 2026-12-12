-- +goose Up
-- 规格能力语义修正：时长维度由「参考视频最大时长」（单上限，读 references[].duration）
-- 改为「输出视频时长范围」（min_output_video_seconds ~ max_output_video_seconds，
-- 按请求声明的输出时长 seconds/metadata.duration 做范围过滤）。
-- 旧键 max_reference_video_seconds 语义不同不可换算，直接剥离（保留 resolutions）；
-- 剥离后为空对象的能力行归一为 NULL（= 不限制）。
UPDATE chn_abilities
SET capabilities = capabilities - 'max_reference_video_seconds'
WHERE capabilities ? 'max_reference_video_seconds';
UPDATE chn_abilities
SET capabilities = NULL
WHERE capabilities = '{}'::jsonb;
COMMENT ON COLUMN chn_abilities.capabilities IS '能力配置 JSONB：{"resolutions":["480P","768P"],"min_output_video_seconds":5,"max_output_video_seconds":30}。resolutions=支持的分辨率档位（厂商原生词汇，空=不限）；min/max_output_video_seconds=输出视频时长范围秒（各自 0/缺省=不限该侧，max>0 时 min<=max）。调度时按请求实际规格（resolution、seconds/metadata.duration）硬过滤候选渠道';

-- +goose Down
-- 语义不同的旧键无法恢复，Down 仅还原列注释；被剥离的旧配置需按新语义重新录入。
COMMENT ON COLUMN chn_abilities.capabilities IS '能力配置 JSONB：{"resolutions":["480P","768P"],"max_reference_video_seconds":15}。resolutions=支持的分辨率档位（厂商原生词汇，空=不限）；max_reference_video_seconds=参考视频最大时长秒（0/缺省=不限）。调度时按请求实际规格（metadata.resolution、references[].duration）硬过滤候选渠道';
