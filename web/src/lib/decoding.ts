// The reader's decoding settings: how page photos are read, and their OpenRouter key (kept
// sealed on the server; only its last 4 characters ever come back).
import { api } from './api'

export type ReaderModel = { id: string; name: string; note?: string }

export type Decoding = {
  decoder: 'device' | 'openrouter'
  reader: { hasKey: boolean; hint?: string; model: string; keyLost?: boolean }
  /** The offered models the reader's key can use, in Settings order. */
  models: ReaderModel[]
  defaultModel: string
}

export const getDecoding = () => api<Decoding>('GET', '/settings/decoding')
export const saveDecoding = (change: { decoder?: Decoding['decoder']; model?: string; key?: string }) =>
  api<Decoding>('PUT', '/settings/decoding', change)
export const removeKey = () => api<Decoding>('DELETE', '/settings/key')

/** A model's name for people ("Gemini 3.5 Flash"), from the offered list, else its ID. */
export const modelName = (settings: Decoding | null, id?: string) =>
  (id && settings?.models.find((m) => m.id === id)?.name) || id?.replace(/^[^/]+\//, '') || ''
