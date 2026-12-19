# OpenKnowledge 文档聚合与导出设计

版本：V1.0  
对应规范：`PROJECT_SPEC.md` §4.8  
原则：统一中间文档结构；禁止为每种导出格式重复实现内容组合逻辑。

---

## 1. 目标

用户选择多条知识 → 调整顺序与章节 → 预览 → 导出为多种格式，并尽可能保留：

- 标题与章节结构
- 正文与 Markdown 语义
- 代码块
- 表格
- 图片（及可解析的附件引用）

---

## 2. 格式优先级

| 优先级 | 格式 | 阶段建议 |
|--------|------|----------|
| P0 | Markdown、TXT、HTML、JSON | Phase 4 必做 |
| P1 | DOCX、PDF、PPTX | Phase 4 必做（规范 Phase 4 列表含此三项） |
| P2 | CSV、EPUB、其他 | 后续 |

说明：规范 §10 Phase 4 未显式列出 HTML，但 §4.8 P0 包含 HTML。**本设计按 P0 含 HTML 执行**，与产品优先级一致。

---

## 3. 流水线

```text
Collection / 临时选择集
        │
        ▼
┌───────────────────┐
│ Document Assembler │  拉取 documents + 解析 normalized/raw 策略
└─────────┬─────────┘
          ▼
┌───────────────────┐
│ Intermediate Doc  │  统一 AST（JSON 可序列化）
└─────────┬─────────┘
          ▼
┌───────────────────┐
│ Format Exporter(s) │  md | txt | html | json | docx | pdf | pptx
└─────────┬─────────┘
          ▼
    /data/exports/<task_id>/...
```

Assembler **只做一次**；Exporter **只做渲染**。

---

## 4. 中间文档结构（Intermediate Document）

逻辑 JSON schema（实现可用 Go struct；导出 JSON 格式时可几乎原样写出）：

```json
{
  "version": "1.0",
  "title": "组合文档标题",
  "locale": "zh-CN",
  "created_at": "RFC3339",
  "source_collection_id": "uuid|null",
  "sections": [
    {
      "id": "sec-1",
      "heading": "第一章",
      "level": 1,
      "blocks": [
        {
          "type": "paragraph",
          "text": "段落文本"
        },
        {
          "type": "heading",
          "level": 2,
          "text": "小节"
        },
        {
          "type": "code",
          "language": "go",
          "code": "package main\n"
        },
        {
          "type": "table",
          "headers": ["A", "B"],
          "rows": [["1", "2"]]
        },
        {
          "type": "image",
          "alt": "架构图",
          "attachment_id": "uuid",
          "relative_path": "images/xxx.png",
          "mime_type": "image/png"
        },
        {
          "type": "list",
          "ordered": false,
          "items": ["a", "b"]
        },
        {
          "type": "raw_markdown",
          "markdown": "保留的 markdown 片段"
        },
        {
          "type": "document_ref",
          "document_id": "uuid",
          "title": "来源条目标题"
        }
      ]
    }
  ],
  "assets": [
    {
      "attachment_id": "uuid",
      "relative_path": "images/xxx.png",
      "mime_type": "image/png",
      "content_hash": "sha256:..."
    }
  ]
}
```

### 4.1 Block 类型（V1 最小集）

`paragraph` | `heading` | `code` | `table` | `image` | `list` | `raw_markdown` | `document_ref` | `horizontal_rule`

无法可靠解析的内容：落入 `raw_markdown` 或 `paragraph` 纯文本，**不得丢弃用户可见正文**。

### 4.2 内容来源优先级

1. 组装展示/导出优先使用 `normalized_content`（若为空则回退 `raw_content`）。
2. **永远不修改**库内 `raw_content`。
3. mixed 类型：按规范化结构拆 block；失败则整段 `raw_markdown`。

---

## 5. Assembler 职责

- 按 `collection_items.sort_order` 拉取 `included=1` 的文档
- 应用章节标题（item.chapter_title 或文档 title）
- 解析正文为 blocks
- 收集图片资产到 `assets`
- 生成可预览的 Intermediate Doc（API 可返回该 JSON 供前端预览）

---

## 6. Exporter 职责

| 格式 | 行为要点 |
|------|----------|
| Markdown | heading/列表/代码围栏/表格；图片用相对路径或导出包内路径 |
| TXT | 去格式纯文本；代码保留缩进 |
| HTML | 语义标签；图片嵌入或旁路文件；注意转义防 XSS（导出文件场景） |
| JSON | 输出 Intermediate Doc（或包一层 meta） |
| DOCX | 映射样式；图片嵌入 |
| PDF | 使用 gopdf + 系统 CJK TTF（可用 `OK_PDF_FONT_PATH` 覆盖）；无字体则导出失败并提示 |
| PPTX | 章节→幻灯片的启发式（一节一页或按 heading）；复杂布局不求完美 |

P1 格式允许依赖成熟库（许可兼容）；禁止擅自引入需联网的商业 API。

---

## 7. 导出包形态

建议：

```text
exports/<export_task_id>/
  ├── document.md          # 或 .docx / .pdf ...
  ├── assets/              # 图片等
  └── manifest.json        # format、哈希、生成时间
```

单文件格式（如 PDF）可仅一个文件 + manifest。

---

## 8. API 配合

见 `API.md`：

- Collections 管理选择与顺序
- `POST /api/v1/exports` 指定 format
- 预览：`POST /api/v1/exports/preview`（可选，返回 Intermediate Doc）—— 若实施则同步写入 API.md

异步：大文档可 `export_tasks` 后台生成；小文档可同步。状态机：`pending → running → succeeded|failed`。

---

## 9. 验收标准（导出）

- 导出文件可被对应软件打开
- 主要文字、代码块、表格不丢失
- 图片在 MD/HTML/DOCX/PDF 中可见或可溯源
- 同一 Collection 换格式不需重新选条（中间结构复用）
- 无 Key 无法下载导出产物

---

## 10. 非目标（V1）

- 完美还原思维导图为可编辑源文件
- PPT 设计师级版式
- 在线协作编辑导出稿
