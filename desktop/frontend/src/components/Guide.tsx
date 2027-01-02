import { useEffect, useRef, useState } from "react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { reportError } from "../store";

const files = import.meta.glob<string>(["../../../../docs/核心功能/*.md", "../../../../docs/core-features-en/*.md"], { query: "?raw", import: "default" });

export function Guide({ close }: { close: () => void }) {
  const [en, setEn] = useState(false);
  const [name, setName] = useState("desktop-app.md");
  const [filter, setFilter] = useState("");
  const [articles, setArticles] = useState<Record<string, string>>({});
  const body = useRef<HTMLElement>(null);
  const paths = Object.keys(files).filter((path) => path.includes(en ? "core-features-en" : "核心功能"));
  const path = paths.find((item) => item.endsWith("/" + name));

  useEffect(() => {
    let current = true;
    Promise.all(Object.entries(files).map(async ([key, load]) => [key, await load()]))
      .then((entries) => { if (current) setArticles(Object.fromEntries(entries)); })
      .catch(reportError);
    return () => { current = false; };
  }, []);

  useEffect(() => { body.current?.scrollTo(0, 0); }, [path]);

  return <section className="surface">
    <header className="surface-head">
      <button className="btn" onClick={close}>← 返回</button>
      <strong>{en ? "Offline guides" : "离线指南"}</strong>
      <button className="btn" onClick={() => setEn(!en)}>{en ? "中文" : "English"}</button>
      <div className="spacer" />
      <input className="input" type="search" placeholder={en ? "Find a guide" : "搜索标题或文件名"} value={filter} onChange={(e) => setFilter(e.target.value)} />
    </header>
    <div className="guide-grid">
      <nav>{paths.map((p) => {
        const file = p.split("/").pop()!;
        const label = articles[p]?.match(/^# (.+)$/m)?.[1] ?? file;
        if (!`${label} ${file}`.toLowerCase().includes(filter.trim().toLowerCase())) return null;
        return <button className="btn btn-block" aria-current={name === file} key={p} onClick={() => setName(file)}>{label}</button>;
      })}</nav>
      <article ref={body} className="msg assistant">
        <Markdown remarkPlugins={[remarkGfm]} components={{
          img: ({alt}) => <em>{alt}</em>,
          a: ({href, children}) => {
            const target = href?.split("#")[0].split("/").pop();
            if (target && paths.some((p) => p.endsWith("/" + target))) {
              return <button className="inline-link" onClick={() => setName(target)}>{children}</button>;
            }
            return <span title={href}>{children}</span>;
          },
        }}>{path ? articles[path] : "暂无对应翻译"}</Markdown>
      </article>
    </div>
  </section>;
}
