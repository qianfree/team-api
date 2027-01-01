package i18n

import (
	_ "embed"
	"encoding/json"
)

// 英文词典经 go:embed 打进二进制；没有 zh-CN.json——中文就是 key 本身。
// 文件内容为 {"中文原文或模板": "English"} 的扁平映射。
//
//go:embed locales/en-US.json
var enUSJSON []byte

// enUS 解析后的词典。JSON 解析失败在包初始化时直接 panic：
// 词典损坏属于构建产物问题，静默忽略会让英文环境整体回落中文且难以察觉。
var enUS = func() map[string]string {
	m := make(map[string]string)
	if len(enUSJSON) == 0 {
		return m
	}
	if err := json.Unmarshal(enUSJSON, &m); err != nil {
		panic("i18n: embedded locales/en-US.json is invalid: " + err.Error())
	}
	return m
}()

// lookupEnUS 精确匹配。命中且译文非空才视为有效（空译文视为未翻译）。
func lookupEnUS(zh string) (string, bool) {
	en, ok := enUS[zh]
	if !ok || en == "" {
		return "", false
	}
	return en, true
}

// DictionarySize 返回当前英文词条数（诊断/测试用）。
func DictionarySize() int { return len(enUS) }
