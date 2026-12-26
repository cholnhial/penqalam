<script lang="ts">
  // The books being reviewed, how each is going, and the others. A switch applies at once.
  import { onDestroy, onMount } from 'svelte'
  import { goto } from '$app/navigation'
  import { toast } from 'svelte-sonner'
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import ReviewBookRow from '$lib/components/ReviewBookRow.svelte'
  import ReviewSent from '$lib/components/ReviewSent.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Skeleton } from '$lib/components/ui/skeleton'
  import { errorMessage } from '$lib/api'
  import { listBooks, type Book } from '$lib/books'
  import { relogin } from '$lib/relogin'
  import { getShelf, sections, toggleBook, type Shelf } from '$lib/review'

  let books = $state<Book[] | null>(null)
  let shelf = $state<Shelf>({ books: [], preparing: false, failed: false })
  let error = $state('')
  let q = $state('')
  // Where each book is listed: as it was on arrival, so a row doesn't jump when it's switched.
  let placed = $state<number[]>([])
  let on = $state<Record<number, boolean>>({})

  const list = $derived(sections(books ?? [], placed, q))
  const learning = $derived((books ?? []).filter((b) => on[b.id]).length)
  const others = $derived((books ?? []).filter((b) => !on[b.id] && (b.highlightCount > 0 || placed.includes(b.id))).length)
  const status = (id: number) => shelf.books.find((s) => s.bookId === id)

  let gone = false
  const undos: (string | number)[] = []
  let inReview: number[] = [] // as the server last said
  let timer: ReturnType<typeof setTimeout> | undefined
  onDestroy(() => {
    gone = true
    clearTimeout(timer)
    // An Undo from another page would change the books behind its back.
    for (const id of undos) toast.dismiss(id)
  })

  async function start() {
    error = ''
    try {
      const [s, b] = await Promise.all([getShelf(), listBooks()])
      if (gone) return
      placed = s.books.filter((x) => x.inReview).map((x) => x.bookId)
      // Not started: the reader first chooses where they're told what goes to the AI.
      if (!placed.length) return void goto('/review', { replaceState: true })
      take(s)
      books = b.books
    } catch (e) {
      if (!gone && !relogin(e)) error = errorMessage(e)
    }
  }
  onMount(start)

  function take(s: Shelf) {
    shelf = s
    inReview = s.books.filter((b) => b.inReview).map((b) => b.bookId)
    on = Object.fromEntries(inReview.map((id) => [id, true]))
    clearTimeout(timer)
    if (s.preparing) timer = setTimeout(refresh, 2000)
  }

  // Quietly: a look that fails leaves what's there. While switches are being saved it waits, as
  // the server may not have the last of them yet.
  let saving = 0
  let changes = 0
  async function refresh() {
    if (gone || saving || !books || document.hidden) return
    clearTimeout(timer)
    const before = changes
    try {
      const s = await getShelf()
      if (!gone && !saving && before === changes) take(s)
    } catch (e) {
      if (gone || relogin(e)) return
      if (shelf.preparing) timer = setTimeout(refresh, 2000)
    }
  }

  // One at a time, as each change replaces the whole set.
  let queue = Promise.resolve()
  function toggle(book: Book, want: boolean) {
    on[book.id] = want
    saving++
    changes++
    queue = queue.then(async () => {
      try {
        inReview = (await toggleBook(book.id, want, true))?.bookIds ?? inReview
        const message = want ? `You’ll be asked about "${book.title}".` : `"${book.title}" is out of review. Its progress is kept.`
        if (gone) return void toast(message)
        undos.push(toast(message, { action: { label: 'Undo', onClick: () => toggle(book, !want) } }))
      } catch (e) {
        on[book.id] = inReview.includes(book.id)
        if (!relogin(e)) toast.error(errorMessage(e))
      }
      saving--
      await refresh()
    })
  }
</script>

<svelte:document onvisibilitychange={refresh} />
<svelte:head><title>Books in review · Penqalam</title></svelte:head>

<Button href="/review" variant="ghost" class="-ml-3 h-11 gap-2 px-3 text-muted-foreground"><ArrowLeft class="size-4" /> Review</Button>
<h1 class="mt-4 font-serif text-3xl leading-tight font-semibold">Books in review</h1>

{#if error}
  <p class="mt-6 text-destructive" role="alert">{error}</p>
  <Button variant="outline" class="mt-4 h-11 px-5" onclick={start}>Try again</Button>
{:else if !books}
  <div class="mt-6 grid gap-3" aria-label="Loading your books">
    {#each [0, 1, 2] as i (i)}<Skeleton class="h-16 w-full rounded-lg" />{/each}
  </div>
{:else}
  {#if shelf.failed}
    <p class="mt-4 rounded-lg bg-muted p-4 text-sm" role="status">New questions couldn’t be made just now. Penqalam tries again when you come back in ten minutes or so.</p>
  {/if}
  {#if learning + others > 5}
    <Input type="search" class="mt-4 h-11 text-base" placeholder="Find a book" aria-label="Find a book by title or author" bind:value={q} />
  {/if}
  {#each [{ title: 'In review', count: learning, books: list.learning }, { title: 'Add a book', count: others, books: list.others }] as s (s.title)}
    {#if s.books.length}
      <h2 class="mt-6 text-sm font-semibold tracking-wide text-muted-foreground uppercase">{s.title} · {s.count}</h2>
      <ul class="mt-2 divide-y rounded-xl border bg-card">
        {#each s.books as book (book.id)}
          <ReviewBookRow
            {book}
            status={status(book.id)}
            on={!!on[book.id]}
            preparing={shelf.preparing}
            ontoggle={(want) => toggle(book, want)}
            onrestored={refresh}
          />
        {/each}
      </ul>
    {/if}
  {/each}
  {#if !list.learning.length && !list.others.length}<p class="mt-6 text-muted-foreground">No books match.</p>{/if}

  <div class="mt-6 text-sm text-muted-foreground">
    <p>“Holding” means you’d still know it after three weeks or more.</p>
    <p class="mt-1">Highlights and notes in the books you switch on, and your answers, go to the AI.</p>
    <ReviewSent />
  </div>
{/if}
