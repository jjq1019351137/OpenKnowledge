<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { createTag, deleteTag, listTags, type Tag } from '@/api/knowledge'

const items = ref<Tag[]>([])
const name = ref('')
const parentId = ref<string | undefined>()

async function load() {
  items.value = (await listTags()).items
}

async function add() {
  if (!name.value.trim()) return
  await createTag(name.value.trim(), parentId.value || null)
  name.value = ''
  ElMessage.success('已创建')
  await load()
}

async function remove(t: Tag) {
  await ElMessageBox.confirm(`删除标签「${t.name}」？`, '确认', { type: 'warning' })
  try {
    await deleteTag(t.id)
    ElMessage.success('已删除')
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '删除失败（可能仍有子标签）')
  }
}

onMounted(load)
</script>

<template>
  <div class="ok-page">
    <h2>标签</h2>
    <div class="ok-card" style="margin-bottom:12px; display:flex; gap:8px; flex-wrap:wrap;">
      <el-input v-model="name" placeholder="新标签名" style="max-width:220px" />
      <el-select v-model="parentId" clearable placeholder="父标签（可选）" style="max-width:220px">
        <el-option v-for="t in items" :key="t.id" :label="t.name" :value="t.id" />
      </el-select>
      <el-button type="primary" @click="add">创建</el-button>
    </div>
    <div class="ok-card">
      <el-table :data="items">
        <el-table-column prop="name" label="名称" />
        <el-table-column prop="parent_id" label="父级 ID" />
        <el-table-column prop="document_count" label="关联数" width="100" />
        <el-table-column label="操作" width="120">
          <template #default="{ row }">
            <el-button link type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>
  </div>
</template>
