// Kindle import: the Penqalam Kindle app on the reader's Android phone does the reading. Settings
// links it to this account with a one-time code, and shows how the last import went.
import { api } from './api'
import { repo } from './book/content'

export type KindleStatus = {
  enabled: boolean
  linked: boolean
  /** Unix seconds, 0 before the first import. */
  lastSyncAt: number
  lastBooks: number
  lastHighlights: number
}

export const getKindle = () => api<KindleStatus>('GET', '/kindle')
export const kindleCode = () => api<{ code: string }>('POST', '/kindle/code')
/** Makes the next sync read every book, including ones deleted from the library. */
export const readAllAgain = () => api<void>('POST', '/kindle/again')
export const unlinkKindle = () => api<void>('DELETE', '/kindle/link')

export const appDownload = `${repo}/releases/latest/download/penqalam-kindle.apk`

/** Opens the app with the code. Without the app, Android comes back to Settings, which says how to get it. */
export const openAppLink = (code: string, origin: string) =>
  `intent://link?code=${encodeURIComponent(code)}#Intent;scheme=penqalamkindle;package=com.penqalam.kindle;` +
  `S.browser_fallback_url=${encodeURIComponent(origin + '/settings?kindle=missing')};end`

/** iPads say they are Macs, but Macs have no touch screen. */
export function deviceKind(userAgent: string, touchPoints: number): 'android' | 'apple' | 'computer' {
  if (/Android/i.test(userAgent)) return 'android'
  if (/iPhone|iPad|iPod/.test(userAgent) || (/Macintosh/.test(userAgent) && touchPoints > 1)) return 'apple'
  return 'computer'
}

const count = (n: number, what: string) => `${n.toLocaleString('en')} new ${what}${n === 1 ? '' : 's'}`

export function lastSync(s: Pick<KindleStatus, 'lastSyncAt' | 'lastBooks' | 'lastHighlights'>): string {
  if (!s.lastSyncAt) return ''
  const day = new Date(s.lastSyncAt * 1000).toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })
  const added = [s.lastBooks && count(s.lastBooks, 'book'), s.lastHighlights && count(s.lastHighlights, 'highlight')].filter(Boolean)
  return `Last synced ${day}: ${added.join(', ') || 'nothing new'}`
}
