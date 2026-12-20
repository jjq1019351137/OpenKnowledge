# OpenKnowledge REST API 设计

版本：V1.0  
前缀：`/api/v1`  
格式：JSON  
认证：除明确公开接口外，均需 API Key

---

## 1. 通用约定

### 1.1 认证

```http
Authorization: Bearer <api_key>
```

或（实现二选一，选定后固定）：

```http
X-API-Key: <api_key>
```

**推荐**：`Authorization: Bearer`。

### 1.2 统一响应

成功：

```json
{
  "success": true,
  "data": {},
  "meta": {
    "request_id": "uuid"
  }
}
```

列表分页：

```json
{
  "success": true,
  "data": {
    "items": [],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 100,
      "total_pages": 5
    }
  },
  "meta": { "request_id": "uuid" }
}
```

失败：

```json
{
  "success": false,
  "error": {
    "code": "UNAUTHORIZED",
    "message": "Invalid API key"
  },
  "meta": { "request_id": "uuid" }
}
```

### 1.3 常见错误码

| code | HTTP | 含义 |
|------|------|------|
| UNAUTHORIZED | 401 | 缺少/无效 Key |
| FORBIDDEN | 403 | Key 已撤销或无权限 |
| NOT_FOUND | 404 | 资源不存在 |
| VALIDATION_ERROR | 400 | 参数校验失败 |
| CONFLICT | 409 | 冲突（唯一约束等） |
| PAYLOAD_TOO_LARGE | 413 | 上传超限 |
| UNSUPPORTED_MEDIA | 415 | 类型不允许 |
| RATE_LIMITED | 429 | 预留 |
| INTERNAL_ERROR | 500 | 服务器错误 |
| NOT_IMPLEMENTED | 501 | 未实现格式等 |

### 1.4 分页与排序

查询参数：`page`（默认 1）、`page_size`（默认 20，最大 100）、`sort`、`order`（`asc`|`desc`）。

### 1.5 时间

一律 ISO8601 / RFC3339 字符串，UTC 或带时区；前后端约定一种并写进实现。

---

## 2. 接口清单总览

| 模块 | 方法 | 路径 | 认证 | Phase |
|------|------|------|------|-------|
| Health | GET | `/api/v1/health` | 否 | 1 |
| Auth/Me | GET | `/api/v1/auth/me` | 是 | 1 |
| Devices | GET | `/api/v1/devices` | 是 | 1 |
| Devices | GET | `/api/v1/devices/{id}` | 是 | 1 |
| Devices | PATCH | `/api/v1/devices/{id}` | 是 | 1 |
| Devices | POST | `/api/v1/devices/{id}/revoke` | 是 | 1 |
| Documents | GET | `/api/v1/documents` | 是 | 2 |
| Documents | POST | `/api/v1/documents` | 是 | 2 |
| Documents | POST | `/api/v1/documents/upsert` | 是 | 2 |
| Documents | GET | `/api/v1/documents/by-title` | 是 | 2 |
| Documents | GET | `/api/v1/documents/{id}` | 是 | 2 |
| Documents | PATCH | `/api/v1/documents/{id}` | 是 | 2 |
| Documents | DELETE | `/api/v1/documents/{id}` | 是 | 2 |
| Documents | POST | `/api/v1/documents/{id}/favorite` | 是 | 2 |
| Documents | DELETE | `/api/v1/documents/{id}/favorite` | 是 | 2 |
| Documents | GET | `/api/v1/documents/{id}/versions` | 是 | 2 |
| Documents | GET | `/api/v1/documents/{id}/versions/{version_no}` | 是 | 2 |
| Tags | GET | `/api/v1/tags` | 是 | 2 |
| Tags | GET | `/api/v1/tags/tree` | 是 | 2 |
| Tags | POST | `/api/v1/tags` | 是 | 2 |
| Tags | PATCH | `/api/v1/tags/{id}` | 是 | 2 |
| Tags | DELETE | `/api/v1/tags/{id}` | 是 | 2 |
| Tags | POST | `/api/v1/tags/{id}/move` | 是 | 2 |
| Document Tags | PUT | `/api/v1/documents/{id}/tags` | 是 | 2 |
| Relations | GET | `/api/v1/relations` | 是 | 2 |
| Relations | POST | `/api/v1/relations` | 是 | 2 |
| Relations | DELETE | `/api/v1/relations/{id}` | 是 | 2 |
| Relations | GET | `/api/v1/documents/{id}/relations` | 是 | 2 |
| Attachments | POST | `/api/v1/documents/{id}/attachments` | 是 | 2 |
| Attachments | GET | `/api/v1/attachments/{id}` | 是 | 2 |
| Attachments | GET | `/api/v1/attachments/{id}/download` | 是 | 2 |
| Attachments | DELETE | `/api/v1/attachments/{id}` | 是 | 2 |
| Search | GET/POST | `/api/v1/search` | 是 | 2 |
| Collections | GET/POST | `/api/v1/collections` | 是 | 4 |
| Collections | GET/PATCH/DELETE | `/api/v1/collections/{id}` | 是 | 4 |
| Collection Items | PUT | `/api/v1/collections/{id}/items` | 是 | 4 |
| Exports | POST | `/api/v1/exports/preview` | 是 | 4 |
| Exports | POST | `/api/v1/exports` | 是 | 4 |
| Exports | GET | `/api/v1/exports/{id}` | 是 | 4 |
| Exports | GET | `/api/v1/exports/{id}/download` | 是 | 4 |
| Activity | GET | `/api/v1/activity/heatmap?year=` | 是 | 5 |
| Activity | GET | `/api/v1/activity/summary?from=&to=` | 是 | 5 |
| Activity | GET | `/api/v1/activity/logs` | 是 | 5 |
| Backup | POST | `/api/v1/backup` | 是 | 1+ |
| Backup | GET | `/api/v1/backup` | 是 | 1+ |
| Backup | POST | `/api/v1/backup/{id}/restore` | 是 | 1+ |
| Backup | POST | `/api/v1/backup/verify` | 是 | 1+ |
| Settings | GET/PUT | `/api/v1/settings` | 是 | 1+ |

