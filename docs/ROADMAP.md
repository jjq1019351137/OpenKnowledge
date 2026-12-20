# OpenKnowledge 开发路线图

版本：V1.0  
状态：V1 主路径完成；Phase 6 已放弃；Docker 远程验收已通过（192.168.10.88）  

规则：逐模块实现 → 测试 → 验收；不跳过测试。

### Phase 0 确认的默认决策（2026-12-19，「继续」进入 Phase 1）

| 项 | 决策 |
|----|------|
| FTS 中文 | Phase 2 先用 `unicode61`；不足再评估本地分词 |
| 附件去重 | V1 允许重复存盘；后续可按 hash 优化 |
| Key 创建 | 仅 CLI（HTTP 不创建 Key） |
| 文档删除 | 硬删除 + CASCADE（`deleted_at` 暂不启用） |
| Wayland 验收 | 无全局热键/真悬浮球时，托盘+应用内替代可用即通过 |
| 版本历史 | 每次 PATCH 自动快照；默认保留最近 50 版 |
| 桌面前端 | embed 构建产物（实现 Phase 3 时落地） |

---

## 1. 总览

| Phase | 名称 | 状态 | 依赖 |
|-------|------|------|------|
| 0 | 项目规划 | ✅ 已确认 | — |
| 1 | 后端基础 | ✅ 本地已验收 | Phase 0 确认 |
| 2 | Web 知识库 | ✅ 已实现 | Phase 1 验收 |
| 3 | 桌面客户端 | 🟡 Windows 可构建；跨平台真机待测 | Phase 2 验收（API 稳定） |
| 4 | 文档聚合与导出 | ✅ 已实现 | Phase 2 验收 |
| 5 | 开发日历 | ✅ 已实现 | activity 埋点（Phase 2 起已写入） |
| 6 | AI 增强 | ❌ 已放弃 | 所有者确认不做 |

Phase 3 与 Phase 4 在 Phase 2 完成后可串行或有限并行，但各自必须独立测试验收。

---

## 2. Phase 0：项目规划

### 交付物

- [x] `docs/PRD.md`
- [x] `docs/ARCHITECTURE.md`
- [x] `docs/DATABASE.md`（含 ER）
- [x] `docs/API.md`（含接口清单）
- [x] `docs/SECURITY.md`
- [x] `docs/EXPORT.md`
- [x] `docs/TEST_PLAN.md`
- [x] `docs/ROADMAP.md`
- [x] `AGENTS.md`
- [x] 所有者确认（对话「继续」进入 Phase 1，默认决策见上文）

### 退出标准

所有者确认后进入 Phase 1。**本阶段不开发完整业务功能。** ✅

---

## 3. Phase 1：后端基础

### 任务列表

1. 初始化 `backend/` Go module 与目录骨架  
2. 配置加载（端口、数据目录、上传限制等）  
3. SQLite 连接：WAL、FK、busy_timeout  
4. 迁移框架 + 初始表（devices、api_keys、settings 等最小集；可为后续表预留同批或分批迁移）  
5. HTTP 框架、统一响应、request_id 中间件  
6. API Key 认证中间件  
7. CLI：`key create|list|revoke|rotate`  
8. `GET /health`、`GET /auth/me`、devices 只读/撤销  
9. Dockerfile + `deploy/docker-compose.yml` + `/data` 卷  
10. 备份/校验 API 或 CLI 最小实现（可与后阶段加深）  
11. 单元/集成测试与验收（见 TEST_PLAN Phase 1）

### 验收摘要

Docker 可启动，数据库持久化，Key 认证有效。

### Phase 1 完成记录（2026-12-19）

- `go test ./...` 通过（auth / device / server）
- 本地冒烟：migrate、key create、health、auth/me、无效 Key→401、backup+verify、revoke 后→401
- WAL + foreign_keys 在 health 中可见为开启
- Docker 验收已在远程完成（见下文「远程 Docker 验收」）

---

## 4. Phase 2：Web 知识库

### 任务列表

1. 初始化 `frontend/` Vue3+TS+Vite+Element Plus  
2. Documents CRUD + mixed + raw/normalized  
3. Tags 树与多对多  
4. Relations  
5. Attachments 存储与下载鉴权  
6. FTS5 搜索 API + UI  
7. Favorites、来源字段、versions  
8. activity_logs 埋点（为 Phase 5 铺路）  
9. Web 闭环 E2E/手工验收  

### 验收摘要

Web 可独立完成知识管理。

### Phase 2 实现记录（2026-12-19）

- 迁移 `000002_knowledge`：documents / tags / relations / attachments / versions / FTS5
- 后端 API：文档 CRUD、收藏、标签、关联、附件上传下载、搜索、版本历史、activity 埋点
- `go test ./...` 通过（含 knowledge 流程集成测试）
- 前端 Vue3：Setup(Key)、列表/新建编辑/详情、标签、搜索；`npm run build` 通过
- 已知限制：中文 FTS 为 unicode61；关联 UI 仅展示；附件需先保存文档再上传

