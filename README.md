# OpenKnowledge

私有化跨平台个人知识管理系统：保存 AI 对话与多格式资料，支持标签、关联、全文搜索、聚合导出与开发日历。

权威需求：`PROJECT_SPEC.md`  
规划文档：`docs/`  
AI 开发约束：`AGENTS.md`

## 技术栈

| 层 | 选型 |
|----|------|
| 后端 | Go + SQLite (WAL/FTS5) + REST |
| Web | Vue 3 + TypeScript + Vite + Element Plus |
| 桌面 | Wails v2（业务经 API，不直连 SQLite） |
| 部署 | Docker Compose（`/data` 持久化） |

## 快速开始（本地）

### 1. 后端

```powershell
cd backend
$env:OK_DATA_DIR="..\data"
$env:OK_HOST="127.0.0.1"
$env:OK_PORT="8080"
go run ./cmd/openknowledge migrate
go run ./cmd/openknowledge key create --device "Web" --platform web
go run ./cmd/openknowledge serve
```

请保存 CLI 打印的 `api_key`（只显示一次）。

### 2. Web

```powershell
cd frontend
npm install
npm run dev
```

打开 Vite 地址，粘贴 API Key（Base URL 可留空，走 `/api` 代理）。

### 3. 桌面（可选）

```powershell
cd desktop/frontend
npm install
npm run build
cd ..
wails dev
```

在设置中填写后端地址与 API Key。Windows 支持托盘菜单与全局快捷键。

### 4. Docker（需本机已装 Docker）

```powershell
cd deploy
docker compose up --build -d
docker exec -it openknowledge openknowledge key create --device "docker" --platform linux
```

CI 在 `main` / `v*` 标签推送时构建镜像并发布到：

- Docker Hub：`jjq19920608/openknowledge:latest`（及 semver）
- GHCR：`ghcr.io/jjq1019351137/openknowledge:latest`

需在仓库 Settings → Secrets 配置 `DOCKERHUB_USERNAME`、`DOCKERHUB_TOKEN`。

## 阶段进度

见 `docs/ROADMAP.md`。当前 V1 主路径：Phase 0–5 已实现；Phase 3 跨平台真机待补；Phase 6 AI 增强为可选扩展。

## 测试

```powershell
cd backend
go test ./...

cd ../frontend
npm run build
```

## 配置

| 变量 | 含义 | 默认 |
|------|------|------|
| `OK_HOST` / `OK_PORT` | 监听地址 | `127.0.0.1` / `8080` |
| `OK_DATA_DIR` | 数据根目录 | `./data` |
| `OK_PDF_FONT_PATH` | PDF 中文字体 TTF 路径 | 自动探测系统字体 |

## 许可

见 `LICENSE`（若尚未添加可按项目所有者决定补充）。
