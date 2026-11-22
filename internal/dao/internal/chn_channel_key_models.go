// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ChnChannelKeyModelsDao is the data access object for the table chn_channel_key_models.
type ChnChannelKeyModelsDao struct {
	table    string                     // table is the underlying table name of the DAO.
	group    string                     // group is the database configuration group name of the current DAO.
	columns  ChnChannelKeyModelsColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler         // handlers for customized model modification.
}

// ChnChannelKeyModelsColumns defines and stores column names for the table chn_channel_key_models.
type ChnChannelKeyModelsColumns struct {
	Id               string //
	KeyId            string // 所属渠道 Key（chn_channel_keys.id）；Key 删除时代码级级联清理本表
	ChannelId        string // 冗余渠道 ID，调度加载按 (channel_id, model_name) 一次查全，避免 join keys
	ModelName        string // 平台模型名（上架目录口径）；空串=未映射占位行
	UpstreamModel    string // 按 Key 覆盖上游模型名（同一平台模型在不同分组的上游名可能不同）；空=沿用 chn_abilities.upstream_model
	UpstreamProtocol string // 按 Key×模型覆盖主协议：空=继承 chn_abilities 主协议；非空=覆盖。一期仅存储不消费，二期（模型级协议）启用
	Enabled          string // 该 Key 是否服务该模型（false=此 Key 不发它，不影响渠道级上架）
	CreatedAt        string //
	UpdatedAt        string //
}

// chnChannelKeyModelsColumns holds the columns for the table chn_channel_key_models.
var chnChannelKeyModelsColumns = ChnChannelKeyModelsColumns{
	Id:               "id",
	KeyId:            "key_id",
	ChannelId:        "channel_id",
	ModelName:        "model_name",
	UpstreamModel:    "upstream_model",
	UpstreamProtocol: "upstream_protocol",
	Enabled:          "enabled",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
}

// NewChnChannelKeyModelsDao creates and returns a new DAO object for table data access.
func NewChnChannelKeyModelsDao(handlers ...gdb.ModelHandler) *ChnChannelKeyModelsDao {
	return &ChnChannelKeyModelsDao{
		group:    "default",
		table:    "chn_channel_key_models",
		columns:  chnChannelKeyModelsColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ChnChannelKeyModelsDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ChnChannelKeyModelsDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ChnChannelKeyModelsDao) Columns() ChnChannelKeyModelsColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ChnChannelKeyModelsDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ChnChannelKeyModelsDao) Ctx(ctx context.Context) *gdb.Model {
	model := dao.DB().Model(dao.table)
	for _, handler := range dao.handlers {
		model = handler(model)
	}
	return model.Safe().Ctx(ctx)
}

// Transaction wraps the transaction logic using function f.
// It rolls back the transaction and returns the error if function f returns a non-nil error.
// It commits the transaction and returns nil if function f returns nil.
//
// Note: Do not commit or roll back the transaction in function f,
// as it is automatically handled by this function.
func (dao *ChnChannelKeyModelsDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
