import type { Book } from '../books'
import type { OpenPage } from './current.svelte'

// Only a pinned book can open without confirmation. A URL or a saved page isn't consent.
export function destination(books: Book[], pinned: Book | null, params: URLSearchParams) {
  if (params.has('pick')) return { book: null, prompt: null }
  if (!params.has('book')) return { book: pinned, prompt: null }
  const target = books.find((b) => b.id === Number(params.get('book')))
  if (!target) return { book: null, prompt: null }
  return target.id === pinned?.id ? { book: pinned, prompt: null } : { book: null, prompt: target }
}

// A new photo replaces the device's only open page, including any unsaved work.
export function unfinished(page: OpenPage | null, target: number) {
  return !!page && page.bookId !== target &&
    !!(page.carry || page.continues || page.passages.some((p) => p.state !== 'saved'))
}
