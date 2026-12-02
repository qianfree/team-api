package jsplugin

import (
	"bytes"
	"encoding/json"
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
