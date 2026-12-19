/** Desktop read-view helpers: dividers, timestamps, plain text (no code chrome). */

export type DividerStyle = 'solid' | 'dashed' | 'double' | 'dotted' | 'wave'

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

/** Strip markdown fences; keep inner text as plain (no code box / copy). */
function unwrapFences(src: string): string {
  return (src || '').replace(/^```[^\n]*\n([\s\S]*?)^```\s*$/gm, (_, body: string) => body.replace(/\n$/, ''))
}

/**
 * Read-view HTML: visual dividers + local timestamps; body as plain text.
 * Code fences are unwrapped — never rendered as code chrome with copy button.
 */
export function renderViewHtml(src: string, highlight = ''): string {
  const text = unwrapFences(src || '')
  const lines = text.split('\n')
  const html: string[] = []
  let i = 0

  while (i < lines.length) {
    const line = lines[i]

    // leftover fence open/close lines → skip
    if (/^```/.test(line.trim())) {
      i++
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

    // collect a plain paragraph until blank or next hr/fence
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
    const body = highlightHtml(escapeHtml(chunk.join('\n')), highlight)
    html.push(`<div class="ok-plain">${body}</div>`)
  }

  return html.join('')
}
