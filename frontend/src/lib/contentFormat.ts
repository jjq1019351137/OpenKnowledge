/** Content helpers: dividers, segments, highlight, markdown-ish render. */

export type DividerStyle = 'solid' | 'dashed' | 'double' | 'dotted' | 'wave'

export const DIVIDER_STYLES: { id: DividerStyle; label: string; sample: string }[] = [
  { id: 'solid', label: '实线', sample: '────────' },
  { id: 'dashed', label: '虚线', sample: '- - - - -' },
  { id: 'double', label: '双线', sample: '════════' },
  { id: 'dotted', label: '点线', sample: '········' },
  { id: 'wave', label: '波浪', sample: '~~~~~~~~' },
]

const HR_RE = /<!--ok:hr\s+style=(solid|dashed|double|dotted|wave)(?:\s+ts=([^\s>]+))?-->/g

export function makeDivider(style: DividerStyle, withTimestamp: boolean, at = new Date()): string {
  const base = `<!--ok:hr style=${style}`
  if (!withTimestamp) return `${base}-->`
  return `${base} ts=${at.toISOString()}-->`
}

export type Segment = {
  divider?: { style: DividerStyle; ts?: string }
  body: string
}

export function splitSegments(text: string): Segment[] {
  const src = text || ''
  const re = new RegExp(HR_RE.source, 'g')
  const markers: { index: number; len: number; style: DividerStyle; ts?: string }[] = []
  let m: RegExpExecArray | null
  while ((m = re.exec(src))) {
    markers.push({
      index: m.index,
      len: m[0].length,
      style: m[1] as DividerStyle,
      ts: m[2],
    })
  }
  if (markers.length === 0) return [{ body: src }]

  const out: Segment[] = []
  const first = src.slice(0, markers[0].index).replace(/^\n+|\n+$/g, '')
  out.push({ body: first })

  for (let i = 0; i < markers.length; i++) {
    const mk = markers[i]
    const nextStart = mk.index + mk.len
    const nextEnd = i + 1 < markers.length ? markers[i + 1].index : src.length
    const body = src.slice(nextStart, nextEnd).replace(/^\n+|\n+$/g, '')
    out.push({ divider: { style: mk.style, ts: mk.ts }, body })
  }
  return out
}

/** Prepend new block (newest-first / 倒序存储). */
export function prependBlock(
  existing: string,
  newBody: string,
  style: DividerStyle = 'solid',
  withTimestamp = true,
): string {
  const block = newBody.trimEnd()
  const hr = makeDivider(style, withTimestamp)
  const prev = (existing || '').trim()
  if (!prev) return block
  return `${block}\n\n${hr}\n\n${prev}`
}

