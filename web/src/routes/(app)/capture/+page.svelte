<script lang="ts">
  // Capture (preview): photograph a page, read it on the phone, and show the highlighted and
  // underlined passages found on it. Nothing is saved yet; this stage is for judging accuracy
  // on real books. The photo never leaves the device.
  import { onDestroy } from 'svelte'
  import Camera from '@lucide/svelte/icons/camera'
  import ImageIcon from '@lucide/svelte/icons/image'
  import X from '@lucide/svelte/icons/x'
  import ZoomIn from '@lucide/svelte/icons/zoom-in'
  import ZoomOut from '@lucide/svelte/icons/zoom-out'
  import FlaskConical from '@lucide/svelte/icons/flask-conical'
  import { Button } from '$lib/components/ui/button'
  import PageView, { COLOURS } from '$lib/components/PageView.svelte'
  import { loadPhoto, ocrImage, type Photo } from '$lib/capture/image'
  import { ocrReady, readPage, type Progress } from '$lib/capture/ocr'
  import { markWords } from '$lib/capture/marks'
  import { group, handPassage, passageText } from '$lib/capture/group'
  import type { Passage, Word } from '$lib/capture/types'
  import { cn } from '$lib/utils'

  type Phase = 'empty' | 'working' | 'done' | 'error'
  let phase = $state<Phase>('empty')
  let status = $state('')
  let progress = $state(0)
  let errorMessage = $state('')

  let photo = $state<Photo | null>(null)
  let words = $state<Word[]>([])
  let passages = $state<Passage[]>([])
  let selectedId = $state<string | null>(null)
  let pendingStart = $state<number | null>(null)
  let showAll = $state(false)
  let zoom = $state(1)
  let stats = $state<{ ocr: number; marks: number; words: number; conf: number; firstRun: boolean } | null>(null)

  let cameraInput = $state<HTMLInputElement | null>(null)
  let galleryInput = $state<HTMLInputElement | null>(null)
  let run = 0

  onDestroy(() => photo && URL.revokeObjectURL(photo.url))

  const tickFrame = () => new Promise((r) => requestAnimationFrame(() => setTimeout(r, 0)))

  function onProgress(p: Progress) {
    if (p.stage === 'download') {
      status = 'Getting the text reader ready (7 MB, only the first time)…'
      progress = p.progress * 0.3
    } else if (p.stage === 'start') {
      status = 'Starting the text reader…'
      progress = 0.3
    } else {
      status = 'Reading the page…'
      progress = 0.3 + p.progress * 0.65
    }
  }

  async function chosen(input: HTMLInputElement | null) {
    const file = input?.files?.[0]
    if (input) input.value = ''
    if (!file) return
    const mine = ++run
    if (photo) URL.revokeObjectURL(photo.url)
    photo = null
    words = []
    passages = []
    selectedId = null
    pendingStart = null
    stats = null
    phase = 'working'
    status = 'Preparing the photo…'
    progress = 0
    try {
      const p = await loadPhoto(file)
      if (mine !== run) return URL.revokeObjectURL(p.url)
      photo = p
      await tickFrame()
      const firstRun = !ocrReady()
      status = firstRun ? 'Starting the text reader…' : 'Reading the page…'
      const t0 = performance.now()
      const page = await readPage(ocrImage(p.canvas), onProgress)
      const t1 = performance.now()
      if (mine !== run) return
      status = 'Finding highlights…'
      progress = 0.97
      await tickFrame()
      const img = p.canvas.getContext('2d', { willReadFrequently: true })!.getImageData(0, 0, p.width, p.height)
      const marks = markWords(img, page.words, page.lines)
      const found = group(page.words, marks)
      const t2 = performance.now()
      if (mine !== run) return
      words = page.words
      passages = found
      stats = { ocr: t1 - t0, marks: t2 - t1, words: page.words.length, conf: page.conf, firstRun }
      phase = 'done'
    } catch (e) {
      if (mine !== run) return
      console.error(e)
      errorMessage = "Couldn't read this photo. Try again, or take a new one."
      phase = 'error'
    }
  }

  function reset() {
    run++
    if (photo) URL.revokeObjectURL(photo.url)
    photo = null
    phase = 'empty'
  }

  // --- adjusting ---

  function tapWord(i: number) {
    const hit = passages.find((p) => i >= p.start && i <= p.end)
    if (hit) {
      selectedId = hit.id === selectedId ? null : hit.id
      pendingStart = null
      return
    }
    if (pendingStart === null) {
      pendingStart = i
      selectedId = null
      return
    }
    const p = handPassage(words, pendingStart, i)
    passages = [...passages, p].sort((a, b) => a.start - b.start)
    selectedId = p.id
    pendingStart = null
  }

  function moveHandle(id: string, which: 'start' | 'end', i: number) {
    passages = passages.map((p) => {
      if (p.id !== id) return p
      let start = which === 'start' ? i : p.start
      let end = which === 'end' ? i : p.end
      if (start > end) [start, end] = [end, start]
      if (start === p.start && end === p.end) return p
      return { ...p, start, end, ...passageText(words, start, end), edited: false }
    })
  }

  function remove(id: string) {
    passages = passages.filter((p) => p.id !== id)
    if (selectedId === id) selectedId = null
  }

  const label = { highlight: 'Highlight', underline: 'Underline', hand: 'Selected by hand' }
  const secs = (ms: number) => (ms / 1000).toFixed(1) + ' s'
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

<p class="mt-3 flex items-start gap-2 rounded-lg bg-muted px-3 py-2 text-sm text-muted-foreground">
  <FlaskConical class="mt-0.5 size-4 shrink-0" />
  <span>Preview: Capture is being tested. It reads the page on your phone, and nothing is saved yet.</span>
