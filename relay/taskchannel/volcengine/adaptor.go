package volcengine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/constant"
	"github.com/qianfree/team-api/relay/taskchannel"
)

func init() {
	taskchannel.Register(constant.ProviderVolcengine, func() common.TaskAdaptor {
		return &VolcengineVideoAdaptor{}
	})
}

// ==================== 请求/响应结构体 ====================

// contentItem 火山引擎 content 数组项
type contentItem struct {
	Type     string    `json:"type,omitempty"`
	Text     string    `json:"text,omitempty"`
	ImageURL *mediaURL `json:"image_url,omitempty"`
	VideoURL *mediaURL `json:"video_url,omitempty"`
	AudioURL *mediaURL `json:"audio_url,omitempty"`
	Role     string    `json:"role,omitempty"`
}

type mediaURL struct {
	URL string `json:"url,omitempty"`
}

// submitRequest 提交任务请求体
type submitRequest struct {
	Model           string        `json:"model"`
	Content         []contentItem `json:"content,omitempty"`
	Resolution      string        `json:"resolution,omitempty"`
	Ratio           string        `json:"ratio,omitempty"`
	Duration        *int          `json:"duration,omitempty"`
	Seed            *int          `json:"seed,omitempty"`
	Watermark       *bool         `json:"watermark,omitempty"`
	GenerateAudio   *bool         `json:"generate_audio,omitempty"`
	ReturnLastFrame *bool         `json:"return_last_frame,omitempty"`
}

// volcengineMetadata 火山引擎 metadata 参数结构体（用于 UnmarshalMetadata 映射）
type volcengineMetadata struct {
	Content         []contentItem `json:"content,omitempty"`
	Resolution      string        `json:"resolution,omitempty"`
	Size            string        `json:"size,omitempty"` // /v1/videos 入站的分辨率承载字段（metadata.size），resolution 未指定时回退消费
	Ratio           string        `json:"ratio,omitempty"`
	Duration        *int          `json:"duration,omitempty"`
	Seed            *int          `json:"seed,omitempty"`
	Watermark       *bool         `json:"watermark,omitempty"`
	GenerateAudio   *bool         `json:"generate_audio,omitempty"`
	ReturnLastFrame *bool         `json:"return_last_frame,omitempty"`
}

// submitResponse 提交任务响应
type submitResponse struct {
	ID string `json:"id"`
}

// taskResponse 查询任务响应
type taskResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Status  string `json:"status"`
	Content struct {
		VideoURL string `json:"video_url"`
	} `json:"content"`
	Seed            int    `json:"seed"`
	Duration        int    `json:"duration"`
	Ratio           string `json:"ratio"`
	Resolution      string `json:"resolution"`
	FramesPerSecond int    `json:"framespersecond"`
	Usage           struct {
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
}

// ==================== Adaptor 实现 ====================

type VolcengineVideoAdaptor struct {
	info *common.RelayInfo
}

func (a *VolcengineVideoAdaptor) Init(info *common.RelayInfo) {
	a.info = info
}

func (a *VolcengineVideoAdaptor) ValidateRequest(_ context.Context, _ *common.RelayInfo, body []byte) *common.TaskError {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		return &common.TaskError{StatusCode: http.StatusBadRequest, Message: "invalid request body"}
	}
	if _, ok := req["model"]; !ok {
		return &common.TaskError{StatusCode: http.StatusBadRequest, Message: "model is required"}
	}
	if refs := common.ReferencesFromTaskBody(req); len(refs) > 0 {
		model, _ := req["model"].(string)
		return validateSeedanceReferences(model, refs)
	}
	return nil
}

func (a *VolcengineVideoAdaptor) EstimateBilling(_ context.Context, info *common.RelayInfo, body []byte) map[string]any {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		return map[string]any{}
	}

	ratios := make(map[string]any)

	// 提取 duration：spec.duration 为真实秒数（per_second 矩阵计费用），
	// duration 为存量 token 伪装路径信号（语义同为秒，行为不变）
	duration := extractDuration(req)
	if duration > 0 {
		ratios["spec.duration"] = float64(duration)
		ratios["duration"] = float64(duration)
	}

	// 提取 resolution：spec.resolution 为规格原值（per_second 矩阵查价键，如 "720p"），
	// resolution 为存量硬编码乘数（token 伪装路径用，待模型迁移 per_second 后废弃）
	if resolution := extractResolution(req); resolution != "" {
		ratios["spec.resolution"] = resolution
		ratios["resolution"] = resolutionMultiplier(resolution)
	}

	// 检测是否含视频输入，应用折扣比率
	if hasVideoInput(req) {
		if ratio, ok := getVideoInputRatio(info.ChannelMeta.UpstreamModelName); ok {
			ratios["video_input"] = ratio
		}
	}

	return ratios
}

