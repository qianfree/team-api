package dispatchadapter

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/helper"
	"github.com/qianfree/team-api/relaykit/dispatch"
)

const (
	catalogRefreshInterval = 5 * time.Second
	catalogInvalidateChan  = keyPrefix + "catalog:invalidate" // pub/sub 频道：渠道/能力变更时发布
	rampNewChannelWindow   = 10 * time.Minute                 // 新建渠道视为爬坡期的窗口

	// jsTaskChannelType JS 任务插件渠道类型（relay/constant.ProviderJSTask，
	// 本地常量避免向底层常量包外的依赖扩散，与 jsplugin/registry.go 同做法）。
	jsTaskChannelType = 43
)

// jsPluginActiveResolver JS 插件激活状态判定（cmd 启动时注入
// jsplugin.PluginActive）：调度目录构建时据此剔除「绑定了未激活插件的 JS 渠道」。
// 未注入（单测/未接线）时不判定，行为与旧版一致。
var jsPluginActiveResolver atomic.Pointer[func(pluginKey string) bool]

// SetJSPluginActiveResolver 注入 JS 插件激活状态判定。传入 nil 清除。
func SetJSPluginActiveResolver(fn func(pluginKey string) bool) {
	p := fn
	jsPluginActiveResolver.Store(&p)
}

// ChannelMeta 转发所需的渠道元数据（调度核心不关心，handler 构造 ChannelSelection 用）。
type ChannelMeta struct {
	ChannelID         int64
	ChannelName       string
	ChannelType       int
	BaseURL           string
	UpstreamModel     string
	IsModelMapped     bool
	Settings          string
	MaxConcurrency    int
	StrictCapacity    bool
	Tier              string
	SupportsResponses bool // 渠道支持 /v1/responses（responses 入站直连 + 调度软偏好）——由渠道级 upstream_protocol 派生
	ChatViaResponses  bool // responses-only 上游：chat 入站经桥接发送 /v1/responses——由渠道级 upstream_protocol 派生
}

// catalogRow 目录加载的原始行（渠道×模型）。
type catalogRow struct {
	ChannelID      int64   `json:"channel_id"`
	ChannelName    string  `json:"channel_name"`
	ChannelType    int     `json:"channel_type"`
	BaseURL        string  `json:"base_url"`
	ModelName      string  `json:"model_name"`
	UpstreamModel  string  `json:"upstream_model"`
	PluginKey      string  `json:"plugin_key"`
	Weight         int     `json:"weight"`
	MaxConcurrency int     `json:"max_concurrency"`
	Settings       string  `json:"settings"`
	Tier           string  `json:"tier"`
	StrictCapacity bool    `json:"strict_capacity"`
	CostRatio      float64 `json:"cost_ratio"`
	CreatedAtMs    int64   `json:"created_at_ms"`
	Capabilities   string  `json:"capabilities"` // 规格能力声明 JSONB 原文（空 = 不限制）
}

// protocolFlagsOf 渠道级 upstream_protocol（settings JSONB）→ SupportsResponses /
// ChatViaResponses 两布尔，取代迁移 000015 的 chn_abilities 渠道×模型级两列。
// Codex 类型结构性 responses-only（adaptor 仅接受 Responses 模式），且 OAuth 建渠道
// 路径不写 settings，故按类型锁定 (true,true)，不依赖 settings 值。
// 另有厂商类型自带原生 Responses 端点（HasNativeResponsesEndpoint，如智谱 /api/v1/responses）：
// 协议由类型决定（不开放渠道级配置），登记即叠加为 SupportsResponses=true；
// 只升不降，且不触碰 ChatViaResponses 桥接语义（存量迁移回填值保持原行为）。
// 用本地极小结构解析单键而非 relay.ParseChannelSettings：后者位于 internal/logic/relay，
// 此处 import 会成环。
func protocolFlagsOf(channelType int, settingsJSON string) (supportsResponses, chatViaResponses bool) {
	if constant.ProviderType(channelType) == constant.ProviderCodex {
		return true, true
	}
	var s struct {
		UpstreamProtocol string `json:"upstream_protocol"`
	}
	if settingsJSON != "" {
		_ = json.Unmarshal([]byte(settingsJSON), &s)
	}
	supportsResponses, chatViaResponses = constant.ProtocolFlags(s.UpstreamProtocol)
	if !supportsResponses && constant.HasNativeResponsesEndpoint(channelType) {
		supportsResponses = true
	}
	return supportsResponses, chatViaResponses
}