---

## 5. Phase 3：桌面客户端

### 任务列表

1. Wails 工程与共享前端策略落地  
2. 平台抽象：Tray / Hotkey / FloatingBall / Clipboard  
3. Windows 完整实现与测试  
4. Debian GNOME Wayland 实现 + 降级策略与测试  
5. macOS 实现、权限引导与测试  
6. 打包：EXE / DEB / APP|DMG  
7. 三平台验收记录  

### 验收摘要

三平台分别真实运行测试通过（含文档化的能力降级）。

### Phase 3 实现记录（2026-12-19）

- `desktop/` Wails v2 工程：设置、剪贴板保存、快速搜索页、能力面板
- `internal/platform`：Windows 全局热键 + 剪贴板；Linux Wayland 默认降级；macOS 能力说明
- 关窗隐藏（`HideWindowOnClose`），应用菜单提供搜索/保存剪贴板/退出
- `go test ./internal/platform` 通过；前端 `npm run build` 通过
- 文档：`docs/DESKTOP.md`、`desktop/README.md`
- Windows：`wails build` 产物可用；悬浮球贴边吸附、双布局、标记 Upsert 已合入（2026-12-19）
- Web 编辑器：工具栏、代码块复制、5 种分割线±时间戳、同标题追加倒序、搜索橙底高亮（2026-12-19）
- Win 桌面：紧凑工具栏；搜索=`title` / 混合搜索=`hybrid`（本地向量）；背景 system/白/黑/橙/粉 + 标题栏白黑快捷（2026-12-20）
- 标题搜索：精确唯一标题/id + 子串（CJK）；编辑「新建标题」仅创建不覆盖（2026-12-20）
- **暂缓**：Debian / macOS 真机验收

---

## 6. Phase 4：文档聚合与导出

### 任务列表

1. Collections / items API 与 UI  
2. Intermediate Document + Assembler  
3. P0 Exporters：MD、TXT、HTML、JSON  
4. P1 Exporters：DOCX、PDF、PPTX  
5. 预览与下载鉴权  
6. 导出相关测试与验收  

### 验收摘要

导出文件可打开；正文/代码/图片基本完整；组合逻辑不双写。

### Phase 4 实现记录（2026-12-19）

- 迁移 `000003_export`：collections / collection_items / export_tasks
- Assembler → Intermediate Document → 各格式 Exporter（禁止双写组合逻辑）
- P0：markdown / txt / html / json；P1：docx / pdf / pptx
- API：collections CRUD、items 替换、exports preview/create/get/download
- Web：`/export` 聚合导出页
- `go test ./internal/export` 覆盖七种格式；`npm run build` 通过
- PDF 中文：已改为 gopdf + 系统 TTF（可用 `OK_PDF_FONT_PATH`）；见 V1 打磨记录

---

## 7. Phase 5：开发日历

### 任务列表

1. 补齐 activity 动作类型与统计查询  
2. 热力图 UI  
3. 周/月/年汇总、连续活跃、增长曲线  
4. 与真实日志一致性测试  

### 验收摘要

统计与真实操作一致；无伪造。

### Phase 5 实现记录（2026-12-19）

- API：`/activity/heatmap`、`/activity/summary`、`/activity/logs`
- 分类：新增/修改知识、附件、整理分类、导出（均映射自真实 action）
- 连续活跃天数、最长连续、增长按日序列
- Web：`/calendar` GitHub 风格热力图 + 汇总卡片 + 最近日志
- `go test ./internal/activity` 通过；禁止定时伪造活动

---

## 8. Phase 6：AI 增强 — 已放弃

所有者确认不做。保留 SPEC 中的远期设想仅作参考，仓库内不实现。

---

## 9. 里程碑检查方式

每阶段结束更新本文件：

- 状态：⬜ → 🟡 → ✅  
- 记录验收日期、测试摘要链接或命令、已知问题  

---

## 10. 远程 Docker 验收（2026-12-19）

主机：`jjq@192.168.10.88`，目录：`/home/jjq/OpenKnowledge`  
脚本：`OK_REMOTE_PASSWORD=... python scripts/remote_docker_accept.py`（本机不跑 Docker）

结果：

- 远程安装 `docker.io` + Compose 插件，`docker compose up --build -d` 成功
- `/api/v1/health` 正常（WAL + foreign_keys）
- 容器内 `key create` → `auth/me` 鉴权通过
- `docker compose restart` 后 health + 原 Key 仍有效（`/data` 卷持久化）
- 无效 Key → HTTP 401

服务绑定：`0.0.0.0:8080`。`deploy/Dockerfile` 同源托管 SPA + API；访问 `http://<host>:8080/`（Setup 页）与 `/api/v1/health`。

## 11. 当前阻塞

- Phase 3 跨平台真机（Debian/macOS 托盘与热键）仍待测  
- 待确认问题见交付摘要（FTS 中文、附件去重、HTTP 建 Key、Wayland 降级接受标准等）  