// ExtraProtectedPaths extra 禁止改写的计费规格字段：时长（duration 及其帧数等价写法 frames）与分辨率
func (a *VolcengineVideoAdaptor) ExtraProtectedPaths() []string {
	return []string{"duration", "frames", "resolution"}
}

func (a *VolcengineVideoAdaptor) AdjustBillingOnSubmit(_ *common.RelayInfo, _ []byte) map[string]any {
	return nil
}

func (a *VolcengineVideoAdaptor) BuildRequestURL(info *common.RelayInfo) (string, error) {
	baseURL := strings.TrimRight(info.ChannelMeta.BaseURL, "/")
	// 兼容 base URL 带 /api 后缀的情况
	baseURL = strings.TrimSuffix(baseURL, "/api")
	return fmt.Sprintf("%s/api/v3/contents/generations/tasks", baseURL), nil
}

func (a *VolcengineVideoAdaptor) BuildRequestHeader(header http.Header, info *common.RelayInfo) error {
	header.Set("Authorization", "Bearer "+info.ChannelMeta.ApiKey)
	header.Set("Content-Type", "application/json")
	header.Set("Accept", "application/json")
	return nil
}

func (a *VolcengineVideoAdaptor) BuildRequestBody(_ context.Context, info *common.RelayInfo, body []byte) (io.Reader, error) {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		return strings.NewReader(string(body)), nil
	}

	// 构建火山引擎请求
	volcReq := submitRequest{}

	// 模型名
	if info.ChannelMeta.IsModelMapped && info.ChannelMeta.UpstreamModelName != "" {
		volcReq.Model = info.ChannelMeta.UpstreamModelName
	} else if m, ok := req["model"].(string); ok {
		volcReq.Model = m
	}

	// content 数组
	volcReq.Content = []contentItem{}

	// 从 prompt 提取文本
	if prompt, ok := req["prompt"].(string); ok && prompt != "" {
		volcReq.Content = append(volcReq.Content, contentItem{
			Type: "text",
			Text: prompt,
		})
	}

	// 参考素材：references[] 为唯一权威来源（带 role、保持原序），忽略兼容字段 images[] 防重复；
	// 无 references 时沿用 images 数组
	if refs := common.ReferencesFromTaskBody(req); len(refs) > 0 {
		volcReq.Content = append(volcReq.Content, referenceContentItems(refs)...)
	} else if images, ok := req["images"].([]any); ok {
		for _, img := range images {
			if url, ok := img.(string); ok {
				volcReq.Content = append(volcReq.Content, contentItem{
					Type:     "image_url",
					ImageURL: &mediaURL{URL: url},
				})
			}
		}
	}

	// 从 metadata 中提取额外参数
	metadata := taskchannel.ExtractMetadata(req)
	var meta volcengineMetadata
	if err := taskchannel.UnmarshalMetadata(metadata, &meta); err != nil {
		return nil, fmt.Errorf("parse volcengine metadata: %w", err)
	}
	// content 数组中的额外项（如 video_url、audio_url）
	volcReq.Content = append(volcReq.Content, meta.Content...)
	volcReq.Resolution = meta.Resolution
	if volcReq.Resolution == "" {
		// /v1/videos 入站的分辨率承载在 metadata.size，档位词回退消费
		//（WxH 像素串等非档位值不派生，维持上游默认档兜底）
		volcReq.Resolution = volcSizeTier(meta.Size)
	}
	volcReq.Ratio = meta.Ratio
	volcReq.Duration = meta.Duration
	volcReq.Seed = meta.Seed
	volcReq.Watermark = meta.Watermark
	volcReq.GenerateAudio = meta.GenerateAudio
	volcReq.ReturnLastFrame = meta.ReturnLastFrame

	// 从根层级提取 resolution（支持 input.resolution 格式）
	if v, ok := req["resolution"].(string); ok && v != "" && volcReq.Resolution == "" {
		volcReq.Resolution = v
	}

	// 从根层级提取 duration（支持 input.duration 格式，兼容 string 和 number 类型）
	if volcReq.Duration == nil {
		switch d := req["duration"].(type) {
		case float64:
			if d > 0 {
				di := int(d)
				volcReq.Duration = &di
			}
		case string:
			if parsed, err := parseInt(d); err == nil && parsed > 0 {
				volcReq.Duration = &parsed
			}
		}
	}

	// seconds 字段映射到 duration
	if seconds, ok := req["seconds"].(string); ok {
		if s, err := parseInt(seconds); err == nil && s > 0 {
			volcReq.Duration = &s
		}
	}

	// 确保至少有一个 text content
	hasText := false
	for _, c := range volcReq.Content {
		if c.Type == "text" {
			hasText = true
			break
		}
	}
	if !hasText {
		if prompt, ok := req["prompt"].(string); ok {
			volcReq.Content = append(volcReq.Content, contentItem{Type: "text", Text: prompt})
		}
	}

	data, err := json.Marshal(volcReq)
	if err != nil {
		return nil, fmt.Errorf("marshal volcengine request: %w", err)
	}
	return strings.NewReader(string(data)), nil
}

