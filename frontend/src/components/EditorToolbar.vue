<script setup lang="ts">
import { ref } from 'vue'
import { DIVIDER_STYLES, makeDivider, wrapCodeBlock, type DividerStyle } from '@/lib/contentFormat'

const props = defineProps<{
  getSelection: () => { start: number; end: number; value: string }
  apply: (next: string, cursor?: number, selEnd?: number) => void
}>()

const blockType = ref<'plain' | 'code' | 'quote'>('plain')
const dividerStyle = ref<DividerStyle>('solid')
const dividerTs = ref(true)
const history = ref<string[]>([])

function sel() {
  return props.getSelection()
}

function wrap(before: string, after = before) {
  const { start, end, value } = sel()
  const selected = value.slice(start, end) || '文本'
  const next = value.slice(0, start) + before + selected + after + value.slice(end)
  pushHist(value)
  // Keep selection on the same text (not jump caret to end → scroll bottom).
  const a = start + before.length
  props.apply(next, a, a + selected.length)
}

function linePrefix(prefix: string) {
  const { start, end, value } = sel()
  const lineStart = value.lastIndexOf('\n', start - 1) + 1
  const lineEndIdx = value.indexOf('\n', end)
  const lineEnd = lineEndIdx === -1 ? value.length : lineEndIdx
  const block = value.slice(lineStart, lineEnd)
  const nextBlock = block
    .split('\n')
    .map((l) => (l.startsWith(prefix) ? l : prefix + l))
    .join('\n')
  const next = value.slice(0, lineStart) + nextBlock + value.slice(lineEnd)
  pushHist(value)
  props.apply(next, lineStart, lineStart + nextBlock.length)
}

function insert(snippet: string) {
  const { start, end, value } = sel()
  const next = value.slice(0, start) + snippet + value.slice(end)
  pushHist(value)
  const pos = start + snippet.length
  props.apply(next, pos, pos)
}

function pushHist(v: string) {
  history.value.push(v)
  if (history.value.length > 40) history.value.shift()
}

function undo() {
  const prev = history.value.pop()
  if (prev != null) props.apply(prev)
}

function insertHeading(n: number) {
  linePrefix('#'.repeat(n) + ' ')
}

function insertDivider() {
  insert(`\n\n${makeDivider(dividerStyle.value, dividerTs.value)}\n\n`)
}

function insertCode() {
  const { start, end, value } = sel()
  const selected = value.slice(start, end) || 'code'
  const block = wrapCodeBlock(selected, '')
  const next = value.slice(0, start) + block + value.slice(end)
  pushHist(value)
  // Select inner code (between fences), keep viewport stable.
  const innerStart = start + block.indexOf(selected)
  props.apply(next, innerStart, innerStart + selected.length)
}

function insertLink() {
  wrap('[', '](https://)')
}

function insertTable() {
  insert('\n| 列1 | 列2 |\n| --- | --- |\n|  |  |\n')
}

function insertImage() {
  insert('\n![描述](https://)\n')
}

function insertFormula() {
  insert('\n$$\nE = mc^2\n$$\n')
}

function applyBlockType() {
  if (blockType.value === 'code') insertCode()
  else if (blockType.value === 'quote') linePrefix('> ')
}

defineExpose({ insertDivider, insertCode, undo })
</script>

<template>
  <div class="tb">
    <div class="tb-row">
      <button type="button" title="粗体" @click="wrap('**')">B</button>
      <button type="button" title="斜体" class="i" @click="wrap('*')">I</button>
      <button type="button" title="下划线" @click="wrap('++')">U</button>
      <button type="button" title="删除线" @click="wrap('~~')">S</button>
      <button type="button" title="引用" @click="linePrefix('> ')">❝</button>
      <span class="sep" />
      <button type="button" @click="insertHeading(1)">H1</button>
      <button type="button" @click="insertHeading(2)">H2</button>
      <button type="button" @click="insertHeading(3)">H3</button>
      <button type="button" @click="insertHeading(4)">H4</button>
      <span class="sep" />
      <button type="button" title="无序列表" @click="linePrefix('- ')">• ≡</button>
      <button type="button" title="有序列表" @click="linePrefix('1. ')">1.</button>
      <button type="button" title="清单" @click="linePrefix('- [ ] ')">☑</button>
      <span class="sep" />
      <button type="button" title="链接" @click="insertLink()">🔗</button>
      <button type="button" title="图片" @click="insertImage()">🖼</button>
      <button type="button" title="表格" @click="insertTable()">▦</button>
      <button type="button" title="代码块" @click="insertCode()">{ }</button>
      <button type="button" title="公式" @click="insertFormula()">∑</button>
      <span class="sep" />
      <button type="button" title="撤销" @click="undo()">↶</button>
    </div>
    <div class="tb-row">
      <label class="muted">输入形式</label>
      <select v-model="blockType">
        <option value="plain">正文</option>
        <option value="code">代码（深色框）</option>
        <option value="quote">引用</option>
      </select>
      <button type="button" @click="applyBlockType">应用到选区</button>
      <span class="sep" />
      <label class="muted">分割线</label>
      <select v-model="dividerStyle">
        <option v-for="d in DIVIDER_STYLES" :key="d.id" :value="d.id">{{ d.label }} {{ d.sample }}</option>
      </select>
      <label class="chk"><input type="checkbox" v-model="dividerTs" /> 时间戳</label>
      <button type="button" @click="insertDivider">插入分割线</button>
    </div>
  </div>
</template>

<style scoped>
.tb {
  border: 1px solid #d0d7de;
  border-radius: 8px 8px 0 0;
  background: #f6f8fa;
  padding: 6px 8px;
}
.tb-row {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  align-items: center;
  margin-bottom: 4px;
}
.tb-row:last-child {
  margin-bottom: 0;
}
.tb button {
  border: 1px solid #d0d7de;
  background: #fff;
  border-radius: 4px;
  min-width: 28px;
  height: 28px;
  padding: 0 6px;
  cursor: pointer;
  font-size: 12px;
  font-weight: 600;
}
.tb button.i {
  font-style: italic;
}
.tb button:hover {
  background: #eaeef2;
}
.sep {
  width: 1px;
  height: 20px;
  background: #d0d7de;
  margin: 0 4px;
}
.muted {
  font-size: 12px;
  color: #656d76;
}
select {
  height: 28px;
  border: 1px solid #d0d7de;
  border-radius: 4px;
  background: #fff;
}
.chk {
  font-size: 12px;
  display: flex;
  align-items: center;
  gap: 4px;
}
</style>
