//go:build manual

// 按 Key 趋势（从用量日志聚合）的真实库验证：
//
//	go test -tags manual -run TestChannelKeyTrend ./internal/logic/admin/ -v
package admin

import (
	"context"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/nosql/redis/v2"
	"github.com/gogf/gf/v2/frame/g"

	v1 "github.com/qianfree/team-api/api/admin/v1"
)

func TestChannelKeyTrend(t *testing.T) {
	setupDB(t)
	ctx := context.Background()
	const chID = int64(999995)
	const keyA, keyB = int64(9301), int64(9302)

	// 造数据：KeyA 两成一败、KeyB 一成、一条未归因；都在 1 小时内，命中 5 分钟粒度
	if _, err := g.DB().Exec(ctx, `INSERT INTO chn_channels (id, name, type, base_url, settings)
		VALUES (?, 'key-trend-test', 41, 'https://upstream.test', '{}'::jsonb)`, chID); err != nil {
		t.Fatalf("seed channel: %v", err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO chn_channel_keys (id, channel_id, name, encrypted_key)
		VALUES (?, ?, '官方分组', 'x')`, keyA, chID); err != nil {
		t.Fatalf("seed key: %v", err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, `DELETE FROM bil_usage_logs WHERE channel_id=?`, chID)
		_, _ = g.DB().Exec(ctx, `DELETE FROM chn_channel_keys WHERE channel_id=?`, chID)
		_, _ = g.DB().Exec(ctx, `DELETE FROM chn_channels WHERE id=?`, chID)
	})

	seed := `INSERT INTO bil_usage_logs
		(tenant_id, user_id, channel_id, channel_key_id, model_name, request_id, status, latency_ms, created_at)
		VALUES (0,0,?,?,?,?,?,?,now() - ?::interval)`
	rows := []struct {
		key    int64
		status string
		lat    int
		ago    string
	}{
		{keyA, "success", 100, "40 minutes"},
		{keyA, "error", 0, "38 minutes"},
		{keyA, "success", 300, "36 minutes"},
		{keyB, "success", 200, "30 minutes"},
		{0, "success", 500, "20 minutes"},
	}
	for i, r := range rows {
		if _, err := g.DB().Exec(ctx, seed, chID, r.key, "glm-test", "req-"+string(rune('a'+i)), r.status, r.lat, r.ago); err != nil {
			t.Fatalf("seed usage %d: %v", i, err)
		}
	}

	s := &sAdmin{}
	// 1 小时 → 5 分钟粒度（keyTrendBucket）
	res, err := s.GetChannelKeyTrend(ctx, &v1.ChannelKeyTrendReq{ID: chID, Hours: 1})
	if err != nil {
		t.Fatalf("key trend: %v", err)
	}
	if res.BucketMinutes != 5 {
		t.Errorf("1 小时窗口应为 5 分钟粒度，实际 %d", res.BucketMinutes)
	}
	if len(res.Series) != 3 {
		t.Fatalf("应有 3 个序列（KeyA/KeyB/未归因），实际 %d", len(res.Series))
	}

	byKey := map[int64]*v1.KeyTrendSeries{}
	for i := range res.Series {
		byKey[res.Series[i].KeyID] = &res.Series[i]
	}
	a := byKey[keyA]
	if a == nil {
		t.Fatalf("缺少 KeyA 序列")
	}
	if a.KeyName != "官方分组" {
		t.Errorf("KeyA 名称应来自 chn_channel_keys，实际 %q", a.KeyName)
	}
	if a.Total != 3 || a.Success != 2 {
		t.Errorf("KeyA 应为 3 请求 2 成功，实际 total=%d success=%d", a.Total, a.Success)
	}
	// 每个点都应有合法成功率；错误那条单独成桶或与成功同桶都不影响区间
	for _, p := range a.Points {
		if p.SuccessRate < 0 || p.SuccessRate > 100 {
			t.Errorf("成功率越界：%+v", p)
		}
		if p.Requests <= 0 {
			t.Errorf("空桶不应出现在结果里：%+v", p)
		}
	}

	if b := byKey[keyB]; b == nil || b.KeyName != "已删除的 Key" {
		t.Errorf("KeyB 无 Key 行时名称应为「已删除的 Key」，实际 %+v", b)
	}
	if u := byKey[0]; u == nil || u.KeyName != "未归因" {
		t.Errorf("channel_key_id=0 应显示「未归因」，实际 %+v", u)
	}

	// 粒度为分钟级映射
	if got := keyTrendBucket(3).Minutes(); got != 5 {
		t.Errorf("3h 应 5 分钟，实际 %v", got)
	}
	if got := keyTrendBucket(24).Minutes(); got != 30 {
		t.Errorf("24h 应 30 分钟，实际 %v", got)
	}
	if got := keyTrendBucket(168).Minutes(); got != 60 {
		t.Errorf("168h 应 60 分钟，实际 %v", got)
	}

	// 渠道不存在 → 404 业务错误
	if _, err = s.GetChannelKeyTrend(ctx, &v1.ChannelKeyTrendReq{ID: 987654321, Hours: 1}); err == nil {
		t.Errorf("不存在的渠道应返回错误")
	}
}
