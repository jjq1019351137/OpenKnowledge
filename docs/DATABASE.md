# OpenKnowledge 数据库设计

版本：V1.0  
对应规范：`PROJECT_SPEC.md` V1.0  
引擎：SQLite（WAL、Foreign Keys、Busy Timeout）  
ID：UUID（TEXT，RFC 4122 字符串）

---

## 1. 设计原则

1. 稳定全局唯一 ID（UUID）。
2. 合理 `created_at` / `updated_at`（ISO8601 文本或整数 Unix ms；实现统一一种，推荐 RFC3339 TEXT）。
3. 启用外键；删除知识时正确级联或显式清理关联。
4. 标签树形（`parent_id`），禁止三个固定层级字段。
5. 知识 ↔ 标签多对多。
6. 附件独立文件 + 元数据表。
7. 重要操作写入 `activity_logs`。
8. 知识版本历史 `document_versions`。
9. Schema 仅通过 migrations 变更。
10. 大文件不入库，只存路径与哈希。

### 1.1 建议 PRAGMA

```sql
PRAGMA foreign_keys = ON;
PRAGMA journal_mode = WAL;
PRAGMA busy_timeout = 5000;  -- 可配置，建议 ≥ 5000ms
PRAGMA synchronous = NORMAL; -- WAL 下常用；备份前可临时 FULL
```

---

## 2. ER 图

```mermaid
erDiagram
    devices ||--o{ api_keys : has
    documents ||--o{ document_tags : tagged
    tags ||--o{ document_tags : tags
    tags ||--o{ tags : parent_of
    documents ||--o{ attachments : has
    documents ||--o{ document_versions : versions
    documents ||--o{ document_relations : from
    documents ||--o{ document_relations : to
    documents ||--o{ collection_items : included
    collections ||--o{ collection_items : contains
    documents ||--o{ activity_logs : about
    devices ||--o{ activity_logs : actor
    collections ||--o{ export_tasks : exports

    documents {
        TEXT id PK
        TEXT title
        TEXT type
        TEXT raw_content
        TEXT normalized_content
        TEXT summary
        TEXT source_platform
        TEXT source_conversation_id
        TEXT source_url
        TEXT source_time
        INTEGER is_favorite
        TEXT created_at
        TEXT updated_at
        TEXT deleted_at
    }

    tags {
        TEXT id PK
        TEXT name
        TEXT parent_id FK
        INTEGER sort_order
        TEXT created_at
        TEXT updated_at
    }

    document_tags {
        TEXT document_id FK
        TEXT tag_id FK
        TEXT created_at
    }

    attachments {
        TEXT id PK
        TEXT document_id FK
        TEXT file_name
        TEXT stored_name
        TEXT relative_path
        TEXT mime_type
        INTEGER size_bytes
        TEXT content_hash
        TEXT category
        TEXT created_at
    }

    document_relations {
        TEXT id PK
        TEXT from_document_id FK
        TEXT to_document_id FK
        TEXT relation_type
        TEXT created_at
    }

    document_versions {
        TEXT id PK
        TEXT document_id FK
        INTEGER version_no
        TEXT title
        TEXT type
        TEXT raw_content
        TEXT normalized_content
        TEXT summary
        TEXT created_at
        TEXT created_by_device_id FK
    }

    collections {
        TEXT id PK
        TEXT title
        TEXT description
        TEXT created_at
        TEXT updated_at
    }

    collection_items {
        TEXT id PK
        TEXT collection_id FK
        TEXT document_id FK
        INTEGER sort_order
        TEXT chapter_title
        INTEGER included
    }

    devices {
        TEXT id PK
        TEXT name
        TEXT platform
        TEXT status
        TEXT last_seen_at
        TEXT created_at
        TEXT revoked_at
    }

    api_keys {
        TEXT id PK
        TEXT device_id FK
        TEXT key_prefix
        TEXT key_hash
        TEXT status
        TEXT created_at
        TEXT revoked_at
        TEXT rotated_from_id
    }

    activity_logs {
        TEXT id PK
        TEXT device_id FK
        TEXT action
        TEXT entity_type
        TEXT entity_id
        TEXT metadata_json
        TEXT created_at
    }

    export_tasks {
        TEXT id PK
        TEXT collection_id FK
        TEXT format
        TEXT status
        TEXT output_path
        TEXT error_message
        TEXT created_at
        TEXT finished_at
    }

    settings {
        TEXT key PK
        TEXT value
        TEXT updated_at
    }
```

