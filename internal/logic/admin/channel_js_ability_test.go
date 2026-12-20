package admin

import (
	"strings"
	"testing"

	"github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/jsplugin"
	"github.com/qianfree/team-api/internal/jsplugin/contract"
)

// jsTestPlugin 构造带支持清单的最小 ActivePlugin 夹具。
func jsTestPlugin(key string, models ...string) *jsplugin.ActivePlugin {
	return &jsplugin.ActivePlugin{
		Key:      key,
		Manifest: &contract.Manifest{Models: models},
	}
}

func ability(model, upstream string, enabled bool) v1.AbilityItem {
	return v1.AbilityItem{ModelName: model, UpstreamModel: upstream, Enabled: enabled}
}

func TestValidateJSPluginAbilities(t *testing.T) {
	cases := []struct {
		name      string
		plugin    *jsplugin.ActivePlugin
		abilities []v1.AbilityItem
		wantErr   bool
		contains  []string // 错误消息须包含的片段
	}{
		{
			name:   "插件为 nil 跳过校验",
			plugin: nil,
			abilities: []v1.AbilityItem{
				ability("wan3.0-video", "whatever", true),
			},
			wantErr: false,
		},
		{
			name:   "空能力清单通过",
			plugin: jsTestPlugin("grsai", "wan-3.0", "minimax-h3"),
		},
		{
			name:   "上游模型在清单内通过",
			plugin: jsTestPlugin("grsai", "wan-3.0", "minimax-h3"),
			abilities: []v1.AbilityItem{
				ability("wan3.0-video", "wan-3.0", true),
				ability("m-h3", "minimax-h3", true),
			},
			wantErr: false,
		},
		{
			name:   "上游模型大小写不敏感",
			plugin: jsTestPlugin("grsai", "wan-3.0"),
			abilities: []v1.AbilityItem{
				ability("wan3.0-video", "WAN-3.0", true),
			},
			wantErr: false,
		},
		{
			name:   "上游模型带空白两侧通过",
			plugin: jsTestPlugin("grsai", "wan-3.0"),
			abilities: []v1.AbilityItem{
				ability("wan3.0-video", "  wan-3.0  ", true),
			},
			wantErr: false,
		},
		{
			name:   "上游留空回落平台名且在清单内通过",
			plugin: jsTestPlugin("grsai", "wan-3.0"),
			abilities: []v1.AbilityItem{
				ability("wan-3.0", "", true),
			},
			wantErr: false,
		},
		{
			name:   "上游留空回落平台名且不在清单内报错",
			plugin: jsTestPlugin("grsai", "wan-3.0"),
			abilities: []v1.AbilityItem{
				ability("wan3.0-video", "", true),
			},
			wantErr:  true,
			contains: []string{"wan3.0-video", "grsai", "wan-3.0"},
		},
		{
			name:   "上游模型不在清单内报错并带清单摘要",
			plugin: jsTestPlugin("grsai", "wan-3.0", "minimax-h3"),
			abilities: []v1.AbilityItem{
				ability("wan3.0-video", "wan3.0-video", true),
			},
			wantErr:  true,
			contains: []string{"wan3.0-video", "grsai", "wan-3.0", "minimax-h3"},
		},
		{
			name:   "禁用行不校验（先停用止血路径）",
			plugin: jsTestPlugin("grsai", "wan-3.0"),
			abilities: []v1.AbilityItem{
				ability("wan3.0-video", "wan3.0-video", false),
			},
			wantErr: false,
		},
		{
			name:   "多个违规聚合并去重",
			plugin: jsTestPlugin("grsai", "wan-3.0"),
			abilities: []v1.AbilityItem{
				ability("m-a", "bad-model-a", true),
				ability("m-b", "bad-model-b", true),
				ability("m-c", "bad-model-a", true),
			},
			wantErr:  true,
			contains: []string{"bad-model-a", "bad-model-b"},
		},
		{
			name:   "违规与合规行混排只报违规项",
			plugin: jsTestPlugin("grsai", "wan-3.0"),
			abilities: []v1.AbilityItem{
				ability("ok", "wan-3.0", true),
				ability("bad", "nope", true),
			},
			wantErr:  true,
			contains: []string{"nope"},
		},
		{
			name:   "支持清单超 5 个折叠为等 N 个",
			plugin: jsTestPlugin("grsai", "m1", "m2", "m3", "m4", "m5", "m6"),
			abilities: []v1.AbilityItem{
				ability("bad", "nope", true),
			},
			wantErr:  true,
			contains: []string{"m1", "等 6 个"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateJSPluginAbilities(c.plugin, c.abilities)
			if c.wantErr {
				if err == nil {
					t.Fatal("err = nil, want 报错")
				}
				for _, frag := range c.contains {
					if !strings.Contains(err.Error(), frag) {
						t.Fatalf("错误消息 %q 缺少片段 %q", err.Error(), frag)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
		})
	}
}

func TestSummarizeSupportedModels(t *testing.T) {
	if got := summarizeSupportedModels(nil); got != "（空）" {
		t.Fatalf("空清单 = %q, want （空）", got)
	}
	if got := summarizeSupportedModels([]string{"a", "b"}); got != "a、b" {
		t.Fatalf("短清单 = %q, want a、b", got)
	}
	got := summarizeSupportedModels([]string{"a", "b", "c", "d", "e", "f"})
	if !strings.Contains(got, "等 6 个") || strings.Contains(got, "f、") {
		t.Fatalf("长清单折叠错误: %q", got)
	}
}
