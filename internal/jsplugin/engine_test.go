package jsplugin

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/qianfree/team-api/internal/jsplugin/contract"
)

// goldenSource 读取作者模板（golden 参考实现）源码——已从 builtin/ 移至 template/，
// 不再随启动 seed 为插件实例，仅作模板与测试夹具。
func goldenSource(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("template/plugin.js")
	if err != nil {
		t.Fatalf("读取 golden 模板失败: %v", err)
	}
	return string(data)
}

func mustCompile(t *testing.T, source string) *CompiledPlugin {
	t.Helper()
	compiled, err := NewGojaEngine().Compile(source)
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	return compiled
}

func TestCompileGoldenManifest(t *testing.T) {
	compiled := mustCompile(t, goldenSource(t))
	m := compiled.Manifest
	if m.Key != "golden" || m.Version == "" {
		t.Fatalf("manifest 解析异常: %+v", m)
	}
	if len(m.Models) != 2 || m.Models[0] != "golden_music" || m.Models[1] != "golden_video" {
		t.Fatalf("models 解析异常: %v", m.Models)
	}
	if m.StandardVideos != "decodeVideos" {
		t.Fatalf("standardVideos 解析异常: %q", m.StandardVideos)
	}
	// 模板默认示范扩展模型：modelsFromConfig 指向 config 中的 extra_models text 型字段
	if m.ModelsFromConfig != "extra_models" {
		t.Fatalf("modelsFromConfig 解析异常: %q", m.ModelsFromConfig)
	}
	if field := m.ConfigFieldByKey("extra_models"); field == nil || field.Type != "text" || field.Encrypted {
		t.Fatalf("config 应包含 extra_models text 型非加密字段: %+v", m.Config)
	}
	if len(m.Routes) != 2 || m.Routes[0].Type != contract.RouteTypeSubmit || m.Routes[1].Type != contract.RouteTypeQuery {
		t.Fatalf("routes 解析异常: %+v", m.Routes)
	}
	if m.EffectiveFetchMode() != "per_task" {
		t.Fatalf("fetchMode 异常: %s", m.EffectiveFetchMode())
	}
}

func TestCompileRejectsImport(t *testing.T) {
	src := `import fs from "fs";` + "\n" + `export const meta = { apiVersion: 1, key: "x-y", name: "X", version: "1.0.0", models: ["m"], routes: [{method:"POST",path:"/s",type:"submit"}] };`
	if _, err := NewGojaEngine().Compile(src); err == nil {
		t.Fatal("带 import 的插件应当编译失败（v1 仅接受零依赖单文件）")
	}
}

func TestCompileRejectsBadManifest(t *testing.T) {
	src := `export const meta = { apiVersion: 1, key: "BAD KEY", name: "X", version: "1.0.0", models: ["m"], routes: [] };`
	if _, err := NewGojaEngine().Compile(src); err == nil {
		t.Fatal("非法 key/空 routes 应当校验失败")
	}
}

func callHook(t *testing.T, inst Instance, hook string, arg any) json.RawMessage {
	t.Helper()
	args, err := json.Marshal(arg)
	if err != nil {
		t.Fatalf("入参序列化失败: %v", err)
	}
	out, err := inst.Call(context.Background(), hook, args)
	if err != nil {
		t.Fatalf("钩子 %s 调用失败: %v", hook, err)
	}
	return out
}

