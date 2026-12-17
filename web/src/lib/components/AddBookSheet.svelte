<script lang="ts">
  // "Add a book" from the Library +: scan the barcode, or search by title and tap the edition.
  // Typing it in by hand is offered only when the catalogs themselves are failing.
  import { goto } from '$app/navigation'
  import { MediaQuery } from 'svelte/reactivity'
  import { toast } from 'svelte-sonner'
  import ScanBarcode from '@lucide/svelte/icons/scan-barcode'
  import Search from '@lucide/svelte/icons/search'
  import * as Sheet from '$lib/components/ui/sheet'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Skeleton } from '$lib/components/ui/skeleton'
  import BookCover from './BookCover.svelte'
  import ManualBookForm from './ManualBookForm.svelte'
  import { errorMessage } from '$lib/api'
  import { addBook, byline, catalogsDown, details, searchCatalog, type Info } from '$lib/books'

  let { open = $bindable(false), query = $bindable('') }: { open?: boolean; query?: string } = $props()

  const desktop = new MediaQuery('min-width: 768px')

  type State =
    | { kind: 'idle' }
    | { kind: 'loading' }
    | { kind: 'results'; q: string; results: Info[] }
    | { kind: 'down' }
    | { kind: 'error'; message: string }
  let view = $state<State>({ kind: 'idle' })
  let adding = $state<number | null>(null)
  let seq = 0
  let timer: ReturnType<typeof setTimeout> | undefined

  // Search as the user types, 350 ms after they pause. Older answers are dropped.
  $effect(() => {
    const q = query.trim()
    clearTimeout(timer)
    if (q.length < 2) {
      seq++
      view = { kind: 'idle' }
      return
    }
    timer = setTimeout(() => run(q), 350)
    return () => clearTimeout(timer)
  })

  async function run(q: string) {
    const mine = ++seq
    view = { kind: 'loading' }
    try {
      const results = await searchCatalog(q)
      if (mine === seq) view = { kind: 'results', q, results }
    } catch (e) {
      if (mine !== seq) return
      view = catalogsDown(e) ? { kind: 'down' } : { kind: 'error', message: errorMessage(e) }
    }
  }

  async function add(info: Info, i: number) {
    if (adding !== null) return
    adding = i
    try {
      const { book, existing } = await addBook({ info })
      toast(existing ? 'Already in your library' : `Added "${book.title}"`)
      open = false
      await goto(`/books/${book.id}`)
    } catch (e) {
      if (catalogsDown(e)) view = { kind: 'down' }
      else toast.error(errorMessage(e))
    } finally {
      adding = null
    }
  }
</script>

<Sheet.Root bind:open>
  <Sheet.Content
    side={desktop.current ? 'right' : 'bottom'}
    class="gap-0 data-[side=bottom]:max-h-[88dvh] data-[side=bottom]:rounded-t-2xl data-[side=right]:w-full data-[side=right]:sm:max-w-md"
  >
    <Sheet.Header class="px-5 pt-5 pb-3">
      <Sheet.Title class="font-serif text-2xl font-semibold">Add a book</Sheet.Title>
      <Sheet.Description>Scan the barcode on the back, or search by title.</Sheet.Description>
    </Sheet.Header>

    <div class="grid gap-3 px-5 pb-4">
      <Button href="/scan" variant="outline" class="h-12 justify-start gap-3 text-base" onclick={() => (open = false)}>
        <ScanBarcode class="size-5" /> Scan barcode
      </Button>
      <div class="relative">
        <Search class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          type="search"
          placeholder="Search by title or author"
          aria-label="Search by title or author"
          enterkeyhint="search"
          autocomplete="off"
          maxlength={200}
          class="h-12 pl-9 text-base"
          bind:value={query}
        />
      </div>
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto px-5 pb-[max(1.25rem,env(safe-area-inset-bottom))]" aria-live="polite">
      {#if view.kind === 'loading'}
        <ul class="grid gap-3" aria-label="Searching">
          {#each [0, 1, 2] as i (i)}
            <li class="flex gap-3 py-1">
              <Skeleton class="h-[72px] w-12 rounded-[3px]" />
              <div class="grid flex-1 content-start gap-2 pt-1">
                <Skeleton class="h-4 w-3/4" /><Skeleton class="h-3 w-1/2" /><Skeleton class="h-3 w-1/3" />
              </div>
            </li>
          {/each}
        </ul>
      {:else if view.kind === 'results' && view.results.length}
        <ul class="-mx-2 grid gap-1">
          {#each view.results as info, i (info.source + info.sourceId + i)}
            <li>
              <button
                type="button"
                class="flex w-full gap-3 rounded-lg p-2 text-left transition-colors hover:bg-muted focus-visible:bg-muted focus-visible:outline-none disabled:opacity-60"
                disabled={adding !== null}
                onclick={() => add(info, i)}
              >
                <BookCover book={info} size="S" class="w-12 shrink-0" loading={adding === i} />
                <span class="grid min-w-0 content-start gap-0.5">
                  <span class="font-serif text-base leading-snug font-medium">{info.title}</span>
                  {#if info.authors.length}<span class="truncate text-sm">{byline(info.authors)}</span>{/if}
                  {#if details(info)}<span class="truncate text-xs text-muted-foreground">{details(info)}</span>{/if}
                </span>
              </button>
            </li>
          {/each}
        </ul>
        <p class="mt-3 text-center text-xs text-muted-foreground">Tap the edition you're reading.</p>
      {:else if view.kind === 'results'}
        <p class="py-6 text-center text-muted-foreground">
          No books found for “{view.q}”. Try the author's name or fewer words.
        </p>
      {:else if view.kind === 'down'}
        <div class="grid gap-4 py-2">
          <div class="rounded-lg bg-muted p-4 text-sm">
            <p class="font-medium">Book search isn't working right now.</p>
            <p class="mt-1 text-muted-foreground">
              Add the book by hand for now. It gets a plain cover, and you can fetch its cover and details later.
            </p>
          </div>
          {#key query}
            <ManualBookForm title={query.trim()} ondone={() => (open = false)} />
          {/key}
        </div>
      {:else if view.kind === 'error'}
        <p class="py-6 text-center text-destructive" role="alert">{view.message}</p>
      {/if}
    </div>
  </Sheet.Content>
</Sheet.Root>
