package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/logic/relay"
	"github.com/qianfree/team-api/relay/constant"
)

// FetchChannelUpstreamModels 拉取渠道上游可用模型列表。
//
// 只读探测：用渠道配置的 base_url 与一个可用 Key 请求上游的模型列表接口，
// 结果仅供「添加模型能力」弹窗挑选，不落库、不影响调度目录。
//
// 各家列表协议不一致，按供应商分支：
//   - Gemini：GET /v1beta/models（x-goog-api-key）
//   - Claude：GET /v1/models（x-api-key + anthropic-version）
//   - 其它：GET /v1/models（Bearer，OpenAI 兼容；覆盖 DeepSeek / Moonshot / 智谱 / 各类中转站）
//
// 拉不到时返回可读错误，前端降级为手动输入——不阻断添加流程。
func (s *sAdmin) FetchChannelUpstreamModels(ctx context.Context, req *v1.ChannelUpstreamModelsReq) (*v1.ChannelUpstreamModelsRes, error) {
	type channelRow struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Type     int    `json:"type"`
		BaseURL  string `json:"base_url"`
		Settings string `json:"settings"`
	}

	var ch *channelRow
	if err := dao.ChnChannels.Ctx(ctx).
		Where("id", req.ChannelID).
		Fields("id, name, type, base_url, settings").
		Scan(&ch); err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, common.NewNotFoundError("渠道")
	}

	providerType := constant.ProviderType(ch.Type)
	if !supportsUpstreamModelList(providerType) {
		return nil, common.NewBadRequestError(fmt.Sprintf(
			"「%s」类型渠道没有标准模型列表接口，请手动填写模型名", providerType.String()))
	}

	// 多 Key：各分组可见模型不同（New API 按分组过滤 /v1/models）。key_id=0 遍历全部
	// active Key（priority DESC, id ASC）各拉一次、按 Key 分组返回，单 Key 失败不影响其他。
	type keyRow struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		EncryptedKey string `json:"encrypted_key"`
	}
	keyQuery := dao.ChnChannelKeys.Ctx(ctx).
		Where("channel_id", req.ChannelID).
		Where("status", "active").
		Fields("id, name, encrypted_key").
		Order("priority DESC, id ASC")
	if req.KeyID > 0 {
		keyQuery = keyQuery.Where("id", req.KeyID)
	}
	var keys []keyRow
	if err := keyQuery.Scan(&keys); err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, common.NewBadRequestError("渠道没有可用的 API Key，请先在「凭证」页添加后再获取上游模型")
	}

	// 与测试渠道保持一致的代理开关口径（settings.use_proxy）
	useProxy := false
	if ch.Settings != "" {
		var settings struct {
			UseProxy bool `json:"use_proxy"`
		}
		if json.Unmarshal([]byte(ch.Settings), &settings) == nil {
			useProxy = settings.UseProxy
		}
	}

	fetchOne := func(k keyRow) (list []v1.UpstreamModelItem, protocol string, elapsed int64, err error) {
		apiKey, dErr := relay.DecryptChannelKey(relay.GetEncryptionKey(), k.EncryptedKey)
		if dErr != nil {
			return nil, "", 0, common.NewBadRequestError("解密 API Key 失败")
		}
		start := time.Now()
		list, protocol, err = fetchUpstreamModelList(ctx, providerType, ch.BaseURL, apiKey, useProxy)
		return list, protocol, time.Since(start).Milliseconds(), err
	}

	// 单 Key：保持既有契约（顶层 List；失败直接报错，前端降级手动输入）
	if len(keys) == 1 {
		list, protocol, elapsed, err := fetchOne(keys[0])
		if err != nil {
			g.Log().Warningf(ctx, "[UpstreamModels] 渠道 %s (%d) Key %d 拉取上游模型失败 | 协议: %s | 耗时: %dms | 错误: %v",
				ch.Name, ch.ID, keys[0].ID, protocol, elapsed, err)
			return nil, err
		}
		g.Log().Infof(ctx, "[UpstreamModels] 渠道 %s (%d) Key %d 拉取上游模型成功 | 协议: %s | 数量: %d | 耗时: %dms",
			ch.Name, ch.ID, keys[0].ID, protocol, len(list), elapsed)
		return &v1.ChannelUpstreamModelsRes{
			List:      list,
			Total:     len(list),
			Protocol:  protocol,
			ElapsedMs: elapsed,
			Groups:    []v1.UpstreamModelGroup{{KeyID: keys[0].ID, KeyName: keys[0].Name, List: list, Protocol: protocol, ElapsedMs: elapsed}},
		}, nil
	}

	// 多 Key：逐 Key 拉取，失败记入组错误不中断；顶层字段取首个成功组兜底
	groups := make([]v1.UpstreamModelGroup, 0, len(keys))
	firstOK := -1
	for _, k := range keys {
		gr := v1.UpstreamModelGroup{KeyID: k.ID, KeyName: k.Name}
		list, protocol, elapsed, err := fetchOne(k)
		gr.Protocol, gr.ElapsedMs = protocol, elapsed
		if err != nil {
			gr.Error = err.Error()
			g.Log().Warningf(ctx, "[UpstreamModels] 渠道 %s (%d) Key %d(%s) 拉取失败 | 协议: %s | 耗时: %dms | 错误: %v",
				ch.Name, ch.ID, k.ID, k.Name, protocol, elapsed, err)
		} else {
			gr.List = list
			if firstOK < 0 {
				firstOK = len(groups)
			}
		}
		groups = append(groups, gr)
	}
	res := &v1.ChannelUpstreamModelsRes{Groups: groups}
	if firstOK >= 0 {
		res.List, res.Total = groups[firstOK].List, len(groups[firstOK].List)
		res.Protocol, res.ElapsedMs = groups[firstOK].Protocol, groups[firstOK].ElapsedMs
	}
	g.Log().Infof(ctx, "[UpstreamModels] 渠道 %s (%d) 多 Key 拉取完成 | Key 数: %d | 成功组: %d | 失败组: %d",
		ch.Name, ch.ID, len(keys), func() int {
			n := 0
			for _, gr := range groups {
				if gr.Error == "" {
					n++
				}
			}
			return n
		}(),
		func() int {
			n := 0
			for _, gr := range groups {
				if gr.Error != "" {
					n++
				}
			}
			return n
		}())
	return res, nil
}

