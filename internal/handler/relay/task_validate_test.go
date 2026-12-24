package relay

import (
	"context"
	"net/http"
	"testing"

	relay_common "github.com/qianfree/team-api/relay/common"
	relay_constant "github.com/qianfree/team-api/relay/constant"
)

func TestIsCapabilityClassTaskError(t *testing.T) {
	cases := []struct {
		name    string
		taskErr *relay_common.TaskError
		want    bool
	}{
		{"nil", nil, false},
		{"参考角色不支持", &relay_common.TaskError{StatusCode: 400, ErrCode: relay_common.ErrCodeReferenceNotSupported}, true},
		{"参考数量/搭配违规", &relay_common.TaskError{StatusCode: 400, ErrCode: "invalid_references"}, true},
		{"模型缺失（请求级）", &relay_common.TaskError{StatusCode: 400, Message: "model is required"}, false},
		{"无 ErrCode 的请求级错误", &relay_common.TaskError{StatusCode: 400, Message: "bad request"}, false},
		{"服务端错误", &relay_common.TaskError{StatusCode: 500, Message: "boom"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := relay_common.IsCapabilityClassTaskError(c.taskErr); got != c.want {
				t.Fatalf("IsCapabilityClassTaskError(%v) = %v, want %v", c.taskErr, got, c.want)
			}
		})
	}
}

// TestValidateTaskChannelLocally 真实注册表回归：厂商适配器 ValidateRequest 只依赖
// body + 最小 RelayInfo——kling 仅支持首帧（尾帧被拒），ali wan3.* 全角色直通。
func TestValidateTaskChannelLocally(t *testing.T) {
	ctx := context.Background()
	body := []byte(`{
		"model": "kling-video",
		"prompt": "a cat",
		"references": [{"role": "last_frame", "url": "https://x/1.png"}]
	}`)
	meta := &relay_common.ChannelMeta{
		ChannelID:         1,
		ChannelType:       int(relay_constant.ProviderKling),
		UpstreamModelName: "kling-video-v1",
	}

	taskErr := validateTaskChannelLocally(ctx, "/v1/videos", "kling-video", body, meta, nil)
	if taskErr == nil {
		t.Fatal("kling 渠道收到尾帧参考应被本地校验拒绝")
	}
	if !relay_common.IsCapabilityClassTaskError(taskErr) {
		t.Fatalf("kling 尾帧拒绝应为能力类错误，got ErrCode=%q", taskErr.ErrCode)
	}
	if taskErr.ErrCode != relay_common.ErrCodeReferenceNotSupported {
		t.Fatalf("ErrCode = %q, want %s", taskErr.ErrCode, relay_common.ErrCodeReferenceNotSupported)
	}

	// ali wan3.*：五角色 + file/link 全支持，含尾帧的请求应直通
	aliMeta := &relay_common.ChannelMeta{
		ChannelID:         2,
		ChannelType:       int(relay_constant.ProviderAli),
		UpstreamModelName: "wan2.5-t2v",
	}
	wanBody := []byte(`{
		"model": "wan3.0-video",
		"prompt": "a cat",
		"references": [{"role": "last_frame", "url": "https://x/1.png"}]
	}`)
	if taskErr := validateTaskChannelLocally(ctx, "/v1/videos", "wan3.0-video", wanBody, aliMeta, nil); taskErr != nil {
		t.Fatalf("ali wan 渠道应放行尾帧参考，got: %+v", taskErr)
	}

	// 请求级错误（模型缺失）不是能力类：kling 空 body 直接拒绝且不触发换选判定
	if taskErr := validateTaskChannelLocally(ctx, "/v1/videos", "kling-video", []byte(`{}`), meta, nil); taskErr == nil {
		t.Fatal("空 body 应被 kling 校验拒绝")
	} else if relay_common.IsCapabilityClassTaskError(taskErr) {
		t.Fatalf("模型缺失应为请求级错误，got 能力类 ErrCode=%q", taskErr.ErrCode)
	}
}

// TestTaskLocalValidationErrorMapping 选择阶段错误映射：状态码与 ErrCode 保真，
// 5xx 映射 server_error、4xx 映射 invalid_request_error。
func TestTaskLocalValidationErrorMapping(t *testing.T) {
	err := &relay_common.TaskLocalValidationError{
		StatusCode: http.StatusBadRequest,
		Message:    "reference role \"last_frame\" is not supported",
		ErrCode:    relay_common.ErrCodeReferenceNotSupported,
	}
	statusCode, errType, code, message := taskChannelSelectionError(err)
	if statusCode != 400 || errType != "invalid_request_error" || code != relay_common.ErrCodeReferenceNotSupported {
		t.Fatalf("got (%d,%q,%q), want (400,invalid_request_error,%s)", statusCode, errType, code, relay_common.ErrCodeReferenceNotSupported)
	}
	if message != err.Message {
		t.Fatalf("message = %q, want %q", message, err.Message)
	}

	err500 := &relay_common.TaskLocalValidationError{StatusCode: 500, Message: "adaptor not found"}
	_, errType, _, _ = taskChannelSelectionError(err500)
	if errType != "server_error" {
		t.Fatalf("5xx errType = %q, want server_error", errType)
	}
}
