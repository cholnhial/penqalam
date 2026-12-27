import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  advance,
  bookLine,
  clearDraft,
  currentItem,
  hourName,
  libraryCard,
  loadDraft,
  practiceLabel,
  practiceRun,
  progress,
  reviewLine,
  sections,
  saveDraft,
  setReminders,
  startRun,
  toggleBook,
  whatNow,
  type BookStatus,
  type Item,
  type Overview,
  type Session,
} from './review'

const item = (n: number): Item => ({
  questionId: n,
  ideaId: n * 10,
  kind: 'recall',
  question: `Question ${n}?`,
  hint: '',
  passage: `Passage ${n}`,
  note: '',
  points: [],
  pageNumber: '7',
  book: { id: 1, title: 'Bees', authors: ['A. Writer'] },
})
const session = (o: Partial<Session> = {}): Session => ({ items: [], retry: [], doneToday: 0, preparing: false, failed: false, newLeft: 0, ...o })
const overview = (o: Partial<Overview> = {}): Overview => ({ started: true, bookIds: [1], ready: 0, retry: 0, doneToday: 0, preparing: false, failed: false, ...o })
const asked = (r: ReturnType<typeof startRun>) => currentItem(r)?.item.questionId

describe('a session', () => {
  it('asks each question, then ends', () => {
    let r = startRun(session({ items: [item(1), item(2)] }))
    expect([asked(r), progress(r)]).toEqual([1, '1 of 2'])
    r = advance(r, { mark: 'got_it', dropped: false })
    expect([asked(r), progress(r)]).toEqual([2, '2 of 2'])
    r = advance(r, { mark: 'partly', dropped: false })
    expect(currentItem(r)).toBeNull()
    expect(progress(r)).toBe('')
  })

  it('carries on where the reader left off today', () => {
    expect(progress(startRun(session({ items: [item(3), item(4), item(5)], doneToday: 2 })))).toBe('3 of 5')
  })

  it('counts another round from one', () => {
    expect(progress(startRun(session({ items: [item(6)], doneToday: 5 }), true))).toBe('1 of 1')
  })

  it('asks missed ones once more at the end, after those missed earlier today', () => {
    let r = startRun(session({ items: [item(1), item(2)], retry: [item(9)] }))
    r = advance(r, { mark: 'missed', dropped: false })
    expect(currentItem(r)).toMatchObject({ item: { questionId: 2 }, again: false })
    r = advance(r, { mark: 'got_it', dropped: false })
    expect(currentItem(r)).toMatchObject({ item: { questionId: 9 }, again: true })
    expect(progress(r)).toBe('Once more')
    r = advance(r, { mark: 'missed', dropped: false })
    expect(asked(r)).toBe(1)
    r = advance(r, { mark: 'missed', dropped: false }) // missed again: tomorrow, not now
    expect(currentItem(r)).toBeNull()
  })

  it('does not ask again about an idea the reader stopped, or that is gone', () => {
    let r = startRun(session({ items: [item(1), item(2)] }))
    r = advance(r, { mark: 'missed', dropped: true })
    r = advance(r, { mark: null, dropped: false })
    expect(currentItem(r)).toBeNull()
  })
})

describe('practising a book', () => {
  it('asks a missed one once more only when it counted today', () => {
    let r = practiceRun([{ ...item(1), counts: true }, { ...item(2), counts: false }])
    expect([asked(r), progress(r)]).toEqual([1, '1 of 2'])
    r = advance(r, { mark: 'missed', dropped: false })
    r = advance(r, { mark: 'missed', dropped: false })
    expect(currentItem(r)).toMatchObject({ item: { questionId: 1 }, again: true })
    r = advance(r, { mark: 'got_it', dropped: false })
    expect(currentItem(r)).toBeNull()
  })

  it('is offered for a book in review that has questions', () => {
    const s: BookStatus = { bookId: 1, inReview: true, waiting: 3, ready: 4, ideas: 10, holding: 2, stopped: 1 }
    expect(practiceLabel(s)).toBe('Practise 14 questions')
    expect(practiceLabel({ ...s, ready: 1, ideas: 0 })).toBe('Practise 1 question')
    expect(practiceLabel({ ...s, ready: 0, ideas: 0 })).toBe('')
    expect(practiceLabel({ ...s, inReview: false })).toBe('')
    expect(practiceLabel(undefined)).toBe('')
  })
})

describe('a session opened from the reminder', () => {
  const three = session({ items: [item(1), item(2), item(3)], doneToday: 1 })
  it('starts with the question in the email', () => {
    const r = startRun(three, false, 3)
    expect(r.items.map((i) => i.questionId)).toEqual([3, 1, 2])
    expect(progress(r)).toBe('2 of 4')
  })

  it('is the usual session when that question was answered since', () => {
    expect(startRun(three, false, 99).items.map((i) => i.questionId)).toEqual([1, 2, 3])
  })
})

