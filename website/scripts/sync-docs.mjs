// 此脚本把根 docs/ 的中英文 markdown 转换为 VitePress 页面与侧边栏（双 locale）。
// 根 docs/核心功能/（中文）与 docs/core-features-en/（英文）均为唯一信息源；
// website/docs/、website/zh/docs/ 与 sidebar.generated.js 均为生成产物（已 gitignore）。
//
// 转换规则（两个 locale 共用）：
//   - slug：文件名 _ -> -，去 .md（quick_start -> quick-start）
//   - title：正文首个 # 一级标题
//   - description：首个非空正文段落，剥离常见 markdown 标记，截断到 ~120 字
//   - 正文中 .md 链接目标统一 _ -> -
//   - sidebar groups follow the reading order below. New pages stay discoverable.
import { toSlug, extractMeta, rewriteLinks, yamlQuote } from './docs-utils.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(__dirname, '../..') // website/scripts -> website -> repo 根

const groups = [
  { en: 'Get started', zh: '开始使用', pages: ['quick-start', 'desktop-app', 'sse-protocol'] },
  { en: 'Run an agent', zh: '运行机制', pages: ['agent-loop', 'tool-calling', 'planning', 'sub-agent'] },
  { en: 'Context and memory', zh: '上下文与记忆', pages: ['context-engineering', 'progressive-compactor', 'long-term-memory'] },
  { en: 'Tools and permissions', zh: '工具与权限', pages: ['file-system', 'web-search', 'human-in-the-loop', 'sandbox', 'mcp', 'agent-skills'] },
  { en: 'Evaluate and contribute', zh: '评测与贡献', pages: ['eval', 'benchmark', 'autodev', 'code-governance'] },
]

const LOCALES = [
  {
    id: 'en',
    sourceDir: path.join(repoRoot, 'docs/core-features-en'),
    outDir: path.resolve(__dirname, '../docs'),
    docsPrefix: '/docs/',
    sidebarExport: 'docsSidebarEn',
    coreGroup: 'Core Features',
  },
  {
    id: 'zh',
    sourceDir: path.join(repoRoot, 'docs/核心功能'),
    outDir: path.resolve(__dirname, '../zh/docs'),
    docsPrefix: '/zh/docs/',
    sidebarExport: 'docsSidebarZh',
    coreGroup: '核心功能',
  },
]

function buildLocale(locale) {
  if (!fs.existsSync(locale.sourceDir)) {
    console.error(`[sync-docs] 源目录不存在: ${locale.sourceDir}`)
    process.exit(1)
  }
  // 生成前清空旧的生成页，避免源文档重命名/删除后本地残留孤儿页面
  fs.rmSync(locale.outDir, { recursive: true, force: true })
  fs.mkdirSync(locale.outDir, { recursive: true })

  const files = fs.readdirSync(locale.sourceDir).filter(f => f.endsWith('.md')).sort()
  const generated = new Map()
  for (const file of files) {
    const raw = fs.readFileSync(path.join(locale.sourceDir, file), 'utf8')
    const { title, description } = extractMeta(raw)
    const slug = toSlug(file)
    if (!title || !description) throw new Error(`Missing page metadata in ${file}`)
    if (generated.has(slug)) throw new Error(`Duplicate page slug: ${slug}`)
    const fm = `---\ntitle: ${yamlQuote(title)}\ndescription: ${yamlQuote(description)}\n---\n\n`
    fs.writeFileSync(path.join(locale.outDir, `${slug}.md`), fm + rewriteLinks(raw))
    generated.set(slug, { text: title, link: locale.docsPrefix + slug })
  }

  const sidebar = groups.map(group => ({
    text: group[locale.id],
    items: group.pages.map(slug => {
      const item = generated.get(slug)
      if (!item) throw new Error(`Missing or repeated page: ${slug}`)
      generated.delete(slug)
      return item
    }),
  }))
  if (generated.size) sidebar.push({ text: locale.coreGroup, items: [...generated.values()] })

  console.log(`[sync-docs:${locale.id}] 已生成 ${files.length} 个页面 (${locale.outDir})`)
  return sidebar
}

function main() {
  // Keep a single versioned copy of shared artwork in docs/assets.
  const assets = path.resolve(__dirname, '../public/assets')
  fs.cpSync(path.join(repoRoot, 'docs/assets'), assets, { recursive: true })
  const sidebarOut = path.resolve(__dirname, '../.vitepress/sidebar.generated.js')
  const exportBlocks = []
  for (const locale of LOCALES) {
    const sidebar = buildLocale(locale)
    exportBlocks.push(`export const ${locale.sidebarExport} = ${JSON.stringify(sidebar, null, 2)}`)
  }
  const out =
    '// 此文件由 website/scripts/sync-docs.mjs 自动生成，请勿手工编辑。\n' +
    exportBlocks.join('\n\n') +
    '\n'
  fs.writeFileSync(sidebarOut, out)
  console.log(`[sync-docs] 侧边栏已写入 ${sidebarOut}`)
}

main()
