package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	do "github.com/qianfree/team-api/internal/model/do"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/dispatchadapter"
	"github.com/qianfree/team-api/internal/jsplugin"
	"github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/logic/relay"
	uc "github.com/qianfree/team-api/internal/utility/crypto"
	"github.com/qianfree/team-api/internal/utility/export"
	rcommon "github.com/qianfree/team-api/relay/common"
	relay_constant "github.com/qianfree/team-api/relay/constant"
)

// providerTypeNames 供应商类型名称映射
var providerTypeNames = map[int]string{
	1:  "OpenAI",
	2:  "Claude",
	3:  "Gemini",
	4:  "Ali",
	5:  "Baidu",
	6:  "Tencent",
	7:  "Zhipu",
	8:  "DeepSeek",
	9:  "Moonshot",
	10: "Volcengine",
	11: "AWS Bedrock",
	12: "Azure OpenAI",
	13: "Vertex AI",
	14: "Cohere",
	15: "Mistral",
	16: "xAI",
	41: "New API",
	42: "Sub2API",
	43: "JS Task Plugin",
}

// channelRuntimeStates 返回目录快照的渠道熔断聚合（管理后台列表/详情展示用）。
// 目录未初始化（首次 relay 请求前）时返回 nil，调用方按「正常」处理。
func channelRuntimeStates() map[int64]dispatchadapter.ChannelRuntimeState {
	cat := dispatchadapter.CatalogInstance()
	if cat == nil {
		return nil
	}
	return cat.ChannelRuntimeStates()
}

// channelOptionsCache 渠道下拉选项缓存（全量渠道，单个条目）。
// 日志 / 统计页的渠道筛选每次打开都要拉一次全量渠道，而渠道量级为几十且极少变动，
// 反复对 chn_channels 全表扫描纯属浪费；整表结果缓存为一个条目，写侧主动失效。
var channelOptionsCache = common.NewCache("channel_options", 300*time.Second)

// channelOptionsCacheKey 渠道下拉是全量结果，只有一个缓存条目。
const channelOptionsCacheKey = "all"

// InvalidateChannelOptionsCache 失效渠道下拉选项缓存（渠道增 / 删 / 改 / 克隆后调用）。
func InvalidateChannelOptionsCache(ctx context.Context) {
	channelOptionsCache.Delete(ctx, channelOptionsCacheKey)
}

// ListChannelOptions 渠道下拉选项（不分页，返回全部渠道）。
// 刻意不做状态过滤：日志 / 统计页的渠道筛选项要覆盖历史数据里出现过的全部渠道，
// 已停用渠道同样需要能作为筛选条件；status 原样返回，由前端决定是否标记。
// 注意与 /admin/channels 的区别：后者是渠道管理列表（分页 + 健康度联表 + 运行态），
// 下拉场景不要用它 —— 那是本接口存在的意义。
func (s *sAdmin) ListChannelOptions(ctx context.Context, _ *v1.ChannelOptionsReq) (*v1.ChannelOptionsRes, error) {
	list := make([]v1.ChannelOptionItem, 0)
	if channelOptionsCache.GetJSON(ctx, channelOptionsCacheKey, &list) {
		return &v1.ChannelOptionsRes{List: list}, nil
	}

	var rows []struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Type   int    `json:"type"`
		Status string `json:"status"`
	}
	err := dao.ChnChannels.Ctx(ctx).
		Fields("id, name, type, status").
		OrderAsc("id").
		Scan(&rows)
	if err = common.IgnoreScanNoRows(err); err != nil {
		return nil, err
	}

	list = make([]v1.ChannelOptionItem, 0, len(rows))
	for _, r := range rows {
		list = append(list, v1.ChannelOptionItem{
			ID:     r.ID,
			Name:   r.Name,
			Type:   r.Type,
			Status: r.Status,
		})
	}

	channelOptionsCache.Set(ctx, channelOptionsCacheKey, list)
	return &v1.ChannelOptionsRes{List: list}, nil
}

// ListChannels 获取渠道列表
func (s *sAdmin) ListChannels(ctx context.Context, req *v1.ChannelListReq) (*v1.ChannelListRes, error) {
	query := dao.ChnChannels.Ctx(ctx).
		LeftJoin("chn_health_scores h ON chn_channels.id = h.channel_id")

	if req.Type > 0 {
		query = query.Where("chn_channels.type", req.Type)
	}
	if req.Status != "" {
		query = query.Where("chn_channels.status", req.Status)
	}
	if req.Search != "" {
		query = query.Where("chn_channels.name LIKE ? OR chn_channels.remark LIKE ?", "%"+req.Search+"%", "%"+req.Search+"%")
	}
	if req.ID > 0 {
		query = query.Where("chn_channels.id", req.ID)
	}
	if req.BaseURL != "" {
		query = query.Where("chn_channels.base_url LIKE ?", "%"+req.BaseURL+"%")
	}
	if req.Model != "" {
		// 按支持的模型名筛选：渠道需具备匹配的模型能力（chn_abilities）。
		// 用 EXISTS 相关子查询而非 JOIN，避免一个渠道命中多个模型时产生重复行、破坏分页与总数。
		query = query.Where("EXISTS (SELECT 1 FROM chn_abilities WHERE chn_abilities.channel_id = chn_channels.id AND (chn_abilities.model_name LIKE ? OR chn_abilities.upstream_model LIKE ?))", "%"+req.Model+"%", "%"+req.Model+"%")
	}

	var total int
	var channels []struct {
		ID             int64       `json:"id"`
		Name           string      `json:"name"`
		Type           int         `json:"type"`
		BaseURL        string      `json:"base_url"`
		Status         string      `json:"status"`
		Priority       int         `json:"priority"`
		Weight         int         `json:"weight"`
		MaxConcurrency int         `json:"max_concurrency"`
		Tier           string      `json:"tier"`
		StrictCapacity bool        `json:"strict_capacity"`
		TestModel      string      `json:"test_model"`
		Remark         string      `json:"remark"`
		CreatedAt      *gtime.Time `json:"created_at"`
		HealthScore    *float64    `json:"health_score"`
		Settings       string      `json:"settings"`
		KeyCount       int         `json:"key_count"`
	}

	err := query.Fields("chn_channels.id, chn_channels.name, chn_channels.type, chn_channels.base_url, chn_channels.status, chn_channels.priority, chn_channels.weight, chn_channels.max_concurrency, chn_channels.tier, chn_channels.strict_capacity, chn_channels.test_model, chn_channels.remark, chn_channels.created_at, h.health_score, chn_channels.settings, (SELECT COUNT(*) FROM chn_channel_keys kck WHERE kck.channel_id = chn_channels.id) AS key_count").
		// 列表默认按 id 倒序：新建渠道排在最前，便于运营查看最新配置。
		// 注意分页场景下排序必须在 DB 层完成，前端只在当前页排序会导致跨页错乱。
		OrderDesc("chn_channels.id").
		Page(req.Page, req.PageSize).
		ScanAndCount(&channels, &total, false)
	if err != nil {
		return nil, err
	}

	list := make([]v1.ChannelItem, 0, len(channels))
	runtimeStates := channelRuntimeStates()
	for _, ch := range channels {
		typeName := providerTypeNames[ch.Type]
		if typeName == "" {
			typeName = fmt.Sprintf("Unknown(%d)", ch.Type)
		}

		settings := relay.ParseChannelSettings(ch.Settings)

		item := v1.ChannelItem{
			ID:             ch.ID,
			Name:           ch.Name,
			Type:           ch.Type,
			TypeName:       typeName,
			BaseURL:        ch.BaseURL,
			BaseURLType:    settings.BaseURLType,
			Status:         ch.Status,
			Priority:       ch.Priority,
			Weight:         ch.Weight,
			MaxConcurrency: ch.MaxConcurrency,
			Tier:           ch.Tier,
			KeyCount:       ch.KeyCount,
			StrictCapacity: ch.StrictCapacity,
			TestModel:      ch.TestModel,
			Remark:         ch.Remark,
			UseProxy:       settings.UseProxy,
			PluginKey:      settings.PluginKey,
			CreatedAt:      ch.CreatedAt.String(),
			HealthScore:    ch.HealthScore,
		}
		if rs, ok := runtimeStates[ch.ID]; ok {
			item.BreakerState = int(rs.Breaker)
			item.BreakerModels = rs.BreakerModels
			item.WorstModel = rs.WorstModel
			item.WorstModelScore = rs.WorstModelScore
		}
		list = append(list, item)
	}

	return &v1.ChannelListRes{
		List:     list,
		Total:    total,
		Page:     req.Page,
		PageSize: req.PageSize,
	}, nil
}

