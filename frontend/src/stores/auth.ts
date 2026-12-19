const KEY = 'ok_api_key'
const BASE = 'ok_base_url'

export function getApiKey(): string {
  return localStorage.getItem(KEY) || ''
}

export function setApiKey(key: string) {
  localStorage.setItem(KEY, key.trim())
}

export function clearApiKey() {
  localStorage.removeItem(KEY)
}

export function getBaseURL(): string {
  return localStorage.getItem(BASE) || ''
}

export function setBaseURL(url: string) {
  localStorage.setItem(BASE, url.replace(/\/$/, ''))
}

export function isConfigured(): boolean {
  return Boolean(getApiKey())
}
