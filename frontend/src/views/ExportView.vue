<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import {
  createCollection,
  createExport,
  downloadExport,
  listCollections,
  listDocuments,
  putCollectionItems,
  type Collection,
  type Document,
} from '@/api/knowledge'

const collections = ref<Collection[]>([])
const documents = ref<Document[]>([])
const selectedDocs = ref<string[]>([])
const title = ref('我的导出')
const format = ref('markdown')
const currentCollectionId = ref('')
const loading = ref(false)

const formats = ['markdown', 'txt', 'html', 'json', 'docx', 'pdf', 'pptx']

async function load() {
  collections.value = (await listCollections()).items
  documents.value = (await listDocuments({ page: 1, page_size: 100 })).items
}

async function buildAndExport() {
  if (selectedDocs.value.length === 0) {
    ElMessage.warning('请至少选择一条知识')
    return
  }
  loading.value = true
  try {
    const col = await createCollection(title.value || '导出集合')
    currentCollectionId.value = col.id
    await putCollectionItems(
      col.id,
      selectedDocs.value.map((id, i) => ({ document_id: id, sort_order: i, included: true })),
    )
    const task = await createExport({ collection_id: col.id, format: format.value, title: title.value })
    if (task.status !== 'succeeded') {
      ElMessage.error('导出失败')
      return
    }
    const blob = await downloadExport(task.id)
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `export.${format.value === 'markdown' ? 'md' : format.value}`
    a.click()
    URL.revokeObjectURL(url)
    ElMessage.success('已导出并下载')
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '导出失败')
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="ok-page">
    <h2>文档聚合与导出</h2>
    <div class="ok-card" style="margin-bottom:12px;">
      <el-form label-width="90px">
        <el-form-item label="导出标题">
          <el-input v-model="title" />
        </el-form-item>
        <el-form-item label="格式">
          <el-select v-model="format" style="width: 220px">
            <el-option v-for="f in formats" :key="f" :label="f" :value="f" />
          </el-select>
        </el-form-item>
        <el-form-item label="选择知识">
          <el-select v-model="selectedDocs" multiple filterable style="width: 100%" placeholder="按顺序选择多条">
            <el-option v-for="d in documents" :key="d.id" :label="d.title" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="loading" @click="buildAndExport">组合并导出</el-button>
        </el-form-item>
      </el-form>
      <p class="muted">所有格式共用同一中间文档结构；组合逻辑只执行一次。</p>
    </div>
    <div class="ok-card">
      <h3>最近集合</h3>
      <el-table :data="collections">
        <el-table-column prop="title" label="标题" />
        <el-table-column prop="updated_at" label="更新时间" width="200" />
        <el-table-column prop="id" label="ID" />
      </el-table>
    </div>
  </div>
</template>