// ProbeUpstreamModels 创建渠道前探测上游模型列表（不落库）。
//
// 与 FetchChannelUpstreamModels 共用 fetchUpstreamModelList，差别只在于参数来源：
// 这里拿的是表单里的「类型 + 域名 + 明文 Key」，渠道和 Key 都还没有 ID。
// 任何失败都放进 Res.Error 返回 200，让前端能逐 Key 展示，而不是整批中断。
func (s *sAdmin) ProbeUpstreamModels(ctx context.Context, req *v1.ChannelProbeModelsReq) (*v1.ChannelProbeModelsRes, error) {
	pt := constant.ProviderType(req.Type)
	if !supportsUpstreamModelList(pt) {
		return &v1.ChannelProbeModelsRes{Error: fmt.Sprintf(
			"「%s」类型没有标准模型列表接口，请手动填写模型名", pt.String())}, nil
	}

	baseURL := strings.TrimSpace(req.BaseURL)
	if baseURL == "" {
		baseURL = defaultProviderURL(req.Type)
	}
	if baseURL == "" {
		return &v1.ChannelProbeModelsRes{Error: "未填写 API 地址，且该类型没有内置默认地址"}, nil
	}

	start := time.Now()
	// 代理口径与「渠道测试」「创建后拉取模型」一致，取调用方传入值（向导的启用代理开关）；
	// 此前硬编码 false，国内环境访问官方域名直连不通
	list, protocol, err := fetchUpstreamModelList(ctx, pt, baseURL, strings.TrimSpace(req.ApiKey), req.UseProxy)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		return &v1.ChannelProbeModelsRes{Protocol: protocol, ElapsedMs: elapsed, Error: err.Error()}, nil
	}
	return &v1.ChannelProbeModelsRes{
		List:      list,
		Total:     len(list),
		Protocol:  protocol,
		ElapsedMs: elapsed,
	}, nil
}

// supportsUpstreamModelList 判断该类型渠道是否具备标准模型列表接口。
// 任务/生成类渠道（视频、图像、音乐）只有提交任务与轮询结果接口，没有 /models。
// JS 任务插件渠道除外：它有独立的 base_url + Key，上游通常是 OpenAI 兼容网关
// （默认支持 /v1/models），协议转换由插件完成，模型列表可直接透传拉取；
// 上游真不支持时由 fetchUpstreamModelList 的错误分支降级为手动输入。
func supportsUpstreamModelList(pt constant.ProviderType) bool {
	switch pt {
	case constant.ProviderJimeng, constant.ProviderSora, constant.ProviderKling,
		constant.ProviderSuno, constant.ProviderMidjourney:
		return false
	default:
		return true
	}
}

