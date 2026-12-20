<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  getDocument,
  listTags,
  setDocumentTags,
  updateDocument,
  uploadAttachment,
  upsertDocument,
  type Tag,
} from '@/api/knowledge'
import EditorToolbar from '@/components/EditorToolbar.vue'
import ContentRenderer from '@/components/ContentRenderer.vue'
import { DIVIDER_STYLES, prependBlock, type DividerStyle } from '@/lib/contentFormat'

const route = useRoute()
const router = useRouter()
const id = computed(() => (route.params.id as string) || '')
const isEdit = computed(() => Boolean(id.value) && route.name === 'doc-edit')

const title = ref('')
const type = ref('markdown')
const raw = ref('')
const summary = ref('')
const sourcePlatform = ref('')
const tagIds = ref<string[]>([])
const tags = ref<Tag[]>([])
const titleMark = ref(0)
const contentMark = ref(0)
const saving = ref(false)

/** 追加模式：新内容用分割线隔开并置于顶部（倒序） */
const appendMode = ref(true)
const appendText = ref('')
const appendDividerStyle = ref<DividerStyle>('solid')
const appendWithTs = ref(true)
const showPreview = ref(false)

const ta = ref<HTMLTextAreaElement | null>(null)

async function load() {
  tags.value = (await listTags()).items
  if (isEdit.value) {
    const doc = await getDocument(id.value)
    title.value = doc.title
    type.value = doc.type
    raw.value = doc.raw_content
    summary.value = doc.summary
    sourcePlatform.value = doc.source_platform || ''
    tagIds.value = doc.tag_ids || []
    titleMark.value = doc.title_mark || 0
    contentMark.value = doc.content_mark || 0
  }
}

function getSelection() {
  const el = ta.value
  if (!el) return { start: raw.value.length, end: raw.value.length, value: raw.value }
  return { start: el.selectionStart, end: el.selectionEnd, value: raw.value }
}

function applyEdit(next: string, cursor?: number, selEnd?: number) {
  const el0 = ta.value
  // Keep scroll so toolbar edits on a mid-document selection don't jump to bottom.
  const scrollTop = el0?.scrollTop ?? 0
  raw.value = next
  nextTick(() => {
    const el = ta.value
    if (!el) return
    el.focus()
    if (cursor != null) {
      const end = selEnd != null ? selEnd : cursor
      el.setSelectionRange(cursor, end)
    }
    el.scrollTop = scrollTop
    // Some browsers re-scroll after setSelectionRange; restore again next frame.
    requestAnimationFrame(() => {
      el.scrollTop = scrollTop
    })
  })
}

function applyAppend() {
  if (!appendText.value.trim()) {
    ElMessage.warning('请输入要追加的内容')
    return
  }
  raw.value = prependBlock(raw.value, appendText.value, appendDividerStyle.value, appendWithTs.value)
  appendText.value = ''
  ElMessage.success('已追加到顶部（倒序）')
}

async function save() {
  saving.value = true
  try {
    let content = raw.value
    if (appendMode.value && appendText.value.trim()) {
      content = prependBlock(raw.value, appendText.value, appendDividerStyle.value, appendWithTs.value)
    }
    const payload = {
      title: title.value,
      type: type.value || 'markdown',
      raw_content: content,
      normalized_content: content,
      summary: summary.value,
      source_platform: sourcePlatform.value || null,
      tag_ids: tagIds.value,
      title_mark: titleMark.value,
      content_mark: contentMark.value,
    }
    let docId = id.value
    if (isEdit.value) {
      await updateDocument(docId, payload as any)
      await setDocumentTags(docId, tagIds.value)
    } else {
      // 标题唯一：优先 upsert
      const doc = await upsertDocument(payload as any)
      docId = doc.id
      if (tagIds.value.length) await setDocumentTags(docId, tagIds.value)
    }
    ElMessage.success('已保存')
    router.push(`/documents/${docId}`)
  } catch (e: any) {
    ElMessage.error(e?.message || '保存失败')
  } finally {
    saving.value = false
  }
}

