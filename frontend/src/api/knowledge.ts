import { api, apiData } from './client'

export type Document = {
  id: string
  title: string
  type: string
  raw_content: string
  normalized_content: string
  summary: string
  source_platform?: string | null
  is_favorite: boolean
  title_mark: number
  content_mark: number
  created_at: string
  updated_at: string
  tag_ids?: string[]
}

export type Tag = {
  id: string
  name: string
  parent_id?: string | null
  sort_order: number
  document_count: number
  children?: Tag[]
}

export async function listDocuments(params?: Record<string, string | number | boolean | undefined>) {
  return apiData<{ items: Document[]; pagination: Record<string, number> }>(
    api.get('/api/v1/documents', { params }),
  )
}

export async function getDocument(id: string) {
  return apiData<Document>(api.get(`/api/v1/documents/${id}`))
}

export async function createDocument(body: Partial<Document> & { title: string; type: string }) {
  return apiData<Document>(api.post('/api/v1/documents', body))
}

export async function upsertDocument(body: Partial<Document> & { title: string; type: string }) {
  return apiData<Document>(api.post('/api/v1/documents/upsert', body))
}

export async function getDocumentByTitle(title: string) {
  return apiData<Document>(api.get('/api/v1/documents/by-title', { params: { title } }))
}

export async function updateDocument(id: string, body: Partial<Document>) {
  return apiData<Document>(api.patch(`/api/v1/documents/${id}`, body))
}

export async function deleteDocument(id: string) {
  return apiData<{ deleted: boolean }>(api.delete(`/api/v1/documents/${id}`))
}

export async function setFavorite(id: string, fav: boolean) {
  if (fav) return apiData<Document>(api.post(`/api/v1/documents/${id}/favorite`))
  return apiData<Document>(api.delete(`/api/v1/documents/${id}/favorite`))
}

export async function setDocumentTags(id: string, tag_ids: string[]) {
  return apiData<Document>(api.put(`/api/v1/documents/${id}/tags`, { tag_ids }))
}

export async function listTags() {
  return apiData<{ items: Tag[] }>(api.get('/api/v1/tags'))
}

export async function tagTree() {
  return apiData<{ items: Tag[] }>(api.get('/api/v1/tags/tree'))
}

export async function createTag(name: string, parent_id?: string | null) {
  return apiData<Tag>(api.post('/api/v1/tags', { name, parent_id: parent_id || null }))
}

export async function deleteTag(id: string) {
  return apiData<{ deleted: boolean }>(api.delete(`/api/v1/tags/${id}`))
}

export async function searchDocuments(query: string) {
  return apiData<{ items: Document[]; pagination: Record<string, number> }>(
    api.post('/api/v1/search', { query, sort: 'relevance' }),
  )
}

export async function authMe() {
  return apiData<{ device: { id: string; name: string; platform: string } }>(api.get('/api/v1/auth/me'))
}

export type ApiKeyItem = {
  id: string
  device_id: string
  key_prefix: string
  status: string
  created_at: string
  revoked_at?: string | null
  device_name: string
  platform: string
}

export async function listApiKeys() {
  return apiData<{ items: ApiKeyItem[] }>(api.get('/api/v1/keys'))
}

export async function createApiKey(name: string, platform = 'web') {
  return apiData<{
    device: { id: string; name: string; platform: string }
    key: { id: string; key_prefix: string; status: string }
    api_key: string
    message: string
  }>(api.post('/api/v1/keys', { name, platform }))
}

export async function revokeApiKey(id: string) {
  return apiData<{ revoked: boolean; id: string }>(api.post(`/api/v1/keys/${id}/revoke`))
}

export async function uploadAttachment(documentId: string, file: File) {
  const fd = new FormData()
  fd.append('file', file)
  return apiData<Record<string, unknown>>(api.post(`/api/v1/documents/${documentId}/attachments`, fd))
}

export async function createRelation(from_document_id: string, to_document_id: string, relation_type: string) {
  return apiData<Record<string, unknown>>(
    api.post('/api/v1/relations', { from_document_id, to_document_id, relation_type }),
  )
}

export async function getDocumentRelations(id: string) {
  return apiData<{ outgoing: unknown[]; incoming: unknown[] }>(api.get(`/api/v1/documents/${id}/relations`))
}

export type Collection = {
  id: string
  title: string
  description: string
  created_at: string
  updated_at: string
}

export async function listCollections() {
  return apiData<{ items: Collection[] }>(api.get('/api/v1/collections'))
}

export async function createCollection(title: string, description = '') {
  return apiData<Collection>(api.post('/api/v1/collections', { title, description }))
}

export async function getCollection(id: string) {
  return apiData<{ collection: Collection; items: Array<{ document_id: string; sort_order: number; chapter_title?: string; included: boolean }> }>(
    api.get(`/api/v1/collections/${id}`),
  )
}

export async function putCollectionItems(
  id: string,
  items: Array<{ document_id: string; sort_order: number; chapter_title?: string; included?: boolean }>,
) {
  return apiData<{ items: unknown[] }>(api.put(`/api/v1/collections/${id}/items`, { items }))
}

export async function createExport(body: { collection_id: string; format: string; title?: string }) {
  return apiData<{ id: string; status: string; output_path?: string }>(api.post('/api/v1/exports', body))
}

export async function downloadExport(id: string) {
  const res = await api.get(`/api/v1/exports/${id}/download`, { responseType: 'blob' })
  return res.data as Blob
}

export type HeatmapDay = {
  date: string
  total: number
  by_category: Record<string, number>
}

export async function activityHeatmap(year?: number) {
  return apiData<{ year: number; days: HeatmapDay[]; total: number }>(
    api.get('/api/v1/activity/heatmap', { params: { year } }),
  )
}

export async function activitySummary(from?: string, to?: string) {
  return apiData<{
    total: number
    active_days: number
    current_streak: number
    longest_streak: number
    document_creates: number
    document_updates: number
    attachment_creates: number
    organize_count: number
    export_count: number
    by_category: Record<string, number>
    growth_by_day: HeatmapDay[]
  }>(api.get('/api/v1/activity/summary', { params: { from, to } }))
}

export async function activityLogs(page = 1, page_size = 20) {
  return apiData<{ items: Array<{ id: string; action: string; category: string; created_at: string; entity_id?: string }>; pagination: Record<string, number> }>(
    api.get('/api/v1/activity/logs', { params: { page, page_size } }),
  )
}

