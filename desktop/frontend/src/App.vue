<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { renderViewHtml } from './contentFormat'
import { Desktop, type Caps, type Cfg, type DocView, type SearchHit } from './wailsjs'

const caps = ref<Caps | null>(null)
const cfg = reactive<Cfg>({
  server_url: 'http://127.0.0.1:8080',
  api_key: '',
  show_ball: true,
  layout_mode: 'landscape',
  glass_enabled: true,
  glass_blur: true,
  opacity: 82,
  reverse_append: true,
})
const status = ref('')
const page = ref<'home' | 'search' | 'view' | 'settings'>('home')
const searchQ = ref('')
const searchHits = ref<SearchHit[]>([])
const searchLoading = ref(false)
const viewDoc = ref<DocView | null>(null)
const viewHighlight = ref('')
const title = ref('')
const content = ref('')
const importKind = ref<'text' | 'code'>('text')
const markTarget = ref<'title' | 'content' | 'both'>('title')
const ballMode = ref(false)
const ballPeek = ref(false)
const layout = ref<'landscape' | 'portrait'>('landscape')

const portrait = computed(() => layout.value === 'portrait')
const glassStyle = computed(() => ({
  '--ok-opacity': String((cfg.glass_enabled ? cfg.opacity : 100) / 100),
  '--ok-blur': cfg.glass_enabled && cfg.glass_blur ? '18px' : '0px',
}))

const highlightedHtml = computed(() =>
  renderViewHtml(viewDoc.value?.content || '', viewHighlight.value),
)

let offs: Array<() => void> = []
let ballClickTimer: number | undefined
let ballDownX = 0
let ballDownY = 0
let ballMoved = false

onMounted(async () => {
  try {
    caps.value = await Desktop.GetCapabilities()
    const c = await Desktop.GetConfig()
    Object.assign(cfg, c)
    if (cfg.opacity == null) cfg.opacity = 82
    if (cfg.glass_enabled == null) cfg.glass_enabled = true
    if (cfg.glass_blur == null) cfg.glass_blur = true
    if (cfg.reverse_append == null) cfg.reverse_append = true
    layout.value = c.layout_mode === 'portrait' ? 'portrait' : 'landscape'
    ballMode.value = await Desktop.IsBallMode()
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
    window.runtime?.EventsOn('ball-mode', (on) => {
      ballMode.value = Boolean(on)
      if (!on) ballPeek.value = false
    }) || (() => {}),
  )
  offs.push(
    window.runtime?.EventsOn('ball-peek', (on) => {
      ballPeek.value = Boolean(on)
    }) || (() => {}),
  )
  offs.push(
    window.runtime?.EventsOn('clipboard-saved', (id) => {
      status.value = `已写入：${id}`
    }) || (() => {}),
  )
  offs.push(
    window.runtime?.EventsOn('appearance', (a: any) => {
      if (a?.opacity != null) cfg.opacity = Number(a.opacity)
      if (a?.glass_enabled != null) cfg.glass_enabled = Boolean(a.glass_enabled)
      if (a?.glass_blur != null) cfg.glass_blur = Boolean(a.glass_blur)
    }) || (() => {}),
  )
})

onUnmounted(() => offs.forEach((f) => f()))

watch(
  () => [cfg.glass_enabled, cfg.glass_blur, cfg.opacity],
  async () => {
    if (ballMode.value) return
    try {
      await Desktop.SaveConfig({ ...cfg, layout_mode: layout.value })
    } catch {
      /* ignore */
    }
  },
)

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

async function toggleBall() {
  try {
    await Desktop.ToggleBallMode()
    ballMode.value = await Desktop.IsBallMode()
  } catch (e: any) {
    status.value = e?.message || String(e)
  }
}

function onBallPointerDown(e: PointerEvent) {
  ballDownX = e.screenX
  ballDownY = e.screenY
  ballMoved = false
}

function onBallPointerMove(e: PointerEvent) {
  if (Math.abs(e.screenX - ballDownX) > 4 || Math.abs(e.screenY - ballDownY) > 4) {
    ballMoved = true
  }
}

async function onBallClick() {
  // Native --wails-draggable often fires click after drop; ignore if we moved.
  if (ballMoved) {
    ballMoved = false
    return
  }
  if (ballClickTimer) {
    window.clearTimeout(ballClickTimer)
    ballClickTimer = undefined
  }
  ballClickTimer = window.setTimeout(async () => {
    if (ballPeek.value) {
      await Desktop.ExpandBall()
      return
    }
    await Desktop.ExitBallMode()
    ballMode.value = false
  }, 220)
}