async function onUpload(file: File) {
  if (!isEdit.value) {
    ElMessage.warning('请先保存知识条目，再上传附件')
    return false
  }
  try {
    await uploadAttachment(id.value, file)
    ElMessage.success('附件已上传')
  } catch (e: any) {
    ElMessage.error(e?.message || '上传失败')
  }
  return false
}

onMounted(load)
</script>

<template>
  <div class="ok-page">
    <h2>{{ isEdit ? '编辑知识' : '新建知识' }}</h2>
    <div class="ok-card">
      <el-form label-width="100px">
        <el-form-item label="标题" required>
          <el-input v-model="title" placeholder="唯一 ID；同标题保存为更新/追加" />
        </el-form-item>
        <el-form-item label="类型">
          <el-select v-model="type" style="width: 220px">
            <el-option
              v-for="t in ['markdown', 'plain_text', 'code', 'mixed', 'document', 'image', 'mindmap']"
              :key="t"
              :label="t"
              :value="t"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="来源平台">
          <el-input v-model="sourcePlatform" placeholder="chatgpt / claude / ..." />
        </el-form-item>
        <el-form-item label="标签">
          <el-select v-model="tagIds" multiple filterable style="width: 100%">
            <el-option v-for="t in tags" :key="t.id" :label="t.name" :value="t.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="标题标记">
          <el-select v-model="titleMark" style="width: 160px">
            <el-option :value="0" label="无" />
            <el-option :value="1" label="标记" />
            <el-option :value="2" label="2次标记" />
            <el-option :value="3" label="3次标记" />
          </el-select>
        </el-form-item>
        <el-form-item label="内容标记">
          <el-select v-model="contentMark" style="width: 160px">
            <el-option :value="0" label="无" />
            <el-option :value="1" label="标记" />
            <el-option :value="2" label="2次标记" />
            <el-option :value="3" label="3次标记" />
          </el-select>
        </el-form-item>

        <el-form-item label="追加模式">
          <el-switch v-model="appendMode" active-text="追加（分割线+置顶）" inactive-text="整篇覆盖" />
        </el-form-item>

        <el-form-item v-if="appendMode" label="新内容">
          <div class="editor-wrap">
            <div class="append-bar">
              <span class="muted">追加分割线</span>
              <el-select v-model="appendDividerStyle" size="small" style="width: 140px">
                <el-option v-for="d in DIVIDER_STYLES" :key="d.id" :value="d.id" :label="d.label" />
              </el-select>
              <el-checkbox v-model="appendWithTs">带时间戳</el-checkbox>
              <el-button size="small" @click="applyAppend">立即追加到正文顶部</el-button>
            </div>
            <el-input v-model="appendText" type="textarea" :rows="5" placeholder="本次新增内容；保存时也会自动追加" />
          </div>
        </el-form-item>

        <el-form-item label="正文">
          <div class="editor-wrap">
            <EditorToolbar :get-selection="getSelection" :apply="applyEdit" />
            <textarea ref="ta" v-model="raw" class="editor-ta mono" rows="16" spellcheck="false" />
          </div>
        </el-form-item>

        <el-form-item label="预览">
          <el-switch v-model="showPreview" />
          <ContentRenderer v-if="showPreview" :content="raw" style="margin-top: 8px; width: 100%" />
        </el-form-item>

        <el-form-item label="摘要">
          <el-input v-model="summary" type="textarea" :rows="2" />
        </el-form-item>
        <el-form-item v-if="isEdit" label="附件">
          <el-upload :auto-upload="false" :show-file-list="false" :on-change="(f: any) => onUpload(f.raw)">
            <el-button>选择文件上传</el-button>
          </el-upload>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="saving" @click="save">保存</el-button>
          <el-button @click="router.back()">取消</el-button>
        </el-form-item>
      </el-form>
    </div>
  </div>
</template>

<style scoped>
.editor-wrap {
  width: 100%;
}
.editor-ta {
  width: 100%;
  border: 1px solid #d0d7de;
  border-top: none;
  border-radius: 0 0 8px 8px;
  padding: 10px 12px;
  font-size: 13px;
  line-height: 1.5;
  resize: vertical;
  min-height: 280px;
}
.append-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  margin-bottom: 6px;
}
.muted {
  color: #656d76;
  font-size: 12px;
}
</style>
