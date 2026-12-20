package gemini

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/dto"
)

// pngMagic 仅需文件头魔数：MIME 嗅探（http.DetectContentType）只看前缀字节
var pngMagic = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00}

var jpegMagic = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// convertForTest 跑 convertImageRequestToChat 并反序列化结果
func convertForTest(t *testing.T, body string) (*dto.GeminiChatRequest, error) {
	t.Helper()
	reader, err := convertImageRequestToChat([]byte(body), &common.RelayInfo{})
	if err != nil {
		return nil, err
	}
	var req dto.GeminiChatRequest
	raw := new(bytes.Buffer)
	if _, cerr := raw.ReadFrom(reader); cerr != nil {
		t.Fatalf("read converted body: %v", cerr)
	}
	if uerr := json.Unmarshal(raw.Bytes(), &req); uerr != nil {
		t.Fatalf("unmarshal converted body %s: %v", raw.String(), uerr)
	}
	return &req, nil
}

// TestConvertImagesEditsMaskEditing 二元蒙版编辑：底图标记 BASE_IMAGE、蒙版标记 MASK、
// 提示词收尾，imageConfig 未涉及时不输出
func TestConvertImagesEditsMaskEditing(t *testing.T) {
	body := fmt.Sprintf(`{"model":"gemini-nano-banana-3","prompt":"replace the sofa",
		"image":"data:image/png;base64,%s","mask":"data:image/png;base64,%s"}`,
		b64(pngMagic), b64(pngMagic))

	req, err := convertForTest(t, body)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	parts := req.Contents[0].Parts
	if len(parts) != 3 {
		t.Fatalf("expected 3 parts (base/mask/text), got %d", len(parts))
	}
	if parts[0].InlineData == nil || parts[0].InlineData.MimeType != "image/png" {
		t.Fatalf("base image part missing inlineData png: %+v", parts[0])
	}
	if parts[0].ImageMetadata == nil || parts[0].ImageMetadata.ReferenceType != "BASE_IMAGE" {
		t.Fatalf("base image part missing BASE_IMAGE metadata: %+v", parts[0].ImageMetadata)
	}
	if parts[1].ImageMetadata == nil || parts[1].ImageMetadata.ReferenceType != "MASK" {
		t.Fatalf("mask part missing MASK metadata: %+v", parts[1].ImageMetadata)
	}
	if parts[2].Text != "replace the sofa" {
		t.Fatalf("prompt part text mismatch: %q", parts[2].Text)
	}
	if req.GenerationConfig.ImageConfig != nil {
		t.Fatalf("imageConfig should be omitted when size/quality/background/task absent: %+v",
			req.GenerationConfig.ImageConfig)
	}
	if got := req.GenerationConfig.ResponseModalities; len(got) != 2 || got[0] != "TEXT" || got[1] != "IMAGE" {
		t.Fatalf("responseModalities mismatch: %+v", got)
	}
}

// TestConvertImagesEditsMaskConstraints 蒙版编辑约束：非 PNG 蒙版、多底图、无底图均显式 400
func TestConvertImagesEditsMaskConstraints(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name:    "jpeg 蒙版拒绝",
			body:    fmt.Sprintf(`{"prompt":"x","image":"data:image/png;base64,%s","mask":"data:image/jpeg;base64,%s"}`, b64(pngMagic), b64(jpegMagic)),
			wantErr: "lossless PNG",
		},
		{
			name:    "蒙版 + 两张底图拒绝",
			body:    fmt.Sprintf(`{"prompt":"x","images":["data:image/png;base64,%s","data:image/png;base64,%s"],"mask":"data:image/png;base64,%s"}`, b64(pngMagic), b64(pngMagic), b64(pngMagic)),
			wantErr: "exactly one base image",
		},
		{
			name:    "蒙版无底图拒绝",
			body:    fmt.Sprintf(`{"prompt":"x","mask":"data:image/png;base64,%s"}`, b64(pngMagic)),
			wantErr: "exactly one base image",
		},
		{
			name:    "http URL 参考图拒绝",
			body:    `{"prompt":"x","image":"https://cdn.example.com/cat.png"}`,
			wantErr: "do not support http(s) image URLs",
		},
		{
			name:    "非法 background 拒绝",
			body:    `{"prompt":"x","background":"blurry"}`,
			wantErr: "unsupported background",
		},
		{
			name:    "非法 task 拒绝",
			body:    `{"prompt":"x","task":"inpaint"}`,
			wantErr: "unsupported task",
		},
		{
			name:    "mask 非字符串拒绝",
			body:    `{"prompt":"x","image":"data:image/png;base64,AAAA","mask":{"width":10}}`,
			wantErr: "must be a base64 or data URI string",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := convertForTest(t, c.body)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", c.wantErr)
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("error %q does not contain %q", err.Error(), c.wantErr)
			}
		})
	}
}

