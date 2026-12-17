<script lang="ts">
  // Capture (preview): photograph a page; it's cleaned up and read (by OpenAI with the reader's
  // own key, or on the phone), then shown as text to highlight like an e-reader. Nothing is
  // saved yet; this stage is for judging the reading and the highlighting on real books.
  import { onDestroy, onMount } from 'svelte'
  import { page as route } from '$app/state'
  import Camera from '@lucide/svelte/icons/camera'
  import ImageIcon from '@lucide/svelte/icons/image'
  import X from '@lucide/svelte/icons/x'
  import Copy from '@lucide/svelte/icons/copy'
  import Check from '@lucide/svelte/icons/check'
  import ZoomIn from '@lucide/svelte/icons/zoom-in'
  import ZoomOut from '@lucide/svelte/icons/zoom-out'
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import FlaskConical from '@lucide/svelte/icons/flask-conical'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { Button } from '$lib/components/ui/button'
  import BookCover from '$lib/components/BookCover.svelte'
  import PageText from '$lib/components/PageText.svelte'
  import { byline, getBook, type Book } from '$lib/books'
  import { getDecoding, type Decoding } from '$lib/decoding'
  import { cleanPage, decode, rotate, toPhoto, type Photo } from '$lib/capture/image'
  import { docTokens, rangeText, type PageDoc, type Turn } from '$lib/capture/doc'
  import { decodePage, type DecodeInput } from '$lib/capture/decoders'
  import { makePassage } from '$lib/capture/text'
  import type { Passage } from '$lib/capture/types'
  import { cn } from '$lib/utils'

  type Phase = 'empty' | 'working' | 'done' | 'error'
  let phase = $state<Phase>('empty')
  let status = $state('')
  let progress = $state(0)
  let errorMessage = $state('')

  let photo = $state<Photo | null>(null)
  /** The upright, cleaned page before trimming to the text: where Rotate starts from. */
  let base: HTMLCanvasElement | null = null
  let doc = $state<PageDoc | null>(null)
  const flat = $derived(doc ? docTokens(doc).flat() : [])
  let passages = $state<Passage[]>([])
  let view = $state<'text' | 'photo'>('text')
  let zoom = $state(1)
  let copiedId = $state<string | null>(null)
  /** Why OpenAI didn't read this page, when the phone did instead. */
  let notice = $state('')
  let stats = $state<{
    ms: number
    clean: number
    firstRun: boolean
    cropped: boolean
    trimmed: boolean
    turned: Turn
  } | null>(null)

  // The book the page is from (Capture a page, on a book's screen).
  let book = $state<Book | null>(null)
  $effect(() => {
    const id = Number(route.url.searchParams.get('book'))
    if (!id) return void (book = null)
    getBook(id).then(
      (b) => (book = b),
      () => (book = null),
    )
  })

  // How pages are read (Settings). Unknown (offline, say) means on the phone.
  let decoding = $state<Decoding | null>(null)
  onMount(() => {
    getDecoding().then(
      (d) => (decoding = d),
      () => (decoding = null),
    )
  })
  const usesOpenAI = $derived(decoding?.decoder === 'openai' && decoding.openai.hasKey)

  let cameraInput = $state<HTMLInputElement | null>(null)
  let galleryInput = $state<HTMLInputElement | null>(null)
  let run = 0

  onDestroy(() => photo && URL.revokeObjectURL(photo.url))

  const tickFrame = () => new Promise((r) => requestAnimationFrame(() => setTimeout(r, 0)))

  async function chosen(input: HTMLInputElement | null) {
    const file = input?.files?.[0]
    if (input) input.value = ''
    if (!file) return
    const mine = begin()
    try {
      status = 'Cleaning up the photo…'
      await tickFrame()
      const t0 = performance.now()
      const cleaned = cleanPage(await decode(file))
      const clean = performance.now() - t0
      await read(mine, { page: cleaned.canvas, turned: 0, findUpright: true }, { cropped: cleaned.cropped, clean })
    } catch (e) {
      failed(mine, e)
    }
  }

  /** Turns the page a quarter turn clockwise. The phone reads it again; OpenAI's reading
   * doesn't depend on which way up the photo is, so only the photo turns. */
  async function rotateQuarter() {
    if (!base || !stats || !doc) return
    const turned = ((stats.turned + 90) % 360) as Turn
    if (doc.engine === 'openai') {
      base = rotate(base, 90)
      const p = await toPhoto(rotate(photo!.canvas, 90))
      if (photo) URL.revokeObjectURL(photo.url)
      photo = p
      stats = { ...stats, turned }
      return
    }
    const before = base
    const prev = stats
    const mine = begin()
    try {
      await read(mine, { page: rotate(before, 90), turned, findUpright: false }, { cropped: prev.cropped, clean: 0 })
    } catch (e) {
      failed(mine, e)
    }
  }

  function begin(): number {
    const mine = ++run
    if (photo) URL.revokeObjectURL(photo.url)
    photo = null
    doc = null
    passages = []
    stats = null
    notice = ''
    view = 'text'
    phase = 'working'
    status = 'Preparing the photo…'
    progress = 0
    return mine
  }

  function failed(mine: number, e: unknown) {
    if (mine !== run) return
    console.error(e)
    errorMessage = "Couldn't read this photo. Try again, or take a new one."
    phase = 'error'
  }

  async function read(mine: number, input: DecodeInput, info: { cropped: boolean; clean: number }) {
    const out = await decodePage(input, decoding, (s, p) => {
      if (mine !== run) return
      status = s
      progress = p
    })
    if (mine !== run) return
    const p = await toPhoto(out.shown)
    if (mine !== run) return URL.revokeObjectURL(p.url)
    base = out.upright
    photo = p
    doc = out.doc
    notice = out.notice ?? ''
    passages = []
    stats = { ms: out.ms, clean: info.clean, firstRun: !!out.firstRun, cropped: info.cropped, trimmed: out.trimmed, turned: out.turned }
    phase = 'done'
  }

  function reset() {
    run++
    if (photo) URL.revokeObjectURL(photo.url)
    photo = null
    phase = 'empty'
  }

  // --- highlights ---

  /** A new highlight; any it touches are merged into it. */
  function highlight(a: number, b: number) {
    let start = Math.min(a, b)
    let end = Math.max(a, b)
    const keep: Passage[] = []
    for (const p of passages) {
      if (p.end < start || p.start > end) keep.push(p)
      else {
        start = Math.min(start, p.start)
        end = Math.max(end, p.end)
      }
    }
    passages = [...keep, makePassage(flat, start, end)].sort((x, y) => x.start - y.start)
  }

  function update(id: string, start: number, end: number) {
    passages = passages.map((p) =>
      p.id !== id || (p.start === start && p.end === end) ? p : { ...p, start, end, text: rangeText(flat, start, end), edited: false },
    )
  }

  function remove(id: string) {
    passages = passages.filter((p) => p.id !== id)
  }

  async function copy(p: Passage) {
    try {
      await navigator.clipboard.writeText(p.text)
      copiedId = p.id
      setTimeout(() => copiedId === p.id && (copiedId = null), 1500)
    } catch {
      // Clipboard blocked; the text can still be selected in the box.
    }
  }

  const secs = (ms: number) => (ms / 1000).toFixed(1) + ' s'
  const reader = $derived(
    doc?.engine === 'openai' ? `Read by OpenAI${doc.model ? ` (${doc.model})` : ''}` : 'Read on your phone (Tesseract 7)',
  )
  const statsLine = $derived(
    stats && doc
      ? [
          `${reader} in ${secs(stats.ms)}${stats.firstRun ? ', first run' : ''}`,
          `${flat.length} words`,
          doc.confidence !== undefined ? `${Math.round(doc.confidence)}% sure` : '',
          stats.cropped ? 'cropped to the page' : '',
          stats.trimmed ? 'text beside the page removed' : '',
          stats.turned ? `turned ${stats.turned}°` : '',
          stats.clean ? `cleaned up in ${secs(stats.clean)}` : '',
        ]
          .filter(Boolean)
          .join(' · ')
      : '',
  )
