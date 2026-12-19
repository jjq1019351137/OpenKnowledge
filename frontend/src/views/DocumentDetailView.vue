<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  getDocument,
  getDocumentRelations,
  setFavorite,
  type Document,
} from '@/api/knowledge'
import ContentRenderer from '@/components/ContentRenderer.vue'

const route = useRoute()
const router = useRouter()
const doc = ref<Document | null>(null)
const relations = ref<{ outgoing: any[]; incoming: any[] }>({ outgoing: [], incoming: [] })
/** false = 倒序（默认，新内容在上）；true = 正序（旧内容在上） */
const chronological = ref(false)

const highlight = computed(() => String(route.query.q || ''))

const body = computed(() => doc.value?.normalized_content || doc.value?.raw_content || '')

async function load() {
  try {
    const id = route.params.id as string
    doc.value = await getDocument(id)
    relations.value = await getDocumentRelations(id)
  } catch (e: any) {
    ElMessage.error(e?.message || '加载失败')
  }
}

async function toggleFav() {
  if (!doc.value) return
  doc.value = await setFavorite(doc.value.id, !doc.value.is_favorite)
}

onMounted(load)
</script>

<template>
  <div class="ok-page" v-if="doc">
    <div style="display: flex; gap: 8px; align-items: center; margin-bottom: 12px; flex-wrap: wrap">
      <h2 style="margin: 0; flex: 1">{{ doc.title }}</h2>
      <el-tag>{{ doc.type }}</el-tag>
      <el-tag v-if="doc.title_mark > 0" type="warning" size="small">
        标题{{ doc.title_mark === 1 ? '标记' : doc.title_mark + '次' }}
      </el-tag>
      <el-tag v-if="doc.content_mark > 0" size="small">
        内容{{ doc.content_mark === 1 ? '标记' : doc.content_mark + '次' }}
      </el-tag>
      <el-button @click="toggleFav">{{ doc.is_favorite ? '取消收藏' : '收藏' }}</el-button>
      <el-button type="primary" @click="router.push(`/documents/${doc.id}/edit`)">编辑</el-button>
    </div>
    <div class="ok-card" style="margin-bottom: 12px">
      <div class="meta muted">
        <span>来源：{{ doc.source_platform || '—' }}</span>
        <span>创建 {{ doc.created_at }}</span>
        <span>更新 {{ doc.updated_at }}</span>
        <span>约 {{ body.length }} 字</span>
        <el-switch
          v-model="chronological"
          inline-prompt
          active-text="正序"
          inactive-text="倒序"
          style="margin-left: auto"
        />
      </div>
      <p v-if="highlight" class="muted" style="margin: 8px 0 0">搜索高亮：<mark class="ok-hl">{{ highlight }}</mark></p>
      <ContentRenderer :content="body" :highlight="highlight" :reverse="chronological" style="margin-top: 12px" />
    </div>
    <div class="ok-card">
      <h3>关联</h3>
      <p class="muted">出边 {{ relations.outgoing.length }} · 入边 {{ relations.incoming.length }}</p>
      <ul>
        <li v-for="r in relations.outgoing" :key="r.id">→ {{ r.relation_type }} {{ r.to_document_id }}</li>
        <li v-for="r in relations.incoming" :key="r.id">← {{ r.relation_type }} {{ r.from_document_id }}</li>
      </ul>
    </div>
  </div>
</template>

<style scoped>
.meta {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: center;
}
.ok-hl {
  background: #ffb347;
  padding: 0 4px;
  border-radius: 2px;
}
</style>