// catalogData 一次完整加载的目录数据。
type catalogData struct {
	rows          []catalogRow
	keysByChannel map[int64][]int64 // channelID → active Key ID 列表（升序）
}

// catalogLoader 目录加载函数（可注入假实现做单测）。
type catalogLoader func(ctx context.Context) (*catalogData, error)

// runtimeReader 运行时读值函数（可注入假实现做单测）。
type runtimeReader func(ctx context.Context, channelID int64, model string) RuntimeReadout

// snapshotIndex 构建完成的只读快照索引。
type snapshotIndex struct {
	byModel       map[string][]dispatch.Channel
	meta          map[int64]map[string]ChannelMeta // channelID → model → 转发元数据
	strict        map[int64]int                    // 严格容量渠道 → max_concurrency（供 R4 降级查询）
	channelModels map[int64][]string               // channelID → 服务的模型列表（维护 cron 用）
	// platformByUpstream 上游模型名 → 平台模型名列表（去重升序）。/pjs 分发器把插件
	// 回显的上游名归一成平台名做权限/计费/调度用（调度索引键是 chn_abilities.model_name）。
	platformByUpstream map[string][]string
	// excludedJS 因「绑定的插件未激活」被剔除出目录的 JS 渠道（升序去重）。
	// 与上一份快照对比，集合变化时告警一次——静默剔除会让人找不到渠道去哪了。
	excludedJS []int64
}

// Catalog 实现 dispatch.CatalogPort：渠道目录内存快照，定时刷新 + pub/sub 失效。
// Snapshot 为 O(1) 内存读取，热路径零 DB/Redis 访问（消除 P1）。
type Catalog struct {
	load    catalogLoader
	runtime runtimeReader
	policy  func() *dispatch.RoutingPolicy
	current atomic.Pointer[snapshotIndex]
	refresh chan struct{} // 主动失效信号
	stop    chan struct{}
}

// NewCatalog 构造目录。loader/runtime 传 nil 时使用默认 DB/Redis 实现。
func NewCatalog(policy func() *dispatch.RoutingPolicy, load catalogLoader, runtime runtimeReader) *Catalog {
	c := &Catalog{
		load:    load,
		runtime: runtime,
		policy:  policy,
		refresh: make(chan struct{}, 1),
		stop:    make(chan struct{}),
	}
	if c.load == nil {
		c.load = loadCatalogFromDB
	}
	c.current.Store(&snapshotIndex{
		byModel:            map[string][]dispatch.Channel{},
		meta:               map[int64]map[string]ChannelMeta{},
		strict:             map[int64]int{},
		channelModels:      map[int64][]string{},
		platformByUpstream: map[string][]string{},
	})
	return c
}

// Snapshot 实现 dispatch.CatalogPort：返回某模型的候选渠道快照副本。
// scope 非空时按租户渠道范围过滤。tenantID 预留（租户级模型权限由调用方校验）。
func (c *Catalog) Snapshot(_ context.Context, _ int64, model string, scope []int64) []dispatch.Channel {
	idx := c.current.Load()
	channels := idx.byModel[model]
	if len(channels) == 0 {
		return nil
	}
	out := make([]dispatch.Channel, 0, len(channels))
	for _, ch := range channels {
		if len(scope) > 0 && !containsID(scope, ch.ID) {
			continue
		}
		out = append(out, ch)
	}
	return out
}

// ForwardMeta 返回渠道×模型的转发元数据（MaterializeSelection 构造 ChannelSelection 用）。
func (c *Catalog) ForwardMeta(channelID int64, model string) (ChannelMeta, bool) {
	idx := c.current.Load()
	if byModel, ok := idx.meta[channelID]; ok {
		m, ok := byModel[model]
		return m, ok
	}
	return ChannelMeta{}, false
}

