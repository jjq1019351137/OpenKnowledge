<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import {
  detectImportLabel,
  makeDivider,
  markTextAsCode,
  renderViewHtml,
  resolveContentKind,
  unmarkTextCode,
  wrapCodeBlock,
  type DividerStyle,
} from './contentFormat'
import { Desktop, type Caps, type Cfg, type DocView, type SearchHit } from './wailsjs'

const caps = ref<Caps | null>(null)
const cfg = reactive<Cfg>({
  server_url: 'http://127.0.0.1:8080',
  api_key: '',
  show_ball: false,
  layout_mode: 'landscape',
  glass_enabled: true,
  glass_blur: true,
  opacity: 82,
  reverse_append: true,
  ui_theme: 'system',
  always_on_top: false,
})
const status = ref('')
const page = ref<'home' | 'search' | 'view' | 'settings'>('home')
const searchQ = ref('')
const searchHits = ref<SearchHit[]>([])
const searchLoading = ref(false)
const searchScope = ref<'title' | 'hybrid'>('title')
const systemDark = ref(false)
const MAX_VIEW_TABS = 5
type ViewTab = { doc: DocView; highlight: string }
const viewTabs = ref<ViewTab[]>([])
const activeViewId = ref('')
const viewBodyEl = ref<HTMLElement | null>(null)
const viewChronological = ref(false) // true=正序旧→新；false=倒序新在上
const appendText = ref('')
const appendKind = ref<'auto' | 'text' | 'code'>('auto')
const appendSaving = ref(false)

const viewDoc = computed(() => viewTabs.value.find((t) => t.doc.id === activeViewId.value)?.doc ?? null)
const viewHighlight = computed(
  () => viewTabs.value.find((t) => t.doc.id === activeViewId.value)?.highlight ?? '',
)
const title = ref('')
const content = ref('')
const contentEl = ref<HTMLTextAreaElement | null>(null)
const editDirty = ref(false)
const importKind = ref<'auto' | 'text' | 'code'>('auto')
const markTarget = ref<'title' | 'content' | 'both'>('title')
const dividerStyle = ref<DividerStyle>('solid')
const dividerWithTs = ref(true)
const showDividerMenu = ref(false)
const alwaysOnTop = ref(false)
const layout = ref<'landscape' | 'portrait'>('landscape')

const DIVIDER_OPTS: { id: DividerStyle; label: string }[] = [
  { id: 'solid', label: '实线' },
  { id: 'dashed', label: '虚线' },
  { id: 'double', label: '双线' },
  { id: 'dotted', label: '点线' },
  { id: 'wave', label: '波浪' },
]

watch([title, content], () => {
  editDirty.value = true
})

/**
 * Replace selection (or insert at caret). Keeps scroll + caret near the edit
 * (does not jump to document end — Vue v-model rewrite otherwise does).
 * caret: 'keep' = stay at selStart; 'after' = after inserted text.
 */
function applyContentRange(
  next: string,
  selStart: number,
  selEnd: number,
  caret: 'keep' | 'after' = 'keep',
) {
  const el = contentEl.value
  if (!el) {
    content.value = content.value.slice(0, selStart) + next + content.value.slice(selEnd)
    return
  }
  const scrollTop = el.scrollTop
  const scrollLeft = el.scrollLeft
  const merged = content.value.slice(0, selStart) + next + content.value.slice(selEnd)
  const pos =
    caret === 'after'
      ? Math.min(selStart + next.length, merged.length)
      : Math.min(selStart, merged.length)

  // Write DOM first so Vue's subsequent sync does not leave caret at EOF.
  el.value = merged
  content.value = merged

  const restore = () => {
    if (!contentEl.value) return
    const t = contentEl.value
    t.focus()
    try {
      t.setSelectionRange(pos, pos)
    } catch {
      /* ignore */
    }
    t.scrollTop = scrollTop
    t.scrollLeft = scrollLeft
  }
  restore()
  nextTick(() => {
    restore()
    requestAnimationFrame(restore)
  })
}

const portrait = computed(() => layout.value === 'portrait')
const resolvedTheme = computed(() => {
  if (cfg.ui_theme === 'system') return systemDark.value ? 'black' : 'white'
  return cfg.ui_theme || 'white'
})
const glassStyle = computed(() => ({
  '--ok-opacity': String((cfg.glass_enabled ? cfg.opacity : 100) / 100),
  '--ok-blur': cfg.glass_enabled && cfg.glass_blur ? '18px' : '0px',
}))

const pageLabel = computed(() => {
  switch (page.value) {
    case 'home':
      return '编辑'
    case 'search':
      return '搜索'
    case 'view':
      return viewDoc.value?.title || '阅读'
    default:
      return '设置'
  }
})