// CloneChannel 克隆渠道
func (s *sAdmin) CloneChannel(ctx context.Context, req *v1.ChannelCloneReq) (*v1.ChannelCloneRes, error) {
	// 查询源渠道
	var src *struct {
		ID             int64  `json:"id"`
		Name           string `json:"name"`
		Type           int    `json:"type"`
		BaseURL        string `json:"base_url"`
		Priority       int    `json:"priority"`
		Weight         int    `json:"weight"`
		MaxConcurrency int    `json:"max_concurrency"`
		TestModel      string `json:"test_model"`
		Remark         string `json:"remark"`
		Settings       string `json:"settings"`
	}
	err := dao.ChnChannels.Ctx(ctx).
		Fields("id, name, type, base_url, priority, weight, max_concurrency, test_model, remark, settings").
		Where("id", req.ID).
		Scan(&src)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return nil, common.NewBusinessError(404, "源渠道不存在")
	}

	// 确定名称
	name := req.Name
	if name == "" {
		name = src.Name + " (副本)"
	}

	// 加密 Key（放在事务外，加密失败无需回滚任何写入）
	encKey := relay.GetEncryptionKey()
	encrypted, err := uc.EncryptString(encKey, req.ApiKey)
	if err != nil {
		return nil, gerror.Wrapf(err, "encrypt api key failed")
	}

	// 渠道 + 密钥在同一事务内创建：密钥插入失败则回滚渠道，避免留下没有任何 Key 的孤儿渠道。
	var newID int64
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var e error
		newID, e = dao.ChnChannels.Ctx(ctx).InsertAndGetId(do.ChnChannels{
			Name:           name,
			Type:           src.Type,
			BaseUrl:        src.BaseURL,
			Status:         "active",
			Priority:       src.Priority,
			Weight:         src.Weight,
			MaxConcurrency: src.MaxConcurrency,
			TestModel:      src.TestModel,
			Remark:         src.Remark,
			Settings:       src.Settings,
		})
		if e != nil {
			return e
		}
		_, e = dao.ChnChannelKeys.Ctx(ctx).Insert(do.ChnChannelKeys{
			ChannelId:    newID,
			Name:         "default",
			EncryptedKey: encrypted,
			Status:       "active",
		})
		return e
	})
	if err != nil {
		return nil, err
	}

	// 克隆 abilities
	var abilities []struct {
		ModelName         string  `json:"model_name"`
		UpstreamModel     string  `json:"upstream_model"`
		Enabled           bool    `json:"enabled"`
		CostRatio         float64 `json:"cost_ratio"`
		SupportsResponses bool    `json:"supports_responses"`
		ChatViaResponses  bool    `json:"chat_via_responses"`
	}
	err = dao.ChnAbilities.Ctx(ctx).
		Fields("model_name, upstream_model, enabled, cost_ratio, supports_responses, chat_via_responses").
		Where("channel_id", req.ID).
		Scan(&abilities)
	if err != nil {
		return nil, err
	}
	for _, ab := range abilities {
		_, err := dao.ChnAbilities.Ctx(ctx).Insert(do.ChnAbilities{
			ChannelId:         newID,
			ModelName:         ab.ModelName,
			UpstreamModel:     ab.UpstreamModel,
			Enabled:           ab.Enabled,
			CostRatio:         ab.CostRatio,
			SupportsResponses: ab.SupportsResponses,
			ChatViaResponses:  ab.ChatViaResponses,
		})
		if err != nil {
			g.Log().Warningf(ctx, "clone ability %s for channel %d failed: %v", ab.ModelName, newID, err)
		}
	}

	// 初始化健康分
	if err := relay.InitHealthScore(ctx, newID); err != nil {
		g.Log().Warningf(ctx, "init health score for channel %d failed: %v", newID, err)
	}

	InvalidateChannelOptionsCache(ctx)

	return &v1.ChannelCloneRes{ID: newID}, nil
}

// CreateChannel 创建渠道
func (s *sAdmin) CreateChannel(ctx context.Context, req *v1.ChannelCreateReq) (*v1.ChannelCreateRes, error) {
	// 自动填充默认 Base URL
	baseURL := req.BaseURL
	if baseURL == "" {
		baseURL = defaultProviderURL(req.Type)
	}

	// JS 任务插件渠道：必须显式绑定插件——/pjs 分发器按 settings.plugin_key 强校验
	// 渠道与插件的对应关系（jsdispatcher.go），缺绑定则该渠道的模型请求全部 400。
	if req.Type == int(relay_constant.ProviderJSTask) {
		if req.PluginKey == "" {
			return nil, common.NewBadRequestError("JS 任务插件渠道必须绑定插件（plugin_key）")
		}
		if _, err := jsplugin.DefaultRegistry().ActiveManifest(ctx, req.PluginKey); err != nil {
			return nil, common.NewBadRequestError("绑定的插件不存在或没有激活版本：" + req.PluginKey)
		}
	}

	// Build settings JSON（只写显式开启的布尔项，其余字段用 Parse 时的默认值）
	settings := map[string]any{}
	if req.UseProxy {
		settings["use_proxy"] = true
	}
	if req.WebSearchToGoogleSearch {
		settings["web_search_to_google_search"] = true
	}
	if req.BaseURLType != "" {
		settings["base_url_type"] = req.BaseURLType
	}
	if req.Type == int(relay_constant.ProviderJSTask) {
		settings["plugin_key"] = req.PluginKey
	}
	settingsJSON := "{}"
	if len(settings) > 0 {
		if b, err := json.Marshal(settings); err == nil {
			settingsJSON = string(b)
		}
	}

	tier := req.Tier
	if tier == "" {
		tier = "primary"
	}
	id, err := dao.ChnChannels.Ctx(ctx).InsertAndGetId(do.ChnChannels{
		Name:           req.Name,
		Type:           req.Type,
		BaseUrl:        baseURL,
		Status:         "active",
		Priority:       req.Priority,
		Weight:         req.Weight,
		MaxConcurrency: req.MaxConcurrency,
		Tier:           tier,
		StrictCapacity: req.StrictCapacity,
		TestModel:      req.TestModel,
		Remark:         req.Remark,
		Settings:       settingsJSON,
	})
	if err != nil {
		return nil, err
	}

	// 加密并创建 Key（多 Key 入参优先；单 Key 兼容走 api_key 快捷入参）
	if err := createChannelKeys(ctx, id, req); err != nil {
		return nil, err
	}

	// 初始化健康度记录
	if err := relay.InitHealthScore(ctx, id); err != nil {
		g.Log().Warningf(ctx, "init health score for channel %d failed: %v", id, err)
	}

	InvalidateChannelOptionsCache(ctx)

	return &v1.ChannelCreateRes{ID: id}, nil
}

// createChannelKeys 创建渠道时落 Key：keys 入参优先，无则回退单 Key api_key 快捷入参。
// Key 名留空自动编号（default / key-2 / key-3 …），优先级沿用入参（默认 0 = 按创建顺序）。
func createChannelKeys(ctx context.Context, channelID int64, req *v1.ChannelCreateReq) error {
	inputs := req.Keys
	if len(inputs) == 0 {
		if req.ApiKey == "" {
			return common.NewBusinessError(400, "请输入 API Key")
		}
		inputs = []v1.ChannelKeyInput{{ApiKey: req.ApiKey}}
	}
	encKey := relay.GetEncryptionKey()
	for i, k := range inputs {
		if k.ApiKey == "" {
			return common.NewBusinessError(400, "请输入 API Key")
		}
		name := strings.TrimSpace(k.Name)
		if name == "" {
			if i == 0 {
				name = "default"
			} else {
				name = fmt.Sprintf("key-%d", i+1)
			}
		}
		encrypted, err := uc.EncryptString(encKey, k.ApiKey)
		if err != nil {
			return gerror.Wrapf(err, "encrypt api key failed")
		}
		if _, err := dao.ChnChannelKeys.Ctx(ctx).Insert(do.ChnChannelKeys{
			ChannelId:    channelID,
			Name:         name,
			EncryptedKey: encrypted,
			Status:       "active",
			Priority:     k.Priority,
			SourceKind:   k.SourceKind,
		}); err != nil {
			return err
		}
	}
	return nil
}

