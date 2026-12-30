<script lang="ts">
  import { tick } from 'svelte'
  import { goto } from '$app/navigation'
  import { page } from '$app/state'
  import { toast } from 'svelte-sonner'
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Camera from '@lucide/svelte/icons/camera'
  import Highlighter from '@lucide/svelte/icons/highlighter'
  import Copy from '@lucide/svelte/icons/copy'
  import Check from '@lucide/svelte/icons/check'
  import NotebookPen from '@lucide/svelte/icons/notebook-pen'
  import BookOpen from '@lucide/svelte/icons/book-open'
  import Brain from '@lucide/svelte/icons/brain'
  import FileText from '@lucide/svelte/icons/file-text'
  import FileSpreadsheet from '@lucide/svelte/icons/file-spreadsheet'
  import BookCover from '$lib/components/BookCover.svelte'
  import EmptyState from '$lib/components/EmptyState.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Skeleton } from '$lib/components/ui/skeleton'
  import * as DropdownMenu from '$lib/components/ui/dropdown-menu'
  import * as AlertDialog from '$lib/components/ui/alert-dialog'
  import { ApiError, errorMessage } from '$lib/api'
  import { byline, deleteBook, details, getBook, makeCurrent, type Book } from '$lib/books'
  import { clearCurrent, current, loadCurrent } from '$lib/capture/current.svelte'
  import { refreshInfo, refreshing } from '$lib/refresh.svelte'
  import { deleteHighlight, listHighlights, pagesLabel, updateHighlight, type Highlight } from '$lib/highlights'
  import { getShelf, practiceLabel, reviewLine, toggleBook, type Shelf } from '$lib/review'
  import { highlightEdge, highlightName } from '$lib/highlightColor'

  let book = $state<Book | null>(null)
  let error = $state<{ notFound: boolean; message: string } | null>(null)
  let confirmDelete = $state(false)
  let deleting = $state(false)
  let cancelButton = $state<HTMLButtonElement | null>(null)

  const id = $derived(Number(page.params.id))

  $effect(() => {
    const want = id
    book = null
    error = null
    if (!Number.isInteger(want) || want <= 0) {
      error = { notFound: true, message: '' }
      return
    }
    getBook(want).then(
      (b) => want === id && (book = b),
      (e) => {
        if (want !== id) return
        error = { notFound: e instanceof ApiError && e.status === 404, message: errorMessage(e) }
      },
    )
  })

  // The book's highlights, grouped by page (the server sorts them in book order).
  let hls = $state<Highlight[] | null>(null)
  let hlError = $state('')
  $effect(() => {
    const want = id
    hls = null
    hlError = ''
    if (!Number.isInteger(want) || want <= 0) return
    listHighlights(want).then(
      (list) => want === id && (hls = list),
      (e) => want === id && (hlError = errorMessage(e)),
    )
  })
  const groups = $derived.by(() => {
    const out: { page: string; items: Highlight[] }[] = []
    for (const h of hls ?? []) {
      const last = out[out.length - 1]
      if (last && last.page === h.pageNumber) last.items.push(h)
      else out.push({ page: h.pageNumber, items: [h] })
    }
    return out
  })
  const count = $derived(hls ? hls.length : (book?.highlightCount ?? 0))

  // The books in review; null until known, and when it can't be.
  let shelf = $state<Shelf | null>(null)
  const status = $derived(shelf?.books.find((b) => b.bookId === id))
  const inReview = $derived(shelf && (status?.inReview ?? false))
  let togglingReview = $state(false)
  $effect(() => {
    const want = id
    shelf = null
    if (Number.isInteger(want) && want > 0) loadShelf(want)
  })
  const loadShelf = (want: number) =>
    getShelf().then(
      (s) => want === id && (shelf = s),
      () => {},
    )
  async function toggleReview(on: boolean) {
    if (!book || togglingReview) return
    const b = book
    togglingReview = true
    try {
      const r = await toggleBook(b.id, on)
      // The first time, the reader is told what goes to the AI before anything does.
      if (!r) return void (await goto(`/review?choose=${b.id}`))
      await loadShelf(b.id)
      toast(on ? `You’ll be asked about "${b.title}".` : `"${b.title}" is out of review. Its progress is kept.`)
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      togglingReview = false
    }
  }

  let copied = $state<number | null>(null)
  async function copy(h: Highlight) {
    try {
      await navigator.clipboard.writeText(h.text)
      copied = h.id
      setTimeout(() => copied === h.id && (copied = null), 1500)
    } catch {
      // Clipboard blocked.
    }
  }

  // Arriving from Search (/books/3#h-12): bring that highlight into view and flash it.
  let flashed = $state<number | null>(null)
  let arrived = '' // once per arrival, not again when a note is saved
  $effect(() => {
    const m = /^#h-(\d+)$/.exec(page.url.hash)
    // The list renders once both the book and its highlights are in, whichever comes last.
    if (!m || !hls || !book) return
    const want = Number(m[1])
    if (!hls.some((h) => h.id === want) || arrived === page.url.href) return
    arrived = page.url.href
    tick().then(() => {
      const el = document.getElementById(`h-${want}`)
      if (!el) return
      const still = matchMedia('(prefers-reduced-motion: reduce)').matches
      el.scrollIntoView({ block: 'center', behavior: still ? 'auto' : 'smooth' })
      flashed = want
      setTimeout(() => flashed === want && (flashed = null), 2000)
    })
  })

  // A note on a highlight, written in place.
  let editing = $state<number | null>(null)
  let draft = $state('')
  let savingNote = $state(false)
  let noteField = $state<HTMLTextAreaElement | null>(null)
  async function editNote(h: Highlight) {
    editing = h.id
    draft = h.note
    await tick()
    noteField?.focus({ preventScroll: true })
    // The whole form, Save included, clear of the phone's bottom bar.
    const form = noteField?.form
    if (form) {
      const below = form.getBoundingClientRect().bottom + parseFloat(getComputedStyle(form).scrollMarginBottom) - innerHeight
      if (below > 0) scrollBy({ top: below })
    }
  }
  async function saveNote(h: Highlight) {
    if (savingNote) return
    savingNote = true
    try {
      const saved = await updateHighlight(h.id, { note: draft })
      hls = (hls ?? []).map((x) => (x.id === h.id ? saved : x))
      editing = null
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      savingNote = false
    }
  }

  let confirmHl = $state<Highlight | null>(null)
  let removingHl = $state(false)
  let cancelHlButton = $state<HTMLButtonElement | null>(null)
  async function removeHighlight() {
    const h = confirmHl
    if (!h || removingHl) return
    removingHl = true
    try {
      await deleteHighlight(h.id)
      hls = (hls ?? []).filter((x) => x.id !== h.id)
      if (book) book.highlightCount = hls.length
      confirmHl = null
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      removingHl = false
    }
  }

  let pinning = $state(false)
  async function pinBook() {
    if (!book || book.current || pinning) return
    const target = book
    pinning = true
    try {
      await makeCurrent(target.id)
      if (book?.id === target.id) book.current = true
      toast.success(`Now reading “${target.title}”.`)
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      pinning = false
    }
  }

  async function refresh() {
    if (!book) return
    const fresh = await refreshInfo(book)
    if (fresh && fresh.id === book.id) book = fresh
  }

  async function remove() {
    if (!book || deleting) return
    const target = book
    deleting = true
    try {
      await deleteBook(target.id)
      await loadCurrent()
      if (current.page?.bookId === target.id) await clearCurrent()
      toast(`Deleted "${target.title}".`)
      confirmDelete = false
      await goto('/library')
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      deleting = false
    }
  }

  const highlights = (n: number) => (n === 1 ? '1 highlight' : `${n} highlights`)
