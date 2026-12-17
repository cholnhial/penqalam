<script lang="ts">
  import { goto } from '$app/navigation'
  import { page } from '$app/state'
  import { toast } from 'svelte-sonner'
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Camera from '@lucide/svelte/icons/camera'
  import Highlighter from '@lucide/svelte/icons/highlighter'
  import BookCover from '$lib/components/BookCover.svelte'
  import EmptyState from '$lib/components/EmptyState.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Skeleton } from '$lib/components/ui/skeleton'
  import * as DropdownMenu from '$lib/components/ui/dropdown-menu'
  import * as AlertDialog from '$lib/components/ui/alert-dialog'
  import { ApiError, errorMessage } from '$lib/api'
  import { byline, deleteBook, details, getBook, type Book } from '$lib/books'
  import { refreshInfo, refreshing } from '$lib/refresh.svelte'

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

  async function refresh() {
    if (!book) return
    const fresh = await refreshInfo(book)
    if (fresh && fresh.id === book.id) book = fresh
  }

  async function remove() {
    if (!book || deleting) return
    deleting = true
    try {
      await deleteBook(book.id)
      toast(`Deleted "${book.title}".`)
      confirmDelete = false
      await goto('/')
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
  <Button href="/" variant="ghost" class="-ml-3 h-11 gap-2 px-3 text-muted-foreground">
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
      <DropdownMenu.Content align="end" class="w-52">
        <DropdownMenu.Item onSelect={refresh} disabled={refreshing.has(book.id)}>
          <RefreshCw class="size-4" /> Refresh book info
        </DropdownMenu.Item>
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
    <Button href="/" class="mt-6 h-11 px-5">Back to Library</Button>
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
    <h2 id="highlights" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">
      {highlights(book.highlightCount)}
    </h2>
    {#if book.highlightCount === 0}
      <EmptyState title="No highlights yet">
        {#snippet icon()}<Highlighter class="size-7" />{/snippet}
        <p>Capture a page from this book to add some.</p>
        <Button href="/capture?book={book.id}" class="mt-6 h-11 px-5 text-base">
          <Camera class="size-4" /> Capture a page
        </Button>
      </EmptyState>
    {/if}
  </section>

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
