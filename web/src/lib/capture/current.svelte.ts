// The page open in Capture. Only highlights are saved to the server; the page itself (its text
// and photo) stays on this device, open until the reader photographs another page, so they can
// come back and keep highlighting. Kept in memory, and in IndexedDB so a reload doesn't lose it.
import type { BlockKind, PageDoc, Turn } from './doc'
import type { Passage } from './types'
import type { HighlightColor } from '../highlightColor'

export type SaveState = 'saving' | 'saved' | 'error'

/** The part of a passage from the pages before this one. `from` is its first page ('' when
 * unknown); `kind` is the block it broke off in, to tell a new paragraph from the rest of one. */
export type Lead = { text: string; from: string; kind: BlockKind }

/** A highlight on the open page, with what the server knows of it. `start` and `end` are words of
 * this page; `lead` is what came before them, when it began on an earlier one. */
export type OpenPassage = Passage & { serverId?: number; state: SaveState; lead?: Lead }

/** A passage carried over from the last page, until the reader says where it ends. What it has so
 * far is saved as highlight `serverId`, from `pages`, the last of them `last`. `offered`: the app
 * thought it carries on, as its ink runs to the foot of the page; the reader didn't say so. */
export type Carry = Lead & { id: string; serverId?: number; pages: string; color?: HighlightColor; last?: string; offered?: boolean }

export type OpenPage = {
  bookId: number
  doc: PageDoc
  /** The photo, upright, as a JPEG. */
  photo: Blob
  passages: OpenPassage[]
  /** As printed; '' when unknown. Saved with each highlight. */
  pageNumber: string
  stats: { ms: number; firstRun: boolean; turned: Turn }
  notice: string
  /** The passage that carries on to the next page: the next photo is that page. */
  continues?: string
  /** `continues` is the app's guess, from a lifted highlight that runs to the foot of the page. */
  offered?: boolean
  /** Highlighter marks were looked for: how many were found, and how many the book had already. */
  lift?: { found: number; had: number }
  carry?: Carry
}

export const current = $state<{ page: OpenPage | null; loaded: boolean }>({ page: null, loaded: false })

const DB = 'penqalam-capture'
const STORE = 'open'
const KEY = 'page'

function open(): Promise<IDBDatabase> {
  return new Promise((ok, fail) => {
    const req = indexedDB.open(DB, 1)
    req.onupgradeneeded = () => req.result.createObjectStore(STORE)
    req.onsuccess = () => ok(req.result)
    req.onerror = () => fail(req.error)
  })
}

async function run<T>(mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await open()
  try {
    return await new Promise<T>((ok, fail) => {
      const req = fn(db.transaction(STORE, mode).objectStore(STORE))
      req.onsuccess = () => ok(req.result)
      req.onerror = () => fail(req.error)
    })
  } finally {
    db.close()
  }
}

/** Loads the open page from IndexedDB, once per app start. */
export async function loadCurrent(): Promise<void> {
  if (current.loaded) return
  try {
    const page = await run<OpenPage | undefined>('readonly', (s) => s.get(KEY))
    // Highlights that were still saving when the app closed are unknown: retry them.
    if (page && !current.page) {
      for (const p of page.passages) if (p.state === 'saving') p.state = 'error'
      current.page = page
    }
  } catch {
    // Private browsing or storage blocked: the page just doesn't survive a reload.
  }
  current.loaded = true
}

let timer: ReturnType<typeof setTimeout> | undefined

/** Writes the open page to IndexedDB soon (changes come in bursts while adjusting). */
export function persist() {
  clearTimeout(timer)
  timer = setTimeout(persistNow, 300)
}

/** Writes it straight away: before the camera opens, as a phone may close the app meanwhile. */
export function persistNow() {
  clearTimeout(timer)
  const page = current.page ? $state.snapshot(current.page) : null
  run<unknown>('readwrite', (s) => (page ? s.put(page, KEY) : s.delete(KEY)) as IDBRequest<unknown>).catch(() => {})
}

/** Closes the open page (signing out, or a page from another book). */
export async function clearCurrent() {
  clearTimeout(timer)
  current.page = null
  try {
    await run('readwrite', (s) => s.delete(KEY))
  } catch {
    // nothing stored
  }
}
