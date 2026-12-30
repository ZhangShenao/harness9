package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"strings"
)

const apiTokenBytes = 32

// NewAPIToken 生成 URL 安全的随机 API token。
func NewAPIToken() (string, error) {
	buf := make([]byte, apiTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func normalizeHostName(host string) string {
	host = strings.TrimSpace(host)
	host = strings.TrimPrefix(host, "[")
	host = strings.TrimSuffix(host, "]")
	host = strings.TrimSuffix(host, ".")
	return strings.ToLower(host)
}

func splitHostHeader(hostHeader string) string {
	hostHeader = strings.TrimSpace(hostHeader)
	if hostHeader == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(hostHeader); err == nil {
		return normalizeHostName(host)
	}
	return normalizeHostName(hostHeader)
}

func isLoopbackHostName(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) hostAllowed(hostHeader string) bool {
	host := splitHostHeader(hostHeader)
	if host == "" {
		return false
	}
	if isLoopbackHostName(host) {
		return true
	}
	return s.hosts[host]
}

func originMatchesRequestHost(origin, requestHost string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	return strings.EqualFold(parsed.Host, requestHost)
}

func (s *Server) originAllowed(origin, requestHost string) bool {
	if origin == "" {
		return true // 非浏览器客户端（curl 等）通常不带 Origin
	}
	if s.origins["*"] || s.origins[origin] {
		return true
	}
	// 同源浏览器请求会带 Origin。Host 已通过允许列表后，Origin 与当前 Host
	// 一致即可视为本服务自己的页面（含 Vite 把浏览器 Host 原样转发给后端的情况）。
	return originMatchesRequestHost(origin, requestHost) && s.hostAllowed(requestHost)
}

func requestAPIToken(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header != "" {
		scheme, value, ok := strings.Cut(header, " ")
		if ok && strings.EqualFold(scheme, "Bearer") {
			return strings.TrimSpace(value)
		}
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

func tokenEqual(got, want string) bool {
	sumGot := sha256.Sum256([]byte(got))
	sumWant := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(sumGot[:], sumWant[:]) == 1
}

func requiresAPIAuth(path string) bool {
	return strings.HasPrefix(path, "/runs") || strings.HasPrefix(path, "/api/")
}

func (s *Server) authorize(r *http.Request) bool {
	if s.cfg.APIToken == "" {
		return true
	}
	if r.Method == http.MethodOptions || !requiresAPIAuth(r.URL.Path) {
		return true
	}
	return tokenEqual(requestAPIToken(r), s.cfg.APIToken)
}
