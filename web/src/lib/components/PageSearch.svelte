<script lang="ts">
  // Floating search over the page's text. Type a phrase; after a short pause it jumps to the
  // first match and selects it (marks and toolbar, ready to highlight). ▲ ▼ or Enter step through
  // the matches. It keeps out of the way: Enter closes the keyboard and shrinks it to a small
  // chip, it fades while a mark is dragged, and it closes after a highlight.
  import { onDestroy, tick } from 'svelte'
  import Search from '@lucide/svelte/icons/search'
  import ChevronUp from '@lucide/svelte/icons/chevron-up'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import X from '@lucide/svelte/icons/x'
  import { findPhrase, type DocToken } from '$lib/capture/doc'
  import { cn } from '$lib/utils'

  let {
    flat,
    onselect,
    busy = false,
  }: {
    flat: DocToken[]
    /** Select words a to b on the page. */
    onselect: (a: number, b: number) => void
    /** A mark is being dragged: fade out and let touches through. */
    busy?: boolean
  } = $props()

  /** Wait this long after typing stops before jumping. */
  const PAUSE = 600

  type Mode = 'closed' | 'open' | 'chip'
  let mode = $state<Mode>('closed')
  let query = $state('')
  let matches = $state<[number, number][]>([])
  let index = $state(0)
  let searched = $state(false)
  let input = $state<HTMLInputElement | null>(null)
  let timer: ReturnType<typeof setTimeout> | undefined

  /** Closes the search (after a highlight, or a new page). */
  export function close() {
    clearTimeout(timer)
    mode = 'closed'
    query = ''
    matches = []
    searched = false
  }

  async function openSearch() {
    mode = 'open'
    await tick()
    input?.focus()
    input?.select()
  }

  function go(i: number) {
    if (!matches.length) return
    index = (i + matches.length) % matches.length
    const [a, b] = matches[index]
    onselect(a, b)
  }

  function search() {
    clearTimeout(timer)
    const q = query.trim()
    if (q.length < 2) {
      matches = []
      searched = false
      return
    }
    matches = findPhrase(flat, q)
    searched = true
    if (matches.length) go(0)
  }

  function typed() {
    clearTimeout(timer)
    searched = false
    timer = setTimeout(search, PAUSE)
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault()
      // Enter searches now if the pause hasn't passed; then it steps to the next match (with one
      // match it only closes the keyboard, keeping any change made to the selection).
      if (!searched) search()
      else if (matches.length > 1) go(index + 1)
      // Close the keyboard so the selection can be adjusted.
      input?.blur()
      if (matches.length) mode = 'chip'
    } else if (e.key === 'Escape') {
      close()
    }
  }

  // A new page: start over.
  $effect(() => {
    void flat
    close()
  })

  onDestroy(() => clearTimeout(timer))

  // Keep above the on-screen keyboard: fixed elements sit on the layout viewport, which the
  // keyboard covers.
  let keyboard = $state(0)
  $effect(() => {
    const vv = window.visualViewport
    if (!vv) return
    const update = () => (keyboard = Math.max(0, window.innerHeight - vv.height - vv.offsetTop))
    vv.addEventListener('resize', update)
    vv.addEventListener('scroll', update)
    update()
    return () => {
      vv.removeEventListener('resize', update)
      vv.removeEventListener('scroll', update)
    }
  })

  const count = $derived(
    !searched ? '' : matches.length ? `${index + 1} of ${matches.length}` : 'Not on this page',
  )
</script>

<div
  class={cn(
    'fixed right-4 z-30 flex justify-end transition-opacity duration-150 md:right-8',
    mode === 'open' ? 'left-4 md:left-auto md:w-96' : '',
    busy && 'pointer-events-none opacity-0',
  )}
  style:bottom={keyboard > 80 ? `${keyboard + 12}px` : undefined}
  class:bottom-search={keyboard <= 80}
  data-testid="page-search"
>
  {#if mode === 'closed'}
    <button
      type="button"
      class="grid size-12 place-items-center rounded-full border bg-card text-foreground shadow-lg hover:bg-muted"
      aria-label="Search this page"
      onclick={openSearch}
    >
      <Search class="size-5" />
    </button>
  {:else if mode === 'chip'}
    <div class="flex items-center gap-0.5 rounded-full border bg-card p-1 text-sm shadow-lg">
      <button type="button" class="px-3 py-2 text-muted-foreground tabular-nums" onclick={openSearch} aria-label="Edit the search">
        {matches.length ? `${index + 1}/${matches.length}` : '0'}
      </button>
      <button type="button" class="grid size-9 place-items-center rounded-full hover:bg-muted" aria-label="Previous match" onclick={() => go(index - 1)}>
        <ChevronUp class="size-4" />
      </button>
      <button type="button" class="grid size-9 place-items-center rounded-full hover:bg-muted" aria-label="Next match" onclick={() => go(index + 1)}>
        <ChevronDown class="size-4" />
      </button>
      <button type="button" class="grid size-9 place-items-center rounded-full hover:bg-muted" aria-label="Close search" onclick={close}>
        <X class="size-4" />
      </button>
    </div>
  {:else}
    <div
      class="flex w-full items-center gap-1 rounded-full border bg-card py-1 pr-1 pl-4 shadow-lg"
      role="search"
      onfocusout={(e) => {
        // Tapping the page (to adjust the selection) shrinks the search to a chip.
        if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null) && matches.length) mode = 'chip'
      }}
    >
      <Search class="size-4 shrink-0 text-muted-foreground" />
      <input
        bind:this={input}
        bind:value={query}
        type="search"
        enterkeyhint="search"
        autocomplete="off"
        spellcheck={false}
        placeholder="Find on this page"
        aria-label="Find on this page"
        class="h-10 min-w-0 flex-1 bg-transparent px-1 text-base outline-none [&::-webkit-search-cancel-button]:hidden"
        oninput={typed}
        onkeydown={key}
      />
      <span class="shrink-0 text-xs text-muted-foreground tabular-nums" aria-live="polite" data-testid="search-count">{count}</span>
      <button type="button" class="grid size-9 shrink-0 place-items-center rounded-full hover:bg-muted disabled:opacity-40" aria-label="Previous match" disabled={matches.length < 2} onclick={() => go(index - 1)}>
        <ChevronUp class="size-4" />
      </button>
      <button type="button" class="grid size-9 shrink-0 place-items-center rounded-full hover:bg-muted disabled:opacity-40" aria-label="Next match" disabled={matches.length < 2} onclick={() => go(index + 1)}>
        <ChevronDown class="size-4" />
      </button>
      <button type="button" class="grid size-9 shrink-0 place-items-center rounded-full hover:bg-muted" aria-label="Close search" onclick={close}>
        <X class="size-4" />
      </button>
    </div>
  {/if}
</div>

<style>
  /* Above the phone's bottom bar; near the corner on larger screens. */
  .bottom-search {
    bottom: calc(6.25rem + env(safe-area-inset-bottom));
  }
  @media (min-width: 768px) {
    .bottom-search {
      bottom: 2rem;
    }
  }
</style>