---

## 3. 表定义

### 3.1 documents

| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | TEXT | PK | UUID |
| title | TEXT | NOT NULL | 标题 |
| type | TEXT | NOT NULL | 见内容类型枚举 |
| raw_content | TEXT | NOT NULL DEFAULT '' | 原始内容 |
| normalized_content | TEXT | NOT NULL DEFAULT '' | 规范化内容 |
| summary | TEXT | | 摘要 |
| source_platform | TEXT | | 如 chatgpt |
| source_conversation_id | TEXT | | 可空 |
| source_url | TEXT | | 可空 |
| source_time | TEXT | | 来源时间，可空 |
| is_favorite | INTEGER | NOT NULL DEFAULT 0 | 0/1 |
| title_mark | INTEGER | NOT NULL DEFAULT 0 | 0–3：无 / 标记 / 2次 / 3次（标题） |
| content_mark | INTEGER | NOT NULL DEFAULT 0 | 0–3：无 / 标记 / 2次 / 3次（内容） |
| created_at | TEXT | NOT NULL | |
| updated_at | TEXT | NOT NULL | |
| deleted_at | TEXT | | 软删可选；若硬删则依赖级联 |

**type 枚举**：`markdown` | `plain_text` | `code` | `image` | `mindmap` | `document` | `mixed`

**业务唯一键**：`title` 全局唯一（`idx_documents_title_unique`）；内部主键仍为 UUID。

索引建议：`updated_at`、`created_at`、`type`、`is_favorite`、`source_platform`、`title_mark`、`content_mark`。

迁移：`000004_marks`。

### 3.2 tags

| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | TEXT | PK | |
| name | TEXT | NOT NULL | 同父下唯一（见索引） |
| parent_id | TEXT | FK → tags.id ON DELETE RESTRICT | 根为 NULL |
| sort_order | INTEGER | NOT NULL DEFAULT 0 | |
| created_at / updated_at | TEXT | NOT NULL | |

唯一：`(parent_id, name)`（SQLite 中 NULL parent 需注意唯一语义，可用生成列或应用层校验）。

禁止删除仍被引用的标签，或提供「迁移子树后再删」策略（API 层明确）。

### 3.3 document_tags

| 列 | 类型 | 约束 |
|----|------|------|
| document_id | TEXT | PK, FK → documents ON DELETE CASCADE |
| tag_id | TEXT | PK, FK → tags ON DELETE CASCADE |
| created_at | TEXT | NOT NULL |

### 3.4 attachments

| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | TEXT | PK | |
| document_id | TEXT | FK → documents ON DELETE CASCADE | |
| file_name | TEXT | NOT NULL | 原始文件名（展示） |
| stored_name | TEXT | NOT NULL | 存储名（安全化） |
| relative_path | TEXT | NOT NULL | 相对 `/data/attachments` |
| mime_type | TEXT | | |
| size_bytes | INTEGER | NOT NULL | |
| content_hash | TEXT | NOT NULL | 如 SHA-256，用于去重 |
| category | TEXT | | images/documents/code/other |
| created_at | TEXT | NOT NULL | |

索引：`document_id`、`content_hash`。

去重策略（待确认）：仅提示重复 / 复用同一存储文件并增加引用计数。V1 建议：**按 hash 复用物理文件 + 多条元数据或引用表**；若过复杂，V1 可先「允许重复存储」，Phase 后续优化。见待确认问题。

### 3.5 document_relations

| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | TEXT | PK | |
| from_document_id | TEXT | FK CASCADE | |
| to_document_id | TEXT | FK CASCADE | |
| relation_type | TEXT | NOT NULL | 见枚举 |
| created_at | TEXT | NOT NULL | |

唯一：`(from_document_id, to_document_id, relation_type)`。  
双向查询：按 from 或 to 索引。

**relation_type**：`related` | `prerequisite` | `follow_up` | `same_project` | `alternative` | `supplement`

### 3.6 document_versions

每次文档内容更新写入一版快照（或「保存版本」显式触发；**推荐自动：更新前快照**）。

| 列 | 类型 | 说明 |
|----|------|------|
| id | TEXT PK | |
| document_id | TEXT FK CASCADE | |
| version_no | INTEGER | 从 1 递增 |
| title, type, raw_content, normalized_content, summary | | 快照 |
| created_at | TEXT | |
| created_by_device_id | TEXT FK SET NULL | 可空 |

