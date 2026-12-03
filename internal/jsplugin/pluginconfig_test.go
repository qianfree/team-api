package jsplugin

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"github.com/qianfree/team-api/internal/jsplugin/contract"
	"github.com/qianfree/team-api/internal/testutil"
)

// 掩码/空值保持语义是加密配置的生命线：判断必须发生在加密之前。
// 历史缺陷：configValueFromAny 先返回密文，UpdateConfig 再拿密文比对掩码，
// 恒不相等 → 整表单保存把真实密钥静默替换成 "********" 的密文。
func TestKeepCurrentValue(t *testing.T) {
	enc := contract.ConfigField{Key: "secret", Type: "string", Encrypted: true}
	plain := contract.ConfigField{Key: "name", Type: "string"}

	cases := []struct {
		name  string
		field contract.ConfigField
		value any
		want  bool
	}{
		{"加密字段掩码保持", enc, "********", true},
		{"加密字段空串保持", enc, "", true},
		{"加密字段空白串保持", enc, "   ", true},
		{"加密字段新值覆盖", enc, "new-secret", false},
		{"加密字段非字符串不保持", enc, 123, false},
		{"明文字段掩码保持", plain, "********", true},
		{"明文字段空串清空", plain, "", false},
		{"明文字段新值覆盖", plain, "hello", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := keepCurrentValue(c.field, c.value); got != c.want {
				t.Fatalf("keepCurrentValue(%v, %v) = %v, want %v", c.field.Key, c.value, got, c.want)
			}
		})
	}
}

// int 型配置校验：兼容 json.Number（GoFrame ghttp UseNumber 反序列化结果）、整型、整数 float64 与数字字符串，
// 拒绝非数字字符串与小数。
func TestConfigValueFromAnyIntValidation(t *testing.T) {
	ctx := t.Context()
	field := contract.ConfigField{Key: "limit", Type: "int"}

	if str, err := configValueFromAny(ctx, field, json.Number("5")); err != nil || str != "5" {
		t.Fatalf("json.Number 整数应转为 5，得到 %q err=%v", str, err)
	}
	if _, err := configValueFromAny(ctx, field, json.Number("5.5")); err == nil {
		t.Fatal("json.Number 小数应报错")
	}
	if str, err := configValueFromAny(ctx, field, int(5)); err != nil || str != "5" {
		t.Fatalf("int 输入应转为 5，得到 %q err=%v", str, err)
	}
	if str, err := configValueFromAny(ctx, field, int64(-10)); err != nil || str != "-10" {
		t.Fatalf("int64 输入应转为 -10，得到 %q err=%v", str, err)
	}
	if str, err := configValueFromAny(ctx, field, float64(42)); err != nil || str != "42" {
		t.Fatalf("float64 整数输入应转为 42，得到 %q err=%v", str, err)
	}
	if _, err := configValueFromAny(ctx, field, float64(5.5)); err == nil {
		t.Fatal("float64 小数应报错")
	}
	if str, err := configValueFromAny(ctx, field, " 7 "); err != nil || str != "7" {
		t.Fatalf("数字字符串应归一为 7，得到 %q err=%v", str, err)
	}
	if _, err := configValueFromAny(ctx, field, "abc"); err == nil {
		t.Fatal("非数字字符串应报错，而不是原样入库")
	}
	if _, err := configValueFromAny(ctx, field, true); err == nil {
		t.Fatal("布尔值应报错")
	}
}

