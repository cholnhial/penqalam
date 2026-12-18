// The reader's decoding settings: how page photos are read, and their OpenRouter key (kept
// sealed on the server; only its last 4 characters ever come back).
import { api } from './api'

export type ReaderModel = { id: string; name: string; note?: string }

/** Penqalam's free reader: the community key, which reads before the reader's own. */
export type Community = {
  on: boolean
  model?: string
  modelName?: string
  /** Pages a reader may read with it each day (UTC), and how many are left today. */
  daily?: number
  left: number
  /** A page read now would go to it: pages left, and credit in its account. */
  available: boolean
}

export type Decoding = {
  /** 'openrouter': read with AI (the free reader, then the reader's own key); 'device': the phone only. */
  decoder: 'device' | 'openrouter'
  reader: { hasKey: boolean; hint?: string; model: string; keyLost?: boolean }
  /** The offered models the reader's key can use, in Settings order. */
  models: ReaderModel[]
  defaultModel: string
  community: Community
}

/** Pages go to an AI model (the free reader or the reader's own key) before the phone. */
export const readsWithAI = (s: Decoding | null) => s?.decoder === 'openrouter' && (s.reader.hasKey || !!s.community?.on)

export const getDecoding = () => api<Decoding>('GET', '/settings/decoding')
export const saveDecoding = (change: { decoder?: Decoding['decoder']; model?: string; key?: string }) =>
  api<Decoding>('PUT', '/settings/decoding', change)
export const removeKey = () => api<Decoding>('DELETE', '/settings/key')

/** A model's name for people ("Gemini 3.5 Flash"), from the offered list, else its ID. */
export const modelName = (settings: Decoding | null, id?: string) =>
  (id && settings?.models.find((m) => m.id === id)?.name) ||
  (id && id === settings?.community?.model && settings.community.modelName) ||
  id?.replace(/^[^/]+\//, '') ||
  ''