// ModelCapabilitiesUnion 返回该模型在目录全部候选渠道上的逐维度能力并集
// （任一渠道未声明该维度 = 不限制，nil = 全不限制）。供 400 错误提示与
// 管理端展示复用。注意并集是逐维度聚合，跨维度组合可能仍无处可去
// （A 仅 2K、B 仅 30s 时并集同时呈现两者，但 2K@30s 可能失败），
// 仅用于提示性展示，不作为可组合性承诺。
func (c *Catalog) ModelCapabilitiesUnion(model string) *dispatch.ChannelCapabilities {
	idx := c.current.Load()
	var union *dispatch.ChannelCapabilities
	for _, ch := range idx.byModel[model] {
		if ch.Capabilities == nil {
			// 存在未声明能力的渠道 = 全维度不限制，并集整体为 nil
			return nil
		}
		union = dispatch.UnionChannelCapabilities(union, ch.Capabilities)
	}
	return union
}

// StrictLookup 修订 R4：查询渠道是否严格容量及其手动并发上限（供 RedisState 降级）。
func (c *Catalog) StrictLookup(channelID int64) (bool, int) {
	idx := c.current.Load()
	maxConc, ok := idx.strict[channelID]
	return ok, maxConc
}

// ChannelModels 返回渠道 → 服务模型列表的副本（维护 cron 遍历用）。
func (c *Catalog) ChannelModels() map[int64][]string {
	idx := c.current.Load()
	out := make(map[int64][]string, len(idx.channelModels))
	for id, models := range idx.channelModels {
		out[id] = append([]string(nil), models...)
	}
	return out
}

// PlatformNamesByUpstream 按上游模型名（chn_abilities.upstream_model）反查平台模型名
// 列表（升序）。/pjs 分发器用它把插件回显的上游名归一成平台名——调度索引、mdl 权限、
// 计费取价都以平台名为键。无映射渠道时返回 nil。
func (c *Catalog) PlatformNamesByUpstream(upstream string) []string {
	idx := c.current.Load()
	if idx == nil {
		return nil
	}
	return append([]string(nil), idx.platformByUpstream[upstream]...)
}

// ChannelRuntimeState 单个渠道的调度运行状态聚合（管理后台展示用）。
// 数据来源：目录内存快照（每 5s 刷新），与调度器 buildCandidates 使用同一份数据；
// Redis 读值已在 Rebuild 时经 EffectiveBreakerState 做惰性 OPEN→HALF_OPEN 判定。
type ChannelRuntimeState struct {
	Breaker       dispatch.BreakerState // 渠道级熔断状态（同一渠道所有模型取值相同）
	BreakerModels int                   // 处于 OPEN/HALF_OPEN 的模型数量（渠道×模型级汇总）

	// WorstModel / WorstModelScore 健康度最低的模型及其健康分（succ_ewma^α×100，
	// 与渠道聚合分同口径）。渠道分是均值，单个模型全挂会被其余健康模型摊薄——10 个
	// 健康模型 + 1 个挂掉仍能算出 90 分绿灯，最差项让这种情况在列表页直接可见。
	// 取最小值天然免疫冷模型问题：无上报的模型读作满分 1.0，永远不会成为最差项。
	WorstModel      string
	WorstModelScore float64
}

// ChannelRuntimeStates 返回目录快照中各渠道的熔断聚合视图。
// 遍历 byModel 按渠道 ID 去重；渠道级 Breaker 取首次遇到值（各模型行相同），
// 模型级 ModelBreaker 按行计数（同一渠道在 byModel 中每个模型至多出现一次 → 计数即按模型去重）。
// 注意：disabled / 无 enabled 能力的渠道不在快照（loadCatalogFromDB 仅载 c.status='active'），
// 不会出现在返回 map 中——调用方需按运营状态自行区分展示。
// 并发安全：c.current 为 atomic.Pointer，Load() 取到的快照不可变，无锁。
func (c *Catalog) ChannelRuntimeStates() map[int64]ChannelRuntimeState {
	idx := c.current.Load()
	if idx == nil {
		return nil
	}
	type accEntry struct {
		st        ChannelRuntimeState
		worstSucc float64
		found     bool
	}
	acc := make(map[int64]*accEntry)
	for model, chans := range idx.byModel {
		for _, ch := range chans {
			a, ok := acc[ch.ID]
			if !ok {
				a = &accEntry{st: ChannelRuntimeState{Breaker: ch.Breaker}}
				acc[ch.ID] = a
			}
			if ch.ModelBreaker != dispatch.BreakerClosed {
				a.st.BreakerModels++
			}
			// 同分时按模型名取小者：byModel 是 map，遍历顺序随机，不做确定性
			// 打破平局的话，全部模型同分（例如都满分）时每次请求返回的模型名都会跳变。
			if !a.found || ch.SuccEwma < a.worstSucc ||
				(ch.SuccEwma == a.worstSucc && model < a.st.WorstModel) {
				a.found = true
				a.worstSucc = ch.SuccEwma
				a.st.WorstModel = model
			}
		}
	}

	alpha := HealthAlpha()
	out := make(map[int64]ChannelRuntimeState, len(acc))
	for id, a := range acc {
		if a.found {
			a.st.WorstModelScore = math.Pow(clampFloat(a.worstSucc, 0, 1), alpha) * 100
		}
		out[id] = a.st
	}
	return out
}

