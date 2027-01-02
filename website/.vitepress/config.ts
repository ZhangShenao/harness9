import { defineConfig } from 'vitepress'
import { MermaidMarkdown } from 'vitepress-plugin-mermaid'
import { docsSidebarEn, docsSidebarZh } from './sidebar.generated.js'

const siteOrigin = 'https://zhangshenao.github.io'
const siteBase = '/harness9/'
const siteUrl = `${siteOrigin}${siteBase}`
const codeRepository = 'https://github.com/ZhangShenao/harness9'
const softwareVersion = '2.5.0'
const enDescription = 'harness9 is an open-source, local-first Agent Harness written in Go, with a macOS coding-agent workspace, a Go SDK and an HTTP/SSE console. MIT licensed.'
const zhDescription = 'harness9 是用 Go 编写、MIT 许可、本地优先的开源 Agent Harness，提供 macOS 编程 Agent 工作台、Go SDK 和 HTTP/SSE 控制台。'

function pageUrl(relativePath: string): string {
  const path = relativePath.replaceAll('\\', '/')
  if (path === 'index.md') return siteUrl
  if (path === 'zh/index.md') return `${siteUrl}zh/`
  if (path.endsWith('/index.md')) return `${siteUrl}${path.slice(0, -'index.md'.length)}`
  return `${siteUrl}${path.replace(/\.md$/, '.html')}`
}

function counterpartPath(relativePath: string): string {
  return relativePath.startsWith('zh/') ? relativePath.slice(3) : `zh/${relativePath}`
}

function jsonLd(description: string): string {
  return JSON.stringify({
    '@context': 'https://schema.org',
    '@type': 'SoftwareSourceCode',
    name: 'harness9',
    description,
    url: siteUrl,
    codeRepository,
    programmingLanguage: 'Go',
    license: 'https://opensource.org/licenses/MIT',
    softwareVersion,
  })
}

