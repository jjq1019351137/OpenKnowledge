# OpenKnowledge 桌面端说明（Phase 3）

对应：`PROJECT_SPEC.md` §3.3 / §4.7，`ARCHITECTURE.md` §9。

## 1. 架构

- 技术：Wails v2 + 轻量 Vue UI（`desktop/frontend`）
- 业务数据：仅 REST → 后端；本地只存 `server_url` / `api_key` / UI 偏好 / `layout_mode`
- 平台能力：`desktop/internal/platform` 接口，Windows / Linux / Darwin 分别实现

## 2. Windows 显示模式

| 模式 | 尺寸 | 顶栏 |
|------|------|------|
| 横铺 `landscape` | 800×600 | 标题栏 + 菜单 + 页签（始终置顶，给内容区留宽） |
| 竖向 `portrait` | 400×600 | 同上（竖向只改窗口尺寸，不再占左侧工具栏） |

标题栏右侧：横/竖/浮/最小化/隐藏。菜单字号与按钮偏小，优先内容区高度。  
配置写入 `%AppData%\OpenKnowledge\desktop.json`。

外观（Windows）：

- `glass_enabled`：透明玻璃窗体（Wails `WindowIsTranslucent`）
- `glass_blur`：毛玻璃 `backdrop-filter`
- `opacity`：30–100，实时调节
- 主页支持文本/代码导入、倒序追加；独立搜索栏调用 `/api/v1/search`
- 搜索：`搜索`=`scope=title`（仅标题）；`混合搜索`=`scope=hybrid`（本地字符 bigram 向量，无外网模型）
- 背景主题：`ui_theme`=`system|white|black|orange|pink`；标题栏「横」旁有白/黑快捷按钮
- 窗口置顶：`always_on_top`；标题栏「顶」切换（已取消悬浮球入口）
- 阅读：去编辑旁「倒序/正序」；导入/追加默认「自动」识别 GPT 混排（说明文字 + 命令/代码），只给代码段加围栏，阅读页可一键复制
- 阅读页可追加新内容（分割线 + 倒序置顶，与 Web 编辑一致）；` ``` ` 代码围栏渲染为深色代码框
- 编辑/阅读标题：下拉最近 15 个常用标题（按 `updated_at`），无需先搜索
- 编辑 CRUD：功能栏顶部「新建」= 空白标题+空白内容（记事本）；打开/保存/删除/建标题；选区「标代码/消围栏」手动补识别
- 从▼选标题=打开；标题空白时保存会提示先填写或选择标题

## 3. 悬浮窗（Windows）

- 标题栏「浮」或菜单「切换悬浮窗」进入无边框 **64×64 正方形瓷片**（非球体）
- 拖近屏幕边缘自动吸附并缩小为窥视条（peek）；点击窥视条展开，再点退出回主窗口
- 托盘「显示主窗口」也会退出悬浮窗

## 4. 新建与标记

- 标题为业务唯一 ID（后端 `title` UNIQUE + `/documents/upsert`）
- 按钮：新建、标记、2次标记、3次标记；可指定标记对象：标题 / 内容 / 两者
- Web「标记管理」页可高权限筛选与改标记

## 5. 默认快捷键

| 快捷键 | 行为 | Windows | Wayland | macOS |
|--------|------|---------|---------|-------|
| Ctrl+Shift+Space | 显示快速搜索 | 全局热键 | 不可用→菜单 | 需辅助功能权限 |
| Ctrl+Shift+S | 保存剪贴板 | 全局热键 | 不可用→菜单 | 需权限 |
| Esc（菜单绑定） | 隐藏窗口 | 可用 | 可用 | 可用 |

## 6. Wayland / macOS

Debian/macOS 真机适配**暂缓**；Linux 已具备托盘与剪贴板代码，待后续验收。  
Wayland：无全局热键时托盘/菜单替代即通过（已确认标准）。

## 7. 运行与构建

见 `desktop/README.md`。
