// Saved highlights: the passage and the page it came from (the page itself isn't kept).
import { api } from './api'
import { PAGE_DASH } from './capture/text'
import type { HighlightColor } from './highlightColor'

export type Highlight = {
  id: number
  bookId: number
  text: string
  note: string
  /** As printed; "135–136" when the highlight spans pages; '' when unknown. */
  pageNumber: string
  engine: string
  /** Kindle's place in the book; 0 when there is none. */
  location: number
  /** The highlighter's colour, when lifted off a marked page; '' otherwise. */
  color: HighlightColor | ''
  createdAt: number
  updatedAt: number
}

const spans = (pageNumber: string) => pageNumber.includes(PAGE_DASH)

/** "page 135", or "pages 135–136" for a highlight that spans pages. */
export const pagesLabel = (pageNumber: string) => `${spans(pageNumber) ? 'pages' : 'page'} ${pageNumber}`

/** "p. 12", "pp. 12–13", or "location 1,234" for a Kindle highlight without a page, or ''. */
export const place = (h: Pick<Highlight, 'pageNumber' | 'location'>) =>
  h.pageNumber ? `${spans(h.pageNumber) ? 'pp.' : 'p.'} ${h.pageNumber}` : h.location ? `location ${h.location.toLocaleString('en')}` : ''

export const listHighlights = async (bookId: number) =>
  (await api<{ highlights: Highlight[] }>('GET', `/books/${bookId}/highlights`)).highlights

export const addHighlight = async (bookId: number, h: { text: string; pageNumber: string; engine: string; color?: HighlightColor }) =>
  (await api<{ highlight: Highlight }>('POST', `/books/${bookId}/highlights`, h)).highlight

export const updateHighlight = async (id: number, patch: { text?: string; pageNumber?: string; note?: string }) =>
  (await api<{ highlight: Highlight }>('PATCH', `/highlights/${id}`, patch)).highlight

export const deleteHighlight = (id: number) => api('DELETE', `/highlights/${id}`)

export type SearchResult = Highlight & { book: { id: number; title: string; authors: string[] } }

export const searchHighlights = (q: string) =>
  api<{ results: SearchResult[]; total: number }>('GET', `/highlights/search?q=${encodeURIComponent(q)}`)
