<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { afterNavigate, replaceState } from '$app/navigation'
  import Plus from '@lucide/svelte/icons/plus'
  import Search from '@lucide/svelte/icons/search'
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import X from '@lucide/svelte/icons/x'
  import Settings from '@lucide/svelte/icons/settings'
  import LayoutGrid from '@lucide/svelte/icons/layout-grid'
  import List from '@lucide/svelte/icons/list'
  import Brain from '@lucide/svelte/icons/brain'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import EmptyState from '$lib/components/EmptyState.svelte'
  import BookCover from '$lib/components/BookCover.svelte'
  import AddBookSheet from '$lib/components/AddBookSheet.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Skeleton } from '$lib/components/ui/skeleton'
  import { errorMessage } from '$lib/api'
  import { byline, findBooks, listBooks, type Book } from '$lib/books'
  import { refreshInfo, refreshing } from '$lib/refresh.svelte'
  import { getReview, libraryCard, type Overview } from '$lib/review'

  let books = $state<Book[] | null>(null)
  let current = $state<Book | null>(null)
  let error = $state('')
  let adding = $state(false)
  // Offered once there is something to remember.
  let review = $state<Overview | null>(null)
  const reviewCard = $derived(review && (review.started || books?.some((b) => b.highlightCount > 0)) ? libraryCard(review) : null)

  let scrolled = $state(false)
  let searching = $state(false)
  let query = $state('')
  let field = $state<HTMLInputElement | null>(null)
  let searchButton = $state<HTMLButtonElement | null>(null)
  let shelfPosition = 0
  const showField = $derived(!!books?.length && (scrolled || searching))
  const filtering = $derived(!!query.trim())
  const shown = $derived(findBooks(books ?? [], query))

  // Separate thresholds keep a small reversal of a swipe from flipping the header back.
  function updateHeader() {
    if (window.scrollY >= 64) scrolled = true
    else if (window.scrollY <= 16) scrolled = false
  }

  async function openSearch() {
    if (searching) return
    shelfPosition = window.scrollY
    searching = true
    await tick()
    field?.focus({ preventScroll: true })
  }

  async function changeQuery(value: string) {
    query = value
    // The first match should be visible even when starting halfway down a long shelf.
    await tick()
    window.scrollTo(0, 0)
  }

  function clearSearch() {
    changeQuery('')
    field?.focus({ preventScroll: true })
  }

  async function closeSearch() {
    field?.blur()
    query = ''
    await tick()
    window.scrollTo(0, shelfPosition)
    updateHeader()
    searching = false
    await tick()
    if (!scrolled) searchButton?.focus({ preventScroll: true })
  }

  // Cards or list; remembered on this device.
  let view = $state<'cards' | 'list'>('cards')
  function setView(v: 'cards' | 'list') {
    view = v
    localStorage.setItem('libraryView', v)
  }

  // Again when the reader comes back to a page left open: the card may be yesterday's.
  function loadReview() {
    if (document.hidden) return
    getReview().then(
      (r) => (review = r),
      () => {}, // the shelf matters more; the card just isn't there
    )
  }

  // The scanner links to /library?add. Wait for the router before removing the flag.
  afterNavigate(({ to }) => {
    if (to?.url.searchParams.has('add')) {
      adding = true
      replaceState('/library', {})
    }
  })

  onMount(async () => {
    updateHeader()
    if (localStorage.getItem('libraryView') === 'list') view = 'list'
    loadReview()
    try {
      const r = await listBooks()
      books = r.books
      current = r.continue
    } catch (e) {
      error = errorMessage(e)
    }
  })

  async function refresh(book: Book) {
    const fresh = await refreshInfo(book)
    if (!fresh || !books) return
    books = books.map((b) => (b.id === fresh.id ? fresh : b))
    if (current?.id === fresh.id) current = fresh
  }
</script>

<svelte:document onvisibilitychange={loadReview} />
<svelte:window onscroll={updateHeader} onkeydown={(e) => {
  if (searching && e.key === 'Escape' && !e.isComposing) {
    e.preventDefault()
    closeSearch()
  }
}} />
<svelte:head><title>Library · Penqalam</title></svelte:head>

