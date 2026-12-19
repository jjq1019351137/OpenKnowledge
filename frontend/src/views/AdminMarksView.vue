<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { listDocuments, updateDocument, upsertDocument, type Document } from '@/api/knowledge'

const items = ref<Document[]>([])
const loading = ref(false)
const titleMarkFilter = ref<number | ''>('')
const contentMarkFilter = ref<number | ''>('')
const q = ref('')

const formTitle = ref('')
const formContent = ref('')
const formTitleMark = ref(0)
const formContentMark = ref(0)

const markLabel = (n: number) => (n <= 0 ? '无' : n === 1 ? '标记' : `${n}次标记`)

async function load() {
  loading.value = true
  try {
    const res = await listDocuments({
      q: q.value || undefined,
      title_mark: titleMarkFilter.value === '' ? undefined : titleMarkFilter.value,
      content_mark: contentMarkFilter.value === '' ? undefined : contentMarkFilter.value,
      page: 1,
      page_size: 100,
    })
    items.value = res.items
  } catch (e: any) {
    ElMessage.error(e?.message || '加载失败')
  } finally {
    loading.value = false
  }
}

async function saveMarks(row: Document) {
  try {
    await updateDocument(row.id, {
      title_mark: row.title_mark,
      content_mark: row.content_mark,
    } as any)
    ElMessage.success('标记已更新')
  } catch (e: any) {
    ElMessage.error(e?.message || '更新失败')
  }
}

async function upsert() {
  if (!formTitle.value.trim()) {
    ElMessage.warning('标题必填（唯一 ID）')
    return
  }
  try {
    const doc = await upsertDocument({
      title: formTitle.value.trim(),
      type: 'mixed',
      raw_content: formContent.value,
      normalized_content: formContent.value,
      title_mark: formTitleMark.value,
      content_mark: formContentMark.value,
    } as any)
    ElMessage.success(`已保存：${doc.title}`)
    formTitle.value = ''
    formContent.value = ''
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '保存失败')
  }
}

onMounted(load)
</script>

<template>
  <div class="ok-page">
    <h2>标记管理（高权限）</h2>
    <p class="muted">标题全局唯一；可按标题 Upsert，并可直接改标题/内容标记层级（0–3）。</p>

    <div class="ok-card" style="margin-bottom: 12px">
      <h3>新建 / 按标题更新</h3>
      <el-form label-width="100px">
        <el-form-item label="标题" required>
          <el-input v-model="formTitle" placeholder="唯一 ID" />
        </el-form-item>
        <el-form-item label="内容">
          <el-input v-model="formContent" type="textarea" :rows="3" />
        </el-form-item>
        <el-form-item label="标题标记">
          <el-select v-model="formTitleMark" style="width: 160px">
            <el-option :value="0" label="无" />
            <el-option :value="1" label="标记" />
            <el-option :value="2" label="2次标记" />
            <el-option :value="3" label="3次标记" />
          </el-select>
        </el-form-item>
        <el-form-item label="内容标记">
          <el-select v-model="formContentMark" style="width: 160px">
            <el-option :value="0" label="无" />
            <el-option :value="1" label="标记" />
            <el-option :value="2" label="2次标记" />
            <el-option :value="3" label="3次标记" />
          </el-select>
        </el-form-item>
        <el-button type="primary" @click="upsert">保存（Upsert）</el-button>
      </el-form>
    </div>

    <div class="ok-card">
      <div style="display: flex; gap: 8px; margin-bottom: 12px; flex-wrap: wrap; align-items: center">
        <el-input v-model="q" placeholder="过滤" style="max-width: 200px" clearable @keyup.enter="load" />
        <el-select v-model="titleMarkFilter" clearable placeholder="标题标记" style="width: 140px">
          <el-option :value="0" label="标题·无" />
          <el-option :value="1" label="标题·标记" />
          <el-option :value="2" label="标题·2次" />
          <el-option :value="3" label="标题·3次" />
        </el-select>
        <el-select v-model="contentMarkFilter" clearable placeholder="内容标记" style="width: 140px">
          <el-option :value="0" label="内容·无" />
          <el-option :value="1" label="内容·标记" />
          <el-option :value="2" label="内容·2次" />
          <el-option :value="3" label="内容·3次" />
        </el-select>
        <el-button @click="load">刷新</el-button>
      </div>
      <el-table :data="items" v-loading="loading">
        <el-table-column prop="title" label="标题" min-width="180" />
        <el-table-column label="标题标记" width="140">
          <template #default="{ row }">
            <el-select v-model="row.title_mark" size="small" @change="saveMarks(row)">
              <el-option :value="0" :label="markLabel(0)" />
              <el-option :value="1" :label="markLabel(1)" />
              <el-option :value="2" :label="markLabel(2)" />
              <el-option :value="3" :label="markLabel(3)" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="内容标记" width="140">
          <template #default="{ row }">
            <el-select v-model="row.content_mark" size="small" @change="saveMarks(row)">
              <el-option :value="0" :label="markLabel(0)" />
              <el-option :value="1" :label="markLabel(1)" />
              <el-option :value="2" :label="markLabel(2)" />
              <el-option :value="3" :label="markLabel(3)" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column prop="updated_at" label="更新" width="180" />
      </el-table>
    </div>
  </div>
</template>
