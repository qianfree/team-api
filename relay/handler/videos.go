package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/relay/common"
)

// OpenAI Videos 协议（/v1/videos）核心处理：Video 对象构建、retrieve / delete / content。
// 协议规格见 docs/协议文档/OpenAI/OpenAI-Videos-API文档.md。
// 注意状态机只有 queued/in_progress/completed/failed 四值（无 cancelled），
// 错误分两层：请求层用 HTTP 错误（writeTaskError，OpenAI 格式），
// 生成层失败用 200 + status:"failed" + 内嵌 error 对象表达。

// videosProtocolOpenAI TaskRelayContext.Protocol 的 OpenAI Videos 协议标识
const videosProtocolOpenAI = "openai_videos"

// videosPollAfterMs 非终态任务 retrieve 响应头 openai-poll-after-ms 的建议轮询间隔（毫秒）。
// 官方 SDK poll() 优先读取该响应头，缺省时 SDK 自取 1000ms；视频任务耗时长，放慢到 2s。
const videosPollAfterMs = "2000"

// videosContentHTTPClient 成品内容回源拉流的 HTTP 客户端（大文件流式转发，整体超时兜底）
var videosContentHTTPClient = &http.Client{Timeout: 120 * time.Second}

// videoErrorObject 官方 VideoCreateError 的简化形态（misalignment 为 Sora 内容安全特有，第三方上游无对应，不透出）
type videoErrorObject struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// videoObject 官方 Video 对象。可空字段按官方 schema 输出 null（非省略）。
type videoObject struct {
	ID                 string            `json:"id"`
	Object             string            `json:"object"` // 恒为 "video"
	CreatedAt          int64             `json:"created_at"`
	CompletedAt        *int64            `json:"completed_at"`
	Status             string            `json:"status"` // queued / in_progress / completed / failed
	Progress           int               `json:"progress"`
	Model              string            `json:"model"`
	Prompt             *string           `json:"prompt"`
	Seconds            string            `json:"seconds,omitempty"`
	Size               string            `json:"size,omitempty"`
	Error              *videoErrorObject `json:"error"`
	RemixedFromVideoID *string           `json:"remixed_from_video_id"`
	ExpiresAt          *int64            `json:"expires_at"`
	// VideoURL 平台扩展字段（官方 schema 无此字段，SDK 忽略未知字段）：completed 时的
	// 交付链接（免鉴权可直接播放/下载；产物已转存时为对象存储预签名直链，否则为平台
	// 签名的回源代理链接）；官方 SDK 下载仍走 /content
	VideoURL string `json:"video_url,omitempty"`
	// Usage 平台扩展字段：completed 时的用量摘要（各渠道官方 usage 的归一并集，
	// 渠道上报了哪些字段才出现哪些；与 /v1/video/generations 查询同链路按需恢复）
	Usage *common.TaskUsageSummary `json:"usage,omitempty"`
}

// taskDeliveryResolver 成功任务的交付视图解析器（宿主经 SetTaskDeliveryResolver 注入；
// relay 层不依赖签名/存储实现）。nil = 不做交付门控、不输出链接。
var taskDeliveryResolver func(ctx context.Context, task *common.AsyncTask) common.TaskDelivery

// SetTaskDeliveryResolver 注入交付视图解析器（宿主启动期调用）。
func SetTaskDeliveryResolver(fn func(ctx context.Context, task *common.AsyncTask) common.TaskDelivery) {
	taskDeliveryResolver = fn
}

// resolveTaskDelivery 成功任务的交付视图（非成功任务 / 未注入解析器返回零值）。
func resolveTaskDelivery(ctx context.Context, task *common.AsyncTask) common.TaskDelivery {
	if taskDeliveryResolver == nil || task == nil || task.Status != "SUCCESS" {
		return common.TaskDelivery{}
	}
	return taskDeliveryResolver(ctx, task)
}

// deliveryPendingProgress 转存途中对外呈现的进度（上游已完成、平台交付未就绪）
const deliveryPendingProgress = 99

