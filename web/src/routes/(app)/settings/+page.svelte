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
  import Moon from '@lucide/svelte/icons/moon'
  import Sun from '@lucide/svelte/icons/sun'
  import { toast } from 'svelte-sonner'
  import { ApiError, errorMessage } from '$lib/api'
  import { getDecoding, removeOpenAIKey, saveDecoding, type Decoding } from '$lib/decoding'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { session, signOut } from '$lib/session.svelte'
  import { setTheme, theme, type ThemeChoice } from '$lib/theme.svelte'
  import { Button } from '$lib/components/ui/button'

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

  // Every model the key can use to read a page is offered; only a few get a note.
  const modelNotes: Record<string, string> = { 'gpt-5.4-mini': 'faster, costs less' }
  const modelNote = (m: string) =>
    m === decoding?.defaultModel ? 'recommended' : !decoding?.models.includes(m) ? 'not on your key' : modelNotes[m]
  // The chosen model stays listed even if the key can no longer use it, so the select tells the truth.
  const modelOptions = $derived(
    decoding && !decoding.models.includes(decoding.openai.model) ? [decoding.openai.model, ...decoding.models] : (decoding?.models ?? []),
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

  async function saveKey(e: SubmitEvent) {
    e.preventDefault()
    keyError = ''
    if (!key.trim()) return (keyError = 'Paste your OpenAI API key.')
    if (await change('key', () => saveDecoding({ key: key.trim() }), 'Key saved. Pages are now read by OpenAI.')) key = ''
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

<section class="mt-10 scroll-mt-20" id="reading" aria-labelledby="reading-title">
  <h2 id="reading-title" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Reading pages</h2>
  {#if loadError}
    <p class="mt-3 text-sm text-destructive">{loadError}</p>
  {:else if !decoding}
    <div class="mt-3 h-40 animate-pulse rounded-xl border bg-card"></div>
  {:else}
    <div role="radiogroup" aria-label="How pages are read" class="mt-3 grid gap-2">
      {#each [{ value: 'openai' as const, icon: Sparkles, label: 'OpenAI, with your key', recommended: true, note: 'The most accurate: reads the whole page and keeps italics, quotations and the layout. Uses your OpenAI credit.' }, { value: 'device' as const, icon: Smartphone, label: 'On your phone', recommended: false, note: 'Free and private: the photo never leaves your phone. Plain text, and less accurate. Also used when OpenAI can’t read a page.' }] as o (o.value)}
        {@const disabled = o.value === 'openai' && !decoding.openai.hasKey}
        <button
          type="button"
          role="radio"
          aria-checked={decoding.decoder === o.value}
          aria-disabled={disabled || undefined}
          class="flex items-start gap-3 rounded-xl border bg-card p-4 text-left transition-colors aria-checked:border-primary aria-checked:ring-1 aria-checked:ring-primary aria-disabled:opacity-60"
          onclick={() => {
            if (disabled) return document.getElementById('openai-key')?.focus()
            if (decoding?.decoder !== o.value && !busy) change('choice', () => saveDecoding({ decoder: o.value }))
          }}
        >
          <o.icon class="mt-0.5 size-5 shrink-0 text-primary" />
          <span class="min-w-0">
            <span class="flex flex-wrap items-center gap-2 font-semibold">
              {o.label}
              {#if o.recommended}<span class="rounded-full bg-primary/10 px-2 py-0.5 text-xs font-semibold text-primary">Recommended</span>{/if}
            </span>
            <span class="mt-0.5 block text-sm text-muted-foreground">{o.note}{disabled ? ' Add your key below first.' : ''}</span>
          </span>
        </button>
      {/each}
    </div>

    <div class="mt-4 rounded-xl border bg-card p-4">
      <div class="flex items-center gap-2 font-semibold"><KeyRound class="size-4 text-primary" /> OpenAI key</div>
      {#if decoding.openai.hasKey}
        <div class="mt-3 flex items-center justify-between gap-3">
          <span class="font-mono text-sm" data-testid="key-hint">Key ending …{decoding.openai.hint}</span>
          <Button variant="outline" class="h-10" disabled={!!busy} onclick={() => change('remove', removeOpenAIKey, 'Key removed. Pages are read on your phone.')}>
            {busy === 'remove' ? 'Removing…' : 'Remove'}
          </Button>
        </div>
        {#if decoding.models.length}
          <div class="mt-4 grid gap-2">
            <Label for="openai-model">Model</Label>
            <select
              id="openai-model"
              class="h-11 rounded-md border bg-background px-3 text-base"
              value={decoding.openai.model}
              disabled={!!busy}
              onchange={(e) => change('model', () => saveDecoding({ model: (e.currentTarget as HTMLSelectElement).value }))}
            >
              {#each modelOptions as m (m)}
                <option value={m}>{m}{modelNote(m) ? ` (${modelNote(m)})` : ''}</option>
              {/each}
            </select>
            <p class="text-sm text-muted-foreground">Other models may read differently or cost more on your key.</p>
          </div>
        {/if}
      {:else}
        {#if decoding.openai.keyLost}
          <p class="mt-2 text-sm text-destructive">Your saved key can’t be read any more. Enter it again.</p>
        {/if}
        <p class="mt-2 text-sm text-muted-foreground">
          Create one at platform.openai.com under API keys. Penqalam checks it with OpenAI, then keeps it encrypted; only its last 4 characters are ever shown.
        </p>
        <form class="mt-3 flex gap-2" onsubmit={saveKey}>
          <Input
            id="openai-key"
            type="password"
            autocomplete="off"
            spellcheck={false}
            placeholder="sk-…"
            aria-label="OpenAI API key"
            aria-invalid={!!keyError || undefined}
            aria-describedby={keyError ? 'openai-key-error' : undefined}
            class="h-11 min-w-0 flex-1 font-mono text-base"
            bind:value={key}
          />
          <Button type="submit" class="h-11 px-4" disabled={busy === 'key'}>{busy === 'key' ? 'Checking…' : 'Save'}</Button>
        </form>
        {#if keyError}<p id="openai-key-error" class="mt-2 text-sm text-destructive" role="alert">{keyError}</p>{/if}
      {/if}
    </div>

    <p class="mt-3 flex items-start gap-2 text-sm text-muted-foreground">
      <ShieldCheck class="mt-0.5 size-4 shrink-0" />
      <span>With OpenAI on, pages you capture are sent to OpenAI to be read, using your key and your OpenAI credit. Penqalam doesn’t keep the photos.</span>
    </p>
  {/if}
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
  <Button variant="outline" class="mt-4 h-11 px-4 text-base" disabled={signingOut} onclick={logout}>
    <LogOut class="size-4" />{signingOut ? 'Signing out…' : 'Sign out'}
  </Button>
</section>