// 回归测试：int 型的写入-读取往返。存储串必须是合法 JSON 数字，
// 否则 parseConfigValue 的 json.Unmarshal 会失败并静默归 0。
func TestConfigValueFromAnyIntRoundTrip(t *testing.T) {
	ctx := t.Context()
	field := contract.ConfigField{Key: "limit", Type: "int"}

	cases := []struct {
		name  string
		input any
		want  string // 期望存储串；空串表示应报错
	}{
		// "+5"/"05" 能过 strconv.ParseInt，但不是合法 JSON 数字，必须 FormatInt 归一化后入库
		{name: "带加号字符串归一", input: "+5", want: "5"},
		{name: "前导零字符串归一", input: "05", want: "5"},
		{name: "负数字符串归一", input: " -12 ", want: "-12"},
		// uint 超出 int 范围：入库后读取侧按有符号解析必然失败，必须在写入侧拦截
		{name: "uint64 超范围", input: uint64(1) << 63},
		{name: "uint 超范围", input: uint(1) << 63},
		// float64 整数值越界：直接 int64 强转会静默溢出（2^63 恰为 float64(MaxInt64) 的向上取整值）
		{name: "float64 超上界", input: 9.223372036854775808e18},
		{name: "float64 超下界", input: -1.8446744073709551616e19},
		{name: "float32 超上界", input: float32(9.223372036854775808e18)},
	}
	for _, tc := range cases {
		str, err := configValueFromAny(ctx, field, tc.input)
		if tc.want == "" {
			if err == nil {
				t.Fatalf("%s: 应报错，得到 %q", tc.name, str)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: 报错 %v", tc.name, err)
		}
		if str != tc.want {
			t.Fatalf("%s: 存储 %q != %q（读取侧将无法还原）", tc.name, str, tc.want)
		}
	}

	// 边界值本身应可写可读：MinInt64 是 int64 唯一能落的 -2^63
	if str, err := configValueFromAny(ctx, field, float64(math.MinInt64)); err != nil || str != "-9223372036854775808" {
		t.Fatalf("MinInt64 边界应通过，得到 %q err=%v", str, err)
	}
	if got := parseConfigValue("int", "-9223372036854775808"); got != math.MinInt64 {
		t.Fatalf("MinInt64 往返失败，得到 %v", got)
	}
}

// json 型配置读写协议：字符串形态（前端 textarea 的 JSON 文本）透传而非二次 Marshal；
// ParseConfigModels 兼容 JSON 数组文本（json 型 modelsFromConfig 的扩展模型清单）。
func TestConfigValueFromAnyJSONText(t *testing.T) {
	ctx := t.Context()
	field := contract.ConfigField{Key: "extra", Type: "json"}

	if str, err := configValueFromAny(ctx, field, `["m1", "m2"]`); err != nil || str != `["m1", "m2"]` {
		t.Fatalf("JSON 文本应透传，得到 %q err=%v", str, err)
	}
	if _, err := configValueFromAny(ctx, field, `["m1", `); err == nil {
		t.Fatal("非法 JSON 文本应报错")
	}
	if str, err := configValueFromAny(ctx, field, map[string]any{"a": 1}); err != nil || str != `{"a":1}` {
		t.Fatalf("对象应 Marshal，得到 %q err=%v", str, err)
	}
	// 往返：读取侧解出数组而非字符串
	arr, ok := parseConfigValue("json", `["m1","m2"]`).([]any)
	if !ok || len(arr) != 2 || arr[0] != "m1" {
		t.Fatalf("json 往返异常: %#v", arr)
	}
	// ParseConfigModels 兼容 JSON 数组文本（含前后空白）
	models, err := contract.ParseConfigModels(` ["m1", "m2"] `)
	if err != nil || len(models) != 2 || models[0] != "m1" || models[1] != "m2" {
		t.Fatalf("数组文本解析异常: %v err=%v", models, err)
	}
	// 非数组文本保持宽松拆分（text 型扩展模型的既有语义）
	if models, err = contract.ParseConfigModels("m1, m2"); err != nil || len(models) != 2 {
		t.Fatalf("宽松拆分异常: %v err=%v", models, err)
	}
}

// 回归测试：GoFrame ghttp 解析 JSON 请求体到 map[string]any 时，数字会成为 json.Number，
// configValueFromAny 必须能正确通过 int 型配置校验。
func TestConfigValueFromAny_GoFrameHTTPBinding(t *testing.T) {
	type updateReq struct {
		Config map[string]any `json:"config"`
	}

	s := g.Server("jsplugin-cfg-int-" + guid.S())
	var gotVal string
	var gotErr error
	var gotType any
	s.BindHandler("PUT:/cfg", func(r *ghttp.Request) {
		var req updateReq
		if err := r.Parse(&req); err != nil {
			r.Response.WriteStatusExit(http.StatusBadRequest, err.Error())
		}
		gotType = req.Config["default_seconds"]
		gotVal, gotErr = configValueFromAny(r.Context(), contract.ConfigField{
			Key:  "default_seconds",
			Type: "int",
		}, req.Config["default_seconds"])
		r.Response.WriteStatus(http.StatusOK, "ok")
	})

	baseURL := testutil.StartGFServer(t, s)
	httpReq, err := http.NewRequest(http.MethodPut, baseURL+"/cfg", bytes.NewBufferString(`{"config":{"default_seconds":5}}`))
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		t.Fatalf("发送请求失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("期望 200，得到 %d", resp.StatusCode)
	}
	if gotErr != nil || gotVal != "5" {
		t.Fatalf("GoFrame 绑定后 default_seconds (%T=%v) 转换失败: val=%q err=%v", gotType, gotType, gotVal, gotErr)
	}
}
