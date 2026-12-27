<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { page } from '$app/state'
  import { afterNavigate, goto, replaceState } from '$app/navigation'
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import LibraryBig from '@lucide/svelte/icons/library-big'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import ReviewBooks from '$lib/components/ReviewBooks.svelte'
  import ReviewReminder from '$lib/components/ReviewReminder.svelte'
  import ReviewQuestion from '$lib/components/ReviewQuestion.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Skeleton } from '$lib/components/ui/skeleton'
  import { errorMessage } from '$lib/api'
  import { relogin } from '$lib/relogin'
  import { listBooks, type Book } from '$lib/books'
  import {
    advance,
    currentItem,
    getBookSession,
    getReview,
    getSession,
    practiceRun,
    progress,
    sendTimeZone,
    startRun,
    whatNow,
    type Mark,
    type Overview,
    type Run,
    type Session,
  } from '$lib/review'

  type View =
    | { kind: 'loading' }
    | { kind: 'error'; message: string }
    | { kind: 'choose'; books: Book[]; suggested: number | null }
    | { kind: 'preparing' }
    | { kind: 'asking' }
    | { kind: 'end'; done: boolean; failed: boolean; more: Session | null }
    | { kind: 'practised'; title: string }
  let view = $state<View>({ kind: 'loading' })
  let run = $state<Run>({ items: [], retry: [], at: 1, total: 0 })
  const now = $derived(currentItem(run))

  // Each load replaces the last, and none outlives the page.
  let load = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  onDestroy(() => {
    load++
    clearTimeout(timer)
  })
  async function attempt(fn: (mine: () => boolean) => Promise<void>) {
    const n = ++load
    clearTimeout(timer)
    const mine = () => n === load
    try {
      await fn(mine)
    } catch (e) {
      if (mine() && !relogin(e)) view = { kind: 'error', message: errorMessage(e) }
    }
  }

  // The question in the reminder that was opened, asked first.
  let first = 0
  // The book being practised, from /review?book=; 0 = today's review.
  let book = $state(0)
  const wantBook = () => Number(page.url.searchParams.get('book')) || 0

  onMount(() => {
    book = wantBook()
    if (book) return void practise()
    first = Number(page.url.searchParams.get('q')) || 0
    const want = page.url.searchParams.get('choose')
    if (want === null) start()
    else choose(Number(want) || null)
  })
  // Once the router is ready: on a direct load it isn't yet when the page mounts.
  afterNavigate(({ from, to }) => {
    if (wantBook() !== book) {
      book = wantBook()
      return void (book ? practise() : start())
    }
    if (book) return // the address keeps the book, so a reload carries on with it
    if (page.url.search) replaceState('/review', {})
    if (from?.route.id === to?.route.id) refresh() // the rail's Review icon, tapped here
  })

  // "Done for today" may be yesterday's, on a page left open: look again, quietly, when the
  // reader comes back to it.
  function refresh() {
    if (view.kind !== 'end' || document.hidden) return
    attempt((mine) =>
      today(mine).catch((e) => {
        if (mine()) relogin(e) // otherwise what's shown can stay
      }),
    )
  }

  const practise = () =>
    attempt(async (mine) => {
      view = { kind: 'loading' }
      await sendTimeZone().catch(() => {}) // what's due today depends on it
      const items = await getBookSession(book)
      if (!mine()) return
      if (!items.length) return void (view = { kind: 'practised', title: '' })
      run = practiceRun(items)
      view = { kind: 'asking' }
      scrollTo({ top: 0 })
    })

  const start = () =>
    attempt(async (mine) => {
      view = { kind: 'loading' }
      const review = await getReview()
      if (!mine()) return
      if (!review.started) return choose()
      await today(mine)
    })

  const choose = (suggested: number | null = null) =>
    attempt(async (mine) => {
      view = { kind: 'loading' }
      const [review, { books }] = await Promise.all([getReview(), listBooks()])
      if (!mine()) return
      if (review.started) return void goto('/review/books', { replaceState: true }) // only the first choice is made here
      view = { kind: 'choose', books, suggested }
    })

  const chosen = (review: Overview) => (review.started ? attempt(async (mine) => ((view = { kind: 'loading' }), today(mine))) : choose())

  async function today(mine: () => boolean) {
    // Today is the reader's day. Without it the server uses the last zone it heard, or UTC.
    await sendTimeZone().catch(() => {})
    if (mine()) await look(mine)
  }

  async function look(mine: () => boolean) {
    const s = await getSession()
    if (!mine()) return
    const what = whatNow(s)
    if (what === 'ask') begin(s)
    else if (what === 'wait') {
      view = { kind: 'preparing' }
      timer = setTimeout(() => attempt(look), 2000)
    } else await end(mine, s.doneToday > 0, s.failed)
  }

  function begin(s: Session, more = false) {
    run = startRun(s, more, first)
    view = { kind: 'asking' }
    scrollTo({ top: 0 })
  }

  async function end(mine: () => boolean, done: boolean, failed = false) {
    // Offer more only when there is more: new ideas are limited to a few a day.
    const more = done ? await getSession(true).catch(() => null) : null
    if (mine()) view = { kind: 'end', done, failed, more: more?.items.length ? more : null }
  }

  function next(o: { mark: Mark | null; dropped: boolean }) {
    const title = now?.item.book.title ?? ''
    run = advance(run, o)
    if (currentItem(run)) return scrollTo({ top: 0 })
    if (book) return void (view = { kind: 'practised', title })
    // More may be ready by now: ideas are prepared a book at a time, and the first ones don't wait.
    attempt(async (mine) => {
      view = { kind: 'loading' }
      await look(mine)
    })
  }