// TestConvertImagesSoftEdit 多参考图软编辑：不加 referenceType 标记，裸 base64 按魔数嗅探 MIME
func TestConvertImagesSoftEdit(t *testing.T) {
	body := fmt.Sprintf(`{"model":"gemini-nano-banana-3","prompt":"compose these",
		"images":["%s","data:image/png;base64,%s"],"quality":"8K","background":"transparent"}`,
		b64(jpegMagic), b64(pngMagic))

	req, err := convertForTest(t, body)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	parts := req.Contents[0].Parts
	if len(parts) != 3 {
		t.Fatalf("expected 3 parts (2 refs + text), got %d", len(parts))
	}
	if parts[0].InlineData.MimeType != "image/jpeg" {
		t.Fatalf("bare base64 jpeg sniff failed: %q", parts[0].InlineData.MimeType)
	}
	for i := 0; i < 2; i++ {
		if parts[i].ImageMetadata != nil {
			t.Fatalf("soft edit part %d must not carry imageMetadata: %+v", i, parts[i].ImageMetadata)
		}
	}
	ic := req.GenerationConfig.ImageConfig
	if ic == nil {
		t.Fatal("imageConfig expected for quality/background")
	}
	if ic.ImageSize != "8K" {
		t.Fatalf("quality 8K should pass through, got %q", ic.ImageSize)
	}
	if ic.Background != "TRANSPARENT" {
		t.Fatalf("background mapping failed: %+v", ic)
	}
}

// TestConvertTaskMapping task 扩展字段归一化（大小写/连字符变体）
func TestConvertTaskMapping(t *testing.T) {
	cases := []struct {
		task string
		want string
	}{
		{"upscale", "UPSCALE"},
		{"UPSCALE", "UPSCALE"},
		{"svg_layering", "SVG_LAYERING"},
		{"SVG-LAYERING", "SVG_LAYERING"},
	}
	for _, c := range cases {
		body := fmt.Sprintf(`{"prompt":"","task":%q,"image":"data:image/png;base64,%s","size":"2K"}`,
			c.task, b64(pngMagic))
		req, err := convertForTest(t, body)
		if err != nil {
			t.Fatalf("task %q convert failed: %v", c.task, err)
		}
		ic := req.GenerationConfig.ImageConfig
		if ic == nil || ic.Task != c.want {
			t.Fatalf("task %q: expected imageConfig.task=%q, got %+v", c.task, c.want, ic)
		}
		// UPSCALE 不接受文本提示词：prompt 为空且有参考图时不应输出 text part
		if c.want == "UPSCALE" {
			for _, p := range req.Contents[0].Parts {
				if p.Text != "" {
					t.Fatalf("upscale request must not carry a text part, got %q", p.Text)
				}
			}
		}
	}
}

// TestConvertTextToImageRegression 纯文生图回归：单 text part + size/quality 映射不受编辑改造影响
func TestConvertTextToImageRegression(t *testing.T) {
	req, err := convertForTest(t, `{"model":"gemini-2.5-flash-image","prompt":"a cat","size":"1792x1024","quality":"hd","n":1}`)
	if err != nil {
		t.Fatalf("convert failed: %v", err)
	}
	parts := req.Contents[0].Parts
	if len(parts) != 1 || parts[0].Text != "a cat" {
		t.Fatalf("text-to-image should keep single text part, got %+v", parts)
	}
	ic := req.GenerationConfig.ImageConfig
	if ic == nil || ic.AspectRatio != "16:9" || ic.ImageSize != "2K" {
		t.Fatalf("size/quality mapping regression: %+v", ic)
	}

	// n>1 仍被拒绝
	if _, err := convertForTest(t, `{"model":"m","prompt":"a cat","n":2}`); err == nil {
		t.Fatal("n>1 should still be rejected for Banana mode")
	}
}

