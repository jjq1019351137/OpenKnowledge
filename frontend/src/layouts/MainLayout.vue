<script setup lang="ts">
import { useRouter } from 'vue-router'
import { clearApiKey } from '@/stores/auth'

const router = useRouter()

function logout() {
  clearApiKey()
  router.push({ name: 'setup' })
}
</script>

<template>
  <el-container style="min-height: 100vh">
    <el-aside width="220px" class="aside">
      <div class="brand">OpenKnowledge</div>
      <el-menu router :default-active="$route.path">
        <el-menu-item index="/">知识库</el-menu-item>
        <el-menu-item index="/search">搜索</el-menu-item>
        <el-menu-item index="/tags">标签</el-menu-item>
        <el-menu-item index="/export">聚合导出</el-menu-item>
        <el-menu-item index="/calendar">开发日历</el-menu-item>
        <el-menu-item index="/admin/marks">标记管理</el-menu-item>
        <el-menu-item index="/admin/keys">Key 管理</el-menu-item>
        <el-menu-item index="/documents/new">新建知识</el-menu-item>
      </el-menu>
      <div class="aside-foot">
        <el-button text type="danger" @click="logout">清除本机 Key</el-button>
      </div>
    </el-aside>
    <el-main>
      <router-view />
    </el-main>
  </el-container>
</template>

<style scoped>
.aside {
  background: #fff;
  border-right: 1px solid #d0d7de;
  display: flex;
  flex-direction: column;
}
.brand {
  font-weight: 700;
  font-size: 18px;
  padding: 18px 16px 10px;
}
.aside-foot { margin-top: auto; padding: 12px; }
</style>
