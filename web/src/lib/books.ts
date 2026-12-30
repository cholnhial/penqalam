// Books in the user's library, and lookups in the public book catalogs. Every request goes
// through the Penqalam server; the browser never talks to Open Library or Google directly.
import { api, ApiError } from './api'
import { fold, queryWords } from './marks'

/** What a catalog knows about one edition (a search or ISBN result, not yet in the library). */
export type Info = {
  title: string
  subtitle?: string
  authors: string[]
  isbn?: string
  publisher?: string
  published?: string
  pageCount?: number
  source: 'openlibrary' | 'googlebooks'
  sourceId: string
  coverKey?: string
}

export type Book = {
  id: number
  title: string
  subtitle: string
  authors: string[]
  isbn: string
  publisher: string
  published: string
  pageCount: number
  source: 'openlibrary' | 'googlebooks' | 'manual'
  sourceId: string
  coverKey: string
  coverColor: string
  /** Added by hand while the catalogs were down; the info can be fetched again later. */
  infoMissing: boolean
  highlightCount: number
  createdAt: number
  lastOpenedAt: number
  current: boolean
}

export type ManualBook = { title: string; author?: string; isbn?: string }

export const listBooks = () => api<{ books: Book[]; continue: Book | null }>('GET', '/books')

/** Match every word against the title and all authors, preserving shelf order. */
export function findBooks<B extends Pick<Book, 'title' | 'authors'>>(books: B[], q: string): B[] {
  const words = queryWords(q)
  if (!words.length) return books
  return books.filter((b) => {
    const text = fold([b.title, ...b.authors].join(' '))
    return words.every((w) => text.includes(w))
  })
}

export const makeCurrent = (id: number) => api<void>('PUT', `/books/${id}/current`)
export const getBook = (id: number) => api<{ book: Book }>('GET', `/books/${id}`).then((r) => r.book)
export const refreshBook = (id: number) =>
  api<{ book: Book }>('POST', `/books/${id}/refresh`).then((r) => r.book)
export const deleteBook = (id: number) => api('DELETE', `/books/${id}`)

export const searchCatalog = (q: string) =>
  api<{ results: Info[] }>('GET', `/catalog/search?q=${encodeURIComponent(q)}`).then((r) => r.results)
export const lookupISBN = (isbn: string) =>
  api<{ info: Info }>('GET', `/catalog/isbn/${encodeURIComponent(isbn)}`).then((r) => r.info)

/**
 * Adds a book. If it is already in the library the existing book comes back with
 * `existing: true` instead of an error, so callers can simply open it.
 */
export async function addBook(body: { info: Info } | { manual: ManualBook }): Promise<{ book: Book; existing: boolean }> {
  try {
    const r = await api<{ book: Book }>('POST', '/books', body)
    return { book: r.book, existing: false }
  } catch (e) {
    if (e instanceof ApiError && e.code === 'already_added' && e.data?.book) {
      return { book: e.data.book as Book, existing: true }
    }
    throw e
  }
}

/** True when every catalog is failing (down or out of quota), as opposed to "no such book". */
export const catalogsDown = (e: unknown) => e instanceof ApiError && e.code === 'catalog_unavailable'

export type CoverSize = 'S' | 'M' | 'L'

/** URL of a book's cover through the server's proxy, or null when it has none. */
export function coverURL(coverKey: string | undefined, size: CoverSize = 'M'): string | null {
  if (!coverKey) return null
  const [src, id] = coverKey.split(':')
  if (!src || !id) return null
  return `/api/covers/${src}/${encodeURIComponent(id)}?size=${size}`
}

export const byline = (authors: string[]) =>
  authors.length <= 2 ? authors.join(' and ') : `${authors[0]} and ${authors.length - 1} others`

/** "Publisher · 1989 · 245 pages", leaving out whatever is unknown. */
export function details(b: { publisher?: string; published?: string; pageCount?: number }) {
  const year = b.published?.match(/\d{4}/)?.[0] ?? b.published
  return [b.publisher, year, b.pageCount ? `${b.pageCount} pages` : ''].filter(Boolean).join(' · ')
}

/** A book's ISBN-13 from a scanned EAN-13 barcode: 978/979 prefix and a valid check digit. */
export function isbnFromBarcode(code: string): string | null {
  if (!/^97[89]\d{10}$/.test(code)) return null
  let sum = 0
  for (let i = 0; i < 12; i++) sum += Number(code[i]) * (i % 2 ? 3 : 1)
  return (10 - (sum % 10)) % 10 === Number(code[12]) ? code : null
}

/**
 * An ISBN typed by the user (ISBN-10 or -13, hyphens and spaces allowed) as ISBN-13, or null.
 * Mirrors catalog.NormalizeISBN on the server.
 */
export function parseISBN(raw: string): string | null {
  const s = raw.replace(/[\s-]/g, '').toUpperCase()
  if (/^\d{13}$/.test(s)) return isbnFromBarcode(s)
  if (!/^\d{9}[\dX]$/.test(s)) return null
  let sum = 0
  for (let i = 0; i < 10; i++) sum += (s[i] === 'X' ? 10 : Number(s[i])) * (10 - i)
  if (sum % 11 !== 0) return null
  const body = '978' + s.slice(0, 9)
  let t = 0
  for (let i = 0; i < 12; i++) t += Number(body[i]) * (i % 2 ? 3 : 1)
  return body + ((10 - (t % 10)) % 10)
}
