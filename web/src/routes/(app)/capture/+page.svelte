<script lang="ts">
  // Capture (preview): photograph a page, clean it up and read it on the phone, then drag
  // across the words to select passages. Nothing is saved yet; this stage is for judging the
  // reading on real books. The photo never leaves the device.
  import { onDestroy } from 'svelte'
  import Camera from '@lucide/svelte/icons/camera'
  import ImageIcon from '@lucide/svelte/icons/image'
  import X from '@lucide/svelte/icons/x'
  import Copy from '@lucide/svelte/icons/copy'
  import Check from '@lucide/svelte/icons/check'
  import ZoomIn from '@lucide/svelte/icons/zoom-in'
  import ZoomOut from '@lucide/svelte/icons/zoom-out'
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import FlaskConical from '@lucide/svelte/icons/flask-conical'
  import { Button } from '$lib/components/ui/button'
  import PageView from '$lib/components/PageView.svelte'
  import { centre, cleanPage, decode, direction, ocrImage, rotate, toPhoto, type Photo } from '$lib/capture/image'
  import { confidence, ocrReady, readPage, type Progress } from '$lib/capture/ocr'
  import { makePassage, passageText } from '$lib/capture/text'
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
  let copiedId = $state<string | null>(null)
  let showAll = $state(false)
  let zoom = $state(1)
  let stats = $state<{
    ocr: number
    clean: number
    words: number
    conf: number
    firstRun: boolean
    cropped: boolean
    turned: 0 | 90 | 180 | 270
  } | null>(null)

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

  type Turn = 0 | 90 | 180 | 270

  async function chosen(input: HTMLInputElement | null) {
    const file = input?.files?.[0]
    if (input) input.value = ''
    if (!file) return
    const mine = begin()
    try {
      status = 'Cleaning up the photo…'
      await tickFrame()
      const t0 = performance.now()
      const raw = await decode(file)
      const cleaned = cleanPage(raw)
      let canvas = cleaned.canvas
      let turned: Turn = 0
      if (direction(canvas) === 'down') {
        // Taken sideways: read a strip both ways round and keep the one that makes sense.
        status = 'Turning the page upright…'
        const cw = rotate(canvas, 90)
        const ccw = rotate(canvas, 270)
        const a = await confidence(centre(cw), onProgress)
        const b = await confidence(centre(ccw), onProgress)
        if (mine !== run) return
        ;[canvas, turned] = a >= b ? [cw, 90] : [ccw, 270]
      }
      const t1 = performance.now()
      await analyse(mine, canvas, { cropped: cleaned.cropped, turned, clean: t1 - t0, tryFlip: true })
    } catch (e) {
      failed(mine, e)
    }
  }

  /** Turns the current photo a quarter turn clockwise and reads it again. */
  async function rotateQuarter() {
    if (!photo) return
    const before = photo.canvas
    const prev = stats
    const mine = begin()
    try {
      const turned = (((prev?.turned ?? 0) + 90) % 360) as Turn
      await analyse(mine, rotate(before, 90), { cropped: prev?.cropped ?? false, turned, clean: 0, tryFlip: false })
    } catch (e) {
      failed(mine, e)
    }
  }

  function begin(): number {
    const mine = ++run
    if (photo) URL.revokeObjectURL(photo.url)
    photo = null
    words = []
    passages = []
    selectedId = null
    stats = null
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

  async function analyse(mine: number, canvas: HTMLCanvasElement, info: { cropped: boolean; turned: Turn; clean: number; tryFlip: boolean }) {
    let p = await toPhoto(canvas)
    if (mine !== run) return URL.revokeObjectURL(p.url)
    photo = p
    await tickFrame()
    const firstRun = !ocrReady()
    status = firstRun ? 'Starting the text reader…' : 'Reading the page…'
    const t0 = performance.now()
    let page = await readPage(ocrImage(p.canvas), onProgress)
    let turned = info.turned
    if (info.tryFlip && page.conf < 50 && mine === run) {
      // Very little made sense: perhaps the photo is upside down.
      status = 'Trying the page the other way up…'
      const flipped = rotate(p.canvas, 180)
      const again = await readPage(ocrImage(flipped), onProgress)
      if (mine !== run) return
      if (again.conf > page.conf + 10) {
        URL.revokeObjectURL(p.url)
        p = await toPhoto(flipped)
        photo = p
        page = again
        turned = ((turned + 180) % 360) as Turn
      }
    }
    const t1 = performance.now()
    if (mine !== run) return
    words = page.words
    passages = []
    stats = {
      ocr: t1 - t0,
      clean: info.clean,
      words: page.words.length,
      conf: page.conf,
      firstRun,
      cropped: info.cropped,
      turned,
    }
    phase = 'done'
  }

  function reset() {
    run++
    if (photo) URL.revokeObjectURL(photo.url)
    photo = null
    phase = 'empty'
  }

  // --- adjusting ---

  /** A new selection; any passages it touches are merged into it, like extending a selection. */
  function create(a: number, b: number) {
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
    const p = makePassage(words, start, end)
    passages = [...keep, p].sort((x, y) => x.start - y.start)
    selectedId = p.id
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

  async function copy(p: Passage) {
    try {
      await navigator.clipboard.writeText(p.text)
      copiedId = p.id
      setTimeout(() => copiedId === p.id && (copiedId = null), 1500)
    } catch {
      // Clipboard blocked; the text can still be selected in the box.
    }
  }

  function remove(id: string) {
    passages = passages.filter((p) => p.id !== id)
    if (selectedId === id) selectedId = null
  }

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
      Penqalam reads the page, then you drag across the words to pick out the passages you want.
      Lay the page flat and use good light.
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
      Read in {secs(stats.ocr)}{stats.firstRun ? ' (first run, includes starting the reader)' : ''} · {stats.words} words ·
      confidence {Math.round(stats.conf)}% · Tesseract 7
    </p>
    <p class="mt-1 text-sm text-muted-foreground" data-testid="capture-cleanup">
      {[
        stats.cropped ? 'Cropped to the page' : 'Page fills the photo',
        stats.turned ? `turned ${stats.turned}°` : 'upright',
        stats.clean ? `cleaned up in ${secs(stats.clean)}` : '',
      ]
        .filter(Boolean)
        .join(' · ')}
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
        {#if phase === 'done'}
          <Button variant="ghost" size="icon" class="size-9" aria-label="Rotate the page" title="Rotate the page" onclick={rotateQuarter}>
            <RotateCw class="size-4" />
          </Button>
        {/if}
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
        {words.length === 0
          ? 'No text found on this photo. Try rotating it, or take a closer photo in good light.'
          : 'Drag across the words to select a passage. Tap a passage to adjust its ends. Two fingers move around.'}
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
          onselect={(id) => (selectedId = id)}
          oncreate={create}
          onhandle={moveHandle}
        />
      </div>
    </div>
  {/if}

  {#if phase === 'done'}
    <section class="mt-6" aria-labelledby="found">
      <h2 id="found" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">
        Selected passages{passages.length ? ` · ${passages.length}` : ''}
      </h2>
      {#if passages.length === 0}
        <p class="mt-3 text-muted-foreground">
          Drag across the words on the photo to select a passage.
        </p>
      {/if}
      <ul class="mt-3 grid gap-3">
        {#each passages as p (p.id)}
          <li
            class={cn('rounded-lg border bg-card p-3 transition-colors', p.id === selectedId && 'border-primary ring-2 ring-primary/30')}
            data-testid="passage"
          >
            <div class="flex items-center gap-2 text-xs text-muted-foreground">
              <span class="inline-block size-3 rounded-full bg-[var(--pen)]"></span>
              <button type="button" class="font-medium hover:text-foreground" onclick={() => (selectedId = p.id === selectedId ? null : p.id)}>
                {p.id === selectedId ? 'Adjusting on the photo' : 'Show on the photo'}
              </button>
              <span>· {Math.round(p.conf)}% sure{p.edited ? ' · edited' : ''}</span>
              <Button variant="ghost" size="icon" class="ml-auto size-8" aria-label="Copy passage" onclick={() => copy(p)}>
                {#if copiedId === p.id}<Check class="size-4" />{:else}<Copy class="size-4" />{/if}
              </Button>
              <Button variant="ghost" size="icon" class="size-8" aria-label="Remove passage" onclick={() => remove(p.id)}>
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