describe('reminders', () => {
  afterEach(() => vi.unstubAllGlobals())
  it('names hours as the email does', () => {
    expect([0, 1, 8, 11, 12, 13, 23].map(hourName)).toEqual(['midnight', '1 am', '8 am', '11 am', 'noon', '1 pm', '11 pm'])
  })

  it('sends the time zone with them, so the hour is the reader’s', async () => {
    const sent: unknown[] = []
    vi.stubGlobal('fetch', async (_: string, init: RequestInit) => {
      sent.push(JSON.parse(init.body as string))
      return new Response(null, { status: 204 })
    })
    await setReminders({ emailOn: true, hour: 19 })
    await setReminders({ emailOn: false })
    const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone
    expect(sent).toEqual([{ emailOn: true, hour: 19, timeZone }, { emailOn: false }])
  })

  it('saves them without a time zone the server doesn’t know, and says so', async () => {
    const sent: Record<string, unknown>[] = []
    let code = 'bad_time_zone'
    vi.stubGlobal('fetch', async (_: string, init: RequestInit) => {
      const body = JSON.parse(init.body as string)
      sent.push(body)
      return body.timeZone ? new Response(JSON.stringify({ error: code, message: 'No.' }), { status: 400 }) : new Response(null, { status: 204 })
    })
    expect(await setReminders({ emailOn: true, hour: 8 })).toEqual({ zoneKnown: false })
    expect(sent[1]).toEqual({ emailOn: true, hour: 8 })
    expect(await setReminders({ emailOn: false })).toEqual({ zoneKnown: true })
    code = 'invalid'
    await expect(setReminders({ emailOn: true })).rejects.toThrow('No.')
    expect(sent.length).toBe(4)
  })
})

describe('what to do with a session', () => {
  it('asks what is ready, even while more is prepared', () => {
    expect(whatNow(session({ items: [item(1)], preparing: true, newLeft: 3 }))).toBe('ask')
    expect(whatNow(session({ retry: [item(1)], preparing: true, newLeft: 3 }))).toBe('ask')
  })
  it('waits for questions being made only while today has room for them', () => {
    expect(whatNow(session({ preparing: true, newLeft: 3 }))).toBe('wait')
    expect(whatNow(session({ preparing: true, newLeft: 2, doneToday: 1 }))).toBe('wait') // a book added mid-day
    expect(whatNow(session({ preparing: true, newLeft: 0, doneToday: 3 }))).toBe('end')
    expect(whatNow(session({ newLeft: 3 }))).toBe('end')
  })
})

describe('the card in the Library', () => {
  it('invites, then counts, then rests', () => {
    expect(libraryCard(overview({ started: false, bookIds: [] })).title).toBe('Remember what you read')
    expect(libraryCard(overview({ ready: 5 }))).toEqual({ title: 'Today’s review', detail: '5 questions' })
    expect(libraryCard(overview({ ready: 1, doneToday: 4 })).detail).toBe('1 question left')
    expect(libraryCard(overview({ doneToday: 3, retry: 1 })).detail).toBe('1 question to try once more')
    expect(libraryCard(overview({ ready: 2, doneToday: 3, retry: 1 })).detail).toBe('2 questions left')
    expect(libraryCard(overview({ failed: true })).detail).toBe('Questions couldn’t be made just now')
    expect(libraryCard(overview({ failed: true, doneToday: 3 })).detail).toBe('Done for today')
    expect(libraryCard(overview({ doneToday: 5 })).detail).toBe('Done for today')
    expect(libraryCard(overview({ preparing: true })).detail).toBe('Getting your questions ready')
    expect(libraryCard(overview()).detail).toBe('Nothing to review today')
  })
})

describe('an unsent answer', () => {
  let kept: Map<string, string>
  beforeEach(() => {
    kept = new Map()
    vi.stubGlobal('localStorage', {
      getItem: (k: string) => kept.get(k) ?? null,
      setItem: (k: string, v: string) => void kept.set(k, v),
      removeItem: (k: string) => void kept.delete(k),
    })
  })
  afterEach(() => vi.unstubAllGlobals())

  it('comes back for its own question only', () => {
    saveDraft(1, 'They dance', true)
    expect(loadDraft(1)).toEqual({ text: 'They dance', hinted: true })
    expect(loadDraft(2)).toEqual({ text: '', hinted: false })
    clearDraft()
    expect(loadDraft(1)).toEqual({ text: '', hinted: false })
  })

  it('remembers a hint before anything is written, and nothing when there is nothing', () => {
    saveDraft(1, '', true)
    expect(loadDraft(1).hinted).toBe(true)
    saveDraft(1, '', false)
    expect(kept.size).toBe(0)
  })

  it('is let go when it cannot be kept or read', () => {
    kept.set('reviewDraft', '{broken')
    expect(loadDraft(1)).toEqual({ text: '', hinted: false })
    const blocked = () => {
      throw new Error('blocked')
    }
    vi.stubGlobal('localStorage', { getItem: blocked, setItem: blocked, removeItem: blocked })
    expect(loadDraft(1)).toEqual({ text: '', hinted: false })
    expect(() => (saveDraft(1, 'x', false), clearDraft())).not.toThrow()
  })
})

