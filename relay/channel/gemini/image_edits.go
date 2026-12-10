package gemini

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/dto"
)

// Nano Banana 3（gemini-nano-banana-3）图片生成/编辑的入站归一化与取值解析。
//
// 上游约束（generateContent）：参考图/蒙版放 contents.parts 的 inlineData，二元蒙版
// 编辑用 part 级 imageMetadata.referenceType 标记角色（恰好 1 张 BASE_IMAGE + 1 张
// 尺寸一致的无损 PNG 蒙版 MASK）。网关入站是 OpenAI 形态——JSON（image/images/mask
// 字段）或 multipart 表单（官方 SDK images.edit() 的 image[]/mask 文件 part）——
// multipart 先归一化为 dto.ImageRequest 的 data URI 形态，再与 JSON 同走
// convertImageRequestToChat 的 parts 组装：
//   - multipart 文件 part → 读字节编 base64 data URI（纯内存转换）
//   - 字符串参考图 → data URI 原样、裸 base64 按 MIME 魔数嗅探包装
//   - http(s) URL 显式 400：generateContent 不抓取任意公网 URL（fileData 仅支持
//     Files API/GCS），静默透传上游必 400，显式报错并引导改用 base64
//   - multipart 标量字段只收白名单（model/prompt/n/size/quality/background/task），
//     OpenAI 专有参数（style/user 等）剥离

const (
	// geminiMaxInlineImageBytes 单张参考图/蒙版的原始字节上限（base64 编码前）。
	// Gemini generateContent 的 inlineData 请求体总上限约 20MB，单 part 以此为界，
	// 超限由上游按总大小兜底拒绝。
	geminiMaxInlineImageBytes = 20 << 20
	// geminiMaxScalarFieldBytes multipart 标量字段读取上限，与 handler 层防线同量级
	geminiMaxScalarFieldBytes = 64 << 10
)

// normalizeImagesRequestBody 把入站图片请求归一化为 JSON：multipart 表单转为
// dto.ImageRequest（参考图/蒙版为 data URI），JSON 形态原样返回。
func normalizeImagesRequestBody(requestBody []byte, info *common.RelayInfo) ([]byte, error) {
	contentType := ""
	if info.RequestHeaders != nil {
		contentType = info.RequestHeaders.Get("Content-Type")
	}
	mediaType, _, _ := mime.ParseMediaType(contentType)
	if !strings.HasPrefix(mediaType, "multipart/") {
		return requestBody, nil
	}
	return convertMultipartImages(requestBody, contentType)
}

// convertMultipartImages 解析 multipart 表单（官方 SDK images.edit()/generations），
// 组装 dto.ImageRequest 并序列化为 JSON。
func convertMultipartImages(body []byte, contentType string) ([]byte, error) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.HasPrefix(mediaType, "multipart/") || params["boundary"] == "" {
		return nil, constant.NewRequestError("invalid multipart Content-Type for images request", nil)
	}

	imgReq := dto.ImageRequest{}
	var images []string
	var mask string

	mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, perr := mr.NextPart()
		if perr == io.EOF {
			break
		}
		if perr != nil {
			return nil, constant.NewRequestError("invalid multipart form: "+perr.Error(), nil)
		}

		name := part.FormName()
		switch {
		case name == "image" || name == "image[]":
			dataURI, rerr := readImageFilePart(part)
			if rerr != nil {
				return nil, rerr
			}
			images = append(images, dataURI)
		case name == "mask":
			if mask != "" {
				return nil, constant.NewRequestError("at most one `mask` image is allowed", nil)
			}
			dataURI, rerr := readImageFilePart(part)
			if rerr != nil {
				return nil, rerr
			}
			mask = dataURI
		case part.FileName() != "":
			// 其他文件 part（SDK 附带的杂项载荷）：忽略
		default:
			val, rerr := readScalarImageField(part)
			if rerr != nil {
				return nil, rerr
			}
			applyImageScalarField(&imgReq, name, val)
		}
	}

	if len(images) == 1 {
		imgReq.Image = json.RawMessage(strconv.Quote(images[0]))
	} else if len(images) > 1 {
		arr, merr := json.Marshal(images)
		if merr != nil {
			return nil, fmt.Errorf("marshal image array: %w", merr)
		}
		imgReq.Image = arr
	}
	if mask != "" {
		imgReq.Mask = json.RawMessage(strconv.Quote(mask))
	}

	out, merr := json.Marshal(imgReq)
	if merr != nil {
		return nil, fmt.Errorf("marshal normalized image request: %w", merr)
	}
	return out, nil
}