</p>

{#if phase === 'empty'}
  <div class="mx-auto flex max-w-sm flex-col items-center py-14 text-center">
    <div class="grid size-16 place-items-center rounded-2xl bg-muted text-muted-foreground"><Camera class="size-7" /></div>
    <h2 class="mt-6 font-serif text-2xl font-medium">Photograph a page</h2>
    <p class="mt-2 text-muted-foreground">
      Penqalam finds the passages you highlighted or underlined. Lay the page flat, use good light,
      and fill the frame with the page.
    </p>
    <div class="mt-6 grid w-full gap-2">
      <Button class="h-11 text-base" onclick={() => cameraInput?.click()}><Camera class="size-4" /> Take a photo</Button>
      <Button variant="outline" class="h-11 text-base" onclick={() => galleryInput?.click()}><ImageIcon class="size-4" /> Choose a photo</Button>
    </div>
  </div>
{:else}
  {#if phase === 'working'}
    <div class="mt-4" role="status" aria-live="polite">
      <div class="h-1 overflow-hidden rounded-full bg-muted">
        <div class="h-full rounded-full bg-primary transition-[width] duration-300" style:width="{Math.round(progress * 100)}%"></div>
      </div>
      <p class="mt-2 text-sm text-muted-foreground">{status}</p>
    </div>
  {:else if phase === 'error'}
    <div class="mt-4 rounded-lg border border-destructive/40 p-4" role="alert">
      <p>{errorMessage}</p>
      <div class="mt-3 flex gap-2">
        <Button onclick={() => cameraInput?.click()}>Take a photo</Button>
        <Button variant="outline" onclick={reset}>Start over</Button>
      </div>
    </div>
  {:else if phase === 'done' && stats}
    <p class="mt-4 text-sm text-muted-foreground" data-testid="capture-stats">
      Read in {secs(stats.ocr)}{stats.firstRun ? ' (first run, includes starting the reader)' : ''} · highlights found in
      {secs(stats.marks)} · {stats.words} words · confidence {Math.round(stats.conf)}% · Tesseract 7
    </p>
  {/if}

  {#if photo}
    <div class="mt-4 flex items-center justify-between gap-2">
      {#if phase === 'done'}
        <label class="flex items-center gap-2 text-sm">
          <input type="checkbox" class="size-4 accent-primary" bind:checked={showAll} /> Show all text
        </label>
      {:else}
        <span></span>
      {/if}
      <div class="flex shrink-0 items-center gap-1">
        <Button variant="ghost" size="icon" class="size-9" aria-label="Zoom out" disabled={zoom <= 1} onclick={() => (zoom = Math.max(1, zoom - 0.5))}>
          <ZoomOut class="size-4" />
        </Button>
        <Button variant="ghost" size="icon" class="size-9" aria-label="Zoom in" disabled={zoom >= 3} onclick={() => (zoom = Math.min(3, zoom + 0.5))}>
          <ZoomIn class="size-4" />
        </Button>
      </div>
    </div>
    {#if phase === 'done'}
      <p class="mt-1 text-sm text-muted-foreground" aria-live="polite">
        {pendingStart !== null ? 'Now tap the last word of the passage.' : 'Tap a passage to adjust it, or tap a word to start a new one.'}
      </p>
    {/if}
    <div class="mt-2 max-h-[75dvh] overflow-auto rounded-lg border bg-muted">
      <div style:width="{zoom * 100}%" class={cn(phase === 'working' && 'opacity-70')}>
        <PageView
          src={photo.url}
          width={photo.width}
          height={photo.height}
          {words}
          {passages}
          {showAll}
          {selectedId}
          {pendingStart}
          onwordtap={tapWord}
          onhandle={moveHandle}
        />
      </div>
    </div>
  {/if}

  {#if phase === 'done'}
    <section class="mt-6" aria-labelledby="found">
      <h2 id="found" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">
        {passages.length === 1 ? '1 passage' : `${passages.length} passages`}
      </h2>
      {#if passages.length === 0}
        <p class="mt-3 text-muted-foreground">
          No highlights or underlines found. Tap the first and last word of a passage on the photo to select it by hand.
        </p>
      {/if}
      <ul class="mt-3 grid gap-3">
        {#each passages as p (p.id)}
          <li
            class={cn('rounded-lg border bg-card p-3 transition-colors', p.id === selectedId && 'border-primary ring-2 ring-primary/30')}
            data-kind={p.kind}
            data-colour={p.colour ?? ''}
          >
            <div class="flex items-center gap-2 text-xs text-muted-foreground">
              <span
                class="inline-block size-3 rounded-full"
                style:background-color={p.kind === 'highlight' && p.colour ? COLOURS[p.colour] : 'var(--pen)'}
              ></span>
              <button type="button" class="font-medium hover:text-foreground" onclick={() => (selectedId = p.id === selectedId ? null : p.id)}>
                {[label[p.kind], p.colour].filter(Boolean).join(' · ')}
              </button>
              <span>· {Math.round(p.conf)}% sure{p.edited ? ' · edited' : ''}</span>
              <Button variant="ghost" size="icon" class="ml-auto size-8" aria-label="Remove passage" onclick={() => remove(p.id)}>
                <X class="size-4" />
              </Button>
            </div>
            <textarea
              class="mt-1 field-sizing-content min-h-12 w-full resize-none rounded-md bg-transparent p-1 font-serif text-lg leading-snug focus:ring-2 focus:ring-ring/50 focus:outline-none"
              aria-label="Passage text"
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
{/if}