describe('putting a book in review', () => {
  afterEach(() => vi.unstubAllGlobals())
  // The server: holds the set, and answers with it.
  const server = (bookIds: number[]) => {
    const puts: number[][] = []
    vi.stubGlobal('fetch', async (_: string, init: RequestInit) => {
      if (init.method === 'PUT') puts.push((bookIds = JSON.parse(init.body as string).bookIds))
      return new Response(JSON.stringify(overview({ started: bookIds.length > 0, bookIds })))
    })
    return puts
  }

  it('leaves the other books as they are', async () => {
    const puts = server([1, 2])
    expect((await toggleBook(3, true))?.bookIds).toEqual([1, 2, 3])
    expect((await toggleBook(1, false))?.bookIds).toEqual([2, 3])
    expect(puts).toEqual([[1, 2, 3], [2, 3]])
  })

  it('can bring the last book back once the reader has agreed', async () => {
    const puts = server([3])
    await toggleBook(3, false)
    expect((await toggleBook(3, true, true))?.bookIds).toEqual([3])
    expect(puts).toEqual([[], [3]])
  })

  it('sends nothing before the reader has seen what is sent', async () => {
    const puts = server([])
    expect(await toggleBook(3, true)).toBeNull()
    expect(puts).toEqual([])
  })
})

describe('the books screen', () => {
  const status = (o: Partial<BookStatus> = {}): BookStatus => ({ bookId: 1, inReview: true, waiting: 0, ready: 0, ideas: 0, holding: 0, stopped: 0, ...o })

  it('says in a line how a book is going', () => {
    expect(bookLine(status({ ideas: 14, holding: 9, ready: 3 }), 40, false)).toBe('14 ideas · 9 holding')
    expect(bookLine(status({ ideas: 1 }), 40, true)).toBe('1 idea')
    expect(bookLine(status({ ready: 6, waiting: 30 }), 40, true)).toBe('6 ideas ready')
    expect(bookLine(status({ waiting: 5 }), 5, true)).toBe('Getting ideas ready…')
    expect(bookLine(status({ waiting: 5 }), 5, false)).toBe('Waiting its turn')
    expect(bookLine(status(), 5, false)).toBe('Nothing to ask about yet')
    expect(bookLine(status(), 0, false)).toBe('No highlights yet')
  })

  it('says which book is being read, on the books screen only', () => {
    expect(bookLine(status({ reading: true, ideas: 14, holding: 9 }), 40, false)).toBe('Reading now · 14 ideas · 9 holding')
    expect(bookLine(status({ reading: true, waiting: 5 }), 5, false)).toBe('Reading now · Waiting its turn')
    expect(reviewLine(status({ reading: true, ideas: 14 }), 40, false)).toBe('In review: 14 ideas')
  })

  it('says what is there, or kept, for a book not in review', () => {
    expect(bookLine(undefined, 31, true)).toBe('31 highlights')
    expect(bookLine(status({ inReview: false, ideas: 8, holding: 2 }), 31, false)).toBe('8 ideas kept from before')
    expect(bookLine(status({ inReview: false, ready: 4 }), 1, false)).toBe('1 highlight')
  })

  it('says how a book is going on its own page, once it has been in review', () => {
    expect(reviewLine(status({ ideas: 14, holding: 9 }), 40, false)).toBe('In review: 14 ideas · 9 holding')
    expect(reviewLine(status({ waiting: 5 }), 5, true)).toBe('In review: getting ideas ready…')
    expect(reviewLine(status({ inReview: false, ideas: 8 }), 31, false)).toBe('Not in review: 8 ideas kept from before')
    expect(reviewLine(status({ inReview: false, ready: 4 }), 31, false)).toBe('')
    expect(reviewLine(undefined, 31, false)).toBe('')
  })

  const book = (id: number, title: string, author = 'A. Writer', highlightCount = 1) => ({ id, title, authors: [author], highlightCount })
  const shelf = [book(1, 'Zen'), book(2, 'The Mind’s Eye', 'O. Sacks'), book(3, 'Empty', 'A. Writer', 0), book(4, 'Ants')]
  const ids = (l: { id: number }[]) => l.map((b) => b.id)

  it('puts books in review first, by title, and leaves out others with nothing to review', () => {
    const s = sections(shelf, [1, 4], '')
    expect([ids(s.learning), ids(s.others)]).toEqual([[4, 1], [2]])
    expect(ids(sections(shelf, [3], '').learning)).toEqual([3])
  })

  it('finds by title or author, whatever the case or quotes', () => {
    const find = (q: string) => ids([...sections(shelf, [1], q).learning, ...sections(shelf, [1], q).others])
    expect(find("mind's")).toEqual([2])
    expect(find('SACKS eye')).toEqual([2])
    expect(find(' ')).toEqual([1, 2, 4])
    expect(find('nowhere')).toEqual([])
  })
})
