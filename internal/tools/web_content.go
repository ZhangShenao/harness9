package tools

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"strings"

	md "github.com/JohannesKaufmann/html-to-markdown"
	"github.com/go-shiori/go-readability"
	"golang.org/x/net/html"
)

const (
	defaultMaxChars = 8_000
	hardMaxChars    = 32_000
	maxHTMLBodySize = 1 << 20 // 1MB
)

// extractContent extracts the primary content from an HTML stream using
// go-readability, converts it to Markdown (falling back to plain text), and
// truncates the result to maxChars.
func extractContent(body io.Reader, rawURL string, maxChars int) (string, error) {
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}
	if maxChars > hardMaxChars {
		maxChars = hardMaxChars
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(body, int64(maxHTMLBodySize)+1))
	if err != nil {
		return "", fmt.Errorf("read body failed: %w", err)
	}
	if len(bodyBytes) > maxHTMLBodySize {
		return "", fmt.Errorf("page exceeds 1MB size limit")
	}

	parsedURL, parseErr := url.Parse(rawURL)
	if parseErr != nil || parsedURL == nil {
		parsedURL = &url.URL{}
	}

	var title, content string
	article, readErr := readability.FromReader(bytes.NewReader(bodyBytes), parsedURL)
	if readErr == nil && article.Content != "" {
		title = article.Title
		converter := md.NewConverter("", true, nil)
		if mdContent, convErr := converter.ConvertString(article.Content); convErr == nil {
			content = mdContent
		} else {
			content = article.TextContent
		}
	} else {
		content = extractPlainText(bytes.NewReader(bodyBytes))
	}

	return assemblePage(rawURL, title, content, maxChars), nil
}

// assemblePage formats the extracted title, source URL, and body, truncating
// on a newline and UTF-8 rune boundary when the result exceeds maxChars.
func assemblePage(rawURL, title, content string, maxChars int) string {
	var sb strings.Builder
	if title != "" {
		sb.WriteString("# ")
		sb.WriteString(title)
		sb.WriteString("\n\n")
	}
	sb.WriteString("> 来源：")
	sb.WriteString(rawURL)
	sb.WriteString("\n\n")
	sb.WriteString(content)

	result := sb.String()
	if len(result) <= maxChars {
		return result
	}

	// Prefer truncating at the last newline in the second half to keep paragraphs intact.
	cut := maxChars
	if idx := strings.LastIndex(result[:maxChars], "\n"); idx > maxChars/2 {
		cut = idx
	}
	// Back up to a valid UTF-8 rune boundary before slicing.
	for cut > 0 && result[cut]&0xC0 == 0x80 {
		cut--
	}
	return result[:cut] + fmt.Sprintf("\n\n[内容已截断，已显示前 %d 字符]", maxChars)
}

// extractPlainText is the fallback used when go-readability fails; it skips
// script and style tags and extracts visible text tokens.
func extractPlainText(r io.Reader) string {
	tokenizer := html.NewTokenizer(r)
	var sb strings.Builder
	skipDepth := 0

	for {
		tt := tokenizer.Next()
		switch tt {
		case html.ErrorToken:
			return strings.TrimSpace(sb.String())
		case html.StartTagToken:
			tag, _ := tokenizer.TagName()
			if string(tag) == "script" || string(tag) == "style" {
				skipDepth++
			}
		case html.EndTagToken:
			tag, _ := tokenizer.TagName()
			if string(tag) == "script" || string(tag) == "style" {
				if skipDepth > 0 {
					skipDepth--
				}
			}
		case html.TextToken:
			if skipDepth == 0 {
				text := strings.TrimSpace(string(tokenizer.Text()))
				if text != "" {
					sb.WriteString(text)
					sb.WriteByte('\n')
				}
			}
		}
	}
}
