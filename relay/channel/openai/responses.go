package openai

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/dto"
	"github.com/qianfree/team-api/relay/helper"
	"github.com/qianfree/team-api/relay/relaykit_bridge"
)

// ========== 响应转换：Chat Completions → Responses ==========

// handleResponsesInboundNonStream 将 Chat Completions 非流式响应转换为 Responses 格式。
// 转换由 relaykit 转换器完成（openai → openai_responses 方向），本函数只保留非 200
// 错误透传与桥接调用（hard-fail）；计费用量按上游原始 chat 体口径提取（prompt 已含缓存）。
func (a *Adaptor) handleResponsesInboundNonStream(ctx context.Context, resp *http.Response, info *common.RelayInfo, writer http.ResponseWriter) (*common.Usage, error) {
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body failed: %w", err)
	}

	// 非 200：透传上游错误响应并返回上游错误（驱动重试/渠道健康上报）
	if resp.StatusCode != http.StatusOK {
		if isUpstreamOpenAIError(body) {
			writeUpstreamErrorResponse(writer, resp.StatusCode, body)
			upstreamErr := constant.NewUpstreamError(resp.StatusCode, string(body), nil).WithRetryAfter(constant.RetryAfterFromHeader(resp.Header))
			upstreamErr.ResponseWritten = true
			return &common.Usage{}, upstreamErr
		}
		return nil, constant.NewUpstreamErrorFromResponse(resp, body)
	}

	// relaykit 响应转换（唯一路径，hard-fail：解析/转换失败即向上返回错误）
	convertedBody, _, handled, convErr := relaykit_bridge.TryConvertResponseViaRelaykit(ctx, info, body)
	if !handled {
		return nil, constant.NewChannelError("openai adaptor: no relaykit converter for responses client response", nil)
	}
	if convErr != nil {
		return nil, constant.NewUpstreamError(resp.StatusCode, "invalid response body", convErr).WithRetryAfter(constant.RetryAfterFromHeader(resp.Header))
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(convertedBody)

	// 计费用量按上游原始 chat 体（OpenAI 口径 prompt 含缓存，置 CacheIncludedInPrompt 按明细扣减；
	// PromptTokensDetails 必须携带——丢了明细 cached/cache_write 会被按输入全价计费）
	var chatResp dto.ChatCompletionResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return &common.Usage{CacheIncludedInPrompt: true}, nil
	}
	return &common.Usage{
		PromptTokens:           chatResp.Usage.PromptTokens,
		CompletionTokens:       chatResp.Usage.CompletionTokens,
		TotalTokens:            chatResp.Usage.TotalTokens,
		PromptTokensDetails:    common.DtoTokenDetailsToCommon(chatResp.Usage.PromptTokensDetails),
		CompletionTokenDetails: common.DtoTokenDetailsToCommon(chatResp.Usage.CompletionTokenDetails),
		CacheIncludedInPrompt:  true,
	}, nil
}

// handleResponsesInboundStream 将 Chat Completions 流式响应转换为 Responses 格式的 SSE。
// 转换由 relaykit 流式转换器完成（openai → openai_responses 方向），本函数只保留
// 非 200 错误透传与桥接调用（hard-fail：桥接层未接管即注册缺失，显式报错）。
func (a *Adaptor) handleResponsesInboundStream(ctx context.Context, resp *http.Response, info *common.RelayInfo, writer http.ResponseWriter) (*common.Usage, error) {
	defer resp.Body.Close()

	// 非 200：上游在 SSE 开始前返回错误（非 SSE 体），透传并返回上游错误驱动重试
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		if isUpstreamOpenAIError(body) {
			writeUpstreamErrorResponse(writer, resp.StatusCode, body)
			upstreamErr := constant.NewUpstreamError(resp.StatusCode, string(body), nil).WithRetryAfter(constant.RetryAfterFromHeader(resp.Header))
			upstreamErr.ResponseWritten = true
			return &common.Usage{}, upstreamErr
		}
		return nil, constant.NewUpstreamErrorFromResponse(resp, body)
	}

	if usage, ok, err := relaykit_bridge.TryConvertStreamViaRelaykit(ctx, info, resp.Body, writer); ok {
		// 桥接层已写出 SSE 并完成收尾裁决与 usage 捕获，err 非空即流以错误/中断结束
		return usage, err
	}
	return nil, constant.NewChannelError("openai adaptor: relaykit stream converter unavailable for responses client", nil)
}

