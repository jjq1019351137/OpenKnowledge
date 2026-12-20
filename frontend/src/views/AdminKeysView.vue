<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  createApiKey,
  listApiKeys,
  revokeApiKey,
  type ApiKeyItem,
} from '@/api/knowledge'

const items = ref<ApiKeyItem[]>([])
const loading = ref(false)
const creating = ref(false)
const dialogVisible = ref(false)
const deviceName = ref('web-device')
const platform = ref('web')
const createdPlain = ref('')

async function load() {
  loading.value = true
  try {
    const res = await listApiKeys()
    items.value = res.items || []
  } catch (e: any) {
    ElMessage.error(e?.message || '加载失败')
  } finally {
    loading.value = false
  }
}

function openCreate() {
  deviceName.value = 'web-device'
  platform.value = 'web'
  createdPlain.value = ''
  dialogVisible.value = true
}

async function doCreate() {
  creating.value = true
  try {
    const res = await createApiKey(deviceName.value.trim() || 'web-device', platform.value)
    createdPlain.value = res.api_key
    ElMessage.success('已创建，请立即复制保存明文 Key')
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '创建失败')
  } finally {
    creating.value = false
  }
}

async function copyKey() {
  if (!createdPlain.value) return
  try {
    await navigator.clipboard.writeText(createdPlain.value)
    ElMessage.success('已复制到剪贴板')
  } catch {
    ElMessage.error('复制失败，请手动选中复制')
  }
}

async function doRevoke(row: ApiKeyItem) {
  if (row.status === 'revoked') return
  try {
    await ElMessageBox.confirm(
      `确认撤销 Key「${row.key_prefix}…」？对应设备将立即失效。`,
      '撤销 Key',
      { type: 'warning', confirmButtonText: '撤销', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  try {
    await revokeApiKey(row.id)
    ElMessage.success('已撤销')
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '撤销失败')
  }
}

onMounted(load)
</script>

<template>
  <div class="ok-page">
    <div class="head">
      <div>
        <h2 style="margin: 0">Key 管理</h2>
        <p class="muted" style="margin: 6px 0 0">
          新建会生成明文 Key（仅显示一次）；删除即撤销，服务端只存哈希。
        </p>
      </div>
      <el-button type="primary" @click="openCreate">新增 Key</el-button>
    </div>

    <div class="ok-card">
      <el-table :data="items" v-loading="loading" stripe empty-text="暂无 Key">
        <el-table-column prop="key_prefix" label="前缀" min-width="120" />
        <el-table-column prop="device_name" label="设备名" min-width="120" />
        <el-table-column prop="platform" label="平台" width="100" />
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'info'" size="small">
              {{ row.status === 'active' ? '有效' : '已撤销' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" min-width="170" />
        <el-table-column label="操作" width="110" fixed="right">
          <template #default="{ row }">
            <el-button
              link
              type="danger"
              :disabled="row.status === 'revoked'"
              @click="doRevoke(row)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog v-model="dialogVisible" title="新增 API Key" width="520px" destroy-on-close>
      <template v-if="!createdPlain">
        <el-form label-width="80px">
          <el-form-item label="设备名">
            <el-input v-model="deviceName" placeholder="如 Windows-PC / Web" />
          </el-form-item>
          <el-form-item label="平台">
            <el-select v-model="platform" style="width: 100%">
              <el-option label="web" value="web" />
              <el-option label="windows" value="windows" />
              <el-option label="linux" value="linux" />
              <el-option label="macos" value="macos" />
            </el-select>
          </el-form-item>
        </el-form>
      </template>
      <template v-else>
        <el-alert type="warning" :closable="false" show-icon title="明文仅此一次，请立即保存" />
        <el-input
          class="plain-key"
          type="textarea"
          :rows="3"
          readonly
          :model-value="createdPlain"
        />
        <el-button type="primary" style="margin-top: 10px" @click="copyKey">复制 Key</el-button>
      </template>
      <template #footer>
        <el-button @click="dialogVisible = false">{{ createdPlain ? '关闭' : '取消' }}</el-button>
        <el-button v-if="!createdPlain" type="primary" :loading="creating" @click="doCreate">
          创建
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px;
  margin-bottom: 12px;
}
.muted {
  color: #656d76;
  font-size: 13px;
}
.plain-key {
  margin-top: 12px;
  font-family: ui-monospace, Consolas, monospace;
}
</style>