// videosStatusFromTask 平台任务状态 → 官方四值状态机映射
func videosStatusFromTask(status string) string {
	switch status {
	case "IN_PROGRESS":
		return "in_progress"
	case "SUCCESS":
		return "completed"
	case "FAILURE":
		return "failed"
	default:
		// NOT_START / SUBMITTED / QUEUED 及一切未知中间态都归入 queued
		return "queued"
	}
}

// videosProgressFromTask 平台进度（"42%" 字符串）→ 官方整数百分比。
// 解析失败时按状态给粗粒度值（第三方上游无进度信息时的兜底）。
func videosProgressFromTask(task *common.AsyncTask) int {
	if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(task.Progress, "%"))); err == nil {
		if n < 0 {
			return 0
		}
		if n > 100 {
			return 100
		}
		return n
	}
	switch videosStatusFromTask(task.Status) {
	case "completed":
		return 100
	case "in_progress":
		return 50
	default:
		return 0
	}
}

// videosEchoFromTask 从 PrivateData.request_echo 提取提交时的请求回显
func videosEchoFromTask(task *common.AsyncTask) videosRequestEcho {
	var echo videosRequestEcho
	if len(task.PrivateData) == 0 {
		return echo
	}
	var pd struct {
		RequestEcho *videosRequestEcho `json:"request_echo"`
	}
	if err := json.Unmarshal(task.PrivateData, &pd); err == nil && pd.RequestEcho != nil {
		echo = *pd.RequestEcho
	}
	return echo
}

// buildVideoObject 平台任务 → 官方 Video 对象
func buildVideoObject(task *common.AsyncTask) *videoObject {
	obj := &videoObject{
		ID:        task.PublicTaskID,
		Object:    "video",
		CreatedAt: task.CreatedAt.Unix(),
		Status:    videosStatusFromTask(task.Status),
		Progress:  videosProgressFromTask(task),
		Model:     task.ModelName,
	}

	echo := videosEchoFromTask(task)
	prompt := echo.Prompt
	obj.Prompt = &prompt
	obj.Seconds = echo.Seconds
	obj.Size = echo.Size

	if task.FinishTime != nil {
		completedAt := task.FinishTime.Unix()
		obj.CompletedAt = &completedAt
	}
	if obj.Status == "failed" {
		message := task.FailReason
		if message == "" {
			message = "video generation failed"
		}
		obj.Error = &videoErrorObject{Code: "video_generation_failed", Message: message}
	}
	return obj
}

// writeVideosSubmitResponse 提交成功响应：官方 Video 对象（初始 queued / progress 0）
func writeVideosSubmitResponse(w http.ResponseWriter, publicTaskID, modelName string, now time.Time, echo any) {
	obj := &videoObject{
		ID:        publicTaskID,
		Object:    "video",
		CreatedAt: now.Unix(),
		Status:    "queued",
		Progress:  0,
		Model:     modelName,
	}
	if echo != nil {
		if e, ok := echo.(videosRequestEcho); ok {
			prompt := e.Prompt
			obj.Prompt = &prompt
			obj.Seconds = e.Seconds
			obj.Size = e.Size
		}
	}
	writeJSON(w, http.StatusOK, obj)
}

