package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

const (
	searchTimeout     = 20 * time.Second
	searchDialTimeout = 10 * time.Second
	ddgSearchURL      = "https://html.duckduckgo.com/html/"
)

// searchClient is the HTTP client used by web_search, configured with a dial
// timeout to avoid stalling during TCP handshakes.
var searchClient = &http.Client{
	Transport: &http.Transport{
		DialContext: (&net.Dialer{
			Timeout: searchDialTimeout,
		}).DialContext,
	},
}

// WebSearchTool implements BaseTool to search the web via DuckDuckGo's HTML
// endpoint without requiring an API key.
type WebSearchTool struct {
	// backendURL defaults to ddgSearchURL and may be overridden in tests.
	backendURL string
}

// NewWebSearchTool creates a WebSearchTool backed by DuckDuckGo.
func NewWebSearchTool() *WebSearchTool {
	return &WebSearchTool{backendURL: ddgSearchURL}
}

// Name returns the tool identifier "web_search".
func (t *WebSearchTool) Name() string { return "web_search" }

// Definition returns the tool metadata and JSON Schema parameters for web_search.
func (t *WebSearchTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name: t.Name(),
		Description: "在互联网上搜索信息，返回标题、URL 和摘要列表。" +
			"使用 DuckDuckGo，无需 API Key。" +
			"搜索后可使用 web_fetch 抓取具体页面内容。",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"query": map[string]interface{}{
					"type":        "string",
					"description": "搜索词，建议使用英文以获得更好效果",
				},
				"max_results": map[string]interface{}{
					"type":        "integer",
					"description": "返回结果数量（默认 5，最大 10）",
				},
			},
			"required": []string{"query"},
		},
	}
}

type webSearchArgs struct {
	Query      string `json:"query"`
	MaxResults int    `json:"max_results,omitempty"`
}

type searchResult struct {
	Title   string
	URL     string
	Snippet string
}

// Execute parses the search query, queries DuckDuckGo, and formats the results.
func (t *WebSearchTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input webSearchArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("parse args failed: %w", err)
	}
	if input.Query == "" {
		return "Error: query parameter is required", nil
	}

	maxResults := input.MaxResults
	if maxResults <= 0 {
		maxResults = 5
	}
	if maxResults > 10 {
		maxResults = 10
	}

	results, err := t.duckDuckGoSearch(ctx, input.Query, maxResults)
	if err != nil {
		return fmt.Sprintf("Error: search failed — %v", err), nil
	}
	if len(results) == 0 {
		return "未找到相关结果。", nil
	}

	var sb strings.Builder
	for i, r := range results {
		sb.WriteString(fmt.Sprintf("[%d] %s\n", i+1, r.Title))
		sb.WriteString(fmt.Sprintf("URL: %s\n", r.URL))
		if r.Snippet != "" {
			sb.WriteString(fmt.Sprintf("摘要: %s\n", r.Snippet))
		}
		if i < len(results)-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String(), nil
}

// duckDuckGoSearch posts the query to the DuckDuckGo HTML endpoint and parses
// up to maxResults results.
func (t *WebSearchTool) duckDuckGoSearch(ctx context.Context, query string, maxResults int) ([]searchResult, error) {
	formData := url.Values{"q": {query}}

	reqCtx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, t.backendURL,
		strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create request failed: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", webUserAgent)

	resp, err := searchClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d from search backend", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	return parseDDGResults(string(body), maxResults), nil
}

// parseDDGResults parses DuckDuckGo's HTML response into searchResult entries.
func parseDDGResults(htmlBody string, maxResults int) []searchResult {
	doc, err := html.Parse(strings.NewReader(htmlBody))
	if err != nil {
		return nil
	}

	var results []searchResult
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if len(results) >= maxResults {
			return
		}
		if n.Type == html.ElementNode && n.Data == "div" &&
			hasHTMLClass(n, "result") && !hasHTMLClass(n, "result--more") {
			r := extractDDGResult(n)
			if r.Title != "" && r.URL != "" {
				results = append(results, r)
				return
			}
		}
		for c := n.FirstChild; c != nil && len(results) < maxResults; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return results
}

// extractDDGResult extracts the title, URL, and snippet from a result div node.
func extractDDGResult(resultNode *html.Node) searchResult {
	var r searchResult
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "a" && hasHTMLClass(n, "result__a") {
				r.Title = strings.TrimSpace(textContent(n))
				for _, a := range n.Attr {
					if a.Key == "href" {
						r.URL = decodeUDDG(a.Val)
					}
				}
			}
			if n.Data == "a" && hasHTMLClass(n, "result__snippet") {
				r.Snippet = strings.TrimSpace(textContent(n))
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(resultNode)
	return r
}

// decodeUDDG extracts the target URL from a DuckDuckGo redirect href
// (format: /l/?uddg=ENCODED_URL&rut=...).
func decodeUDDG(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return href
	}
	if uddg := u.Query().Get("uddg"); uddg != "" {
		decoded, err := url.QueryUnescape(uddg)
		if err == nil {
			return decoded
		}
	}
	return href
}

// hasHTMLClass reports whether n has the given CSS class.
func hasHTMLClass(n *html.Node, class string) bool {
	for _, a := range n.Attr {
		if a.Key == "class" {
			for _, c := range strings.Fields(a.Val) {
				if c == class {
					return true
				}
			}
		}
	}
	return false
}

// textContent recursively concatenates all text nodes under n.
func textContent(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			sb.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.TrimSpace(sb.String())
}
