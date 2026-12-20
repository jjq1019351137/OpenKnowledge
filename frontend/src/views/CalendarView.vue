<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { activityHeatmap, activityLogs, activitySummary, type HeatmapDay } from '@/api/knowledge'

const year = ref(new Date().getFullYear())
/** year=整年；rolling=最近12个月（约53周） */
const mode = ref<'year' | 'rolling'>('rolling')
const days = ref<HeatmapDay[]>([])
const yearTotal = ref(0)
const summary = ref<Awaited<ReturnType<typeof activitySummary>> | null>(null)
const logs = ref<Array<{ id: string; action: string; category: string; created_at: string }>>([])
const tip = ref('')
const selected = ref<HeatmapDay | null>(null)

const DOW = ['日', '一', '二', '三', '四', '五', '六']

const weeks = computed(() => {
  const list = days.value
  if (!list.length) return [] as (HeatmapDay | null)[][]
  const first = new Date(list[0].date + 'T12:00:00')
  const pad = first.getDay() // local Sun=0
  const cells: (HeatmapDay | null)[] = Array(pad).fill(null)
  cells.push(...list)
  while (cells.length % 7 !== 0) cells.push(null)
  const cols: (HeatmapDay | null)[][] = []
  for (let i = 0; i < cells.length; i += 7) {
    cols.push(cells.slice(i, i + 7))
  }
  return cols
})

/** Month label above the week that contains the 1st of that month. */
const monthLabels = computed(() => {
  const out: { index: number; label: string }[] = []
  let lastMonth = -1
  weeks.value.forEach((col, wi) => {
    for (const cell of col) {
      if (!cell) continue
      const d = new Date(cell.date + 'T12:00:00')
      const m = d.getMonth()
      if (d.getDate() === 1 || (lastMonth !== m && out.every((x) => x.index !== wi))) {
        if (lastMonth !== m) {
          out.push({ index: wi, label: `${m + 1}月` })
          lastMonth = m
        }
        break
      }
    }
  })
  return out
})