// fetchUpstreamModelList 按供应商协议请求模型列表，返回（模型列表、协议标识、错误）。
func fetchUpstreamModelList(ctx context.Context, pt constant.ProviderType, baseURL, apiKey string, useProxy bool) ([]v1.UpstreamModelItem, string, error) {
	base := strings.TrimSuffix(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, "", common.NewBadRequestError("渠道未配置 API 地址（base_url），无法获取上游模型列表")
	}

	protocol := "openai"
	reqURL := joinModelsURL(base, "/v1/models")
	headers := map[string]string{
		"Accept":        "application/json",
		"Authorization": "Bearer " + apiKey,
	}

	switch pt {
	case constant.ProviderGemini:
		protocol = "gemini"
		reqURL = joinModelsURL(base, "/v1beta/models") + "?pageSize=1000"
		headers = map[string]string{
			"Accept":         "application/json",
			"x-goog-api-key": apiKey,
		}
	case constant.ProviderClaude:
		protocol = "claude"
		reqURL = joinModelsURL(base, "/v1/models")
		headers = map[string]string{
			"Accept":            "application/json",
			"x-api-key":         apiKey,
			"anthropic-version": "2023-06-01",
		}
	}

	resp, err := doTestHTTPRequest(ctx, "GET", reqURL, headers, nil, useProxy)
	if err != nil {
		return nil, protocol, common.NewBadRequestError(fmt.Sprintf("请求上游失败：%v", err))
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, protocol, common.NewBadRequestError(upstreamModelsDeniedMessage(resp.StatusCode, raw))
	}

	list := parseUpstreamModelList(raw)
	if len(list) == 0 {
		return nil, protocol, common.NewBadRequestError(
			"上游未返回可识别的模型列表（可能不支持该接口），请手动填写模型名")
	}
	return list, protocol, nil
}

// upstreamModelsDeniedMessage 把上游对模型列表接口的拒绝翻译成运营可据以行动的提示。
//
// 只做「翻译」，不改变探测行为。返回结构固定为：一句话原因 + 下一步怎么办，
// 上游原始 message 保留在括号里供对照。各状态码的建议来自实测的中转站行为：
//
//	401/403  Key 无效，或 Key 所属分组无权调用 /v1/models——中转站普遍按分组授权接口，
//	         图像/视频等专项分组往往只开放具体生成接口、不开放模型列表（同站点不同 Key 表现不同）
//	404      地址拼接不上，或该上游（如阿里百炼专属实例）没有标准模型列表接口
//	429      上游限流，稍后重试
func upstreamModelsDeniedMessage(statusCode int, body []byte) string {
	// 上游错误信封里的 message（兼容 OpenAI error.message / 通用 message / error 字符串）
	var env struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &env)
	upstreamMsg := strings.TrimSpace(env.Error.Message)
	if upstreamMsg == "" {
		upstreamMsg = strings.TrimSpace(env.Message)
	}
	if len(upstreamMsg) > 160 {
		upstreamMsg = upstreamMsg[:160] + "…"
	}

	var advice string
	switch {
	case statusCode == http.StatusUnauthorized:
		// 401 是 Key 自身的问题（无效/过期），与分组权限无关——别把运营引向分组配置
		advice = "该 Key 无效或已过期，请检查 Key 是否填对、是否仍有效；也可跳过本步，创建后手动填写模型名"
	case statusCode == http.StatusForbidden:
		// 403：Key 认证通过但无权访问——中转站普遍按分组授权接口，专项分组（图像/视频等）
		// 往往只开放具体生成接口、不开放模型列表（同站点不同 Key 表现不同）
		advice = "Key 有效但无权调用模型列表接口，通常是该 Key 所属分组未开放此接口（图像/视频等专项分组常见）；可跳过本步，创建后手动填写模型名"
	case statusCode == http.StatusNotFound:
		// 不先入为主让运营改地址：实测多数 404 是上游本身没有标准模型列表接口
		advice = "该地址下没有模型列表接口，可能是上游不提供（如部分厂商的专属实例），也可能是地址不对；可跳过本步手动填写模型名"
	case statusCode == http.StatusTooManyRequests:
		advice = "上游限流，稍后重试，或直接跳过本步"
	default:
		advice = "可跳过本步，创建后手动填写模型名"
	}
	if upstreamMsg != "" {
		return fmt.Sprintf("上游拒绝（HTTP %d）：%s。%s", statusCode, upstreamMsg, advice)
	}
	return fmt.Sprintf("上游返回 HTTP %d。%s", statusCode, advice)
}