// UpdateChannel 更新渠道
func (s *sAdmin) UpdateChannel(ctx context.Context, req *v1.ChannelUpdateReq) (*v1.ChannelUpdateRes, error) {
	data := do.ChnChannels{}
	if req.Name != "" {
		data.Name = req.Name
	}
	if req.Type != nil {
		data.Type = *req.Type
	}
	if req.BaseURL != "" {
		data.BaseUrl = req.BaseURL
	} else if req.Type != nil {
		// 切换供应商类型且未显式传 base_url：旧地址为空或等于旧类型默认值（用户未自定义过）时，
		// 自动跟随为新类型默认地址，避免残留旧供应商端点导致上游请求 404；自定义地址（如中转站）保留不动
		var old struct {
			Type    int    `json:"type"`
			BaseUrl string `json:"base_url"`
		}
		if err := dao.ChnChannels.Ctx(ctx).Where("id", req.ID).Fields("type, base_url").Scan(&old); err == nil {
			if newDefault := defaultProviderURL(*req.Type); newDefault != "" &&
				(old.BaseUrl == "" || old.BaseUrl == defaultProviderURL(old.Type)) {
				data.BaseUrl = newDefault
			}
		}
	}
	// priority/weight 为指针字段，仅在显式传入时更新，避免不含这两个字段的
	// 局部更新（如仅切换状态、仅换 Key）把已有值洗成 0。
	if req.Priority != nil {
		data.Priority = *req.Priority
	}
	if req.Weight != nil {
		data.Weight = *req.Weight
	}
	if req.MaxConcurrency != nil {
		data.MaxConcurrency = *req.MaxConcurrency
	}
	if req.TestModel != "" {
		data.TestModel = req.TestModel
	}
	if req.Remark != "" {
		data.Remark = req.Remark
	}
	if req.Status != "" {
		data.Status = req.Status
	}
	if req.Tier != "" {
		data.Tier = req.Tier
	}
	if req.StrictCapacity != nil {
		data.StrictCapacity = *req.StrictCapacity
	}

	// Update use_proxy / debug_log_* / plugin_key in settings JSONB。
	// 必须单块合并处理（读一次旧值 → 同时应用全部字段 → 回写一次）：
	// 若写成多个同构块，各自从 DB 读旧值再各自 marshal，同请求多字段时会互相覆盖。
	if req.UseProxy != nil || req.WebSearchToGoogleSearch != nil || req.DebugLogEnabled != nil ||
		req.DebugLogTenantID != nil || req.DebugLogUserID != nil || req.DebugLogApiKeyID != nil ||
		req.PluginKey != nil || req.Type != nil || req.BaseURLType != nil {
		// 注意：读单列字符串必须用 Value()——gdb 的 Model.Scan 只接受 struct 系列，
		// 传入 *string 会直接报错；此前用 _ = Scan(&string) 吞错导致永远读到空串，
		// 每次局部更新都会把未提交的 settings 字段静默重置为默认值
		var currentSettings string
		if v, err := dao.ChnChannels.Ctx(ctx).Where("id", req.ID).Fields("settings").Value(); err == nil {
			currentSettings = v.String()
		}
		settings := relay.ParseChannelSettings(currentSettings)
		if req.UseProxy != nil {
			settings.UseProxy = *req.UseProxy
		}
		if req.WebSearchToGoogleSearch != nil {
			settings.WebSearchToGoogleSearch = *req.WebSearchToGoogleSearch
		}
		// base_url 填写形态：传空串 = 恢复自动（omitempty 序列化时键自然消失）
		if req.BaseURLType != nil {
			settings.BaseURLType = *req.BaseURLType
		}
		if req.DebugLogEnabled != nil {
			settings.DebugLogEnabled = *req.DebugLogEnabled
		}
		if req.DebugLogTenantID != nil {
			settings.DebugLogTenantID = *req.DebugLogTenantID
		}
		if req.DebugLogUserID != nil {
			settings.DebugLogUserID = *req.DebugLogUserID
		}
		if req.DebugLogApiKeyID != nil {
			settings.DebugLogApiKeyID = *req.DebugLogApiKeyID
		}
		// JS 插件绑定：type=43 渠道的 plugin_key 由 /pjs 分发器强校验，
		// 换绑/清绑都走这里；类型切走时残留绑定一并清除
		if req.PluginKey != nil || req.Type != nil {
			var cur struct {
				Type int `json:"type"`
			}
			if err := dao.ChnChannels.Ctx(ctx).Where("id", req.ID).Fields("type").Scan(&cur); err != nil {
				return nil, gerror.Wrap(err, "读取渠道类型失败")
			}
			effectiveType := cur.Type
			if req.Type != nil {
				effectiveType = *req.Type
			}
			if req.PluginKey != nil && *req.PluginKey != "" {
				if _, err := jsplugin.DefaultRegistry().ActiveManifest(ctx, *req.PluginKey); err != nil {
					return nil, common.NewBadRequestError("绑定的插件不存在或没有激活版本：" + *req.PluginKey)
				}
				if effectiveType != int(relay_constant.ProviderJSTask) {
					return nil, common.NewBadRequestError("仅 JS 任务插件渠道（type=43）可绑定插件")
				}
				settings.PluginKey = *req.PluginKey
			}
			if effectiveType == int(relay_constant.ProviderJSTask) && settings.PluginKey == "" {
				return nil, common.NewBadRequestError("JS 任务插件渠道必须绑定插件（plugin_key）")
			}
			if effectiveType != int(relay_constant.ProviderJSTask) {
				settings.PluginKey = "" // 切走插件渠道类型：清除残留绑定
			}
		}
		// 模型级协议配置校验（二期 P2）：拦截会把配置错误变成「流量无候选/上游 404」的
		// 形态（主协议端点缺失、gemini 自定义地址缺 {model}、类型准入白名单等）
		chType := 0
		if req.Type != nil {
			chType = *req.Type
		} else if v, terr := dao.ChnChannels.Ctx(ctx).Where("id", req.ID).Fields("type").Value(); terr == nil {
			chType = int(v.Int())
		}
		if verr := rcommon.ValidateProtocolSettings(chType, settings); verr != nil {
			return nil, common.NewBusinessError(400, "协议端点配置不合法："+verr.Error())
		}
		if settingsJSON, err := json.Marshal(settings); err == nil {
			data.Settings = string(settingsJSON)
		}
	}

	_, err := dao.ChnChannels.Ctx(ctx).
		Where("id", req.ID).
		Data(data).
		Update()
	if err != nil {
		return nil, err
	}

	// 更新 Key（如果提供了新的 API Key）
	if req.ApiKey != nil && *req.ApiKey != "" {
		// 多 Key 渠道禁止走整体换 Key：下方 Where(channel_id) 会覆盖该渠道全部 Key 的密文
		// （A 稿风险 6）。单 Key 渠道保留原地换（keyID 不变）；多 Key 用 Key 管理接口按 key_id 轮换。
		keyCount, cerr := dao.ChnChannelKeys.Ctx(ctx).Where("channel_id", req.ID).Count()
		if cerr != nil {
			return nil, cerr
		}
		if keyCount > 1 {
			return nil, common.NewBusinessError(400, "该渠道存在多个 Key，请通过 Key 管理接口按 Key 轮换")
		}
		encKey := relay.GetEncryptionKey()
		encrypted, err := uc.EncryptString(encKey, *req.ApiKey)
		if err != nil {
			return nil, gerror.Wrapf(err, "encrypt api key failed")
		}
		// 用 g.Map 而非 do 结构体：需要把 token_expires_at 写回 NULL（do 的零值会被 gf 忽略）。
		// 由 OAuth 改回静态 Key 时旧的 access_token 过期时间必须清掉，否则详情页会显示
		// 一个与当前 Key 无关的过期时间；last_error 同理属于旧 Key 的历史。
		_, err = dao.ChnChannelKeys.Ctx(ctx).
			Where("channel_id", req.ID).
			Data(g.Map{
				"encrypted_key":    encrypted,
				"key_type":         "apikey",
				"token_expires_at": nil,
				"last_error":       "",
			}).
			Update()
		if err != nil {
			return nil, err
		}
		// 换 Key 必须解除凭证冷却：冷却按 keyID 打标而这里是原地改同一行（keyID 不变），
		// 不解除的话新 Key 会被调度器整段跳过直到 TTL 到期，期间连试都不试。
		if n := dispatchadapter.ClearChannelCredentialCooldown(ctx, req.ID); n > 0 {
			g.Log().Infof(ctx, "[Channel] 渠道 %d 更换 Key，已解除 %d 个 Key 的凭证冷却", req.ID, n)
		}
	}
	// 人工状态变更与自动恢复互斥（A 稿 §4.6.4）：手动停用必须清 auto_disabled 标志，
	// 否则恢复 cron 到点会把运营刻意停掉的渠道重新拉起；手动启用 = 人工接管，
	// 恢复计数一并归零。自动禁用/自动恢复走各自 dao 写库，不经此分支。
	if req.Status == "disabled" || req.Status == "active" {
		if _, err := dao.ChnChannels.Ctx(ctx).
			Where("id", req.ID).
			Where("auto_disabled", 1).
			Data(g.Map{
				"auto_disabled":         0,
				"auto_disabled_at":      nil,
				"auto_recover_attempts": 0,
				"auto_recover_next_at":  nil,
			}).
			Update(); err != nil {
			g.Log().Warningf(ctx, "[Channel] 渠道 %d 清理自动恢复状态失败: %v", req.ID, err)
		}
	}
	dispatchadapter.InvalidateChannel(ctx, req.ID)
	InvalidateChannelOptionsCache(ctx)
	if req.Status == "active" {
		// 手动启用/恢复：复位熔断并开启爬坡窗口，恢复初期小流量验证（rampFactor）
		dispatchadapter.MarkChannelRecovered(ctx, req.ID)
	}

	return nil, nil
}

// DeleteChannel 删除渠道
func (s *sAdmin) DeleteChannel(ctx context.Context, req *v1.ChannelDeleteReq) (*v1.ChannelDeleteRes, error) {
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.ChnAbilities.Ctx(ctx).Where("channel_id", req.ID).Delete(); err != nil {
			return err
		}
		if _, err := dao.ChnChannelKeyModels.Ctx(ctx).Where("channel_id", req.ID).Delete(); err != nil {
			return err
		}
		if _, err := dao.ChnChannelKeys.Ctx(ctx).Where("channel_id", req.ID).Delete(); err != nil {
			return err
		}
		if _, err := dao.ChnHealthScores.Ctx(ctx).Where("channel_id", req.ID).Delete(); err != nil {
			return err
		}
		if _, err := dao.ChnChannels.Ctx(ctx).Where("id", req.ID).Delete(); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	dispatchadapter.InvalidateChannel(ctx, req.ID)
	InvalidateChannelOptionsCache(ctx)

	return nil, nil
}

