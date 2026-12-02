package common

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/qianfree/team-api/relay/constant"
)

// 图片生成/编辑模式强制 600s 下限：即使渠道或全局配了更短超时也不生效
// （edits 曾被全局 30s 配置在读响应体阶段取消）。
func TestGetTimeoutSeconds_ImageModeFloor(t *testing.T) {
	cases := []struct {
		name      string
		relayMode int
		channel   int // 渠道 settings.timeout_seconds，0=未配置
		want      int
	}{
		{"generations 渠道未配置 → 600s 下限", int(constant.RelayModeImagesGenerations), 0, ImagesGenerationTimeoutSecs},
		{"edits 渠道未配置 → 600s 下限", int(constant.RelayModeImagesEdits), 0, ImagesGenerationTimeoutSecs},
		{"edits 渠道配置 30s → 被下限顶到 600s", int(constant.RelayModeImagesEdits), 30, ImagesGenerationTimeoutSecs},
		{"generations 渠道配置 30s → 被下限顶到 600s", int(constant.RelayModeImagesGenerations), 30, ImagesGenerationTimeoutSecs},
		{"generations 渠道配置 900s > 下限 → 尊重渠道值", int(constant.RelayModeImagesGenerations), 900, 900},
		{"edits 渠道配置 900s > 下限 → 尊重渠道值", int(constant.RelayModeImagesEdits), 900, 900},
		{"chat 渠道配置 30s → 尊重渠道值（非图片模式无下限）", int(constant.RelayModeChatCompletions), 30, 30},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := ChannelSettings{TimeoutSeconds: tc.channel}
			if got := s.GetTimeoutSeconds(tc.relayMode); got != tc.want {
				t.Fatalf("GetTimeoutSeconds(mode=%d, channel=%d) = %d, want %d",
					tc.relayMode, tc.channel, got, tc.want)
			}
		})
	}
}

// TestMarkClientGone_PhaseDiscrimination 客户端断开必须按首字节前后区分两种形态：
// 首字节前断开（客户端后台任务超时/用户提前取消）与流中途断开（已输出部分内容）
// 的排障方向不同；两种形态都属部分流中断，计费兜底口径一致。
func TestMarkClientGone_PhaseDiscrimination(t *testing.T) {
	// 首字节前断开：FirstResponseTime 未设置
	info := &RelayInfo{StreamStatus: NewStreamStatus()}
	info.MarkClientGone(context.Canceled)
	if reason := info.StreamStatus.GetEndReason(); reason != StreamEndReasonClientGoneNoResponse {
		t.Errorf("首字节前断开 reason = %q, want %q", reason, StreamEndReasonClientGoneNoResponse)
	}
	if !info.StreamStatus.IsPartialStreamEnd() {
		t.Error("client_gone_no_response 应属部分流中断")
	}

	// 流中途断开：已写过首块（FirstResponseTime 已设置）
	info2 := &RelayInfo{StreamStatus: NewStreamStatus()}
	info2.SetFirstResponseTime()
	info2.MarkClientGone(context.Canceled)
	if reason := info2.StreamStatus.GetEndReason(); reason != StreamEndReasonClientGone {
		t.Errorf("流中途断开 reason = %q, want %q", reason, StreamEndReasonClientGone)
	}

	// nil 防御：不应 panic
	var nilInfo *RelayInfo
	nilInfo.MarkClientGone(context.Canceled)
}

// TestAnnotateClientGoneText 哨兵错误的展示文案必须带形态标注；
// 非哨兵错误原样返回，nil 错误返回空串。
func TestAnnotateClientGoneText(t *testing.T) {
	noResp := &RelayInfo{StreamStatus: NewStreamStatus()}
	got := noResp.AnnotateClientGoneText(ErrStreamInterrupted)
	if !strings.Contains(got, "首字节前断开") {
		t.Errorf("首字节前断开文案缺失: %q", got)
	}

	midStream := &RelayInfo{StreamStatus: NewStreamStatus()}
	midStream.SetFirstResponseTime()
	got = midStream.AnnotateClientGoneText(ErrStreamInterrupted)
	if !strings.Contains(got, "流中途断开") {
		t.Errorf("流中途断开文案缺失: %q", got)
	}

	other := errors.New("boom")
	if got := noResp.AnnotateClientGoneText(other); got != "boom" {
		t.Errorf("非哨兵错误应原样返回, got %q", got)
	}
	if got := noResp.AnnotateClientGoneText(nil); got != "" {
		t.Errorf("nil 错误应返回空串, got %q", got)
	}
}
