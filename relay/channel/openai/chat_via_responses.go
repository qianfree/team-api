package openai

import (
	"context"
	"net/http"

	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
)

// responsesBridgeActive chat→Responses 桥接的分发谓词（DoResponse 响应侧）。
// P2a 双轨：旧臂 = UseResponsesAPI 标志（chat_via_responses 派生）；新臂 = 新裁决链
// （已启用配置 + 客户端 openai + 主协议 responses——upstream_protocol=responses 派生）。
// 收编渠道两臂同真（迁移派生等价），非收编渠道仅旧臂生效，行为零变更；
// M4-2b 删码时移除旧臂，本谓词即纯格式驱动。
func responsesBridgeActive(info *common.RelayInfo) bool {
	if info.UseResponsesAPI {
		return true
	}
	m := info.ChannelMeta
	return m != nil && m.ProtocolAdopted() &&
		info.GetOriginalClientFormat() == constant.RelayFormatOpenAI &&
		m.MainProtocolKey() == common.ProtocolKeyResponses
}

// handleChatViaResponsesNonStream 处理 Chat Completions via Responses API 的非流式响应
func (a *Adaptor) handleChatViaResponsesNonStream(
	ctx context.Context,
	resp *http.Response,
	info *common.RelayInfo,
	writer http.ResponseWriter,
) (*common.Usage, error) {
	g.Log().Infof(ctx, "[OpenAI] Chat via Responses bridge: non-stream mode")
	return HandleResponsesNonStreamToChat(ctx, resp, info, writer)
}

// handleChatViaResponsesStream 处理 Chat Completions via Responses API 的流式响应
func (a *Adaptor) handleChatViaResponsesStream(
	ctx context.Context,
	resp *http.Response,
	info *common.RelayInfo,
	writer http.ResponseWriter,
) (*common.Usage, error) {
	g.Log().Infof(ctx, "[OpenAI] Chat via Responses bridge: stream mode")
	return HandleResponsesStreamToChat(ctx, resp, info, writer)
}
