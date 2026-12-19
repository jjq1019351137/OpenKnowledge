# OpenKnowledge 架构设计

版本：V1.0  
对应规范：`PROJECT_SPEC.md` V1.0  
阶段：Phase 0（规划）

---

## 1. 架构目标

- 私有化、局域网、单用户多设备
- Go 后端 + SQLite 为唯一数据真相源
- Vue Web / Wails 桌面均通过 REST API 访问后端
- 模块化，便于 Phase 2–6 增量交付
- **禁止**客户端直接访问 SQLite

---

## 2. 逻辑架构

```text
┌─────────────────────────────────────────────────────────────┐
│                        客户端层                              │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────────┐  │
│  │ Web (Vue 3)  │  │ Desktop      │  │ 未来：浏览器扩展  │  │
│  │ Vite + EP    │  │ Wails + Vue  │  │ （非 V1）         │  │
│  └──────┬───────┘  └──────┬───────┘  └────────┬─────────┘  │
│         │  REST/JSON      │  REST/JSON        │             │
└─────────┼─────────────────┼───────────────────┼─────────────┘
          │                 │                   │
          └────────────┬────┴───────────────────┘
                       ▼
┌─────────────────────────────────────────────────────────────┐
│                   Go Backend (Docker)                        │
│  HTTP API ── Auth(API Key) ── Services ── Repositories       │
│       │              │                                         │
│       ▼              ▼                                         │
│  SQLite(+FTS5)   /data/attachments|exports|backups|logs      │
└─────────────────────────────────────────────────────────────┘
```

### 2.1 关键边界

| 组件 | 职责 | 不负责 |
|------|------|--------|
| `backend/` | 业务、认证、存储、导出、备份、CLI | UI、系统托盘 |
| `frontend/` | Web UI、知识管理交互 | 本地 DB、系统级能力 |
| `desktop/` | 托盘/快捷键/悬浮球/剪贴板/拖拽；嵌入或复用 Vue UI | 独立业务库；直连 SQLite |
| `deploy/` | Compose、配置样例 | 业务逻辑 |

### 2.2 桌面端与后端关系（定稿建议）

桌面端是**厚客户端壳 + 薄原生能力**：

1. UI 与 Web 共用同一套 Vue 业务页面（或共享 package）。
2. 业务数据一律调用局域网后端 `/api/v1/*`。
3. Wails Go 层仅提供：托盘、快捷键、悬浮窗、剪贴板、本地文件选择、窗口显隐等。
4. 桌面端本地仅保存：服务器地址、设备 API Key（安全存储）、UI 偏好；**不保存知识库副本作为真相源**。

> 若未来需要离线缓存，属架构扩展，须单独评审；V1 不实现。

---

## 3. 技术选型及理由

| 层 | 选型 | 理由 |
|----|------|------|
| 后端语言 | Go | 规范指定；静态二进制、Docker 友好、并发模型适合 API |
| DB | SQLite + WAL | 单机私有化足够；运维简单；FTS5 内置全文检索 |
| API | REST + JSON | 前后端分离、多端统一、易测 |
| 前端 | Vue 3 + TS + Vite + Element Plus | 规范指定；组件生态成熟 |
| 桌面 | Wails | Go + WebView；与后端同语言栈；可出 Win/Linux/macOS 包 |
| 部署 | Docker Compose | 持久化卷、可重建、与规范目录一致 |

**不允许擅自替换**：Go 后端、Vue 前端、SQLite。重大变更须先说明理由并等待确认。

---

## 4. 后端模块划分（建议）

```text
backend/
├── cmd/openknowledge/     # 主程序 + CLI (key/migrate/backup)
├── internal/
│   ├── config/
│   ├── server/            # HTTP 路由、中间件
│   ├── auth/              # API Key 校验
│   ├── device/
│   ├── document/
│   ├── tag/
│   ├── relation/
│   ├── attachment/
│   ├── search/            # FTS5
│   ├── collection/        # 文档组合草稿
│   ├── export/            # 中间结构 + 各格式导出器
│   ├── activity/
│   ├── backup/
│   ├── settings/
│   ├── storage/           # 附件文件系统
│   └── db/                # 连接、迁移、事务
├── migrations/
└── Dockerfile
```

原则：业务逻辑在 `internal/<domain>`；禁止把全部逻辑堆进单个 `main.go`。

---

## 5. 数据与文件布局

容器内（持久化卷挂载到宿主机）：

```text
/data/
├── database/knowledge.db
├── attachments/{images,documents,code,other}/
├── exports/
├── backups/
└── logs/
```