// ModelAvail 单个模型的渠道可用性视图（工作台「零可用渠道」检测用）。
// Total 为目录快照中承载该模型的 active 渠道数（disabled / 无 enabled 能力的渠道不在快照里），
// Available 为其中渠道级与模型级熔断均为 CLOSED 的渠道数。
// Available=0 且 Total>0 即「配了渠道但一条都用不了」——最容易被大盘总量掩盖的静默故障。
type ModelAvail struct {
	Available int
	Total     int
	Breaking  []ModelBreak
}

// ModelBreak 一条正在熔断的渠道×模型记录。
type ModelBreak struct {
	ChannelID   int64
	ChannelName string
	Model       string
	// ChannelLevel 为 true 表示渠道级熔断（该渠道所有模型都受影响），
	// false 表示仅该模型被隔离（模型级熔断）。
	ChannelLevel bool
	HalfOpen     bool // 处于半开探测态
}

// ModelAvailability 返回目录快照中每个模型的渠道可用性与正在熔断的渠道×模型列表。
// 目录未初始化时返回 nil，调用方按「无数据」处理，不要当成故障。
// 并发安全：current 为 atomic.Pointer，Load() 取到的快照不可变，无锁。
func (c *Catalog) ModelAvailability() map[string]ModelAvail {
	idx := c.current.Load()
	if idx == nil {
		return nil
	}
	out := make(map[string]ModelAvail, len(idx.byModel))
	for model, chans := range idx.byModel {
		av := ModelAvail{Total: len(chans)}
		for _, ch := range chans {
			chOpen := ch.Breaker != dispatch.BreakerClosed
			mdOpen := ch.ModelBreaker != dispatch.BreakerClosed
			if !chOpen && !mdOpen {
				av.Available++
				continue
			}
			av.Breaking = append(av.Breaking, ModelBreak{
				ChannelID:    ch.ID,
				ChannelName:  ch.Name,
				Model:        model,
				ChannelLevel: chOpen,
				HalfOpen: (chOpen && ch.Breaker == dispatch.BreakerHalfOpen) ||
					(!chOpen && ch.ModelBreaker == dispatch.BreakerHalfOpen),
			})
		}
		out[model] = av
	}
	return out
}

// Invalidate 主动触发一次刷新（渠道/能力/Key 管理操作后调用；跨实例走 pub/sub）。
func (c *Catalog) Invalidate() {
	select {
	case c.refresh <- struct{}{}:
	default:
	}
}

// PublishInvalidate 发布跨实例目录失效通知（管理后台写操作后调用）。
func PublishInvalidate(ctx context.Context) {
	_, _ = g.Redis().Publish(ctx, catalogInvalidateChan, "*")
}

// Start 启动定时刷新循环与 pub/sub 失效订阅。
func (c *Catalog) Start(ctx context.Context) {
	// 启动即加载一次,使用独立 context 避免启动阶段 context 取消导致加载失败
	rebuildCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	c.Rebuild(rebuildCtx)
	cancel()

	go c.refreshLoop(ctx)
	go c.subscribeInvalidate(ctx)
}

// Stop 停止后台刷新。
func (c *Catalog) Stop() { close(c.stop) }

func (c *Catalog) refreshLoop(ctx context.Context) {
	ticker := time.NewTicker(catalogRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			// 使用独立 context 避免父 context 取消时中断 DB 查询
			rebuildCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			c.Rebuild(rebuildCtx)
			cancel()
		case <-c.refresh:
			rebuildCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			c.Rebuild(rebuildCtx)
			cancel()
		case <-c.stop:
			return
		}
	}
}

