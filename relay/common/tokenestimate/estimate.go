// Package tokenestimate 提供网关侧本地 token 计数，取代原先的「字符数/4」粗估。
//
// 计数基于 tiktoken BPE（词表编译期内嵌，见 loader.go，无运行时下载）：
//   - OpenAI 系模型按官方编码精确计数（gpt-4o/4.1/4.5/o 系/gpt-5 → o200k_base，
//     gpt-4/gpt-3.5 → cl100k_base）；
//   - 其余模型（Claude/Gemini/GLM/Qwen/DeepSeek 等，分词器不公开）统一以
//     cl100k_base 近似——对结构化文本（代码、JSON schema）和中文的误差远小于
//     按字节/4 的口径，通常在 ±10~20% 内。
//
// 所有入口不返回 error：编码初始化异常（词表损坏，实际不可能发生）时回退到
// CJK 字符加权启发式，保证调用方零成本接入。
package tokenestimate

import (
	"math"
	"strings"
	"sync"

	tiktoken "github.com/pkoukk/tiktoken-go"
)

var (
	once   sync.Once
	cl100k *tiktoken.Tiktoken
	o200k  *tiktoken.Tiktoken
	broken bool // 词表初始化失败，全部走启发式回退
)

// initEncodings 懒加载并常驻两个编码单例。tiktoken-go 的 GetEncoding 每次调用
// 都会重建 CoreBPE（含 10 万级词表的派生结构），必须自行缓存实例复用。
// 构造后的 CoreBPE 仅读取、regexp2 并发安全，可全局共享。
func initEncodings() {
	tiktoken.SetBpeLoader(embeddedLoader{})

	var err error
	if cl100k, err = tiktoken.GetEncoding(tiktoken.MODEL_CL100K_BASE); err != nil {
		broken = true
		cl100k, o200k = nil, nil
		return
	}
	// o200k 失败不影响 cl100k 路径：降级为 o200k=cl100k，仅 gpt-4o 系计数退化为近似
	if o200k, err = tiktoken.GetEncoding(tiktoken.MODEL_O200K_BASE); err != nil {
		o200k = cl100k
	}
}

func ensureLoaded() {
	once.Do(initEncodings)
}

// Warmup 在后台 goroutine 中预解析词表（cl100k+o200k 合计约数百毫秒、内存
// 增量约百余 MB），进程启动时调用一次，避免首个请求承担冷启动。
func Warmup() {
	go ensureLoaded()
}

// o200kPrefixes 是 tiktoken-go v0.1.8 内置映射表之后发布的 OpenAI 模型前缀，
// 命中即用 o200k_base。库内置表已覆盖 gpt-4/gpt-3.5 等旧模型，但旧模型与
// cl100k 回退口径一致，无需在此重复。
var o200kPrefixes = []string{
	"gpt-4o", "gpt-4.1", "gpt-4.5", "gpt-5",
	"chatgpt-4o", "chatgpt-5",
	"o1", "o3", "o4",
}

// encodingForModel 返回模型对应的编码单例；nil 表示初始化失败需走启发式。
func encodingForModel(model string) *tiktoken.Tiktoken {
	ensureLoaded()
	if broken {
		return nil
	}
	lower := strings.ToLower(model)
	for _, p := range o200kPrefixes {
		if lower == p || strings.HasPrefix(lower, p+"-") {
			return o200k
		}
	}
	return cl100k
}

// CountTextForModel 返回 text 在 model 对应编码下的 token 数。
// model 为空或非 OpenAI 模型时按 cl100k 近似。
func CountTextForModel(model, text string) int {
	return countWith(encodingForModel(model), text)
}

// CountText 返回 text 在默认近似编码（cl100k_base）下的 token 数。
func CountText(text string) int {
	ensureLoaded()
	return countWith(cl100k, text)
}

func countWith(enc *tiktoken.Tiktoken, text string) int {
	if text == "" {
		return 0
	}
	if enc == nil {
		return fallbackEstimate(text)
	}
	// EncodeOrdinary 把特殊标记（<|endoftext|> 等）当普通文本处理，
	// 不会像 Encode 那样命中 disallowed 分支 panic
	return len(enc.EncodeOrdinary(text))
}

// 回退启发式（词表不可用时）：按字符类别加权，CJK 表意文字 token 密度远高于拉丁字母。
const (
	latinTokenWeight = 0.25 // 拉丁字母/数字/空白/标点：约 4 字符/token
	cjkTokenWeight   = 0.6  // CJK 表意文字：约 1.67 字符/token
)

// fallbackEstimate 按字符类别粗略估算文本 token 数。
func fallbackEstimate(text string) int {
	if text == "" {
		return 0
	}
	var weighted float64
	for _, r := range text {
		if isCJK(r) {
			weighted += cjkTokenWeight
		} else {
			weighted += latinTokenWeight
		}
	}
	return int(math.Ceil(weighted))
}

// isCJK 判断字符是否属于常见 CJK 表意文字区段（中日韩统一表意文字及扩展、假名、谚文等）。
func isCJK(r rune) bool {
	switch {
	case r >= 0x4E00 && r <= 0x9FFF, // CJK 统一表意文字
		r >= 0x3400 && r <= 0x4DBF,   // CJK 扩展 A
		r >= 0x20000 && r <= 0x2A6DF, // CJK 扩展 B
		r >= 0xF900 && r <= 0xFAFF,   // CJK 兼容表意文字
		r >= 0x3040 && r <= 0x30FF,   // 平假名 + 片假名
		r >= 0xAC00 && r <= 0xD7AF,   // 谚文音节
		r >= 0x3000 && r <= 0x303F:   // CJK 符号和标点
		return true
	}
	return false
}
