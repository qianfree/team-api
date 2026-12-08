// 渠道模型能力（chn_abilities.capabilities）规格能力配置的预设选项。
// 供渠道详情页「模型能力」表的规格能力编辑器（AbilityCapsEditor）使用；
// 留空 = 不限制（调度不过滤），预设仅为方便填写，允许自定义值（后端归一校验）。

// 分辨率档位预设：厂商原生词汇（MiniMax 768P/2K、通用 480P/720P/1080P 等）
export const resolutionPresetOptions: { label: string; value: string }[] = [
  { label: '480P', value: '480P' },
  { label: '720P', value: '720P' },
  { label: '768P', value: '768P' },
  { label: '1080P', value: '1080P' },
  { label: '2K', value: '2K' },
  { label: '4K', value: '4K' },
]

// 参考视频最大时长预设（秒，0 = 不限）；预设之外可输入自定义秒数（1-3600）
export const maxRefVideoDurationOptions: { label: string; value: number }[] = [
  { label: '不限', value: 0 },
  { label: '15 秒', value: 15 },
  { label: '30 秒', value: 30 },
  { label: '60 秒', value: 60 },
]
