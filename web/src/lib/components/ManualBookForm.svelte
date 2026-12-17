<script lang="ts">
  // Adding a book by hand. Offered only while every book catalog is failing: the book is saved
  // with a plain coloured cover and marked so its info can be fetched again later.
  import { goto } from '$app/navigation'
  import { toast } from 'svelte-sonner'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { errorMessage } from '$lib/api'
  import { addBook } from '$lib/books'

  let { title = '', isbn = '', ondone }: { title?: string; isbn?: string; ondone?: () => void } = $props()

  // svelte-ignore state_referenced_locally
  let bookTitle = $state(title)
  let author = $state('')
  let busy = $state(false)
  let error = $state('')

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    error = ''
    if (!bookTitle.trim()) {
      error = "Enter the book's title."
      return
    }
    busy = true
    try {
      const { book, existing } = await addBook({ manual: { title: bookTitle, author, isbn: isbn || undefined } })
      if (existing) toast('Already in your library')
      else toast.success(`Added "${book.title}". Tap the alert on its cover later to fetch the cover and details.`)
      ondone?.()
      await goto(`/books/${book.id}`)
    } catch (err) {
      error = errorMessage(err)
    } finally {
      busy = false
    }
  }
</script>

<form class="grid gap-4" onsubmit={submit} novalidate>
  <div class="grid gap-2">
    <Label for="manual-title">Title</Label>
    <Input id="manual-title" class="h-11 text-base" maxlength={300} required aria-invalid={!!error || undefined} bind:value={bookTitle} />
  </div>
  <div class="grid gap-2">
    <Label for="manual-author">Author <span class="font-normal text-muted-foreground">(optional)</span></Label>
    <Input id="manual-author" class="h-11 text-base" maxlength={200} autocomplete="off" bind:value={author} />
  </div>
  {#if isbn}<p class="text-sm text-muted-foreground">ISBN {isbn}</p>{/if}
  {#if error}<p class="text-sm text-destructive" role="alert">{error}</p>{/if}
  <Button type="submit" class="h-11 text-base" disabled={busy}>{busy ? 'Adding…' : 'Add book'}</Button>
</form>
