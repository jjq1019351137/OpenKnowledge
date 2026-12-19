<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { activityHeatmap, activityLogs, activitySummary, type HeatmapDay } from '@/api/knowledge'

const year = ref(new Date().getFullYear())
const days = ref<HeatmapDay[]>([])
const yearTotal = ref(0)
const summary = ref<Awaited<ReturnType<typeof activitySummary>> | null>(null)
const logs = ref<Array<{ id: string; action: string; category: string; created_at: string }>>([])
const tip = ref('')

const weeks = computed(() => {
  // GitHub-style: columns = weeks, rows = Sun..Sat
  const list = days.value
  if (!list.length) return [] as HeatmapDay[][]
  const first = new Date(list[0].date + 'T00:00:00Z')
  const pad = first.getUTCDay() // 0=Sun
  const cells: (HeatmapDay | null)[] = Array(pad).fill(null)
  cells.push(...list)
  const cols: (HeatmapDay | null)[][] = []
  for (let i = 0; i < cells.length; i += 7) {
    cols.push(cells.slice(i, i + 7))
  }
  return cols
})

function level(n: number): number {
  if (n <= 0) return 0
  if (n === 1) return 1
  if (n <= 3) return 2
  if (n <= 6) return 3
  return 4
}

function showTip(d: HeatmapDay | null) {
  if (!d) {
    tip.value = ''
    return
  }
  const cats = Object.entries(d.by_category || {})
    .map(([k, v]) => `${k}:${v}`)
    .join(' ')
  tip.value = `${d.date} · ${d.total} 次${cats ? ' · ' + cats : ''}`
}

async function load() {
  try {
    const hm = await activityHeatmap(year.value)
    days.value = hm.days
    yearTotal.value = hm.total
    const from = `${year.value}-01-01`
    const to = `${year.value}-12-31`
    summary.value = await activitySummary(from, to)
    const lg = await activityLogs(1, 30)
    logs.value = lg.items
  } catch (e: any) {
    ElMessage.error(e?.message || '加载失败')
  }
}

onMounted(load)
</script>

<template>
  <div class="ok-page">
    <div class="row-head">
      <h2 style="margin:0; flex:1;">开发日历</h2>
      <el-input-number v-model="year" :min="2020" :max="2100" @change="load" />
      <el-button @click="load">刷新</el-button>
    </div>
    <p class="muted">数据来自真实 activity_logs，不生成虚假记录。年度合计 {{ yearTotal }} 次。</p>

    <div class="ok-card" style="margin-bottom:12px; overflow-x:auto;">
      <div class="heatmap">
        <div v-for="(col, wi) in weeks" :key="wi" class="week">
          <div
            v-for="(cell, di) in col"
            :key="di"
            class="cell"
            :class="'lv-' + level(cell?.total || 0)"
            :title="cell ? cell.date + ': ' + cell.total : ''"
            @mouseenter="showTip(cell)"
            @mouseleave="tip = ''"
          />
        </div>
      </div>
      <div class="legend muted">
        少
        <span class="cell lv-0"></span>
        <span class="cell lv-1"></span>
        <span class="cell lv-2"></span>
        <span class="cell lv-3"></span>
        <span class="cell lv-4"></span>
        多
        <span style="margin-left:12px;">{{ tip }}</span>
      </div>
    </div>

    <div class="ok-card stats" v-if="summary" style="margin-bottom:12px;">
      <div><b>{{ summary.active_days }}</b><span class="muted">活跃天</span></div>
      <div><b>{{ summary.current_streak }}</b><span class="muted">当前连续</span></div>
      <div><b>{{ summary.longest_streak }}</b><span class="muted">最长连续</span></div>
      <div><b>{{ summary.document_creates }}</b><span class="muted">新增知识</span></div>
      <div><b>{{ summary.document_updates }}</b><span class="muted">修改知识</span></div>
      <div><b>{{ summary.attachment_creates }}</b><span class="muted">新增附件</span></div>
      <div><b>{{ summary.organize_count }}</b><span class="muted">整理分类</span></div>
      <div><b>{{ summary.export_count }}</b><span class="muted">导出</span></div>
    </div>

    <div class="ok-card">
      <h3>最近操作</h3>
      <el-table :data="logs" size="small">
        <el-table-column prop="created_at" label="时间" width="190" />
        <el-table-column prop="action" label="动作" />
        <el-table-column prop="category" label="分类" width="160" />
      </el-table>
    </div>
  </div>
</template>

<style scoped>
.row-head { display: flex; gap: 12px; align-items: center; margin-bottom: 8px; }
.heatmap { display: flex; gap: 3px; padding: 8px 0; }
.week { display: flex; flex-direction: column; gap: 3px; }
.cell {
  width: 12px; height: 12px; border-radius: 2px; background: #ebedf0;
}
.lv-1 { background: #9be9a8; }
.lv-2 { background: #40c463; }
.lv-3 { background: #30a14e; }
.lv-4 { background: #216e39; }
.legend { display: flex; align-items: center; gap: 4px; margin-top: 8px; }
.stats {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
  gap: 12px;
}
.stats b { display: block; font-size: 22px; }
</style>
