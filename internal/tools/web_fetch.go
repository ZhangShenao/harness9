package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

const (
	fetchTimeout      = 15 * time.Second
	fetchMaxRedirects = 5
	webUserAgent      = "harness9/1.0"
)

// WebFetchTool implements BaseTool to fetch a web page, extract its primary
// content, and return it as Markdown after SSRF validation.
type WebFetchTool struct {
	// safetyCheck defaults to isSafeURL and can be replaced in tests for httptest servers.
	safetyCheck func(string) error
	client      *http.Client
}

// NewWebFetchTool creates a WebFetchTool with SSRF protection enabled.
func NewWebFetchTool() *WebFetchTool {
	t := &WebFetchTool{safetyCheck: isSafeURL}
	t.client = &http.Client{
		Timeout: fetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= fetchMaxRedirects {
				return fmt.Errorf("exceeded max redirects (%d)", fetchMaxRedirects)
			}
			if err := t.safetyCheck(req.URL.String()); err != nil {
				return fmt.Errorf("redirect target unsafe: %w", err)
			}
			return nil
		},
	}
	return t
}

// Name returns the tool identifier "web_fetch".
func (t *WebFetchTool) Name() string { return "web_fetch" }

// Definition returns the tool metadata and JSON Schema parameters for web_fetch.
func (t *WebFetchTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name: t.Name(),
		Description: "抓取指定 URL 的网页内容，返回 Markdown 格式的主要内容。" +
			"适合读取文档、博客、新闻等页面。" +
			"若需先搜索再抓取，请先使用 web_search 获取 URL。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"url": map[string]interface{}{
					"type":        "string",
					"description": "要抓取的完整 URL，必须以 http:// 或 https:// 开头",
				},
				"max_chars": map[string]interface{}{
					"type": "integer",
					"description": fmt.Sprintf(
						"返回内容的最大字符数（默认 %d，最大 %d）",
						defaultMaxChars, hardMaxChars,
					),
				},
			},
			"required": []string{"url"},
		},
	}
}

type webFetchArgs struct {
	URL      string `json:"url"`
	MaxChars int    `json:"max_chars,omitempty"`
}

// Execute validates the URL against SSRF rules, fetches the page, and returns
// its extracted Markdown or plain-text content truncated to max_chars.
func (t *WebFetchTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input webFetchArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("parse args failed: %w", err)
	}
	if input.URL == "" {
		return "Error: url parameter is required", nil
	}

	if err := t.safetyCheck(input.URL); err != nil {
		return fmt.Sprintf("Error: URL safety check failed — %v", err), nil
	}

	maxChars := input.MaxChars
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}
	if maxChars > hardMaxChars {
		maxChars = hardMaxChars
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, input.URL, nil)
	if err != nil {
		return fmt.Sprintf("Error: create request failed — %v", err), nil
	}
	req.Header.Set("User-Agent", webUserAgent)
	req.Header.Set("Accept", "text/html,text/plain,*/*")

	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Sprintf("Error: request failed — %v", err), nil
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Sprintf("Error: HTTP %d %s", resp.StatusCode, resp.Status), nil
	}

	contentType := resp.Header.Get("Content-Type")
	switch {
	case strings.Contains(contentType, "text/html"):
		return extractContent(resp.Body, input.URL, maxChars)
	case strings.HasPrefix(contentType, "text/"):
		data, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxChars)+1))
		if err != nil {
			return fmt.Sprintf("Error: read body failed — %v", err), nil
		}
		text := string(data)
		if len(text) > maxChars {
			// Back up to a valid UTF-8 rune boundary before slicing.
			cut := maxChars
			for cut > 0 && text[cut]&0xC0 == 0x80 {
				cut--
			}
			return text[:cut] + fmt.Sprintf("\n\n[内容已截断，已显示前 %d 字符]", maxChars), nil
		}
		return text, nil
	default:
		return fmt.Sprintf("不支持的内容类型：%s", contentType), nil
	}
}
