// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ChnChannelKeyModels is the golang structure of table chn_channel_key_models for DAO operations like Where/Data.
type ChnChannelKeyModels struct {
	g.Meta           `orm:"table:chn_channel_key_models, do:true"`
	Id               any         //
	KeyId            any         // 所属渠道 Key（chn_channel_keys.id）；Key 删除时代码级级联清理本表
	ChannelId        any         // 冗余渠道 ID，调度加载按 (channel_id, model_name) 一次查全，避免 join keys
	ModelName        any         // 平台模型名（上架目录口径）；空串=未映射占位行
	UpstreamModel    any         // 按 Key 覆盖上游模型名（同一平台模型在不同分组的上游名可能不同）；空=沿用 chn_abilities.upstream_model
	UpstreamProtocol any         // 按 Key×模型覆盖主协议：空=继承 chn_abilities 主协议；非空=覆盖。一期仅存储不消费，二期（模型级协议）启用
	Enabled          any         // 该 Key 是否服务该模型（false=此 Key 不发它，不影响渠道级上架）
	CreatedAt        *gtime.Time //
	UpdatedAt        *gtime.Time //
}
