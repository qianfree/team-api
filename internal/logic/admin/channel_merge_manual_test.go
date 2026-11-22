//go:build manual

// 归并逻辑的数据层验证：在真实库上开事务，跑完整体回滚，不留下任何数据。
//
//	go test -tags manual -run TestMergeModelNameTx ./internal/logic/admin/ -v
//
// 之所以不用集成测试（起独立服务）：归并是单事务内的 SQL 改写，直接对事务验证
// 更贴近真实行为，也不需要占用端口、绕过登录态。
package admin

import (
	"context"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/os/gctx"
)

// setupDB 把配置搜索路径指回仓库根的 manifest/config（测试 CWD 是包目录）
func setupDB(t *testing.T) {
	t.Helper()
	adapterFile, err := gcfg.NewAdapterFile()
	if err != nil {
		t.Fatalf("new config adapter: %v", err)
	}
	if err = adapterFile.AddPath("../../../manifest/config"); err != nil {
		t.Fatalf("add config path: %v", err)
	}
	gcfg.Instance().SetAdapter(adapterFile)
}

func TestMergeModelNameTx(t *testing.T) {
	setupDB(t)
	ctx := gctx.New()
	db := g.DB()

	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	const channelID = int64(999999)
	const from = "claude-opus-5-5-20250601"
	const to = "claude-opus-5-5"

	// ── 造数据 ──
	// abilities：源行（成本 1.5 / 已上架）与目标行都已存在
	if _, err = tx.Exec(`INSERT INTO chn_abilities (channel_id, model_name, upstream_model, enabled, cost_ratio, supports_responses, chat_via_responses)
		VALUES (?, ?, '', true, 1.5, false, false), (?, ?, '', true, 1.2, false, false)`,
		channelID, from, channelID, to); err != nil {
		t.Fatalf("seed abilities: %v", err)
	}

	// 三个 Key 的绑定：
	//   key1 有上游名覆盖；key2 没有（归并后必须补成 from，否则会打到不存在的上游名）；
	//   key3 的同一 Key 下同时存在 from 与 to（唯一索引冲突场景，应合并而非报错）
	if _, err = tx.Exec(`INSERT INTO chn_channel_key_models (key_id, channel_id, model_name, upstream_model, enabled)
		VALUES (9001, ?, ?, ?, true), (9002, ?, ?, '', true), (9003, ?, ?, '', true), (9003, ?, ?, '', true)`,
		channelID, from, from,
		channelID, from,
		channelID, from,
		channelID, to); err != nil {
		t.Fatalf("seed key_models: %v", err)
	}

	// ── 执行归并（全部 Key）──
	moved, dup, aliasRemoved, err := mergeModelNameTx(ctx, tx, channelID, 0, from, to)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	// key1 / key2 改指向 → moved=2；key3 的 from 与已有 to 冲突 → 合并删除 → dup=1
	if moved != 2 || dup != 1 {
		t.Errorf("counts: got moved=%d dup=%d, want 2/1", moved, dup)
	}
	if !aliasRemoved {
		t.Errorf("别名行应被清理（from 已无引用）")
	}

	// ── 断言绑定 ──
	rows, err := tx.GetAll(`SELECT key_id, upstream_model FROM chn_channel_key_models
		WHERE channel_id=? AND model_name=? ORDER BY key_id`, channelID, to)
	if err != nil {
		t.Fatalf("query bindings: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("归并后应有 3 条 to 绑定（key1/key2/key3），实际 %d", len(rows))
	}
	for _, r := range rows {
		kid := r["key_id"].Int64()
		up := r["upstream_model"].String()
		switch kid {
		case 9001:
			if up != from {
				t.Errorf("key1 应保留原上游名 %s，实际 %q", from, up)
			}
		case 9002:
			if up != from {
				t.Errorf("key2 原本没有上游名，应补成 %s，实际 %q", from, up)
			}
		case 9003:
			// 冲突合并保留已有目标行，它的上游名是空（沿用同名）
			if up != "" {
				t.Errorf("key3 应保留已有目标行的上游名（空），实际 %q", up)
			}
		}
	}

	// ── 断言 abilities ──
	var aliasCount int64
	if aliasCount, err = tx.GetCount(`SELECT COUNT(*) FROM chn_abilities WHERE channel_id=? AND model_name=?`, channelID, from); err != nil {
		t.Fatalf("count alias: %v", err)
	}
	if aliasCount != 0 {
		t.Errorf("源模型名应已从 abilities 删除，实际仍有 %d 行", aliasCount)
	}
	costVal, err := tx.GetValue(`SELECT cost_ratio FROM chn_abilities WHERE channel_id=? AND model_name=?`, channelID, to)
	if err != nil {
		t.Fatalf("read target cost: %v", err)
	}
	if got := costVal.Float64(); got != 1.2 {
		t.Errorf("目标已存在时不应覆盖其定价，期望 1.2，实际 %v", got)
	}
}

// TestMergeModelNameTx_CreatesTarget abilities 缺目标时继承源行的定价与上架状态
func TestMergeModelNameTx_CreatesTarget(t *testing.T) {
	setupDB(t)
	ctx := gctx.New()
	tx, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	const channelID = int64(999998)
	const from = "gpt-5.1-2025-11-01"
	const to = "gpt-5.1"

	if _, err = tx.Exec(`INSERT INTO chn_abilities (channel_id, model_name, upstream_model, enabled, cost_ratio, supports_responses, chat_via_responses)
		VALUES (?, ?, '', false, 0.8, true, false)`, channelID, from); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err = tx.Exec(`INSERT INTO chn_channel_key_models (key_id, channel_id, model_name, upstream_model, enabled)
		VALUES (9101, ?, ?, ?, true)`, channelID, from, from); err != nil {
		t.Fatalf("seed binding: %v", err)
	}

	if _, _, _, err = mergeModelNameTx(ctx, tx, channelID, 0, from, to); err != nil {
		t.Fatalf("merge: %v", err)
	}

	enabledVal, err := tx.GetValue(`SELECT enabled FROM chn_abilities WHERE channel_id=? AND model_name=?`, channelID, to)
	if err != nil {
		t.Fatalf("目标模型未创建：%v", err)
	}
	if enabledVal.Bool() {
		t.Errorf("应继承源行的停用状态，实际 enabled=true")
	}
	costVal2, err := tx.GetValue(`SELECT cost_ratio FROM chn_abilities WHERE channel_id=? AND model_name=?`, channelID, to)
	if err != nil {
		t.Fatalf("read cost: %v", err)
	}
	if got := costVal2.Float64(); got != 0.8 {
		t.Errorf("应继承源行成本比例 0.8，实际 %v", got)
	}
	supVal, err := tx.GetValue(`SELECT supports_responses FROM chn_abilities WHERE channel_id=? AND model_name=?`, channelID, to)
	if err != nil {
		t.Fatalf("read supports_responses: %v", err)
	}
	if !supVal.Bool() {
		t.Errorf("应继承源行的 responses 协议开关")
	}
}

// TestMergeModelNameTx_Batch 批量归并：一次请求里两项指向同一个「尚不存在」的新名。
//
// MergeChannelModels 对每个 item 各开一个事务，所以这里必须用独立事务按顺序执行，
// 才能覆盖「第一项创建了目标行、第二项应识别为已存在而不是再次 INSERT」这条路径。
// 数据用独立 channel_id 造，跑完按 channel_id 清理（无法用整体回滚，因为事务要真实提交）。
func TestMergeModelNameTx_Batch(t *testing.T) {
	setupDB(t)
	ctx := gctx.New()
	db := g.DB()

	const channelID = int64(999997)
	const to = "qwen3-max"
	items := []struct{ from, upstream string }{
		{"qwen3-max-20250601", "qwen3-max-20250601"},
		{"qwen3-max-20250315", "qwen3-max-20250315"},
	}

	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM chn_channel_key_models WHERE channel_id=?`, channelID)
		_, _ = db.Exec(ctx, `DELETE FROM chn_abilities WHERE channel_id=?`, channelID)
	})

	// 两项都属于同一分组（不同版本），此时模型目录里还没有 qwen3-max
	for i, it := range items {
		if _, err := db.Exec(ctx, `INSERT INTO chn_abilities (channel_id, model_name, upstream_model, enabled, cost_ratio, supports_responses, chat_via_responses)
			VALUES (?, ?, ?, true, ?, false, false)`, channelID, it.from, it.upstream, 1.0+float64(i)/10); err != nil {
			t.Fatalf("seed abilities %d: %v", i, err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO chn_channel_key_models (key_id, channel_id, model_name, upstream_model, enabled)
			VALUES (?, ?, ?, ?, true)`, 9200+i, channelID, it.from, it.upstream); err != nil {
			t.Fatalf("seed binding %d: %v", i, err)
		}
	}

	// 逐项独立事务归并，与 MergeChannelModels 的循环一致
	for _, it := range items {
		from := it.from
		if err := db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			_, _, _, err := mergeModelNameTx(ctx, tx, channelID, 0, from, to)
			return err
		}); err != nil {
			t.Fatalf("merge %s: %v", from, err)
		}
	}

	// 两行绑定都应指向 to，且各自保留自己的上游名
	bound, err := db.GetCount(ctx, `SELECT COUNT(*) FROM chn_channel_key_models WHERE channel_id=? AND model_name=?`, channelID, to)
	if err != nil {
		t.Fatalf("count bound: %v", err)
	}
	if bound != 2 {
		t.Errorf("应有两行绑定指向 %s，实际 %d", to, bound)
	}

	// 目标行只应存在一条，且继承第一项（成本 1.0），不会被第二项的 1.1 覆盖
	cnt, err := db.GetCount(ctx, `SELECT COUNT(*) FROM chn_abilities WHERE channel_id=? AND model_name=?`, channelID, to)
	if err != nil {
		t.Fatalf("count target: %v", err)
	}
	if cnt != 1 {
		t.Fatalf("目标模型应只有 1 行，实际 %d", cnt)
	}
	costVal, err := db.GetValue(ctx, `SELECT cost_ratio FROM chn_abilities WHERE channel_id=? AND model_name=?`, channelID, to)
	if err != nil {
		t.Fatalf("read cost: %v", err)
	}
	if got := costVal.Float64(); got != 1.0 {
		t.Errorf("目标行应由第一项创建（成本 1.0），实际 %v", got)
	}

	// 两个旧名都应从目录清理掉
	left, err := db.GetCount(ctx, `SELECT COUNT(*) FROM chn_abilities WHERE channel_id=?`, channelID)
	if err != nil {
		t.Fatalf("count abilities: %v", err)
	}
	if left != 1 {
		t.Errorf("归并后目录应只剩目标行，实际 %d 行", left)
	}
}