// readImageFilePart 读取 image[]/mask part：文件 part 读原始字节（上限
// geminiMaxInlineImageBytes）编成 data URI；字符串 part 返回原文（URL/裸 base64，
// 取值合法性统一由 inlineDataFromRefValue 校验）。
func readImageFilePart(part *multipart.Part) (string, error) {
	if part.FileName() == "" {
		raw, err := io.ReadAll(io.LimitReader(part, geminiMaxScalarFieldBytes+1))
		if err != nil {
			return "", constant.NewRequestError("read image field failed: "+err.Error(), nil)
		}
		if len(raw) > geminiMaxScalarFieldBytes {
			return "", constant.NewRequestError(fmt.Sprintf("image field exceeds %d bytes", geminiMaxScalarFieldBytes), nil)
		}
		return string(raw), nil
	}

	raw, err := io.ReadAll(io.LimitReader(part, geminiMaxInlineImageBytes+1))
	if err != nil {
		return "", constant.NewRequestError("read image part failed: "+err.Error(), nil)
	}
	if len(raw) > geminiMaxInlineImageBytes {
		return "", constant.NewRequestError(fmt.Sprintf("reference image exceeds %d MB limit", geminiMaxInlineImageBytes>>20), nil)
	}
	if len(raw) == 0 {
		return "", constant.NewRequestError("reference image part is empty", nil)
	}
	mimeType := imagePartMIME(part.Header.Get("Content-Type"), raw)
	if !strings.HasPrefix(mimeType, "image/") {
		return "", constant.NewRequestError("unsupported reference image content type: "+mimeType, nil)
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

// readScalarImageField 读取标量字段 part（带读取上限防线）。
func readScalarImageField(part *multipart.Part) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(part, geminiMaxScalarFieldBytes+1))
	if err != nil {
		return "", constant.NewRequestError("read multipart field failed: "+err.Error(), nil)
	}
	if len(raw) > geminiMaxScalarFieldBytes {
		return "", constant.NewRequestError(fmt.Sprintf("multipart field %q exceeds %d bytes", part.FormName(), geminiMaxScalarFieldBytes), nil)
	}
	return string(raw), nil
}

// applyImageScalarField 把表单标量字段写入 ImageRequest：只收转换器认识的字段，
// OpenAI 专有参数（style/user/input_fidelity 等）静默剥离。
func applyImageScalarField(imgReq *dto.ImageRequest, name, value string) {
	switch name {
	case "model":
		imgReq.Model = value
	case "prompt":
		imgReq.Prompt = value
	case "n":
		if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
			imgReq.N = &n
		}
	case "size":
		imgReq.Size = value
	case "quality":
		imgReq.Quality = value
	case "background":
		imgReq.Background = value
	case "task":
		imgReq.Task = value
	}
}

// imagePartMIME 确定文件 part 的 MIME：优先取 part 声明的 image/* 类型，
// 否则按字节魔数嗅探；识别不出返回非 image/* 结果由调用方显式拒绝。
func imagePartMIME(declared string, raw []byte) string {
	if declared != "" {
		if mt, _, err := mime.ParseMediaType(declared); err == nil && strings.HasPrefix(mt, "image/") {
			return mt
		}
	}
	return http.DetectContentType(raw)
}

// inlineDataFromRefValue 把参考图/蒙版取值转为 Gemini inlineData：data URI 拆解
// MIME 与 base64 载荷，裸 base64 按 MIME 魔数嗅探，http(s) URL 显式拒绝。
func inlineDataFromRefValue(v string) (*dto.GeminiInlineData, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, constant.NewRequestError("reference image value must not be empty", nil)
	}
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		return nil, constant.NewRequestError(
			"Gemini image requests do not support http(s) image URLs (generateContent cannot fetch arbitrary URLs); pass the image as base64 (data URI or bare base64)", nil)
	}
	if strings.HasPrefix(v, "data:") {
		comma := strings.Index(v, ",")
		if comma < 0 {
			return nil, constant.NewRequestError("invalid data URI for reference image", nil)
		}
		meta := v[len("data:"):comma]
		mimeType := strings.TrimSpace(strings.Split(meta, ";")[0])
		payload := v[comma+1:]
		if mimeType == "" {
			mimeType = sniffImageMIMEFromBase64(payload)
		}
		if !strings.HasPrefix(mimeType, "image/") {
			return nil, constant.NewRequestError("reference image data URI must declare an image/* MIME type, got "+mimeType, nil)
		}
		return &dto.GeminiInlineData{MimeType: mimeType, Data: payload}, nil
	}
	// 裸 base64：按解码头部字节的魔数嗅探 MIME
	mimeType := sniffImageMIMEFromBase64(v)
	if !strings.HasPrefix(mimeType, "image/") {
		return nil, constant.NewRequestError("cannot determine image MIME from base64 payload", nil)
	}
	return &dto.GeminiInlineData{MimeType: mimeType, Data: v}, nil
}

// sniffImageMIMEFromBase64 解码 base64 头部字节按魔数嗅探 MIME；
// 无法识别时返回非 image/* 结果由调用方显式拒绝。
func sniffImageMIMEFromBase64(s string) string {
	dec := base64.NewDecoder(base64.StdEncoding, strings.NewReader(s))
	head := make([]byte, 64)
	n, _ := io.ReadFull(dec, head)
	if n == 0 {
		return "application/octet-stream"
	}
	return http.DetectContentType(head[:n])
}

// collectRefImages 汇总 image（string 或 string[]）与 images（string[]）参考图，
// 保持入参顺序（image 在前、images 在后）。
func collectRefImages(imgReq *dto.ImageRequest) ([]string, error) {
	var refs []string
	for _, raw := range []json.RawMessage{imgReq.Image, imgReq.Images} {
		if len(raw) == 0 {
			continue
		}
		var single string
		if err := json.Unmarshal(raw, &single); err == nil {
			refs = append(refs, single)
			continue
		}
		var arr []string
		if err := json.Unmarshal(raw, &arr); err == nil {
			refs = append(refs, arr...)
			continue
		}
		return nil, constant.NewRequestError("`image`/`images` must be a string or array of strings (base64 or data URI)", nil)
	}
	return refs, nil
}

// maskStringValue 解析 mask 字段取值（base64/data URI 字符串）。
func maskStringValue(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", constant.NewRequestError("`mask` must be a base64 or data URI string", nil)
	}
	return s, nil
}
