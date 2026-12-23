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

/** Wrap a selected paragraph as a fenced code block (manual override). */
export function markTextAsCode(selected: string, lang = ''): string {
  let body = (selected || '').replace(/\r\n/g, '\n')
  body = body.replace(/^\n+|\n+$/g, '')
  // Already a single fence — keep body inside
  const m = body.match(/^```[^\n]*\n([\s\S]*?)\n```$/)
  if (m) body = m[1]
  const fence = lang ? '```' + lang : '```'
  return `${fence}\n${body}\n\`\`\``
}

/** Strip outer fences from a selection (manual unmark). */
export function unmarkTextCode(selected: string): string {
  let body = (selected || '').replace(/\r\n/g, '\n').replace(/^\n+|\n+$/g, '')
  const m = body.match(/^```[^\n]*\n([\s\S]*?)\n```$/)
  if (m) return m[1]
  // Partial / multi: strip fence lines only at edges
  const lines = body.split('\n')
  if (lines[0]?.startsWith('```')) lines.shift()
  if (lines.length && lines[lines.length - 1].trim() === '```') lines.pop()
  return lines.join('\n')
}

/** Token / JWT / PAT / long opaque key — fence for one-click copy. */
function looksLikeSecretLine(l: string): boolean {
  const s = (l || '').trim()
  if (s.length < 20) return false
  const low = s.toLowerCase()
  if (
    /^(dckr_pat_|ghp_|gho_|github_pat_|sk-|rk-|ak-|eyj|bearer |basic |token=|api_key=|apikey=|at_|uid_|xox|whsec_|shpat_)/i.test(
      s,
    )
  )
    return true
  if (s.startsWith('eyJ') && (s.match(/\./g) || []).length >= 2 && s.length > 40) return true
  const han = (s.match(/[\u4e00-\u9fff]/g) || []).length
  if (han === 0 && s.length >= 32) {
    if ((s.match(/=/g) || []).length >= 2 || (s.match(/;/g) || []).length >= 2) return true
    const alnum = (s.match(/[a-zA-Z0-9_-]/g) || []).length
    if (alnum >= (s.length * 9) / 10 && s.length >= 24) return true
  }
  return false
}

/** Line score aligned with desktop/internal/contentdetect (prose <0, code >0). */
function lineScore(raw: string): number {
  if (!raw.trim()) return 0
  let indent = 0
  for (const ch of raw) {
    if (ch === ' ') indent++
    else if (ch === '\t') indent += 4
    else break
  }
  const l = raw.trim()
  const prose =
    /^(步骤|首先|然后|接着|最后|注意|说明|例如|如下|下面|你可以|我们可以|这里|此时|如果|建议|总结|Step |First,|Then,|Next,|Finally,|Note:|Here is|Here's|You can|We can|For example)/i
  if (prose.test(l)) return -3
  const han = (l.match(/[\u4e00-\u9fff]/g) || []).length
  const punct = (l.match(/[。！？；，、]/g) || []).length
  if ((han >= 8 || (punct >= 1 && han >= 3)) && indent < 2) return -2
  if (/^\d+[.、)]\s/.test(l) && han > 0) return -2
  if (looksLikeSecretLine(l)) return 3

  let score = 0
  if (indent >= 4) score += 2
  else if (indent >= 2) score++
  if (/^#!\//.test(l) || /^(\$ |% |PS )/.test(l) || /^C:\\/.test(l) || /^> /.test(l)) score += 2
  if (
    /^(func |def |class |import |from |package |using |#include|public |private |const |let |var |fn |type |interface |export |async |return |SELECT |INSERT |UPDATE |DELETE |CREATE |ALTER )/i.test(
      l,
    )
  )
    score += 2
  if (/^(\/\/|\/\*|\* |-- )/.test(l)) score++
  if (/[{}\[\];]/.test(l) || /[{;\\]$/.test(l) || /=>/.test(l) || /::/.test(l)) score++
  if (
    /^(sudo |npm |yarn |pip |docker |docker-compose |git |curl |wget |kubectl |go |cargo |chmod |chown |mkdir |rm |cp |mv |ssh |scp )/.test(
      l,
    )
  )
    score += 3
  if (
    /^(-v |-p |-e |--name |--restart |--network |-d |image:|container_name:|network_mode:|ports:|volumes:|services:|restart:|name:)/i.test(
      l,
    )
  )
    score += 3
  if (/^https?:\/\//i.test(l)) score += 2
  if (l.startsWith('/') && han === 0 && (l.includes('/vol') || l.includes('/Docker/') || (l.match(/\//g) || []).length >= 2))
    score += 2
  if (l.includes('/') && l.includes(':') && !/\s/.test(l) && han === 0) score += 2
  if (l.startsWith('^') || l.includes('\\1') || /^S0\dE\\/.test(l)) score += 2
  if (l.trimEnd().endsWith('\\')) score += 2
  return score
}

/** Heuristic: whole blob looks like code-only paste. */
export function looksLikeCode(text: string): boolean {
  const t = (text || '').trim()
  if (!t) return false
  if (t.includes('```')) return true
  const lines = t.split('\n')
  let hits = 0
  let nonEmpty = 0
  for (const raw of lines) {
    if (!raw.trim()) continue
    nonEmpty++
    const sc = lineScore(raw)
    if (sc > 0) hits += sc
  }
  if (!nonEmpty) return false
  return hits >= 3 || hits / nonEmpty >= 0.4
}

/** Pass-through for ImportContent — Go does island fencing on auto. */
export function resolveContentKind(
  _text: string,
  kind: 'auto' | 'text' | 'code',
): 'auto' | 'text' | 'code' {
  return kind || 'auto'
}

/** Preview label after auto-detect (UI status only). */
export function detectImportLabel(text: string, kind: 'auto' | 'text' | 'code'): string {
  if (kind === 'code') return '·强制代码'
  if (kind === 'text') return '·强制文本'
  const t = (text || '').trim()
  if (!t) return ''
  if (t.includes('```')) return '·混排(已有围栏)'
  if (looksLikeCode(t)) return '·识别为代码'
  // cheap mixed check
  let prose = 0
  let code = 0
  for (const ln of t.split('\n')) {
    const s = lineScore(ln)
    if (s < 0) prose++
    if (s > 0) code++
  }
  if (prose && code) return '·识别为混排(代码可复制)'
  return '·识别为文本'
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
