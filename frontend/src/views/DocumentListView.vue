<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { deleteDocument, listDocuments, setFavorite, type Document } from '@/api/knowledge'

const router = useRouter()
const items = ref<Document[]>([])
const loading = ref(false)
const q = ref('')

async function load() {
  loading.value = true
  try {
    const res = await listDocuments({ q: q.value || undefined, page: 1, page_size: 50 })
    items.value = res.items
  } catch (e: any) {
    ElMessage.error(e?.message || '加载失败')
  } finally {
    loading.value = false
  }
}

async function toggleFav(row: Document) {
  await setFavorite(row.id, !row.is_favorite)
  await load()
}

async function remove(row: Document) {
  await ElMessageBox.confirm(`删除「${row.title}」？`, '确认', { type: 'warning' })
  await deleteDocument(row.id)
  ElMessage.success('已删除')
  await load()
}

onMounted(load)
</script>

<template>
  <div class="ok-page">
    <div style="display:flex; gap:12px; align-items:center; margin-bottom:16px;">
      <h2 style="margin:0; flex:1;">知识库</h2>
      <el-input v-model="q" placeholder="过滤标题/正文" style="max-width:280px" clearable @keyup.enter="load" />
      <el-button @click="load">刷新</el-button>
      <el-button type="primary" @click="router.push('/documents/new')">新建</el-button>
    </div>
    <div class="ok-card">
      <el-table
        :data="items"
        v-loading="loading"
        @row-click="(row: Document) => router.push({ path: `/documents/${row.id}`, query: q ? { q } : {} })"
      >
        <el-table-column prop="title" label="标题" min-width="220" />
        <el-table-column prop="type" label="类型" width="110" />
        <el-table-column label="标题标记" width="100">
          <template #default="{ row }">
            <el-tag v-if="row.title_mark > 0" size="small" type="warning">
              {{ row.title_mark === 1 ? '标记' : row.title_mark + '次' }}
            </el-tag>
            <span v-else class="muted">—</span>
          </template>
        </el-table-column>
        <el-table-column label="内容标记" width="100">
          <template #default="{ row }">
            <el-tag v-if="row.content_mark > 0" size="small">
              {{ row.content_mark === 1 ? '标记' : row.content_mark + '次' }}
            </el-tag>
            <span v-else class="muted">—</span>
          </template>
        </el-table-column>
        <el-table-column prop="source_platform" label="来源" width="120" />
        <el-table-column prop="updated_at" label="更新时间" width="190" />
        <el-table-column label="操作" width="200">
          <template #default="{ row }">
            <el-button link type="primary" @click.stop="toggleFav(row)">{{ row.is_favorite ? '取消收藏' : '收藏' }}</el-button>
            <el-button link @click.stop="router.push(`/documents/${row.id}/edit`)">编辑</el-button>
            <el-button link type="danger" @click.stop="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>
  </div>
</template>
