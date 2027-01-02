// VitePress checks Markdown links. Also verify generated navigation, locale
// switches, images and bundles at the deployment base without network access.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const dist = fileURLToPath(new URL('../.vitepress/dist/', import.meta.url))
const base = '/harness9/'
const files = new Set(fs.readdirSync(dist, { recursive: true })
  .map(file => file.split(path.sep).join('/')))
const pages = [...files].filter(file => file.endsWith('.html') && file !== '404.html')
if (!pages.includes('index.html') || !pages.includes('zh/index.html')) {
  throw new Error('Missing English or Chinese homepage')
}

let count = 0
for (const page of pages) {
  const counterpart = page.startsWith('zh/') ? page.slice(3) : 'zh/' + page
  if (!files.has(counterpart)) throw new Error(`Missing translated page for ${page}`)
  const html = fs.readFileSync(path.join(dist, page), 'utf8')
  if (!/<h1[ >]/.test(html)) throw new Error(`Missing heading on ${page}`)
  if (page === 'index.html' || page === 'zh/index.html') {
    for (const demo of ['mac-workspace', 'mac-review']) {
      for (const extension of ['png', 'gif']) {
        if (!html.includes(`${base}assets/${demo}.${extension}`)) {
          throw new Error(`Missing ${demo}.${extension} on ${page}`)
        }
      }
    }
  }
  // Include single-source picture alternatives such as the animated hero.
  for (const [, attr, href] of html.matchAll(/\b(href|src|srcset)="([^"]+)"/g)) {
    if (attr === 'srcset' && /[\s,]/.test(href)) continue
    if (/^(?:#|\/\/|[a-z]+:)/i.test(href)) continue
    const url = new URL(href, 'https://local.invalid' + base + page)
    const target = decodeURIComponent(url.pathname)
    const file = target.slice(base.length) + (target.endsWith('/') ? 'index.html' : '')
    if (!target.startsWith(base) || !files.has(file)) {
      console.error(`${page}: missing local target ${href}`)
      process.exitCode = 1
    }
    count++
  }
}
console.log(`Checked ${count} local references across ${pages.length} pages.`)