</script>

<svelte:head><title>{book ? book.title : 'Book'} · Penqalam</title></svelte:head>

<div class="flex items-center justify-between">
  <Button href="/library" variant="ghost" class="-ml-3 h-11 gap-2 px-3 text-muted-foreground">
    <ArrowLeft class="size-4" /> Library
  </Button>
  {#if book}
    <DropdownMenu.Root>
      <DropdownMenu.Trigger>
        {#snippet child({ props })}
          <Button {...props} variant="ghost" size="icon" class="size-11" aria-label="Book options">
            <Ellipsis class="size-5" />
          </Button>
        {/snippet}
      </DropdownMenu.Trigger>
      <DropdownMenu.Content align="end" class="w-52 max-md:[&_[role^=menuitem]]:min-h-11">
        {#if book.current}
          <DropdownMenu.Item disabled><Check class="size-4" /> Currently reading</DropdownMenu.Item>
        {:else}
          <DropdownMenu.Item onSelect={pinBook} disabled={pinning}>
            <BookOpen class="size-4" /> Make current read
          </DropdownMenu.Item>
        {/if}
        <DropdownMenu.Item onSelect={refresh} disabled={refreshing.has(book.id)}>
          <RefreshCw class="size-4" /> Refresh book info
        </DropdownMenu.Item>
        {#if inReview !== null && (count || inReview)}
          <DropdownMenu.CheckboxItem bind:checked={() => inReview === true, (on) => toggleReview(on)} disabled={togglingReview} closeOnSelect>
            <Brain class="size-4" /> Keep in review
          </DropdownMenu.CheckboxItem>
        {/if}
        <DropdownMenu.Separator />
        {#each [{ format: 'md', label: 'Export as Markdown', icon: FileText }, { format: 'csv', label: 'Export as CSV', icon: FileSpreadsheet }] as x (x.format)}
          <!-- A plain download link: the server names the file and sends it as an attachment. -->
          <DropdownMenu.Item disabled={!count}>
            {#snippet child({ props })}
              <a {...props} href={count ? `/api/books/${book!.id}/export?format=${x.format}` : undefined} download>
                <x.icon class="size-4" /> {x.label}
              </a>
            {/snippet}
          </DropdownMenu.Item>
        {/each}
        <DropdownMenu.Separator />
        <DropdownMenu.Item variant="destructive" onSelect={() => (confirmDelete = true)}>
          <Trash2 class="size-4" /> Delete book
        </DropdownMenu.Item>
      </DropdownMenu.Content>
    </DropdownMenu.Root>
  {/if}
</div>

{#if error?.notFound}
  <EmptyState title="Book not found">
    <p>This book isn't in your library. It may have been deleted.</p>
    <Button href="/library" class="mt-6 h-11 px-5">Back to Library</Button>
  </EmptyState>
{:else if error}
  <p class="mt-8 text-destructive" role="alert">{error.message}</p>
{:else if !book}
  <div class="mt-4 flex gap-5">
    <Skeleton class="aspect-[2/3] w-32 rounded-[3px] sm:w-40" />
    <div class="grid flex-1 content-start gap-3 pt-2">
      <Skeleton class="h-7 w-3/4" /><Skeleton class="h-4 w-1/2" /><Skeleton class="h-3 w-1/3" />
    </div>
  </div>
{:else}
  <section class="mt-4 flex flex-col gap-6 sm:flex-row sm:items-end">
    <BookCover
      {book}
      size="L"
      class="w-36 shrink-0 sm:w-44"
      loading={refreshing.has(book.id)}
      onrefresh={refresh}
    />
    <div class="min-w-0">
      <h1 class="font-serif text-3xl leading-tight font-semibold text-balance md:text-4xl">{book.title}</h1>
      {#if book.subtitle}<p class="mt-1 font-serif text-lg text-muted-foreground">{book.subtitle}</p>{/if}
      {#if book.authors.length}<p class="mt-3 text-base">{byline(book.authors)}</p>{/if}
      {#if details(book)}<p class="mt-1 text-sm text-muted-foreground">{details(book)}</p>{/if}
      {#if book.current}
        <p class="mt-2 flex items-center gap-2 text-sm font-medium text-muted-foreground">
          <BookOpen class="size-4" /> Currently reading
        </p>
      {/if}
      {#if reviewLine(status, count, shelf?.preparing ?? false)}
        <a href="/review/books" class="mt-1 inline-flex min-h-11 items-center gap-2 text-sm font-medium text-primary underline-offset-4 hover:underline" data-testid="review-line">
          <Brain class="size-4 shrink-0" />{reviewLine(status, count, shelf?.preparing ?? false)}
        </a>
      {/if}
      {#if practiceLabel(status)}
        <div class="mt-2"><Button href={`/review?book=${book.id}`} variant="outline" class="h-11 px-5 text-base">{practiceLabel(status)}</Button></div>
      {/if}
      {#if book.infoMissing}
        <p class="mt-3 text-sm text-muted-foreground">
          Added by hand while book search was down.
          <button type="button" class="font-medium text-primary underline-offset-4 hover:underline disabled:opacity-60" disabled={refreshing.has(book.id)} onclick={refresh}>
            {refreshing.has(book.id) ? 'Fetching…' : 'Fetch cover and details'}
          </button>
        </p>
      {/if}
    </div>
  </section>

  <section class="mt-10 border-t pt-6" aria-labelledby="highlights">
    <div class="flex items-center justify-between gap-3">
      <h2 id="highlights" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">
        {highlights(count)}
      </h2>
      {#if count > 0}
        <Button href="/capture?book={book.id}" variant="ghost" class="-mr-3 h-11 gap-2 px-3">
          <Camera class="size-4" /> Capture a page
        </Button>
      {/if}
    </div>
    {#if hlError}
      <p class="mt-4 text-destructive" role="alert">{hlError}</p>
    {:else if count === 0 && hls}
      <EmptyState title="No highlights yet">
        {#snippet icon()}<Highlighter class="size-7" />{/snippet}
        <p>Capture a page from this book to add some.</p>
        <Button href="/capture?book={book.id}" class="mt-6 h-11 px-5 text-base">
          <Camera class="size-4" /> Capture a page
        </Button>
      </EmptyState>
    {:else if !hls}
      <div class="mt-4 grid gap-3">
        {#each [0, 1] as i (i)}<Skeleton class="h-20 w-full rounded-lg" />{/each}
      </div>
    {:else}
      {#each groups as g (g.page)}
        <h3 class="mt-6 font-serif text-base text-muted-foreground" data-testid="highlight-page">
          {g.page ? pagesLabel(g.page).replace(/^p/, 'P') : g.items.every((h) => h.engine === 'kindle') ? 'From Kindle' : 'Page not known'}
        </h3>
        <ul class="mt-2 grid gap-3">
          {#each g.items as h (h.id)}
            <li
              id="h-{h.id}"
              class={[
                'group scroll-mt-24 rounded-lg border border-l-4 bg-card py-3 pr-2 pl-4 transition-shadow duration-700',
                highlightEdge(h.color),
                flashed === h.id && 'ring-2 ring-primary',
              ]}
              data-testid="book-highlight"
            >
              <div class="flex items-start gap-2">
                <div class="min-w-0 flex-1">
                  {#if h.color}<span class="sr-only">{highlightName(h.color)}: </span>{/if}
                  <p class="font-serif text-lg leading-snug whitespace-pre-line">{h.text}</p>
                  {#if !h.pageNumber && h.location}
                    <p class="mt-1 text-sm text-muted-foreground">Location {h.location.toLocaleString('en')}</p>
                  {/if}
                </div>
                <div class="flex shrink-0 items-center">
                  <Button variant="ghost" size="icon" class="size-9" aria-label="Copy highlight" onclick={() => copy(h)}>
                    {#if copied === h.id}<Check class="size-4" />{:else}<Copy class="size-4" />{/if}
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    class="size-9 text-muted-foreground"
                    aria-label={h.note ? 'Edit note' : 'Add a note'}
                    title={h.note ? 'Edit note' : 'Add a note'}
                    aria-expanded={editing === h.id}
                    onclick={() => (editing === h.id ? (editing = null) : editNote(h))}
                  >
                    <NotebookPen class="size-4" />
                  </Button>
                  <Button variant="ghost" size="icon" class="size-9 text-muted-foreground" aria-label="Delete highlight" onclick={() => (confirmHl = h)}>
                    <Trash2 class="size-4" />
                  </Button>
                </div>
              </div>
              {#if editing === h.id}
                <form
                  class="mt-2 mr-2 grid scroll-mb-28 gap-2 md:scroll-mb-6"
                  onsubmit={(e) => {
                    e.preventDefault()
                    saveNote(h)
                  }}
                >
                  <label for="note-{h.id}" class="sr-only">Note</label>
                  <textarea
                    id="note-{h.id}"
                    bind:this={noteField}
                    bind:value={draft}
                    rows="3"
                    maxlength={5000}
                    placeholder="Your thoughts on this passage"
                    class="w-full min-w-0 resize-y rounded-md border border-input bg-transparent px-3 py-2 text-base shadow-xs outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 dark:bg-input/30"
                    onkeydown={(e) => {
                      if (e.key === 'Escape') editing = null
                      if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) saveNote(h)
                    }}
                  ></textarea>
                  <div class="flex justify-end gap-2">
                    <Button type="button" variant="ghost" class="h-10" onclick={() => (editing = null)}>Cancel</Button>
                    <Button type="submit" class="h-10" disabled={savingNote}>{savingNote ? 'Saving…' : 'Save note'}</Button>
                  </div>
                </form>
              {:else if h.note}
                <p class="mt-2 mr-2 text-sm whitespace-pre-line text-muted-foreground" data-testid="highlight-note">{h.note}</p>
              {/if}
            </li>
          {/each}
        </ul>
      {/each}
    {/if}
  </section>

  <AlertDialog.Root open={!!confirmHl} onOpenChange={(o) => !o && (confirmHl = null)}>
    <AlertDialog.Content
      onOpenAutoFocus={(e) => {
        e.preventDefault()
        cancelHlButton?.focus()
      }}
    >
      <AlertDialog.Header>
        <AlertDialog.Title class="font-serif text-xl">Delete this highlight?</AlertDialog.Title>
        <AlertDialog.Description class="line-clamp-3 font-serif">“{confirmHl?.text}”</AlertDialog.Description>
      </AlertDialog.Header>
      <AlertDialog.Footer>
        <AlertDialog.Cancel bind:ref={cancelHlButton} class="h-11">Cancel</AlertDialog.Cancel>
        <Button class="h-11 bg-qalam text-on-accent hover:bg-qalam/90" disabled={removingHl} onclick={removeHighlight}>
          {removingHl ? 'Deleting…' : 'Delete highlight'}
        </Button>
      </AlertDialog.Footer>
    </AlertDialog.Content>
  </AlertDialog.Root>

  <AlertDialog.Root bind:open={confirmDelete}>
    <AlertDialog.Content
      onOpenAutoFocus={(e) => {
        // Destructive dialogs start on Cancel (ui.md), so Enter never deletes by accident.
        e.preventDefault()
        cancelButton?.focus()
      }}
    >
      <AlertDialog.Header>
        <AlertDialog.Title class="font-serif text-xl">
          Delete "{book.title}"{book.highlightCount ? ` and its ${highlights(book.highlightCount)}` : ''}?
        </AlertDialog.Title>
        <AlertDialog.Description>
          This removes the book from your library. This can't be undone.
        </AlertDialog.Description>
      </AlertDialog.Header>
      <AlertDialog.Footer>
        <AlertDialog.Cancel bind:ref={cancelButton} class="h-11">Cancel</AlertDialog.Cancel>
        <Button class="h-11 bg-qalam text-on-accent hover:bg-qalam/90" disabled={deleting} onclick={remove}>
          {deleting ? 'Deleting…' : 'Delete book'}
        </Button>
      </AlertDialog.Footer>
    </AlertDialog.Content>
  </AlertDialog.Root>
{/if}
