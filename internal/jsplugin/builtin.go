package jsplugin

import (
	"embed"
	"io/fs"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

// 内置 JS 插件：go:embed 打进二进制（目录 builtin/{key}/plugin.js）。
// 启动时由 Registry.Bootstrap 幂等 seed/refresh 到 js_plugin_versions（source=builtin）：
//   - 同 key+version 的 upload 行不被触碰（上传优先）
//   - builtin 行源码变化（版本升级）时刷新，enabled/active 状态保留在原行
//   - 新版本号以 inactive 入库，由管理员显式激活（升级不改变运行行为）
//   - 历次升级遗留的过期内置版本行（不在二进制内）由管理员在版本历史中选择性
//     手动删除（List 标记 stale、DeleteVersion 放行），不做自动清理
//   - 二进制内已下线的内置 key（如 golden 已改为纯模板），启动时清理其 builtin 行
//
// 内置行中仅过期内置版本可在管理端删除（当前二进制版本删了会在下次 seed 复活）；
// 删除激活中的上传版本后，同 key 回落激活最新内置版本。
//
//go:embed all:builtin
var builtinFS embed.FS

// 作者起步模板（golden 参考实现源码）：不随启动 seed 为插件实例，仅供管理端
// 模板下载端点与 AI 助手技能注入（internal/logic/aiassistant/skills）引用。
//
//go:embed template/plugin.js
var templateFS embed.FS

// TemplateSource 返回插件作者起步模板：golden 参考实现的源码全文（管理端
// 模板下载端点用，作者抄它起步、删掉不需要的钩子）。embed 静态资源读取失败
// 属编译期问题（该文件随二进制分发），此时返回空串由调用方按空源码呈现。
func TemplateSource() string {
	data, err := fs.ReadFile(templateFS, "template/plugin.js")
	if err != nil {
		return ""
	}
	return string(data)
}

// BuiltinKeys 返回二进制内全部内置插件的 key（目录名，compileBuiltins 已保证与 manifest.key 一致），字母序。
func BuiltinKeys() []string {
	entries, err := fs.ReadDir(builtinFS, "builtin")
	if err != nil {
		return nil
	}
	var keys []string
	for _, entry := range entries {
		if entry.IsDir() {
			keys = append(keys, entry.Name())
		}
	}
	sort.Strings(keys)
	return keys
}

// BuiltinSource 返回指定内置插件的源码全文（AI 助手按需读取参考实现用）。
// key 只允许是单段目录名，不存在或缺少 plugin.js 时返回错误。
func BuiltinSource(key string) (string, error) {
	if key == "" || key == "." || key == ".." || strings.ContainsAny(key, `/\`) {
		return "", gerror.Newf("内置插件 key 不合法: %q", key)
	}
	data, err := fs.ReadFile(builtinFS, "builtin/"+key+"/plugin.js")
	if err != nil {
		return "", gerror.Wrapf(err, "内置插件 %s 不存在或缺少 plugin.js", key)
	}
	return string(data), nil
}

// compileBuiltins 编译全部内置插件（启动 seed 与单测共用）。
// 单个插件编译失败返回错误——内置插件随版本发布，编译失败属发布缺陷，
// 启动路径只跳过并记日志（不阻断服务），单测路径直接失败。
func compileBuiltins(engine Engine) ([]*CompiledPlugin, error) {
	keys := BuiltinKeys()
	if keys == nil {
		return nil, gerror.New("读取内置插件目录失败")
	}
	var out []*CompiledPlugin
	for _, key := range keys {
		source, err := BuiltinSource(key)
		if err != nil {
			return nil, err
		}
		compiled, err := engine.Compile(source)
		if err != nil {
			return nil, gerror.Wrapf(err, "内置插件 %s 编译失败", key)
		}
		// 目录名必须与 manifest.key 一致：seed 以 compiled.Key 落库，目录名仅用于
		// 定位文件——不一致时（复制目录忘改 key）同一份源码会以两个 key 重复入库
		if compiled.Key != key {
			return nil, gerror.Newf("内置插件目录 %s 的 manifest.key 为 %q，两者必须一致", key, compiled.Key)
		}
		out = append(out, compiled)
	}
	return out, nil
}
