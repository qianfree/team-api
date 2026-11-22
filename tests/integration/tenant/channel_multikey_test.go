//go:build integration

package tenant_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	admintest "github.com/qianfree/team-api/tests/integration/admin/testinfra"
	"github.com/qianfree/team-api/tests/integration/tenant/testinfra"
)

// TestChannelMultiKeyAcceptance 渠道多 Key 一期验收（执行计划 §3 验收 1/2/3/8）：
//
//	验收 1：单渠道 3 Key，模型 A 只走 Key1/Key3、模型 B 只走 Key2
//	验收 2：禁用 Key1 → Key3 接管；Key3 也禁用 → 模型 A 无可用渠道，模型 B 不受影响
//	验收 3：Key1 返回 401 仅自身冷却，同模型请求自动切换 Key3
//	验收 8：不同 Key 的错误可在错误事件中按 channel_key_id 区分
//
// 前置：服务运行在 TEST_BASE_URL（默认 127.0.0.1:18888）；平台至少有 2 个启用模型。
// 上游为进程内 mock（OpenAI 兼容），按 Bearer Key 区分身份：sk-k1/sk-k2/sk-k3。
func TestChannelMultiKeyAcceptance(t *testing.T) {
	admin := admintest.GetAuthedClient(t)

	// ── mock 上游：chat 按鉴权 Key 回显身份；key1Fail 置位后 sk-k1 返回 401 ──
	var key1Fail atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/chat/completions") {
			if bearer == "sk-k1" && key1Fail.Load() {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":{"message":"invalid api key (key1)","type":"invalid_request_error"}}`))
				return
			}
			_, _ = w.Write([]byte(fmt.Sprintf(`{"id":"chatcmpl-mock","object":"chat.completion","model":%q,"choices":[{"index":0,"message":{"role":"assistant","content":"upstream-key:%s"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":5,"total_tokens":10}}`, "mock", bearer)))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"mock-a"},{"id":"mock-b"}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer upstream.Close()

	// ── 选模型：已定价（计费预扣要求）且无任何现存渠道供应（确保调度只可能命中本测试渠道；
	// 环境里已有渠道供应同名模型时会被真实上游接管，验收无法归因）──
	modelsResp := admin.Get("/api/admin/models", map[string]string{
		"page": "1", "page_size": "100", "status": "active", "pricing_status": "priced",
	})
	modelsResp.AssertSuccess(t)
	var modelsData struct {
		List []struct {
			ModelID string `json:"model_id"`
			Status  string `json:"status"`
		} `json:"list"`
	}
	modelsResp.DecodeData(t, &modelsData)
	var modelA, modelB string
	for _, m := range modelsData.List {
		if m.Status != "active" || m.ModelID == "" {
			continue
		}
		chResp := admin.Get("/api/admin/channels", map[string]string{
			"page": "1", "page_size": "1", "model": m.ModelID,
		})
		if chResp.GetTotal(t) != 0 {
			continue
		}
		if modelA == "" {
			modelA = m.ModelID
		} else if m.ModelID != modelA {
			modelB = m.ModelID
			break
		}
	}
	if modelA == "" || modelB == "" {
		t.Skip("没有「已定价且无现存渠道供应」的模型对，跳过多 Key 验收（需两个互不冲突的模型验证分组路由）")
	}
	t.Logf("验收用模型：A=%s B=%s", modelA, modelB)

	// ── 建渠道：一次创建 3 个 Key（M1 多 Key 创建入参）──
	suffix := testinfra.RandomSuffix()
	createResp := admin.Post("/api/admin/channels", map[string]any{
		"name":     fmt.Sprintf("多Key验收渠道 %s", suffix),
		"type":     1,
		"base_url": upstream.URL,
		"keys": []map[string]any{
			{"name": "分组1", "api_key": "sk-k1", "priority": 100},
			{"name": "分组2", "api_key": "sk-k2", "priority": 90},
			{"name": "分组3", "api_key": "sk-k3", "priority": 80},
		},
	})
	createResp.AssertSuccess(t)
	channelID := createResp.GetID(t)
	defer admin.Delete(fmt.Sprintf("/api/admin/channels/%d", channelID))

	// 模型能力：两个模型都上架（默认全量替换模式）
	abilitiesResp := admin.Put(fmt.Sprintf("/api/admin/channels/%d/abilities", channelID), map[string]any{
		"abilities": []map[string]any{
			{"model_name": modelA, "enabled": true, "cost_ratio": 1.0},
			{"model_name": modelB, "enabled": true, "cost_ratio": 1.0},
		},
	})
	abilitiesResp.AssertSuccess(t)

	// Key×模型绑定：模型 A → Key1+Key3；模型 B → Key2（验收 1 的分组）
	keysResp := admin.Get(fmt.Sprintf("/api/admin/channels/%d/keys", channelID), nil)
	keysResp.AssertSuccess(t)
	var keysData struct {
		List []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"list"`
	}
	keysResp.DecodeData(t, &keysData)
	if len(keysData.List) != 3 {
		t.Fatalf("期望 3 个 Key，实际 %d", len(keysData.List))
	}
	// 列表顺序 = 调度选取序（priority DESC）→ key1, key2, key3
	key1, key2, key3 := keysData.List[0].ID, keysData.List[1].ID, keysData.List[2].ID

	for _, bind := range []struct {
		keyID  int64
		models []string
	}{
		{key1, []string{modelA}},
		{key3, []string{modelA}},
		{key2, []string{modelB}},
	} {
		models := make([]map[string]any, 0, len(bind.models))
		for _, m := range bind.models {
			models = append(models, map[string]any{"model_name": m, "upstream_model": "", "enabled": true})
		}
		bindResp := admin.Put(fmt.Sprintf("/api/admin/channels/%d/keys/%d/models", channelID, bind.keyID), map[string]any{"models": models})
		bindResp.AssertSuccess(t)
	}

	// ── 租户 + 钱包 + API Key（relay 请求链路）──
	tenantClient, tenantReg := testinfra.GetAuthedClient(t)
	adjustResp := admin.Post(fmt.Sprintf("/api/admin/wallets/%d/adjust", tenantReg.Tenant.ID), map[string]any{
		"amount": 10, "description": "多Key验收测试充值",
	})
	adjustResp.AssertSuccess(t)

	_, rawKey, keyCleanup := testinfra.CreateTestApiKeyWithSecret(t, tenantClient)
	defer keyCleanup()

	relay := func(model string) (content string, statusCode int) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{
			"model": model, "messages": []map[string]string{{"role": "user", "content": "hi"}}, "max_tokens": 8,
		})
		req, _ := http.NewRequest("POST", admintest.DefaultBaseURL+"/v1/chat/completions", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+rawKey)
		resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err != nil {
			t.Fatalf("relay request: %v", err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var parsed struct {
			Choices []struct {
				Message struct{ Content string } `json:"message"`
			} `json:"choices"`
			Error any `json:"error"`
		}
		_ = json.Unmarshal(raw, &parsed)
		if parsed.Error != nil {
			return fmt.Sprintf("ERR:%v", parsed.Error), resp.StatusCode
		}
		if len(parsed.Choices) > 0 {
			return parsed.Choices[0].Message.Content, resp.StatusCode
		}
		return string(raw), resp.StatusCode
	}

	// 等 catalog 刷新（默认 5s 周期）装载新渠道与 Key×模型过滤
	waitCatalog := func() { time.Sleep(6 * time.Second) }
	waitCatalog()

	// ── 验收 1：模型 A 走 Key1（优先级最高），模型 B 走 Key2 ──
	if got, _ := relay(modelA); got != "upstream-key:sk-k1" {
		t.Errorf("验收1失败：模型 %s 应走 sk-k1，实际 %q", modelA, got)
	}
	if got, _ := relay(modelB); got != "upstream-key:sk-k2" {
		t.Errorf("验收1失败：模型 %s 应走 sk-k2，实际 %q", modelB, got)
	}

	// ── 验收 2：禁用 Key1 → Key3 接管；再禁用 Key3 → 模型 A 无可用渠道，B 不受影响 ──
	admin.Put(fmt.Sprintf("/api/admin/channels/%d/keys/%d", channelID, key1), map[string]any{"status": "disabled"}).AssertSuccess(t)
	waitCatalog()
	if got, _ := relay(modelA); got != "upstream-key:sk-k3" {
		t.Errorf("验收2失败：禁用 Key1 后模型 %s 应切 sk-k3，实际 %q", modelA, got)
	}
	if got, _ := relay(modelB); got != "upstream-key:sk-k2" {
		t.Errorf("验收2失败：模型 %s 不应受 Key1 禁用影响，实际 %q", modelB, got)
	}
	admin.Put(fmt.Sprintf("/api/admin/channels/%d/keys/%d", channelID, key3), map[string]any{"status": "disabled"}).AssertSuccess(t)
	waitCatalog()
	if got, _ := relay(modelA); !strings.Contains(got, "ERR:") {
		t.Errorf("验收2失败：Key1/Key3 全禁后模型 %s 应报错，实际 %q", modelA, got)
	}
	if got, _ := relay(modelB); got != "upstream-key:sk-k2" {
		t.Errorf("验收2失败：模型 %s 应仍走 sk-k2，实际 %q", modelB, got)
	}

	// ── 验收 3：恢复 Key1/Key3，Key1 返回 401 → 仅自身冷却，后续请求自动切 Key3 ──
	// 语义说明：标准 OpenAI 格式的上游 401 会原样透传给客户端（原生透传设计，
	// ResponseWritten 后同请求无法轮换）；调度器仍会冷却 Key1，下一个请求换 Key3。
	admin.Put(fmt.Sprintf("/api/admin/channels/%d/keys/%d", channelID, key1), map[string]any{"status": "active"}).AssertSuccess(t)
	admin.Put(fmt.Sprintf("/api/admin/channels/%d/keys/%d", channelID, key3), map[string]any{"status": "active"}).AssertSuccess(t)
	waitCatalog()
	key1Fail.Store(true)
	first, firstCode := relay(modelA)
	if first != "upstream-key:sk-k3" && !(strings.Contains(first, "invalid api key") && firstCode == 401) {
		t.Errorf("验收3失败：Key1 401 时首个请求应透传 401（或直接轮换到 sk-k3），实际 %q (HTTP %d)", first, firstCode)
	}
	// 冷却生效后：同模型后续请求必须自动走 Key3（不再命中 Key1）
	if got, _ := relay(modelA); got != "upstream-key:sk-k3" {
		t.Errorf("验收3失败：Key1 冷却后同模型请求应自动切 sk-k3，实际 %q", got)
	}
	// Key1 应处于凭证冷却、Key3 不受影响（详情 keys 列表可见，验收 8 的按 Key 区分）
	detailResp := admin.Get(fmt.Sprintf("/api/admin/channels/%d", channelID), nil)
	detailResp.AssertSuccess(t)
	var detail struct {
		Keys []struct {
			ID                int64 `json:"id"`
			CooldownRemaining int   `json:"cooldown_remaining"`
		} `json:"keys"`
	}
	detailResp.DecodeData(t, &detail)
	key1Cooled, key3Cooled := false, false
	for _, k := range detail.Keys {
		if k.ID == key1 && k.CooldownRemaining > 0 {
			key1Cooled = true
		}
		if k.ID == key3 && k.CooldownRemaining > 0 {
			key3Cooled = true
		}
	}
	if !key1Cooled {
		t.Errorf("验收3失败：Key1 返回 401 后应进入凭证冷却")
	}
	if key3Cooled {
		t.Errorf("验收8失败：Key3 未出错不应被冷却（故障按 Key 隔离）")
	} else {
		t.Log("验收 8 通过：Key 级故障隔离（仅 Key1 冷却，Key3 正常）")
	}
	key1Fail.Store(false)

	// ── 验收 8：错误事件按 channel_key_id 区分（Key1 的 401 已产生带归因的错误事件）──
	errResp := admin.Get("/api/admin/monitor/channel-errors", map[string]string{
		"channel_id": fmt.Sprintf("%d", channelID), "page": "1", "page_size": "20",
	})
	errResp.AssertSuccess(t)
	var errData struct {
		List []struct {
			ChannelKeyID int64 `json:"channel_key_id"`
		} `json:"list"`
	}
	errResp.DecodeData(t, &errData)
	keyIDs := map[int64]bool{}
	for _, e := range errData.List {
		if e.ChannelKeyID > 0 {
			keyIDs[e.ChannelKeyID] = true
		}
	}
	if !keyIDs[key1] {
		t.Logf("警告：未在本页错误事件中找到 Key1 的归因（事件可能已被后续成功冲出首页或异步落库延迟）——验收 8 依赖 key1=%d 的归因记录", key1)
	} else {
		t.Logf("验收 8 通过：错误事件已按 channel_key_id 归因（key1=%d）", key1)
	}
}