<!-- Both states occupy the same row, so revealing search never moves the shelf. -->
<header class="sticky top-0 z-10 -mx-5 -my-2 grid bg-background px-5 py-2 md:-mx-8 md:px-8">
  <div class="col-start-1 row-start-1 flex items-center justify-between gap-4 transition-opacity duration-150" class:opacity-0={showField}>
    <h1 class="font-serif text-3xl font-semibold md:text-4xl">Library</h1>
    <div class="flex items-center gap-1" inert={showField}>
      {#if books?.length}
        <Button bind:ref={searchButton} variant="ghost" size="icon" class="size-11" aria-label="Search library" title="Search library" onclick={openSearch}>
          <Search class="size-5" />
        </Button>
      {/if}
      <Button variant="ghost" size="icon" class="size-11" aria-label="Add a book" title="Add a book" onclick={() => (adding = true)}>
        <Plus class="size-5" />
      </Button>
      <Button href="/settings" variant="ghost" size="icon" class="size-11 md:hidden" aria-label="Settings">
        <Settings class="size-5" />
      </Button>
    </div>
  </div>
  {#if books?.length}
    <form
      role="search"
      class="relative col-start-1 row-start-1 transition-opacity duration-150"
      class:opacity-0={!showField}
      inert={!showField}
      onsubmit={(e) => { e.preventDefault(); field?.blur() }}
    >
      {#if searching}
        <Button variant="ghost" size="icon" class="absolute inset-y-0 left-0 size-11" aria-label="Close search" onclick={closeSearch}>
          <ArrowLeft class="size-5" />
        </Button>
      {:else}
        <Search class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
      {/if}
      <Input
        bind:ref={field}
        type="search"
        placeholder="Search by title or author"
        aria-label="Search by title or author"
        enterkeyhint="search"
        autocomplete="off"
        class="h-11 px-11 text-base [&::-webkit-search-cancel-button]:hidden"
        value={query}
        onfocus={openSearch}
        oninput={(e) => changeQuery(e.currentTarget.value)}
      />
      {#if query}
        <Button variant="ghost" size="icon" class="absolute inset-y-0 right-0 size-11 text-muted-foreground" aria-label="Clear search" onclick={clearSearch}>
          <X class="size-4" />
        </Button>
      {/if}
    </form>
  {/if}
</header>

{#if error}
  <p class="mt-8 text-destructive" role="alert">{error}</p>
{:else if books === null}
  <div class="mt-8 grid grid-cols-3 gap-x-4 gap-y-6 sm:grid-cols-4" aria-label="Loading your books">
    {#each [0, 1, 2] as i (i)}<Skeleton class="aspect-[2/3] w-full rounded-[3px]" />{/each}
  </div>
{:else if books.length === 0}
  <EmptyState title="Your shelf is empty">
    <p>Add the book you're reading, and its highlights will gather here.</p>
    <Button class="mt-6 h-11 px-5 text-base" onclick={() => (adding = true)}>
      <Plus class="size-4" /> Add a book
    </Button>
  </EmptyState>
{:else}
  {#if reviewCard && !filtering}
    <a href="/review" class="mt-6 flex items-center gap-4 rounded-xl border bg-card p-3 pr-4 transition-colors hover:bg-muted" data-testid="review-card">
      <span class="grid size-11 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary"><Brain class="size-5" /></span>
      <span class="grid min-w-0 flex-1">
        <span class="font-serif text-lg font-medium">{reviewCard.title}</span>
        <span class="text-sm text-muted-foreground">{reviewCard.detail}</span>
      </span>
      <ChevronRight class="size-5 shrink-0 text-muted-foreground" />
    </a>
  {/if}
  {#if current && !filtering}
    <a
      href="/books/{current.id}"
      class="{reviewCard ? 'mt-3' : 'mt-6'} flex items-center gap-4 rounded-xl border bg-card p-3 pr-4 transition-colors hover:bg-muted"
    >
      <BookCover book={current} size="S" class="w-11 shrink-0" loading={refreshing.has(current.id)} />
      <span class="grid min-w-0 flex-1">
        <span class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">Currently reading</span>
        <span class="truncate font-serif text-lg font-medium">{current.title}</span>
        {#if current.authors.length}<span class="truncate text-sm text-muted-foreground">{byline(current.authors)}</span>{/if}
      </span>
      <ChevronRight class="size-5 shrink-0 text-muted-foreground" />
    </a>
  {/if}

  <div class="mt-6 flex items-center justify-between">
    <p class="text-sm text-muted-foreground tabular-nums" aria-live="polite" aria-atomic="true">
      {filtering ? `${shown.length} of ${books.length}` : books.length} {books.length === 1 ? 'book' : 'books'}
    </p>
    <div class="flex rounded-lg border p-0.5" role="radiogroup" aria-label="View">
      {#each [{ v: 'cards', label: 'Cards', icon: LayoutGrid }, { v: 'list', label: 'List', icon: List }] as const as opt (opt.v)}
        <button
          type="button"
          role="radio"
          aria-checked={view === opt.v}
          aria-label={opt.label}
          title={opt.label}
          class="grid size-9 place-items-center rounded-md text-muted-foreground transition-colors hover:text-foreground aria-checked:bg-muted aria-checked:text-primary"
          onclick={() => setView(opt.v)}
        >
          <opt.icon class="size-4" />
        </button>
      {/each}
    </div>
  </div>

  {#if !shown.length}
    <div class="mt-8 text-center">
      <p class="text-muted-foreground">No books match your search.</p>
      <Button variant="link" class="h-11 text-base" onclick={clearSearch}>Clear search</Button>
    </div>
  {:else if view === 'cards'}
    <ul class="mt-4 grid grid-cols-3 gap-x-4 gap-y-6 sm:grid-cols-4">
      {#each shown as book (book.id)}
        <li class="min-w-0">
          <BookCover
            {book}
            href="/books/{book.id}"
            loading={refreshing.has(book.id)}
            onrefresh={() => refresh(book)}
          />
          <a href="/books/{book.id}" class="mt-2 line-clamp-2 text-sm leading-snug font-medium" tabindex="-1">{book.title}</a>
          {#if book.authors.length}<p class="truncate text-xs text-muted-foreground">{book.authors[0]}</p>{/if}
        </li>
      {/each}
    </ul>
  {:else}
    <ul class="mt-2 divide-y">
      {#each shown as book (book.id)}
        <li class="flex items-center gap-4 py-3">
          <BookCover
            {book}
            size="S"
            href="/books/{book.id}"
            class="w-12 shrink-0"
            loading={refreshing.has(book.id)}
            onrefresh={() => refresh(book)}
          />
          <a href="/books/{book.id}" class="grid min-w-0 flex-1" tabindex="-1">
            <span class="truncate font-serif text-lg font-medium">{book.title}</span>
            {#if book.authors.length}<span class="truncate text-sm text-muted-foreground">{byline(book.authors)}</span>{/if}
          </a>
        </li>
      {/each}
    </ul>
  {/if}
{/if}

<AddBookSheet bind:open={adding} />