export function escapeHtml(s: string): string {
  return s
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

export function highlightHtml(escaped: string, query: string): string {
  const q = query.trim()
  if (!q) return escaped
  const parts = q.split(/\s+/).filter(Boolean)
  let out = escaped
  for (const p of parts) {
    const re = new RegExp(escapeRegExp(escapeHtml(p)), 'gi')
    out = out.replace(re, (m) => `<mark class="ok-hl">${m}</mark>`)
  }
  return out
}

function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

/** Very small markdown subset → HTML (already escaped text paths for code). */
export function renderMarkdown(src: string, highlight = ''): string {
  const lines = (src || '').split('\n')
  const html: string[] = []
  let i = 0
  let inUl = false
  let inOl = false

  const closeLists = () => {
    if (inUl) {
      html.push('</ul>')
      inUl = false
    }
    if (inOl) {
      html.push('</ol>')
      inOl = false
    }
  }

  while (i < lines.length) {
    const line = lines[i]

    // fenced code
    const fence = line.match(/^```(\w*)\s*$/)
    if (fence) {
      closeLists()
      const lang = fence[1] || ''
      const codeLines: string[] = []
      i++
      while (i < lines.length && !lines[i].startsWith('```')) {
        codeLines.push(lines[i])
        i++
      }
      i++ // closing ```
      const code = escapeHtml(codeLines.join('\n'))
      const shown = highlightHtml(code, highlight)
      html.push(
        `<div class="ok-code"><button type="button" class="ok-code-copy" data-copy="1">复制</button>` +
          `<pre><code class="lang-${escapeHtml(lang)}">${shown}</code></pre></div>`,
      )
      continue
    }

    // divider marker alone
    const hr = line.match(/^<!--ok:hr\s+style=(solid|dashed|double|dotted|wave)(?:\s+ts=([^\s>]+))?-->\s*$/)
    if (hr) {
      closeLists()
      const style = hr[1]
      const ts = hr[2] ? `<span class="ok-hr-ts">${escapeHtml(formatTs(hr[2]))}</span>` : ''
      html.push(`<div class="ok-hr ok-hr-${style}">${ts}</div>`)
      i++
      continue
    }

    if (/^#{1,4}\s+/.test(line)) {
      closeLists()
      const level = line.match(/^(#{1,4})\s+/)![1].length
      const text = inlineFormat(line.replace(/^#{1,4}\s+/, ''), highlight)
      html.push(`<h${level}>${text}</h${level}>`)
      i++
      continue
    }

    if (/^>\s?/.test(line)) {
      closeLists()
      html.push(`<blockquote>${inlineFormat(line.replace(/^>\s?/, ''), highlight)}</blockquote>`)
      i++
      continue
    }

    if (/^[-*]\s+\[ \]\s+/.test(line) || /^[-*]\s+\[x\]\s+/i.test(line)) {
      if (!inUl) {
        closeLists()
        html.push('<ul class="ok-check">')
        inUl = true
      }
      const checked = /^[-*]\s+\[x\]\s+/i.test(line)
      const text = inlineFormat(line.replace(/^[-*]\s+\[[x ]\]\s+/i, ''), highlight)
      html.push(`<li><input type="checkbox" disabled ${checked ? 'checked' : ''}/> ${text}</li>`)
      i++
      continue
    }

    if (/^[-*]\s+/.test(line)) {
      if (!inUl) {
        closeLists()
        html.push('<ul>')
        inUl = true
      }
      html.push(`<li>${inlineFormat(line.replace(/^[-*]\s+/, ''), highlight)}</li>`)
      i++
      continue
    }

    if (/^\d+\.\s+/.test(line)) {
      if (!inOl) {
        closeLists()
        html.push('<ol>')
        inOl = true
      }
      html.push(`<li>${inlineFormat(line.replace(/^\d+\.\s+/, ''), highlight)}</li>`)
      i++
      continue
    }

    if (!line.trim()) {
      closeLists()
      html.push('<br/>')
      i++
      continue
    }

    closeLists()
    html.push(`<p>${inlineFormat(line, highlight)}</p>`)
    i++
  }
  closeLists()
  return html.join('\n')
}

function inlineFormat(text: string, highlight: string): string {
  let s = escapeHtml(text)
  s = s.replace(/`([^`]+)`/g, '<code>$1</code>')
  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
  s = s.replace(/\*([^*]+)\*/g, '<em>$1</em>')
  s = s.replace(/~~([^~]+)~~/g, '<del>$1</del>')
  s = s.replace(/<u>([^<]+)<\/u>/gi, '<u>$1</u>') // already escaped so won't match — use placeholder
  // underline via ++text++
  s = s.replace(/\+\+([^+]+)\+\+/g, '<u>$1</u>')
  s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, '<a href="$2" target="_blank" rel="noopener">$1</a>')
  return highlightHtml(s, highlight)
}

export function formatTs(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}/${p(d.getMonth() + 1)}/${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

export function wrapCodeBlock(code: string, lang = ''): string {
  return `\n\`\`\`${lang}\n${code.replace(/\n$/, '')}\n\`\`\`\n`
}

export function insertAround(text: string, start: number, end: number, before: string, after: string): {
  value: string
  cursor: number
} {
  const selected = text.slice(start, end)
  const value = text.slice(0, start) + before + selected + after + text.slice(end)
  return { value, cursor: start + before.length + selected.length + after.length }
}
