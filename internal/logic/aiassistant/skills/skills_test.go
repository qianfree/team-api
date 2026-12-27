package skills

import (
	"strings"
	"testing"

	"github.com/qianfree/team-api/internal/jsplugin"
)

// TestBillingFormulaReferenceDynamic 计费表达式参考动态生成：
// 变量表（KnownVarDocs）与 u() 注册表（KnownFactKeys）都来自代码事实。
func TestBillingFormulaReferenceDynamic(t *testing.T) {
	ref := BillingFormulaSkill{}.Reference()
	for _, want := range []string{"p：", "c：", "image_count", "audio_seconds", "fixed(", "每 1M token"} {
		if !strings.Contains(ref, want) {
			t.Fatalf("参考缺少 %q", want)
		}
	}
}

// TestBillingFormulaValidate 合法/非法公式的校验闭环。
func TestBillingFormulaValidate(t *testing.T) {
	s := BillingFormulaSkill{}
	rep := s.Validate("p*2+c*6")
	if !rep.OK {
		t.Fatalf("合法公式应通过: %+v", rep)
	}
	if len(rep.Preview) == 0 {
		t.Fatal("应返回烟测试算结果")
	}

	rep = s.Validate(`p*2+u("no_such_key")`)
	if rep.OK || !strings.Contains(rep.Error, "no_such_key") {
		t.Fatalf("未注册 u() key 应拒绝: %+v", rep)
	}

	rep = s.Validate("((p*")
	if rep.OK {
		t.Fatal("语法错误应拒绝")
	}

	rep = s.Validate("   ")
	if rep.OK {
		t.Fatal("空表达式应拒绝")
	}
}

// TestJSPluginReferenceBundlesReferences js_plugin 的系统提示词参考 = 工作流 + 工具清单 + 硬规则 +
// 内置插件索引 + 随附的完整契约与 golden 模板。契约与模板每次生成必用，随附可省掉模型
// 「先读再写」的轮次；内置真实厂商插件体积大且只在接入对应厂商时才需要，留在文件空间按需读取。
func TestJSPluginReferenceBundlesReferences(t *testing.T) {
	ref := JSPluginSkill{}.Reference()
	for _, want := range []string{
		// 工具清单
		"list_files", "read_file", "search_text", "outline_code", "update_plan",
		"write_code", "append_code", "edit_code", "replace_lines", "validate_code",
		// 最少轮次工作流的三个机制：同轮并行 / 修改后自动校验 / 附件自带目录
		"同一条回复里一起发起", "自动校验", "附件说明里的目录",
		// 内置插件索引（按需读取的那部分）
		"reference/alibaba/plugin.js", "reference/doubao/plugin.js", "reference/hailuo/plugin.js", "reference/teamapi/plugin.js",
		// 硬规则要点
		"禁止在模块作用域", "默认支持扩展/自定义模型", "extra_models", "宽容",
		"standardVideos", "validateRequest", "升级已有插件", "补丁位",
		"严禁铺垫", "思考从简", "不要在正文里粘贴代码",
	} {
		if !strings.Contains(ref, want) {
			t.Fatalf("参考缺少 %q", want)
		}
	}
	// 随附：契约全文与 golden 模板全文都在提示词里（模型不必再花一轮去读）
	if !strings.Contains(ref, ContractSource()) {
		t.Fatal("完整契约应随附在参考里")
	}
	if !strings.Contains(ref, jsplugin.TemplateSource()) {
		t.Fatal("golden 模板全文应随附在参考里")
	}
	if !strings.Contains(ref, "export const meta = {") {
		t.Fatal("golden 模板源码缺失")
	}
	// 内置真实厂商插件不随附（体积大、按需读取），只给索引
	for _, key := range jsplugin.BuiltinKeys() {
		src, err := jsplugin.BuiltinSource(key)
		if err != nil {
			t.Fatalf("读取内置插件 %s 失败: %v", key, err)
		}
		if strings.Contains(ref, src) {
			t.Fatalf("内置插件 %s 全文不应随附在提示词里", key)
		}
	}
	// 旧说法与实现不符（fetch 从不无条件注入渠道密钥），不得回潮
	if strings.Contains(ref, "由平台注入渠道密钥，插件设置无效") {
		t.Fatal("utils.fetch 鉴权说明应区分同源 / 跨域，不得声称无条件注入渠道密钥")
	}
}

