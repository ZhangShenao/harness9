import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { MarkdownText } from "./MarkdownText";

function render(text: string): string {
  return renderToStaticMarkup(<MarkdownText text={text} />);
}

describe("MarkdownText", () => {
  it("renders headings", () => {
    const html = render("## 二级标题\n\n正文");
    expect(html).toContain("<h2>二级标题</h2>");
    expect(html).toContain("<p>正文</p>");
  });

  it("renders fenced code with a language label", () => {
    const html = render("```go\nfmt.Println(\"hi\")\n```");
    expect(html).toContain('class="code-block"');
    expect(html).toContain('class="code-lang">go</span>');
    expect(html).toContain("fmt.Println");
  });

  it("renders GFM tables and inline code", () => {
    const html = render("| a | b |\n| - | - |\n| `x` | y |");
    expect(html).toContain("<table>");
    expect(html).toContain('class="inline-code">x</code>');
  });

  it("does not render raw HTML", () => {
    const html = render("<script>alert(1)</script>");
    expect(html).not.toContain("<script>");
    expect(html).toContain("&lt;script&gt;");
  });
});
