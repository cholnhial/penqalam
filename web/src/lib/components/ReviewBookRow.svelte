<script lang="ts">
  // A book on the books screen: a switch, a line on how it's going, and the ideas the reader
  // stopped, which can come back.
  import { tick } from 'svelte'
  import { toast } from 'svelte-sonner'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import BookCover from './BookCover.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Switch } from '$lib/components/ui/switch'
  import { errorMessage } from '$lib/api'
  import type { Book } from '$lib/books'
  import { place } from '$lib/highlights'
  import { relogin } from '$lib/relogin'
  import { bookLine, listStopped, setDropped, type BookStatus, type StoppedIdea } from '$lib/review'

  let {
    book,
    status,
    on,
    preparing,
    ontoggle,
    onrestored,
  }: {
    book: Book
    status: BookStatus | undefined
    on: boolean
    preparing: boolean
    ontoggle: (on: boolean) => void
    onrestored: () => void
  } = $props()

  const uid = $props.id()
  let open = $state(false)
  let ideas = $state<StoppedIdea[] | null>(null)
  let busy = $state<number | null>(null)
  let row = $state<HTMLElement | null>(null)

  async function show() {
    open = !open
    if (!open) return
    ideas = null
    try {
      ideas = await listStopped(book.id)
      if (!ideas.length) {
        open = false // brought back in another tab
        onrestored()
      }
    } catch (e) {
      open = false
      if (!relogin(e)) toast.error(errorMessage(e))
    }
  }

  async function restore(idea: StoppedIdea) {
    if (busy !== null) return
    busy = idea.ideaId
    try {
      await setDropped(idea.ideaId, false)
      ideas = (ideas ?? []).filter((i) => i !== idea)
      if (!ideas.length) open = false
      toast(on ? 'You’ll be asked about it again.' : 'You’ll be asked about it when this book is back in review.')
      busy = null
      await tick()
      // Its button is gone: on to the next one, or the book's switch.
      ;(row?.querySelector<HTMLElement>('[data-again]') ?? row?.querySelector<HTMLElement>('[role=switch]'))?.focus()
      onrestored()
    } catch (e) {
      if (!relogin(e)) toast.error(errorMessage(e))
    } finally {
      busy = null
    }
  }
</script>

<li bind:this={row} data-testid="review-book">
  <label for="{uid}-switch" class="flex min-h-16 cursor-pointer items-center gap-4 px-4 py-3">
    <span class="w-9 shrink-0" aria-hidden="true"><BookCover {book} size="S" /></span>
    <span class="grid min-w-0 flex-1">
      <span id="{uid}-title" class="line-clamp-2 font-serif text-lg leading-snug font-medium">{book.title}</span>
      <span id="{uid}-line" class="text-sm text-muted-foreground">{bookLine(status, book.highlightCount, preparing)}</span>
    </span>
    <Switch id="{uid}-switch" aria-labelledby="{uid}-title" aria-describedby="{uid}-line" bind:checked={() => on, ontoggle} />
  </label>
  {#if status?.stopped}
    <div class="pr-4 pb-2 pl-[4.25rem]">
      <button
        type="button"
        class="-mt-2 flex min-h-11 items-center gap-1 text-sm font-medium text-muted-foreground hover:text-foreground"
        aria-expanded={open}
        aria-controls="{uid}-stopped"
        onclick={show}
      >
        {status.stopped} stopped <ChevronRight class={['size-4 transition-transform', open && 'rotate-90']} />
      </button>
      {#if open}
        <ul id="{uid}-stopped" class="grid gap-2 pb-2">
          {#each ideas ?? [] as idea (idea.ideaId)}
            <li class="rounded-lg border border-l-4 border-l-hl-yellow p-3">
              <p class="line-clamp-4 font-serif leading-snug whitespace-pre-line">{idea.passage}</p>
              <div class="mt-1 flex items-center justify-between gap-2">
                <span class="text-sm text-muted-foreground">{place({ pageNumber: idea.pageNumber, location: 0 })}</span>
                <Button data-again variant="outline" class="h-11 px-4" disabled={busy !== null} onclick={() => restore(idea)}>Ask again</Button>
              </div>
            </li>
          {:else}
            <li class="text-sm text-muted-foreground">Loading…</li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}
</li>
