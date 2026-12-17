package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	v1 "github.com/qianfree/team-api/api/admin/v1"
	relaycommon "github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/helper"
)

// sendTestRequest 发送最小测试请求到上游供应商。
// endpointOverrides 为渠道 settings 的端点覆盖（仅白名单类型经 testEndpointPath 生效），
// 保证测试 URL 与真实转发请求命中同一路径。
func sendTestRequest(ctx context.Context, channelType int, baseURL, apiKey, modelName string, useProxy bool, endpointOverrides map[string]string) testResult {
	baseURL = strings.TrimSuffix(baseURL, "/")

	switch constant.ProviderType(channelType) {
	case constant.ProviderOpenAI:
		return testOpenAI(ctx, baseURL, apiKey, modelName, useProxy, endpointOverrides)
	case constant.ProviderClaude:
		return testClaude(ctx, baseURL, apiKey, modelName, useProxy)
	case constant.ProviderGemini:
		return testGemini(ctx, baseURL, apiKey, modelName, useProxy)
	case constant.ProviderZhipu:
		return testZhipu(ctx, baseURL, apiKey, modelName, useProxy)
	default:
		// 尝试 OpenAI 兼容格式（含 New API / Sub2API 聚合网关，端点覆盖同样生效）
		return testOpenAI(ctx, baseURL, apiKey, modelName, useProxy, endpointOverrides)
	}
}

// testEndpointPath 测试请求的端点路径覆盖（与转发链路 helper.EndpointPath 同一判定口径）
func testEndpointPath(channelType int, overrides map[string]string, key, defaultPath string) string {
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType: channelType,
			Settings: relaycommon.ChannelSettings{
				EndpointOverrides: overrides,
			},
		},
	}
	return helper.EndpointPath(info, key, defaultPath)
}

// doTestHTTPRequest 发送测试HTTP请求，根据渠道设置决定是否使用代理
func doTestHTTPRequest(ctx context.Context, method, reqURL string, headers map[string]string, body []byte, useProxy bool) (*http.Response, error) {
	client := relaycommon.NewPooledClient(30, useProxy)

	req, err := http.NewRequestWithContext(ctx, method, reqURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	return client.Do(req)
}

const (
	// maxTestResponseBytes 检测结果中保留的响应原文上限。
	// 检测弹窗要把上游返回体看清楚才能定位问题：旧版截断到 500 字节，稍正常一点的
	// chat 响应都超长，被切成半段 JSON 后前端 JSON.parse 必然失败，最终只剩一行原文
	// 糊在一起，既看不全也看不出结构。
	maxTestResponseBytes = 32 * 1024
	// maxTestErrorBytes 错误摘要上限：错误行只给管理员看个大概，完整原文在响应区
	maxTestErrorBytes = 500
)

// executeTest 封装通用的测试请求执行和结果处理逻辑
func executeTest(ctx context.Context, method, reqURL string, headers map[string]string, body []byte, useProxy bool) testResult {
	maskedHdrs := maskHeaders(headers)
	bodyStr := string(body)
	reqDetail := buildReqDetail(method, reqURL, maskedHdrs, bodyStr)

	resp, err := doTestHTTPRequest(ctx, method, reqURL, headers, body, useProxy)
	if err != nil {
		return testResult{
			Error:   fmt.Sprintf("请求失败: %v", err),
			Request: reqDetail,
		}
	}
	defer resp.Body.Close()

	// 只读到上限 +1 字节：异常上游（网关错误页、HTML 报错页）可能返回超大响应体，
	// 全量读取白白吃内存；多读的 1 字节用于判断响应是否真的超限
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxTestResponseBytes+1))
	respStr := string(respBody)
	response, truncated := clipUTF8(respStr, maxTestResponseBytes)

	result := testResult{
		Success:           resp.StatusCode == 200,
		StatusCode:        resp.StatusCode,
		Response:          response,
		ResponseTruncated: truncated,
		Request:           reqDetail,
	}
	if resp.StatusCode != 200 {
		result.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncateStr(respStr, maxTestErrorBytes))
	}
	return result
}

