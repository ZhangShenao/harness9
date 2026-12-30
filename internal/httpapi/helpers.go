package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// newTicker 是对 time.NewTicker 的薄封装，便于统一默认心跳间隔。
func newTicker(interval time.Duration) *time.Ticker {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	return time.NewTicker(interval)
}

// writeJSON 输出 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// writeError 输出统一错误结构：{"error":{"code":"...","message":"..."}}。
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}

// decodeJSON 限制请求体大小并解析 JSON。
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("请求体不是合法 JSON 或超过 %d 字节：%w", maxRequestBody, err)
	}
	return nil
}

// requireJSON 强制写接口使用 application/json。
//
// 目的：跨站表单 POST 只能发送 text/plain / form-urlencoded 等“简单请求”，
// 不会触发 CORS 预检；强制 JSON Content-Type 会让浏览器先发预检，
// 从而被 CORS 白名单拦截。curl 等非浏览器客户端仍可正常使用。
// 该检查不能单独作为本地服务的安全边界，Host / Origin / token 校验见 security.go。
func requireJSON(w http.ResponseWriter, r *http.Request) bool {
	if contentType := r.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "invalid_content_type", "接口要求 Content-Type: application/json")
		return false
	}
	return true
}

// firstNonEmpty 返回第一个非空字符串。
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