// EmitResponsesSSE 发送一个 Responses API 格式的 SSE 事件（导出供 claude 等适配器的 Responses 桥接复用）。
// 池化缓冲，整帧单次写出，零分配；序列化失败时跳过该事件并记日志（空 data 帧会让客户端解析失败）。
func EmitResponsesSSE(w http.ResponseWriter, eventType string, data any) {
	if err := helper.WriteSSEEventJSON(w, eventType, data); errors.Is(err, helper.ErrSSEPayloadMarshal) {
		g.Log().Errorf(context.Background(), "[ResponsesSSE] marshal %s event failed, event skipped: %v", eventType, err)
	}
}

// responsesRequestEcho 合成 Responses 响应时需回显（echo）的请求参数
type responsesRequestEcho struct {
	temperature     *float64
	topP            *float64
	maxOutputTokens *int
	instructions    any
}

// extractResponsesRequestEcho 从 info.ResponsesRequest 提取合成响应应 echo 的请求参数。
// 快照缺失（直连路径/异常）时回退 OpenAI 默认值（temperature=1.0 / top_p=1.0，其余 nil）。
func extractResponsesRequestEcho(info *common.RelayInfo) responsesRequestEcho {
	echo := responsesRequestEcho{temperature: float64Ptr(1.0), topP: float64Ptr(1.0)}
	if info == nil || info.ResponsesRequest == nil {
		return echo
	}
	rr := info.ResponsesRequest
	if rr.Temperature != nil {
		echo.temperature = rr.Temperature
	}
	if rr.TopP != nil {
		echo.topP = rr.TopP
	}
	if rr.MaxOutputTokens != nil {
		m := int(*rr.MaxOutputTokens)
		echo.maxOutputTokens = &m
	}
	if len(rr.Instructions) > 0 {
		echo.instructions = json.RawMessage(rr.Instructions)
	}
	return echo
}

// buildResponsesObjectMap 构建 Responses API response 对象的完整字段 map。
// 请求参数从 info.ResponsesRequest echo（快照缺失时回退默认值）；
// store 恒为 false——合成响应不落上游存储，客户端不可经生命周期端点 retrieve。
func BuildResponsesObjectMap(respID string, createdAt int, status string, model string, output any, usageObj map[string]any, completedAt *int, info *common.RelayInfo) map[string]any {
	echo := extractResponsesRequestEcho(info)
	m := map[string]any{
		"id":                   respID,
		"object":               "response",
		"created_at":           createdAt,
		"status":               status,
		"error":                nil,
		"incomplete_details":   nil,
		"instructions":         echo.instructions,
		"max_output_tokens":    echo.maxOutputTokens,
		"model":                model,
		"output":               output,
		"parallel_tool_calls":  true,
		"previous_response_id": nil,
		"reasoning":            map[string]any{"effort": nil, "summary": nil},
		"store":                false,
		"temperature":          *echo.temperature,
		"text":                 map[string]any{"format": map[string]any{"type": "text"}},
		"tool_choice":          "auto",
		"tools":                []any{},
		"top_p":                *echo.topP,
		"truncation":           "disabled",
		"user":                 nil,
		"metadata":             map[string]any{},
	}
	if completedAt != nil {
		m["completed_at"] = *completedAt
	}
	if usageObj != nil {
		m["usage"] = usageObj
	}
	return m
}

// buildResponsesUsageMap 构建 Responses API usage 对象
func BuildResponsesUsageMap(usage *common.Usage) map[string]any {
	inputDetails := map[string]any{"cached_tokens": 0}
	outputDetails := map[string]any{"reasoning_tokens": 0}
	if usage.PromptTokensDetails != nil {
		inputDetails = map[string]any{
			"cached_tokens":      usage.PromptTokensDetails.CachedTokens,
			"cache_write_tokens": usage.PromptTokensDetails.CacheWriteTokens,
			"audio_tokens":       usage.PromptTokensDetails.AudioTokens,
		}
		// cached_tokens_details 模态细分：观测字段，上游报了才透传（omitempty 同构）
		if usage.PromptTokensDetails.CachedTokensDetails != nil {
			inputDetails["cached_tokens_details"] = usage.PromptTokensDetails.CachedTokensDetails
		}
		// cache_write_tokens TTL 细分（官方键 ttl_30m/ttl_12h）：上游报了才透传
		if usage.PromptTokensDetails.CacheWriteTokensDetails != nil {
			inputDetails["cache_write_tokens_details"] = usage.PromptTokensDetails.CacheWriteTokensDetails
		}
	}
	if usage.CompletionTokenDetails != nil {
		outputDetails = map[string]any{
			"reasoning_tokens":           usage.CompletionTokenDetails.ReasoningTokens,
			"audio_tokens":               usage.CompletionTokenDetails.AudioTokens,
			"accepted_prediction_tokens": usage.CompletionTokenDetails.AcceptedPredictionTokens,
			"rejected_prediction_tokens": usage.CompletionTokenDetails.RejectedPredictionTokens,
		}
	}
	return map[string]any{
		"input_tokens":          usage.PromptTokens,
		"output_tokens":         usage.CompletionTokens,
		"total_tokens":          usage.TotalTokens,
		"input_tokens_details":  inputDetails,
		"output_tokens_details": outputDetails,
	}
}