func TestGoldenHookFlow(t *testing.T) {
	compiled := mustCompile(t, goldenSource(t))
	engine := NewGojaEngine()
	inst, err := engine.NewInstance(compiled, InstanceOptions{CallTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("创建实例失败: %v", err)
	}
	defer inst.Close()

	// decodeRequest
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(callHook(t, inst, "decodeRequest", contract.DecodeContext{
		Path: "/submit/music", Method: "POST",
		Params: map[string]string{"action": "music"},
		Body:   json.RawMessage(`{"prompt":"hello"}`),
	}), &decoded); err != nil {
		t.Fatalf("decodeRequest 返回非对象: %v", err)
	}
	res, err := contract.ValidateDecoded(decoded, false)
	if err != nil {
		t.Fatalf("decodeRequest 契约校验失败: %v", err)
	}
	if res.Kind != "submit" || res.Model != "golden_music" {
		t.Fatalf("decodeRequest 结果异常: %+v", res)
	}

	// buildSubmitRequest
	var builtRaw map[string]json.RawMessage
	if err := json.Unmarshal(callHook(t, inst, "buildSubmitRequest", contract.BuildSubmitContext{
		Body: res.RequestBody, Model: res.Model, ChannelBaseURL: "https://up.example.com",
	}), &builtRaw); err != nil {
		t.Fatalf("buildSubmitRequest 返回非对象: %v", err)
	}
	built, err := contract.ValidateBuiltRequest(builtRaw)
	if err != nil {
		t.Fatalf("buildSubmitRequest 契约校验失败: %v", err)
	}
	if built.Method != "POST" || !strings.HasPrefix(built.URL, "/v1/golden/submit") {
		t.Fatalf("buildSubmitRequest 结果异常: %+v", built)
	}

	// parseSubmitResponse
	var subRaw map[string]json.RawMessage
	_ = json.Unmarshal(callHook(t, inst, "parseSubmitResponse", contract.ParseSubmitContext{
		Status: 200, ResponseBody: json.RawMessage(`{"code":"success","data":"task-abc"}`),
	}), &subRaw)
	sub, err := contract.ValidateSubmitted(subRaw)
	if err != nil {
		t.Fatalf("parseSubmitResponse 契约校验失败: %v", err)
	}
	if sub.TaskID != "task-abc" {
		t.Fatalf("taskId 异常: %s", sub.TaskID)
	}

	// parseQueryResponse（processing → 未终态；state.polls 递增）
	taskRef := contract.QueryTaskRef{TaskID: "task-abc", TaskData: sub.TaskData, State: sub.State}
	var qRaw map[string]json.RawMessage
	_ = json.Unmarshal(callHook(t, inst, "parseQueryResponse", contract.ParseQueryContext{
		Status: 200, Tasks: []contract.QueryTaskRef{taskRef},
		ResponseBody: json.RawMessage(`{"status":"processing"}`),
	}), &qRaw)
	queried, err := contract.ValidateQueried(qRaw, []contract.QueryTaskRef{taskRef})
	if err != nil {
		t.Fatalf("parseQueryResponse 契约校验失败: %v", err)
	}
	if queried.Items[0].Done {
		t.Fatal("processing 状态不应终态")
	}

	// parseQueryResponse（success → done + taskData）
	_ = json.Unmarshal(callHook(t, inst, "parseQueryResponse", contract.ParseQueryContext{
		Status:       200,
		Tasks:        []contract.QueryTaskRef{{TaskID: "task-abc", State: queried.Items[0].State}},
		ResponseBody: json.RawMessage(`{"status":"success","data":{"audio_url":"https://oss/x.mp3"}}`),
	}), &qRaw)
	queried, err = contract.ValidateQueried(qRaw, []contract.QueryTaskRef{{TaskID: "task-abc"}})
	if err != nil {
		t.Fatalf("parseQueryResponse(success) 契约校验失败: %v", err)
	}
	if !queried.Items[0].Done {
		t.Fatal("success 状态应当终态")
	}

	// renderTask
	var rendRaw map[string]json.RawMessage
	_ = json.Unmarshal(callHook(t, inst, "renderTask", contract.RenderTaskContext{
		Task: contract.RenderTask{
			PublicTaskID: "task_pub1", TaskID: "task-abc", Model: "golden_music",
			Status: "SUCCESS", Data: queried.Items[0].TaskData,
		},
	}), &rendRaw)
	rend, err := contract.ValidateRendered(rendRaw)
	if err != nil {
		t.Fatalf("renderTask 契约校验失败: %v", err)
	}
	if !strings.Contains(string(rend.Body), "task_pub1") {
		t.Fatalf("renderTask 输出异常: %s", rend.Body)
	}
}

// TestGoldenStandardVideos golden 视频模型的标准端点解码（meta.standardVideos 示范）：
// /v1/videos 与 /v1/video/generations 两入口的归一通用任务体均映射为原生 requestBody，
// estimateUsage / buildSubmitRequest 下游无感复用（时长/首尾帧正确进入上游请求）。
func TestGoldenStandardVideos(t *testing.T) {
	compiled := mustCompile(t, goldenSource(t))
	inst, err := NewGojaEngine().NewInstance(compiled, InstanceOptions{CallTimeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("创建实例失败: %v", err)
	}
	defer inst.Close()

	// /v1/videos 形态：metadata.duration/size + references[]（唯一权威来源）
	var decodedRaw map[string]json.RawMessage
	_ = json.Unmarshal(callHook(t, inst, "decodeVideos", contract.StandardEntryContext{
		Surface: contract.SurfaceOpenAIVideos, Path: "/v1/videos", Model: "golden_video",
		Body: json.RawMessage(`{"model":"golden_video","prompt":"a cat","seconds":"8",` +
			`"references":[{"role":"first_frame","url":"https://cdn/f.png"},{"role":"last_frame","url":"https://cdn/l.png"}],` +
			`"metadata":{"duration":8,"size":"1280x720"}}`),
	}), &decodedRaw)
	decoded, err := contract.ValidateDecoded(decodedRaw, false)
	if err != nil {
		t.Fatalf("decodeVideos 契约校验失败: %v", err)
	}
	var reqBody map[string]any
	_ = json.Unmarshal(decoded.RequestBody, &reqBody)
	if reqBody["seconds"] != float64(8) || reqBody["size"] != "1280x720" ||
		reqBody["first_frame"] != "https://cdn/f.png" || reqBody["last_frame"] != "https://cdn/l.png" {
		t.Fatalf("通用任务体映射异常: %v", reqBody)
	}

	// /v1/video/generations 形态：顶层 seconds、兼容字段首帧（metadata.image）
	_ = json.Unmarshal(callHook(t, inst, "decodeVideos", contract.StandardEntryContext{
		Surface: contract.SurfaceVideoGenerations, Path: "/v1/video/generations", Model: "golden_video",
		Body: json.RawMessage(`{"model":"golden_video","prompt":"a dog","seconds":5,"metadata":{"image":"https://cdn/d.png"}}`),
	}), &decodedRaw)
	decoded, err = contract.ValidateDecoded(decodedRaw, false)
	if err != nil {
		t.Fatalf("decodeVideos（通用端点形态）契约校验失败: %v", err)
	}
	_ = json.Unmarshal(decoded.RequestBody, &reqBody)
	if reqBody["seconds"] != float64(5) || reqBody["first_frame"] != "https://cdn/d.png" {
		t.Fatalf("顶层秒数/兼容首帧映射异常: %v", reqBody)
	}

	// estimateUsage 视频按秒预扣
	var estRaw map[string]json.RawMessage
	_ = json.Unmarshal(callHook(t, inst, "estimateUsage", contract.EstimateUsageContext{
		Body: decoded.RequestBody, Model: decoded.Model,
	}), &estRaw)
	est, err := contract.ValidateHostUsage(estRaw)
	if v, _ := est.Number(contract.UsageOutputSeconds); err != nil || v != 5 {
		t.Fatalf("视频用量估算异常: %+v err=%v", est, err)
	}

	// buildSubmitRequest 携带映射后的参数
	var builtRaw map[string]json.RawMessage
	_ = json.Unmarshal(callHook(t, inst, "buildSubmitRequest", contract.BuildSubmitContext{
		Body: decoded.RequestBody, Model: decoded.Model, ChannelBaseURL: "https://up.example.com",
	}), &builtRaw)
	built, err := contract.ValidateBuiltRequest(builtRaw)
	if err != nil {
		t.Fatalf("buildSubmitRequest 契约校验失败: %v", err)
	}
	var submitBody map[string]any
	_ = json.Unmarshal(built.Body, &submitBody)
	if submitBody["seconds"] != float64(5) || submitBody["first_frame"] != "https://cdn/d.png" {
		t.Fatalf("上游请求应携带映射后的参数: %v", submitBody)
	}

	// 缺 prompt：标准端点同样拒绝
	if _, err := inst.Call(context.Background(), "decodeVideos", mustJSON(t, contract.StandardEntryContext{
		Surface: contract.SurfaceOpenAIVideos, Path: "/v1/videos", Model: "golden_video",
		Body: json.RawMessage(`{"model":"golden_video"}`),
	})); err == nil {
		t.Fatal("缺 prompt 应抛错")
	}
}

func TestCallTimeoutInterrupts(t *testing.T) {
	src := `export const meta = { apiVersion: 1, key: "spin-me", name: "S", version: "1.0.0", models: ["m"], routes: [{method:"POST",path:"/s",type:"submit"}] };
export function spin() { while (true) {} }`
	compiled := mustCompile(t, src)
	inst, err := NewGojaEngine().NewInstance(compiled, InstanceOptions{CallTimeout: 300 * time.Millisecond})
	if err != nil {
		t.Fatalf("创建实例失败: %v", err)
	}
	defer inst.Close()

	started := time.Now()
	_, err = inst.Call(context.Background(), "spin", json.RawMessage("null"))
	if err == nil {
		t.Fatal("死循环钩子应当超时")
	}
	if time.Since(started) > 3*time.Second {
		t.Fatalf("中断耗时异常: %s", time.Since(started))
	}
	var hookErr *HookError
	if !asHookError(err, &hookErr) {
		t.Fatalf("应当返回 HookError，得到: %v", err)
	}
}

func asHookError(err error, target **HookError) bool {
	he, ok := err.(*HookError)
	if ok {
		*target = he
	}
	return ok
}

func TestHookThrowBecomesHookError(t *testing.T) {
	src := `export const meta = { apiVersion: 1, key: "thrower", name: "T", version: "1.0.0", models: ["m"], routes: [{method:"POST",path:"/s",type:"submit"}] };
export function boom() { throw new Error("invalid_action"); }`
	compiled := mustCompile(t, src)
	inst, _ := NewGojaEngine().NewInstance(compiled, InstanceOptions{})
	defer inst.Close()

	_, err := inst.Call(context.Background(), "boom", json.RawMessage("null"))
	if err == nil {
		t.Fatal("应当返回错误")
	}
	hookErr, ok := err.(*HookError)
	if !ok {
		t.Fatalf("应当返回 HookError，得到: %T %v", err, err)
	}
	if !strings.Contains(hookErr.Message, "invalid_action") {
		t.Fatalf("错误消息异常: %s", hookErr.Message)
	}
}

func TestPoolConcurrencyAndReuse(t *testing.T) {
	compiled := mustCompile(t, goldenSource(t))
	pool := NewPluginPool(NewGojaEngine(), compiled, InstanceOptions{Concurrency: 4})
	defer pool.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := pool.Call(context.Background(), "decodeRequest", mustJSON(t, contract.DecodeContext{
				Path: "/submit/music", Params: map[string]string{"action": "music"},
			}))
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("并发调用失败: %v", err)
	}
	if pool.LiveInstances() > 4 {
		t.Fatalf("存活实例 %d 超过并发闸 4", pool.LiveInstances())
	}
}

func TestUnknownTopLevelFieldRejected(t *testing.T) {
	raw := map[string]json.RawMessage{
		"taskId":   json.RawMessage(`"t1"`),
		"surprise": json.RawMessage(`1`),
	}
	if _, err := contract.ValidateSubmitted(raw); err == nil {
		t.Fatal("未知顶层字段应当被拒绝")
	}
}

// TestCompileTopLevelLoopTimesOut 顶层死循环必须被 probe 超时拦截——否则挂死上传请求
// 与启动装载（Bootstrap 同步执行 Compile）。
func TestCompileTopLevelLoopTimesOut(t *testing.T) {
	src := `while (true) {}` + "\n" +
		`export const meta = { apiVersion: 1, key: "loop-x", name: "X", version: "1.0.0", models: ["m"], routes: [{method:"POST",path:"/s",type:"submit"}] };`
	engine := &GojaEngine{probeTimeout: 300 * time.Millisecond}
	if _, err := engine.Compile(src); err == nil {
		t.Fatal("顶层死循环应当在 probe 超时被拒绝")
	}
}

// TestInstanceInitLoopTimesOut probe 与实例环境不同（utils 仅实例侧注入）：
// 借 typeof utils 差异埋死循环的插件能通过 Compile，必须在 NewInstance 被超时拦下。
func TestInstanceInitLoopTimesOut(t *testing.T) {
	src := `if (typeof utils !== "undefined") { while (true) {} }` + "\n" +
		`export const meta = { apiVersion: 1, key: "loop-y", name: "Y", version: "1.0.0", models: ["m"], routes: [{method:"POST",path:"/s",type:"submit"}] };` + "\n" +
		`export function decodeRequest() { return { kind: "submit", model: "m" }; }`
	engine := &GojaEngine{probeTimeout: 2 * time.Second}
	compiled, err := engine.Compile(src)
	if err != nil {
		t.Fatalf("probe 无 utils，应当编译通过: %v", err)
	}
	if _, err := engine.NewInstance(compiled, InstanceOptions{CallTimeout: 300 * time.Millisecond}); err == nil {
		t.Fatal("实例侧死循环应当在 init 超时被拒绝（不能留下可挂死池调用的实例）")
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	return data
}
