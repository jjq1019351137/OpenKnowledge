<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { setApiKey, setBaseURL, getBaseURL, getApiKey } from '@/stores/auth'
import { authMe } from '@/api/knowledge'

const router = useRouter()
const baseURL = ref(getBaseURL())
const apiKey = ref(getApiKey())
const loading = ref(false)

async function connect() {
  loading.value = true
  try {
    setBaseURL(baseURL.value)
    setApiKey(apiKey.value)
    const me = await authMe()
    ElMessage.success(`已连接设备：${me.device.name}`)
    router.push({ name: 'home' })
  } catch (e: any) {
    ElMessage.error(e?.message || '连接失败，请检查地址与 API Key')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="setup">
    <div class="ok-card panel">
      <h1>连接 OpenKnowledge</h1>
      <p class="muted">在服务器用 CLI 创建 Key 后填入下方。与 API 同源部署时 Base URL 可留空。</p>
      <el-form label-position="top" @submit.prevent="connect">
        <el-form-item label="Base URL（可选）">
          <el-input v-model="baseURL" placeholder="留空=同源；开发可填 http://127.0.0.1:8080" />
        </el-form-item>
        <el-form-item label="API Key" required>
          <el-input v-model="apiKey" type="password" show-password placeholder="ok_..." />
        </el-form-item>
        <el-button type="primary" :loading="loading" @click="connect">连接</el-button>
      </el-form>
    </div>
  </div>
</template>

<style scoped>
.setup {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 24px;
}
.panel { width: min(480px, 100%); }
</style>