func (c *Catalog) subscribeInvalidate(ctx context.Context) {
	for {
		select {
		case <-c.stop:
			return
		default:
		}
		conn, _, err := g.Redis().Subscribe(ctx, catalogInvalidateChan)
		if err != nil {
			time.Sleep(5 * time.Second)
			continue
		}
		for {
			v, err := conn.Receive(ctx)
			if err != nil {
				break // 重连
			}
			if _, ok := v.Val().(*gredis.Message); ok {
				c.Invalidate()
			}
		}
		conn.Close(ctx)
		time.Sleep(time.Second)
	}
}

// healthOf 从快照中查渠道×模型的健康读值（Redis 降级时沿用 last-known）。
// byModel 每个模型下同一渠道至多一行，线性扫描只发生在降级路径，不影响正常刷新。
func (idx *snapshotIndex) healthOf(channelID int64, model string) (succ, lat float64, ok bool) {
	if idx == nil {
		return 0, 0, false
	}
	for _, ch := range idx.byModel[model] {
		if ch.ID == channelID {
			return ch.SuccEwma, ch.LatEwmaMs, true
		}
	}
	return 0, 0, false
}

// Rebuild 全量重建快照：DB 目录 + Redis 运行时读值合并。
// 加载失败保留上一份快照（last-known，基线方案 §13）。
func (c *Catalog) Rebuild(ctx context.Context) {
	data, err := c.load(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "[Dispatch] 目录加载失败，沿用上一份快照: %v", err)
		return
	}

	prev := c.current.Load()
	pol := c.policy()
	now := time.Now().UnixMilli()
	rampWindowMs := int64(pol.Ramp.WindowSeconds) * 1000

	idx := &snapshotIndex{
		byModel:            make(map[string][]dispatch.Channel),
		meta:               make(map[int64]map[string]ChannelMeta),
		strict:             make(map[int64]int),
		channelModels:      make(map[int64][]string),
		platformByUpstream: make(map[string][]string),
	}
	// 同一渠道的运行时读值按 (channel, model) 缓存，避免同轮重复读
	type rtKey struct {
		ch    int64
		model string
	}
	rtCache := make(map[rtKey]RuntimeReadout)
	degraded, carried := 0, 0

	// JS 任务渠道的插件激活预检：渠道 active + 能力 enabled 只说明「渠道行」可服务，
	// 绑定的插件未启用/无激活版本时渠道实际不可用——不剔除的话它会与正常渠道同池
	// 竞争并胜出，选中后在提交链报「插件未激活」且无渠道级重试（调度会话已结束），
	// 把可用渠道全部饿死。未注入 resolver（单测/未接线）时跳过判定，行为与旧版一致。
	var pluginActive func(pluginKey string) bool
	if fnp := jsPluginActiveResolver.Load(); fnp != nil {
		pluginActive = *fnp
	}
	excludedJS := make(map[int64]struct{})

	for _, row := range data.rows {
		if row.ChannelType == jsTaskChannelType && pluginActive != nil &&
			(row.PluginKey == "" || !pluginActive(row.PluginKey)) {
			excludedJS[row.ChannelID] = struct{}{}
			continue
		}
		rk := rtKey{row.ChannelID, row.ModelName}
		rt, ok := rtCache[rk]
		if !ok {
			if c.runtime != nil {
				rt = c.runtime(ctx, row.ChannelID, row.ModelName)
			} else {
				rt = RuntimeReadout{SuccEwma: 1}
			}
			// Redis 健康读取失败：沿用上一份快照的健康读值。若让乐观默认值 succ=1 落进
			// 新快照，Redis 抖一下就会把全渠道的健康记忆清零（healthFactor 集体回满分），
			// 与注释声称的 last-known 语义相悖。
			if rt.Degraded {
				degraded++
				if succ, lat, found := prev.healthOf(row.ChannelID, row.ModelName); found {
					rt.SuccEwma, rt.LatEwmaMs = succ, lat
					carried++
				}
			}
			rtCache[rk] = rt
		}

		supportsResp, viaResp := protocolFlagsOf(row.ChannelType, row.Settings)
		// 规格能力声明：损坏 JSON（绕过 API 直改 DB）不阻塞整体快照重建，
		// 按不限制（nil）放行并打 ERROR 告警，等待运营修复声明。
		caps, capErr := dispatch.UnmarshalCapabilities(row.Capabilities)
		if capErr != nil {
			g.Log().Errorf(ctx, "[Dispatch] 渠道 %d×模型 %s 的 capabilities JSON 解析失败，按不限制处理（请检查能力声明配置）: %v",
				row.ChannelID, row.ModelName, capErr)
		}
		ch := dispatch.Channel{
			ID:                row.ChannelID,
			Name:              row.ChannelName,
			Tier:              dispatch.Tier(row.Tier),
			BaseWeight:        float64(row.Weight),
			CostRatio:         row.CostRatio,
			SuccEwma:          rt.SuccEwma,
			LatEwmaMs:         rt.LatEwmaMs,
			Inflight:          rt.Inflight,
			SoftLimit:         effectiveSoftLimit(row.MaxConcurrency, rt.Onset429Ewma),
			Breaker:           rt.Breaker,
			ModelBreaker:      rt.ModelBreaker,
			RampElapsedMs:     rampElapsed(now, rt.RecoveredMs, row.CreatedAtMs, rampWindowMs),
			KeyIDs:            data.keysByChannel[row.ChannelID],
			StrictCapacity:    row.StrictCapacity,
			SupportsResponses: supportsResp,
			ChatViaResponses:  viaResp,
			Capabilities:      caps,
		}
		idx.byModel[row.ModelName] = append(idx.byModel[row.ModelName], ch)
		idx.channelModels[row.ChannelID] = append(idx.channelModels[row.ChannelID], row.ModelName)
		// 上游名 → 平台名反向索引（仅映射行：upstream 非空且与平台名不同）
		if row.UpstreamModel != "" && row.UpstreamModel != row.ModelName &&
			!slices.Contains(idx.platformByUpstream[row.UpstreamModel], row.ModelName) {
			idx.platformByUpstream[row.UpstreamModel] = append(idx.platformByUpstream[row.UpstreamModel], row.ModelName)
		}

		if _, ok := idx.meta[row.ChannelID]; !ok {
			idx.meta[row.ChannelID] = make(map[string]ChannelMeta)
		}
		upstream := row.UpstreamModel
		if upstream == "" {
			upstream = row.ModelName
		}
		idx.meta[row.ChannelID][row.ModelName] = ChannelMeta{
			ChannelID:   row.ChannelID,
			ChannelName: row.ChannelName,
			ChannelType: row.ChannelType,
			// base_url 按填写形态归一化成站点根（adaptor 拼 URL 的统一契约），
			// 用户粘贴官方文档地址（常带 /v1、/v1beta 等版本段）时自动纠偏
			BaseURL:           helper.NormalizeBaseURL(row.ChannelType, row.BaseURL, row.Settings),
			UpstreamModel:     upstream,
			IsModelMapped:     row.UpstreamModel != "" && row.UpstreamModel != row.ModelName,
			Settings:          row.Settings,
			MaxConcurrency:    row.MaxConcurrency,
			StrictCapacity:    row.StrictCapacity,
			Tier:              row.Tier,
			SupportsResponses: supportsResp,
			ChatViaResponses:  viaResp,
		}
		if row.StrictCapacity {
			idx.strict[row.ChannelID] = row.MaxConcurrency
		}
	}
	// 反向索引按平台名排序保证确定性（多个渠道把同一上游名映射到不同平台名时取值稳定）
	for up, names := range idx.platformByUpstream {
		slices.Sort(names)
		idx.platformByUpstream[up] = names
	}
	for id := range excludedJS {
		idx.excludedJS = append(idx.excludedJS, id)
	}
	slices.Sort(idx.excludedJS)

	// 剔除集合变化时告警一次（稳定后不再刷屏）：被剔除的渠道在管理后台目录视图里
	// 直接消失，不给日志的话排障时无从知道渠道为何不参与调度
	if prev == nil || !slices.Equal(idx.excludedJS, prev.excludedJS) {
		if len(idx.excludedJS) > 0 {
			g.Log().Warningf(ctx, "[Dispatch] %d 个 JS 任务渠道因绑定的插件未激活被剔除出调度目录（渠道ID: %v）；启用对应插件后自动恢复",
				len(idx.excludedJS), idx.excludedJS)
		} else if len(prev.excludedJS) > 0 {
			g.Log().Info(ctx, "[Dispatch] 此前因插件未激活被剔除的 JS 任务渠道已全部恢复参与调度")
		}
	}

	c.current.Store(idx)
	if degraded > 0 {
		g.Log().Warningf(ctx, "[Dispatch] 目录刷新时 Redis 健康读取降级: %d 个渠道×模型读失败，其中 %d 个已沿用上一份快照的健康读值（其余无历史，按满分处理）",
			degraded, carried)
	}
}