// GetChannelDetail 获取渠道详情
func (s *sAdmin) GetChannelDetail(ctx context.Context, req *v1.ChannelDetailReq) (*v1.ChannelDetailRes, error) {
	var ch *struct {
		ID             int64       `json:"id"`
		Name           string      `json:"name"`
		Type           int         `json:"type"`
		BaseURL        string      `json:"base_url"`
		Status         string      `json:"status"`
		Priority       int         `json:"priority"`
		Weight         int         `json:"weight"`
		MaxConcurrency int         `json:"max_concurrency"`
		Tier           string      `json:"tier"`
		StrictCapacity bool        `json:"strict_capacity"`
		TestModel      string      `json:"test_model"`
		Remark         string      `json:"remark"`
		Settings       string      `json:"settings"`
		CreatedAt      *gtime.Time `json:"created_at"`
		UpdatedAt      *gtime.Time `json:"updated_at"`
		HealthScore    *float64    `json:"health_score"`
	}

	err := dao.ChnChannels.Ctx(ctx).
		LeftJoin("chn_health_scores h ON chn_channels.id = h.channel_id").
		Fields("chn_channels.id, chn_channels.name, chn_channels.type, chn_channels.base_url, chn_channels.status, chn_channels.priority, chn_channels.weight, chn_channels.max_concurrency, chn_channels.tier, chn_channels.strict_capacity, chn_channels.test_model, chn_channels.remark, chn_channels.settings, chn_channels.created_at, chn_channels.updated_at, h.health_score").
		Where("chn_channels.id", req.ID).
		Scan(&ch)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, common.NewBusinessError(404, "渠道不存在")
	}

	typeName := providerTypeNames[ch.Type]
	if typeName == "" {
		typeName = fmt.Sprintf("Unknown(%d)", ch.Type)
	}

	// 查询 Key 列表（多 Key；顺序 = 调度选取顺序 priority DESC, id ASC）
	var keyRows []struct {
		ID             int64       `json:"id"`
		KeyType        string      `json:"key_type"`
		Status         string      `json:"status"`
		Name           string      `json:"name"`
		SourceKind     string      `json:"source_kind"`
		Priority       int         `json:"priority"`
		TokenExpiresAt *gtime.Time `json:"token_expires_at"`
	}
	err = dao.ChnChannelKeys.Ctx(ctx).
		Where("channel_id", req.ID).
		Fields("id, key_type, status, name, source_kind, priority, token_expires_at").
		Order("priority DESC, id ASC").
		Scan(&keyRows)
	if err != nil {
		return nil, err
	}
	if len(keyRows) == 0 {
		return nil, common.NewNotFoundError("密钥")
	}
	first := keyRows[0]
	keys := make([]v1.ChannelKeyItem, len(keyRows))
	for i, k := range keyRows {
		item := v1.ChannelKeyItem{
			ID:                k.ID,
			Name:              k.Name,
			Status:            k.Status,
			KeyType:           k.KeyType,
			SourceKind:        k.SourceKind,
			Priority:          k.Priority,
			CooldownRemaining: dispatchadapter.CredentialCooldownRemaining(ctx, k.ID),
		}
		if item.KeyType == "" {
			item.KeyType = "apikey"
		}
		if k.TokenExpiresAt != nil {
			item.TokenExpiresAt = k.TokenExpiresAt.String()
		}
		keys[i] = item
	}

	settings := relay.ParseChannelSettings(ch.Settings)

	res := &v1.ChannelDetailRes{
		ID:                      ch.ID,
		Name:                    ch.Name,
		Type:                    ch.Type,
		TypeName:                typeName,
		BaseURL:                 ch.BaseURL,
		BaseURLType:             settings.BaseURLType,
		Status:                  ch.Status,
		Priority:                ch.Priority,
		Weight:                  ch.Weight,
		MaxConcurrency:          ch.MaxConcurrency,
		Tier:                    ch.Tier,
		StrictCapacity:          ch.StrictCapacity,
		TestModel:               ch.TestModel,
		Remark:                  ch.Remark,
		UseProxy:                settings.UseProxy,
		PluginKey:               settings.PluginKey,
		WebSearchToGoogleSearch: settings.WebSearchToGoogleSearch,
		DebugLogEnabled:         settings.DebugLogEnabled,
		DebugLogTenantID:        settings.DebugLogTenantID,
		DebugLogUserID:          settings.DebugLogUserID,
		DebugLogApiKeyID:        settings.DebugLogApiKeyID,
		CreatedAt:               ch.CreatedAt.String(),
		UpdatedAt:               ch.UpdatedAt.String(),
		HealthScore:             ch.HealthScore,
		KeyType:                 first.KeyType,
		KeyStatus:               first.Status,
		KeyName:                 first.Name,
		KeyCooldownRemaining:    dispatchadapter.CredentialCooldownRemaining(ctx, first.ID),
		Keys:                    keys,
	}
	if rs, ok := channelRuntimeStates()[req.ID]; ok {
		res.BreakerState = int(rs.Breaker)
		res.BreakerModels = rs.BreakerModels
		res.WorstModel = rs.WorstModel
		res.WorstModelScore = rs.WorstModelScore
	}
	if res.KeyType == "" {
		res.KeyType = "apikey"
	}
	if first.TokenExpiresAt != nil {
		res.TokenExpiresAt = first.TokenExpiresAt.String()
	}

	return res, nil
}

// AddChannelKey 添加渠道 API Key（多 Key：一个渠道可挂多个分组凭证，
// 每个 Key 可通过 Key 管理绑定模型子集 chn_channel_key_models；无绑定 = 服务渠道全部模型）
func (s *sAdmin) AddChannelKey(ctx context.Context, req *v1.ChannelKeyCreateReq) (*v1.ChannelKeyCreateRes, error) {
	n, err := dao.ChnChannels.Ctx(ctx).Where("id", req.ChannelID).Count()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, common.NewBusinessError(404, "渠道不存在")
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		// 留空自动编号 key-2 / key-3 …（避开存量 default 命名）
		cnt, cerr := dao.ChnChannelKeys.Ctx(ctx).Where("channel_id", req.ChannelID).Count()
		if cerr != nil {
			return nil, cerr
		}
		name = fmt.Sprintf("key-%d", cnt+1)
	}
	dup, err := dao.ChnChannelKeys.Ctx(ctx).Where("channel_id", req.ChannelID).Where("name", name).Count()
	if err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, common.NewBusinessError(400, "Key 名称已存在："+name)
	}

	encKey := relay.GetEncryptionKey()
	encrypted, err := uc.EncryptString(encKey, req.ApiKey)
	if err != nil {
		return nil, gerror.Wrapf(err, "encrypt api key failed")
	}
	id, err := dao.ChnChannelKeys.Ctx(ctx).InsertAndGetId(do.ChnChannelKeys{
		ChannelId:    req.ChannelID,
		Name:         name,
		EncryptedKey: encrypted,
		Status:       "active",
		Priority:     req.Priority,
		SourceKind:   req.SourceKind,
	})
	if err != nil {
		return nil, err
	}
	// 新 Key 进入调度目录（无 key_models 记录 = 通配，服务渠道全部模型）
	dispatchadapter.InvalidateChannel(ctx, req.ChannelID)
	return &v1.ChannelKeyCreateRes{ID: id}, nil
}

// UpdateChannelKey 更新渠道 Key（改名 / 启停 / 调优先级 / 轮换密钥 / 重置冷却）
func (s *sAdmin) UpdateChannelKey(ctx context.Context, req *v1.ChannelKeyUpdateReq) (*v1.ChannelKeyUpdateRes, error) {
	n, err := dao.ChnChannelKeys.Ctx(ctx).
		Where("id", req.KeyID).
		Where("channel_id", req.ChannelID).
		Count()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, common.NewBusinessError(404, "Key 不存在")
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return nil, common.NewBusinessError(400, "Key 名称不能为空")
		}
		dup, derr := dao.ChnChannelKeys.Ctx(ctx).
			Where("channel_id", req.ChannelID).
			Where("name", name).
			WhereNot("id", req.KeyID).
			Count()
		if derr != nil {
			return nil, derr
		}
		if dup > 0 {
			return nil, common.NewBusinessError(400, "Key 名称已存在："+name)
		}
	}

	data := g.Map{}
	if req.Name != nil {
		data["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Status != nil {
		data["status"] = *req.Status
	}
	if req.Priority != nil {
		data["priority"] = *req.Priority
	}
	if req.SourceKind != nil {
		data["source_kind"] = *req.SourceKind
	}
	if req.ApiKey != nil && *req.ApiKey != "" {
		encKey := relay.GetEncryptionKey()
		encrypted, eerr := uc.EncryptString(encKey, *req.ApiKey)
		if eerr != nil {
			return nil, gerror.Wrapf(eerr, "encrypt api key failed")
		}
		// g.Map 而非 do 结构体：token_expires_at 需写回 NULL、last_error 清空（口径同 UpdateChannel 换 Key）
		data["encrypted_key"] = encrypted
		data["key_type"] = "apikey"
		data["token_expires_at"] = nil
		data["last_error"] = ""
	}
	if len(data) > 0 {
		if _, err = dao.ChnChannelKeys.Ctx(ctx).
			Where("id", req.KeyID).
			Where("channel_id", req.ChannelID).
			Data(data).
			Update(); err != nil {
			return nil, err
		}
	}

	// 轮换密钥 / 显式重置：清除该 Key 凭证冷却（冷却按 keyID 打标，
	// 不清除则新密钥被调度器跳过到 TTL 到期）
	if (req.ApiKey != nil && *req.ApiKey != "") || req.ResetCooldown {
		dispatchadapter.ClearCredentialCooldownByKey(ctx, req.KeyID)
	}
	dispatchadapter.InvalidateChannel(ctx, req.ChannelID)
	return nil, nil
}

// DeleteChannelKey 删除渠道 Key（级联清理 key_models；最后一个 Key 不允许删，避免渠道无凭证）
func (s *sAdmin) DeleteChannelKey(ctx context.Context, req *v1.ChannelKeyDeleteReq) (*v1.ChannelKeyDeleteRes, error) {
	cnt, err := dao.ChnChannelKeys.Ctx(ctx).Where("channel_id", req.ChannelID).Count()
	if err != nil {
		return nil, err
	}
	if cnt <= 1 {
		return nil, common.NewBusinessError(400, "渠道至少保留一个 Key；如需移除整个渠道请删除渠道")
	}
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.ChnChannelKeyModels.Ctx(ctx).
			Where("key_id", req.KeyID).
			Where("channel_id", req.ChannelID).
			Delete(); err != nil {
			return err
		}
		if _, err := dao.ChnChannelKeys.Ctx(ctx).
			Where("id", req.KeyID).
			Where("channel_id", req.ChannelID).
			Delete(); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	dispatchadapter.InvalidateChannel(ctx, req.ChannelID)
	return nil, nil
}

