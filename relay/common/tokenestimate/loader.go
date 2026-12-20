package tokenestimate

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/base64"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	tiktoken "github.com/pkoukk/tiktoken-go"
)

//go:embed vocab/*.tiktoken.gz
var vocabFS embed.FS

// embeddedLoader 将 tiktoken-go 的词表加载重定向到编译期内嵌的 gzip 词表。
// 默认 loader 首次使用时从 openaipublic.blob.core.windows.net 下载 BPE 词表，
// 该域名在多数部署环境不可达，且 http.Get 无超时可能挂起请求——这里保证计数
// 全程离线、无网络副作用。未嵌入的编码（p50k 等古董编码）直接报错，由上层
// 回退启发式，绝不发起下载。
type embeddedLoader struct{}

var _ tiktoken.BpeLoader = embeddedLoader{}

// LoadTiktokenBpe 实现 tiktoken.BpeLoader：blobpath 形如
// https://openaipublic.blob.core.windows.net/encodings/cl100k_base.tiktoken，
// 按文件名映射到 vocab/<name>.gz。行格式与官方词表一致：`<base64 token> <rank>`。
// 词表目录命名为 vocab 而非 data：.gitignore 的全局 data/ 规则会忽略后者。
func (embeddedLoader) LoadTiktokenBpe(blobpath string) (map[string]int, error) {
	name := path.Base(blobpath)
	raw, err := vocabFS.ReadFile("vocab/" + name + ".gz")
	if err != nil {
		return nil, fmt.Errorf("tokenestimate: embedded vocab %s not available: %w", name, err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("tokenestimate: open embedded vocab %s: %w", name, err)
	}
	contents, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("tokenestimate: read embedded vocab %s: %w", name, err)
	}

	bpeRanks := make(map[string]int)
	for _, line := range strings.Split(string(contents), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, " ")
		if len(parts) != 2 {
			return nil, fmt.Errorf("tokenestimate: malformed vocab line in %s", name)
		}
		token, err := base64.StdEncoding.DecodeString(parts[0])
		if err != nil {
			return nil, fmt.Errorf("tokenestimate: decode vocab token in %s: %w", name, err)
		}
		rank, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil, fmt.Errorf("tokenestimate: parse vocab rank in %s: %w", name, err)
		}
		bpeRanks[string(token)] = rank
	}
	return bpeRanks, nil
}
