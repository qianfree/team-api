//go:build manual

// 「拉取即导入」（SetChannelAbilities merge_mode）的真实库验证：临时渠道 → 导入 → 断言 → 清理。
//
//	go test -tags manual -run TestAbilitiesMergeImport ./internal/logic/admin/ -v
package admin

import (
	"context"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/nosql/redis/v2" // InvalidateChannel 会 PublishInvalidate，缺 adapter 会 panic
	"github.com/gogf/gf/v2/frame/g"

	v1 "github.com/qianfree/team-api/api/admin/v1"
)

// mergeImportChannelID 用独立的高位 ID，不与真实渠道 / 其它手工测试的临时渠道冲突
const mergeImportChannelID = int64(999995)

func seedMergeImportChannel(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx,
		`INSERT INTO chn_channels (id, name, type, base_url, settings)
		 VALUES (?, 'merge-import-test', 1, 'https://upstream.test', '{}'::jsonb)`, mergeImportChannelID); err != nil {
		t.Fatalf("seed channel: %v", err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, `DELETE FROM chn_abilities WHERE channel_id=?`, mergeImportChannelID)
		_, _ = g.DB().Exec(ctx, `DELETE FROM chn_channel_key_models WHERE channel_id=?`, mergeImportChannelID)
		_, _ = g.DB().Exec(ctx, `DELETE FROM chn_channels WHERE id=?`, mergeImportChannelID)
	})
}

type abilityRow struct {
	Enabled          bool
	CostRatio        float64
	UpstreamProtocol string
	NativeProtocols  string
}

func readAbilities(t *testing.T) map[string]abilityRow {
	t.Helper()
	rows, err := g.DB().GetAll(context.Background(),
		`SELECT model_name, enabled, cost_ratio, upstream_protocol, native_protocols FROM chn_abilities WHERE channel_id=?`, mergeImportChannelID)
	if err != nil {
		t.Fatalf("read abilities: %v", err)
	}
	out := map[string]abilityRow{}
	for _, r := range rows {
		out[r["model_name"].String()] = abilityRow{
			Enabled:          r["enabled"].Bool(),
			CostRatio:        r["cost_ratio"].Float64(),
			UpstreamProtocol: r["upstream_protocol"].String(),
			NativeProtocols:  r["native_protocols"].String(),
		}
	}
	return out
}

// TestAbilitiesMergeImport 新导入的模型默认不上架；重复导入不改动已有行的上架 / 定价 / 协议。
//
// 回归背景：merge 导入曾把新行硬编码为 enabled=true，点一次「拉取模型」就让几十个
// 没有定价的模型直接对外上架，与向导文案「默认不上架」相反。
func TestAbilitiesMergeImport(t *testing.T) {
	setupDB(t)
	seedMergeImportChannel(t)
	ctx := context.Background()
	s := &sAdmin{}

	// 第一次导入两个新模型
	_, err := s.SetChannelAbilities(ctx, &v1.ChannelAbilityBatchReq{
		ChannelID: mergeImportChannelID,
		MergeMode: true,
		Abilities: []v1.AbilityItem{
			{ModelName: "new-a", UpstreamModel: "new-a"},
			{ModelName: "new-b", UpstreamModel: "new-b"},
		},
	})
	if err != nil {
		t.Fatalf("first import: %v", err)
	}
	got := readAbilities(t)
	if len(got) != 2 {
		t.Fatalf("导入后应有 2 行，实际 %d", len(got))
	}
	for name, row := range got {
		if row.Enabled {
			t.Errorf("新导入的模型 %s 应默认不上架（enabled=false），实际 true——未定价即对外可用", name)
		}
	}

	// 运营上架一个并调整定价，另一个配置协议；然后原样再导入一次（模拟重复点「拉取模型」）
	if _, err = g.DB().Exec(ctx, `UPDATE chn_abilities SET enabled=true, cost_ratio=0.7 WHERE channel_id=? AND model_name='new-a'`, mergeImportChannelID); err != nil {
		t.Fatalf("enable new-a: %v", err)
	}
	if _, err = g.DB().Exec(ctx, `UPDATE chn_abilities SET upstream_protocol='responses', native_protocols='["responses"]'::jsonb WHERE channel_id=? AND model_name='new-b'`, mergeImportChannelID); err != nil {
		t.Fatalf("configure new-b: %v", err)
	}

	// 再导入：含已有的两个 + 一个新模型
	_, err = s.SetChannelAbilities(ctx, &v1.ChannelAbilityBatchReq{
		ChannelID: mergeImportChannelID,
		MergeMode: true,
		Abilities: []v1.AbilityItem{
			{ModelName: "new-a", UpstreamModel: "new-a"},
			{ModelName: "new-b", UpstreamModel: "new-b"},
			{ModelName: "new-c", UpstreamModel: "new-c"},
		},
	})
	if err != nil {
		t.Fatalf("second import: %v", err)
	}
	got = readAbilities(t)
	if len(got) != 3 {
		t.Fatalf("重复导入后应有 3 行，实际 %d", len(got))
	}

	a := got["new-a"]
	if !a.Enabled || a.CostRatio != 0.7 {
		t.Errorf("重复导入不应改动已上架模型的运营决策：enabled=%v cost_ratio=%v，期望 true / 0.7", a.Enabled, a.CostRatio)
	}
	b := got["new-b"]
	if b.Enabled || b.UpstreamProtocol != "responses" || b.NativeProtocols != `["responses"]` {
		t.Errorf("重复导入不应改动已有行的上架状态与协议配置：enabled=%v proto=%q native=%q，期望 false / responses / [\"responses\"]",
			b.Enabled, b.UpstreamProtocol, b.NativeProtocols)
	}
	if c := got["new-c"]; c.Enabled {
		t.Errorf("重复导入引入的新模型 new-c 应默认不上架，实际 true")
	}
}