func testOpenAI(ctx context.Context, baseURL, apiKey, modelName string, useProxy bool, endpointOverrides map[string]string) testResult {
	reqBody := map[string]any{
		"model":      modelName,
		"max_tokens": 5,
		"messages":   []map[string]string{{"role": "user", "content": "hi"}},
	}
	bodyJSON, _ := json.Marshal(reqBody)
	reqURL := baseURL + testEndpointPath(int(constant.ProviderOpenAI), endpointOverrides, constant.EndpointKeyChatCompletions, "/v1/chat/completions")
	headers := map[string]string{
		"Authorization": "Bearer " + apiKey,
		"Content-Type":  "application/json",
	}
	return executeTest(ctx, "POST", reqURL, headers, bodyJSON, useProxy)
}

func testClaude(ctx context.Context, baseURL, apiKey, modelName string, useProxy bool) testResult {
	reqBody := map[string]any{
		"model":      modelName,
		"max_tokens": 5,
		"messages":   []map[string]string{{"role": "user", "content": "hi"}},
	}
	bodyJSON, _ := json.Marshal(reqBody)
	reqURL := baseURL + "/v1/messages"
	headers := map[string]string{
		"x-api-key":         apiKey,
		"anthropic-version": "2023-06-01",
		"Content-Type":      "application/json",
	}
	return executeTest(ctx, "POST", reqURL, headers, bodyJSON, useProxy)
}

func testGemini(ctx context.Context, baseURL, apiKey, modelName string, useProxy bool) testResult {
	reqBody := map[string]any{
		"contents": []map[string]any{
			{"role": "user", "parts": []map[string]string{{"text": "hi"}}},
		},
		"generationConfig": map[string]any{
			"maxOutputTokens": 5,
		},
	}
	bodyJSON, _ := json.Marshal(reqBody)
	reqURL := fmt.Sprintf("%s/v1beta/models/%s:generateContent", baseURL, modelName)
	headers := map[string]string{
		"x-goog-api-key": apiKey,
		"Content-Type":   "application/json",
	}
	return executeTest(ctx, "POST", reqURL, headers, bodyJSON, useProxy)
}

func testZhipu(ctx context.Context, baseURL, apiKey, modelName string, useProxy bool) testResult {
	reqBody := map[string]any{
		"model":      modelName,
		"max_tokens": 5,
		"messages":   []map[string]string{{"role": "user", "content": "hi"}},
	}
	bodyJSON, _ := json.Marshal(reqBody)
	reqURL := baseURL + "/api/paas/v4/chat/completions"
	headers := map[string]string{
		"Authorization": "Bearer " + apiKey,
		"Content-Type":  "application/json",
	}
	return executeTest(ctx, "POST", reqURL, headers, bodyJSON, useProxy)
}

func buildReqDetail(method, url string, headers map[string]string, body string) *v1.ChannelTestReqDetail {
	return &v1.ChannelTestReqDetail{
		Method:  method,
		URL:     url,
		Headers: headers,
		Body:    body,
	}
}

// maskHeaders 对请求头中的敏感信息进行脱敏
func maskHeaders(headers map[string]string) map[string]string {
	masked := make(map[string]string, len(headers))
	for k, v := range headers {
		lower := strings.ToLower(k)
		if strings.Contains(lower, "key") || strings.Contains(lower, "auth") {
			// 保留 "Bearer " 前缀
			if strings.HasPrefix(v, "Bearer ") {
				masked[k] = "Bearer " + maskKey(strings.TrimPrefix(v, "Bearer "))
			} else {
				masked[k] = maskKey(v)
			}
		} else {
			masked[k] = v
		}
	}
	return masked
}

// maskKey 对 API Key 进行脱敏处理
func maskKey(key string) string {
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + "****" + key[len(key)-4:]
}

// clipUTF8 按字节上限截断字符串，并回退到 rune 边界，避免把多字节 UTF-8 字符切成乱码。
// 返回截断后的字符串与是否发生截断。
func clipUTF8(s string, maxLen int) (string, bool) {
	if len(s) <= maxLen {
		return s, false
	}
	cut := maxLen
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}

// truncateStr 截断字符串并追加省略标记（同样回退 rune 边界，中文错误信息不会被切坏）
func truncateStr(s string, maxLen int) string {
	clip, truncated := clipUTF8(s, maxLen)
	if !truncated {
		return s
	}
	return clip + "..."
}