// float64Ptr 返回 float64 的指针
func float64Ptr(v float64) *float64 {
	return &v
}

// ========== 上游为 Responses 协议：Responses 响应原样透传 ==========

// responsesUsageToCommon 将 Responses API usage 转换为 common.Usage。
// OpenAI 原生 API 的 input_tokens 已含缓存 token（cache 是其子集），故 CacheIncludedInPrompt=true。
func responsesUsageToCommon(u *dto.ResponsesUsage) *common.Usage {
	usage := &common.Usage{CacheIncludedInPrompt: true}
	if u == nil {
		return usage
	}
	usage.PromptTokens = u.InputTokens
	usage.CompletionTokens = u.OutputTokens
	usage.TotalTokens = u.TotalTokens
	if d := u.InputTokensDetails; d != nil {
		usage.PromptTokensDetails = &common.TokenDetails{
			CachedTokens:            d.CachedTokens,
			CachedTokensDetails:     (*common.CachedTokenDetails)(d.CachedTokensDetails),
			CacheWriteTokens:        d.CacheWriteTokens,
			CacheWriteTokensDetails: (*common.CacheWriteTokensDetail)(d.CacheWriteTokensDetails),
			TextTokens:              d.TextTokens,
			AudioTokens:             d.AudioTokens,
			ImageTokens:             d.ImageTokens,
		}
		// OpenAI TTL 细分（ttl_30m/ttl_12h）归一到 5m/1h 双桶，计费按桶计价
		usage.PromptTokensDetails.NormalizeCacheWriteTTL()
	}
	if d := u.OutputTokenDetails; d != nil {
		usage.CompletionTokenDetails = &common.TokenDetails{
			TextTokens:               d.TextTokens,
			AudioTokens:              d.AudioTokens,
			ReasoningTokens:          d.ReasoningTokens,
			AcceptedPredictionTokens: d.AcceptedPredictionTokens,
			RejectedPredictionTokens: d.RejectedPredictionTokens,
		}
	}
	// 方言快照：Responses usage 字段对位到 UsageWithDetails（input/output_tokens 语义同构），
	// Source 标 oai_responses 供对账区分路径；raw 留存原始 ResponsesUsage 报文
	usage.Dialect = common.NewOpenAIDialectSnapshot(responsesUsageToSnapshot(u), common.DialectSourceOAIResponses)
	if usage.Dialect != nil {
		if rawUsage, merr := json.Marshal(u); merr == nil {
			usage.Dialect.SetRaw(rawUsage)
		}
	}
	return usage
}

// responsesUsageToSnapshot 将 ResponsesUsage 对位为 OpenAI 方言快照载体 UsageWithDetails。
// 字段名不同（input_tokens vs prompt_tokens）但语义同构；details 的 TTL/模态细分一并转译
func responsesUsageToSnapshot(u *dto.ResponsesUsage) *dto.UsageWithDetails {
	if u == nil {
		return nil
	}
	snapshot := &dto.UsageWithDetails{
		PromptTokens:     u.InputTokens,
		CompletionTokens: u.OutputTokens,
		TotalTokens:      u.TotalTokens,
	}
	if d := u.InputTokensDetails; d != nil {
		snapshot.PromptTokensDetails = &dto.TokenDetails{
			CachedTokens:             d.CachedTokens,
			CacheWriteTokens:         d.CacheWriteTokens,
			CachedTokensDetails:      d.CachedTokensDetails,
			CacheWriteTokensDetails:  d.CacheWriteTokensDetails,
			TextTokens:               d.TextTokens,
			AudioTokens:              d.AudioTokens,
			ImageTokens:              d.ImageTokens,
		}
	}
	if d := u.OutputTokenDetails; d != nil {
		snapshot.CompletionTokenDetails = &dto.TokenDetails{
			TextTokens:               d.TextTokens,
			AudioTokens:              d.AudioTokens,
			ReasoningTokens:          d.ReasoningTokens,
			AcceptedPredictionTokens: d.AcceptedPredictionTokens,
			RejectedPredictionTokens: d.RejectedPredictionTokens,
		}
	}
	return snapshot
}