// SetChannelAbilities 设置渠道模型能力。
//
// 全量替换模式（默认，管理后台手动编辑）：删除缺席模型并连带清理其 key_models 绑定
// （双源一致性：abilities 删除某模型时级联删除 key_models 对应行，防悬空引用）。
//
// 合并模式（merge_mode=true，模型拉取后导入）：upsert 不删除缺席行——否则用 Key2 再
// 导入一次会把 Key1 导入的模型和已填的 cost_ratio 全删掉；已有行保留 cost_ratio /
// enabled / 协议标记，仅当传入 upstream_model 非空时更新映射名。
//
// key_id>0（导入双写）：把这批模型同步 upsert 为该 Key 的 key_models 已映射行
// （先查后插，保留已有 enabled）。
func (s *sAdmin) SetChannelAbilities(ctx context.Context, req *v1.ChannelAbilityBatchReq) (*v1.ChannelAbilityBatchRes, error) {
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if req.MergeMode {
			// 合并导入：ON CONFLICT (channel_id, model_name) 只更新映射名（传入非空时）
			for _, ab := range req.Abilities {
				// 新行一律 enabled=false（未上架）：导入只记录「上游有这个模型」这一事实，
				// 上架是运营的独立决策，须在模型目录里定价后再开。此前硬编码 true，
				// 导致点一次「拉取模型」就把几十个没有定价的模型直接对外上架
				//（未定价模型的请求会被计费预扣拒绝）。
				if _, err := g.DB().Exec(ctx,
					`INSERT INTO chn_abilities (channel_id, model_name, upstream_model, enabled, cost_ratio, supports_responses, chat_via_responses, upstream_protocol, native_protocols, created_at, updated_at)
					 VALUES (?, ?, ?, false, 1.0, false, false, ?, ?::jsonb, now(), now())
					 ON CONFLICT (channel_id, model_name) DO UPDATE SET
					   upstream_model = CASE WHEN EXCLUDED.upstream_model <> '' THEN EXCLUDED.upstream_model ELSE chn_abilities.upstream_model END,
					   upstream_protocol = CASE WHEN EXCLUDED.upstream_protocol <> '' THEN EXCLUDED.upstream_protocol ELSE chn_abilities.upstream_protocol END,
					   native_protocols = CASE WHEN jsonb_array_length(EXCLUDED.native_protocols) > 0 THEN EXCLUDED.native_protocols ELSE chn_abilities.native_protocols END,
					   updated_at = now()`,
					req.ChannelID, ab.ModelName, ab.UpstreamModel, ab.UpstreamProtocol, marshalNativeProtocols(ab.NativeProtocols)); err != nil {
					return err
				}
			}
		} else {
			// 全量替换：先级联清理缺席模型的 key_models 绑定，再删光重建
			keep := make(map[string]bool, len(req.Abilities))
			for _, ab := range req.Abilities {
				keep[ab.ModelName] = true
			}
			if models, mErr := dao.ChnAbilities.Ctx(ctx).Where("channel_id", req.ChannelID).Fields("model_name").Array(); mErr == nil {
				for _, m := range models {
					if !keep[m.String()] {
						if _, dErr := dao.ChnChannelKeyModels.Ctx(ctx).
							Where("channel_id", req.ChannelID).
							Where("model_name", m.String()).
							Delete(); dErr != nil {
							return dErr
						}
					}
				}
			}
			if _, err := dao.ChnAbilities.Ctx(ctx).Where("channel_id", req.ChannelID).Delete(); err != nil {
				return err
			}
			for _, ab := range req.Abilities {
				costRatio := ab.CostRatio
				if costRatio <= 0 {
					costRatio = 1.0
				}
				if _, err := dao.ChnAbilities.Ctx(ctx).Insert(do.ChnAbilities{
					ChannelId:         req.ChannelID,
					ModelName:         ab.ModelName,
					UpstreamModel:     ab.UpstreamModel,
					Enabled:           ab.Enabled,
					CostRatio:         costRatio,
					SupportsResponses: ab.SupportsResponses,
					ChatViaResponses:  ab.ChatViaResponses,
					UpstreamProtocol:  ab.UpstreamProtocol,
					NativeProtocols:   marshalNativeProtocols(ab.NativeProtocols),
				}); err != nil {
					return err
				}
			}
		}

		// 导入双写：按来源 Key 同步 key_models 已映射行（先查后插保留已有 enabled）
		if req.KeyID > 0 {
			for _, ab := range req.Abilities {
				cnt, cErr := dao.ChnChannelKeyModels.Ctx(ctx).
					Where("key_id", req.KeyID).
					Where("model_name", ab.ModelName).
					Count()
				if cErr != nil {
					return cErr
				}
				if cnt > 0 {
					continue
				}
				if _, iErr := dao.ChnChannelKeyModels.Ctx(ctx).Insert(do.ChnChannelKeyModels{
					KeyId:         req.KeyID,
					ChannelId:     req.ChannelID,
					ModelName:     ab.ModelName,
					UpstreamModel: ab.UpstreamModel,
					Enabled:       true,
				}); iErr != nil {
					return iErr
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	dispatchadapter.InvalidateChannel(ctx, req.ChannelID)

	return nil, nil
}

// GetChannelKeyModels 获取某 Key 的模型范围（含未映射占位行与停用行；不含已删除行）
func (s *sAdmin) GetChannelKeyModels(ctx context.Context, req *v1.ChannelKeyModelsGetReq) (*v1.ChannelKeyModelsGetRes, error) {
	var rows []struct {
		ID            int64  `json:"id"`
		ModelName     string `json:"model_name"`
		UpstreamModel string `json:"upstream_model"`
		Enabled       bool   `json:"enabled"`
	}
	err := dao.ChnChannelKeyModels.Ctx(ctx).
		Where("key_id", req.KeyID).
		Where("channel_id", req.ChannelID).
		Fields("id, model_name, upstream_model, enabled").
		Order("model_name").
		Scan(&rows)
	if err != nil {
		return nil, err
	}
	res := &v1.ChannelKeyModelsGetRes{List: make([]v1.ChannelKeyModelsItem, 0, len(rows))}
	for _, r := range rows {
		if r.ModelName != "" {
			res.Wildcard = false
		}
		res.List = append(res.List, v1.ChannelKeyModelsItem{
			ID:            r.ID,
			ModelName:     r.ModelName,
			UpstreamModel: r.UpstreamModel,
			Enabled:       r.Enabled,
		})
	}
	// 无任何已映射行（仅占位行或空表）= 通配：该 Key 服务渠道全部模型
	res.Wildcard = true
	for _, r := range rows {
		if r.ModelName != "" {
			res.Wildcard = false
			break
		}
	}
	return res, nil
}

// SetChannelKeyModels 设置某 Key 的模型范围：整表替换该 Key 的已映射行（model_name<>”）。
// 空列表 = 清空绑定（该 Key 变为通配，服务渠道全部模型——前端必须二次确认后才能这么调）。
// 未映射占位行（model_name=”，拉取产物）不受影响。model_name 必须是渠道 abilities 目录的子集。
func (s *sAdmin) SetChannelKeyModels(ctx context.Context, req *v1.ChannelKeyModelsSetReq) (*v1.ChannelKeyModelsSetRes, error) {
	n, err := dao.ChnChannelKeys.Ctx(ctx).
		Where("id", req.KeyID).
		Where("channel_id", req.ChannelID).
		Count()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, common.NewBusinessError(404, "Key 不存在")
	}

	// 子集校验：key_models.model_name 必须是 abilities.model_name 的子集（双源一致性）
	abilities, err := dao.ChnAbilities.Ctx(ctx).
		Where("channel_id", req.ChannelID).
		Fields("model_name").
		Array()
	if err != nil {
		return nil, err
	}
	abilitySet := make(map[string]bool, len(abilities))
	for _, a := range abilities {
		abilitySet[a.String()] = true
	}
	seen := make(map[string]bool, len(req.Models))
	for _, m := range req.Models {
		if m.ModelName == "" {
			return nil, common.NewBusinessError(400, "模型名不能为空")
		}
		if !abilitySet[m.ModelName] {
			return nil, common.NewBusinessError(400, "模型 "+m.ModelName+" 不在渠道模型目录中，请先在模型能力中添加")
		}
		if seen[m.ModelName] {
			return nil, common.NewBusinessError(400, "模型重复："+m.ModelName)
		}
		seen[m.ModelName] = true
	}

	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// 只替换已映射行；未映射占位行（拉取产物）保留
		if _, err := dao.ChnChannelKeyModels.Ctx(ctx).
			Where("key_id", req.KeyID).
			Where("channel_id", req.ChannelID).
			WhereNot("model_name", "").
			Delete(); err != nil {
			return err
		}
		for _, m := range req.Models {
			if _, err := dao.ChnChannelKeyModels.Ctx(ctx).Insert(do.ChnChannelKeyModels{
				KeyId:         req.KeyID,
				ChannelId:     req.ChannelID,
				ModelName:     m.ModelName,
				UpstreamModel: m.UpstreamModel,
				Enabled:       m.Enabled,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// 孤儿检测（警告不阻止）：abilities 有、但没有任何 Key（显式 ∪ 通配）能服务的模型
	res := &v1.ChannelKeyModelsSetRes{NoKeyModels: channelOrphanModels(ctx, req.ChannelID)}
	dispatchadapter.InvalidateChannel(ctx, req.ChannelID)
	return res, nil
}

// MergeChannelModels 归并渠道模型名（别名归一）。
//
// 为什么必须做成原子接口：前端若用「改 abilities + 改 key_models」两次请求编排，
// 中间会出现 abilities 已是新名、key_models 仍指向旧名的窗口，此时 SetChannelKeyModels
// 的子集校验会直接拒绝，表现为该模型短暂不可调度。
//
// 归并语义（单事务）：
//  1. key_models 绑定改指向 to，原上游名降级为 upstream_model 保留；
//     绑定原本为空时补成 from（或 abilities 里 from 的上游名），保证仍能打到原上游模型。
//  2. abilities 缺 to 时，继承 from 的定价 / 上架 / 协议开关创建。
//  3. 同 Key 已有 to 绑定 → 删掉 from 行（保留已有 to 行），避免唯一索引冲突。
//  4. from 不再被任何 Key 引用 → 从 abilities 删除（别名行清理）。
func (s *sAdmin) MergeChannelModels(ctx context.Context, req *v1.ChannelModelMergeReq) (*v1.ChannelModelMergeRes, error) {
	if n, err := dao.ChnChannels.Ctx(ctx).Where("id", req.ChannelID).Count(); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, common.NewBusinessError(404, "渠道不存在")
	}
	if req.KeyID > 0 {
		n, err := dao.ChnChannelKeys.Ctx(ctx).Where("id", req.KeyID).Where("channel_id", req.ChannelID).Count()
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, common.NewBusinessError(404, "Key 不存在")
		}
	}

	res := &v1.ChannelModelMergeRes{Results: make([]v1.ChannelModelMergeItemResult, 0, len(req.Items))}
	for _, item := range req.Items {
		from, to := strings.TrimSpace(item.FromModel), strings.TrimSpace(item.ToModel)
		r := v1.ChannelModelMergeItemResult{FromModel: from, ToModel: to}
		switch {
		case from == "" || to == "":
			r.Error = "模型名不能为空"
		case from == to:
			r.Error = "源与目标相同"
		default:
			mErr := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
				moved, dup, removed, err := mergeModelNameTx(ctx, tx, req.ChannelID, req.KeyID, from, to)
				r.MovedKeys, r.MergedDup, r.AliasRemoved = moved, dup, removed
				return err
			})
			if mErr != nil {
				r.Error = mErr.Error()
			}
		}
		res.Results = append(res.Results, r)
	}

	dispatchadapter.InvalidateChannel(ctx, req.ChannelID)
	res.NoKeyModels = channelOrphanModels(ctx, req.ChannelID)
	return res, nil
}

// mergeModelNameTx 在事务内完成单个模型名的归并，返回改指向数 / 合并重复数 / 是否清理了别名行
func mergeModelNameTx(ctx context.Context, tx gdb.TX, channelID, keyID int64, from, to string) (moved, dup int, aliasRemoved bool, err error) {
	fromRec, err := tx.Model("chn_abilities").Ctx(ctx).
		Where("channel_id", channelID).Where("model_name", from).One()
	if err != nil {
		return 0, 0, false, err
	}
	hasFrom := !fromRec.IsEmpty()

	toRec, err := tx.Model("chn_abilities").Ctx(ctx).
		Where("channel_id", channelID).Where("model_name", to).One()
	if err != nil {
		return 0, 0, false, err
	}

	// 目标不在目录里：继承源行的定价与开关（源也没有则建停用占位，由运营决定是否上架）
	if toRec.IsEmpty() {
		enabled, cost, sup, chatVia := false, 1.0, false, false
		if hasFrom {
			enabled = fromRec["enabled"].Bool()
			cost = fromRec["cost_ratio"].Float64()
			sup = fromRec["supports_responses"].Bool()
			chatVia = fromRec["chat_via_responses"].Bool()
		}
		if _, err = tx.Exec(`INSERT INTO chn_abilities (channel_id, model_name, upstream_model, enabled, cost_ratio, supports_responses, chat_via_responses, created_at, updated_at)
			 VALUES (?, ?, '', ?, ?, ?, ?, now(), now())
			 ON CONFLICT (channel_id, model_name) DO NOTHING`,
			channelID, to, enabled, cost, sup, chatVia); err != nil {
			return 0, 0, false, err
		}
	}

	// 源行的上游名：绑定自身没写 upstream_model 时用它兜底，保证归并后仍打到原上游模型
	fromUpstream := ""
	if hasFrom {
		fromUpstream = fromRec["upstream_model"].String()
	}

	q := tx.Model("chn_channel_key_models").Ctx(ctx).
		Where("channel_id", channelID).Where("model_name", from)
	if keyID > 0 {
		q = q.Where("key_id", keyID)
	}
	bindings, err := q.All()
	if err != nil {
		return 0, 0, false, err
	}

	for _, b := range bindings {
		rowID := b["id"].Int64()
		kid := b["key_id"].Int64()
		upstream := b["upstream_model"].String()
		if upstream == "" {
			upstream = fromUpstream
			if upstream == "" {
				upstream = from
			}
		}
		existing, cErr := tx.Model("chn_channel_key_models").Ctx(ctx).
			Where("key_id", kid).Where("model_name", to).Count()
		if cErr != nil {
			return moved, dup, aliasRemoved, cErr
		}
		if existing > 0 {
			// 同一 Key 已有目标绑定：保留目标行（它的上游名已被验证可用），删掉待归并行
			if _, dErr := tx.Exec(`DELETE FROM chn_channel_key_models WHERE id=?`, rowID); dErr != nil {
				return moved, dup, aliasRemoved, dErr
			}
			dup++
			continue
		}
		if _, uErr := tx.Exec(`UPDATE chn_channel_key_models SET model_name=?, upstream_model=?, updated_at=now() WHERE id=?`,
			to, upstream, rowID); uErr != nil {
			return moved, dup, aliasRemoved, uErr
		}
		moved++
	}

	// 源模型名已无任何 Key 引用：删除 abilities 里的别名行
	if hasFrom {
		left, cErr := tx.Model("chn_channel_key_models").Ctx(ctx).
			Where("channel_id", channelID).Where("model_name", from).Count()
		if cErr != nil {
			return moved, dup, aliasRemoved, cErr
		}
		if left == 0 {
			if _, dErr := tx.Exec(`DELETE FROM chn_abilities WHERE channel_id=? AND model_name=?`, channelID, from); dErr != nil {
				return moved, dup, aliasRemoved, dErr
			}
			aliasRemoved = true
		}
	}
	return moved, dup, aliasRemoved, nil
}

// channelOrphanModels 返回「abilities 有、但没有任何 Key 能服务」的模型名。
// 渠道内存在通配 Key（active 但无任何已映射行）时并集=全集，恒无孤儿。
func channelOrphanModels(ctx context.Context, channelID int64) []string {
	out := []string{}
	abilities, err := dao.ChnAbilities.Ctx(ctx).Where("channel_id", channelID).Fields("model_name").Array()
	if err != nil || len(abilities) == 0 {
		return out
	}
	bound, err := dao.ChnChannelKeyModels.Ctx(ctx).
		Where("channel_id", channelID).Where("enabled", true).WhereNot("model_name", "").
		Fields("DISTINCT model_name").Array()
	if err != nil {
		return out
	}
	boundSet := make(map[string]bool, len(bound))
	for _, b := range bound {
		boundSet[b.String()] = true
	}
	keyCnt, _ := dao.ChnChannelKeys.Ctx(ctx).Where("channel_id", channelID).Where("status", "active").Count()
	boundKeyCnt, _ := dao.ChnChannelKeyModels.Ctx(ctx).
		Where("channel_id", channelID).WhereNot("model_name", "").
		Fields("DISTINCT key_id").Count()
	if keyCnt > boundKeyCnt {
		return out
	}
	for _, a := range abilities {
		if !boundSet[a.String()] {
			out = append(out, a.String())
		}
	}
	return out
}

// DeleteChannelKeyModel 删除 Key 的单条模型绑定（key_models 行）
func (s *sAdmin) DeleteChannelKeyModel(ctx context.Context, req *v1.ChannelKeyModelDeleteReq) (*v1.ChannelKeyModelDeleteRes, error) {
	_, err := dao.ChnChannelKeyModels.Ctx(ctx).
		Where("id", req.ModelID).
		Where("key_id", req.KeyID).
		Where("channel_id", req.ChannelID).
		Delete()
	if err != nil {
		return nil, err
	}
	dispatchadapter.InvalidateChannel(ctx, req.ChannelID)
	return nil, nil
}

// GetChannelKeys 获取渠道 Key 列表
func (s *sAdmin) GetChannelKeys(ctx context.Context, req *v1.ChannelKeyListReq) (*v1.ChannelKeyListRes, error) {
	var keys []struct {
		ID             int64       `json:"id"`
		Name           string      `json:"name"`
		Status         string      `json:"status"`
		KeyType        string      `json:"key_type"`
		SourceKind     string      `json:"source_kind"`
		Priority       int         `json:"priority"`
		TokenExpiresAt *gtime.Time `json:"token_expires_at"`
		LastUsedAt     *gtime.Time `json:"last_used_at"`
		LastError      string      `json:"last_error"`
		CreatedAt      *gtime.Time `json:"created_at"`
	}

	err := dao.ChnChannelKeys.Ctx(ctx).
		Where("channel_id", req.ChannelID).
		Fields("id, name, status, key_type, source_kind, priority, token_expires_at, last_used_at, last_error, created_at").
		Order("priority DESC, id ASC").
		Scan(&keys)
	if err != nil {
		return nil, err
	}

	list := make([]v1.ChannelKeyItem, len(keys))
	for i, k := range keys {
		item := v1.ChannelKeyItem{
			ID:                k.ID,
			Name:              k.Name,
			Status:            k.Status,
			KeyType:           k.KeyType,
			SourceKind:        k.SourceKind,
			Priority:          k.Priority,
			LastError:         k.LastError,
			CreatedAt:         k.CreatedAt.String(),
			CooldownRemaining: dispatchadapter.CredentialCooldownRemaining(ctx, k.ID),
		}
		if k.LastUsedAt != nil {
			item.LastUsedAt = k.LastUsedAt.String()
		}
		if item.KeyType == "" {
			item.KeyType = "apikey"
		}
		if k.TokenExpiresAt != nil {
			item.TokenExpiresAt = k.TokenExpiresAt.String()
		}
		list[i] = item
	}

	return &v1.ChannelKeyListRes{List: list}, nil
}

// GetChannelAbilities 获取渠道模型能力列表
func (s *sAdmin) GetChannelAbilities(ctx context.Context, req *v1.ChannelAbilitiesGetReq) (*v1.ChannelAbilitiesGetRes, error) {
	var abilities []struct {
		ID                int64   `json:"id" orm:"id"`
		ModelName         string  `json:"model_name" orm:"model_name"`
		UpstreamModel     string  `json:"upstream_model" orm:"upstream_model"`
		Enabled           bool    `json:"enabled" orm:"enabled"`
		CostRatio         float64 `json:"cost_ratio" orm:"cost_ratio"`
		SupportsResponses bool    `json:"supports_responses" orm:"supports_responses"`
		ChatViaResponses  bool    `json:"chat_via_responses" orm:"chat_via_responses"`
		UpstreamProtocol  string  `json:"upstream_protocol" orm:"upstream_protocol"`
		NativeProtocols   string  `json:"native_protocols" orm:"native_protocols"`
	}

	err := dao.ChnAbilities.Ctx(ctx).
		Where("channel_id", req.ChannelID).
		OrderAsc("model_name").
		Scan(&abilities)
	if err != nil {
		return nil, err
	}

	// 转换为具名类型以传递给 batchGetModelHealth
	abilityRecords := make([]abilityRecord, len(abilities))
	for i, a := range abilities {
		abilityRecords[i] = abilityRecord{
			ID:                a.ID,
			ModelName:         a.ModelName,
			UpstreamModel:     a.UpstreamModel,
			Enabled:           a.Enabled,
			CostRatio:         a.CostRatio,
			SupportsResponses: a.SupportsResponses,
			ChatViaResponses:  a.ChatViaResponses,
		}
	}

	// 批量读取模型级健康状态（从 Redis）
	healthMap := s.batchGetModelHealth(ctx, req.ChannelID, abilityRecords)

	list := make([]v1.AbilityItem, len(abilities))
	for i, a := range abilities {
		item := v1.AbilityItem{
			ID:                a.ID,
			ModelName:         a.ModelName,
			UpstreamModel:     a.UpstreamModel,
			Enabled:           a.Enabled,
			CostRatio:         a.CostRatio,
			SupportsResponses: a.SupportsResponses,
			ChatViaResponses:  a.ChatViaResponses,
			UpstreamProtocol:  a.UpstreamProtocol,
			NativeProtocols:   parseNativeProtocols(a.NativeProtocols),
		}

		// 填充健康数据
		if h, ok := healthMap[a.ModelName]; ok {
			item.HealthScore = h.HealthScore
			item.SuccEWMA = h.SuccEWMA
			item.LatencyEWMA = h.LatencyEWMA
			item.BreakerState = h.BreakerState
		}

		list[i] = item
	}

	return &v1.ChannelAbilitiesGetRes{List: list}, nil
}

// ModelHealthData 模型健康数据
type ModelHealthData struct {
	HealthScore  *float64
	SuccEWMA     *float64
	LatencyEWMA  *float64
	BreakerState *int
}

// abilityRecord 能力记录（用于类型匹配）
type abilityRecord struct {
	ID                int64
	ModelName         string
	UpstreamModel     string
	Enabled           bool
	CostRatio         float64
	SupportsResponses bool
	ChatViaResponses  bool
}

// batchGetModelHealth 批量读取模型级健康状态（从 Redis）
// Redis key 模式：
//   - dispatch:v1:health:<channelID>:<model> (HASH) → succ_ewma, lat_ewma
//   - dispatch:v1:breaker:<channelID>:<model> (HASH) → state, half_open_at, first_opened_ms
func (s *sAdmin) batchGetModelHealth(ctx context.Context, channelID int64, abilities []abilityRecord) map[string]*ModelHealthData {
	healthMap := make(map[string]*ModelHealthData)
	if len(abilities) == 0 {
		return healthMap
	}

	redis := g.Redis()
	// 健康分折算口径必须与调度 healthFactor / 维护快照落盘一致（succ^α×100），
	// α 取当前生效的路由策略而非硬编码——策略支持热更新。
	alpha := dispatchadapter.HealthAlpha()
	for _, ab := range abilities {
		healthKey := fmt.Sprintf("dispatch:v1:health:%d:%s", channelID, ab.ModelName)
		breakerKey := fmt.Sprintf("dispatch:v1:breaker:%d:%s", channelID, ab.ModelName)

		data := &ModelHealthData{}

		// 读取健康分数（HGETALL health key）
		healthHash, err := redis.HGetAll(ctx, healthKey)
		if err == nil && !healthHash.IsEmpty() {
			hashMap := healthHash.Map()

			// succ_ewma: 成功率 EWMA (0-1)
			if succEWMAVal, ok := hashMap["succ_ewma"]; ok && succEWMAVal != nil {
				if succStr, ok := succEWMAVal.(string); ok {
					var succEWMA float64
					if _, err := fmt.Sscanf(succStr, "%f", &succEWMA); err == nil && succEWMA >= 0 {
						data.SuccEWMA = &succEWMA
						// 健康分 = succ_ewma^α × 100（与调度 healthFactor 同源）
						healthScore := math.Pow(succEWMA, alpha) * 100
						data.HealthScore = &healthScore
					}
				}
			}

			// lat_ewma: 延迟 EWMA (ms)
			if latEWMAVal, ok := hashMap["lat_ewma"]; ok && latEWMAVal != nil {
				if latStr, ok := latEWMAVal.(string); ok {
					var latEWMA float64
					if _, err := fmt.Sscanf(latStr, "%f", &latEWMA); err == nil && latEWMA >= 0 {
						data.LatencyEWMA = &latEWMA
					}
				}
			}
		}

		// 读取熔断状态（HGET breaker key state）
		stateVal, err := redis.HGet(ctx, breakerKey, "state")
		if err == nil && !stateVal.IsNil() {
			if stateStr := stateVal.String(); stateStr != "" {
				var state int
				if _, err := fmt.Sscanf(stateStr, "%d", &state); err == nil {
					// 0=CLOSED(正常), 1=OPEN(熔断), 2=HALF_OPEN(半开)
					data.BreakerState = &state
				}
			}
		}

		// 只有至少有一个健康指标时才加入 map
		if data.HealthScore != nil || data.SuccEWMA != nil || data.LatencyEWMA != nil || data.BreakerState != nil {
			healthMap[ab.ModelName] = data
		}
	}

	return healthMap
}

// GetProviderDefaultURLs 获取供应商默认 API 地址
func (s *sAdmin) GetProviderDefaultURLs(ctx context.Context, _ *v1.ProviderDefaultURLReq) (*v1.ProviderDefaultURLRes, error) {
	return &v1.ProviderDefaultURLRes{URLs: defaultProviderURLs}, nil
}

// defaultProviderURLs 供应商默认 API 地址
var defaultProviderURLs = map[int]string{
	1: "https://api.openai.com",
	2: "https://api.anthropic.com",
	3: "https://generativelanguage.googleapis.com",
	// 阿里云百炼填裸域名：adaptor 会按 relay 模式自行拼 /compatible-mode/v1/...（OpenAI 兼容）、
	// /apps/anthropic/v1/messages（Claude）、/api/v1/services/aigc/...（图像），
	// 这里若带上 /compatible-mode 会导致路径重复而 404。
	4:  "https://dashscope.aliyuncs.com",
	5:  "https://aip.baidubce.com",
	6:  "https://hunyuan.tencentcloudapi.com",
	7:  "https://open.bigmodel.cn",
	8:  "https://api.deepseek.com",
	9:  "https://api.moonshot.cn",
	10: "https://ark.cn-beijing.volces.com/api",
	11: "https://bedrock-runtime.us-east-1.amazonaws.com",
	12: "", // Azure 需要自行填写，格式 https://{resource}.openai.azure.com
	13: "https://us-central1-aiplatform.googleapis.com",
	14: "https://api.cohere.com",
	15: "https://api.mistral.ai",
	16: "https://api.x.ai",
	// 零一万物 OpenAI 兼容端点，adaptor 自拼 /v1/chat/completions
	18: "https://api.lingyiwanwu.com",
	// 百度千帆 v2：qianfan.baidubce.com/v2/chat/completions
	19: "https://qianfan.baidubce.com",
	// Cloudflare 填裸域名即可：adaptor 自拼 /client/v4/accounts/{id}/ai/v1，
	// account_id 从 ApiKey（token|accountid 格式）解析，无需写在地址里
	20: "https://api.cloudflare.com",
	// Ollama 本地服务，adaptor 自拼 /api/chat
	22: "http://localhost:11434",
	// 硅基流动（国内站；国际站为 api.siliconflow.com）
	25: "https://api.siliconflow.cn",
	// 讯飞 OpenAI 兼容端点是 spark-api-open（注意 -open 后缀），
	// 旧版 spark-api.xf-yun.com 是 WebSocket 协议主机，走这里会 404
	26: "https://spark-api-open.xf-yun.com",
	// OpenRouter：openrouter.ai/api/v1/chat/completions
	27: "https://openrouter.ai/api",
	// XInference 默认本地端口
	28: "http://localhost:9997",
	// MiniMax 国内站（海外站为 api.minimaxi.chat），adaptor 自拼 /v1/text/chatcompletion_v2
	29: "https://api.minimax.chat",
	// 32 = Coze、33 = Dify：渠道已移除，编号永久保留不复用
	// 即梦：适配器拼 /v2/images/generations，无官方对齐端点可验证，需自行填写
	34: "",
	// Codex 直连 chatgpt.com/backend-api/codex/responses（对齐 Codex CLI）
	35: "https://chatgpt.com",
	41: "", // New API 自引用渠道，需自行填写实例地址
	42: "", // Sub2API 渠道，需自行填写实例地址
}

// defaultProviderURL 返回供应商类型的默认 API 地址
func defaultProviderURL(t int) string {
	return defaultProviderURLs[t]
}

// GetChannelHealthTrend 获取渠道健康趋势数据（健康度、延迟在 SQL 层四舍五入取整，避免展示小数）
// 不再返回 stability_score / consecutive_failures：健康体系重写后这两列已停止写入，
// 返回恒定值只会让前端画出两条毫无意义的常量线。
func (s *sAdmin) GetChannelHealthTrend(ctx context.Context, req *v1.ChannelHealthTrendReq) (*v1.ChannelHealthTrendRes, error) {
	var points []v1.HealthTrendPoint
	err := dao.ChnHealthSnapshots.Ctx(ctx).
		Fields("snapshot_at, ROUND(health_score)::int AS health_score, success_rate, ROUND(latency_ms)::int AS latency_ms").
		Where("channel_id", req.ID).
		Where("snapshot_at >= ?", gtime.Now().Add(-time.Duration(req.Hours)*time.Hour)).
		OrderAsc("snapshot_at").
		Scan(&points)
	if err != nil {
		return nil, err
	}

	if points == nil {
		points = []v1.HealthTrendPoint{}
	}

	return &v1.ChannelHealthTrendRes{Points: points}, nil
}

// ResetChannelHealth 重置渠道健康度（渠道可能已修复、重新可用）：落库健康分 80（展示层），
// 并复位熔断 + 成功率 EWMA（调度层），使渠道立即恢复被调度选择的能力。
func (s *sAdmin) ResetChannelHealth(ctx context.Context, req *v1.ChannelResetHealthReq) (*v1.ChannelResetHealthRes, error) {
	// 渠道必须存在
	count, err := dao.ChnChannels.Ctx(ctx).Where("id", req.ID).Count()
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, common.NewBusinessError(404, "渠道不存在")
	}

	// 如果指定了模型名，只重置该模型的健康度
	if req.ModelName != "" {
		// 验证模型能力是否存在
		abilityCount, err := dao.ChnAbilities.Ctx(ctx).
			Where("channel_id", req.ID).
			Where("model_name", req.ModelName).
			Count()
		if err != nil {
			return nil, err
		}
		if abilityCount == 0 {
			return nil, common.NewBusinessError(404, fmt.Sprintf("模型 %s 不存在于该渠道", req.ModelName))
		}

		// 调度层：只复位指定模型的熔断 + 成功率恢复
		dispatchadapter.ResetModelHealth(ctx, req.ID, req.ModelName)
		// 单模型重置不直接写 chn_health_scores（渠道分是全模型聚合值，不能按单模型拍值），
		// 改为请求重算——否则展示分永远停在旧值，管理员会以为重置没生效
		dispatchadapter.RequestHealthSnapshot(req.ID)

		return nil, nil
	}

	// 未指定模型名，重置整个渠道（含所有模型）

	// 展示层：健康分落库为 80（调度不读此表，仅供仪表盘/审计展示；随后的按需重算/
	// 维护快照会按 Redis 实际读值重算，此处只是让界面立即有反馈）
	// stability_score / consecutive_failures 已废弃，不再写入
	affected, err := dao.ChnHealthScores.Ctx(ctx).
		Where("channel_id", req.ID).
		Data(do.ChnHealthScores{
			SuccessRate:  90.00,
			LatencyMs:    0,
			HealthScore:  80.00,
			CalculatedAt: gtime.Now(),
		}).
		UpdateAndGetAffected()
	if err != nil {
		return nil, err
	}
	// 健康分记录缺失时兜底插入（正常情况下创建渠道时已由 InitHealthScore 初始化）
	if affected == 0 {
		_, err = dao.ChnHealthScores.Ctx(ctx).Insert(do.ChnHealthScores{
			ChannelId:    req.ID,
			SuccessRate:  90.00,
			LatencyMs:    0,
			HealthScore:  80.00,
			CalculatedAt: gtime.Now(),
		})
		if err != nil {
			return nil, err
		}
	}

	// 调度层：复位渠道级/模型级熔断 + 成功率恢复，渠道立即恢复被选择能力
	dispatchadapter.ResetChannelHealth(ctx, req.ID)
	// 凭证冷却同属"渠道不可用"状态，且只靠 TTL 自愈、无其它人工出口：
	// 管理员点重置的语义就是"这个渠道我修好了"，只复位熔断不解除冷却等于重置了一半
	// ——渠道会继续以「凭证全部冷却」被整体跳过，界面上却显示健康已恢复。
	if n := dispatchadapter.ClearChannelCredentialCooldown(ctx, req.ID); n > 0 {
		g.Log().Infof(ctx, "[Channel] 渠道 %d 重置健康度，已解除 %d 个 Key 的凭证冷却", req.ID, n)
	}
	// 请求按 Redis 实际读值重算落盘：上面写死的 80 只是调度引擎未组装时的兜底，
	// 重算后会收敛到与调度同源的 0.9^α×100
	dispatchadapter.RequestHealthSnapshot(req.ID)

	return nil, nil
}

