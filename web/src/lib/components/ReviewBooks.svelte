<script lang="ts">
  // Which books to review. This is where a reader learns what goes to the AI, before anything does.
  import Highlighter from '@lucide/svelte/icons/highlighter'
  import Camera from '@lucide/svelte/icons/camera'
  import ShieldCheck from '@lucide/svelte/icons/shield-check'
  import BookCover from './BookCover.svelte'
  import EmptyState from './EmptyState.svelte'
  import { Button } from '$lib/components/ui/button'
  import { errorMessage } from '$lib/api'
  import { byline, type Book } from '$lib/books'
  import { relogin } from '$lib/relogin'
  import { setReviewBooks, type Overview } from '$lib/review'

  let {
    books,
    review,
    suggested = null,
    onsaved,
    oncancel,
  }: {
    books: Book[]
    review: Overview
    /** A book to start with ticked. */
    suggested?: number | null
    onsaved: (o: Overview) => void
    oncancel: () => void
  } = $props()

  const inReview = (id: number) => review.bookIds.includes(id)
  const choices = $derived(books.filter((b) => b.highlightCount > 0 || inReview(b.id)))
  // svelte-ignore state_referenced_locally (the starting choice)
  let chosen = $state(books.filter((b) => inReview(b.id) || b.id === suggested).map((b) => b.id))
  let saving = $state(false)
  let error = $state('')

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (saving) return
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
  <h1 class="mt-4 font-serif text-3xl leading-tight font-semibold text-balance">
    {review.started ? 'Books in review' : 'Remember what you read'}
  </h1>
  <p class="mt-3 text-muted-foreground">
    Up to five questions a day about what you highlighted. You answer in your own words, and each idea comes back as it starts to fade.
  </p>

  <form class="mt-6" onsubmit={save}>
    <fieldset>
      <legend class="text-sm font-semibold">Which books do you want to remember?</legend>
      <ul class="mt-2 divide-y rounded-xl border bg-card">
        {#each choices as book (book.id)}
          <li>
            <label class="flex min-h-16 cursor-pointer items-center gap-4 px-4 py-3">
              <span class="w-9 shrink-0" aria-hidden="true"><BookCover {book} size="S" /></span>
              <span class="grid min-w-0 flex-1">
                <span class="truncate font-serif text-lg font-medium">{book.title}</span>
                <span class="truncate text-sm text-muted-foreground">
                  {[byline(book.authors), highlights(book.highlightCount)].filter(Boolean).join(' · ')}
                </span>
              </span>
              <input type="checkbox" bind:group={chosen} value={book.id} class="size-5 shrink-0 accent-primary" />
            </label>
          </li>
        {/each}
      </ul>
    </fieldset>

    <p class="mt-4 flex gap-3 rounded-lg bg-muted p-4 text-sm text-muted-foreground">
      <ShieldCheck class="mt-0.5 size-4 shrink-0" />
      <span>
        Highlights and notes from the books you choose, with the books’ titles and authors, and the answers you write, are sent through
        OpenRouter to an AI model, which writes the questions and marks your answers. It uses Penqalam’s free credit, or your own OpenRouter key,
        if you saved one, when that isn’t available. Only providers that don’t keep or train on them are used. Penqalam keeps your marks, not your answers.
      </span>
    </p>

    {#if error}<p class="mt-4 text-destructive" role="alert">{error}</p>{/if}
    <div class="mt-6 flex gap-2">
      <Button type="submit" class="h-11 px-5 text-base" disabled={saving || (!review.started && !chosen.length)}>
        {saving ? 'Saving…' : review.started ? 'Save' : 'Start reviewing'}
      </Button>
      {#if review.started}
        <Button type="button" variant="ghost" class="h-11 px-4 text-base" onclick={oncancel}>Cancel</Button>
      {/if}
    </div>
  </form>
{/if}
