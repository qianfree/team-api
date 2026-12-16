package tokenestimate

import (
	"strings"
	"testing"
)

func TestEmbeddedLoaderParsesVocabs(t *testing.T) {
	vocabs := map[string]int{
		"https://openaipublic.blob.core.windows.net/encodings/cl100k_base.tiktoken": 90000,
		"https://openaipublic.blob.core.windows.net/encodings/o200k_base.tiktoken":  190000,
	}
	for name, minRank := range vocabs {
		ranks, err := embeddedLoader{}.LoadTiktokenBpe(name)
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		if len(ranks) < minRank {
			t.Fatalf("load %s: got %d ranks, want >= %d", name, len(ranks), minRank)
		}
	}
}

func TestEmbeddedLoaderRejectsUnknownVocab(t *testing.T) {
	loader := embeddedLoader{}
	if _, err := loader.LoadTiktokenBpe("https://openaipublic.blob.core.windows.net/encodings/p50k_base.tiktoken"); err == nil {
		t.Fatal("expected error for vocab not embedded, got nil (must never fall back to network download)")
	}
}

func TestCountTextKnownValues(t *testing.T) {
	cases := []struct {
		text string
		want int
	}{
		{"", 0},
		{"hello world", 2}, // "hello" + " world"，cl100k/o200k 一致
		{"你", 1},           // 常用汉字在 cl100k 中为单 token
	}
	for _, c := range cases {
		if got := CountText(c.text); got != c.want {
			t.Errorf("CountText(%q) = %d, want %d", c.text, got, c.want)
		}
	}
}

func TestCountTextForModelMapping(t *testing.T) {
	ensureLoaded()
	if broken {
		t.Fatal("encoding init failed, embedded vocabs unusable")
	}
	if got := encodingForModel("gpt-4o"); got != o200k {
		t.Error("gpt-4o should map to o200k_base")
	}
	if got := encodingForModel("GPT-4O-MINI-2024-07-18"); got != o200k {
		t.Error("model prefix match should be case-insensitive")
	}
	for _, m := range []string{"gpt-4-turbo", "gpt-3.5-turbo", "claude-3-5-sonnet-20241022", "gemini-2.0-flash", "glm-4-plus", "", "o1k-something-weird"} {
		if got := encodingForModel(m); got != cl100k {
			t.Errorf("model %q should fall back to cl100k_base", m)
		}
	}
	// "gpt-4" 不能被 "gpt-4o"/"gpt-4.1" 前缀误伤；同理 o1/o3/o4 要求前缀后紧跟 "-"
	for _, m := range []string{"o1penai", "o3mega", "gpt-4osaurus"} {
		if got := encodingForModel(m); got != cl100k {
			t.Errorf("model %q should not match o200k prefixes", m)
		}
	}
}

func TestCountTextCJKVsHeuristic(t *testing.T) {
	// 中文长文本：BPE 计数应显著高于旧「字节/4」口径（UTF-8 中文 3 字节 → /4
	// 每字 0.75 token，实际约 1 token/字），且与启发式回退处于同一量级
	text := strings.Repeat("大模型网关按官方分词器口径计费更精确", 50)
	bpe := CountText(text)
	if bpe < len([]rune(text))*8/10 {
		t.Errorf("CJK bpe count %d too low for %d runes (expect ~1 token/rune)", bpe, len([]rune(text)))
	}
}

func TestFallbackEstimate(t *testing.T) {
	if got := fallbackEstimate(""); got != 0 {
		t.Errorf("fallbackEstimate(\"\") = %d, want 0", got)
	}
	if got := fallbackEstimate("abcd"); got != 1 { // 4 * 0.25
		t.Errorf("fallbackEstimate(latin) = %d, want 1", got)
	}
	if got := fallbackEstimate("中"); got != 1 { // ceil(0.6)
		t.Errorf("fallbackEstimate(cjk) = %d, want 1", got)
	}
}