// TestNormalizeMultipartImages multipart 归一化：image[]/mask 文件 part 转 data URI、
// 白名单标量收编、OpenAI 专有字段剥离
func TestNormalizeMultipartImages(t *testing.T) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("model", "gemini-nano-banana-3")
	_ = mw.WriteField("prompt", "make the sky sunset")
	_ = mw.WriteField("size", "1024x1024")
	_ = mw.WriteField("style", "natural") // OpenAI 专有：应被剥离
	_ = mw.WriteField("task", "upscale")
	imgW, _ := mw.CreateFormFile("image", "base.png")
	_, _ = imgW.Write(pngMagic)
	maskW, _ := mw.CreateFormFile("mask", "mask.png")
	_, _ = maskW.Write(pngMagic)
	_ = mw.Close()

	info := &common.RelayInfo{RequestHeaders: http.Header{
		"Content-Type": {mw.FormDataContentType()},
	}}
	normalized, err := normalizeImagesRequestBody(buf.Bytes(), info)
	if err != nil {
		t.Fatalf("normalize multipart failed: %v", err)
	}

	var imgReq dto.ImageRequest
	if uerr := json.Unmarshal(normalized, &imgReq); uerr != nil {
		t.Fatalf("normalized body is not valid ImageRequest JSON: %v", uerr)
	}
	if imgReq.Prompt != "make the sky sunset" || imgReq.Model != "gemini-nano-banana-3" {
		t.Fatalf("scalar fields lost: %+v", imgReq)
	}
	if imgReq.Task != "upscale" || imgReq.Size != "1024x1024" {
		t.Fatalf("task/size fields lost: %+v", imgReq)
	}
	var imageVal string
	if jerr := json.Unmarshal(imgReq.Image, &imageVal); jerr != nil || !strings.HasPrefix(imageVal, "data:image/png;base64,") {
		t.Fatalf("image part not normalized to png data URI: %s", imgReq.Image)
	}
	var maskVal string
	if jerr := json.Unmarshal(imgReq.Mask, &maskVal); jerr != nil || !strings.HasPrefix(maskVal, "data:image/png;base64,") {
		t.Fatalf("mask part not normalized to png data URI: %s", imgReq.Mask)
	}

	// 归一化结果可直通 parts 组装（multipart → BASE_IMAGE/MASK 全链路）
	req, err := convertForTest(t, string(normalized))
	if err != nil {
		t.Fatalf("convert normalized body failed: %v", err)
	}
	parts := req.Contents[0].Parts
	if len(parts) != 3 { // BASE_IMAGE + MASK + 非空 prompt 的 text part
		t.Fatalf("expected 3 parts, got %d", len(parts))
	}
	if parts[2].Text != "make the sky sunset" {
		t.Fatalf("prompt part lost in multipart pipeline: %+v", parts[2])
	}
	if parts[0].ImageMetadata == nil || parts[0].ImageMetadata.ReferenceType != "BASE_IMAGE" ||
		parts[1].ImageMetadata == nil || parts[1].ImageMetadata.ReferenceType != "MASK" {
		t.Fatalf("multipart mask editing parts malformed: %+v", parts)
	}
}

// TestImagesEditsModeRouting edits 模式接入：banana 走 generateContent，imagen 显式拒绝
func TestImagesEditsModeRouting(t *testing.T) {
	newInfo := func(model string) *common.RelayInfo {
		return &common.RelayInfo{
			RelayMode: int(constant.RelayModeImagesEdits),
			ChannelMeta: &common.ChannelMeta{
				BaseURL:           "https://upstream.example.com",
				UpstreamModelName: model,
			},
		}
	}

	a := &Adaptor{}
	banana := newInfo("gemini-nano-banana-3")
	a.Init(banana)
	action, err := a.getRelayAction(banana)
	if err != nil || action != "generateContent" {
		t.Fatalf("banana edits should map to generateContent, got action=%q err=%v", action, err)
	}
	url, err := a.GetRequestURL(banana)
	if err != nil || !strings.HasSuffix(url, "/v1beta/models/gemini-nano-banana-3:generateContent") {
		t.Fatalf("banana edits URL mismatch: %q err=%v", url, err)
	}

	imagen := newInfo("imagen-3.0-generate-002")
	a.Init(imagen)
	if _, err := a.GetRequestURL(imagen); err == nil || !strings.Contains(err.Error(), "do not support /v1/images/edits") {
		t.Fatalf("imagen+edits should be rejected explicitly, got err=%v", err)
	}
}