func (a *VolcengineVideoAdaptor) DoRequest(ctx context.Context, info *common.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	url, err := a.BuildRequestURL(info)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, requestBody)
	if err != nil {
		return nil, err
	}
	if err := a.BuildRequestHeader(req.Header, info); err != nil {
		return nil, err
	}
	client := common.NewPooledClient(120, info.ChannelMeta.Settings.UseProxy)
	return client.Do(req)
}

func (a *VolcengineVideoAdaptor) DoResponse(_ context.Context, resp *http.Response, _ *common.RelayInfo) (string, []byte, *common.TaskError) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil, &common.TaskError{StatusCode: http.StatusInternalServerError, Message: "read response failed"}
	}

	// 非成功状态码
	if resp.StatusCode != http.StatusOK {
		msg := string(body)
		if msg == "" {
			msg = fmt.Sprintf("upstream returned status %d", resp.StatusCode)
		}
		return "", body, &common.TaskError{
			StatusCode: resp.StatusCode,
			Message:    msg,
		}
	}

	var result submitResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", body, &common.TaskError{StatusCode: http.StatusInternalServerError, Message: "parse response failed"}
	}
	if result.ID == "" {
		return "", body, &common.TaskError{StatusCode: http.StatusInternalServerError, Message: "upstream returned empty task id"}
	}
	return result.ID, body, nil
}

func (a *VolcengineVideoAdaptor) FetchTask(ctx context.Context, baseURL, apiKey string, taskData []byte) (*http.Response, error) {
	var data struct {
		TaskID   string `json:"task_id"`
		UseProxy bool   `json:"use_proxy"`
	}
	if err := json.Unmarshal(taskData, &data); err != nil {
		return nil, fmt.Errorf("volcengine: invalid task data: %w", err)
	}

	url := fmt.Sprintf("%s/api/v3/contents/generations/tasks/%s", strings.TrimSuffix(strings.TrimRight(baseURL, "/"), "/api"), data.TaskID)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := common.NewPooledClient(30, data.UseProxy)
	return client.Do(req)
}

func (a *VolcengineVideoAdaptor) ParseTaskResult(body []byte) (*common.TaskInfo, error) {
	var resp taskResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("volcengine: parse task result: %w", err)
	}

	info := &common.TaskInfo{Data: body}

	// 提取 token 用量
	if resp.Usage.TotalTokens > 0 {
		info.CompletionTokens = resp.Usage.CompletionTokens
		info.TotalTokens = resp.Usage.TotalTokens
		info.PromptTokens = resp.Usage.TotalTokens - resp.Usage.CompletionTokens
	}

	switch resp.Status {
	case "pending", "queued":
		info.Status = common.TaskStatusQueued
		info.Progress = "10%"
	case "processing", "running":
		info.Status = common.TaskStatusInProgress
		info.Progress = "50%"
	case "succeeded":
		info.Status = common.TaskStatusSuccess
		info.Progress = "100%"
		info.ResultURL = resp.Content.VideoURL
		// 用量摘要（纯展示）：任务级 duration/resolution + usage tokens。
		// 官方口径输入 token 恒 0（total = completion），0 亦有对账意义故照常透出
		info.UsageSummary = &common.TaskUsageSummary{
			PromptTokens:     common.UsageI(info.PromptTokens),
			CompletionTokens: common.UsageI(info.CompletionTokens),
			TotalTokens:      common.UsageI(info.TotalTokens),
			Resolution:       resp.Resolution,
		}
		if resp.Duration > 0 {
			info.UsageSummary.OutputVideoSeconds = common.UsageF(float64(resp.Duration))
		}
	case "failed":
		info.Status = common.TaskStatusFailure
		info.FailReason = resp.Error.Message
	default:
		info.Status = common.TaskStatusInProgress
		info.Progress = "30%"
	}

	return info, nil
}

