/** Desktop read-view: dividers, timestamps, code fences (same chrome as Web). */

export type DividerStyle = 'solid' | 'dashed' | 'double' | 'dotted' | 'wave'

export function makeDivider(style: DividerStyle, withTimestamp: boolean, at = new Date()): string {
  const base = `<!--ok:hr style=${style}`
  if (!withTimestamp) return `${base}-->`
  // Local wall-clock (no Z) so display matches user expectation.
  const p = (n: number) => String(n).padStart(2, '0')
  const ts = `${at.getFullYear()}-${p(at.getMonth() + 1)}-${p(at.getDate())}T${p(at.getHours())}:${p(at.getMinutes())}:${p(at.getSeconds())}`
  return `${base} ts=${ts}-->`
}

/** Prepend new block (newest-first)，与 Web prependBlock 一致。 */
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

export function wrapCodeBlock(code: string, lang = ''): string {
  return `\n\`\`\`${lang}\n${code.replace(/\n$/, '')}\n\`\`\`\n`
}

/** Heuristic: treat pasted/appended block as code when patterns look programmatic. */
export function looksLikeCode(text: string): boolean {
  const t = (text || '').trim()
  if (!t) return false
  if (t.startsWith('```') || /```[\s\S]*```/.test(t)) return true
  const lines = t.split('\n')
  let hits = 0
  let nonEmpty = 0
  for (const raw of lines) {
    const l = raw.trim()
    if (!l) continue
    nonEmpty++
    if (
      /^(func |def |class |import |package |using |#include|public |private |const |let |var |fn |type |interface )/.test(l)
    ) {
      hits += 2
      continue
    }
    if (/[{}\[\];]/.test(l) || /[{;]$/.test(l) || /=>/.test(l)) hits++
    else if (/^(\/\/|\/\*|\* |# )/.test(l)) hits++
  }
  if (!nonEmpty) return false
  return hits >= 2 || hits / nonEmpty >= 0.35
}

export function resolveContentKind(text: string, kind: 'auto' | 'text' | 'code'): 'text' | 'code' {
  if (kind === 'text' || kind === 'code') return kind
  return looksLikeCode(text) ? 'code' : 'text'
}

type Segment = { divider?: { style: DividerStyle; ts?: string }; body: string }

const HR_RE = /<!--ok:hr\s+style=(solid|dashed|double|dotted|wave)(?:\s+ts=([^\s>]+))?-->/g

export function splitSegments(text: string): Segment[] {
  const src = text || ''
  const re = new RegExp(HR_RE.source, 'g')
  const markers: { index: number; len: number; style: DividerStyle; ts?: string }[] = []
  let m: RegExpExecArray | null
  while ((m = re.exec(src))) {
    markers.push({ index: m.index, len: m[0].length, style: m[1] as DividerStyle, ts: m[2] })
  }
  if (!markers.length) return [{ body: src }]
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

function escapeHtml(s: string): string {
  return s
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

export function formatTs(iso: string): string {
  const raw = (iso || '').trim()
  if (!raw) return ''
  const d = new Date(raw)
  if (Number.isNaN(d.getTime())) return raw
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}/${p(d.getMonth() + 1)}/${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

function highlightHtml(escaped: string, query: string): string {
  const q = query.trim()
  if (!q) return escaped
  let out = escaped
  for (const p of q.split(/\s+/).filter(Boolean)) {
    const re = new RegExp(escapeRegExp(escapeHtml(p)), 'gi')
    out = out.replace(re, (m) => `<mark class="ok-hl">${m}</mark>`)
  }
  return out
}

function inlineFormat(text: string, highlight: string): string {
  let s = escapeHtml(text)
  s = s.replace(/`([^`]+)`/g, '<code>$1</code>')
  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
  s = s.replace(/\*([^*]+)\*/g, '<em>$1</em>')
  return highlightHtml(s, highlight)
}

/**
 * Read-view HTML：与 Web ContentRenderer 对齐 —— 代码围栏深色框 + 复制，分割线与正文。
 * reverse=true → 正序（旧→新）；false → 倒序存储原样（新在上）。
 */
export function renderViewHtml(src: string, highlight = '', reverse = false): string {
  let text = src || ''
  if (reverse) {
    const segs = splitSegments(text)
    const parts: string[] = []
    for (const s of [...segs].reverse()) {
      if (s.divider) {
        const ts = s.divider.ts ? ` ts=${s.divider.ts}` : ''
        parts.push(`<!--ok:hr style=${s.divider.style}${ts}-->`)
      }
      if (s.body) parts.push(s.body)
    }
    text = parts.join('\n\n')
  }

  const lines = text.split('\n')
  const html: string[] = []
  let i = 0

  while (i < lines.length) {
    const line = lines[i]

    const fence = line.match(/^```(\w*)\s*$/)
    if (fence) {
      const lang = fence[1] || ''
      const codeLines: string[] = []
      i++
      while (i < lines.length && !lines[i].startsWith('```')) {
        codeLines.push(lines[i])
        i++
      }
      if (i < lines.length) i++ // closing ```
      const code = escapeHtml(codeLines.join('\n'))
      const shown = highlightHtml(code, highlight)
      html.push(
        `<div class="ok-code"><button type="button" class="ok-code-copy" data-copy="1">复制</button>` +
          `<pre><code class="lang-${escapeHtml(lang)}">${shown}</code></pre></div>`,
      )
      continue
    }

    const hr = line.match(
      /^\s*<!--ok:hr\s+style=(solid|dashed|double|dotted|wave)(?:\s+ts=([^\s>]+))?\s*-->\s*$/,
    )
    if (hr) {
      const style = hr[1] as DividerStyle
      const ts = hr[2] ? `<span class="ok-hr-ts">${escapeHtml(formatTs(hr[2]))}</span>` : ''
      html.push(`<div class="ok-hr ok-hr-${style}">${ts}</div>`)
      i++
      continue
    }

    if (!line.trim()) {
      html.push('<div class="ok-gap"></div>')
      i++
      continue
    }

    const chunk: string[] = []
    while (i < lines.length) {
      const L = lines[i]
      if (!L.trim()) break
      if (/^\s*<!--ok:hr\s+/.test(L)) break
      if (/^```/.test(L.trim())) break
      chunk.push(L)
      i++
    }
    const body = chunk.map((L) => inlineFormat(L, highlight)).join('<br/>')
    html.push(`<div class="ok-plain">${body}</div>`)
  }

  return html.join('')
}
