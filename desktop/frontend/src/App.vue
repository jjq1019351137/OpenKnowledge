<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { renderViewHtml, resolveContentKind, wrapCodeBlock } from './contentFormat'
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
const importKind = ref<'auto' | 'text' | 'code'>('auto')
const markTarget = ref<'title' | 'content' | 'both'>('title')
const alwaysOnTop = ref(false)
const layout = ref<'landscape' | 'portrait'>('landscape')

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

async function doNew() {
  const res = await Desktop.CreateOrMark(title.value, content.value, markTarget.value, 0)
  status.value = res.message
}

async function doCreateTitle() {
  const t = title.value.trim()
  if (!t) {
    status.value = '请输入新标题（唯一 ID）'
    return
  }
  try {
    const res = await Desktop.CreateNewTitle(t, content.value)
    status.value = res.message
    if (res.ok) {
      // 新建成功后清空内容区，便于继续往该标题写；标题保留
      content.value = ''
    }
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

async function doMark(level: number) {
  const res = await Desktop.CreateOrMark(title.value, content.value, markTarget.value, level)
  status.value = res.message + ` · ${level}次标记(${markTarget.value})`
}

async function doImport() {
  const kind = resolveContentKind(content.value, importKind.value)
  const res = await Desktop.ImportContent(title.value, content.value, kind, cfg.reverse_append)
  const detected = importKind.value === 'auto' ? (kind === 'code' ? '·识别为代码' : '·识别为文本') : ''
  status.value = res.message + (cfg.reverse_append ? '（倒序置顶）' : '（正序追加）') + detected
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
  status.value = '已载入到编辑区，可修改后导入/保存'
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
    const detected = appendKind.value === 'auto' ? (kind === 'code' ? '·识别为代码' : '·识别为文本') : ''
    status.value = (res.message || '') + (reverse ? '（倒序置顶）' : '（正序追加）') + detected
    if (res.ok) {
      appendText.value = ''
      const doc = await Desktop.GetDocument(id)
      replaceViewTabDoc(id, doc)
      await nextTick(bindCodeCopy)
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

async function refreshEdit() {
  const t = title.value.trim()
  if (!t) {
    status.value = '请先填写标题再刷新'
    return
  }
  refreshing.value = true
  try {
    const doc = await Desktop.GetDocumentByTitle(t)
    title.value = doc.title || t
    content.value = doc.content || ''
    status.value = '编辑区已从服务器刷新'
  } catch (e: any) {
    status.value = e?.message || String(e)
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
      <button type="button" class="menu-item" :class="{ active: page === 'home' }" @click="page = 'home'">编辑</button>
      <button type="button" class="menu-item" :class="{ active: page === 'search' }" @click="page = 'search'">搜索</button>
      <button
        type="button"
        class="menu-item"
        :class="{ active: page === 'view' }"
        :disabled="!viewTabs.length"
        @click="page = 'view'"
      >阅读{{ viewTabs.length ? ` ${viewTabs.length}` : '' }}</button>
      <button type="button" class="menu-item" :class="{ active: page === 'settings' }" @click="page = 'settings'">设置</button>
    </nav>

    <div class="tabbar" style="--wails-draggable: no-drag">
      <template v-if="page === 'view' && viewTabs.length">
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
        <span class="tab-title">{{ pageLabel }}</span>
      </div>
    </div>

    <main class="main">
      <div v-if="page === 'home'" class="panel">
        <div class="field">
          <label>标题</label>
          <input v-model="title" placeholder="唯一标题（必填）" />
        </div>
        <div class="field grow">
          <label>内容</label>
          <textarea v-model="content" placeholder="正文或代码" />
        </div>
        <div class="opts">
          <span class="opt-lab">导入</span>
          <label class="radio"><input type="radio" value="auto" v-model="importKind" /> 自动</label>
          <label class="radio"><input type="radio" value="text" v-model="importKind" /> 文本</label>
          <label class="radio"><input type="radio" value="code" v-model="importKind" /> 代码</label>
          <label class="radio"><input type="checkbox" v-model="cfg.reverse_append" /> 倒序</label>
          <span class="opt-lab">标记</span>
          <label class="radio"><input type="radio" value="title" v-model="markTarget" /> 标题</label>
          <label class="radio"><input type="radio" value="content" v-model="markTarget" /> 内容</label>
          <label class="radio"><input type="radio" value="both" v-model="markTarget" /> 两者</label>
        </div>
        <div class="actions">
          <button type="button" class="btn" :disabled="refreshing" title="按标题从服务器重新载入" @click="refreshEdit">
            {{ refreshing ? '…' : '刷新' }}
          </button>
          <button type="button" class="btn primary" @click="doCreateTitle">新建标题</button>
          <button type="button" class="btn primary" @click="doImport">导入保存</button>
          <button type="button" class="btn" @click="doNew">覆盖保存</button>
          <button type="button" class="btn" @click="doMark(1)">标记</button>
          <button type="button" class="btn" @click="doMark(2)">2次</button>
          <button type="button" class="btn" @click="doMark(3)">3次</button>
          <button type="button" class="btn" @click="fillFromClip">剪贴板填入</button>
          <button type="button" class="btn" @click="saveClip">保存剪贴板</button>
        </div>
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
        <div v-if="!viewDoc" class="muted empty">请先在搜索结果中打开一条知识。</div>
        <template v-else>
          <div class="view-head">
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
            <button type="button" class="btn" @click="page = 'search'">返回</button>
          </div>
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
  gap: 6px;
  overflow: hidden;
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
  font-family: inherit;
  line-height: 1.45;
}
.field input[type="range"] { padding: 0; height: 18px; }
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
}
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