// HandleVideosRetrieve GET /v1/videos/{video_id} 查询管线。
// 租户双键隔离（user_id + tenant_id）复用 GetTaskByPublicIDAndUser；软删除任务已被过滤，天然 404。
func HandleVideosRetrieve(
	ctx context.Context,
	videoID string,
	rc *TaskRelayContext,
	dataProvider common.TaskDataProvider,
) {
	task, err := dataProvider.GetTaskByPublicIDAndUser(ctx, videoID, rc.UserID, rc.TenantID)
	if err != nil {
		g.Log().Errorf(ctx, "HandleVideosRetrieve: query task failed, videoID=%s, err=%v", videoID, err)
		writeTaskError(rc.Writer, http.StatusInternalServerError, "query task failed", "")
		return
	}
	if task == nil {
		writeTaskError(rc.Writer, http.StatusNotFound, "No video found with id '"+videoID+"'.", "")
		return
	}

	obj := buildVideoObject(task)
	// 上游已完成但产物仍在转存 OSS：对外保持进行中，转存完成后才给完成态 + 链接
	if delivery := resolveTaskDelivery(ctx, task); delivery.Pending {
		obj.Status = "in_progress"
		obj.Progress = deliveryPendingProgress
		obj.CompletedAt = nil
	} else {
		obj.VideoURL = delivery.ContentURL
		// 终态成功任务附带用量摘要（扩展字段；provider 未实现恢复能力时静默省略，
		// 与 /v1/video/generations 查询端点同一恢复链路）
		if task.Status == string(common.TaskStatusSuccess) {
			if rec, ok := dataProvider.(common.TaskUsageRecoverer); ok {
				obj.Usage = rec.RecoverTaskUsage(ctx, task)
			}
		}
	}
	// 非终态附带官方轮询提示头（SDK poll() 优先读取）
	if obj.Status == "queued" || obj.Status == "in_progress" {
		rc.Writer.Header().Set("openai-poll-after-ms", videosPollAfterMs)
	}
	writeJSON(rc.Writer, http.StatusOK, obj)
}

// HandleVideosDelete DELETE /v1/videos/{video_id} 删除管线。
// 对齐官方语义「永久删除已完成/失败的视频及其资产」：仅终态可删；
// 网关侧软删除保留计费与审计记录，删除后查询/下载均按 404 处理（幂等）。
func HandleVideosDelete(
	ctx context.Context,
	videoID string,
	rc *TaskRelayContext,
	dataProvider common.TaskDataProvider,
) {
	task, err := dataProvider.GetTaskByPublicIDAndUser(ctx, videoID, rc.UserID, rc.TenantID)
	if err != nil {
		g.Log().Errorf(ctx, "HandleVideosDelete: query task failed, videoID=%s, err=%v", videoID, err)
		writeTaskError(rc.Writer, http.StatusInternalServerError, "query task failed", "")
		return
	}
	if task == nil {
		writeTaskError(rc.Writer, http.StatusNotFound, "No video found with id '"+videoID+"'.", "")
		return
	}

	// 仅终态（completed/failed）可删，进行中任务官方亦不允许删除
	if videosStatusFromTask(task.Status) != "completed" && videosStatusFromTask(task.Status) != "failed" {
		writeTaskError(rc.Writer, http.StatusBadRequest, "only completed or failed videos can be deleted", "video_not_deletable")
		return
	}
	// 未结算的终态任务删除会造成退款悬空：结算由轮询 cron 兜底完成后即可删除
	if !task.BillingSettled {
		writeTaskError(rc.Writer, http.StatusBadRequest, "video billing is not settled yet, retry later", "billing_pending")
		return
	}

	if err := dataProvider.SoftDeleteTask(ctx, task); err != nil {
		g.Log().Errorf(ctx, "HandleVideosDelete: soft delete failed, videoID=%s, err=%v", videoID, err)
		writeTaskError(rc.Writer, http.StatusInternalServerError, "delete video failed", "")
		return
	}
	g.Log().Infof(ctx, "HandleVideosDelete: video deleted, videoID=%s, tenant=%d, user=%d", videoID, rc.TenantID, rc.UserID)

	writeJSON(rc.Writer, http.StatusOK, map[string]any{
		"id":      task.PublicTaskID,
		"object":  "video.deleted",
		"deleted": true,
	})
}