// ExportChannels exports channel list to CSV or Excel.
func (s *sAdmin) ExportChannels(ctx context.Context, req *v1.ChannelExportReq) (*v1.ChannelExportRes, error) {
	channelFields := "chn_channels.id, chn_channels.name, chn_channels.type, chn_channels.status, chn_channels.priority, chn_channels.weight, chn_channels.created_at, h.health_score"

	config := export.Config{
		Format:   req.Format,
		Filename: "渠道_" + gtime.Now().Format("Ymd_His"),
		Columns: []export.Column{
			{Field: "id", Header: "ID"},
			{Field: "name", Header: "名称"},
			{Field: "type_name", Header: "供应商类型"},
			{Field: "status", Header: "状态"},
			{Field: "priority", Header: "优先级"},
			{Field: "weight", Header: "权重"},
			{Field: "health_score", Header: "健康分数"},
			{Field: "created_at", Header: "创建时间"},
		},
	}

	return nil, export.GenericExport(ctx, config, func(yield func(map[string]any) bool) {
		// keyset 翻页：导出按优先级倒序展示，游标取 (priority, id) 复合键 ——
		// priority 大量重复，必须带 id 作 tiebreaker，否则同优先级的行会被跳过或重复。
		// PostgreSQL 行值比较 (a, b) < (?, ?) 按字典序逐列比较，与排序方向一致。
		var (
			hasCursor      bool
			cursorPriority int
			cursorID       int64
		)
		for {
			query := dao.ChnChannels.Ctx(ctx).
				LeftJoin("chn_health_scores h ON chn_channels.id = h.channel_id")
			if req.Type > 0 {
				query = query.Where("chn_channels.type", req.Type)
			}
			if req.Status != "" {
				query = query.Where("chn_channels.status", req.Status)
			}
			if req.Search != "" {
				query = query.Where("chn_channels.name LIKE ? OR chn_channels.remark LIKE ?", "%"+req.Search+"%", "%"+req.Search+"%")
			}
			if req.ID > 0 {
				query = query.Where("chn_channels.id", req.ID)
			}
			if req.BaseURL != "" {
				query = query.Where("chn_channels.base_url LIKE ?", "%"+req.BaseURL+"%")
			}
			if req.Model != "" {
				// 与 ListChannels 保持一致：EXISTS 相关子查询避免 JOIN 重复行
				query = query.Where("EXISTS (SELECT 1 FROM chn_abilities WHERE chn_abilities.channel_id = chn_channels.id AND (chn_abilities.model_name LIKE ? OR chn_abilities.upstream_model LIKE ?))", "%"+req.Model+"%", "%"+req.Model+"%")
			}
			if hasCursor {
				query = query.Where("(chn_channels.priority, chn_channels.id) < (?, ?)", cursorPriority, cursorID)
			}
			var batch []struct {
				ID          int64       `json:"id"`
				Name        string      `json:"name"`
				Type        int         `json:"type"`
				Status      string      `json:"status"`
				Priority    int         `json:"priority"`
				Weight      int         `json:"weight"`
				CreatedAt   *gtime.Time `json:"created_at"`
				HealthScore *float64    `json:"health_score"`
			}
			if err := query.Fields(channelFields).OrderDesc("chn_channels.priority").OrderDesc("chn_channels.id").Limit(1000).Scan(&batch); err != nil {
				g.Log().Errorf(ctx, "ExportChannels: query batch failed (cursor priority=%d id=%d): %v", cursorPriority, cursorID, err)
				return
			}
			for _, ch := range batch {
				typeName := providerTypeNames[ch.Type]
				if typeName == "" {
					typeName = fmt.Sprintf("Unknown(%d)", ch.Type)
				}
				healthScore := ""
				if ch.HealthScore != nil {
					healthScore = fmt.Sprintf("%.2f", *ch.HealthScore)
				}
				if !yield(map[string]any{
					"id":           ch.ID,
					"name":         ch.Name,
					"type_name":    typeName,
					"status":       ch.Status,
					"priority":     ch.Priority,
					"weight":       ch.Weight,
					"health_score": healthScore,
					"created_at":   ch.CreatedAt.String(),
				}) {
					return
				}
				cursorPriority, cursorID = ch.Priority, ch.ID
			}
			if len(batch) < 1000 {
				break
			}
			hasCursor = true
		}
	})
}

// marshalNativeProtocols []string → JSONB 字符串（空为 '[]'）
func marshalNativeProtocols(list []string) string {
	if len(list) == 0 {
		return "[]"
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "[]"
	}
	return string(b)
}
