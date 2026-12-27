// Review: a few questions a day about the books a reader chose, answered in their own words.
// The server picks and marks (internal/review); this is its API, today's session as plain data,
// and the answer being written, which survives a reload.
import { api, ApiError } from './api'
import { fold, queryWords } from './marks'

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
  /** What a good answer has, by the AI; empty when there's nothing to compare with. */
  points: string[]
  pageNumber: string
  book: { id: number; title: string; authors: string[] }
  /** Only when practising a book. False: practice, which leaves the schedule alone. */
  counts?: boolean
  /** Practice, but forgetting it brings it back tomorrow. */
  returns?: boolean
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

/** The email with one question, at the reader's hour. */
export type Reminders = {
  /** This server sends them. */
  available: boolean
  emailOn: boolean
  hour: number
  /** Too many went by without a review; the next review starts them again. */
  paused: boolean
  /** The reader hasn't been asked yet whether they'd like them. */
  offer: boolean
}

/** An hour of the day, as the reminder email writes it (hourName in remind.go). */
export const hourName = (h: number) => (h === 0 ? 'midnight' : h === 12 ? 'noon' : h < 12 ? `${h} am` : `${h - 12} pm`)

/** How a book in review, or one with ideas from an earlier time, is going. */
export type BookStatus = {
  bookId: number
  inReview: boolean
  /** The book being read, going by the newest highlights: it gets the most new questions. */
  reading?: boolean
  /** Highlights the AI hasn't looked at yet. */
  waiting: number
  /** Ideas never asked about. */
  ready: number
  /** Ideas asked about, and of those the ones that come back in three weeks or more. */
  ideas: number
  holding: number
  /** Ideas the reader asked not to be asked about. */
  stopped: number
}
export type Shelf = { books: BookStatus[]; preparing: boolean; failed: boolean }
export type StoppedIdea = { ideaId: number; passage: string; pageNumber: string }

export const getShelf = () => api<Shelf>('GET', '/review/books')
export const listStopped = async (bookId: number) => (await api<{ ideas: StoppedIdea[] }>('GET', `/review/books/${bookId}/stopped`)).ideas
export const getReview = () => api<Overview>('GET', '/review')
/** Replaces the whole set of books in review. */
export const setReviewBooks = (bookIds: number[]) => api<Overview>('PUT', '/review/books', { bookIds })
const timeZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone
export const sendTimeZone = () => api('PUT', '/review/settings', { timeZone: timeZone() })
export const getReminders = () => api<Reminders>('GET', '/review/settings')
/** `zoneKnown` is false when the server doesn't know this device's time zone, so the hour may be off. */
export async function setReminders(change: { emailOn?: boolean; hour?: number; hideOffer?: boolean }): Promise<{ zoneKnown: boolean }> {
  try {
    await api('PUT', '/review/settings', change.emailOn ? { ...change, timeZone: timeZone() } : change)
    return { zoneKnown: true }
  } catch (e) {
    if (!(e instanceof ApiError && e.code === 'bad_time_zone')) throw e
    await api('PUT', '/review/settings', change)
    return { zoneKnown: false }
  }
}
/** Turns reminders off with the link in one, signed in or not. */
export const unsubscribe = (token: string) => api('POST', `/review/unsubscribe?token=${encodeURIComponent(token)}`)
export const getSession = (more = false) => api<Session>('GET', `/review/session${more ? '?more=1' : ''}`)
export const answerQuestion = (id: number, answer: string, hinted: boolean) =>
  api<Marked>('POST', `/review/questions/${id}/answer`, { answer, hinted })
/** The reader's own mark: they forgot, mark themselves, or correct the AI. */
export const markQuestion = (id: number, mark: Mark) => api('POST', `/review/questions/${id}/mark`, { mark })
/** The second try at a missed question. It changes neither the first mark nor the schedule. */
export const retryQuestion = (id: number, body: { answer: string } | { mark: Mark }) =>
  api<Marked>('POST', `/review/questions/${id}/retry`, body)
/** Every question of a book in review: today's first, then the rest as practice. */
export const getBookSession = async (bookId: number) => (await api<{ items: Item[] }>('GET', `/review/books/${bookId}/session`)).items
/** An answer to mark, or the final mark: only a final 'missed' can change the schedule. */
export const practiseQuestion = (id: number, body: { answer: string; hinted: boolean } | { mark: Mark }, leaving = false) =>
  api<Marked>('POST', `/review/questions/${id}/practice`, body, leaving)