// applyResponsesToolCalls 从 Responses 响应 output 项统计服务端/云端工具调用计数
// （计费旁路计量，价格见 billing/tool_pricing.go）：
//   - web_search_call → web_search（OpenAI Web Search，$10/1K）
//   - file_search_call → file_search（OpenAI File Search，$2.5/1K）
//
// 非流式从整包 output 统计；流式在 response.completed 终帧统计（终帧携带完整 output）。
// function_call 为客户端自定义函数（客户端侧执行，上游不产生费用），不计。
func applyResponsesToolCalls(usage *common.Usage, resp *dto.OpenAIResponsesResponse) {
	if usage == nil || resp == nil {
		return
	}
	for _, item := range resp.Output {
		switch item.Type {
		case "web_search_call":
			usage.AddToolCalls("web_search", 1)
		case "file_search_call":
			usage.AddToolCalls("file_search", 1)
		}
	}
}

// recordResponseRoute 记录 response_id → 渠道路由（Redis），供 GET/DELETE/cancel
// 生命周期端点还原原始请求落到的渠道。ModelName 存 lookupModel 口径（BaseModelName），
// 与 MaterializeSelection 入参一致。
func recordResponseRoute(ctx context.Context, info *common.RelayInfo, responseID string) {
	if responseID == "" || info == nil || info.ChannelMeta == nil {
		return
	}
	common.DefaultResponseRouteStore.Record(ctx, info.TenantID, responseID, common.ResponseRoute{
		ChannelID: info.ChannelMeta.ChannelID,
		ModelName: info.BaseModelName,
	})
}

// handleResponsesUpstreamNonStream 上游为 Responses 协议时的非流式响应：
// 解析 usage 后原样透传上游响应体（模型映射时回写客户端请求的模型名）。
func (a *Adaptor) handleResponsesUpstreamNonStream(ctx context.Context, resp *http.Response, info *common.RelayInfo, writer http.ResponseWriter) (*common.Usage, error) {
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, constant.NewUpstreamError(resp.StatusCode, "read response body failed", err).WithRetryAfter(constant.RetryAfterFromHeader(resp.Header))
	}

	// 非 200：透传上游错误响应并返回上游错误（驱动重试/渠道健康上报，同 handleChatNonStreamResponse）
	if resp.StatusCode != http.StatusOK {
		if isUpstreamOpenAIError(body) {
			writeUpstreamErrorResponse(writer, resp.StatusCode, body)
			upstreamErr := constant.NewUpstreamError(resp.StatusCode, string(body), nil).WithRetryAfter(constant.RetryAfterFromHeader(resp.Header))
			upstreamErr.ResponseWritten = true
			return &common.Usage{}, upstreamErr
		}
		return nil, constant.NewUpstreamErrorFromResponse(resp, body)
	}

	if info.ChannelMeta.IsModelMapped {
		body = helper.ReplaceModelName(body, info.OriginModelName)
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(body)

	// 解析 usage（计费用），响应体仍透传上游原始内容
	var responsesResp dto.OpenAIResponsesResponse
	if err := json.Unmarshal(body, &responsesResp); err == nil {
		recordResponseRoute(ctx, info, responsesResp.ID)
		usage := responsesUsageToCommon(responsesResp.Usage)
		// 服务端工具调用计数（web_search/file_search 项，按次附加费）
		applyResponsesToolCalls(usage, &responsesResp)
		return usage, nil
	}
	return &common.Usage{}, nil
}

