package relay

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"

	"github.com/qianfree/team-api/internal/middleware"
	relay_common "github.com/qianfree/team-api/relay/common"
)

type taskModelAccessCheckerStub struct {
	relay_common.DataProvider

	memberAllowed bool
	apiKeyAllowed bool
	memberErr     error
	apiKeyErr     error
	apiKeyChecks  int
	tenantChecks  int
}

func (s *taskModelAccessCheckerStub) CheckMemberModelAccess(
	context.Context,
	int64,
	int64,
	string,
) (bool, error) {
	return s.memberAllowed, s.memberErr
}

func (s *taskModelAccessCheckerStub) CheckApiKeyModelAccess(
	context.Context,
	int64,
	string,
) (bool, error) {
	s.apiKeyChecks++
	return s.apiKeyAllowed, s.apiKeyErr
}

func (s *taskModelAccessCheckerStub) CheckTenantModelAccess(
	context.Context,
	int64,
	string,
) (bool, []int64, error) {
	s.tenantChecks++
	return false, nil, errors.New("tenant model check should not be reached")
}

func TestCheckTaskModelAccess(t *testing.T) {
	errMemberCheck := errors.New("member check failed")
	errApiKeyCheck := errors.New("api key check failed")

	tests := []struct {
		name             string
		checker          *taskModelAccessCheckerStub
		wantErr          error
		wantApiKeyChecks int
	}{
		{
			name: "allows model when both scopes allow it",
			checker: &taskModelAccessCheckerStub{
				memberAllowed: true,
				apiKeyAllowed: true,
			},
			wantApiKeyChecks: 1,
		},
		{
			name: "rejects member before checking API key",
			checker: &taskModelAccessCheckerStub{
				memberAllowed: false,
				apiKeyAllowed: true,
			},
			wantErr: relay_common.ErrMemberModelNotAllowed,
		},
		{
			name: "rejects model outside API key scope",
			checker: &taskModelAccessCheckerStub{
				memberAllowed: true,
				apiKeyAllowed: false,
			},
			wantErr:          relay_common.ErrApiKeyModelNotAllowed,
			wantApiKeyChecks: 1,
		},
		{
			name: "propagates member scope lookup error",
			checker: &taskModelAccessCheckerStub{
				memberErr: errMemberCheck,
			},
			wantErr: errMemberCheck,
		},
		{
			name: "propagates API key scope lookup error",
			checker: &taskModelAccessCheckerStub{
				memberAllowed: true,
				apiKeyErr:     errApiKeyCheck,
			},
			wantErr:          errApiKeyCheck,
			wantApiKeyChecks: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkTaskModelAccess(
				context.Background(),
				tt.checker,
				1,
				2,
				3,
				"video-model",
			)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("checkTaskModelAccess() error = %v, want %v", err, tt.wantErr)
			}
			if tt.checker.apiKeyChecks != tt.wantApiKeyChecks {
				t.Fatalf("API key checks = %d, want %d", tt.checker.apiKeyChecks, tt.wantApiKeyChecks)
			}
		})
	}
}

func TestSelectTaskChannelRejectsModelOutsideApiKeyScope(t *testing.T) {
	checker := &taskModelAccessCheckerStub{
		memberAllowed: true,
		apiKeyAllowed: false,
	}
	originalProvider := relayDataProvider
	relayDataProvider = checker
	t.Cleanup(func() {
		relayDataProvider = originalProvider
	})

	r := &ghttp.Request{
		Request: httptest.NewRequest("POST", "/v1/video/generations", nil),
	}
	r.SetCtxVar(middleware.CtxKeyTenantID, int64(1))
	r.SetCtxVar(middleware.CtxKeyUserID, int64(2))
	r.SetCtxVar(middleware.CtxKeyApiKeyID, int64(3))

	_, err := selectTaskChannel(r, []byte(`{"model":"video-model"}`))
	if !errors.Is(err, relay_common.ErrApiKeyModelNotAllowed) {
		t.Fatalf("selectTaskChannel() error = %v, want %v", err, relay_common.ErrApiKeyModelNotAllowed)
	}
	if checker.apiKeyChecks != 1 {
		t.Fatalf("API key checks = %d, want 1", checker.apiKeyChecks)
	}
	if checker.tenantChecks != 0 {
		t.Fatalf("tenant model checks = %d, want 0 after authorization denial", checker.tenantChecks)
	}
}

func TestTaskChannelSelectionError_ApiKeyModelDenied(t *testing.T) {
	statusCode, errType, code, message := taskChannelSelectionError(relay_common.ErrApiKeyModelNotAllowed)

	if statusCode != 403 {
		t.Fatalf("status code = %d, want 403", statusCode)
	}
	if errType != "permission_denied" {
		t.Fatalf("error type = %q, want permission_denied", errType)
	}
	if code != "" {
		t.Fatalf("error code = %q, want empty", code)
	}
	if message != "当前 API Key 无权使用该模型" {
		t.Fatalf("message = %q, want API Key model denial message", message)
	}
}

// TestTaskChannelSelectionError_CapabilityMismatch 纯能力不匹配 → 400
// unsupported_parameters（区别于无可用渠道的 503），消息附能力并集与组合受限提示。
func TestTaskChannelSelectionError_CapabilityMismatch(t *testing.T) {
	err := &relay_common.CapabilityMismatchError{
		Model:     "wan-video",
		Supported: "resolutions=[480P, 2K], duration=5-30s",
	}
	statusCode, errType, code, message := taskChannelSelectionError(err)

	if statusCode != 400 {
		t.Fatalf("status code = %d, want 400", statusCode)
	}
	if errType != "invalid_request_error" {
		t.Fatalf("error type = %q, want invalid_request_error", errType)
	}
	if code != "unsupported_parameters" {
		t.Fatalf("error code = %q, want unsupported_parameters", code)
	}
	for _, want := range []string{"wan-video", "resolutions=[480P, 2K]", "further restricted"} {
		if !strings.Contains(message, want) {
			t.Fatalf("message = %q, want contains %q", message, want)
		}
	}
}

// TestStandardTaskChannelAccept 标准端点 JS 渠道候选兜底过滤：
// 测试进程内 generation 为空（无激活插件），JS 渠道一律不放行；
// 非 JS 渠道不受影响。「插件激活 + 声明 standardVideos 放行」的正向分支
// 由 jsplugin 包的 ChannelServesStandardEndpoint 测试覆盖。
func TestStandardTaskChannelAccept(t *testing.T) {
	jsMeta := &relay_common.ChannelMeta{
		ChannelType: 43,
		Settings:    relay_common.ChannelSettings{PluginKey: "grsai"},
	}
	if standardTaskChannelAccept(jsMeta) {
		t.Fatal("generation 内不存在对应插件时，JS 渠道候选应被过滤")
	}
	jsUnbound := &relay_common.ChannelMeta{ChannelType: 43}
	if standardTaskChannelAccept(jsUnbound) {
		t.Fatal("未绑定插件的 JS 渠道候选应被过滤")
	}
	normal := &relay_common.ChannelMeta{ChannelType: 29}
	if !standardTaskChannelAccept(normal) {
		t.Fatal("非 JS 渠道不应被标准端点过滤拦截")
	}
}