// effectiveSoftLimit softLimit 双来源（基线方案 §8.2）：
// 手动 max_concurrency 优先；未配置时用 429 起始水位自动估计
// softLimit = max(4, floor(onset_ewma × 0.9))；无 429 历史视为无限容量。
func effectiveSoftLimit(manualMaxConcurrency int, onset429Ewma float64) int {
	if manualMaxConcurrency > 0 {
		return manualMaxConcurrency
	}
	if onset429Ewma <= 0 {
		return 0 // 无容量信息，headroomFactor 恒为 1
	}
	return max(4, int(onset429Ewma*0.9))
}

// rampElapsed 计算爬坡状态：熔断恢复或新建渠道在窗口内 → 返回已流逝毫秒；否则 -1。
func rampElapsed(nowMs, recoveredMs, createdMs, windowMs int64) int64 {
	if windowMs <= 0 {
		return -1
	}
	// 熔断恢复优先
	if recoveredMs > 0 && nowMs-recoveredMs < windowMs {
		return nowMs - recoveredMs
	}
	// 新建渠道：创建后 rampNewChannelWindow 内按爬坡处理
	if createdMs > 0 && nowMs-createdMs < min(windowMs, rampNewChannelWindow.Milliseconds()) {
		return nowMs - createdMs
	}
	return -1
}

