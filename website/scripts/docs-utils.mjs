export function toSlug(filename) {
  return filename.replace(/\.md$/, '').replace(/_/g, '-')
}

export function extractMeta(content) {
  let title = ''
  let description = ''
  let inFence = false
  for (const line of content.split('\n')) {
    const t = line.trim()
    if (t.startsWith('```')) {
      inFence = !inFence
      continue
    }
    if (inFence || !t) continue
    if (!title && /^#\s+/.test(t)) title = t.slice(1).trim()
    // Skip headings, front-page artwork, quotes, tables and list markers.
    if (description || /^(?:#{1,6}\s|<|!\[|---$|>|\||[-*+]\s|\d+\.\s)/.test(t)) continue
    description = t
      .replace(/`([^`]*)`/g, '$1')
      .replace(/\*\*?([^*]*)\*\*?/g, '$1')
      .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
      .trim()
  }
  if (description.length > 120) description = description.slice(0, 117) + '...'
  return { title, description }
}

export function rewriteLinks(content) {
  // Keep code samples, external URLs, and query strings intact.
  return content.split(/(^```[^\n]*\n[\s\S]*?^```[ \t]*$|`[^`\n]+`)/gm)
    .map((part, i) => {
      if (i % 2) return part
      return part
        .replace(/\]\(((?:\.\/)?[\w-]+)\.md(?=[#?)]|\s)/g,
          (_, name) => `](${name.replaceAll('_', '-')}.md`)
        .replace(/(\]\(|(?:src|srcset)=")\.\.\/assets\//g, '$1/assets/')
    })
    .join('')
}

export function yamlQuote(value) {
  // JSON strings are valid YAML double-quoted scalars.
  return JSON.stringify(String(value))
}