export default defineConfig({
  title: 'harness9',
  description: enDescription,
  base: siteBase,
  appearance: 'dark',
  sitemap: {
    hostname: siteUrl,
  },
  markdown: {
    image: { lazyLoading: true },
    config(md) { MermaidMarkdown(md, {}) },
  },
  transformPageData(page) {
    if (page.frontmatter.summary && !page.frontmatter.description) {
      page.description = page.frontmatter.summary
    }
  },
  transformHead({ page, title, description }) {
    if (page === '404.md' || page.endsWith('/404.md')) return []
    const canonical = pageUrl(page)
    const englishPath = page.startsWith('zh/') ? counterpartPath(page) : page
    const chinesePath = page.startsWith('zh/') ? page : counterpartPath(page)
    const englishUrl = pageUrl(englishPath)
    const chineseUrl = pageUrl(chinesePath)
    const locale = page.startsWith('zh/') ? 'zh_CN' : 'en_US'
    const alternateLocale = page.startsWith('zh/') ? 'en_US' : 'zh_CN'
    const pageDescription = description || enDescription
    return [
      ['link', { rel: 'canonical', href: canonical }],
      ['link', { rel: 'alternate', hreflang: 'en', href: englishUrl }],
      ['link', { rel: 'alternate', hreflang: 'zh-CN', href: chineseUrl }],
      ['link', { rel: 'alternate', hreflang: 'x-default', href: englishUrl }],
      ['meta', { property: 'og:type', content: 'website' }],
      ['meta', { property: 'og:site_name', content: 'harness9' }],
      ['meta', { property: 'og:title', content: title }],
      ['meta', { property: 'og:description', content: pageDescription }],
      ['meta', { property: 'og:url', content: canonical }],
      ['meta', { property: 'og:locale', content: locale }],
      ['meta', { property: 'og:locale:alternate', content: alternateLocale }],
      ['meta', { name: 'twitter:card', content: 'summary' }],
      ['meta', { name: 'twitter:title', content: title }],
      ['meta', { name: 'twitter:description', content: pageDescription }],
      ['script', { type: 'application/ld+json' }, jsonLd(pageDescription)],
    ]
  },
  themeConfig: {
    socialLinks: [
      { icon: 'github', link: 'https://github.com/ZhangShenao/harness9' },
    ],
    search: {
      provider: 'local',
      options: {
        locales: {
          zh: {
            translations: {
              button: {
                buttonText: '搜索',
                buttonAriaLabel: '搜索',
              },
              modal: {
                displayDetails: '显示详细列表',
                resetButtonTitle: '重置搜索',
                backButtonTitle: '关闭搜索',
                noResultsText: '没有结果',
                footer: {
                  selectText: '选择',
                  selectKeyAriaLabel: '输入',
                  navigateText: '导航',
                  navigateUpKeyAriaLabel: '上箭头',
                  navigateDownKeyAriaLabel: '下箭头',
                  closeText: '关闭',
                },
              },
            },
          },
        },
      },
    },
  },
  locales: {
    root: {
      label: 'English',
      lang: 'en',
      themeConfig: {
        nav: [
          { text: 'Mac', link: '/docs/desktop-app' },
          { text: 'Docs', link: '/docs/quick-start' },
          { text: 'Blog', link: '/blog/' },
          {
            text: 'Releases',
            link: 'https://github.com/ZhangShenao/harness9/releases',
            target: '_blank',
          },
        ],
        sidebar: {
          '/docs/': docsSidebarEn,
          '/blog/': [
            {
              text: 'Technical Blog',
              items: [
                { text: 'All Posts', link: '/blog/' },
                { text: '88.7% on the Full SWE-bench Lite 300: A harness9 Technical Report', link: '/blog/swebench-lite-887/' },
                { text: 'When should an agent stop retrying?', link: '/blog/agent-loop-guardrails/' },
                { text: 'Agent Loop: A Production-Grade ReAct Loop in 500 Lines of Go', link: '/blog/agent-loop/' },
                { text: "harness9's Tool Calling System: From Interface Contracts to Concurrent Sandboxing", link: '/blog/tool-calling/' },
                { text: 'The Planning Module: Plan Mode, TodoStore, and Execution Automation', link: '/blog/planning-module/' },
                { text: 'The Agent Skills System: Extending LLM Capabilities via Progressive Disclosure', link: '/blog/agent-skills/' },
                { text: 'Context Engineering: How an Agent Stays Sane Within a Limited Token Window', link: '/blog/context-engineering/' },
                { text: 'Context Compaction Is Not Deleting History: How harness9 Keeps an Agent on Track', link: '/blog/progressive-context-compaction/' },
                { text: 'From individual runs to coordinated local work', link: '/blog/m1-to-local-agent-os/' },
                { text: "Hooks and Human-in-the-Loop: harness9's Tool Permission Interception System", link: '/blog/hooks-human-in-the-loop/' },
                { text: 'Sub-Agent: How harness9 Lets the Main Agent Delegate Work', link: '/blog/sub-agent/' },
                { text: "Sandbox: Locking the Agent's Hands and Feet on a Floating Island", link: '/blog/sandbox/' },
                { text: 'Observability: Giving the Agent a Telescope Into Its Own Machinery', link: '/blog/observability/' },
                { text: 'Benchmarking Beyond Scores: How harness9 Iterates from Execution Traces', link: '/blog/benchmark-driven-iteration/' },
              ],
            },
          ],
        },
        footer: {
          message: 'Released under the MIT License.',
          copyright: 'Copyright © 2025-present ZhangShenao',
        },
      },
    },
    zh: {
      label: '简体中文',
      lang: 'zh-CN',
      link: '/zh/',
      title: 'harness9',
      description: zhDescription,
      themeConfig: {
        nav: [
          { text: 'Mac 客户端', link: '/zh/docs/desktop-app' },
          { text: '文档', link: '/zh/docs/quick-start' },
          { text: '博客', link: '/zh/blog/' },
          {
            text: '下载',
            link: 'https://github.com/ZhangShenao/harness9/releases',
            target: '_blank',
          },
        ],
        sidebar: {
          '/zh/docs/': docsSidebarZh,
          '/zh/blog/': [
            {
              text: '技术博客',
              items: [
                { text: '所有文章', link: '/zh/blog/' },
                { text: '全量 300 例 88.7%：harness9 打榜 SWE-bench Lite 技术报告', link: '/zh/blog/swebench-lite-887/' },
                { text: 'Agent Loop — 500 行 Go 代码驱动的生产级 ReAct 主循环', link: '/zh/blog/agent-loop/' },
                { text: '工具调用系统 — 从接口契约到并发沙箱的工程实践', link: '/zh/blog/tool-calling/' },
                { text: 'Planning 模块：Plan Mode、TodoStore 与执行自动化', link: '/zh/blog/planning-module/' },
                { text: 'Agent Skill 系统 — Progressive Disclosure 思想下的 LLM 能力扩展协议', link: '/zh/blog/agent-skills/' },
                { text: 'Context Engineering — 一个 Agent 如何在有限的 Token 窗口里保持清醒', link: '/zh/blog/context-engineering/' },
                { text: '上下文压缩不是删历史 — harness9 怎样让 Agent 一直记得要做什么', link: '/zh/blog/progressive-context-compaction/' },
                { text: 'Hooks 与 Human-in-the-Loop：harness9 的工具权限拦截体系', link: '/zh/blog/hooks-human-in-the-loop/' },
                { text: 'Sub-Agent：harness9 如何让主代理把任务外包出去', link: '/zh/blog/sub-agent/' },
                { text: 'Sandbox：把 Agent 的手脚关进一座悬浮孤岛', link: '/zh/blog/sandbox/' },
                { text: 'Observability：给 Agent 装一台看清内部运转的望远镜', link: '/zh/blog/observability/' },
                { text: 'Benchmark 不只测分数 — harness9 如何用轨迹驱动迭代', link: '/zh/blog/benchmark-driven-iteration/' },
                { text: 'M1 完成之后：harness9 为什么要走向本地 Agent OS', link: '/zh/blog/m1-to-local-agent-os/' },
                { text: 'Agent 失控时，谁来踩刹车？', link: '/zh/blog/agent-loop-guardrails/' },
              ],
            },
          ],
        },
        footer: {
          message: '基于 MIT 协议发布。',
          copyright: 'Copyright © 2025-present ZhangShenao',
        },
      },
    },
  },
})
