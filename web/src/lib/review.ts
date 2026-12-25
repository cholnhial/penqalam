// Review: a few questions a day about the books a reader chose, answered in their own words.
// The server picks and marks (internal/review); this is its API, today's session as plain data,
// and the answer being written, which survives a reload.
import { api } from './api'

export type Mark = 'missed' | 'partly' | 'got_it'

export type Item = {
  questionId: number
  ideaId: number
  kind: 'recall' | 'explain' | 'apply'
  question: string
  /** The passage with its key words hidden; '' when there is no hint. */
  hint: string
  passage: string
  note: string
  pageNumber: string
  book: { id: number; title: string; authors: string[] }
}

export type Overview = {
  started: boolean
  bookIds: number[]
  /** Questions left today. */
  ready: number
  /** Missed today, to try once more. */
  retry: number
  doneToday: number
  preparing: boolean
  /** Questions couldn't be made a moment ago. */
  failed: boolean
}

export type Session = {
  items: Item[]
  /** Missed today, to try once more at the end. */
  retry: Item[]
  doneToday: number
  /** New ideas today still has room for, ready or not. */
  newLeft: number
  preparing: boolean
  failed: boolean
}

export type Marked = { mark: Mark; feedback: string }

export const getReview = () => api<Overview>('GET', '/review')
/** Replaces the whole set of books in review. */
export const setReviewBooks = (bookIds: number[]) => api<Overview>('PUT', '/review/books', { bookIds })
export const sendTimeZone = () =>
  api('PUT', '/review/settings', { timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone })
export const getSession = (more = false) => api<Session>('GET', `/review/session${more ? '?more=1' : ''}`)
export const answerQuestion = (id: number, answer: string, hinted: boolean) =>
  api<Marked>('POST', `/review/questions/${id}/answer`, { answer, hinted })
/** The reader's own mark: they forgot, mark themselves, or correct the AI. */
export const markQuestion = (id: number, mark: Mark) => api('POST', `/review/questions/${id}/mark`, { mark })
/** The second try at a missed question. It changes neither the first mark nor the schedule. */
export const retryQuestion = (id: number, body: { answer: string } | { mark: Mark }) =>
  api<Marked>('POST', `/review/questions/${id}/retry`, body)
export const setDropped = (ideaId: number, dropped: boolean) => api('PATCH', `/review/ideas/${ideaId}`, { dropped })

/**
 * Puts one book in review, or takes it out, leaving the others as the server has them now.
 * Null, with nothing sent, when review was never started: the reader hasn't yet been told what
 * goes to the AI, so they start at /review.
 */
export async function toggleBook(id: number, on: boolean): Promise<Overview | null> {
  const now = await getReview()
  if (on && !now.started) return null
  const others = now.bookIds.filter((b) => b !== id)
  return setReviewBooks(on ? [...others, id] : others)
}

/** Ask what's ready; wait while questions are being made that today has room for; else it's done. */
export function whatNow(s: Session): 'ask' | 'wait' | 'end' {
  if (s.items.length || s.retry.length) return 'ask'
  return s.preparing && s.newLeft > 0 ? 'wait' : 'end'
}

/** Today's session: the questions left, then those missed, once more. */
export type Run = { items: Item[]; retry: Item[]; at: number; total: number }

export function startRun(s: Session, more = false): Run {
  const before = more ? 0 : s.doneToday
  return { items: s.items, retry: s.retry, at: before + 1, total: before + s.items.length }
}

export function currentItem(r: Run): { item: Item; again: boolean } | null {
  if (r.items.length) return { item: r.items[0], again: false }
  if (r.retry.length) return { item: r.retry[0], again: true }
  return null
}

/** On to the next question. `mark` is the last one given, null when it couldn't be asked. */
export function advance(r: Run, { mark, dropped }: { mark: Mark | null; dropped: boolean }): Run {
  if (!r.items.length) return { ...r, retry: r.retry.slice(1) }
  const [asked, ...items] = r.items
  return { ...r, items, at: r.at + 1, retry: mark === 'missed' && !dropped ? [...r.retry, asked] : r.retry }
}

export const progress = (r: Run) => (r.items.length ? `${r.at} of ${r.total}` : r.retry.length ? 'Once more' : '')

const questions = (n: number) => (n === 1 ? '1 question' : `${n} questions`)

export function libraryCard(o: Overview): { title: string; detail: string } {
  if (!o.started) return { title: 'Remember what you read', detail: 'A few questions a day about your highlights' }
  const title = 'Today’s review'
  if (o.ready) return { title, detail: questions(o.ready) + (o.doneToday ? ' left' : '') }
  if (o.retry) return { title, detail: `${questions(o.retry)} to try once more` }
  if (o.doneToday) return { title, detail: 'Done for today' }
  if (o.failed) return { title, detail: 'Questions couldn’t be made just now' }
  return { title, detail: o.preparing ? 'Getting your questions ready' : 'Nothing to review today' }
}

// The answer being written, kept on this device until it's marked or the reader signs out.
const DRAFT = 'reviewDraft'
export type Draft = { text: string; hinted: boolean }

export function loadDraft(questionId: number): Draft {
  try {
    const d = JSON.parse(localStorage.getItem(DRAFT) ?? 'null')
    if (d?.questionId === questionId) return { text: String(d.text ?? ''), hinted: d.hinted === true }
  } catch {
    // Storage blocked, or not ours.
  }
  return { text: '', hinted: false }
}

export function saveDraft(questionId: number, text: string, hinted: boolean) {
  if (!text && !hinted) return clearDraft()
  try {
    localStorage.setItem(DRAFT, JSON.stringify({ questionId, text, hinted }))
  } catch {
    // Storage blocked or full: the answer just won't survive a reload.
  }
}

export function clearDraft() {
  try {
    localStorage.removeItem(DRAFT)
  } catch {
    // Storage blocked.
  }
}
