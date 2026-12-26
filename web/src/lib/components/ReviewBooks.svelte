<script lang="ts">
  // The first choice of books. This is where a reader learns what goes to the AI, before anything
  // does. After that, books are looked after at /review/books.
  import Highlighter from '@lucide/svelte/icons/highlighter'
  import Camera from '@lucide/svelte/icons/camera'
  import BookCover from './BookCover.svelte'
  import EmptyState from './EmptyState.svelte'
  import ReviewSent from './ReviewSent.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { errorMessage } from '$lib/api'
  import { byline, type Book } from '$lib/books'
  import { relogin } from '$lib/relogin'
  import { findBooks, setReviewBooks, type Overview } from '$lib/review'

  let {
    books,
    suggested = null,
    onsaved,
  }: {
    books: Book[]
    /** A book to start with ticked. */
    suggested?: number | null
    onsaved: (o: Overview) => void
  } = $props()

  const choices = $derived(books.filter((b) => b.highlightCount > 0))
  let q = $state('')
  const shown = $derived(findBooks(choices, q))
  // svelte-ignore state_referenced_locally (the starting choice)
  let chosen = $state(books.filter((b) => b.id === suggested && b.highlightCount > 0).map((b) => b.id))
  let saving = $state(false)
  let error = $state('')

  // Not bind:group, which forgets the ticked books a search hides.
  const tick = (id: number, on: boolean) => (chosen = on ? [...chosen, id] : chosen.filter((c) => c !== id))

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (saving || !chosen.length) return
    saving = true
    error = ''
    try {
      onsaved(await setReviewBooks(chosen))
    } catch (e) {
      if (!relogin(e)) error = errorMessage(e)
    } finally {
      saving = false
    }
  }
  const highlights = (n: number) => (n === 1 ? '1 highlight' : `${n} highlights`)
</script>

{#if !choices.length}
  <EmptyState title="Nothing to review yet">
    {#snippet icon()}<Highlighter class="size-7" />{/snippet}
    <p>Highlight a few passages first. Review then helps you remember them.</p>
    <Button href="/capture" class="mt-6 h-11 px-5 text-base"><Camera class="size-4" /> Capture a page</Button>
  </EmptyState>
{:else}
  <h1 class="mt-4 font-serif text-3xl leading-tight font-semibold text-balance">Remember what you read</h1>
  <p class="mt-3 text-muted-foreground">
    Up to five questions a day about what you highlighted. You answer in your own words, and each idea comes back as it starts to fade.
  </p>

  <div class="mt-1"><ReviewSent /></div>

  <form class="mt-4" onsubmit={save}>
    <fieldset>
      <legend class="text-sm font-semibold">Which books do you want to remember?</legend>
      {#if choices.length > 5}
        <Input
          type="search"
          class="mt-2 h-11 text-base"
          placeholder="Find a book"
          aria-label="Find a book by title or author"
          bind:value={q}
          onkeydown={(e: KeyboardEvent) => e.key === 'Enter' && e.preventDefault()}
        />
      {/if}
      {#if shown.length}
        <ul class="mt-2 divide-y rounded-xl border bg-card">
          {#each shown as book (book.id)}
            <li>
              <label class="flex min-h-16 cursor-pointer items-center gap-4 px-4 py-3">
                <span class="w-9 shrink-0" aria-hidden="true"><BookCover {book} size="S" /></span>
                <span class="grid min-w-0 flex-1">
                  <span class="truncate font-serif text-lg font-medium">{book.title}</span>
                  <span class="truncate text-sm text-muted-foreground">
                    {[byline(book.authors), highlights(book.highlightCount)].filter(Boolean).join(' · ')}
                  </span>
                </span>
                <input
                  type="checkbox"
                  checked={chosen.includes(book.id)}
                  onchange={(e) => tick(book.id, e.currentTarget.checked)}
                  class="size-5 shrink-0 accent-primary"
                />
              </label>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="mt-4 text-muted-foreground">No books match.</p>
      {/if}
    </fieldset>

    <!-- Always in view, clear of the phone's bottom bar, however long the list. -->
    <div class="sticky bottom-28 z-10 mt-4 rounded-xl border bg-card p-4 shadow-lg md:bottom-4">
      <p class="text-sm text-muted-foreground">The highlights and notes in these books, and your answers, are sent to an AI that asks the questions and marks you.</p>
      {#if error}<p class="mt-2 text-sm text-destructive" role="alert">{error}</p>{/if}
      <Button type="submit" class="mt-3 h-11 px-5 text-base" disabled={saving || !chosen.length}>
        {saving ? 'Saving…' : chosen.length > 1 ? `Start with ${chosen.length} books` : 'Start reviewing'}
      </Button>
    </div>
  </form>
{/if}
