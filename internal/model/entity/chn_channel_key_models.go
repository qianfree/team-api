// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// ChnChannelKeyModels is the golang structure for table chn_channel_key_models.
type ChnChannelKeyModels struct {
	Id               int64       `json:"id"                orm:"id"                description:""`                                                                     //
	KeyId            int64       `json:"key_id"            orm:"key_id"            description:"所属渠道 Key（chn_channel_keys.id）；Key 删除时代码级级联清理本表"`                       // 所属渠道 Key（chn_channel_keys.id）；Key 删除时代码级级联清理本表
	ChannelId        int64       `json:"channel_id"        orm:"channel_id"        description:"冗余渠道 ID，调度加载按 (channel_id, model_name) 一次查全，避免 join keys"`             // 冗余渠道 ID，调度加载按 (channel_id, model_name) 一次查全，避免 join keys
	ModelName        string      `json:"model_name"        orm:"model_name"        description:"平台模型名（上架目录口径）；空串=未映射占位行"`                                              // 平台模型名（上架目录口径）；空串=未映射占位行
	UpstreamModel    string      `json:"upstream_model"    orm:"upstream_model"    description:"按 Key 覆盖上游模型名（同一平台模型在不同分组的上游名可能不同）；空=沿用 chn_abilities.upstream_model"` // 按 Key 覆盖上游模型名（同一平台模型在不同分组的上游名可能不同）；空=沿用 chn_abilities.upstream_model
	UpstreamProtocol string      `json:"upstream_protocol" orm:"upstream_protocol" description:"按 Key×模型覆盖主协议：空=继承 chn_abilities 主协议；非空=覆盖。一期仅存储不消费，二期（模型级协议）启用"`      // 按 Key×模型覆盖主协议：空=继承 chn_abilities 主协议；非空=覆盖。一期仅存储不消费，二期（模型级协议）启用
	Enabled          bool        `json:"enabled"           orm:"enabled"           description:"该 Key 是否服务该模型（false=此 Key 不发它，不影响渠道级上架）"`                              // 该 Key 是否服务该模型（false=此 Key 不发它，不影响渠道级上架）
	CreatedAt        *gtime.Time `json:"created_at"        orm:"created_at"        description:""`                                                                     //
	UpdatedAt        *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`                                                                     //
}
