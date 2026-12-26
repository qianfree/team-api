package common

import (
	"encoding/json"
	"testing"
)

// 任务版用量明细文档：token 三元组落 input/output，素材计量落 facts；
// 与对话族共用 UsageDetailDoc 结构，全零返回 nil
func TestBuildTaskUsageDetailDoc(t *testing.T) {
	// token + 素材计量齐全（火山视频类：报 token + 输出秒数）
	doc := BuildTaskUsageDetailDoc(1200, 340, &TaskMaterialUsage{
		InputVideoSeconds: 5.5,
		OutputSeconds:     6.0,
		Resolution:        "720p",
	}, map[string]float64{"custom_fact": 1})
	if doc == nil {
		t.Fatal("doc = nil, want non-nil")
	}
	if doc.V != UsageDetailVersion || doc.Semantic != "" || doc.Source != "" {
		t.Errorf("doc meta = %+v", doc)
	}
	if doc.Input == nil || doc.Input.Tokens != 1200 || doc.Input.UncachedTokens != 1200 || doc.Input.CacheRead != 0 {
		t.Errorf("doc input = %+v（任务无缓存：uncached 应等于 tokens）", doc.Input)
	}
	if doc.Output == nil || doc.Output.Tokens != 340 {
		t.Errorf("doc output = %+v", doc.Output)
	}
	if doc.Facts["input_video_seconds"] != 5.5 || doc.Facts["output_seconds"] != 6.0 {
		t.Errorf("doc facts = %+v", doc.Facts)
	}
	if doc.Facts["custom_fact"] != 1 {
		t.Errorf("custom facts should pass through, got %+v", doc.Facts)
	}
	// Resolution 是展示字段不是计量，不应进 facts
	if _, ok := doc.Facts["resolution"]; ok {
		t.Error("resolution must not be in facts (展示字段非计量)")
	}

	// JSON 键契约
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	in := m["input"].(map[string]any)
	if in["tokens"] != float64(1200) || in["uncached"] != float64(1200) {
		t.Errorf("json input = %v", in)
	}

	// 只有素材计量（多数任务：midjourney/kling 不报 token）
	materialOnly := BuildTaskUsageDetailDoc(0, 0, &TaskMaterialUsage{InputImageCount: 4}, nil)
	if materialOnly == nil || materialOnly.Input != nil || materialOnly.Output != nil {
		t.Errorf("material-only doc = %+v（token 全零时 input/output 应省略）", materialOnly)
	}
	if materialOnly.Facts["input_image_count"] != 4 {
		t.Errorf("material-only facts = %+v", materialOnly.Facts)
	}

	// MaterialUsage.Facts 与顶层 facts 同键：顶层优先不覆盖（防重复键）
	merged := BuildTaskUsageDetailDoc(0, 0, &TaskMaterialUsage{
		OutputSeconds: 6,
		Facts:         map[string]float64{"output_seconds": 99, "extra": 2},
	}, nil)
	if merged.Facts["output_seconds"] != 6 || merged.Facts["extra"] != 2 {
		t.Errorf("facts merge = %+v（结构化键应优先于透传 facts）", merged.Facts)
	}

	// 全零 → nil（与对话族空文档守卫一致，不落空文档）
	if BuildTaskUsageDetailDoc(0, 0, nil, nil) != nil {
		t.Error("all-zero should yield nil doc")
	}
	if BuildTaskUsageDetailDoc(0, 0, nil, map[string]float64{}) != nil {
		t.Error("empty facts map should yield nil doc")
	}

	// 顶层 facts 单独存在也成文档
	factsOnly := BuildTaskUsageDetailDoc(0, 0, nil, map[string]float64{"audio_seconds": 3.5})
	if factsOnly == nil || factsOnly.Facts["audio_seconds"] != 3.5 {
		t.Errorf("facts-only doc = %+v", factsOnly)
	}
}
