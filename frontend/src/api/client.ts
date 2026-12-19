import axios from 'axios'
import { getApiKey, getBaseURL } from '@/stores/auth'

export const api = axios.create({
  timeout: 30000,
})

api.interceptors.request.use((config) => {
  config.baseURL = getBaseURL()
  const key = getApiKey()
  if (key) {
    config.headers.Authorization = `Bearer ${key}`
  }
  return config
})

export type ApiEnvelope<T> = {
  success: boolean
  data?: T
  error?: { code: string; message: string }
  meta?: { request_id: string }
}

export async function apiData<T>(p: Promise<{ data: ApiEnvelope<T> }>): Promise<T> {
  const { data } = await p
  if (!data.success || data.data === undefined) {
    throw new Error(data.error?.message || '请求失败')
  }
  return data.data
}