</script>

<svelte:document onvisibilitychange={refresh} />
<svelte:head><title>Review · Penqalam</title></svelte:head>

<div class="flex min-h-11 items-center justify-between">
  <Button href={book ? `/books/${book}` : '/library'} variant="ghost" class="-ml-3 h-11 gap-2 px-3 text-muted-foreground">
    <ArrowLeft class="size-4" /> {book ? 'Back to the book' : 'Library'}
  </Button>
  <div class="flex items-center gap-3">
    {#if view.kind === 'asking'}
      <p class="text-sm text-muted-foreground tabular-nums" data-testid="progress">{progress(run)}</p>
    {/if}
    {#if view.kind !== 'choose' && !book}
      <Button href="/review/books" variant="ghost" class="-mr-3 h-11 gap-2 px-3 text-muted-foreground"><LibraryBig class="size-4" /> Books</Button>
    {/if}
  </div>
</div>

{#if view.kind === 'loading'}
  <div class="mt-4 grid gap-3" aria-label="Loading your review">
    <Skeleton class="h-4 w-1/2" /><Skeleton class="h-8 w-full" /><Skeleton class="h-28 w-full" />
  </div>
{:else if view.kind === 'error'}
  <div class="mt-8">
    <p class="text-destructive" role="alert">{view.message}</p>
    <Button variant="outline" class="mt-4 h-11 px-5" onclick={book ? practise : start}>Try again</Button>
  </div>
{:else if view.kind === 'choose'}
  <ReviewBooks books={view.books} suggested={view.suggested} onsaved={chosen} />
{:else if view.kind === 'preparing'}
  <div class="mt-16 text-center" role="status">
    <LoaderCircle class="mx-auto size-7 animate-spin text-primary" />
    <h1 class="mt-6 font-serif text-2xl font-medium">Getting your questions ready</h1>
    <p class="mx-auto mt-2 max-w-sm text-muted-foreground">Choosing ideas worth remembering from your highlights. The first time takes a little longer.</p>
  </div>
{:else if view.kind === 'asking' && now}
  <h1 class="sr-only">{book ? `Practising ${now.item.book.title}` : 'Today’s review'}</h1>
  <div class="mt-4">
    {#key `${now.item.questionId} ${now.again}`}
      <ReviewQuestion item={now.item} again={now.again} onnext={next} />
    {/key}
  </div>
{:else if view.kind === 'practised'}
  <div class="mx-auto mt-16 max-w-sm text-center">
    {#if view.title}
      <h1 class="font-serif text-3xl font-semibold text-balance">That’s every question from {view.title}</h1>
      <p class="mt-2 text-muted-foreground">Your daily review carries on as usual.</p>
    {:else}
      <h1 class="font-serif text-2xl font-medium">No questions yet</h1>
      <p class="mt-2 text-muted-foreground">They’re made from this book’s highlights as its turn comes.</p>
    {/if}
    <Button href={`/books/${book}`} class="mt-6 h-11 px-5 text-base">Back to the book</Button>
  </div>
{:else if view.kind === 'end'}
  {@const more = view.more}
  <div class="mx-auto mt-16 max-w-sm text-center">
    {#if view.done}
      <h1 class="font-serif text-3xl font-semibold">Done for today</h1>
      <p class="mt-2 text-muted-foreground">Each idea comes back when it starts to fade.</p>
    {:else if view.failed}
      <h1 class="font-serif text-2xl font-medium">Your questions couldn’t be made</h1>
      <p class="mt-2 text-muted-foreground">The AI isn’t available right now. Penqalam tries again when you come back in ten minutes or so.</p>
    {:else}
      <h1 class="font-serif text-2xl font-medium">Nothing to review today</h1>
      <p class="mt-2 text-muted-foreground">Ideas come back when they start to fade. New highlights in your review books join by themselves.</p>
    {/if}
    <div class="mt-6 flex flex-wrap justify-center gap-2">
      <Button href="/library" class="h-11 px-5 text-base">Back to Library</Button>
      {#if more}
        <Button variant="outline" class="h-11 px-5 text-base" onclick={() => begin(more, true)}>{more.items.length} more</Button>
      {/if}
    </div>
    {#if view.done}<ReviewReminder offer />{/if}
  </div>
{/if}
