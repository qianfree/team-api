package aiassistant

import (
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

// TestConfigFromMapDefaults 空配置回落默认值（与设置注册表 Default 对齐）。
func TestConfigFromMapDefaults(t *testing.T) {
	cfg := configFromMap(nil)
	if cfg.Enabled {
		t.Fatal("默认未启用")
	}
	if cfg.EndpointMode != EndpointModeBase {
		t.Fatalf("端点模式默认 base，得到 %s", cfg.EndpointMode)
	}
	if cfg.MaxTokens != 4096 || cfg.TimeoutMs != 120000 || cfg.HistoryLimit != 40 || cfg.RateLimitPerMin != 30 ||
		cfg.AgentRateLimitPerMin != 120 {
		t.Fatalf("默认值不符: %+v", cfg)
	}
	if cfg.Temperature != 0.7 {
		t.Fatalf("默认温度 0.7，得到 %v", cfg.Temperature)
	}
}

// TestConfigFromMapAgentRateLimit 自动续轮限流独立配置：显式值生效，非法值（负数）回落默认。
func TestConfigFromMapAgentRateLimit(t *testing.T) {
	if cfg := configFromMap(g.Map{"ai_assistant_agent_rate_limit_per_min": "300"}); cfg.AgentRateLimitPerMin != 300 {
		t.Fatalf("显式配置 300 应生效，得到 %d", cfg.AgentRateLimitPerMin)
	}
	if cfg := configFromMap(g.Map{"ai_assistant_agent_rate_limit_per_min": "-1"}); cfg.AgentRateLimitPerMin != 120 {
		t.Fatalf("负数应回落默认 120，得到 %d", cfg.AgentRateLimitPerMin)
	}
	// 0 是合法值（不限制），不能被当成未配置
	if cfg := configFromMap(g.Map{"ai_assistant_agent_rate_limit_per_min": "0"}); cfg.AgentRateLimitPerMin != 0 {
		t.Fatalf("0 应表示不限制并保留，得到 %d", cfg.AgentRateLimitPerMin)
	}
	if AgentRateLimitKey(7) == RateLimitKey(7) {
		t.Fatal("自动续轮与用户请求必须使用不同的限流键")
	}
}

// TestConfigFromMapEndpointMode 非法端点模式回落 base（错配 full 会打到根路径，保守拼接）。
func TestConfigFromMapEndpointMode(t *testing.T) {
	cfg := configFromMap(g.Map{"ai_assistant_endpoint_mode": "full"})
	if cfg.EndpointMode != EndpointModeFull {
		t.Fatalf("full 应原样生效，得到 %s", cfg.EndpointMode)
	}
	cfg = configFromMap(g.Map{"ai_assistant_endpoint_mode": "weird"})
	if cfg.EndpointMode != EndpointModeBase {
		t.Fatalf("非法值应回落 base，得到 %s", cfg.EndpointMode)
	}
}

// TestConfigFromMapInvalidValues 零值/负数回落默认值。
func TestConfigFromMapInvalidValues(t *testing.T) {
	cfg := configFromMap(g.Map{
		"ai_assistant_max_tokens":    10, // 低于下限 → 默认
		"ai_assistant_temperature":   -1, // 负数 → 默认
		"ai_assistant_history_limit": 0,  // 零值 → 默认
	})
	if cfg.MaxTokens != 4096 {
		t.Fatalf("max_tokens 低值应回落默认，得到 %d", cfg.MaxTokens)
	}
	if cfg.Temperature != 0.7 {
		t.Fatalf("负温度应回落默认，得到 %v", cfg.Temperature)
	}
	if cfg.HistoryLimit != 40 {
		t.Fatalf("history_limit 零值应回落默认，得到 %d", cfg.HistoryLimit)
	}
}

// TestConfigValidate 必填校验。
func TestConfigValidate(t *testing.T) {
	cfg := &Config{}
	if err := cfg.Validate(); err == nil {
		t.Fatal("缺端点应报错")
	}
	cfg.BaseURL = "http://x"
	if err := cfg.Validate(); err == nil {
		t.Fatal("缺模型应报错")
	}
	cfg.Model = "m"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("配置齐全不应报错: %v", err)
	}
}

// TestGenerationParams 代码生成模式必须给足输出预算、压低温度，且不改写更严格的配置。
func TestGenerationParams(t *testing.T) {
	// 默认配置（4096 / 0.7）在代码模式下被抬到 10240 / 0.2：
	// 预算只需覆盖「一个分段 + 思考」，再大等于给推理模型的思考开跑道（分段写入是其前提）
	// 预算只需覆盖「一个分段 + 思考」，再大等于给推理模型的思考开跑道（分段写入是其前提）；
	// 字面量锁定这次产品决策，避免被无意改回大预算
	if CodeGenMaxTokens != 10240 {
		t.Fatalf("代码模式输出预算下限应为 10240，实际 %d", CodeGenMaxTokens)
	}
	mt, temp := GenerationParams(4096, 0.7, true)
	if mt != CodeGenMaxTokens || temp != CodeGenTemperature {
		t.Fatalf("代码模式参数不符: %d / %v", mt, temp)
	}
	// 管理员配得更大/更低时沿用其值
	if mt, temp := GenerationParams(32768, 0.05, true); mt != 32768 || temp != 0.05 {
		t.Fatalf("不应覆盖更严格的配置: %d / %v", mt, temp)
	}
	// 管理员配的值在下限与更大之间也只抬到下限
	if mt, _ := GenerationParams(8192, 0.7, true); mt != 10240 {
		t.Fatalf("低于下限应抬到下限: %d", mt)
	}
	// 非代码模式原样返回
	if mt, temp := GenerationParams(4096, 0.7, false); mt != 4096 || temp != 0.7 {
		t.Fatalf("非代码模式不应改动参数: %d / %v", mt, temp)
	}
}
