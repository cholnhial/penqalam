<script lang="ts">
  // Capture: pick the book, photograph a page; it's read as taken (by an AI model through
  // OpenRouter with the reader's own key, or on the phone) and shown as text to highlight like an e-reader. Each highlight
  // is saved to the book as it's made, with the page number. The page itself stays on this
  // device, open until the next photo, so the reader can come back and highlight more.
  // A passage can carry on to the next page: the arrow saves what this page has of it and takes
  // the next photo, and Finish saves the whole as one highlight, "pages 135–136".
  // With the switch on, the AI reader also lifts what the reader marked with a highlighter: each
  // mark is saved straight away in its colour, and one that runs over the page is joined.
  import { onDestroy, onMount, tick } from 'svelte'
  import { afterNavigate, goto, replaceState } from '$app/navigation'
  import { page as route } from '$app/state'
  import { toast } from 'svelte-sonner'
  import Camera from '@lucide/svelte/icons/camera'
  import ImageIcon from '@lucide/svelte/icons/image'
  import X from '@lucide/svelte/icons/x'
  import Copy from '@lucide/svelte/icons/copy'
  import Check from '@lucide/svelte/icons/check'
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import ZoomIn from '@lucide/svelte/icons/zoom-in'
  import ZoomOut from '@lucide/svelte/icons/zoom-out'
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import Plus from '@lucide/svelte/icons/plus'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import Highlighter from '@lucide/svelte/icons/highlighter'
  import Sparkles from '@lucide/svelte/icons/sparkles'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Switch } from '$lib/components/ui/switch'
  import BookCover from '$lib/components/BookCover.svelte'
  import PageText from '$lib/components/PageText.svelte'
  import PageSearch from '$lib/components/PageSearch.svelte'
  import * as Sheet from '$lib/components/ui/sheet'
  import { errorMessage as apiError } from '$lib/api'
  import { destination, unfinished } from '$lib/capture/destination'
  import { byline, makeCurrent, listBooks, type Book } from '$lib/books'
  import { getDecoding, modelName, readsWithAI, type Decoding } from '$lib/decoding'
  import { addHighlight, deleteHighlight, listHighlights, pagesLabel, updateHighlight } from '$lib/highlights'
  import { highlightEdge, highlightName } from '$lib/highlightColor'
  import { decode, rotate } from '$lib/capture/image'
  import { docTokens, docText, rangeText, type Turn } from '$lib/capture/doc'
  import { alreadySaved, carryOn, lifted, type Lifted } from '$lib/capture/lift'
  import { decodePage, type DecodeInput } from '$lib/capture/decoders'
  import { bodyEnd, bodyStart, joinPages, makePassage, pageRange, startsParagraph } from '$lib/capture/text'
  import { current, loadCurrent, persist, persistNow, type Carry, type OpenPage, type OpenPassage } from '$lib/capture/current.svelte'
  import { shutter } from '$lib/capture/shutter.svelte'
  import { cn } from '$lib/utils'

  // --- the book ---
  let book = $state<Book | null>(null)
  const bookId = $derived(book?.id ?? 0)
  let pinned = $state<Book | null>(null)
  let prompt = $state<Book | null>(null)
  let pinning = $state(false)
  let books = $state<Book[] | null>(null)
  let filter = $state('')
  let booksError = $state('')
  let visit = 0

  // Resolve each entry afresh. The one-off choice lives only in this visit, never in the URL.
  afterNavigate(() => loadBooks())
  onDestroy(() => {
    visit++
    run++
  })

  async function loadBooks() {
    const mine = ++visit
    resetCapture()
    booksError = filter = ''
    book = prompt = pinned = books = null
    try {
      const [library] = await Promise.all([listBooks(), loadCurrent()])
      if (mine !== visit) return
      books = library.books
      pinned = library.continue
      const choice = destination(books, pinned, route.url.searchParams)
      if (choice.book) select(choice.book)
      else if (choice.prompt) prompt = choice.prompt
      else if (route.url.searchParams.has('book')) booksError = "This book isn't in your library."
    } catch (e) {
      if (mine === visit) booksError = apiError(e)
    }
  }

  function choose(target: Book) {
    if (target.id === pinned?.id) select(target)
    else prompt = target
  }

  function resetCapture() {
    run++ // a decode started for the previous book must never write to the next one
    replacement = null
    working = false
    errorMessage = ''
    view = 'text'
  }

  function select(target: Book) {
    resetCapture()
    book = target
    prompt = null
    if (route.url.search) replaceState('/capture', {})
    window.scrollTo(0, 0)
  }

  function cancelChoice() {
    if (pinning) return
    replacement = null
    if (!prompt) return
    const target = prompt
    prompt = null
    if (route.url.searchParams.has('book')) goto(`/books/${target.id}`, { replaceState: true })
  }

  async function pin() {
    if (pinning || !prompt) return
    const target = prompt
    const mine = visit
    pinning = true
    try {
      await makeCurrent(target.id)
      if (mine !== visit) return
      pinned = target
      select(target)
      toast.success(`Now reading “${target.title}”.`)
    } catch (e) {
      toast.error(apiError(e))
    } finally {
      pinning = false
    }
  }

  const unfinishedBook = $derived(unfinished(current.page, bookId)
    ? books?.find((b) => b.id === current.page?.bookId)
    : undefined)
  let replacement = $state<File | null>(null)

  const shown = $derived.by(() => {
    const q = filter.trim().toLowerCase()
    const all = books ?? []
    return q ? all.filter((b) => (b.title + ' ' + b.authors.join(' ')).toLowerCase().includes(q)) : all
  })

  // How pages are read (Settings). Unknown (offline, say) means on the phone.
  let decoding = $state<Decoding | null>(null)
  onMount(() => {
    getDecoding().then(
      (d) => (decoding = d),
      () => (decoding = null),
    )
  })
  const usesModel = $derived(readsWithAI(decoding))

  // Lift highlighter marks too? Remembered on this device. Only the AI reader can.
  const LIFT = 'lift-highlights'
  let lifting = $state(false)
  onMount(() => {
    try {
      lifting = localStorage.getItem(LIFT) === '1'
    } catch {
      // storage blocked
    }
  })
  function setLifting(on: boolean) {
    lifting = on
    try {
      if (on) localStorage.setItem(LIFT, '1')
      else localStorage.removeItem(LIFT)
    } catch {
      // storage blocked: the choice lasts for this visit
    }
  }

  // --- the open page ---
  const open = $derived<OpenPage | null>(current.page && current.page.bookId === bookId ? current.page : null)
  const flat = $derived(open ? docTokens(open.doc).flat() : [])
  let photoURL = $state('')
  $effect(() => {
    const blob = open?.photo
    if (!blob) return
    const url = URL.createObjectURL(blob)
    photoURL = url
    return () => URL.revokeObjectURL(url)
  })

  let working = $state(false)
  let status = $state('')
  let progress = $state(0)
  let errorMessage = $state('')
  let view = $state<'text' | 'photo'>('text')
  let zoom = $state(1)
  let copiedId = $state<string | null>(null)
  let pageText = $state<ReturnType<typeof PageText> | null>(null)
  let search = $state<ReturnType<typeof PageSearch> | null>(null)
  let marking = $state(false)
  let strip = $state<HTMLElement | null>(null)

  let cameraInput = $state<HTMLInputElement | null>(null)
  let galleryInput = $state<HTMLInputElement | null>(null)
  let run = 0

  /** What the next photo will be. */
  const photoLabel = $derived(
    open?.carry ? 'Retake page' : open?.continues ? 'Next page' : open || working || errorMessage ? 'New photo' : 'Take photo',
  )

  // The bottom bar's big button takes the photo while a book is open here.
  $effect(() => {
    if (!bookId) return
    shutter.action = { label: photoLabel, take: takePhoto }
    return () => (shutter.action = null)
  })

  /** Opens the camera. A new photo replaces the page, and a highlight that couldn't be saved would
   * go with it: retry those first, and let the reader decide. One that continues is carried along. */
  function takePhoto() {
    const page = open
    const unsaved = page?.passages.filter((p) => p.state === 'error' && p.id !== page.continues) ?? []
    if (!page || !unsaved.length) return void cameraInput?.click()
    for (const p of unsaved) save(page, p)
    toast.warning(unsaved.length === 1 ? "1 highlight isn't saved yet. Trying again." : `${unsaved.length} highlights aren't saved yet. Trying again.`, {
      id: 'unsaved',
      description: 'A new photo replaces this page.',
      duration: 8000,
      action: { label: 'Take photo anyway', onClick: () => cameraInput?.click() },
    })
  }

  const tickFrame = () => new Promise((r) => requestAnimationFrame(() => setTimeout(r, 0)))
  const jpeg = (c: HTMLCanvasElement) =>
    new Promise<Blob>((ok, fail) => c.toBlob((b) => (b ? ok(b) : fail(new Error('encode'))), 'image/jpeg', 0.85))

  async function chosen(input: HTMLInputElement | null) {
    const file = input?.files?.[0]
    if (input) input.value = ''
    if (!file || !bookId) return
    if (unfinishedBook) {
      replacement = file
      return
    }
    await readFile(file)
  }

  async function readFile(file: File) {
    replacement = null
    const mine = begin()
    try {
      await tickFrame()
      await read(mine, { photo: await decode(file), turned: 0, findUpright: true, highlights: usesModel && lifting })
    } catch (e) {
      failed(mine, e)
    }
  }

  /** Turns the page a quarter turn clockwise. The phone reads it again; a model's reading
   * doesn't depend on which way up the photo is, so only the photo turns. */
  async function rotateQuarter() {
    const page = open
    if (!page) return
    const turned = ((page.stats.turned + 90) % 360) as Turn
    const upright = rotate(await decode(page.photo), 90)
    if (page !== open) return
    if (page.doc.engine === 'openrouter' || page.doc.engine === 'openai') {
      page.photo = await jpeg(upright)
      page.stats.turned = turned
      persist()
      return
    }
    const mine = begin()
    try {
      await read(mine, { photo: upright, turned, findUpright: false }, true)
    } catch (e) {
      failed(mine, e)
    }
  }

  function begin(): number {
    const mine = ++run
    working = true
    errorMessage = ''
    view = 'text'
    status = 'Preparing the photo…'
    progress = 0
    return mine
  }

  function failed(mine: number, e: unknown) {
    if (mine !== run) return
    console.error(e)
    errorMessage = "Couldn't read this photo. Try again, or take a new one."
    working = false
  }

  /** What a page read now carries on from: a passage waiting for its next page, or the one an
   * unfinished page (photographed or turned again) already carries. */
  async function carryOver(again: boolean): Promise<Carry | undefined> {
    const page = open
    if (!page || page.carry || again) return page?.carry
    const p = page.passages.find((q) => q.id === page.continues)
    if (!p) return
    await lifts // it may still be waiting its turn
    await settle(p)
    if (page !== open) return
    return {
      id: p.id,
      serverId: p.serverId,
      text: p.text,
      from: p.lead?.from || page.pageNumber,
      pages: pagesOf(page, p),
      kind: page.doc.blocks[flat[p.end].block].kind,
      color: p.color,
      last: page.pageNumber,
      offered: page.offered,
    }
  }

  /** `again`: the open page's own photo, turned. */
  async function read(mine: number, input: DecodeInput, again = false) {
    const out = await decodePage(input, decoding, (s, p) => {
      if (mine !== run) return
      status = s
      progress = p
    })
    if (mine !== run) return
    // One fewer free page today; the server keeps the real count.
    if (out.doc.source === 'community' && decoding?.community) decoding.community.left = Math.max(decoding.community.left - 1, 0)
    const photo = await jpeg(out.upright)
    if (mine !== run) return
    const before = open
    const carry = await carryOver(again)
    if (mine !== run) return
    const words = docTokens(out.doc).flat()
    let found = lifted(out.doc, words)
    const saved = found.length ? await listHighlights(bookId).catch(() => []) : []
    if (mine !== run) return
    // A passage carried here: does this page open with the rest of it?
    const first = bodyStart(out.doc, words)
    const opening = found.find((f) => f.start <= first && f.end >= first)
    // The same page again, when its number can't tell.
    const retaken = !!before && !before.carry && docText(before.doc) === docText(out.doc)
    let fate = carry && carryOn(carry, out.doc.pageNumber ?? '', opening)
    if (carry?.offered && retaken && carry.serverId !== undefined) fate = 'drop'
    // The new page replaces the open one. Its highlights are already saved to their book.
    current.page = {
      bookId,
      doc: out.doc,
      photo,
      passages: [],
      pageNumber: out.doc.pageNumber ?? '',
      stats: { ms: out.ms, firstRun: !!out.firstRun, turned: out.turned },
      notice: out.notice ?? '',
      carry: carry && fate !== 'drop' ? $state.snapshot(carry) : undefined,
    }
    if (input.highlights && out.doc.engine === 'openrouter') current.page.lift = { found: found.length, had: 0 }
    if (carry && opening && fate === 'join') {
      finish(opening.start, opening.end, true)
      found = found.filter((f) => f !== opening)
      toast(`Joined with the part from ${carry.pages ? pagesLabel(carry.pages) : 'the page before'}.`)
    }
    if (open && found.length) lift(open, found, saved)
    if (open) offerNext(open)
    persistNow()
    working = false
    if (fate === 'ask') showStrip('start')
  }

  // --- highlights lifted off the page ---
  /** The lifted highlights being saved: one after another, so the book keeps the page's order. */
  let lifts: Promise<void> = Promise.resolve()

  /** Adds the marks found on the page as highlights, and saves those the book doesn't have. */
  function lift(page: OpenPage, found: Lifted[], saved: Awaited<ReturnType<typeof listHighlights>>) {
    const left = [...saved]
    const fresh: string[] = []
    let had = 0
    for (const { start, end, color } of found) {
      const p = makePassage(flat, start, end)
      const known = alreadySaved(left, p.text, page.pageNumber)
      if (known) had++
      if (known === 'part') continue // within a highlight that's already joined over its pages
      if (known) left.splice(left.indexOf(known), 1)
      else fresh.push(p.id)
      page.passages.push({ ...p, color, serverId: known?.id, state: known ? 'saved' : 'saving' })
    }
    page.passages.sort((x, y) => x.start - y.start)
    if (page.lift) page.lift.had = had
    lifts = (async () => {
      for (const id of fresh) {
        const p = page.passages.find((q) => q.id === id)
        if (!p || p.serverId !== undefined) continue // removed or saved meanwhile
        send(page, p)
        await chains.get(id)
      }
    })()
  }

  /** A lifted highlight that runs to the foot of the page probably carries on: offer the next. */
  function offerNext(page: OpenPage) {
    if (page.carry || page.continues) return // the reader is still placing the last one
    const p = page.passages.find((q) => q.color && q.end >= bodyEnd(page.doc, flat) && q.start <= bodyEnd(page.doc, flat))
    if (!p) return
    page.continues = p.id
    page.offered = true
  }

  // --- saving highlights, as they're made ---
  // Each highlight's saves run one after another (create, then changes, then delete), so a
  // change made while it's being created isn't lost.
  const chains = new Map<string, Promise<void>>()
  const timers = new Map<string, ReturnType<typeof setTimeout>>()

  /** A highlight's whole text and pages: this page's part, after what earlier pages have of it. */
  function textOf(page: OpenPage, p: OpenPassage): string {
    const here = rangeText(flat, p.start, p.end)
    if (!p.lead) return here
    return joinPages(p.lead.text, here, startsParagraph(p.lead.kind, page.doc.blocks[flat[p.start].block]))
  }
  const pagesOf = (page: OpenPage, p: OpenPassage) => pageRange(p.lead?.from ?? '', page.pageNumber)

  function enqueue(id: string, job: () => Promise<void>) {
    const next = (chains.get(id) ?? Promise.resolve()).then(job, job)
    chains.set(id, next)
  }

  /** Saves a highlight's text and page number: creates it the first time, updates it after. */
  function save(page: OpenPage, p: OpenPassage, delay = 0) {
    p.state = 'saving'
    clearTimeout(timers.get(p.id))
    timers.set(
      p.id,
      setTimeout(() => send(page, p), delay),
    )
    persist()
  }

  function send(page: OpenPage, p: OpenPassage) {
    timers.delete(p.id)
    enqueue(p.id, async () => {
      if (!page.passages.includes(p)) return // removed meanwhile
      p.state = 'saving'
      const pageNumber = pagesOf(page, p)
      try {
        if (p.serverId === undefined) {
          const h = await addHighlight(page.bookId, { text: p.text, pageNumber, engine: page.doc.engine, color: p.color })
          p.serverId = h.id
        } else {
          await updateHighlight(p.serverId, { text: p.text, pageNumber })
        }
        p.state = 'saved'
      } catch {
        p.state = 'error'
      }
      // The camera may be open over this page: keep the ID before the phone can close the app.
      if (page.continues || p.color) persistNow()
      else persist()
    })
  }

  /** Waits for a highlight's saves, sending one that's still waiting for the reader to pause. */
  async function settle(p: OpenPassage) {
    if (timers.has(p.id) && open) {
      clearTimeout(timers.get(p.id))
      send(open, p)
    }
    await chains.get(p.id)
  }

  function forget(p: OpenPassage) {
    clearTimeout(timers.get(p.id))
    timers.delete(p.id)
    enqueue(p.id, async () => {
      if (p.serverId !== undefined) await deleteHighlight(p.serverId).catch(() => {})
    })
  }

  /** A new highlight; any it touches are merged into it (keeping the one that began on an earlier
   * page, else the first saved one). Returns its ID. */
  function highlight(a: number, b: number): string | undefined {
    const page = open
    if (!page) return
    let start = Math.min(a, b)
    let end = Math.max(a, b)
    const keep: OpenPassage[] = []
    const merged: OpenPassage[] = []
    for (const p of page.passages) {
      if (p.end < start || p.start > end) keep.push(p)
      else {
        merged.push(p)
        start = Math.min(start, p.start)
        end = Math.max(end, p.end)
      }
    }
    const into = merged.find((p) => p.lead) ?? merged.find((p) => p.serverId !== undefined) ?? merged[0]
    for (const p of merged) if (p !== into) forget(p)
    if (into && merged.some((p) => p.id === page.continues)) page.continues = into.id
    let id: string
    if (into) {
      into.start = start
      into.end = end
      into.text = textOf(page, into)
      into.edited = false
      id = into.id
      page.passages = [...keep, into].sort((x, y) => x.start - y.start)
    } else {
      const p: OpenPassage = { ...makePassage(flat, start, end), state: 'saving' }
      id = p.id
      page.passages = [...keep, p].sort((x, y) => x.start - y.start)
    }
    // Save the proxy that's now in the list.
    save(page, page.passages.find((q) => q.id === id)!)
    search?.close()
    return id
  }

  // --- passages that carry on to the next page ---
  const showStrip = (block: ScrollLogicalPosition) => tick().then(() => strip?.scrollIntoView({ block }))

  /** The passage carries on: it takes the rest of this page, and the camera opens for the next.
   * `id` when it's already a highlight. Runs within the tap, or the browser won't open the camera. */
  function continueFrom(a: number, b: number, id: string | null) {
    const page = open
    if (!page) return
    const end = Math.max(b, bodyEnd(page.doc, flat))
    if (page.carry) {
      id = page.carry.id
      finish(a, end)
    }
    const p = page.passages.find((q) => q.id === id)
    // One that's already there stays as it is, with any changes made to its text by hand.
    page.continues = p && p.start === a && p.end === end ? p.id : highlight(a, end)
    page.offered = false
    persistNow()
    showStrip('center')
    cameraInput?.click()
  }

  /** The end of a passage carried over from the last page: it's one highlight now. Any lifted here
   * that it touches become part of it. `itself`: its ink showed where it ends, not the reader. */
  function finish(a: number, b: number, itself = false) {
    const page = open
    const carry = page?.carry
    if (!page || !carry) return
    const { id, serverId, text, from, kind, color } = $state.snapshot(carry)
    const touches = (q: OpenPassage) => q.start <= b && q.end >= a
    const taken = page.passages.filter(touches)
    for (const q of taken) forget(q)
    a = Math.min(a, ...taken.map((q) => q.start))
    b = Math.max(b, ...taken.map((q) => q.end))
    page.passages = [
      ...page.passages.filter((q) => !taken.includes(q)),
      { ...makePassage(flat, a, b), id, serverId, color, lead: { text, from, kind }, state: 'saving' as const },
    ].sort((x, y) => x.start - y.start)
    page.carry = undefined
    const p = page.passages.find((q) => q.id === id)!
    p.text = textOf(page, p)
    save(page, p)
    search?.close()
    // The reader said where this one ends; another may still run to the foot of the page.
    if (!itself && b < bodyEnd(page.doc, flat)) offerNext(page)
  }

  /** It doesn't carry on after all: what's saved of it stays as it is. */
  async function stopCarrying() {
    const page = open
    if (!page) return
    const kept = (pages: string) => toast(`Kept the part from ${pages ? pagesLabel(pages) : 'the page before'}.`)
    const carry = page.carry
    if (!carry) {
      page.continues = undefined
      page.offered = false
      persist()
      return
    }
    if (carry.serverId === undefined) {
      // The last page's part never reached the server: save it before letting go of it.
      try {
        const h = await addHighlight(page.bookId, { text: carry.text, pageNumber: carry.pages, engine: page.doc.engine, color: carry.color })
        carry.serverId = h.id
      } catch {
        toast.error("Couldn't save the part from the page before. Check your connection and try again.")
        return
      }
    }
    page.carry = undefined
    offerNext(page)
    persist()
    kept(carry.pages)
  }

  function update(id: string, start: number, end: number) {
    const page = open
    const p = page?.passages.find((q) => q.id === id)
    if (!page || !p || (p.start === start && p.end === end)) return
    p.start = start
    p.end = end
    p.text = textOf(page, p)
    p.edited = false
    if (page.offered && page.continues === id && end < bodyEnd(page.doc, flat)) page.continues = undefined
    save(page, p, 700) // marks move in bursts: save once they settle
  }

  function remove(id: string) {
    const page = open
    const p = page?.passages.find((q) => q.id === id)
    if (!page || !p) return
    const snapshot = $state.snapshot(p)
    page.passages = page.passages.filter((q) => q.id !== id)
    if (page.continues === id) page.continues = undefined
    forget(p)
    persist()
    toast('Highlight removed.', {
      duration: 5000,
      action: {
        label: 'Undo',
        onClick: () => {
          if (current.page !== page) return
          const back: OpenPassage = { ...snapshot, serverId: undefined, state: 'saving' }
          page.passages = [...page.passages, back].sort((x, y) => x.start - y.start)
          save(page, page.passages.find((q) => q.id === back.id)!)
        },
      },
    })
  }

  function edit(id: string, text: string) {
    const page = open
    const p = page?.passages.find((q) => q.id === id)
    if (!page || !p) return
    p.text = text
    p.edited = true
    if (text.trim()) save(page, p, 800)
  }

  function setPageNumber(value: string) {
    const page = open
    if (!page) return
    const v = value.trim().slice(0, 20)
    if (v === page.pageNumber) return
    page.pageNumber = v
    for (const p of page.passages) save(page, p)
    persist()
  }

  async function copy(text: string, id: string) {
    try {
      await navigator.clipboard.writeText(text)
      copiedId = id
      setTimeout(() => copiedId === id && (copiedId = null), 1500)
    } catch {
      // Clipboard blocked; the text can still be selected in the box.
    }
  }

  const saved = $derived(open ? open.passages.filter((p) => p.state === 'saved').length : 0)

  /** What came of looking for highlighter marks. */
  const liftLine = $derived.by(() => {
    if (!open?.lift) return ''
    const { found, had } = open.lift
    if (!found) return 'No highlighter marks found on this page. You can still select passages below.'
    const n = (k: number) => `${k} ${k === 1 ? 'highlight' : 'highlights'}`
    if (had === found) return `${n(found)} found, already in this book.`
    return `${n(found)} lifted from the page${had ? `, ${had} of them already in this book` : ''}. Tap one to adjust or remove it.`
  })

  /** The last few words, to show where a passage broke off. */
  const tail = (text: string) => {
    const words = text.split(/\s+/)
    return words.length > 8 ? '…' + words.slice(-8).join(' ') : text
  }

  const secs = (ms: number) => (ms / 1000).toFixed(1) + ' s'
  const statsLine = $derived.by(() => {
    if (!open) return ''
    const { doc, stats } = open
    const left = decoding?.community?.left ?? 0
    const reader =
      doc.engine === 'openrouter' && doc.source === 'community'
        ? `Read by ${modelName(decoding, doc.model) || 'an AI model'}, Penqalam’s free reader,`
        : doc.engine === 'openrouter'
          ? `Read by ${modelName(decoding, doc.model) || 'an AI model'}${doc.source === 'own' ? ' with your key' : ''} via OpenRouter`
          : doc.engine === 'openai'
            ? `Read by OpenAI${doc.model ? ` (${doc.model})` : ''}`
            : 'Read on your phone (Tesseract 7)'
    return [
      `${reader} in ${secs(stats.ms)}${stats.firstRun ? ', first run' : ''}`,
      `${flat.length} words`,
      doc.confidence !== undefined ? `${Math.round(doc.confidence)}% sure` : '',
      stats.turned ? `turned ${stats.turned}°` : '',
      doc.source === 'community' && left <= 2 ? `${left} free ${left === 1 ? 'page' : 'pages'} left today` : '',
    ]
      .filter(Boolean)
      .join(' · ')
  })
