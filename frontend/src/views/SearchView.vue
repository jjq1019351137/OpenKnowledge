<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { searchDocuments, type Document } from '@/api/knowledge'

const router = useRouter()
const q = ref('')
const items = ref<Document[]>([])
const loading = ref(false)

async function run() {
  if (!q.value.trim()) return
  loading.value = true
  try {
    const res = await searchDocuments(q.value.trim())
    items.value = res.items
  } catch (e: any) {
    ElMessage.error(e?.message || '搜索失败')
  } finally {
    loading.value = false
  }
}

function openDoc(row: Document) {
  router.push({ path: `/documents/${row.id}`, query: { q: q.value.trim() || undefined } })
}
</script>

<template>
  <div class="ok-page">
    <h2>全文搜索</h2>
    <div class="ok-card" style="display: flex; gap: 8px; margin-bottom: 12px">
      <el-input v-model="q" placeholder="关键词（FTS5 unicode61）" @keyup.enter="run" />
      <el-button type="primary" :loading="loading" @click="run">搜索</el-button>
    </div>
    <div class="ok-card">
      <el-table :data="items" v-loading="loading" @row-click="openDoc">
        <el-table-column prop="title" label="标题" />
        <el-table-column prop="type" label="类型" width="120" />
        <el-table-column prop="updated_at" label="更新时间" width="190" />
      </el-table>
    </div>
  </div>
</template>
