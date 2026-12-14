package agentengine

import (
	"encoding/json"
	"strings"
)

// jsonValid 判断字节串是否为合法 JSON。
func jsonValid(raw []byte) bool { return json.Valid(raw) }

// escapeJSONString 转义字符串，使其可安全嵌入 JSON 字符串字面量。
func escapeJSONString(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	// Encode 会添加换行并包裹引号，这里只需要转义后的内容。
	if err := enc.Encode(s); err != nil {
		return strings.ReplaceAll(s, `"`, `\"`)
	}
	out := strings.TrimSuffix(b.String(), "\n")
	if len(out) >= 2 && out[0] == '"' && out[len(out)-1] == '"' {
		return out[1 : len(out)-1]
	}
	return out
}