</script>

<svelte:head><title>Capture · Penqalam</title></svelte:head>

<input bind:this={cameraInput} type="file" accept="image/*" capture="environment" class="hidden" aria-label="Take a photo of a page" onchange={() => chosen(cameraInput)} />
<input bind:this={galleryInput} type="file" accept="image/*" class="hidden" aria-label="Choose a photo of a page" onchange={() => chosen(galleryInput)} />

<header class="flex items-center justify-between gap-4">
  <h1 class="font-serif text-3xl font-semibold md:text-4xl">Capture</h1>
  {#if bookId && (open || working || errorMessage)}
    <Button variant="ghost" class="hidden h-11 gap-2 md:inline-flex" onclick={takePhoto}>
      <Camera class="size-4" /> {photoLabel}
    </Button>
  {/if}
</header>

<Sheet.Root open={!!prompt || !!replacement} onOpenChange={(open) => { if (!open) cancelChoice() }}>
  <Sheet.Content side="bottom" showCloseButton={false} class="mx-auto max-h-[90dvh] max-w-lg gap-2 overflow-y-auto rounded-t-2xl p-5 pb-[max(1.25rem,env(safe-area-inset-bottom))]">
    {#if prompt}
      <Sheet.Title class="font-serif text-2xl font-semibold text-balance wrap-anywhere">
        {pinned ? `Capture in “${prompt.title}”?` : `Make “${prompt.title}” your current read?`}
      </Sheet.Title>
      <Sheet.Description class="mb-3 text-base wrap-anywhere">
        {pinned ? `With Capture once, your next session opens “${pinned.title}”.` : 'Capture will open this book by default. You can change it later.'}
      </Sheet.Description>
      {#if pinned}
        <Button class="h-12 text-base" disabled={pinning} onclick={() => prompt && select(prompt)}>Capture once</Button>
      {/if}
      <Button class="h-12 text-base" variant={pinned ? 'outline' : 'default'} disabled={pinning} onclick={pin}>
        {pinning ? 'Saving…' : 'Make current read'}
      </Button>
      <Button class="h-11 text-base" variant="ghost" disabled={pinning} onclick={cancelChoice}>Cancel</Button>
    {:else if replacement}
      <Sheet.Title class="font-serif text-2xl font-semibold">Replace unfinished page?</Sheet.Title>
      <Sheet.Description class="mb-3 text-base wrap-anywhere">
        A new photo will replace the page from “{unfinishedBook?.title}” and discard any unsaved work.
      </Sheet.Description>
      <Button class="h-12 text-base" onclick={() => replacement = null}>Keep page</Button>
      <Button variant="destructive" class="h-11 text-base" onclick={() => replacement && readFile(replacement)}>Replace page</Button>
    {/if}
  </Sheet.Content>
</Sheet.Root>

{#if !book}
  <!-- Which book? -->
  <section class="mt-6" aria-labelledby="pick-title" data-testid="book-picker">
    <h2 id="pick-title" class="font-serif text-2xl font-medium" class:sr-only={!books}>
      {books && !pinned && books.length ? 'Choose your current read' : 'Which book is this page from?'}
    </h2>
    {#if booksError}
      <p class="mt-4 text-destructive" role="alert">{booksError}</p>
      {#if books}
        <Button href="/capture?pick" class="mt-3 h-11">Choose a book</Button>
      {:else}
        <Button class="mt-3 h-11" onclick={loadBooks}>Try again</Button>
      {/if}
    {:else if !books}
      <div class="mt-4 grid gap-2">
        {#each [0, 1, 2] as i (i)}<div class="h-16 animate-pulse rounded-lg border bg-card"></div>{/each}
      </div>
    {:else if books.length === 0}
      <p class="mt-3 text-muted-foreground">Add a book to your library first, then capture its pages.</p>
      <Button href="/scan" class="mt-4 h-11 px-5 text-base"><Plus class="size-4" /> Add a book</Button>
    {:else}
      {#if books.length > 5}
        <Input class="mt-4 h-11 text-base" placeholder="Filter your books" aria-label="Filter your books" bind:value={filter} />
      {/if}
      <ul class="mt-3 grid grid-cols-1 gap-2">
        {#each shown as b (b.id)}
          <li>
            <button type="button" onclick={() => choose(b)} class="flex w-full items-center gap-3 rounded-lg border bg-card p-2 pr-4 text-left hover:bg-muted" data-testid="pick-book">
              <BookCover book={b} size="S" class="w-9 shrink-0" />
              <span class="min-w-0">
                {#if b.id === pinned?.id}
                  <span class="block text-xs font-medium text-muted-foreground">Currently reading</span>
                {:else if !pinned && b.id === books[0]?.id && b.lastOpenedAt}
                  <span class="block text-xs font-medium text-muted-foreground">Last opened</span>
                {/if}
                <span class="block truncate font-serif text-base font-medium">{b.title}</span>
                {#if b.authors.length}<span class="block truncate text-sm text-muted-foreground">{byline(b.authors)}</span>{/if}
              </span>
            </button>
          </li>
        {/each}
      </ul>
      {#if shown.length === 0}<p class="mt-3 text-muted-foreground">No books match.</p>{/if}
      <Button href="/scan" variant="ghost" class="mt-3 h-11 gap-2"><Plus class="size-4" /> Add a book</Button>
    {/if}
  </section>
{:else}
  <div class="mt-3 flex items-center gap-3 rounded-lg border bg-card p-2" data-testid="capture-book">
    <a href="/books/{bookId}" class="flex min-w-0 flex-1 items-center gap-3">
      <BookCover {book} size="S" class="w-9 shrink-0" />
      <span class="min-w-0">
        {#if bookId !== pinned?.id}<span class="block text-xs font-medium text-primary">Temporary capture</span>{/if}
        <span class="block truncate font-serif text-base font-medium">{book.title}</span>
        {#if book.authors.length}<span class="block truncate text-sm text-muted-foreground">{byline(book.authors)}</span>{/if}
      </span>
    </a>
    <Button href="/capture?pick" variant="ghost" class="h-11 shrink-0 px-3 text-sm">Change</Button>
  </div>

  {#if unfinishedBook && !working}
    <button type="button" class="min-h-11 py-2 text-left text-sm font-medium text-primary underline underline-offset-4 wrap-anywhere"
      onclick={() => unfinishedBook && choose(unfinishedBook)}>
      Resume unfinished page in “{unfinishedBook.title}”
    </button>
  {/if}

  {#if decoding && !usesModel}
    <p class="mt-3 flex items-start gap-2 rounded-lg bg-muted px-3 py-2 text-sm text-muted-foreground">
      <Sparkles class="mt-0.5 size-4 shrink-0" />
      <span>Pages are read on your phone. <a href="/settings#reading" class="underline">Use OpenRouter</a> for the most accurate text.</span>
    </p>
  {/if}

  {#if usesModel}
    <div class="mt-3 flex items-center justify-between gap-4 px-1">
      <label for="lift" class="min-w-0 flex-1 cursor-pointer">
        <span class="block font-medium">Lift highlights from the page</span>
        <span id="lift-hint" class="block text-sm text-muted-foreground">Saves what you marked with a highlighter.</span>
      </label>
      <Switch id="lift" aria-describedby="lift-hint" checked={lifting} onCheckedChange={setLifting} data-testid="lift-switch" />
    </div>
  {/if}

  {#if working}
    <div class="mt-6" role="status" aria-live="polite">
      <div class="h-1 overflow-hidden rounded-full bg-muted">
        <div class="h-full rounded-full bg-primary transition-[width] duration-300" style:width="{Math.round(progress * 100)}%"></div>
      </div>
      <p class="mt-2 text-sm text-muted-foreground">{status}</p>
    </div>
  {:else if errorMessage}
    <div class="mt-6 rounded-lg border border-destructive/40 p-4" role="alert">
      <p>{errorMessage}</p>
      <div class="mt-3 flex gap-2">
        <Button variant="outline" class="h-11" onclick={() => galleryInput?.click()}>Choose a photo</Button>
      </div>
    </div>
  {:else if !open}
    <div class="mx-auto flex max-w-sm flex-col items-center py-6 text-center sm:py-12">
      <div class="grid size-16 place-items-center rounded-2xl bg-muted text-muted-foreground"><Camera class="size-7" /></div>
      <h2 class="mt-6 font-serif text-2xl font-medium">Photograph a page</h2>
      <p class="mt-2 text-muted-foreground">
        Take a photo or choose one from your device. Highlights save to this book with the page number.
      </p>
      <div class="mt-6 grid w-full gap-2">
        <Button class="hidden h-11 text-base md:inline-flex" onclick={takePhoto}><Camera class="size-4" /> Take a photo</Button>
        <Button variant="outline" class="h-11 text-base" onclick={() => galleryInput?.click()}><ImageIcon class="size-4" /> Choose a photo</Button>
      </div>
    </div>
  {:else}
    <div class="mt-4 flex items-center justify-between gap-2">
      <div class="inline-flex rounded-lg bg-muted p-0.5 text-sm" role="tablist" aria-label="Show">
        {#each [{ v: 'text' as const, label: 'Text' }, { v: 'photo' as const, label: 'Photo' }] as t (t.v)}
          <button
            type="button"
            role="tab"
            aria-selected={view === t.v}
            class={cn('h-9 rounded-md px-4 font-medium', view === t.v ? 'bg-background shadow-sm' : 'text-muted-foreground')}
            onclick={() => (view = t.v)}>{t.label}</button
          >
        {/each}
      </div>
      {#if view === 'photo'}
        <div class="flex shrink-0 items-center gap-1">
          <Button variant="ghost" size="icon" class="size-9" aria-label="Rotate the page" title="Rotate the page" onclick={rotateQuarter}>
            <RotateCw class="size-4" />
          </Button>
          <Button variant="ghost" size="icon" class="size-9" aria-label="Zoom out" disabled={zoom <= 1} onclick={() => (zoom = Math.max(1, zoom - 0.5))}>
            <ZoomOut class="size-4" />
          </Button>
          <Button variant="ghost" size="icon" class="size-9" aria-label="Zoom in" disabled={zoom >= 3} onclick={() => (zoom = Math.min(3, zoom + 0.5))}>
            <ZoomIn class="size-4" />
          </Button>
        </div>
      {:else}
        <label class="flex items-center gap-1.5 text-sm text-muted-foreground">
          Page
          <input
            class="h-9 w-20 rounded-md border bg-background px-2 text-base text-foreground placeholder:text-muted-foreground/70"
            placeholder="?"
            aria-label="Page number"
            data-testid="page-number-field"
            value={open.pageNumber}
            maxlength={20}
            onchange={(e) => setPageNumber((e.currentTarget as HTMLInputElement).value)}
            onkeydown={(e) => e.key === 'Enter' && (e.currentTarget as HTMLInputElement).blur()}
          />
        </label>
      {/if}
    </div>

    {#if open.carry}
      <div bind:this={strip} class="mt-3 flex scroll-mt-20 items-start gap-2 rounded-lg bg-muted py-1 pr-1 pl-3 text-sm" role="status" data-testid="carry-strip">
        <p class="min-w-0 flex-1 py-1.5">
          <span class="text-muted-foreground">Continuing from {open.carry.pages ? pagesLabel(open.carry.pages) : 'the page before'}</span>
          <span class="block font-serif text-base">“{tail(open.carry.text)}”</span>
          <!-- Here, not over the text as usual: the toolbar would cover it. -->
          <span class="mt-1 block text-muted-foreground">Tap the passage’s last word, then Finish.</span>
        </p>
        <Button variant="ghost" size="icon" class="size-9 shrink-0" aria-label="Stop continuing" title="Stop continuing" onclick={stopCarrying}>
          <X class="size-4" />
        </Button>
      </div>
    {/if}

    {#if view === 'text'}
      {#if open.notice}
        <p class="mt-3 flex items-start gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm" role="status" data-testid="capture-notice">
          <TriangleAlert class="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400" />
          <span>{open.notice}</span>
        </p>
      {/if}
      {#if open.lift && flat.length}
        <p class="mt-3 flex items-start gap-2 rounded-lg bg-muted px-3 py-2 text-sm" role="status" data-testid="lift-result">
          <Highlighter class="mt-0.5 size-4 shrink-0 text-muted-foreground" />
          <span>{liftLine}</span>
        </p>
      {/if}
      {#if flat.length === 0}
        <p class="mt-6 text-muted-foreground">
          No text found on this photo. Try <button type="button" class="underline" onclick={() => (view = 'photo')}>rotating it</button>, or take a closer
          photo in good light.
        </p>
      {:else}
        {#if !open.carry}
          <p class="mt-3 text-sm text-muted-foreground">
            <span class="pointer-fine:hidden">Long-press a word to start a highlight, or search for it.</span>
            <span class="hidden pointer-fine:inline">Drag across words, or click one, to start a highlight, or search for it.</span>
          </p>
        {/if}
        <article class="{open.carry ? 'mt-8' : 'mt-3'} rounded-lg border bg-card px-5 py-6 sm:px-8" data-testid="capture-text">
          <PageText
            bind:this={pageText}
            doc={open.doc}
            passages={open.passages}
            onhighlight={highlight}
            onupdate={update}
            onremove={remove}
            carrying={!!open.carry}
            onnext={continueFrom}
            onfinish={finish}
            onstop={stopCarrying}
            onactive={(a) => (marking = a)}
          />
        </article>
        {#if open.continues}
          <div bind:this={strip} class="mt-3 rounded-lg bg-muted p-3 pt-1 text-sm" role="status" data-testid="next-strip">
            <div class="-mr-2 flex items-center justify-between gap-2">
              <p>{open.offered ? 'This highlight runs to the end of the page. Does it continue on the next?' : 'Your highlight continues on the next page.'}</p>
              <Button variant="ghost" size="icon" class="size-9 shrink-0" aria-label="Stop continuing" title="Stop continuing" onclick={stopCarrying}>
                <X class="size-4" />
              </Button>
            </div>
            <div class="mt-1 flex flex-wrap gap-2">
              <Button class="hidden h-11 md:inline-flex" onclick={takePhoto}><Camera class="size-4" /> Take a photo</Button>
              <Button variant="outline" class="h-11" onclick={() => galleryInput?.click()}><ImageIcon class="size-4" /> Choose a photo</Button>
            </div>
          </div>
        {/if}
        <PageSearch bind:this={search} {flat} busy={marking} onselect={(a, b) => pageText?.selectWords(a, b)} />
      {/if}
    {:else}
      <div class="mt-2 max-h-[75dvh] overflow-auto rounded-lg border bg-muted">
        <div style:width="{zoom * 100}%">
          <img src={photoURL} alt="The photographed page" class="block h-auto w-full" />
        </div>
      </div>
    {/if}

    <p class="mt-3 text-xs text-muted-foreground" data-testid="capture-stats">{statsLine}</p>

    <section class="mt-6" aria-labelledby="highlights">
      <h2 id="highlights" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">
        Highlights{open.passages.length ? ` · ${saved} saved` : ''}
      </h2>
      {#if open.passages.length === 0}
        <p class="mt-3 text-muted-foreground">Nothing highlighted on this page yet. Highlights are saved to the book as you make them.</p>
      {/if}
      <ul class="mt-3 grid gap-3">
        {#each open.passages as p (p.id)}
          <li class={['rounded-lg border border-l-4 bg-card p-3', highlightEdge(p.color)]} data-testid="passage" data-color={p.color}>
            {#if p.color}<span class="sr-only">{highlightName(p.color)}</span>{/if}
            <div class="flex items-center gap-2 text-xs text-muted-foreground">
              <span class="flex items-center gap-1" data-testid="save-state" data-state={p.state}>
                {#if p.state === 'saved'}
                  <Check class="size-3.5 text-primary" /> Saved{pagesOf(open, p) ? ` · ${pagesLabel(pagesOf(open, p))}` : ''}{p.edited ? ' · edited' : ''}
                {:else if p.state === 'saving'}
                  <LoaderCircle class="size-3.5 animate-spin" /> Saving…
                {:else}
                  <CircleAlert class="size-3.5 text-destructive" /> Not saved ·
                  <button type="button" class="font-medium text-primary underline-offset-2 hover:underline" onclick={() => save(open, p)}>Retry</button>
                {/if}
              </span>
              <Button variant="ghost" size="icon" class="ml-auto size-8" aria-label="Copy highlight" onclick={() => copy(p.text, p.id)}>
                {#if copiedId === p.id}<Check class="size-4" />{:else}<Copy class="size-4" />{/if}
              </Button>
              <Button variant="ghost" size="icon" class="size-8" aria-label="Remove highlight" onclick={() => remove(p.id)}>
                <X class="size-4" />
              </Button>
            </div>
            <textarea
              class="mt-1 field-sizing-content min-h-12 w-full resize-none rounded-md bg-transparent p-1 font-serif text-lg leading-snug focus:ring-2 focus:ring-ring/50 focus:outline-none"
              aria-label="Highlight text"
              value={p.text}
              oninput={(e) => edit(p.id, (e.currentTarget as HTMLTextAreaElement).value)}
            ></textarea>
          </li>
        {/each}
      </ul>
    </section>
  {/if}
{/if}