> Key 管理：CLI 与 HTTP 均可。Web「Key 管理」页调用下列接口；明文 Key **仅创建响应返回一次**，库内只存哈希。

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/v1/keys` | 列表（前缀/设备/状态，无明文） |
| POST | `/api/v1/keys` | 创建：`{ "name", "platform" }` → 返回 `api_key` 明文一次 |
| POST | `/api/v1/keys/{id}/revoke` | 撤销（亦支持 `DELETE`） |

---

## 3. 模块详述

### 3.1 Health

`GET /api/v1/health`  
公开。返回服务状态、版本、时间；**不含**敏感配置。

```json
{
  "success": true,
  "data": {
    "status": "ok",
    "version": "0.1.0",
    "time": "2026-12-19T10:00:00Z"
  }
}
```

### 3.2 Auth

`GET /api/v1/auth/me`  
返回当前 Key 对应设备信息（id、name、platform、status）。

### 3.3 Devices

| 接口 | 说明 |
|------|------|
| `GET /api/v1/devices` | 设备列表 |
| `GET /api/v1/devices/{id}` | 详情 |
| `PATCH /api/v1/devices/{id}` | 改名等 |
| `POST /api/v1/devices/{id}/revoke` | 撤销设备及 Key |

CLI（非 HTTP，但属认证体系）：

```text
openknowledge key create [--device name] [--platform windows|linux|macos|web]
openknowledge key list
openknowledge key revoke <key-id>
openknowledge key rotate <key-id>
```

创建成功时 stdout 仅一次输出完整 Key。

### 3.4 Documents

**创建** `POST /api/v1/documents`

```json
{
  "title": "Debian Docker部署记录",
  "type": "markdown",
  "raw_content": "...",
  "normalized_content": "...",
  "summary": "",
  "source_platform": "chatgpt",
  "source_conversation_id": "",
  "source_url": "",
  "source_time": null,
  "tag_ids": ["uuid"],
  "is_favorite": false,
  "title_mark": 0,
  "content_mark": 0
}
```

规则：`normalized_content` 可由服务端根据类型生成；但 **不得覆盖破坏** 客户端显式提交的 `raw_content`。  
`title` 全局唯一；冲突返回 `409 CONFLICT`。  
`title_mark` / `content_mark`：0–3。

**按标题 Upsert** `POST /api/v1/documents/upsert`：同创建 body；存在则更新（标记字段仅在 >0 时写入以免误清）。

**按标题查询** `GET /api/v1/documents/by-title?title=`。

**列表** `GET /api/v1/documents`  
过滤：`type`、`is_favorite`、`tag_id`、`source_platform`、`q`、`title_mark`、`content_mark`。

**更新** `PATCH /api/v1/documents/{id}`：更新前写入 `document_versions`；可改 `title_mark` / `content_mark`。

**删除** `DELETE /api/v1/documents/{id}`：按 DATABASE 级联策略。

### 3.5 Tags

| 接口 | 说明 |
|------|------|
| `GET /api/v1/tags` | 扁平列表 + `document_count` |
| `GET /api/v1/tags/tree` | 树形 |
| `POST /api/v1/tags` | `{ name, parent_id, sort_order }` |
| `PATCH /api/v1/tags/{id}` | 改名/排序 |
| `DELETE /api/v1/tags/{id}` | 策略见 DATABASE |
| `POST /api/v1/tags/{id}/move` | `{ new_parent_id, sort_order }` 防成环 |
| `PUT /api/v1/documents/{id}/tags` | `{ tag_ids: [] }` 全量覆盖 |

### 3.6 Relations

```json
POST /api/v1/relations
{
  "from_document_id": "...",
  "to_document_id": "...",
  "relation_type": "prerequisite"
}
```

`GET /api/v1/documents/{id}/relations` 返回入边与出边。

### 3.7 Attachments

`POST /api/v1/documents/{id}/attachments`：`multipart/form-data`。

校验：大小限制、MIME/魔数、文件名安全、路径穿越、哈希。

`GET .../download`：鉴权后流式返回；禁止无 Key 的直接静态映射。

### 3.8 Search

推荐 `POST /api/v1/search`（条件复杂）：

```json
{
  "query": "docker wayland",
  "scope": "title",
  "tag_ids": ["..."],
  "tag_match": "all",
  "types": ["markdown", "mixed"],
  "is_favorite": null,
  "source_platform": "chatgpt",
  "created_from": null,
  "created_to": null,
  "sort": "relevance",
  "page": 1,
  "page_size": 20
}
```

`scope`：`title`（仅标题/唯一 ID：精确匹配优先，其次子串与文档 id）| `hybrid`（本地字符 bigram 向量，无外网模型）| `full`（FTS5 + 标题回退，默认）。  
`tag_match`：`all`（同时具备）| `any`。  
`sort`：`relevance` | `updated_at` | `created_at`。

预留：`GET /api/v1/search/semantic` → 云端语义模型；V1 用 `scope=hybrid` 做本地向量近似。

### 3.9 Collections & Exports

Collections：标准 CRUD + `PUT /api/v1/collections/{id}/items` 提交有序条目（含 chapter_title、included）。

Exports：

```json
POST /api/v1/exports
{
  "collection_id": "uuid",
  "format": "markdown",
  "options": {
    "title": "导出标题",
    "include_images": true,
    "include_code": true
  }
}
```

`format`：`markdown`|`txt`|`html`|`json`|`docx`|`pdf`|`pptx`（按 Phase 启用）。

### 3.10 Activity

| 接口 | 说明 |
|------|------|
| `GET /api/v1/activity/heatmap?year=2026` | 日粒度计数 |
| `GET /api/v1/activity/summary?from=&to=` | 周/月/年聚合参数 |
| `GET /api/v1/activity/logs` | 原始日志分页 |

数据必须来自 `activity_logs`。

### 3.11 Backup

| 接口 | 说明 |
|------|------|
| `POST /api/v1/backup` | 手动完整备份 |
| `GET /api/v1/backup` | 备份列表 |
| `POST /api/v1/backup/{id}/restore` | 恢复（高危，需确认参数） |
| `POST /api/v1/backup/verify` | 完整性检查（可对当前或指定备份） |

恢复接口须防误触（如 `confirm: true`）。

### 3.12 Settings

`GET /api/v1/settings`、`PUT /api/v1/settings`（白名单 key，防任意写入危险项）。

---

## 4. 兼容性

- 版本前缀 `/api/v1`；破坏性变更走 `/api/v2` 或协商延期。
- 修改接口必须同步更新本文件与测试。
- OpenAPI（Swagger）可在 Phase 1/2 生成，属实现增强，不替代本文件。
