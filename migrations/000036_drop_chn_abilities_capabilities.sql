-- +goose Up
-- 移除渠道模型规格能力（能力感知路由）功能：模型规格/质量差异应通过拆分不同渠道表达，
-- 而非在渠道×模型能力上配置分辨率档位/时长范围做调度过滤。调度目录查询不再读取该列。
ALTER TABLE chn_abilities DROP COLUMN IF EXISTS capabilities;

-- +goose Down
-- 恢复列（数据已丢失，仅恢复结构；对应功能代码已删除，列不会被读写）。
ALTER TABLE chn_abilities ADD COLUMN IF NOT EXISTS capabilities JSONB;
COMMENT ON COLUMN chn_abilities.capabilities IS '能力配置 JSONB（功能已移除，列保留占位）：{"resolutions":["480P","768P"]}。resolutions=支持的分辨率档位';