- 结构化数据 → SQLite  
- 大文件 → 附件目录（库中存元数据 + 相对路径 + 哈希）  
- 导出产物 → `exports/`（可设保留策略）  
- 备份 → `backups/`（库 + 附件一致性打包）

容器重建不得丢数据（依赖卷挂载）。

---

## 6. 认证与请求流

```text
Client ── Authorization: Bearer <api_key> ──► Middleware
                                              │
                    公开：GET /api/v1/health   │
                    其余：哈希比对 devices/api_keys
                                              ▼
                                           Handler → Service → DB/FS
```

- Key 由 CLI 创建，仅创建时回显明文一次。
- 服务端存哈希（建议 Argon2id 或 bcrypt；具体见 SECURITY.md）。
- 撤销后中间件立即拒绝。

---

## 7. 搜索架构

```text
写入/更新 document
    → 事务写主表
    → 同步维护 FTS5 虚拟表（触发器或应用层）
    → 提交

查询
    → FTS5 召回 + 过滤（标签/时间/类型/收藏/平台）
    → 排序（bm25 / updated_at / created_at）
```

语义搜索：仅预留接口形状，V1 不接模型。

---

## 8. 导出架构

```text
选中 documents (+ 顺序/章节)
    → Document Assembler
    → Intermediate Document (统一 AST/JSON)
    → Format Exporter (md|txt|html|json|docx|pdf|pptx|…)
    → 文件写入 exports/ + 可选 download API
```

详见 `EXPORT.md`。

---

## 9. Wails 跨平台实现差异

规范要求：**不得假设**三平台系统交互能力相同。  
桌面能力抽象为接口，各平台分别实现并测试。

### 9.1 能力矩阵（V1 目标）

| 能力 | Windows | Debian GNOME Wayland | macOS | 说明 |
|------|---------|----------------------|-------|------|
| 系统托盘 | 成熟 | 可用（AppIndicator/StatusNotifier） | 可用 | Wayland 下依赖门户/扩展生态，需真机验证 |
| 全局快捷键 | 较完整 | **受限** | 需辅助功能权限 | Wayland 全局快捷键不可靠；须备选 |
| 悬浮球/置顶小窗 | 可行 | **受限** | 可行 | Wayland 无传统 always-on-top 全局 overlay 保证 |
| 剪贴板读 | 可行 | 可行（焦点/门户限制需测） | 需权限 | 快捷键触发时剪贴板读取策略要分平台 |
| 文件拖拽 | 可行 | 可行 | 可行 | WebView 内拖拽为主 |
| 后台驻留 | 托盘常驻 | 托盘常驻 | Dock/托盘 | 统一「关窗不退出」 |
| 安装包 | EXE | DEB | APP/DMG | CI 分平台构建 |

### 9.2 平台策略

#### Windows

- 托盘 + 全局热键（RegisterHotKey 或 Wails/第三方封装）优先完整实现建议快捷键。
- 悬浮球：独立小窗 / frameless + TopMost。
- 安装：Inno Setup / NSIS 等（实现阶段选定，保持可卸载与数据外置）。

#### Debian GNOME + Wayland（硬性兼容）

- **不得**要求切换 X11、KDE 或其他桌面。
- 全局快捷键：优先尝试；若系统策略阻止，**必须**提供替代：
  - 托盘菜单项「打开搜索 / 保存剪贴板」
  - 应用内快捷键（窗口聚焦时）
  - 可选：GNOME 扩展说明（非强制依赖）
- 悬浮球：若无法实现真正全局置顶浮层，降级为：
  - 托盘快速操作
  - 紧凑快速面板窗口（用户主动唤起）
- 所有降级须在 UI 与文档中明示「本平台能力说明」。

#### macOS

- 全局快捷键与辅助功能 / 输入监控权限需引导用户授权。
- 悬浮球与状态栏菜单并存；遵循 macOS HIG（避免强行模仿 Windows 行为导致审核/体验问题）。
- 公证与签名在发布阶段处理；开发阶段可用未签名构建自测。

### 9.3 抽象接口（建议）

```text
platform.Tray
platform.Hotkey
platform.FloatingBall
platform.Clipboard
platform.WindowController
```

启动时探测能力 → 功能开关表 → UI 只展示可用操作。

### 9.4 共享前端策略

推荐：

```text
frontend/          # 可独立部署的 Web SPA
desktop/           # Wails；embed 构建产物或 workspace 引用 frontend
```

- 开发：Web 用 Vite；Desktop 用 Wails dev，API 指向同一后端。
- 避免两套业务 UI 分叉；平台差异隔离在 `desktop` 原生层与少量适配组件。