// TestContractSourceCoversRuntimeFacts 契约参考文件（js_plugin_contract.md）承载全部细则，
// 并锁定与宿主运行期行为对齐的要点：标准视频端点契约（standardVideos/decodeVideos，
// 缺失会导致 AI 生成的视频插件不支持 /v1/videos 等标准端点）、fetch 鉴权、query 路由形态、
// multipart 文件处理、错误消息透出口径——按文案写出的插件不得在上线后才暴露问题。
func TestContractSourceCoversRuntimeFacts(t *testing.T) {
	contract := ContractSource()
	if contract == "" {
		t.Fatal("契约参考文件不应为空")
	}
	for _, want := range []string{
		"export const meta", "standardVideos", "decodeVideos", "referenceRoles", "upstreamModel", "平台模型名",
		"failReason", "tasks[].state",
		// utils.fetch 鉴权：仅同源注入渠道密钥，跨域不带鉴权
		"同源", "不带任何鉴权",
		// query 路由只认路径参数、读库不调上游
		"必须带路径参数", "查询串（?id=）读不到",
		// multipart 文件：不承接须显式拒绝，承接用占位符
		"ctx.files", "__fileRef", "静默丢弃",
		// 其余运行期事实
		"renderTasks", // dynamic 批量查询的缺省渲染钩子
		"JSON.parse",  // fetch 的 json 解析依赖响应 Content-Type
		"artifact_storage", "utils.crypto.hmacSHA256", "output_seconds",
	} {
		if !strings.Contains(contract, want) {
			t.Fatalf("契约参考缺少 %q 的说明", want)
		}
	}
	if strings.Contains(contract, "由平台注入渠道密钥，插件设置无效") {
		t.Fatal("utils.fetch 鉴权说明应区分同源 / 跨域，不得声称无条件注入渠道密钥")
	}
	// 契约文件不得残留 Go 字符串拼接语法（由 raw string 抽取而来）
	if strings.Contains(contract, "` + \"") {
		t.Fatal("契约文件残留 Go 字符串拼接痕迹")
	}
}

// TestTemplateSourceAvailable golden 模板作为参考文件独立提供（内容与模板下载端点同源）。
func TestTemplateSourceAvailable(t *testing.T) {
	if jsplugin.TemplateSource() == "" {
		t.Fatal("golden 模板源码为空")
	}
	if !strings.Contains(jsplugin.TemplateSource(), "export const meta") {
		t.Fatal("golden 模板应包含 export const meta")
	}
}

// TestJSPluginValidateTemplate golden 模板自身应通过 dry-run 校验（引擎与契约的基准夹具）。
func TestJSPluginValidateTemplate(t *testing.T) {
	rep := JSPluginSkill{}.Validate(jsplugin.TemplateSource())
	if !rep.OK {
		t.Fatalf("golden 模板应通过校验: %+v", rep)
	}
	if len(rep.Checks) == 0 {
		t.Fatal("应返回检查项清单")
	}
}

// TestJSPluginValidateBadSource 坏源码应 fail。
func TestJSPluginValidateBadSource(t *testing.T) {
	rep := JSPluginSkill{}.Validate("export const notMeta = 1")
	if rep.OK {
		t.Fatalf("缺 meta 的源码应不通过: %+v", rep)
	}
	rep = JSPluginSkill{}.Validate("")
	if rep.OK {
		t.Fatal("空源码应不通过")
	}
}

// TestPromptFor 协议拼装：多技能按序、未知忽略、空入参空串。
func TestPromptFor(t *testing.T) {
	if PromptFor(nil) != "" {
		t.Fatal("空入参应返回空串")
	}
	p := PromptFor([]string{"js_plugin", "billing_formula", "unknown"})
	if !strings.Contains(p, "````formula") || !strings.Contains(p, "````js") {
		t.Fatal("协议应包含两个技能的围栏标记")
	}
	// billing_formula 在前（字母序）
	if strings.Index(p, "【技能：计费表达式生成】") > strings.Index(p, "【技能：JS 插件代码生成】") {
		t.Fatal("技能参考应按字母序拼接")
	}
}

// TestRegistryGetAndGetKeys 注册表可用性。
func TestRegistryGetAndGetKeys(t *testing.T) {
	if _, ok := Get("billing_formula"); !ok {
		t.Fatal("billing_formula 应已注册")
	}
	if _, ok := Get("nope"); ok {
		t.Fatal("未注册 key 应返回 false")
	}
	if keys := Keys(); len(keys) != 2 {
		t.Fatalf("应有 2 个技能，得到 %v", keys)
	}
}