const rangeLabel = computed(() => {
  if (!days.value.length) return ''
  const a = days.value[0].date
  const b = days.value[days.value.length - 1].date
  return `${a} ~ ${b}（共 ${days.value.length} 天）`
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

function pick(d: HeatmapDay | null) {
  if (!d) return
  selected.value = d
  showTip(d)
}

function fmtDow(date: string) {
  const d = new Date(date + 'T12:00:00')
  return `周${DOW[d.getDay()]}`
}

async function loadYearDays(y: number): Promise<HeatmapDay[]> {
  const hm = await activityHeatmap(y)
  return hm.days || []
}

async function load() {
  try {
    let list: HeatmapDay[] = []
    if (mode.value === 'year') {
      const hm = await activityHeatmap(year.value)
      list = hm.days
      yearTotal.value = hm.total
    } else {
      // Rolling ~12 months ending today — always show a full year strip.
      const now = new Date()
      const end = new Date(now.getFullYear(), now.getMonth(), now.getDate())
      const start = new Date(end)
      start.setDate(start.getDate() - 364)
      const y0 = start.getFullYear()
      const y1 = end.getFullYear()
      const all = y0 === y1 ? await loadYearDays(y1) : [...(await loadYearDays(y0)), ...(await loadYearDays(y1))]
      const from = start.toISOString().slice(0, 10)
      const to = end.toISOString().slice(0, 10)
      list = all.filter((d) => d.date >= from && d.date <= to)
      yearTotal.value = list.reduce((s, d) => s + (d.total || 0), 0)
    }
    days.value = list
    selected.value = list.find((d) => d.total > 0 && d.date === new Date().toISOString().slice(0, 10)) || null

    const from = list[0]?.date || `${year.value}-01-01`
    const to = list[list.length - 1]?.date || `${year.value}-12-31`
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
      <el-radio-group v-model="mode" size="small" @change="load">
        <el-radio-button value="rolling">最近12个月</el-radio-button>
        <el-radio-button value="year">整年</el-radio-button>
      </el-radio-group>
      <el-input-number
        v-if="mode === 'year'"
        v-model="year"
        :min="2020"
        :max="2100"
        size="small"
        @change="load"
      />
      <el-button size="small" @click="load">刷新</el-button>
    </div>
    <p class="muted">
      数据来自真实 activity_logs。合计 {{ yearTotal }} 次。
      <span v-if="rangeLabel">范围：{{ rangeLabel }}</span>
    </p>

    <div class="ok-card cal-card">
      <div class="cal-scroll">
        <div class="cal-grid">
          <div class="dow">
            <div class="month-spacer" />
            <div v-for="(lab, i) in DOW" :key="lab" class="dow-lab" :class="{ dim: i % 2 === 1 }">
              {{ i % 2 === 0 ? lab : '' }}
            </div>
          </div>
          <div class="cal-body">
            <div class="months" :style="{ gridTemplateColumns: `repeat(${weeks.length}, 14px)` }">
              <span
                v-for="m in monthLabels"
                :key="m.index + m.label"
                class="month-lab"
                :style="{ gridColumn: m.index + 1 }"
              >{{ m.label }}</span>
            </div>
            <div class="heatmap">
              <div v-for="(col, wi) in weeks" :key="wi" class="week">
                <div
                  v-for="(cell, di) in col"
                  :key="di"
                  class="cell"
                  :class="[
                    'lv-' + level(cell?.total || 0),
                    { empty: !cell, on: selected?.date === cell?.date },
                  ]"
                  :title="cell ? `${cell.date}（${fmtDow(cell.date)}）: ${cell.total} 次` : ''"
                  @mouseenter="showTip(cell)"
                  @mouseleave="tip = ''"
                  @click="pick(cell)"
                />
              </div>
            </div>
          </div>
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
        <span class="tip">{{ tip || '悬停或点击格子查看具体日期' }}</span>
      </div>
      <div v-if="selected" class="day-detail">
        <strong>{{ selected.date }}</strong>
        <span class="muted">（{{ fmtDow(selected.date) }}）</span>
        · 共 <b>{{ selected.total }}</b> 次
        <span v-if="Object.keys(selected.by_category || {}).length" class="muted">
          ·
          {{
            Object.entries(selected.by_category)
              .map(([k, v]) => `${k} ${v}`)
              .join('，')
          }}
        </span>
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
.row-head {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
  margin-bottom: 8px;
}
.cal-card { margin-bottom: 12px; }
.cal-scroll {
  overflow-x: auto;
  padding-bottom: 4px;
}
.cal-grid {
  display: flex;
  gap: 6px;
  min-width: max-content;
  padding: 4px 0 8px;
}
.dow {
  display: flex;
  flex-direction: column;
  gap: 3px;
  flex-shrink: 0;
  width: 18px;
  padding-top: 0;
}
.month-spacer { height: 16px; }
.dow-lab {
  height: 12px;
  line-height: 12px;
  font-size: 10px;
  color: #656d76;
  text-align: right;
}
.dow-lab.dim { color: transparent; }
.cal-body { flex: 1; }
.months {
  display: grid;
  height: 16px;
  margin-bottom: 2px;
  column-gap: 3px;
}
.month-lab {
  font-size: 11px;
  color: #57606a;
  white-space: nowrap;
  line-height: 16px;
}
.heatmap { display: flex; gap: 3px; }
.week { display: flex; flex-direction: column; gap: 3px; }
.cell {
  width: 12px;
  height: 12px;
  border-radius: 2px;
  background: #ebedf0;
  cursor: default;
  box-sizing: border-box;
}
.cell:not(.empty) { cursor: pointer; }
.cell.on { outline: 2px solid #0969da; outline-offset: 1px; }
.lv-1 { background: #9be9a8; }
.lv-2 { background: #40c463; }
.lv-3 { background: #30a14e; }
.lv-4 { background: #216e39; }
.legend {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 8px;
  flex-wrap: wrap;
}
.legend .tip { margin-left: 12px; color: #24292f; }
.day-detail {
  margin-top: 10px;
  padding: 8px 10px;
  background: #f6f8fa;
  border-radius: 6px;
  font-size: 13px;
}
.stats {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
  gap: 12px;
}
.stats b { display: block; font-size: 22px; }
.muted { color: #656d76; font-size: 13px; }
</style>
