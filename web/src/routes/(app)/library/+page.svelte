<script lang="ts">
  import { onMount } from 'svelte'
  import { page } from '$app/state'
  import { replaceState } from '$app/navigation'
  import Plus from '@lucide/svelte/icons/plus'
  import Settings from '@lucide/svelte/icons/settings'
  import LayoutGrid from '@lucide/svelte/icons/layout-grid'
  import List from '@lucide/svelte/icons/list'
  import Brain from '@lucide/svelte/icons/brain'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import EmptyState from '$lib/components/EmptyState.svelte'
  import BookCover from '$lib/components/BookCover.svelte'
  import AddBookSheet from '$lib/components/AddBookSheet.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Skeleton } from '$lib/components/ui/skeleton'
  import { errorMessage } from '$lib/api'
  import { byline, listBooks, type Book } from '$lib/books'
  import { refreshInfo, refreshing } from '$lib/refresh.svelte'
  import { getReview, libraryCard, type Overview } from '$lib/review'

  let books = $state<Book[] | null>(null)
  let current = $state<Book | null>(null)
  let error = $state('')
  let adding = $state(false)
  // Offered once there is something to remember.
  let review = $state<Overview | null>(null)
  const reviewCard = $derived(review && (review.started || books?.some((b) => b.highlightCount > 0)) ? libraryCard(review) : null)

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

  onMount(async () => {
    if (localStorage.getItem('libraryView') === 'list') view = 'list'
    // /library?add opens the add-a-book sheet (the scanner's "Search by title" lands here).
    if (page.url.searchParams.has('add')) {
      adding = true
      replaceState('/library', {})
    }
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
<svelte:head><title>Library · Penqalam</title></svelte:head>

<header class="flex items-center justify-between gap-4">
  <h1 class="font-serif text-3xl font-semibold md:text-4xl">Library</h1>
  <div class="flex items-center gap-1">
    <Button variant="ghost" size="icon" class="size-11" aria-label="Add a book" title="Add a book" onclick={() => (adding = true)}>
      <Plus class="size-5" />
    </Button>
    <Button href="/settings" variant="ghost" size="icon" class="size-11 md:hidden" aria-label="Settings">
      <Settings class="size-5" />
    </Button>
  </div>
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
  {#if reviewCard}
    <a href="/review" class="mt-6 flex items-center gap-4 rounded-xl border bg-card p-3 pr-4 transition-colors hover:bg-muted" data-testid="review-card">
      <span class="grid size-11 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary"><Brain class="size-5" /></span>
      <span class="grid min-w-0 flex-1">
        <span class="font-serif text-lg font-medium">{reviewCard.title}</span>
        <span class="text-sm text-muted-foreground">{reviewCard.detail}</span>
      </span>
      <ChevronRight class="size-5 shrink-0 text-muted-foreground" />
    </a>
  {/if}
  {#if current}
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
    <p class="text-sm text-muted-foreground">{books.length} {books.length === 1 ? 'book' : 'books'}</p>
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

  {#if view === 'cards'}
    <ul class="mt-4 grid grid-cols-3 gap-x-4 gap-y-6 sm:grid-cols-4">
      {#each books as book (book.id)}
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
      {#each books as book (book.id)}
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
