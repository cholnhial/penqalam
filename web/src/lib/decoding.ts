// The reader's decoding settings: how page photos are read, and their OpenAI key (kept sealed
// on the server; only its last 4 characters ever come back).
import { api } from './api'

export type Decoding = {
  decoder: 'device' | 'openai'
  openai: { hasKey: boolean; hint?: string; model: string; keyLost?: boolean }
  /** Models the reader's key can use, best first. */
  models: string[]
  defaultModel: string
}

export const getDecoding = () => api<Decoding>('GET', '/settings/decoding')
export const saveDecoding = (change: { decoder?: Decoding['decoder']; model?: string; key?: string }) =>
  api<Decoding>('PUT', '/settings/decoding', change)
export const removeOpenAIKey = () => api<Decoding>('DELETE', '/settings/openai-key')