const highlightedHtml = computed(() => {
  let src = viewDoc.value?.content || ''
  // type=code 且无围栏时补全，与 Web 代码框一致
  if (viewDoc.value?.type === 'code' && src && !/```/.test(src)) {
    src = wrapCodeBlock(src)
  }
  return renderViewHtml(src, viewHighlight.value, viewChronological.value)
})

function selectViewTab(id: string) {
  activeViewId.value = id
  page.value = 'view'
  appendText.value = ''
  nextTick(bindCodeCopy)
}

function closeViewTab(id: string, ev?: Event) {
  ev?.stopPropagation()
  const idx = viewTabs.value.findIndex((t) => t.doc.id === id)
  if (idx < 0) return
  viewTabs.value.splice(idx, 1)
  if (!viewTabs.value.length) {
    activeViewId.value = ''
    page.value = 'search'
    return
  }
  if (activeViewId.value === id) {
    const next = viewTabs.value[Math.min(idx, viewTabs.value.length - 1)]
    activeViewId.value = next.doc.id
    nextTick(bindCodeCopy)
  }
}

function replaceViewTabDoc(id: string, doc: DocView) {
  const i = viewTabs.value.findIndex((t) => t.doc.id === id)
  if (i >= 0) viewTabs.value[i] = { ...viewTabs.value[i], doc }
}

let offs: Array<() => void> = []

let mqDark: MediaQueryList | null = null
function onSystemTheme(e: MediaQueryListEvent | MediaQueryList) {
  systemDark.value = e.matches
}

onMounted(async () => {
  mqDark = window.matchMedia('(prefers-color-scheme: dark)')
  onSystemTheme(mqDark)
  mqDark.addEventListener?.('change', onSystemTheme)
  try {
    caps.value = await Desktop.GetCapabilities()
    const c = await Desktop.GetConfig()
    Object.assign(cfg, c)
    if (cfg.opacity == null) cfg.opacity = 82
    if (cfg.glass_enabled == null) cfg.glass_enabled = true
    if (cfg.glass_blur == null) cfg.glass_blur = true
    if (cfg.reverse_append == null) cfg.reverse_append = true
    if (!cfg.ui_theme) cfg.ui_theme = 'system'
    if (cfg.always_on_top == null) cfg.always_on_top = false
    layout.value = c.layout_mode === 'portrait' ? 'portrait' : 'landscape'
    alwaysOnTop.value = Boolean(cfg.always_on_top)
    await Desktop.ApplyAppearance()
    await loadRecentTitles()
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
  offs.push(
    window.runtime?.EventsOn('navigate', (path) => {
      if (String(path).includes('search')) page.value = 'search'
      else if (String(path).includes('settings')) page.value = 'settings'
      else if (String(path).includes('view')) page.value = 'view'
      else page.value = 'home'
    }) || (() => {}),
  )
  offs.push(
    window.runtime?.EventsOn('layout-mode', (m) => {
      layout.value = String(m) === 'portrait' ? 'portrait' : 'landscape'
    }) || (() => {}),
  )
  offs.push(
    window.runtime?.EventsOn('clipboard-saved', (id) => {
      status.value = `已写入：${id}`
    }) || (() => {}),
  )
  offs.push(
    window.runtime?.EventsOn('always-on-top', (on) => {
      alwaysOnTop.value = Boolean(on)
      cfg.always_on_top = Boolean(on)
    }) || (() => {}),
  )
  offs.push(
    window.runtime?.EventsOn('appearance', (a: any) => {
      if (a?.opacity != null) cfg.opacity = Number(a.opacity)
      if (a?.glass_enabled != null) cfg.glass_enabled = Boolean(a.glass_enabled)
      if (a?.glass_blur != null) cfg.glass_blur = Boolean(a.glass_blur)
      if (a?.ui_theme != null) cfg.ui_theme = String(a.ui_theme)
      if (a?.always_on_top != null) {
        alwaysOnTop.value = Boolean(a.always_on_top)
        cfg.always_on_top = Boolean(a.always_on_top)
      }
    }) || (() => {}),
  )
})

onUnmounted(() => {
  offs.forEach((f) => f())
  mqDark?.removeEventListener?.('change', onSystemTheme)
})

function bindCodeCopy() {
  const el = viewBodyEl.value
  if (!el) return
  el.querySelectorAll('.ok-code-copy').forEach((btn) => {
    const b = btn as HTMLButtonElement
    if (b.dataset.bound) return
    b.dataset.bound = '1'
    b.addEventListener('click', async () => {
      const code = b.parentElement?.querySelector('code')
      const text = code?.textContent || ''
      try {
        await navigator.clipboard.writeText(text)
        status.value = '已复制代码'
      } catch {
        status.value = '复制失败'
      }
    })
  })
}

watch(highlightedHtml, () => nextTick(bindCodeCopy))
watch(page, (p) => {
  if (p === 'view') nextTick(bindCodeCopy)
})

watch(
  () => [cfg.glass_enabled, cfg.glass_blur, cfg.opacity, cfg.ui_theme, cfg.always_on_top],
  async () => {
    try {
      await Desktop.SaveConfig({ ...cfg, layout_mode: layout.value })
      await Desktop.ApplyAppearance()
    } catch {
      /* ignore */
    }
  },
)

async function setTheme(theme: string) {
  cfg.ui_theme = theme
  try {
    await Desktop.SaveConfig({ ...cfg, layout_mode: layout.value })
    await Desktop.ApplyAppearance()
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

async function saveSettings() {
  try {
    cfg.layout_mode = layout.value
    await Desktop.SaveConfig({ ...cfg })
    status.value = '设置已保存'
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

async function testConn() {
  try {
    await Desktop.SaveConfig({ ...cfg })
    const raw = await Desktop.TestConnection()
    status.value = '连接成功：' + raw.slice(0, 120)
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

async function setLayout(mode: 'landscape' | 'portrait') {
  try {
    await Desktop.ApplyLayoutMode(mode)
    layout.value = mode
    cfg.layout_mode = mode
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

async function togglePin() {
  try {
    const on = await Desktop.ToggleAlwaysOnTop()
    alwaysOnTop.value = on
    cfg.always_on_top = on
    status.value = on ? '已置顶' : '已取消置顶'
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

/** 记事本「新建」：标题与内容均为空白，不立刻写库。 */
function newBlankDoc() {
  if (editDirty.value && (title.value.trim() || content.value.trim())) {
    const ok = window.confirm('当前有未保存修改，确定新建空白文档？')
    if (!ok) return
  }
  title.value = ''
  content.value = ''
  page.value = 'home'
  showTitleMenu.value = false
  nextTick(() => {
    editDirty.value = false
    contentEl.value?.focus()
  })
  status.value = '新建空白文档 — 填写标题后保存，或从▼选已有标题打开'
}

/** 覆盖保存（改）：无标题时等同另存，需先填标题。 */
async function doSave() {
  const t = title.value.trim()
  if (!t) {
    status.value = '请先填写标题，或从▼选择已有标题后再保存'
    return
  }
  try {
    const res = await Desktop.CreateOrMark(t, content.value, markTarget.value, 0)
    status.value = res.message
    if (res.ok) {
      editDirty.value = false
      void loadRecentTitles()
    }
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

/** 仅创建空标题（增）：内容可空，标题必须唯一。 */
async function doCreateTitleOnly() {
  const t = title.value.trim()
  if (!t) {
    status.value = '请输入新标题（唯一 ID）'
    return
  }
  try {
    const res = await Desktop.CreateNewTitle(t, content.value)
    status.value = res.message
    if (res.ok) {
      editDirty.value = false
      void loadRecentTitles()
    }
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

/** 删除所选内容（非删整篇文档）。无选区时提示。 */
function deleteSelection() {
  const el = contentEl.value
  if (!el) return
  const a = el.selectionStart
  const b = el.selectionEnd
  if (a === b) {
    status.value = '请先选中要删除的内容'
    return
  }
  applyContentRange('', a, b)
  status.value = `已删除选区 ${b - a} 字符`
}

/** 删除整篇文档（按标题），放在次要入口。 */
async function doDeleteDocument() {
  const t = title.value.trim()
  if (!t) {
    status.value = '请先填写或选择要删除的标题'
    return
  }
  if (!window.confirm(`确定删除整篇「${t}」？此操作不可恢复。`)) return
  try {
    const res = await Desktop.DeleteDocumentByTitle(t)
    status.value = res.message
    if (res.ok) {
      title.value = ''
      content.value = ''
      editDirty.value = false
      void loadRecentTitles()
      const tab = viewTabs.value.find((x) => x.doc.title === t)
      if (tab) closeViewTab(tab.doc.id)
    }
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

/** 在光标（或选区）处插入分割线。 */
function insertDividerAtCursor() {
  const el = contentEl.value
  if (!el) {
    status.value = '请先点击内容区定位光标'
    return
  }
  const a = el.selectionStart
  const b = el.selectionEnd
  const hr = makeDivider(dividerStyle.value, dividerWithTs.value)
  // 两侧补空行，避免粘在段落中间
  const before = content.value.slice(0, a)
  const after = content.value.slice(b)
  const needLead = before.length > 0 && !before.endsWith('\n\n')
  const needTrail = after.length > 0 && !after.startsWith('\n\n')
  let block = hr
  if (needLead) block = (before.endsWith('\n') ? '\n' : '\n\n') + block
  if (needTrail) block = block + (after.startsWith('\n') ? '\n' : '\n\n')
  applyContentRange(block, a, b, 'after')
  status.value = `已插入${DIVIDER_OPTS.find((x) => x.id === dividerStyle.value)?.label || ''}分割线` +
    (dividerWithTs.value ? '（含时间）' : '')
}

async function doMark(level: number) {
  const t = title.value.trim()
  if (!t) {
    status.value = '请先填写标题再标记'
    return
  }
  const res = await Desktop.CreateOrMark(t, content.value, markTarget.value, level)
  status.value = res.message + ` · ${level}次标记(${markTarget.value})`
  if (res.ok) editDirty.value = false
}

async function doImport() {
  const t = title.value.trim()
  if (!t) {
    status.value = '请先填写标题，或从▼选择已有标题'
    return
  }
  const kind = resolveContentKind(content.value, importKind.value)
  const res = await Desktop.ImportContent(t, content.value, kind, cfg.reverse_append)
  const detected = detectImportLabel(content.value, importKind.value)
  status.value = res.message + (cfg.reverse_append ? '（倒序置顶）' : '（正序追加）') + detected
  if (res.ok) {
    editDirty.value = false
    void loadRecentTitles()
    // 导入后重新载入，看到围栏化结果
    await refreshEdit()
  }
}

/** 选区标为代码（手动补识别失败的段落）。 */
function markSelCode() {
  const el = contentEl.value
  if (!el) return
  const a = el.selectionStart
  const b = el.selectionEnd
  if (a === b) {
    status.value = '请先用鼠标选中一段未识别的代码，再点「标代码」'
    return
  }
  const wrapped = markTextAsCode(content.value.slice(a, b))
  applyContentRange(wrapped, a, b)
  status.value = '已将选区标记为代码围栏（保存后阅读页可复制）'
}

function unmarkSelCode() {
  const el = contentEl.value
  if (!el) return
  const a = el.selectionStart
  const b = el.selectionEnd
  if (a === b) {
    status.value = '请先选中带 ``` 的代码块，再取消围栏'
    return
  }
  const plain = unmarkTextCode(content.value.slice(a, b))
  applyContentRange(plain, a, b)
  status.value = '已取消选区代码围栏'
}

async function saveClip() {
  const res = await Desktop.SaveClipboard()
  status.value = res.message
}

async function fillFromClip() {
  const t = await Desktop.ReadClipboard()
  content.value = t
  if (!title.value.trim() && t) {
    title.value = t.length > 40 ? t.slice(0, 40) + '…' : t
  }
}

async function runSearch(scope: 'title' | 'hybrid' = searchScope.value) {
  searchScope.value = scope
  searchLoading.value = true
  try {
    searchHits.value = await Desktop.SearchDocuments(searchQ.value, scope)
    const label = scope === 'hybrid' ? '混合' : '标题'
    status.value = `${label}搜索：${searchHits.value.length} 条`
  } catch (e: any) {
    status.value = e?.message || String(e)
  } finally {
    searchLoading.value = false
  }
}

async function openHit(h: SearchHit) {
  try {
    const existing = viewTabs.value.find((t) => t.doc.id === h.id)
    if (existing) {
      existing.highlight = searchQ.value.trim()
      selectViewTab(h.id)
      status.value = ''
      return
    }
    const doc = await Desktop.GetDocument(h.id)
    const tab: ViewTab = { doc, highlight: searchQ.value.trim() }
    if (viewTabs.value.length >= MAX_VIEW_TABS) {
      viewTabs.value.shift()
      status.value = `阅读页签已满 ${MAX_VIEW_TABS} 个，已关掉最早的`
    } else {
      status.value = ''
    }
    viewTabs.value.push(tab)
    selectViewTab(doc.id)
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

function goEditFromView() {
  if (!viewDoc.value) return
  title.value = viewDoc.value.title
  content.value = viewDoc.value.content
  page.value = 'home'
  nextTick(() => {
    editDirty.value = false
  })
  status.value = '已载入到编辑区，可修改后保存/导入'
}

async function doAppendFromView() {
  if (!viewDoc.value) return
  if (!appendText.value.trim()) {
    status.value = '请输入要追加的内容'
    return
  }
  appendSaving.value = true
  try {
    const reverse = cfg.reverse_append !== false
    const kind = resolveContentKind(appendText.value, appendKind.value)
    const id = viewDoc.value.id
    const res = await Desktop.ImportContent(
      viewDoc.value.title,
      appendText.value,
      kind,
      reverse,
    )
    const detected = detectImportLabel(appendText.value, appendKind.value)
    status.value = (res.message || '') + (reverse ? '（倒序置顶）' : '（正序追加）') + detected
    if (res.ok) {
      appendText.value = ''
      const doc = await Desktop.GetDocument(id)
      replaceViewTabDoc(id, doc)
      await nextTick(bindCodeCopy)
      void loadRecentTitles()
    }
  } catch (e: any) {
    status.value = e?.message || String(e)
  } finally {
    appendSaving.value = false
  }
}

async function fillAppendFromClip() {
  appendText.value = await Desktop.ReadClipboard()
}

const refreshing = ref(false)
const recentTitles = ref<string[]>([])
const showTitleMenu = ref(false)
const showViewTitleMenu = ref(false)

async function loadRecentTitles() {
  try {
    recentTitles.value = await Desktop.ListRecentTitles(15)
  } catch {
    /* ignore — dropdown stays empty until connected */
  }
}

function pickEditTitle(t: string) {
  if (editDirty.value && (title.value.trim() || content.value.trim()) && title.value.trim() !== t) {
    const ok = window.confirm('当前有未保存修改，确定打开其它标题？')
    if (!ok) return
  }
  title.value = t
  showTitleMenu.value = false
  void refreshEdit().then(() => {
    editDirty.value = false
  })
}

async function pickViewTitle(t: string) {
  showViewTitleMenu.value = false
  try {
    const doc = await Desktop.GetDocumentByTitle(t)
    const existing = viewTabs.value.find((x) => x.doc.id === doc.id)
    if (existing) {
      selectViewTab(doc.id)
      return
    }
    if (viewTabs.value.length >= MAX_VIEW_TABS) {
      viewTabs.value.shift()
      status.value = `阅读页签已满 ${MAX_VIEW_TABS} 个，已关掉最早的`
    }
    viewTabs.value.push({ doc, highlight: '' })
    selectViewTab(doc.id)
    status.value = ''
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

function onDocClick() {
  showTitleMenu.value = false
  showViewTitleMenu.value = false
  showDividerMenu.value = false
}

async function openViewPage() {
  page.value = 'view'
  showViewTitleMenu.value = false
  await loadRecentTitles()
}

async function refreshEdit() {
  const t = title.value.trim()
  if (!t) {
    status.value = '请先填写标题再刷新，或点「新建」空白编辑'
    return
  }
  refreshing.value = true
  try {
    const doc = await Desktop.GetDocumentByTitle(t)
    title.value = doc.title || t
    content.value = doc.content || ''
    editDirty.value = false
    status.value = '已打开：「' + (doc.title || t) + '」'
  } catch (e: any) {
    // 标题不存在：保留当前正文，保存时创建（记事本「另存为新名」）
    editDirty.value = true
    status.value = (e?.message || String(e)) + ' — 可编辑后点「保存」创建'
  } finally {
    refreshing.value = false
  }
}

async function refreshSearch() {
  if (!searchQ.value.trim()) {
    status.value = '请先输入关键词再刷新'
    return
  }
  await runSearch(searchScope.value)
}

async function refreshView() {
  if (!viewDoc.value?.id) {
    status.value = '当前无阅读文档'
    return
  }
  refreshing.value = true
  try {
    const id = viewDoc.value.id
    const doc = await Desktop.GetDocument(id)
    replaceViewTabDoc(id, doc)
    await nextTick(bindCodeCopy)
    status.value = '阅读内容已刷新'
  } catch (e: any) {
    status.value = e?.message || String(e)
  } finally {
    refreshing.value = false
  }
}

function minimiseWindow() {
  window.runtime?.WindowMinimise?.()
}

function quitApp() {
  window.runtime?.Quit?.()
}
</script>

<template>
  <div
    class="shell"
    :class="['theme-' + resolvedTheme, { portrait, glass: cfg.glass_enabled }]"
    :style="glassStyle"
    @click="onDocClick"
  >
    <header class="titlebar" style="--wails-draggable: drag">
      <div class="title-left" style="--wails-draggable: drag">
        <span class="logo" style="--wails-draggable: drag">OK</span>
        <span class="app-name" style="--wails-draggable: drag">OpenKnowledge</span>
      </div>
      <div class="win-btns" style="--wails-draggable: no-drag">
        <button type="button" class="win-btn" title="横铺" :class="{ on: !portrait }" @click="setLayout('landscape')">横</button>
        <button type="button" class="win-btn theme-chip white" title="白色背景" :class="{ on: cfg.ui_theme === 'white' }" @click="setTheme('white')">白</button>
        <button type="button" class="win-btn theme-chip black" title="黑色背景" :class="{ on: cfg.ui_theme === 'black' }" @click="setTheme('black')">黑</button>
        <button type="button" class="win-btn" title="竖向" :class="{ on: portrait }" @click="setLayout('portrait')">竖</button>
        <button type="button" class="win-btn" title="窗口置顶" :class="{ on: alwaysOnTop }" @click="togglePin">顶</button>
        <button type="button" class="win-btn" title="最小化" @click="minimiseWindow">─</button>
        <button type="button" class="win-btn" title="隐藏到托盘" @click="Desktop.HideWindow()">×</button>
      </div>
    </header>

    <nav class="menubar" style="--wails-draggable: no-drag">
      <button type="button" class="menu-item menu-new" title="新建空白文档（记事本）" @click="newBlankDoc">新建</button>
      <button type="button" class="menu-item" :class="{ active: page === 'home' }" @click="page = 'home'">编辑</button>
      <button type="button" class="menu-item" :class="{ active: page === 'search' }" @click="page = 'search'">搜索</button>
      <button
        type="button"
        class="menu-item"
        :class="{ active: page === 'view' }"
        title="阅读：可直接点历史标题打开"
        @click="openViewPage"
      >阅读{{ viewTabs.length ? ` ${viewTabs.length}` : '' }}</button>
      <button type="button" class="menu-item" :class="{ active: page === 'settings' }" @click="page = 'settings'">设置</button>
      <span v-if="page === 'home' && editDirty" class="menu-dirty" title="有未保存修改">●</span>
    </nav>

    <div v-if="page === 'view'" class="tabbar" style="--wails-draggable: no-drag">
      <template v-if="viewTabs.length">
        <div
          v-for="t in viewTabs"
          :key="t.doc.id"
          class="tab"
          :class="{ active: t.doc.id === activeViewId }"
          :title="t.doc.title"
          @click="selectViewTab(t.doc.id)"
        >
          <span class="tab-title">{{ t.doc.title }}</span>
          <button
            type="button"
            class="tab-close"
            title="关闭"
            @click="closeViewTab(t.doc.id, $event)"
          >×</button>
        </div>
      </template>
      <div v-else class="tab active">
        <span class="tab-title">阅读</span>
      </div>
    </div>

    <main class="main">
      <div v-if="page === 'home'" class="panel panel-edit">
        <div class="search-bar edit-toolbar" @click.stop>
          <div class="title-combo edit-title-inbar">
            <input
              v-model="title"
              list="ok-recent-titles"
              :placeholder="editDirty ? '标题 * · 回车打开' : '标题 · 回车打开'"
              @focus="loadRecentTitles"
              @keydown.enter.prevent="refreshEdit"
            />
            <button
              type="button"
              class="btn title-drop"
              title="最近常用标题"
              @click="showTitleMenu = !showTitleMenu; loadRecentTitles()"
            >▼</button>
            <ul v-if="showTitleMenu" class="title-menu">
              <li v-if="!recentTitles.length" class="muted empty">暂无历史标题</li>
              <li
                v-for="t in recentTitles"
                :key="t"
                :class="{ on: t === title }"
                @click="pickEditTitle(t)"
              >{{ t }}</li>
            </ul>
            <datalist id="ok-recent-titles">
              <option v-for="t in recentTitles" :key="'dl-' + t" :value="t" />
            </datalist>
          </div>
          <button type="button" class="btn" :disabled="refreshing" title="打开" @click="refreshEdit">{{ refreshing ? '…' : '打开' }}</button>
          <button type="button" class="btn primary" title="保存" @click="doSave">保存</button>
          <button type="button" class="btn danger-btn" title="删除所选" @click="deleteSelection">删除</button>
          <button type="button" class="btn primary" title="导入" @click="doImport">导入</button>
          <button type="button" class="btn" title="标代码" @click="markSelCode">标代码</button>
          <button type="button" class="btn" title="插分割线" @click="insertDividerAtCursor">插线</button>
          <div class="title-combo divider-combo">
            <button type="button" class="btn" title="更多" @click="showDividerMenu = !showDividerMenu">更多▼</button>
            <ul v-if="showDividerMenu" class="title-menu divider-menu">
              <li @click="doCreateTitleOnly(); showDividerMenu = false">建标题</li>
              <li @click="unmarkSelCode(); showDividerMenu = false">消围栏</li>
              <li
                v-for="d in DIVIDER_OPTS"
                :key="d.id"
                :class="{ on: dividerStyle === d.id }"
                @click="dividerStyle = d.id"
              >线·{{ d.label }}</li>
              <li class="menu-sep" @click.stop>
                <label class="radio"><input type="checkbox" v-model="dividerWithTs" /> 分割线含时间</label>
              </li>
              <li class="menu-sep" @click.stop>
                <label class="radio"><input type="radio" value="auto" v-model="importKind" /> 自动</label>
                <label class="radio"><input type="radio" value="text" v-model="importKind" /> 文本</label>
                <label class="radio"><input type="radio" value="code" v-model="importKind" /> 代码</label>
              </li>
              <li class="menu-sep" @click.stop>
                <label class="radio"><input type="checkbox" v-model="cfg.reverse_append" /> 倒序</label>
              </li>
              <li @click="doMark(1); showDividerMenu = false">★</li>
              <li @click="doMark(2); showDividerMenu = false">★★</li>
              <li @click="doMark(3); showDividerMenu = false">★★★</li>
              <li @click="fillFromClip(); showDividerMenu = false">剪贴板填入</li>
              <li @click="saveClip(); showDividerMenu = false">存剪贴板</li>
              <li @click="doDeleteDocument(); showDividerMenu = false">删文档</li>
            </ul>
          </div>
        </div>
        <textarea
          ref="contentEl"
          v-model="content"
          class="edit-area"
          placeholder="粘贴内容；选中后可标代码 / 删除 / 插线"
          spellcheck="false"
        />
      </div>

      <div v-else-if="page === 'search'" class="panel">
        <div class="search-bar">
          <input
            v-model="searchQ"
            :placeholder="searchScope === 'hybrid' ? '混合/向量：标题+正文' : '仅搜标题，回车'"
            @keyup.enter="runSearch('title')"
          />
          <button
            type="button"
            class="btn"
            :disabled="searchLoading"
            title="按当前关键词重新搜索"
            @click="refreshSearch"
          >
            {{ searchLoading ? '…' : '刷新' }}
          </button>
          <button
            type="button"
            class="btn primary"
            :class="{ on: searchScope === 'title' }"
            :disabled="searchLoading"
            @click="runSearch('title')"
          >
            {{ searchLoading && searchScope === 'title' ? '…' : '搜索' }}
          </button>
          <button
            type="button"
            class="btn"
            :class="{ on: searchScope === 'hybrid' }"
            :disabled="searchLoading"
            title="本地向量相似度（标题+正文）"
            @click="runSearch('hybrid')"
          >
            {{ searchLoading && searchScope === 'hybrid' ? '…' : '混合搜索' }}
          </button>
        </div>
        <ul class="hits">
          <li v-for="h in searchHits" :key="h.id" @click="openHit(h)">
            <strong>{{ h.title }}</strong>
            <span class="muted">{{ h.type }}</span>
          </li>
          <li v-if="!searchHits.length && searchQ" class="muted empty">无结果</li>
        </ul>
      </div>

      <div v-else-if="page === 'view'" class="panel view-panel">
        <div class="view-head">
          <div class="title-combo view-title-combo" @click.stop>
            <button
              type="button"
              class="btn primary"
              title="最近常用标题（无需搜索）"
              @click="showViewTitleMenu = !showViewTitleMenu; loadRecentTitles()"
            >历史▼</button>
            <ul v-if="showViewTitleMenu" class="title-menu">
              <li v-if="!recentTitles.length" class="muted empty">暂无历史标题</li>
              <li
                v-for="t in recentTitles"
                :key="'v-' + t"
                :class="{ on: !!(viewDoc && t === viewDoc.title) }"
                @click="pickViewTitle(t)"
              >{{ t }}</li>
            </ul>
          </div>
          <template v-if="viewDoc">
            <span class="muted">{{ viewDoc.type }}</span>
            <button type="button" class="btn" :disabled="refreshing" title="从服务器重新载入" @click="refreshView">
              {{ refreshing ? '…' : '刷新' }}
            </button>
            <button type="button" class="btn primary" @click="goEditFromView">去编辑</button>
            <button
              type="button"
              class="btn"
              :class="{ on: !viewChronological }"
              title="新内容在上（存储倒序）"
              @click="viewChronological = false"
            >倒序</button>
            <button
              type="button"
              class="btn"
              :class="{ on: viewChronological }"
              title="旧内容在上"
              @click="viewChronological = true"
            >正序</button>
          </template>
        </div>
        <div v-if="!viewDoc" class="view-empty">
          <p class="muted">点标题直接打开（无需搜索）：</p>
          <ul class="history-list">
            <li v-if="!recentTitles.length" class="muted empty">暂无历史，请先在编辑页保存文档</li>
            <li v-for="t in recentTitles" :key="'he-' + t" @click="pickViewTitle(t)">{{ t }}</li>
          </ul>
        </div>
        <template v-else>
          <p v-if="viewHighlight" class="hl-hint">高亮：<mark class="ok-hl">{{ viewHighlight }}</mark></p>
          <div ref="viewBodyEl" class="view-body" v-html="highlightedHtml" />
          <div class="append-box">
            <div class="append-bar">
              <span class="opt-lab">追加新内容</span>
              <label class="radio"><input type="radio" value="auto" v-model="appendKind" /> 自动</label>
              <label class="radio"><input type="radio" value="text" v-model="appendKind" /> 文本</label>
              <label class="radio"><input type="radio" value="code" v-model="appendKind" /> 代码</label>
              <label class="radio"><input type="checkbox" v-model="cfg.reverse_append" /> 倒序置顶</label>
              <button type="button" class="btn" @click="fillAppendFromClip">剪贴板</button>
              <button type="button" class="btn primary" :disabled="appendSaving" @click="doAppendFromView">
                {{ appendSaving ? '…' : '追加保存' }}
              </button>
            </div>
            <textarea
              v-model="appendText"
              rows="3"
              placeholder="与 Web 编辑相同：分割线隔开；倒序则新内容在上"
            />
          </div>
        </template>
      </div>

      <div v-else class="panel settings-panel">
        <div class="field">
          <label>Server URL</label>
          <input v-model="cfg.server_url" />
        </div>
        <div class="field">
          <label>API Key</label>
          <input v-model="cfg.api_key" type="password" />
        </div>
        <div class="field">
          <label>背景</label>
          <div class="theme-row">
            <button type="button" class="btn" :class="{ on: cfg.ui_theme === 'system' }" @click="setTheme('system')">跟随系统</button>
            <button type="button" class="btn" :class="{ on: cfg.ui_theme === 'white' }" @click="setTheme('white')">白</button>
            <button type="button" class="btn" :class="{ on: cfg.ui_theme === 'black' }" @click="setTheme('black')">黑</button>
            <button type="button" class="btn" :class="{ on: cfg.ui_theme === 'orange' }" @click="setTheme('orange')">橙</button>
            <button type="button" class="btn" :class="{ on: cfg.ui_theme === 'pink' }" @click="setTheme('pink')">粉</button>
          </div>
        </div>
        <div class="opts">
          <label class="radio"><input type="checkbox" v-model="cfg.glass_enabled" /> 透明玻璃</label>
          <label class="radio"><input type="checkbox" v-model="cfg.glass_blur" :disabled="!cfg.glass_enabled" /> 毛玻璃</label>
        </div>
        <div class="field">
          <label>透明度 {{ cfg.opacity }}%</label>
          <input type="range" min="30" max="100" v-model.number="cfg.opacity" :disabled="!cfg.glass_enabled" />
        </div>
        <div class="actions">
          <button type="button" class="btn primary" @click="saveSettings">保存</button>
          <button type="button" class="btn" @click="testConn">测试连接</button>
          <button type="button" class="btn danger" @click="quitApp">退出应用</button>
        </div>
        <p v-if="caps" class="muted caps">{{ caps.notes }}</p>
      </div>
    </main>

    <footer class="statusbar">
      <span class="dot" :class="{ ok: !status.includes('失败') && !status.includes('错误') }" />
      <span class="status-text">{{ status || '就绪' }}</span>
      <span class="status-right">{{ portrait ? '竖向' : '横铺' }}</span>
    </footer>
  </div>
</template>

<style>
:root {
  font-family: "Segoe UI", "Microsoft YaHei UI", "PingFang SC", sans-serif;
  color: #1f2328;
  --ok-opacity: 0.82;
  --ok-blur: 18px;
  --shell-bg: 255, 255, 255;
  --fg: #1f2328;
  --muted: #656d76;
  --bar: rgba(245, 248, 252, 0.72);
  --bar-border: rgba(208, 215, 222, 0.65);
  --panel: rgba(255, 255, 255, 0.55);
  --input-bg: rgba(255, 255, 255, 0.82);
  --accent: #1677ff;
  --danger: #e81123;
}
* { box-sizing: border-box; }
html, body {
  margin: 0;
  background: transparent;
  height: 100%;
  overflow: hidden;
}
.shell {
  display: flex;
  flex-direction: column;
  height: 100vh;
  color: var(--fg);
  background: rgba(var(--shell-bg), var(--ok-opacity));
  border: 1px solid rgba(0, 0, 0, 0.1);
  overflow: hidden;
}
.shell.theme-white { --shell-bg: 255, 255, 255; --fg: #1f2328; --muted: #656d76; --bar: rgba(248, 249, 251, 0.9); --panel: rgba(255, 255, 255, 0.7); --input-bg: #fff; }
.shell.theme-black { --shell-bg: 32, 36, 40; --fg: #e6edf3; --muted: #9aa4af; --bar: rgba(45, 50, 56, 0.92); --bar-border: rgba(80, 88, 98, 0.7); --panel: rgba(40, 44, 50, 0.7); --input-bg: rgba(28, 31, 35, 0.9); --accent: #58a6ff; }
.shell.theme-orange { --shell-bg: 255, 244, 230; --fg: #3d2914; --muted: #8a6a4a; --bar: rgba(255, 236, 214, 0.92); --bar-border: rgba(230, 190, 140, 0.7); --panel: rgba(255, 248, 238, 0.75); --input-bg: #fff8f0; --accent: #d97706; }
.shell.theme-pink { --shell-bg: 255, 240, 245; --fg: #3d2430; --muted: #9a6b7c; --bar: rgba(255, 230, 238, 0.92); --bar-border: rgba(230, 170, 190, 0.65); --panel: rgba(255, 246, 250, 0.75); --input-bg: #fff7fa; --accent: #db7093; }
.shell.glass {
  backdrop-filter: blur(var(--ok-blur));
  -webkit-backdrop-filter: blur(var(--ok-blur));
  border: 1px solid rgba(255, 255, 255, 0.38);
  box-shadow: 0 8px 32px rgba(15, 23, 42, 0.14);
  border-radius: 8px;
}
.shell.portrait { /* 竖向仅改窗口尺寸，工具栏仍置顶以留出内容宽 */ }

/* —— 标题栏（更紧凑，腾出内容区） —— */
.titlebar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 22px;
  padding: 0 2px 0 6px;
  background: var(--bar);
  border-bottom: 1px solid var(--bar-border);
  user-select: none;
  flex-shrink: 0;
}
.shell.glass .titlebar,
.shell.glass .menubar,
.shell.glass .tabbar,
.shell.glass .statusbar {
  background: rgba(var(--shell-bg), 0.42);
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
}
.title-left {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
.logo {
  width: 14px;
  height: 14px;
  border-radius: 2px;
  background: linear-gradient(145deg, #3b9cff, #0969da);
  color: #fff;
  font-size: 8px;
  font-weight: 700;
  display: grid;
  place-items: center;
  flex-shrink: 0;
}
.app-name {
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.01em;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.win-btns { display: flex; align-items: stretch; height: 100%; }
.win-btn {
  min-width: 22px;
  height: 100%;
  border: none;
  background: transparent;
  color: var(--fg);
  font-size: 10px;
  line-height: 1;
  padding: 0 5px;
  cursor: pointer;
}
.win-btn:hover { background: rgba(0, 0, 0, 0.06); }
.shell.theme-black .win-btn:hover { background: rgba(255, 255, 255, 0.08); }
.win-btn.on { color: var(--accent); font-weight: 600; }
.win-btn.theme-chip.on { outline: 1px solid var(--accent); outline-offset: -2px; }
.win-btn:last-child:hover { background: var(--danger); color: #fff; }

/* —— 菜单栏 —— */
.menubar {
  display: flex;
  align-items: center;
  gap: 0;
  height: 20px;
  padding: 0 2px;
  background: var(--bar);
  border-bottom: 1px solid var(--bar-border);
  flex-shrink: 0;
}
.shell.glass .menubar { border-bottom-color: rgba(255, 255, 255, 0.25); }
.menu-item {
  border: none;
  background: transparent;
  font-size: 10px;
  padding: 1px 7px;
  height: 16px;
  line-height: 14px;
  cursor: pointer;
  color: var(--fg);
  border-radius: 2px;
}
.menu-item:hover { background: rgba(0, 0, 0, 0.06); }
.shell.theme-black .menu-item:hover { background: rgba(255, 255, 255, 0.08); }
.menu-item.active { color: var(--accent); font-weight: 600; }
.menu-item:disabled { opacity: 0.4; cursor: not-allowed; }
.menu-item.menu-new {
  color: var(--accent);
  font-weight: 600;
  margin-right: 4px;
  border-right: 1px solid var(--bar-border);
  border-radius: 0;
  padding-right: 8px;
}
.menu-dirty {
  margin-left: 4px;
  color: #d97706;
  font-size: 10px;
  line-height: 1;
}

/* —— 页签条 —— */
.tabbar {
  display: flex;
  align-items: flex-end;
  gap: 2px;
  height: 20px;
  padding: 0 4px;
  background: var(--bar);
  border-bottom: 1px solid var(--bar-border);
  flex-shrink: 0;
  overflow-x: auto;
  overflow-y: hidden;
}
.tab {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  max-width: 120px;
  min-width: 56px;
  height: 18px;
  padding: 0 6px;
  font-size: 10px;
  background: rgba(0, 0, 0, 0.06);
  border: 1px solid var(--bar-border);
  border-bottom: none;
  border-radius: 3px 3px 0 0;
  color: var(--muted);
  cursor: pointer;
  flex-shrink: 1;
}
.tab:hover { color: var(--fg); }
.tab.active {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
  flex-shrink: 0;
}
.tab-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tab-close {
  width: 14px;
  height: 14px;
  border: none;
  border-radius: 2px;
  background: #c42b2b;
  color: #fff;
  font-size: 10px;
  line-height: 14px;
  padding: 0;
  cursor: pointer;
  flex-shrink: 0;
}
.tab-close:hover { background: #a52020; }

/* —— 内容区 —— */
.main {
  flex: 1;
  min-height: 0;
  padding: 4px 6px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  background: var(--panel);
}
.shell.glass .main {
  background: rgba(var(--shell-bg), 0.28);
}
.theme-row {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.panel {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
  overflow: hidden;
}
.panel-edit {
  gap: 4px;
}
.edit-toolbar {
  flex-wrap: nowrap;
  align-items: stretch;
}
.edit-title-inbar {
  flex: 1;
  min-width: 0;
  display: flex;
}
.edit-title-inbar input {
  flex: 1;
  min-width: 0;
  height: auto;
}
.edit-toolbar .btn {
  flex-shrink: 0;
}
.edit-toolbar .divider-combo {
  flex-shrink: 0;
}
.panel-edit > .edit-area {
  flex: 1;
  min-height: 0;
  width: 100%;
  border: 1px solid var(--bar-border);
  border-radius: 3px;
  padding: 4px 6px;
  font-size: 12px;
  line-height: 1.45;
  color: var(--fg);
  background: var(--input-bg);
  outline: none;
  resize: none;
  font-family: "Cascadia Mono", "Consolas", "Microsoft YaHei UI", monospace;
  white-space: pre-wrap;
  tab-size: 4;
  overflow-wrap: break-word;
}
.panel-edit > .edit-area:focus {
  border-color: var(--accent);
}
.field {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex-shrink: 0;
}
.field.grow {
  flex: 1;
  min-height: 0;
}
.field label {
  font-size: 10px;
  color: var(--muted);
}
.field input,
.field textarea,
.search-bar input,
.append-box textarea {
  width: 100%;
  border: 1px solid var(--bar-border);
  border-radius: 3px;
  padding: 3px 5px;
  font-size: 11px;
  color: var(--fg);
  background: var(--input-bg);
  outline: none;
}
.field input:focus,
.field textarea:focus,
.search-bar input:focus {
  border-color: var(--accent);
}
.field textarea {
  flex: 1;
  min-height: 80px;
  resize: none;
  font-family: "Cascadia Mono", "Consolas", "Microsoft YaHei UI", monospace;
  line-height: 1.5;
}
.field textarea.edit-area {
  white-space: pre-wrap;
  tab-size: 4;
  overflow-wrap: break-word;
}
.field input[type="range"] { padding: 0; height: 18px; }
.title-combo {
  position: relative;
  display: flex;
  gap: 4px;
  align-items: stretch;
}
.title-combo input { flex: 1; min-width: 0; }
.title-drop {
  flex-shrink: 0;
  min-width: 28px;
  padding: 0 6px !important;
}
.title-menu {
  position: absolute;
  left: 0;
  right: 0;
  top: 100%;
  z-index: 40;
  margin: 2px 0 0;
  padding: 2px 0;
  list-style: none;
  max-height: 220px;
  overflow: auto;
  background: var(--input-bg);
  border: 1px solid var(--bar-border);
  border-radius: 4px;
  box-shadow: 0 6px 18px rgba(0, 0, 0, 0.18);
}
.title-menu li {
  padding: 4px 8px;
  font-size: 11px;
  cursor: pointer;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.title-menu li:hover,
.title-menu li.on {
  background: rgba(22, 119, 255, 0.12);
  color: var(--accent);
}
.view-title-combo {
  display: inline-flex;
  width: auto;
}
.view-title-combo .title-menu {
  left: 0;
  right: auto;
  min-width: 180px;
  max-width: 280px;
}
.opts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 3px 6px;
  font-size: 10px;
  flex-shrink: 0;
  color: var(--fg);
}
.opt-lab { color: var(--muted); margin-left: 2px; }
.radio {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  cursor: pointer;
}
.radio input { width: auto; margin: 0; }
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  flex-shrink: 0;
}
.btn.danger-btn {
  color: #fff;
  background: #c42b2b;
  border-color: #a52020;
}
.btn.danger-btn:hover { background: #a52020; }
.opts .btn {
  height: 18px;
  padding: 0 5px;
  font-size: 10px;
}
.btn {
  border: 1px solid var(--bar-border);
  background: var(--input-bg);
  border-radius: 2px;
  padding: 2px 6px;
  font-size: 10px;
  line-height: 1.25;
  cursor: pointer;
  color: var(--fg);
}
.btn:hover { filter: brightness(0.97); }
.btn.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}
.btn.primary:hover { filter: brightness(0.95); }
.btn.on {
  border-color: var(--accent);
  color: var(--accent);
  font-weight: 600;
}
.btn.primary.on { color: #fff; }
.btn.danger { color: var(--danger); }
.btn:disabled { opacity: 0.45; cursor: not-allowed; }

.search-bar { display: flex; gap: 4px; flex-shrink: 0; }
.search-bar input { flex: 1; }
.hits {
  list-style: none;
  padding: 0;
  margin: 0;
  overflow: auto;
  flex: 1;
  min-height: 0;
  border: 1px solid #eaeef2;
  border-radius: 3px;
}
.hits li {
  padding: 5px 8px;
  cursor: pointer;
  display: flex;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
  border-bottom: 1px solid #f0f3f6;
}
.hits li:hover { background: rgba(22, 119, 255, 0.06); }
.hits li.empty { cursor: default; }
.muted { color: var(--muted); font-size: 10px; }
.empty { padding: 12px 8px; }
.caps { margin: 0; line-height: 1.4; }

.view-panel { min-height: 0; }
.view-head {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  align-items: center;
  flex-shrink: 0;
}
.hl-hint { margin: 0; font-size: 10px; color: var(--muted); flex-shrink: 0; }
.view-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 6px 8px;
  background: var(--input-bg);
  border: 1px solid var(--bar-border);
  border-radius: 4px;
  line-height: 1.55;
  font-size: 11px;
  color: var(--fg);
}
.view-body .ok-plain {
  word-break: break-word;
  margin: 0 0 0.35em;
  white-space: pre-wrap;
  tab-size: 4;
}
.view-empty {
  flex: 1;
  overflow: auto;
  padding: 8px;
}
.view-empty p { margin: 0 0 8px; }
.history-list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.history-list li {
  padding: 6px 8px;
  font-size: 12px;
  border-bottom: 1px solid var(--bar-border);
  cursor: pointer;
}
.history-list li:hover {
  background: rgba(22, 119, 255, 0.1);
  color: var(--accent);
}
.divider-combo { display: inline-flex; width: auto; }
.divider-menu { min-width: 140px; left: 0; right: auto; }
.divider-menu .menu-sep {
  border-top: 1px solid var(--bar-border);
  padding: 4px 8px;
  cursor: default;
}
.divider-menu .menu-sep:hover { background: transparent; color: inherit; }
.view-body .ok-plain code {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 0.92em;
  background: #eff1f3;
  padding: 0.1em 0.35em;
  border-radius: 3px;
}
.view-body .ok-gap { height: 0.55em; }
.ok-code {
  position: relative;
  margin: 8px 0;
  background: #1e2430;
  border-radius: 6px;
  overflow: hidden;
}
.ok-code pre {
  margin: 0;
  padding: 12px 12px 14px;
  overflow: auto;
}
.ok-code code {
  background: transparent;
  color: #e6edf3;
  padding: 0;
  white-space: pre;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 11.5px;
}
.ok-code-copy {
  position: absolute;
  top: 6px;
  right: 6px;
  z-index: 1;
  border: 1px solid #3d4450;
  background: #2b313c;
  color: #e6edf3;
  border-radius: 4px;
  padding: 1px 8px;
  font-size: 11px;
  cursor: pointer;
}
.ok-code-copy:hover { background: #3d4450; }
.append-box {
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 4px;
  padding-top: 4px;
  border-top: 1px dashed rgba(208, 215, 222, 0.8);
}
.append-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  font-size: 11px;
}
.append-box textarea {
  resize: vertical;
  min-height: 52px;
  max-height: 120px;
  font-family: inherit;
  line-height: 1.4;
}
.ok-hl {
  background: #ffb347;
  color: inherit;
  padding: 0 2px;
  border-radius: 2px;
}
.ok-hr {
  margin: 12px 0 8px;
  position: relative;
  height: 16px;
  text-align: center;
}
.ok-hr-ts {
  position: relative;
  z-index: 1;
  display: inline-block;
  background: #c6f6d5;
  padding: 1px 8px;
  font-size: 11px;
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
.ok-hr-solid::before { border-top: 1px solid #d0d7de; }
.ok-hr-dashed::before { border-top: 1px dashed #8b949e; }
.ok-hr-double::before { border-top: 3px double #57606a; }
.ok-hr-dotted::before { border-top: 2px dotted #8b949e; }
.ok-hr-wave::before { border-top: 2px dashed var(--accent); opacity: 0.75; }

/* —— 底栏 —— */
.statusbar {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 22px;
  padding: 0 8px;
  background: var(--bar);
  border-top: 1px solid var(--bar-border);
  font-size: 11px;
  color: #555;
  flex-shrink: 0;
}
.shell.glass .statusbar { border-top-color: rgba(255, 255, 255, 0.25); }
.dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #8b949e;
  flex-shrink: 0;
}
.dot.ok { background: #1a7f37; }
.status-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.status-right { color: #8b949e; flex-shrink: 0; }

/* —— 正方形悬浮窗 —— */
.float-root {
  position: fixed;
  inset: 0;
  width: 100vw;
  height: 100vh;
  display: grid;
  place-items: center;
  background: linear-gradient(145deg, #3b9cff, #0969da 72%);
  color: #fff;
  font-weight: 800;
  font-size: 14px;
  cursor: grab;
  user-select: none;
  border-radius: 8px; /* 方角圆角瓷片，非球体 */
  overflow: hidden;
  box-shadow: 0 4px 14px rgba(9, 105, 218, 0.4);
  border: 1px solid rgba(255, 255, 255, 0.35);
  -webkit-app-region: drag;
}
.float-root:active { cursor: grabbing; }
.float-root.peek {
  border-radius: 4px;
  background: #0969da;
  box-shadow: none;
  border: none;
}
.float-label {
  pointer-events: none;
  letter-spacing: 0.02em;
}
</style>