func (a *VolcengineVideoAdaptor) GetModelList() []string {
	return ModelList
}

func (a *VolcengineVideoAdaptor) GetChannelName() string {
	return channelName
}

// ==================== 辅助函数 ====================

// hasVideoInput 检测请求是否包含视频输入（references 的 reference_video 或 metadata.content 的 video_url）
func hasVideoInput(req map[string]any) bool {
	for _, ref := range common.ReferencesFromTaskBody(req) {
		if ref.Role == common.RefRoleReferenceVideo {
			return true
		}
	}
	metadata := taskchannel.ExtractMetadata(req)
	if len(metadata) == 0 {
		return false
	}
	var meta struct {
		Content []contentItem `json:"content"`
	}
	if taskchannel.UnmarshalMetadata(metadata, &meta) != nil {
		return false
	}
	for _, c := range meta.Content {
		if c.Type == "video_url" || c.VideoURL != nil {
			return true
		}
	}
	return false
}

func parseInt(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

// extractDuration 从请求中提取 duration 秒数
func extractDuration(req map[string]any) int {
	// 从根层级提取（支持 input.duration 展平后的 string 和 number 类型）
	switch d := req["duration"].(type) {
	case float64:
		if d > 0 {
			return int(d)
		}
	case string:
		if parsed, err := parseInt(d); err == nil && parsed > 0 {
			return parsed
		}
	}
	// 从 metadata 提取
	metadata := taskchannel.ExtractMetadata(req)
	var meta struct {
		Duration *int `json:"duration"`
	}
	if taskchannel.UnmarshalMetadata(metadata, &meta) == nil && meta.Duration != nil && *meta.Duration > 0 {
		return *meta.Duration
	}
	if s, ok := req["seconds"].(string); ok {
		if d, err := parseInt(s); err == nil && d > 0 {
			return d
		}
	}
	return 5
}

// extractResolution 从请求中提取 resolution
func extractResolution(req map[string]any) string {
	// 从根层级提取（支持 input.resolution 展平后的值）
	if r, ok := req["resolution"].(string); ok && r != "" {
		return r
	}
	// 从 metadata 提取（resolution 优先，/v1/videos 入站的 size 档位词回退）
	metadata := taskchannel.ExtractMetadata(req)
	var meta struct {
		Resolution string `json:"resolution"`
		Size       string `json:"size"`
	}
	if taskchannel.UnmarshalMetadata(metadata, &meta) == nil {
		if meta.Resolution != "" {
			return meta.Resolution
		}
		if tier := volcSizeTier(meta.Size); tier != "" {
			return tier
		}
	}
	return "720p"
}

// volcSizeTier /v1/videos 入站 size 的档位词消费口径：480p/720p/1080p/4k
// 归一小写通过；WxH 像素串等其余值不派生（上游只收档位词，透传会 400，
// 维持上游默认档兜底，见 videos_pipeline_test 的 Seedance 用例）。
func volcSizeTier(v string) string {
	normalized := strings.ToLower(strings.TrimSpace(v))
	switch normalized {
	case "480p", "720p", "1080p", "4k":
		return normalized
	}
	return ""
}

// resolutionMultiplier 分辨率乘数（相对于 480p）
func resolutionMultiplier(resolution string) float64 {
	switch resolution {
	case "480p":
		return 1.0
	case "720p":
		return 2.25
	case "1080p":
		return 5.06
	default:
		return 2.25
	}
}