/**
 * The question is a bad one: its answer doesn't count, and the idea waits for another question.
 * `stopped`: it had too many bad ones, and isn't asked about any more.
 */
export const rejectQuestion = (id: number) => api<{ stopped: boolean }>('POST', `/review/questions/${id}/reject`)
export const setDropped = (ideaId: number, dropped: boolean) => api('PATCH', `/review/ideas/${ideaId}`, { dropped })

/**
 * Puts one book in review, or takes it out, leaving the others as the server has them now.
 * Null, with nothing sent, when review was never started: the reader hasn't yet been told what
 * goes to the AI, so they start at /review. `agreed`: they have, and this page has said so.
 */
export async function toggleBook(id: number, on: boolean, agreed = false): Promise<Overview | null> {
  const now = await getReview()
  if (on && !now.started && !agreed) return null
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

/** `first`: the question to start with, from the reminder's link, if it's still to be asked. */
export function startRun(s: Session, more = false, first = 0): Run {
  const before = more ? 0 : s.doneToday
  const items = [...s.items.filter((i) => i.questionId === first), ...s.items.filter((i) => i.questionId !== first)]
  return { items, retry: s.retry, at: before + 1, total: before + s.items.length }
}

export const practiceRun = (items: Item[]): Run => ({ items, retry: [], at: 1, total: items.length })

export function currentItem(r: Run): { item: Item; again: boolean } | null {
  if (r.items.length) return { item: r.items[0], again: false }
  if (r.retry.length) return { item: r.retry[0], again: true }
  return null
}

/** On to the next question. `mark` is the last one given, null when it couldn't be asked. */
export function advance(r: Run, { mark, dropped }: { mark: Mark | null; dropped: boolean }): Run {
  if (!r.items.length) return { ...r, retry: r.retry.slice(1) }
  const [asked, ...items] = r.items
  return { ...r, items, at: r.at + 1, retry: mark === 'missed' && !dropped && asked.counts !== false ? [...r.retry, asked] : r.retry }
}

export const progress = (r: Run) => (r.items.length ? `${r.at} of ${r.total}` : r.retry.length ? 'Once more' : '')

const count = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`

/** One quiet line about a book on the books screen. */
export function bookLine(s: BookStatus | undefined, highlightCount: number, preparing: boolean): string {
  if (!s?.inReview) return s?.ideas ? `${count(s.ideas, 'idea')} kept from before` : count(highlightCount, 'highlight')
  if (s.reading) return `Reading now · ${bookLine({ ...s, reading: false }, highlightCount, preparing)}`
  if (s.ideas) return count(s.ideas, 'idea') + (s.holding ? ` · ${s.holding} holding` : '')
  if (s.ready) return `${count(s.ready, 'idea')} ready`
  if (s.waiting) return preparing ? 'Getting ideas ready…' : 'Waiting its turn'
  return highlightCount ? 'Nothing to ask about yet' : 'No highlights yet'
}

/** The same line on the book's own page; '' for a book with nothing to show from Review. */
export function reviewLine(s: BookStatus | undefined, highlightCount: number, preparing: boolean): string {
  if (!s || (!s.inReview && !s.ideas)) return ''
  const line = bookLine({ ...s, reading: false }, highlightCount, preparing)
  return (s.inReview ? 'In review: ' : 'Not in review: ') + line[0].toLowerCase() + line.slice(1)
}

type Listed = { id: number; title: string; authors: string[]; highlightCount: number }

/** The books whose title or author has every word of q. */
export function findBooks<B extends Listed>(books: B[], q: string): B[] {
  const words = queryWords(q)
  return books.filter((b) => {
    const text = fold([b.title, ...b.authors].join(' '))
    return words.every((w) => text.includes(w))
  })
}

/** Books being learned, by title, then the others that have highlights, in the Library's order. */
export function sections<B extends Listed>(books: B[], learning: number[], q: string): { learning: B[]; others: B[] } {
  const found = findBooks(books, q)
  return {
    learning: found.filter((b) => learning.includes(b.id)).sort((a, b) => a.title.localeCompare(b.title)),
    others: found.filter((b) => !learning.includes(b.id) && b.highlightCount > 0),
  }
}

const questions = (n: number) => (n === 1 ? '1 question' : `${n} questions`)

/** The button on a book's page; '' when there's nothing to practise. */
export function practiceLabel(s: BookStatus | undefined): string {
  const n = s?.inReview ? s.ready + s.ideas : 0
  return n ? `Practise ${questions(n)}` : ''
}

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