// joinModelsURL 拼接模型列表地址。
// 中转站与云厂商的 base_url 常已带版本段（https://host/v1、https://open.bigmodel.cn/api/paas/v4、
// https://dashscope.aliyuncs.com/compatible-mode/v1），再拼一次 /v1/models 会得到
// /v1/v1/models 这种 404 地址，所以这里检测 base 是否已有版本段，有则只补 /models。
func joinModelsURL(base, suffix string) string {
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	_, tail := splitVersionSuffix(suffix)
	if hasVersionSegment(base) {
		return base + tail
	}
	return base + suffix
}

// splitVersionSuffix 把 "/v1/models" 拆成 ("/v1", "/models")；没有版本段时返回 ("", suffix)。
func splitVersionSuffix(suffix string) (string, string) {
	i := strings.LastIndex(suffix, "/")
	if i <= 0 {
		return "", suffix
	}
	head, tail := suffix[:i], suffix[i:]
	if !isVersionSegment(head[strings.LastIndex(head, "/")+1:]) {
		return "", suffix
	}
	return head, tail
}

func hasVersionSegment(base string) bool {
	for _, seg := range strings.Split(base, "/") {
		if isVersionSegment(seg) {
			return true
		}
	}
	return false
}

// isVersionSegment 识别 v1 / v4 / v1beta / v2alpha 这类版本段。
func isVersionSegment(seg string) bool {
	s := strings.ToLower(seg)
	if len(s) < 2 || s[0] != 'v' {
		return false
	}
	rest := s[1:]
	i := 0
	for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
		i++
	}
	if i == 0 {
		return false
	}
	rest = rest[i:]
	return rest == "" || rest == "alpha" || rest == "beta"
}

// upstreamModelEntry 兼容各家列表条目的字段差异（OpenAI data[].id / Gemini models[].name）。
type upstreamModelEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Model       string `json:"model"`
	OwnedBy     string `json:"owned_by"`
	OwnedByAlt  string `json:"ownedBy"`
	DisplayName string `json:"display_name"`
}

// parseUpstreamModelList 解析上游返回的 JSON，兼容多种信封结构与数组根。
func parseUpstreamModelList(raw []byte) []v1.UpstreamModelItem {
	var entries []upstreamModelEntry

	var env struct {
		Data   []upstreamModelEntry `json:"data"`
		Models []upstreamModelEntry `json:"models"`
		Result []upstreamModelEntry `json:"result"`
	}
	if err := json.Unmarshal(raw, &env); err == nil {
		switch {
		case len(env.Data) > 0:
			entries = env.Data
		case len(env.Models) > 0:
			entries = env.Models
		case len(env.Result) > 0:
			entries = env.Result
		}
	}

	if len(entries) == 0 {
		var arr []upstreamModelEntry
		if json.Unmarshal(raw, &arr) == nil {
			entries = arr
		}
	}

	if len(entries) == 0 {
		var strs []string
		if json.Unmarshal(raw, &strs) == nil {
			out := make([]v1.UpstreamModelItem, 0, len(strs))
			for _, s := range strs {
				if id := normalizeUpstreamModelID(s); id != "" {
					out = append(out, v1.UpstreamModelItem{ID: id})
				}
			}
			return dedupeAndSortModels(out)
		}
	}

	out := make([]v1.UpstreamModelItem, 0, len(entries))
	for _, e := range entries {
		id := e.ID
		if strings.TrimSpace(id) == "" {
			id = e.Model
		}
		if strings.TrimSpace(id) == "" {
			id = e.Name
		}
		id = normalizeUpstreamModelID(id)
		if id == "" {
			continue
		}
		ownedBy := e.OwnedBy
		if ownedBy == "" {
			ownedBy = e.OwnedByAlt
		}
		out = append(out, v1.UpstreamModelItem{ID: id, OwnedBy: ownedBy})
	}
	return dedupeAndSortModels(out)
}

// normalizeUpstreamModelID 清理模型名：Gemini 返回 models/gemini-2.0-flash，需要去掉前缀。
func normalizeUpstreamModelID(id string) string {
	id = strings.TrimSpace(id)
	id = strings.TrimPrefix(id, "models/")
	return id
}

func dedupeAndSortModels(list []v1.UpstreamModelItem) []v1.UpstreamModelItem {
	seen := make(map[string]bool, len(list))
	out := make([]v1.UpstreamModelItem, 0, len(list))
	for _, m := range list {
		if m.ID == "" || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