// loadCatalogFromDB 默认目录加载：三表数据 + 渠道 Key 列表。
// 注意：tier / strict_capacity / cost_ratio 依赖迁移 000014，执行迁移前调用会报错
// （本函数仅在阶段 2 影子模式接线后才会被真实调用）。
func loadCatalogFromDB(ctx context.Context) (*catalogData, error) {
	var rows []catalogRow
	err := dao.ChnAbilities.Ctx(ctx).As("a").
		LeftJoin("chn_channels c ON a.channel_id = c.id").
		Where("a.enabled", true).
		Where("c.status", "active").
		Fields("c.id as channel_id, c.name as channel_name, c.type as channel_type, c.base_url, " +
			"a.model_name, a.upstream_model, " +
			"COALESCE(NULLIF(c.settings::jsonb ->> 'plugin_key', ''), '') as plugin_key, " +
			"c.weight, c.max_concurrency, c.settings, " +
			"c.tier, c.strict_capacity, a.cost_ratio, " +
			// 规格能力声明（迁移 000034）：JSONB 原文载入，快照重建时解析为 dispatch.ChannelCapabilities
			"COALESCE(a.capabilities::text, '') as capabilities, " +
			// 协议能力两列（supports_responses / chat_via_responses，迁移 000015）已上收为
			// 渠道级 settings.upstream_protocol（迁移 000034），由 protocolFlagsOf 派生
			"(EXTRACT(EPOCH FROM c.created_at) * 1000)::bigint as created_at_ms").
		Scan(&rows)
	if err != nil {
		return nil, err
	}

	type keyRow struct {
		ID        int64 `json:"id"`
		ChannelID int64 `json:"channel_id"`
	}
	var keys []keyRow
	err = dao.ChnChannelKeys.Ctx(ctx).
		Where("status", "active").
		Fields("id, channel_id").
		Scan(&keys)
	if err != nil {
		return nil, err
	}
	keysByChannel := make(map[int64][]int64)
	for _, k := range keys {
		keysByChannel[k.ChannelID] = append(keysByChannel[k.ChannelID], k.ID)
	}
	for id := range keysByChannel {
		slices.Sort(keysByChannel[id])
	}
	return &catalogData{rows: rows, keysByChannel: keysByChannel}, nil
}

func containsID(ids []int64, id int64) bool {
	return slices.Contains(ids, id)
}
