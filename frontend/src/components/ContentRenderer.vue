<script setup lang="ts">
import { computed, onMounted, onUpdated, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { renderMarkdown, splitSegments } from '@/lib/contentFormat'

const props = withDefaults(
  defineProps<{
    content: string
    highlight?: string
    reverse?: boolean
  }>(),
  { highlight: '', reverse: false },
)

const root = ref<HTMLElement | null>(null)

const segments = computed(() => {
  const segs = splitSegments(props.content)
  // Storage is newest-first when using prepend; reverse=true means show oldest-first (正序时间)
  if (props.reverse) return [...segs].reverse()
  return segs
})

const html = computed(() => {
  // Re-join with markers so renderMarkdown draws dividers
  const parts: string[] = []
  for (const s of segments.value) {
    if (s.divider) {
      const ts = s.divider.ts ? ` ts=${s.divider.ts}` : ''
      parts.push(`<!--ok:hr style=${s.divider.style}${ts}-->`)
    }
    if (s.body) parts.push(s.body)
  }
  return renderMarkdown(parts.join('\n\n'), props.highlight)
})

function bindCopy() {
  const el = root.value
  if (!el) return
  el.querySelectorAll('.ok-code-copy').forEach((btn) => {
    const b = btn as HTMLButtonElement
    if (b.dataset.bound) return
    b.dataset.bound = '1'
    b.addEventListener('click', async () => {
      const pre = b.parentElement?.querySelector('code')
      const text = pre?.textContent || ''
      try {
        await navigator.clipboard.writeText(text)
        ElMessage.success('已复制')
      } catch {
        ElMessage.error('复制失败')
      }
    })
  })
}

onMounted(bindCopy)
onUpdated(bindCopy)
watch(html, () => setTimeout(bindCopy, 0))
</script>

<template>
  <div ref="root" class="ok-content" v-html="html" />
</template>

<style>
.ok-content {
  line-height: 1.65;
  font-size: 14px;
  color: #1f2328;
  word-break: break-word;
}
.ok-content p {
  margin: 0.4em 0;
}
.ok-content h1,
.ok-content h2,
.ok-content h3,
.ok-content h4 {
  margin: 0.8em 0 0.35em;
}
.ok-content blockquote {
  margin: 0.5em 0;
  padding: 0.4em 0.8em;
  border-left: 3px solid #d0d7de;
  color: #57606a;
  background: #f6f8fa;
}
.ok-content code {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 0.92em;
  background: #eff1f3;
  padding: 0.1em 0.35em;
  border-radius: 4px;
}
.ok-hl {
  background: #ffb347;
  color: inherit;
  padding: 0 2px;
  border-radius: 2px;
}
.ok-code {
  position: relative;
  margin: 10px 0;
  background: #1e2430;
  border-radius: 8px;
  overflow: hidden;
}
.ok-code pre {
  margin: 0;
  padding: 14px 14px 16px;
  overflow: auto;
}
.ok-code code {
  background: transparent;
  color: #e6edf3;
  padding: 0;
  white-space: pre;
}
.ok-code-copy {
  position: absolute;
  top: 8px;
  right: 8px;
  z-index: 1;
  border: 1px solid #3d4450;
  background: #2b313c;
  color: #e6edf3;
  border-radius: 6px;
  padding: 2px 10px;
  font-size: 12px;
  cursor: pointer;
}
.ok-code-copy:hover {
  background: #3d4450;
}
.ok-hr {
  margin: 18px 0 12px;
  position: relative;
  height: 18px;
  text-align: center;
}
.ok-hr-ts {
  position: relative;
  z-index: 1;
  display: inline-block;
  background: #c6f6d5;
  padding: 1px 10px;
  font-size: 12px;
  font-weight: 600;
  color: #17633a;
  border-radius: 4px;
  box-shadow: 0 0 0 1px rgba(34, 139, 70, 0.28);
}
.ok-hr-solid::before,
.ok-hr-dashed::before,
.ok-hr-double::before,
.ok-hr-dotted::before,
.ok-hr-wave::before {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  top: 50%;
}
.ok-hr-solid::before {
  border-top: 1px solid #d0d7de;
}
.ok-hr-dashed::before {
  border-top: 1px dashed #8b949e;
}
.ok-hr-double::before {
  border-top: 3px double #57606a;
}
.ok-hr-dotted::before {
  border-top: 2px dotted #8b949e;
}
.ok-hr-wave::before {
  border-top: 2px dashed #0969da;
  opacity: 0.7;
}
.ok-check {
  list-style: none;
  padding-left: 0.5em;
}
</style>