---

## 10. SQLite 并发、备份与恢复

### 10.1 并发模型

多设备并发 = **多个 HTTP 客户端 → 单个后端进程 → 单个 SQLite 文件**。

| 措施 | 说明 |
|------|------|
| WAL | 读写并发更好；读者不堵短写 |
| Busy Timeout | 建议 5s–30s，避免立刻 SQLITE_BUSY |
| 连接策略 | 建议：写操作串行化（单写连接或互斥）；只读可多连接 |
| 事务 | 多表变更（文档+标签+FTS+附件元数据）必须同事务 |
| 超时与重试 | 服务层对 BUSY 有限次退避重试并打日志 |
| 禁止 | 多进程多写同一 DB（如再挂一个直接操作 DB 的工具长期运行） |

**不采用**：客户端直连 SQLite、多机挂载同一 DB 文件（NFS 上 SQLite）。

两台设备同时访问：经 API 排队写；验收见 TEST_PLAN。

### 10.2 备份方案

| 类型 | 内容 | 方式 |
|------|------|------|
| DB 备份 | `knowledge.db` | 使用 SQLite Online Backup API 或 `.backup`；**禁止**在 WAL 模式下直接复制主文件而不 checkpoint |
| 附件备份 | `/data/attachments` | 与某次 DB backup 的快照 ID 关联 |
| 完整备份 | DB + 附件 + 清单 | 打成目录或归档（如 tar），含 `manifest.json`（时间、版本、文件哈希） |
| 定时 | 配置 cron/内置调度 | 保留最近 N 份；失败告警写日志 |
| 手动 | API / CLI | 触发同上 |

备份一致性：

1. 开始备份 → 记录 `backup_id`
2. DB online backup 完成
3. 附件目录基于同一时刻策略复制（或短暂写锁/只读窗口，实现阶段选定）
4. 写 manifest（DB schema version、文件列表哈希）
5. 原子 rename 到 `backups/<id>/`

### 10.3 恢复方案

1. 校验 manifest 与文件哈希
2. 停止写入（维护模式或停服务）
3. 恢复 DB 与附件到 `/data`
4. 完整性检查：外键、孤儿附件、FTS 与主表一致性（可重建 FTS）
5. 恢复服务；冒烟：登录设备、读文档、下附件

### 10.4 完整性检查

- `PRAGMA foreign_key_check`
- 附件路径存在性与 size/hash 比对
- FTS 行数/抽样查询
- 可选：`PRAGMA integrity_check`

---

## 11. 部署架构

```text
宿主机
  docker compose（deploy/Dockerfile：Node 构建 SPA + Go API）
    └── openknowledge
          OK_STATIC_DIR=/app/web  → 同源托管 Vue SPA + /api/v1
          volumes: ./data → /data
          ports: 局域网访问（如 8080:8080；生产可收紧到具体网卡）
```

建议：

- 私有化局域网可绑 `8080:8080`；公网暴露须配合反向代理与 HTTPS（见 SECURITY.md）
- `backend/Dockerfile` 仍为 API-only；完整私有化部署用 `deploy/Dockerfile`

---

## 12. Phase 依赖关系

```text
Phase 0 文档
    → Phase 1 后端基础（Docker/DB/Auth）
        → Phase 2 Web 知识库（依赖 Auth + API）
            → Phase 3 桌面（依赖同一 API）
            → Phase 4 导出（依赖文档/附件）
            → Phase 5 日历（依赖 activity_logs）
                → Phase 6 AI 增强（可选）
```

Phase 3 与 4 可部分并行，但均不得跳过各自测试验收。

---

## 13. 规范审查中发现的问题（不改核心方向）

详见本阶段交付摘要；此处仅列架构相关项：

1. **Phase 4 与导出优先级**：规范 §4.8 P0 含 HTML，§10 Phase 4 列表未写 HTML —— 规划按 **P0 含 HTML** 执行。
2. **devices / api_keys**：规范两表并列；建议 1 设备 : 1 有效 Key 或 Key 从表，见 DATABASE.md。
3. **中文 FTS**：默认分词对中文弱，属技术风险，不改 SQLite 选型，需 tokenizer 方案确认。
4. **Wayland 能力降级**：属预期差异，不改为「强制 X11」。

---

## 14. 相关文档

- `DATABASE.md` — ER 与表结构  
- `API.md` — 接口清单  
- `SECURITY.md` — 认证与威胁面  
- `EXPORT.md` — 中间文档  
- `ROADMAP.md` — 阶段任务  
