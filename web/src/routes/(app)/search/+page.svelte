<script lang="ts">
  // Search across every highlight and note (ui.md): each result is the quote in serif with its
  // note, book and page, and opens the highlight in its book. The query lives in the URL so
  // Back from a book returns to the same results.
  import { onMount, untrack } from 'svelte'
  import { page } from '$app/state'
  import { afterNavigate, goto } from '$app/navigation'
  import { MediaQuery } from 'svelte/reactivity'
  import SearchIcon from '@lucide/svelte/icons/search'
  import SearchX from '@lucide/svelte/icons/search-x'
  import EmptyState from '$lib/components/EmptyState.svelte'
  import { Input } from '$lib/components/ui/input'
  import { Skeleton } from '$lib/components/ui/skeleton'
  import { errorMessage } from '$lib/api'
  import { place, searchHighlights, type SearchResult } from '$lib/highlights'
  import { highlightEdge, highlightName } from '$lib/highlightColor'
  import { marks } from '$lib/marks'

  const desktop = new MediaQuery('min-width: 768px')
  let field = $state<HTMLInputElement | null>(null)
  let query = $state(page.url.searchParams.get('q') ?? '')

  type View =
    | { kind: 'idle' }
    | { kind: 'loading' }
    | { kind: 'results'; q: string; results: SearchResult[]; total: number }
    | { kind: 'error'; message: string }
  let view = $state<View>({ kind: 'idle' })
  let seq = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let ready = false

  onMount(() => (ready = true))
  // Only on a computer: on a phone the keyboard would jump up over the page. After navigating,
  // since SvelteKit moves focus back to the page when a navigation ends.
  afterNavigate(({ type }) => {
    if (desktop.current && type !== 'goto') field?.focus()
  })

  // Search 300 ms after typing stops (at once for a query arriving in the URL); older answers are dropped.
  $effect(() => {
    const q = query.trim()
    clearTimeout(timer)
    if (!q) {
      seq++
      view = { kind: 'idle' }
      untrack(() => keep(''))
      return
    }
    timer = setTimeout(() => run(q), ready ? 300 : 0)
    return () => clearTimeout(timer)
  })

  function keep(q: string) {
    if (!ready) return
    const url = new URL(page.url)
    if (q) url.searchParams.set('q', q)
    else url.searchParams.delete('q')
    // A real (replacing) navigation, so Back from a book brings the query back.
    if (url.search !== page.url.search) goto(url, { replaceState: true, keepFocus: true, noScroll: true })
  }

  async function run(q: string) {
    const mine = ++seq
    if (view.kind !== 'results') view = { kind: 'loading' }
    keep(q)
    try {
      const { results, total } = await searchHighlights(q)
      if (mine === seq) view = { kind: 'results', q, results, total }
    } catch (e) {
      if (mine === seq) view = { kind: 'error', message: errorMessage(e) }
    }
  }

  // " · Jonathan Haidt · p. 164" after the title (built here: Svelte trims spaces inside tags).
  const where = (r: SearchResult) =>
    [r.book.authors.join(', '), place(r)].filter(Boolean).map((s) => ` · ${s}`).join('')
</script>

<svelte:head><title>Search · Penqalam</title></svelte:head>

<h1 class="font-serif text-3xl font-semibold md:text-4xl">Search</h1>

<form class="relative mt-5" role="search" onsubmit={(e) => { e.preventDefault(); field?.blur() }}>
  <SearchIcon class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
  <Input
    bind:ref={field}
    type="search"
    placeholder="Search highlights and notes"
    aria-label="Search highlights and notes"
    enterkeyhint="search"
    autocomplete="off"
    maxlength={200}
    class="h-12 pl-9 text-base"
    bind:value={query}
  />
</form>

<div class="mt-6" aria-live="polite">
  {#if view.kind === 'idle'}
    <EmptyState title="Find a highlight">
      {#snippet icon()}<SearchIcon class="size-7" />{/snippet}
      <p>Search every highlight and note you've saved, across all your books.</p>
    </EmptyState>
  {:else if view.kind === 'loading'}
    <div class="grid gap-3" aria-label="Searching">
      {#each [0, 1, 2] as i (i)}<Skeleton class="h-24 w-full rounded-lg" />{/each}
    </div>
  {:else if view.kind === 'error'}
    <p class="text-destructive" role="alert">{view.message}</p>
  {:else if view.results.length === 0}
    <EmptyState title="Nothing matches “{view.q}”">
      {#snippet icon()}<SearchX class="size-7" />{/snippet}
      <p>Try fewer words, or part of a word.</p>
    </EmptyState>
  {:else}
    <p class="text-sm text-muted-foreground" data-testid="search-count">
      {#if view.total > view.results.length}
        Showing the newest {view.results.length} of {view.total} highlights
      {:else}
        {view.total === 1 ? '1 highlight' : `${view.total} highlights`}
      {/if}
    </p>
    <ul class="mt-3 grid gap-3">
      {#each view.results as r (r.id)}
        {@const q = view.q}
        <li>
          <a
            href="/books/{r.book.id}#h-{r.id}"
            class={['block rounded-lg border border-l-4 bg-card py-3 pr-3 pl-4 transition-colors hover:bg-muted/60', highlightEdge(r.color)]}
            data-testid="search-result"
          >
            {#if r.color}<span class="sr-only">{highlightName(r.color)}: </span>{/if}
            <p class="line-clamp-6 font-serif text-lg leading-snug whitespace-pre-line">
              {#each marks(r.text, q) as p, i (i)}{#if p.mark}<mark class="rounded-sm bg-hl-yellow text-foreground">{p.text}</mark>{:else}{p.text}{/if}{/each}
            </p>
            {#if r.note}
              <p class="mt-2 line-clamp-3 text-sm whitespace-pre-line text-muted-foreground">
                {#each marks(r.note, q) as p, i (i)}{#if p.mark}<mark class="rounded-sm bg-hl-yellow text-foreground">{p.text}</mark>{:else}{p.text}{/if}{/each}
              </p>
            {/if}
            <p class="mt-2 truncate text-sm text-muted-foreground">
              <span class="font-medium text-foreground/80">{r.book.title}</span>{where(r)}
            </p>
          </a>
        </li>
      {/each}
    </ul>
  {/if}
</div>