唯一：`(document_id, version_no)`。  
保留策略：最近 N 版或按容量（settings 可配）；属实现细节，须可测。

### 3.7 collections / collection_items

**collections**：一次「文档组合」草稿或命名集合。

| 列 | 说明 |
|----|------|
| id, title, description, created_at, updated_at | |

**collection_items**：

| 列 | 说明 |
|----|------|
| id | PK |
| collection_id | FK CASCADE |
| document_id | FK RESTRICT 或 CASCADE（建议 RESTRICT 防误删仍在导出中的项，或 CASCADE 简化） |
| sort_order | 顺序 |
| chapter_title | 可选章节名 |
| included | 0/1 是否纳入导出 |

### 3.8 devices / api_keys

规范同时列出两表。推荐关系：

- **devices**：设备逻辑实体（名称、平台、状态、最后可见时间）
- **api_keys**：该设备的认证密钥（支持 rotate：旧 key revoke，新 key 同 device）

| devices | 说明 |
|---------|------|
| id | UUID |
| name | 如 Windows-PC |
| platform | windows/linux/macos/web/unknown |
| status | active / revoked |
| last_seen_at | 请求时更新 |
| created_at, revoked_at | |

| api_keys | 说明 |
|----------|------|
| id | key-id（CLI revoke/rotate 用） |
| device_id | FK |
| key_prefix | 明文前缀便于辨认，如 `ok_ab12` |
| key_hash | 不可逆哈希 |
| status | active / revoked |
| created_at, revoked_at | |
| rotated_from_id | 可选，指向旧 key |

规则：同一时刻一设备最多一个 `active` key（rotate 时事务内切换）。

### 3.9 activity_logs

| 列 | 说明 |
|----|------|
| id | UUID |
| device_id | 可空（系统任务） |
| action | 如 document.create / document.update / attachment.create / tag.move / export.run / collection.organize |
| entity_type / entity_id | 对象 |
| metadata_json | 额外信息（禁敏感 Key） |
| created_at | 热力图按日聚合 |

索引：`created_at`、`(action, created_at)`。

### 3.10 export_tasks

| 列 | 说明 |
|----|------|
| id | |
| collection_id | 可空（若支持临时选择集，可存 snapshot JSON 于扩展字段） |
| format | md/txt/html/json/docx/pdf/pptx/… |
| status | pending/running/succeeded/failed |
| output_path | 相对 exports/ |
| error_message | |
| created_at, finished_at | |

V1 若导出同步完成，仍写任务记录便于审计与日历统计。

### 3.11 settings

| 列 | 说明 |
|----|------|
| key | PK，如 `backup.retain_count` |
| value | TEXT（JSON 或标量） |
| updated_at | |

---

## 4. FTS5

建议虚拟表（示意）：

```sql
CREATE VIRTUAL TABLE documents_fts USING fts5(
  document_id UNINDEXED,
  title,
  body,
  code,
  tags,
  attachment_names,
  source_platform,
  tokenize = 'unicode61'  -- 最终 tokenizer 待确认，见风险
);
```

维护方式（二选一，实现阶段定一种并测试）：

1. 触发器同步  
2. 应用层在事务内写入  

删除文档时同步删 FTS 行。

---

## 5. 迁移

- 工具：建议 `golang-migrate` 或 embed 自研顺序 SQL。
- 目录：`backend/migrations/`
- 规则：只增不改已发布迁移；AI/开发改表必须加新迁移并更新本文档。

---

## 6. 删除与级联策略摘要

| 操作 | 行为 |
|------|------|
| 删除 document | CASCADE：document_tags、attachments 元数据、relations、versions；物理附件按「引用计数/孤儿清理」策略删除 |
| 删除 tag | 无子节点且确认后删；document_tags CASCADE |
| 撤销 device | device.status=revoked；其 api_keys 全部 revoked |
| 删除 collection | CASCADE items；进行中的 export_tasks 标记取消/失败 |

---

## 7. 与规范表清单对照

| 规范表名 | 本设计 |
|----------|--------|
| documents | ✓ |
| tags | ✓ |
| document_tags | ✓ |
| attachments | ✓ |
| document_relations | ✓ |
| collections | ✓ |
| collection_items | ✓ |
| devices | ✓ |
| api_keys | ✓ |
| activity_logs | ✓ |
| document_versions | ✓ |
| export_tasks | ✓ |
| settings | ✓ |
| （额外）documents_fts | FTS 虚拟表，规范要求全文搜索 |
