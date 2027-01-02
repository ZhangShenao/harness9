import { createElement, type ReactElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { copyMarkdownToClipboard } from "../lib/transcript";
import {
  components,
  copyCode,
  extractCodeText,
  MarkdownText,
} from "./MarkdownText";

vi.mock("../lib/transcript", () => ({
  copyMarkdownToClipboard: vi.fn(async () => true),
}));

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

  it("adds a copy button to fenced code blocks", () => {
    const html = render("```go\nfmt.Println(\"hi\")\n```");
    expect(html).toContain('aria-label="Copy code"');
    expect(html).toContain('class="code-copy-button"');
  });

  it("does not add a copy button to inline code", () => {
    const html = render("use `x` here");
    expect(html).toContain('class="inline-code">x</code>');
    expect(html).not.toContain("code-copy-button");
  });

  it("extracts only the code text, without the language label", () => {
    const code = createElement(
      "code",
      { className: "language-go" },
      'fmt.Println("hi")\n',
    );
    expect(extractCodeText(code)).toBe('fmt.Println("hi")\n');
    expect(extractCodeText(["a", null, 1, false, ["b"]])).toBe("a1b");
  });

  it("passes only the code text from the pre renderer to the clipboard", async () => {
    const code = 'fmt.Println("hi")\n';
    const pre = components.pre as (props: {
      children: ReactNode;
    }) => ReactElement<{ code: string; language?: string }>;
    const block = pre({
      children: createElement("code", { className: "language-go" }, code),
    });
    expect(block.props.language).toBe("go");
    expect(block.props.code).toBe(code);

    await expect(copyCode(block.props.code)).resolves.toBe("copied");
    expect(copyMarkdownToClipboard).toHaveBeenCalledWith(code);
  });

  it("does not render raw HTML", () => {
    const html = render("<script>alert(1)</script>");
    expect(html).not.toContain("<script>");
    expect(html).toContain("&lt;script&gt;");
  });
});