</script>

<svelte:head><title>Capture · Penqalam</title></svelte:head>

<input bind:this={cameraInput} type="file" accept="image/*" capture="environment" class="hidden" aria-label="Take a photo of a page" onchange={() => chosen(cameraInput)} />
<input bind:this={galleryInput} type="file" accept="image/*" class="hidden" aria-label="Choose a photo of a page" onchange={() => chosen(galleryInput)} />

<header class="flex items-center justify-between gap-4">
  <h1 class="font-serif text-3xl font-semibold md:text-4xl">Capture</h1>
  {#if phase !== 'empty'}
    <Button variant="ghost" class="h-11 gap-2" onclick={() => cameraInput?.click()}>
      <Camera class="size-4" /> New photo
    </Button>
  {/if}
</header>

{#if book}
  <a href="/books/{book.id}" class="mt-3 flex items-center gap-3 rounded-lg border bg-card p-2 pr-4 hover:bg-muted" data-testid="capture-book">
    <BookCover {book} size="S" class="w-9 shrink-0" />
    <span class="min-w-0">
      <span class="block truncate font-serif text-base font-medium">{book.title}</span>
      {#if book.authors.length}<span class="block truncate text-sm text-muted-foreground">{byline(book.authors)}</span>{/if}
    </span>
  </a>
{/if}

<p class="mt-3 flex items-start gap-2 rounded-lg bg-muted px-3 py-2 text-sm text-muted-foreground">
  <FlaskConical class="mt-0.5 size-4 shrink-0" />
  <span>
    Preview: Capture is being tested, and nothing is saved yet.
    {#if usesOpenAI}Pages are read by OpenAI with your key.{:else}Pages are read on your phone. <a href="/settings#reading" class="underline">Use OpenAI</a> for better results.{/if}
  </span>
</p>

{#if phase === 'empty'}
  <div class="mx-auto flex max-w-sm flex-col items-center py-14 text-center">
    <div class="grid size-16 place-items-center rounded-2xl bg-muted text-muted-foreground"><Camera class="size-7" /></div>
    <h2 class="mt-6 font-serif text-2xl font-medium">Photograph a page</h2>
    <p class="mt-2 text-muted-foreground">
      Penqalam turns the page into text, then you highlight the passages you want. Lay the page flat and use good light.
    </p>
    <div class="mt-6 grid w-full gap-2">
      <Button class="h-11 text-base" onclick={() => cameraInput?.click()}><Camera class="size-4" /> Take a photo</Button>
      <Button variant="outline" class="h-11 text-base" onclick={() => galleryInput?.click()}><ImageIcon class="size-4" /> Choose a photo</Button>
    </div>
  </div>
{:else if phase === 'working'}
  <div class="mt-6" role="status" aria-live="polite">
    <div class="h-1 overflow-hidden rounded-full bg-muted">
      <div class="h-full rounded-full bg-primary transition-[width] duration-300" style:width="{Math.round(progress * 100)}%"></div>
    </div>
    <p class="mt-2 text-sm text-muted-foreground">{status}</p>
  </div>
{:else if phase === 'error'}
  <div class="mt-6 rounded-lg border border-destructive/40 p-4" role="alert">
    <p>{errorMessage}</p>
    <div class="mt-3 flex gap-2">
      <Button onclick={() => cameraInput?.click()}>Take a photo</Button>
      <Button variant="outline" onclick={reset}>Start over</Button>
    </div>
  </div>
{:else if phase === 'done' && photo && doc}
  <div class="mt-4 flex items-center justify-between gap-2">
    <div class="inline-flex rounded-lg bg-muted p-0.5 text-sm" role="tablist" aria-label="Show">
      {#each [{ v: 'text' as const, label: 'Text' }, { v: 'photo' as const, label: 'Photo' }] as t (t.v)}
        <button
          type="button"
          role="tab"
          aria-selected={view === t.v}
          class={cn('h-9 rounded-md px-4 font-medium', view === t.v ? 'bg-background shadow-sm' : 'text-muted-foreground')}
          onclick={() => (view = t.v)}>{t.label}</button
        >
      {/each}
    </div>
    {#if view === 'photo'}
      <div class="flex shrink-0 items-center gap-1">
        <Button variant="ghost" size="icon" class="size-9" aria-label="Rotate the page" title="Rotate the page" onclick={rotateQuarter}>
          <RotateCw class="size-4" />
        </Button>
        <Button variant="ghost" size="icon" class="size-9" aria-label="Zoom out" disabled={zoom <= 1} onclick={() => (zoom = Math.max(1, zoom - 0.5))}>
          <ZoomOut class="size-4" />
        </Button>
        <Button variant="ghost" size="icon" class="size-9" aria-label="Zoom in" disabled={zoom >= 3} onclick={() => (zoom = Math.min(3, zoom + 0.5))}>
          <ZoomIn class="size-4" />
        </Button>
      </div>
    {/if}
  </div>

  {#if view === 'text'}
    {#if notice}
      <p class="mt-3 flex items-start gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm" role="status" data-testid="capture-notice">
        <TriangleAlert class="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400" />
        <span>{notice}</span>
      </p>
    {/if}
    {#if !doc || flat.length === 0}
      <p class="mt-6 text-muted-foreground">
        No text found on this photo. Try <button type="button" class="underline" onclick={() => (view = 'photo')}>rotating it</button>, or take a closer
        photo in good light.
      </p>
    {:else}
      <p class="mt-3 text-sm text-muted-foreground">
        <span class="pointer-fine:hidden">Long-press a word to start a highlight, then drag the marks to its ends.</span>
        <span class="hidden pointer-fine:inline">Drag across words, or click one, to start a highlight. Drag the marks to adjust it.</span>
      </p>
      <article class="mt-3 rounded-lg border bg-card px-5 py-6 sm:px-8" data-testid="capture-text">
        <PageText {doc} {passages} onhighlight={highlight} onupdate={update} onremove={remove} />
      </article>
    {/if}
  {:else}
    <div class="mt-2 max-h-[75dvh] overflow-auto rounded-lg border bg-muted">
      <div style:width="{zoom * 100}%">
        <img src={photo.url} alt="The photographed page" class="block h-auto w-full" />
      </div>
    </div>
  {/if}

  <p class="mt-3 text-xs text-muted-foreground" data-testid="capture-stats">{statsLine}</p>

  <section class="mt-6" aria-labelledby="highlights">
    <h2 id="highlights" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">
      Highlights{passages.length ? ` · ${passages.length}` : ''}
    </h2>
    {#if passages.length === 0}
      <p class="mt-3 text-muted-foreground">Nothing highlighted yet.</p>
    {/if}
    <ul class="mt-3 grid gap-3">
      {#each passages as p (p.id)}
        <li class="rounded-lg border border-l-4 border-l-hl-yellow bg-card p-3" data-testid="passage">
          <div class="flex items-center gap-2 text-xs text-muted-foreground">
            <span>{p.edited ? 'Edited' : ''}</span>
            <Button variant="ghost" size="icon" class="ml-auto size-8" aria-label="Copy highlight" onclick={() => copy(p)}>
              {#if copiedId === p.id}<Check class="size-4" />{:else}<Copy class="size-4" />{/if}
            </Button>
            <Button variant="ghost" size="icon" class="size-8" aria-label="Remove highlight" onclick={() => remove(p.id)}>
              <X class="size-4" />
            </Button>
          </div>
          <textarea
            class="mt-1 field-sizing-content min-h-12 w-full resize-none rounded-md bg-transparent p-1 font-serif text-lg leading-snug focus:ring-2 focus:ring-ring/50 focus:outline-none"
            aria-label="Highlight text"
            value={p.text}
            oninput={(e) => {
              const text = (e.currentTarget as HTMLTextAreaElement).value
              passages = passages.map((q) => (q.id === p.id ? { ...q, text, edited: true } : q))
            }}
          ></textarea>
        </li>
      {/each}
    </ul>
  </section>
{/if}