async function doNew() {
  const res = await Desktop.CreateOrMark(title.value, content.value, markTarget.value, 0)
  status.value = res.message
}

async function doMark(level: number) {
  const res = await Desktop.CreateOrMark(title.value, content.value, markTarget.value, level)
  status.value = res.message + ` · ${level}次标记(${markTarget.value})`
}

async function doImport() {
  const res = await Desktop.ImportContent(title.value, content.value, importKind.value, cfg.reverse_append)
  status.value = res.message + (cfg.reverse_append ? '（倒序置顶）' : '（正序追加）')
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

async function runSearch() {
  searchLoading.value = true
  try {
    searchHits.value = await Desktop.SearchDocuments(searchQ.value)
    status.value = `找到 ${searchHits.value.length} 条`
  } catch (e: any) {
    status.value = e?.message || String(e)
  } finally {
    searchLoading.value = false
  }
}

async function openHit(h: SearchHit) {
  try {
    viewDoc.value = await Desktop.GetDocument(h.id)
    viewHighlight.value = searchQ.value.trim()
    page.value = 'view'
    status.value = ''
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
</script>

<template>
  <!-- 悬浮球：整块可拖动（--wails-draggable）；DisableResize 避免边缘缩放抢走拖动 -->
  <div
    v-if="ballMode"
    class="ball-root"
    :class="{ peek: ballPeek }"
    style="--wails-draggable: drag"
    title="拖动移动；单击展开主窗口"
    @pointerdown="onBallPointerDown"
    @pointermove="onBallPointerMove"
    @pointerup="onBallPointerMove"
    @click="onBallClick"
  >
    <span v-if="!ballPeek" class="ball-label" style="--wails-draggable: drag">OK</span>
  </div>

  <div v-else class="shell" :class="{ portrait, glass: cfg.glass_enabled }" :style="glassStyle">
    <aside class="toolbar" :class="{ vertical: portrait }" style="--wails-draggable: drag">
      <div class="brand" style="--wails-draggable: drag">OpenKnowledge</div>
      <button style="--wails-draggable: no-drag" :class="{ active: page === 'home' }" @click="page = 'home'">编辑</button>
      <button style="--wails-draggable: no-drag" :class="{ active: page === 'search' }" @click="page = 'search'">搜索</button>
      <button style="--wails-draggable: no-drag" :class="{ active: page === 'view' }" @click="page = 'view'" :disabled="!viewDoc">阅读</button>
      <button style="--wails-draggable: no-drag" :class="{ active: page === 'settings' }" @click="page = 'settings'">设置</button>
      <div class="spacer" style="--wails-draggable: drag" />
      <button style="--wails-draggable: no-drag" @click="setLayout('landscape')" :class="{ active: !portrait }">横铺</button>
      <button style="--wails-draggable: no-drag" @click="setLayout('portrait')" :class="{ active: portrait }">竖向</button>
      <button style="--wails-draggable: no-drag" class="primary" @click="toggleBall">悬浮球</button>
      <button style="--wails-draggable: no-drag" @click="Desktop.HideWindow()">隐藏</button>
    </aside>

    <main class="main">
      <div v-if="page === 'home'" class="card">
        <h3>收集与导入</h3>
        <p class="muted">标题唯一；导入可选文本/代码，倒序则新内容置顶并用分割线隔开。</p>
        <label class="muted">标题（唯一）</label>
        <input v-model="title" placeholder="必填" />
        <label class="muted">内容</label>
        <textarea v-model="content" rows="6" placeholder="正文或代码" />
        <div class="row wrap">
          <span class="muted">导入形式</span>
          <label><input type="radio" value="text" v-model="importKind" /> 文本</label>
          <label><input type="radio" value="code" v-model="importKind" /> 代码</label>
          <label class="chk">
            <input type="checkbox" v-model="cfg.reverse_append" /> 倒序（新内容在上）
          </label>
        </div>
        <div class="row wrap">
          <span class="muted">标记对象</span>
          <label><input type="radio" value="title" v-model="markTarget" /> 标题</label>
          <label><input type="radio" value="content" v-model="markTarget" /> 内容</label>
          <label><input type="radio" value="both" v-model="markTarget" /> 两者</label>
        </div>
        <div class="row wrap actions">
          <button class="primary" @click="doImport">导入保存</button>
          <button @click="doNew">新建/覆盖</button>
          <button @click="doMark(1)">标记</button>
          <button @click="doMark(2)">2次标记</button>
          <button @click="doMark(3)">3次标记</button>
          <button @click="fillFromClip">剪贴板填入</button>
          <button @click="saveClip">保存剪贴板</button>
        </div>
      </div>

      <div v-else-if="page === 'search'" class="card">
        <h3>搜索</h3>
        <div class="search-bar">
          <input v-model="searchQ" placeholder="关键词，回车搜索" @keyup.enter="runSearch" />
          <button class="primary" :disabled="searchLoading" @click="runSearch">
            {{ searchLoading ? '…' : '搜索' }}
          </button>
        </div>
        <ul class="hits">
          <li v-for="h in searchHits" :key="h.id" @click="openHit(h)">
            <strong>{{ h.title }}</strong>
            <span class="muted">{{ h.type }}</span>
          </li>
          <li v-if="!searchHits.length && searchQ" class="muted">无结果（点击标题打开阅读）</li>
        </ul>
      </div>

      <div v-else-if="page === 'view'" class="card">
        <div v-if="!viewDoc" class="muted">请先在搜索结果中打开一条知识。</div>
        <template v-else>
          <div class="view-head">
            <h3 style="margin: 0; flex: 1">{{ viewDoc.title }}</h3>
            <span class="muted">{{ viewDoc.type }}</span>
            <button class="primary" @click="goEditFromView">去编辑</button>
            <button @click="page = 'search'">返回搜索</button>
          </div>
          <p v-if="viewHighlight" class="muted">高亮：<mark class="ok-hl">{{ viewHighlight }}</mark></p>
          <div class="view-body" v-html="highlightedHtml" />
        </template>
      </div>

      <div v-else class="card">
        <h3>连接与外观</h3>
        <label class="muted">Server URL</label>
        <input v-model="cfg.server_url" />
        <label class="muted">API Key</label>
        <input v-model="cfg.api_key" type="password" />

        <label class="muted">玻璃态</label>
        <div class="row wrap">
          <label class="chk"><input type="checkbox" v-model="cfg.glass_enabled" /> 透明玻璃框</label>
          <label class="chk"><input type="checkbox" v-model="cfg.glass_blur" :disabled="!cfg.glass_enabled" /> 毛玻璃模糊</label>
        </div>
        <label class="muted">透明度 {{ cfg.opacity }}%</label>
        <input type="range" min="30" max="100" v-model.number="cfg.opacity" :disabled="!cfg.glass_enabled" />

        <div class="row" style="margin-top: 10px">
          <button class="primary" @click="saveSettings">保存</button>
          <button @click="testConn">测试连接</button>
        </div>
        <div v-if="caps" class="muted caps">{{ caps.notes }}</div>
      </div>

      <p v-if="status" class="result">{{ status }}</p>
    </main>
  </div>
</template>

<style>
:root {
  font-family: "Segoe UI", "PingFang SC", sans-serif;
  color: #1f2328;
  --ok-opacity: 0.82;
  --ok-blur: 18px;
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
  min-height: 100vh;
  background: rgba(255, 255, 255, var(--ok-opacity));
}
.shell.glass {
  backdrop-filter: blur(var(--ok-blur));
  -webkit-backdrop-filter: blur(var(--ok-blur));
  border: 1px solid rgba(255, 255, 255, 0.35);
  box-shadow: 0 8px 32px rgba(15, 23, 42, 0.12);
}
.shell.portrait { flex-direction: row; }
.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
  padding: 10px 12px;
  background: rgba(255, 255, 255, 0.55);
  border-bottom: 1px solid rgba(208, 215, 222, 0.7);
}
.toolbar.vertical {
  flex-direction: column;
  align-items: stretch;
  width: 112px;
  border-bottom: none;
  border-right: 1px solid rgba(208, 215, 222, 0.7);
  min-height: 100vh;
}
.toolbar .brand { font-weight: 700; margin-right: 8px; }
.toolbar.vertical .brand { margin: 0 0 8px; font-size: 13px; }
.toolbar .spacer { flex: 1; }
.toolbar.vertical .spacer { min-height: 12px; }
.toolbar button {
  border: 1px solid rgba(208, 215, 222, 0.9);
  background: rgba(255, 255, 255, 0.75);
  border-radius: 6px;
  padding: 6px 10px;
  cursor: pointer;
}
.toolbar button:disabled { opacity: 0.45; cursor: not-allowed; }
.toolbar button.active, .toolbar button.primary {
  background: #0969da;
  color: #fff;
  border-color: #0969da;
}
.main { flex: 1; padding: 12px; overflow: auto; }
.card {
  background: rgba(255, 255, 255, 0.72);
  border: 1px solid rgba(208, 215, 222, 0.75);
  border-radius: 12px;
  padding: 14px;
  backdrop-filter: blur(8px);
}
.card h3 { margin: 0 0 8px; }
.muted { color: #656d76; font-size: 13px; }
label.muted { display: block; margin: 8px 0 4px; }
input, textarea {
  width: 100%;
  border: 1px solid rgba(208, 215, 222, 0.95);
  border-radius: 6px;
  padding: 8px 10px;
  margin-bottom: 6px;
  background: rgba(255, 255, 255, 0.85);
}
input[type="range"] { padding: 0; }
.row { display: flex; gap: 8px; align-items: center; }
.wrap { flex-wrap: wrap; }
.chk { font-size: 13px; display: inline-flex; align-items: center; gap: 4px; }
.actions { margin-top: 10px; }
.actions button, .search-bar button, .view-head button {
  border: 1px solid #d0d7de;
  background: rgba(255, 255, 255, 0.9);
  border-radius: 6px;
  padding: 8px 12px;
  cursor: pointer;
}
.actions button.primary, .search-bar button.primary, .view-head button.primary {
  background: #0969da;
  color: #fff;
  border-color: #0969da;
}
.search-bar { display: flex; gap: 8px; }
.search-bar input { flex: 1; margin-bottom: 0; }
.hits { list-style: none; padding: 0; margin: 10px 0 0; }
.hits li {
  padding: 8px 10px;
  border-radius: 8px;
  cursor: pointer;
  display: flex;
  justify-content: space-between;
  gap: 8px;
}
.hits li:hover { background: rgba(9, 105, 218, 0.08); }
.view-head {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  margin-bottom: 10px;
}
.view-body {
  max-height: 52vh;
  overflow: auto;
  padding: 10px 12px;
  background: rgba(246, 248, 250, 0.9);
  border-radius: 8px;
  line-height: 1.65;
  font-size: 13px;
  color: #1f2328;
}
.view-body .ok-plain {
  white-space: pre-wrap;
  word-break: break-word;
  margin: 0;
}
.view-body .ok-gap {
  height: 0.55em;
}
.ok-hl {
  background: #ffb347;
  color: inherit;
  padding: 0 2px;
  border-radius: 2px;
}
.ok-hr {
  margin: 14px 0 10px;
  position: relative;
  height: 18px;
  text-align: center;
}
.ok-hr-ts {
  position: relative;
  z-index: 1;
  display: inline-block;
  background: rgba(246, 248, 250, 0.95);
  padding: 0 10px;
  font-size: 12px;
  color: #656d76;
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
.ok-hr-wave::before { border-top: 2px dashed #0969da; opacity: 0.75; }
.result {
  margin-top: 10px;
  padding: 8px 10px;
  background: rgba(221, 244, 255, 0.9);
  border-radius: 6px;
  font-size: 13px;
}
.caps { margin-top: 10px; }
.ball-root {
  position: fixed;
  inset: 0;
  width: 100vw;
  height: 100vh;
  display: grid;
  place-items: center;
  background: radial-gradient(circle at 35% 30%, #5eb0ff, #0969da 70%);
  color: #fff;
  font-weight: 800;
  font-size: 16px;
  cursor: grab;
  user-select: none;
  border-radius: 50%;
  overflow: hidden;
  box-shadow: 0 4px 16px rgba(9, 105, 218, 0.45);
  -webkit-app-region: drag; /* some WebView2 builds honor this too */
}
.ball-root:active { cursor: grabbing; }
.ball-root.peek {
  border-radius: 6px;
  background: #0969da;
  box-shadow: none;
}
.ball-label {
  pointer-events: none;
  letter-spacing: 0.02em;
}
</style>