// HandleVideosContent GET /v1/videos/{video_id}/content 成品下载管线。
// 平台代理输出字节（不透出上游 CDN 直链），供给顺序见 ServeTaskContent。
// 仅支持官方默认 variant=video；thumbnail/spritesheet 第三方上游无此资产。
func HandleVideosContent(
	ctx context.Context,
	videoID string,
	variant string,
	rc *TaskRelayContext,
	dataProvider common.TaskDataProvider,
) {
	if variant != "" && variant != "video" {
		writeTaskError(rc.Writer, http.StatusBadRequest, "unsupported content variant: "+variant, "unsupported_variant")
		return
	}

	task, err := dataProvider.GetTaskByPublicIDAndUser(ctx, videoID, rc.UserID, rc.TenantID)
	if err != nil {
		g.Log().Errorf(ctx, "HandleVideosContent: query task failed, videoID=%s, err=%v", videoID, err)
		writeTaskError(rc.Writer, http.StatusInternalServerError, "query task failed", "")
		return
	}
	if task == nil {
		writeTaskError(rc.Writer, http.StatusNotFound, "No video found with id '"+videoID+"'.", "")
		return
	}

	// 官方语义：仅 completed 可下载（未完成/失败均报错）
	// 转存途中与 retrieve 呈现的进行中保持一致
	if task.Status != "SUCCESS" || resolveTaskDelivery(ctx, task).Pending {
		writeTaskError(rc.Writer, http.StatusBadRequest, "video content is not available until the video is completed", "video_not_ready")
		return
	}
	ServeTaskContent(ctx, rc.Writer, rc.Request, task, "", dataProvider)
}

// ServeTaskContent 输出任务产物字节（调用方已完成归属与终态校验）。供给顺序：
//  1. 登记产物（JS 任务插件）：已转存读平台对象存储，未转存按声明回源代理
//     （url 直链 / 渠道鉴权端点 / inline base64）——dataProvider 实现 TaskContentOpener 时
//  2. 任务 ResultURL 回源（非插件任务；或产物读取失败时的兜底）
//
// 支持 HTTP Range（206 Partial Content）：
//   - Body 实现 io.ReadSeeker（如本地磁盘文件、inline 解码）且传入 req 时，直接交由 http.ServeContent 处理
//   - 回源 URL 代理场景自动透传客户端 Range 头与上游 206/416、Content-Range、Accept-Ranges 响应头
//
// key 为空 = 主产物；指定 key 时只供给该产物，不回落 ResultURL。
func ServeTaskContent(ctx context.Context, w http.ResponseWriter, req *http.Request, task *common.AsyncTask, key string, dataProvider common.TaskDataProvider) {
	rangeHeader := ""
	if req != nil {
		rangeHeader = req.Header.Get("Range")
	}

	openFailed := false
	if opener, ok := dataProvider.(common.TaskContentOpener); ok {
		openCtx := common.WithContentRange(ctx, rangeHeader)
		artifact, found, openErr := opener.OpenTaskContent(openCtx, task, key)
		switch {
		case found && openErr == nil && artifact != nil && artifact.Body != nil:
			defer artifact.Body.Close()
			writeArtifactContent(ctx, w, req, task.PublicTaskID, artifact)
			return
		case found && errors.Is(openErr, common.ErrArtifactExpired):
			// 保留期已过（对象已清理）：410 Gone，不再回落 ResultURL——上游直链同样早已失效
			writeTaskError(w, http.StatusGone, "artifact expired: retention policy has removed this artifact", "artifact_expired")
			return
		case found:
			openFailed = true
			g.Log().Warningf(ctx, "ServeTaskContent: open artifact failed, taskID=%s, key=%q, err=%v", task.PublicTaskID, key, openErr)
		case key != "":
			writeTaskError(w, http.StatusNotFound, "No content found with key '"+key+"'.", "content_not_found")
			return
		}
	}
	if key != "" && openFailed {
		writeTaskError(w, http.StatusBadGateway, "failed to fetch content", "")
		return
	}

	if task.ResultURL == "" {
		if openFailed {
			writeTaskError(w, http.StatusBadGateway, "failed to fetch video content", "")
			return
		}
		// 无登记产物且上游未给成品直链（如官方 sora 二跳 content）：明确报错
		writeTaskError(w, http.StatusBadRequest, "video content is not available for this task", "content_not_available")
		return
	}

	// ResultURL 来自上游响应持久化数据，仍做 scheme 白名单防异构值
	resultURL, err := url.Parse(task.ResultURL)
	if err != nil || (resultURL.Scheme != "http" && resultURL.Scheme != "https") {
		g.Log().Errorf(ctx, "ServeTaskContent: invalid result url, taskID=%s, url=%q, err=%v", task.PublicTaskID, task.ResultURL, err)
		writeTaskError(w, http.StatusInternalServerError, "invalid video result url", "")
		return
	}

	upReq, err := http.NewRequestWithContext(ctx, http.MethodGet, task.ResultURL, nil)
	if err != nil {
		g.Log().Errorf(ctx, "ServeTaskContent: build upstream request failed, taskID=%s, err=%v", task.PublicTaskID, err)
		writeTaskError(w, http.StatusInternalServerError, "invalid video result url", "")
		return
	}
	if rangeHeader != "" {
		upReq.Header.Set("Range", rangeHeader)
	}

	resp, err := videosContentHTTPClient.Do(upReq)
	if err != nil {
		// 上游拉流失败属预期内运营事件，用 Warningf 避免自动打栈（对齐任务提交链路日志分级）
		g.Log().Warningf(ctx, "ServeTaskContent: fetch upstream failed, taskID=%s, err=%v", task.PublicTaskID, err)
		writeTaskError(w, http.StatusBadGateway, "failed to fetch video content", "")
		return
	}
	defer resp.Body.Close()

	if rangeHeader != "" && resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		if cr := resp.Header.Get("Content-Range"); cr != "" {
			w.Header().Set("Content-Range", cr)
		}
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	if resp.StatusCode != http.StatusOK && !(rangeHeader != "" && resp.StatusCode == http.StatusPartialContent) {
		g.Log().Warningf(ctx, "ServeTaskContent: upstream status=%d, taskID=%s", resp.StatusCode, task.PublicTaskID)
		writeTaskError(w, http.StatusBadGateway, "failed to fetch video content", "")
		return
	}
	size, _ := strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
	writeContentStreamWithStatus(
		ctx, w, task.PublicTaskID, resp.Body,
		resp.Header.Get("Content-Type"), size,
		resp.StatusCode, resp.Header.Get("Content-Range"), resp.Header.Get("Accept-Ranges"),
	)
}

