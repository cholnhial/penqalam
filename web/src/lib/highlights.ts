// Saved highlights: the passage and the page it came from (the page itself isn't kept).
import { api } from './api'

export type Highlight = {
  id: number
  bookId: number
  text: string
  note: string
  pageNumber: string
  engine: string
  createdAt: number
  updatedAt: number
}

export const listHighlights = async (bookId: number) =>
  (await api<{ highlights: Highlight[] }>('GET', `/books/${bookId}/highlights`)).highlights

export const addHighlight = async (bookId: number, h: { text: string; pageNumber: string; engine: string }) =>
  (await api<{ highlight: Highlight }>('POST', `/books/${bookId}/highlights`, h)).highlight

export const updateHighlight = async (id: number, patch: { text?: string; pageNumber?: string; note?: string }) =>
  (await api<{ highlight: Highlight }>('PATCH', `/highlights/${id}`, patch)).highlight

export const deleteHighlight = (id: number) => api('DELETE', `/highlights/${id}`)

export type SearchResult = Highlight & { book: { id: number; title: string; authors: string[] } }

export const searchHighlights = (q: string) =>
  api<{ results: SearchResult[]; total: number }>('GET', `/highlights/search?q=${encodeURIComponent(q)}`)
