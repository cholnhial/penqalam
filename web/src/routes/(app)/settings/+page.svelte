<script lang="ts">
  import { onMount } from 'svelte'
  import { goto } from '$app/navigation'
  import KeyRound from '@lucide/svelte/icons/key-round'
  import ShieldCheck from '@lucide/svelte/icons/shield-check'
  import Smartphone from '@lucide/svelte/icons/smartphone'
  import Sparkles from '@lucide/svelte/icons/sparkles'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import Laptop from '@lucide/svelte/icons/laptop'
  import LogOut from '@lucide/svelte/icons/log-out'
  import FileText from '@lucide/svelte/icons/file-text'
  import FileSpreadsheet from '@lucide/svelte/icons/file-spreadsheet'
  import Moon from '@lucide/svelte/icons/moon'
  import Sun from '@lucide/svelte/icons/sun'
  import { toast } from 'svelte-sonner'
  import { ApiError, errorMessage } from '$lib/api'
  import { getDecoding, modelName, removeKey, saveDecoding, type Decoding } from '$lib/decoding'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Mail from '@lucide/svelte/icons/mail'
  import Bug from '@lucide/svelte/icons/bug'
  import { contact, repo } from '$lib/book/content'
  import * as AlertDialog from '$lib/components/ui/alert-dialog'
  import { listBooks } from '$lib/books'
  import { deleteAccount, session, signOut } from '$lib/session.svelte'
  import { setTheme, theme, type ThemeChoice } from '$lib/theme.svelte'
  import { Button } from '$lib/components/ui/button'
  import ReviewReminder from '$lib/components/ReviewReminder.svelte'
  import KindleSection from '$lib/components/KindleSection.svelte'

  const themes: { value: ThemeChoice; label: string; icon: typeof Sun }[] = [
    { value: 'system', label: 'System', icon: Laptop },
    { value: 'light', label: 'Light', icon: Sun },
    { value: 'dark', label: 'Dark', icon: Moon },
  ]

  let signingOut = $state(false)

  // --- Reading pages ---
  let decoding = $state<Decoding | null>(null)
  let loadError = $state('')
  let key = $state('')
  let keyError = $state('')
  let busy = $state<'' | 'key' | 'choice' | 'model' | 'remove'>('')

  onMount(() => {
    getDecoding().then(
      (d) => (decoding = d),
      (e) => (loadError = errorMessage(e)),
    )
  })

  // The benchmarked models the key can use, each with a short note.
  const modelNote = (id: string) =>
    id === decoding?.defaultModel
      ? 'recommended'
      : !decoding?.models.some((m) => m.id === id)
        ? 'not on your key'
        : decoding.models.find((m) => m.id === id)?.note
  // The chosen model stays listed even if the key can no longer use it, so the select tells the truth.
  const modelOptions = $derived(
    !decoding
      ? []
      : decoding.models.some((m) => m.id === decoding!.reader.model)
        ? decoding.models.map((m) => m.id)
        : [decoding.reader.model, ...decoding.models.map((m) => m.id)],
  )

  async function change(what: typeof busy, fn: () => Promise<Decoding>, done?: string) {
    busy = what
    try {
      decoding = await fn()
      if (done) toast.success(done)
      return true
    } catch (e) {
      if (what === 'key' && e instanceof ApiError && e.status < 500) keyError = e.message
      else toast.error(errorMessage(e))
      return false
    } finally {
      busy = ''
    }
  }

  // The ways pages can be read. With Penqalam's free reader on, it comes first and the reader's
  // own key is optional; without it (self-hosted, no community key), their key is the way.
  const free = $derived(decoding?.community?.on ? decoding.community : null)
  const choices = $derived([
    free
      ? {
          value: 'openrouter' as const,
          icon: Sparkles,
          label: 'Penqalam’s free reader',
          note:
            `${free.modelName} reads each page through OpenRouter, on credit Penqalam keeps topped up. Up to ${free.daily} pages a day, ${free.left} left today. When it can’t, your own key below reads the page, or your phone.` +
            (free.available ? '' : free.left > 0 ? ' Paused for now while its credit is topped up.' : ''),
        }
      : {
          value: 'openrouter' as const,
          icon: Sparkles,
          label: 'OpenRouter, with your key',
          note: 'The most accurate: an AI model reads the whole page and keeps italics, quotations and the layout. Uses your OpenRouter credit.',
        },
    {
      value: 'device' as const,
      icon: Smartphone,
      label: 'On your phone',
      note: 'Free and private: the photo never leaves your phone. Plain text, and less accurate. Also used when OpenRouter can’t read a page.',
    },
  ])

  async function saveKey(e: SubmitEvent) {
    e.preventDefault()
    keyError = ''
    if (!key.trim()) return (keyError = 'Paste your OpenRouter API key.')
    const done = free ? 'Key saved. It reads the pages the free reader can’t.' : 'Key saved. Pages are now read through OpenRouter.'
    if (await change('key', () => saveDecoding({ key: key.trim() }), done)) key = ''
  }

  // --- Delete account ---
  let confirmDelete = $state(false)
  let deleteEmail = $state('')
  let deleteError = $state('')
  let deleting = $state(false)
  let counts = $state<{ books: number; highlights: number } | null>(null)
  let cancelDelete = $state<HTMLButtonElement | null>(null)
  // The typed email must match the account's, the same way the server compares them.
  const emailMatches = $derived(
    !!session.user && deleteEmail.trim().toLowerCase() === session.user.email.trim().toLowerCase(),
  )
  const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`

  function askDelete() {
    deleteEmail = ''
    deleteError = ''
    counts = null
    confirmDelete = true
    listBooks().then(
      (r) => (counts = { books: r.books.length, highlights: r.books.reduce((n, b) => n + (b.highlightCount ?? 0), 0) }),
      () => {},
    )
  }

  async function removeAccount(e?: SubmitEvent) {
    e?.preventDefault()
    if (!emailMatches || deleting) return
    deleting = true
    deleteError = ''
    try {
      await deleteAccount(deleteEmail)
      confirmDelete = false
      await goto('/', { replaceState: true })
      toast.success('Your account was deleted.')
    } catch (err) {
      deleteError = errorMessage(err)
      deleting = false
    }
  }

  async function logout() {
    signingOut = true
    try {
      await signOut()
      await goto('/login', { replaceState: true })
    } catch (e) {
      toast.error(errorMessage(e))
      signingOut = false
    }
  }
</script>

<svelte:head><title>Settings · Penqalam</title></svelte:head>

<h1 class="font-serif text-3xl font-semibold md:text-4xl">Settings</h1>

<section class="mt-8" aria-labelledby="appearance">
  <h2 id="appearance" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Appearance</h2>
  <div role="radiogroup" aria-label="Theme" class="mt-3 grid grid-cols-3 gap-1 rounded-xl border bg-card p-1">
    {#each themes as t (t.value)}
      <button
        type="button"
        role="radio"
        aria-checked={theme.choice === t.value}
        class="flex min-h-11 items-center justify-center gap-2 rounded-lg text-sm font-semibold text-muted-foreground transition-colors hover:text-foreground aria-checked:bg-muted aria-checked:text-primary aria-checked:ring-1 aria-checked:ring-border"
        onclick={() => setTheme(t.value)}
      >
        <t.icon class="size-4" />{t.label}
      </button>
    {/each}
  </div>
</section>

<ReviewReminder />

<section class="mt-10 scroll-mt-20" id="reading" aria-labelledby="reading-title">
  <h2 id="reading-title" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Reading pages</h2>
  {#if loadError}
    <p class="mt-3 text-sm text-destructive">{loadError}</p>
  {:else if !decoding}
    <div class="mt-3 h-40 animate-pulse rounded-xl border bg-card"></div>
  {:else}
    <div role="radiogroup" aria-label="How pages are read" class="mt-3 grid gap-2">
      {#each choices as o (o.value)}
        {@const disabled = o.value === 'openrouter' && !decoding.reader.hasKey && !free}
        <button
          type="button"
          role="radio"
          aria-checked={decoding.decoder === o.value}
          aria-disabled={disabled || undefined}
          class="flex items-start gap-3 rounded-xl border bg-card p-4 text-left transition-colors aria-checked:border-primary aria-checked:ring-1 aria-checked:ring-primary aria-disabled:opacity-60"
          onclick={() => {
            if (disabled) return document.getElementById('reader-key')?.focus()
            if (decoding?.decoder !== o.value && !busy) change('choice', () => saveDecoding({ decoder: o.value }))
          }}
        >
          <o.icon class="mt-0.5 size-5 shrink-0 text-primary" />
          <span class="min-w-0">
            <span class="flex flex-wrap items-center gap-2 font-semibold">
              {o.label}
              {#if o.value === 'openrouter'}<span class="rounded-full bg-primary/10 px-2 py-0.5 text-xs font-semibold text-primary">Recommended</span>{/if}
            </span>
            <span class="mt-0.5 block text-sm text-muted-foreground">{o.note}{disabled ? ' Add your key below first.' : ''}</span>
          </span>
        </button>
      {/each}
    </div>

    <div class="mt-4 rounded-xl border bg-card p-4">
      <div class="flex items-start gap-2 font-semibold">
        <KeyRound class="mt-1 size-4 shrink-0 text-primary" />
        <span>
          {free ? 'Your own OpenRouter key' : 'OpenRouter key'}
          {#if free}<span class="ml-1 text-sm font-normal text-muted-foreground">(optional)</span>{/if}
        </span>
      </div>
      {#if decoding.reader.hasKey}
        <div class="mt-3 flex items-center justify-between gap-3">
          <span class="font-mono text-sm" data-testid="key-hint">Key ending …{decoding.reader.hint}</span>
          <Button variant="outline" class="h-10" disabled={!!busy} onclick={() => change('remove', removeKey, free ? 'Key removed.' : 'Key removed. Pages are read on your phone.')}>
            {busy === 'remove' ? 'Removing…' : 'Remove'}
          </Button>
        </div>
        {#if decoding.models.length}
          <div class="mt-4 grid min-w-0 grid-cols-1 gap-2">
            <Label for="reader-model">Model</Label>
            <select
              id="reader-model"
              class="h-11 w-full min-w-0 truncate rounded-md border bg-background px-3 text-base"
              value={decoding.reader.model}
              disabled={!!busy}
              onchange={(e) => change('model', () => saveDecoding({ model: (e.currentTarget as HTMLSelectElement).value }))}
            >
              {#each modelOptions as m (m)}
                <option value={m}>{modelName(decoding, m)}{modelNote(m) ? ` (${modelNote(m)})` : ''}</option>
              {/each}
            </select>
            <p class="text-sm text-muted-foreground">
              {free ? 'Reads the pages the free reader can’t. ' : ''}Each was tested on real book pages. If one can’t read a page, another may.
            </p>
          </div>
        {/if}
      {:else}
        {#if decoding.reader.keyLost}
          <p class="mt-2 text-sm text-destructive">Your saved key can’t be read any more. Enter it again.</p>
        {/if}
        <p class="mt-2 text-sm text-muted-foreground">
          {free ? `For more than ${free.daily} pages a day, or to choose the model. ` : ''}Create one at openrouter.ai/keys and add credit there. Penqalam checks it with OpenRouter, then keeps it encrypted; only its last 4 characters are ever shown.
        </p>
        <form class="mt-3 flex gap-2" onsubmit={saveKey}>
          <Input
            id="reader-key"
            type="password"
            autocomplete="off"
            spellcheck={false}
            placeholder="sk-or-…"
            aria-label="OpenRouter API key"
            aria-invalid={!!keyError || undefined}
            aria-describedby={keyError ? 'reader-key-error' : undefined}
            class="h-11 min-w-0 flex-1 font-mono text-base"
            bind:value={key}
          />
          <Button type="submit" class="h-11 px-4" disabled={busy === 'key'}>{busy === 'key' ? 'Checking…' : 'Save'}</Button>
        </form>
        {#if keyError}<p id="reader-key-error" class="mt-2 text-sm text-destructive" role="alert">{keyError}</p>{/if}
      {/if}
    </div>

    <p class="mt-3 flex items-start gap-2 text-sm text-muted-foreground">
      <ShieldCheck class="mt-0.5 size-4 shrink-0" />
      <span>
        {#if free}
          Unless you choose your phone, pages you capture are sent through penqalam.com and OpenRouter to the model’s provider to be read, on Penqalam’s credit or your key’s. Only providers that don’t keep pages or train on them are used, and Penqalam doesn’t keep the photos.
        {:else}
          With OpenRouter on, pages you capture are sent through OpenRouter to the model’s provider to be read, using your key and credit. Only providers that don’t keep pages or train on them are used, and Penqalam doesn’t keep the photos.
        {/if}
      </span>
    </p>
  {/if}
</section>

<KindleSection settled={!!decoding || !!loadError} />

<section class="mt-10" aria-labelledby="export">
  <h2 id="export" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Your highlights</h2>
  <p class="mt-3 text-muted-foreground">
    Export every highlight and note, from every book: Markdown to read or keep in notes apps, CSV for spreadsheets.
  </p>
  <div class="mt-4 flex flex-wrap gap-3">
    <Button href="/api/export?format=md" download variant="outline" class="h-11 px-4 text-base">
      <FileText class="size-4" /> Export as Markdown
    </Button>
    <Button href="/api/export?format=csv" download variant="outline" class="h-11 px-4 text-base">
      <FileSpreadsheet class="size-4" /> Export as CSV
    </Button>
  </div>
</section>

<section class="mt-10" aria-labelledby="feedback">
  <h2 id="feedback" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Feedback</h2>
  <p class="mt-3 text-muted-foreground">Something not working, or an idea? Penqalam is made by one person, and every note is read.</p>
  <div class="mt-4 flex flex-wrap gap-3">
    <Button href="mailto:{contact}?subject={encodeURIComponent('Penqalam feedback')}" variant="outline" class="h-11 px-4 text-base">
      <Mail class="size-4" /> Email {contact}
    </Button>
    <Button href="{repo}/issues" target="_blank" rel="noopener" variant="outline" class="h-11 px-4 text-base">
      <Bug class="size-4" /> Report on GitHub
    </Button>
  </div>
</section>

<section class="mt-10" aria-labelledby="account">
  <h2 id="account" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Account</h2>
  <div class="mt-3 divide-y rounded-xl border bg-card">
    <div class="flex items-center justify-between gap-4 px-4 py-3">
      <div class="min-w-0">
        <div class="text-sm text-muted-foreground">Email</div>
        <div class="truncate font-medium">{session.user?.email}</div>
      </div>
      {#if session.user?.emailVerified}
        <span class="flex shrink-0 items-center gap-1.5 text-sm text-muted-foreground">
          <CircleCheck class="size-4 text-primary" />Confirmed
        </span>
      {/if}
    </div>
  </div>
  <div class="mt-4 flex flex-wrap gap-3">
    <Button variant="outline" class="h-11 px-4 text-base" disabled={signingOut} onclick={logout}>
      <LogOut class="size-4" />{signingOut ? 'Signing out…' : 'Sign out'}
    </Button>
    <Button variant="ghost" class="h-11 px-4 text-base text-qalam hover:bg-qalam/10 hover:text-qalam" onclick={askDelete}>
      <Trash2 class="size-4" />Delete account
    </Button>
  </div>
  <p class="mt-6 text-sm text-muted-foreground">
    Read the <a class="font-medium text-foreground underline underline-offset-4" href="/?read=terms">Terms</a>
    and how your data is used in <a class="font-medium text-foreground underline underline-offset-4" href="/?read=privacy">Privacy</a>.
  </p>
</section>

<AlertDialog.Root bind:open={confirmDelete}>
  <AlertDialog.Content
    onOpenAutoFocus={(e) => {
      // Destructive dialogs start on Cancel (ui.md), so Enter never deletes by accident.
      e.preventDefault()
      cancelDelete?.focus()
    }}
  >
    <form onsubmit={removeAccount} class="grid gap-4">
      <AlertDialog.Header>
        <AlertDialog.Title class="font-serif text-xl">Delete your account and everything in it?</AlertDialog.Title>
        <AlertDialog.Description>
          {#if counts}
            Your {plural(counts.books, 'book')} and {plural(counts.highlights, 'highlight')} will be erased.
          {:else}
            Your books, highlights and notes will be erased.
          {/if}
          This can't be undone. If you'd like a copy, export your highlights first.
        </AlertDialog.Description>
      </AlertDialog.Header>
      <div class="grid gap-2">
        <Label for="delete-email">Type your email to confirm</Label>
        <Input
          id="delete-email"
          type="email"
          autocomplete="off"
          autocapitalize="off"
          spellcheck={false}
          class="h-11 text-base"
          placeholder={session.user?.email}
          bind:value={deleteEmail}
        />
        {#if deleteError}<p class="text-sm text-destructive" role="alert">{deleteError}</p>{/if}
      </div>
      <AlertDialog.Footer>
        <AlertDialog.Cancel bind:ref={cancelDelete} type="button" class="h-11">Cancel</AlertDialog.Cancel>
        <Button type="submit" class="h-11 bg-qalam text-on-accent hover:bg-qalam/90" disabled={!emailMatches || deleting}>
          {deleting ? 'Deleting…' : 'Delete account'}
        </Button>
      </AlertDialog.Footer>
    </form>
  </AlertDialog.Content>
</AlertDialog.Root>
