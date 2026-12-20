# OpenKnowledge Desktop（Phase 3 / Wails）

桌面端通过 REST API 访问同一后端，**不直连 SQLite**。

## 能力说明

| 平台 | 全局快捷键 | 悬浮窗 | 替代方案 |
|------|------------|--------|----------|
| Windows | Ctrl+Shift+Space / Ctrl+Shift+S | 支持（64×64 正方形瓷片，贴边吸附） | 应用菜单 / 托盘 |
| Debian GNOME Wayland | 默认关闭（暂缓验收） | 托盘代码已备 | 菜单「快速搜索 / 保存剪贴板」 |
| macOS | 需辅助功能授权（暂缓） | 能力位 | 菜单 + 权限引导文案 |

Windows 额外：横铺 800×600 / 竖向 400×600；新建与 1–3 次标记（标题唯一 Upsert）。

## 开发

先启动后端并创建 API Key，再：

```powershell
cd desktop/frontend
npm install
npm run build

cd ..
go mod tidy
wails dev
```

在应用「设置」中填写 `Server URL` 与 API Key。

## 构建

```powershell
cd desktop
wails build
```

产物位于 `build/bin/`。

## 配置文件

Windows：`%AppData%\OpenKnowledge\desktop.json`