// handleResponsesUpstreamStream 上游为 Responses 协议时的流式响应：
// 逐行原样透传 SSE（含 event: 行），从 response.completed / response.done 事件解析 usage。
func (a *Adaptor) handleResponsesUpstreamStream(ctx context.Context, resp *http.Response, info *common.RelayInfo, writer http.ResponseWriter) (*common.Usage, error) {
	defer resp.Body.Close()

	// 非 200：上游在 SSE 开始前返回错误（非 SSE 体），透传并返回上游错误驱动重试
	if resp.StatusCode != http.StatusOK {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, constant.NewUpstreamError(resp.StatusCode, "read response body failed", err).WithRetryAfter(constant.RetryAfterFromHeader(resp.Header))
		}
		if isUpstreamOpenAIError(body) {
			writeUpstreamErrorResponse(writer, resp.StatusCode, body)
			upstreamErr := constant.NewUpstreamError(resp.StatusCode, string(body), nil).WithRetryAfter(constant.RetryAfterFromHeader(resp.Header))
			upstreamErr.ResponseWritten = true
			return &common.Usage{}, upstreamErr
		}
		return nil, constant.NewUpstreamErrorFromResponse(resp, body)
	}

	helper.SetEventStreamHeaders(writer)
	writer = helper.NewSafeWriter(writer)
	defer helper.PingTicker(writer, 15*time.Second)()

	// 上游空闲超时：直连透传直接 scanner.Scan() 读 body，此前没有任何超时保护，
	// 上游假死时 codex 会被 ping 维持着无限挂起
	idleBody := helper.NewIdleTimeoutReader(resp.Body, helper.StreamIdleTimeout(info))
	defer idleBody.Stop()

	scanner := bufio.NewScanner(idleBody)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 10*1024*1024)

	// 按帧攒齐再写：Responses 的每个事件都是 `event:` + `data:` 两行，逐行写会让并发的
	// 保活 ping 把自带空行插进两行之间，客户端据此派发出一个 data 为空的事件
	//（JSON.parse("") 报错并中止请求），网关侧只看到 ctx 取消被记成 client_gone。
	frame := helper.NewSSEFrameWriter(writer)

	var usage common.Usage
	var contentBuilder strings.Builder
	sawTerminal := false // 收到过终止态事件（completed / incomplete / failed）
	sawDone := false     // 收到 [DONE] 哨兵

	// onWriteFail 写客户端失败：客户端已不可达，按流中断结算
	onWriteFail := func(writeErr error) (*common.Usage, error) {
		g.Log().Warningf(context.Background(),
			"[ResponsesUpstreamStream] 写入客户端失败 request_id=%s writeErr=%v ctx.Err=%v",
			info.RequestID, writeErr, ctx.Err())
		info.MarkClientGone(writeErr)
		helper.ApplyInterruptedUsageFallback(info, &usage, contentBuilder.String())
		return &usage, common.ErrStreamInterrupted
	}

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			// 未完成的半帧尚未出网，丢弃即可
			frame.Discard()
			info.MarkClientGone(ctx.Err())
			// 流中断计费兜底：输出缺失按已转发文本分词估算，输入用请求侧估算值补齐
			helper.ApplyInterruptedUsageFallback(info, &usage, contentBuilder.String())
			return &usage, common.ErrStreamInterrupted
		default:
		}

		line := scanner.Text()
		if line == "" {
			if err := frame.WriteLine("\n"); err != nil {
				return onWriteFail(err)
			}
			continue
		}
		// 原样透传 event: 行
		if strings.HasPrefix(line, "event:") {
			if err := frame.WriteLine(line + "\n"); err != nil {
				return onWriteFail(err)
			}
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data, _ := helper.ExtractSSEData(line)

		if data != "" && data != "[DONE]" {
			info.SetFirstResponseTime()
		}

		// 解析 data 提取 usage（不影响原样透传）
		if data != "[DONE]" {
			var streamResp dto.ResponsesStreamResponse
			if err := json.Unmarshal([]byte(data), &streamResp); err == nil {
				switch streamResp.Type {
				case "response.created", "response.completed", "response.incomplete", "response.done":
					// incomplete（截断）与 completed 同为终止态且携带 usage，此前漏掉导致截断响应用量只能估算
					if streamResp.Type != "response.created" {
						sawTerminal = true
					}
					if r := streamResp.Response; r != nil {
						// 路由记录：created 即记录使 cancel 尽早可用，completed/done 刷新 TTL（SET 幂等）
						recordResponseRoute(ctx, info, r.ID)
						if streamResp.Type != "response.created" {
							if r.Usage != nil {
								if u := responsesUsageToCommon(r.Usage); u != nil {
									usage = *u
								}
							}
							// 终帧携带完整 output：服务端工具调用计数（web_search/file_search 项）
							applyResponsesToolCalls(&usage, r)
						}
					}
				case "response.output_text.delta":
					contentBuilder.WriteString(streamResp.Delta)
				case "response.failed", "response.error":
					sawTerminal = true
				}
			}
		}

		// 模型映射时回写客户端请求的模型名：response.created / response.completed 等事件携带上游模型名，
		// 直连透传前替换（同 chat StreamHandler 的逐行替换）
		outLine := line
		if info.ChannelMeta.IsModelMapped && data != "" && data != "[DONE]" {
			outLine = "data: " + string(helper.ReplaceModelName([]byte(data), info.OriginModelName))
		}

		if err := frame.WriteLine(outLine + "\n"); err != nil {
			return onWriteFail(err)
		}

		if data == "[DONE]" {
			sawDone = true
			// 补上帧分隔空行再收尾：只写 data 行会把 [DONE] 留在缓冲里发不出去，
			// 客户端也拿不到完整的终止帧
			if err := frame.WriteLine("\n"); err != nil {
				return onWriteFail(err)
			}
			break
		}
	}

	// 上游空闲超时：半帧残留直接丢弃，补发 response.failed 让客户端立刻拿到终止态
	// （而非一直等 response.completed），按流中断（timeout）结算已转发部分并按上游超时上报调度
	if err := scanner.Err(); errors.Is(err, helper.ErrStreamIdleTimeout) && ctx.Err() == nil {
		frame.Discard()
		info.StreamStatus.SetEndReason(common.StreamEndReasonTimeout, err)
		_ = helper.WriteSSEEventJSON(writer, "response.failed", map[string]any{
			"type": "response.failed",
			"response": map[string]any{
				"id":     fmt.Sprintf("resp_%s", info.RequestID),
				"object": "response",
				"status": "failed",
				"error": map[string]any{
					"code":    "upstream_timeout",
					"message": err.Error(),
				},
			},
		})
		helper.ApplyInterruptedUsageFallback(info, &usage, contentBuilder.String())
		usage.CacheIncludedInPrompt = true
		upErr := constant.NewUpstreamError(http.StatusGatewayTimeout, err.Error(), err)
		upErr.ResponseWritten = true
		return &usage, upErr
	}

	// 上游未以空行结尾时冲刷残留，避免丢掉最后一帧
	if err := frame.FlushPartial(); err != nil {
		return onWriteFail(err)
	}

	if err := scanner.Err(); err != nil {
		if err != io.EOF && ctx.Err() == nil {
			info.StreamStatus.SetEndReason(common.StreamEndReasonError, err)
			return &usage, fmt.Errorf("stream scanner error: %w", err)
		}
	}

	// 既无终止态事件也无 [DONE] 即 EOF：流被掐断。此前原样关流、记 done、按成功计费——codex 报
	// "stream closed before completed" 而运营侧完全不可见。现补发 response.failed、记
	// upstream_truncated（属流中断：按已转发部分结算）、以 502 上报调度。
	if !sawTerminal && !sawDone && ctx.Err() == nil && info.StreamStatus.GetEndReason() == "" {
		truncErr := fmt.Errorf("responses stream closed before a terminal event (text=%d bytes)", contentBuilder.Len())
		info.StreamStatus.SetEndReason(common.StreamEndReasonUpstreamTruncated, truncErr)
		_ = helper.WriteSSEEventJSON(writer, "response.failed", map[string]any{
			"type": "response.failed",
			"response": map[string]any{
				"id":     fmt.Sprintf("resp_%s", info.RequestID),
				"object": "response",
				"status": "failed",
				"error": map[string]any{
					"code":    "upstream_truncated",
					"message": truncErr.Error(),
				},
			},
		})
		helper.ApplyInterruptedUsageFallback(info, &usage, contentBuilder.String())
		usage.CacheIncludedInPrompt = true
		upErr := constant.NewUpstreamError(http.StatusBadGateway, truncErr.Error(), truncErr)
		upErr.ResponseWritten = true
		return &usage, upErr
	}

	// 估算 usage（按累计文本分词计数，流中断时上浮 25%）
	if usage.CompletionTokens == 0 {
		text := contentBuilder.String()
		if len(text) > 0 {
			usage.CompletionTokens = helper.EstimateStreamOutputTokens(info, text)
			// 归一层含估算成分：快照标 Estimated，对账跳过精确比对（防误报）
			usage.Dialect.MarkEstimated()
		}
	}
	if usage.TotalTokens == 0 {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
	usage.CacheIncludedInPrompt = true

	if info.StreamStatus.GetEndReason() == "" {
		info.StreamStatus.SetEndReason(common.StreamEndReasonDone, nil)
	}

	return &usage, nil
}