// writeArtifactContent 输出打开后的产物句柄：可寻址流优先走 http.ServeContent 原生处理 Range，
// 非寻址流透传上游状态码与 Range 头。
func writeArtifactContent(ctx context.Context, w http.ResponseWriter, req *http.Request, taskID string, artifact *common.StoredArtifact) {
	if artifact.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		if artifact.ContentRange != "" {
			w.Header().Set("Content-Range", artifact.ContentRange)
		}
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	contentType := artifact.ContentType
	if contentType == "" {
		contentType = "video/mp4"
	}
	if rs, ok := artifact.Body.(io.ReadSeeker); ok && req != nil {
		w.Header().Set("Content-Type", contentType)
		http.ServeContent(w, req, "", time.Time{}, rs)
		return
	}
	writeContentStreamWithStatus(
		ctx, w, taskID, artifact.Body, contentType, artifact.Size,
		artifact.StatusCode, artifact.ContentRange, artifact.AcceptRanges,
	)
}

// writeContentStreamWithStatus 产物流式输出（size<=0 时不设 Content-Length，走 chunked；
// statusCode<=0 默认 200 OK，透传 206/Content-Range/Accept-Ranges 供播放器按段加载）。
func writeContentStreamWithStatus(ctx context.Context, w http.ResponseWriter, taskID string, body io.Reader, contentType string, size int64, statusCode int, contentRange, acceptRanges string) {
	if contentType == "" {
		contentType = "video/mp4"
	}
	if statusCode <= 0 {
		statusCode = http.StatusOK
	}
	w.Header().Set("Content-Type", contentType)
	if acceptRanges != "" {
		w.Header().Set("Accept-Ranges", acceptRanges)
	}
	if contentRange != "" {
		w.Header().Set("Content-Range", contentRange)
	}
	if size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	w.WriteHeader(statusCode)
	if _, err := io.Copy(w, body); err != nil {
		// 响应头已发出，只能记录日志，无法再改写为错误响应
		g.Log().Warningf(ctx, "ServeTaskContent: stream copy failed, taskID=%s, err=%v", taskID, err)
	}
}
