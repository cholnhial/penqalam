<script lang="ts">
  // Full-screen barcode scanner: point the camera at the barcode on the back of a book, then
  // confirm the edition we found. If the live camera can't read it, take a photo with the
  // phone's camera app (which focuses better) or type the ISBN. Nothing leaves the phone but
  // the ISBN.
  import { onDestroy, onMount } from 'svelte'
  import { goto } from '$app/navigation'
  import { toast } from 'svelte-sonner'
  import X from '@lucide/svelte/icons/x'
  import CameraOff from '@lucide/svelte/icons/camera-off'
  import Camera from '@lucide/svelte/icons/camera'
  import Keyboard from '@lucide/svelte/icons/keyboard'
  import Flashlight from '@lucide/svelte/icons/flashlight'
  import FlashlightOff from '@lucide/svelte/icons/flashlight-off'
  import SwitchCamera from '@lucide/svelte/icons/switch-camera'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import BookCover from '$lib/components/BookCover.svelte'
  import ManualBookForm from '$lib/components/ManualBookForm.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { ApiError, errorMessage } from '$lib/api'
  import { createDetector, detectFrame, detectImage, type Detector } from '$lib/barcode'
  import { addBook, byline, catalogsDown, details, lookupISBN, parseISBN, type Info } from '$lib/books'

  type State =
    | { kind: 'starting' }
    | { kind: 'scanning' }
    | { kind: 'photo' } // waiting for the camera app
    | { kind: 'reading' } // reading a photo
    | { kind: 'photofailed' }
    | { kind: 'typing' }
    | { kind: 'looking'; isbn: string }
    | { kind: 'found'; isbn: string; info: Info }
    | { kind: 'notfound'; isbn: string }
    | { kind: 'down'; isbn: string }
    | { kind: 'nocamera'; denied: boolean }
    | { kind: 'error'; message: string }
  let view = $state<State>({ kind: 'starting' })
  let adding = $state(false)

  let video = $state<HTMLVideoElement | null>(null)
  let photoInput = $state<HTMLInputElement | null>(null)
  let stream: MediaStream | null = null
  let detector: Detector | null = null
  const canvas = typeof document === 'undefined' ? null : document.createElement('canvas')
  let timer: ReturnType<typeof setTimeout> | undefined
  let troubleTimer: ReturnType<typeof setTimeout> | undefined
  let tick = 0
  let stopped = false
  let generation = 0 // bumps on every start/stop, so stale async work stands down

  // Camera controls this phone's browser offers (Chrome on Android exposes them; Safari doesn't).
  type Caps = {
    focusMode?: string[]
    zoom?: { min: number; max: number; step?: number }
    torch?: boolean
    pointsOfInterest?: unknown
  }
  let caps: Caps = {}
  let torchAvailable = $state(false)
  let torchOn = $state(false)
  let cameras = $state<MediaDeviceInfo[]>([])
  let trouble = $state(false)
  let focusRing = $state<{ x: number; y: number; at: number } | null>(null)

  let typed = $state('')
  let typedError = $state('')

  const CAMERA_PREF = 'scanCamera'

  onMount(start)
  onDestroy(() => {
    stopped = true
    stopCamera()
  })

  const videoConstraints = (deviceId?: string): MediaTrackConstraints => ({
    ...(deviceId ? { deviceId: { exact: deviceId } } : { facingMode: { ideal: 'environment' } }),
    // Full HD, so a small barcode still has enough pixels from a hand's length away.
    width: { ideal: 1920 },
    height: { ideal: 1080 },
  })

  async function open(deviceId?: string): Promise<MediaStream> {
    return navigator.mediaDevices.getUserMedia({ video: videoConstraints(deviceId), audio: false })
  }

  const capsOf = (s: MediaStream): Caps =>
    ((s.getVideoTracks()[0] as MediaStreamTrack & { getCapabilities?: () => Caps })?.getCapabilities?.() ?? {}) as Caps
  const canFocus = (c: Caps) => !!c.focusMode?.includes('continuous')
  const deviceOf = (s: MediaStream) => s.getVideoTracks()[0]?.getSettings().deviceId
  const stopStream = (s: MediaStream | null) => s?.getTracks().forEach((t) => t.stop())

  /**
   * Opens a rear camera that can autofocus. Some Android phones hand the browser a fixed-focus
   * lens (often the ultra-wide) for "environment", which can never focus on a barcode up close,
   * so if the default can't focus we try the other cameras. The choice is remembered.
   */
  async function openFocusableCamera(): Promise<MediaStream> {
    const saved = localStorage.getItem(CAMERA_PREF) ?? undefined
    let s: MediaStream
    try {
      s = await open(saved)
    } catch (e) {
      if (!saved) throw e
      localStorage.removeItem(CAMERA_PREF) // that camera is gone
      s = await open()
    }
    const all = (await navigator.mediaDevices.enumerateDevices?.().catch(() => [])) ?? []
    cameras = all.filter((d) => d.kind === 'videoinput')
    const c = capsOf(s)
    if (saved || !c.focusMode || canFocus(c)) {
      // Remembered, already autofocusing, or a browser that doesn't expose focus (Safari): keep it.
      return s
    }

    const first = deviceOf(s)
    const candidates = cameras
      .filter((d) => d.deviceId && d.deviceId !== first && !/front|user|selfie/i.test(d.label))
      .slice(0, 4)
    if (!candidates.length) return s
    stopStream(s) // phones usually can't open two cameras at once
    for (const d of candidates) {
      try {
        const t = await open(d.deviceId)
        if (canFocus(capsOf(t))) {
          localStorage.setItem(CAMERA_PREF, d.deviceId)
          return t
        }
        stopStream(t)
      } catch {
        // not usable; try the next
      }
    }
    const back = await open(first)
    if (first) localStorage.setItem(CAMERA_PREF, first) // no better lens; don't search again
    return back
  }

  /** Continuous autofocus, a 2× zoom (so the phone is held far enough away to focus) and torch. */
  async function tune(s: MediaStream) {
    const track = s.getVideoTracks()[0]
    caps = capsOf(s)
    torchAvailable = !!caps.torch
    torchOn = false
    const apply = (c: Record<string, unknown>) =>
      track.applyConstraints({ advanced: [c] } as unknown as MediaTrackConstraints).catch(() => {})
    if (canFocus(caps)) await apply({ focusMode: 'continuous' })
    if (caps.zoom && caps.zoom.max >= 1.5) {
      await apply({ zoom: Math.min(caps.zoom.max, Math.max(caps.zoom.min, 2)) })
    }
  }

  async function start() {
    const gen = ++generation
    stopCamera()
    view = { kind: 'starting' }
    trouble = false
    if (!navigator.mediaDevices?.getUserMedia) {
      view = { kind: 'nocamera', denied: false }
      return
    }
    let s: MediaStream
    try {
      s = await openFocusableCamera()
    } catch (e) {
      const name = e instanceof DOMException ? e.name : ''
      view = { kind: 'nocamera', denied: name === 'NotAllowedError' || name === 'SecurityError' }
      return
    }
    if (stopped || gen !== generation) return stopStream(s)
    stream = s
    await tune(s)
    try {
      detector ??= await createDetector()
    } catch {
      stopCamera()
      view = { kind: 'error', message: "The barcode reader couldn't start on this device." }
      return
    }
    if (stopped || gen !== generation) return
    view = { kind: 'scanning' }
    await Promise.resolve() // let the <video> mount
    if (video && stream) {
      video.srcObject = stream
      await video.play().catch(() => {})
    }
    troubleTimer = setTimeout(() => (trouble = true), 8000)
    scan(gen)
  }

  function stopCamera() {
    clearTimeout(timer)
    clearTimeout(troubleTimer)
    stopStream(stream)
    stream = null
    torchOn = false
    if (video) video.srcObject = null
  }

  // Read a frame every ~150 ms until a book barcode (an ISBN) turns up, alternating between
  // the whole frame and an enlarged crop of the guide area.
  async function scan(gen: number) {
    if (stopped || gen !== generation || view.kind !== 'scanning' || !detector || !video || !canvas) return
    if (video.readyState >= 2 && video.videoWidth) {
      const isbn = await detectFrame(detector, video, canvas, tick++ % 2 === 1)
      if (gen !== generation) return
      if (isbn) return found(isbn)
    }
    timer = setTimeout(() => scan(gen), 150)
  }

  async function found(isbn: string) {
    generation++
    stopCamera()
    navigator.vibrate?.(30)
    view = { kind: 'looking', isbn }
    try {
      view = { kind: 'found', isbn, info: await lookupISBN(isbn) }
    } catch (e) {
      if (e instanceof ApiError && e.code === 'not_found') view = { kind: 'notfound', isbn }
      else if (catalogsDown(e)) view = { kind: 'down', isbn }
      else view = { kind: 'error', message: errorMessage(e) }
    }
  }

  // --- camera controls ---

  async function toggleTorch() {
    const track = stream?.getVideoTracks()[0]
    if (!track) return
    const want = !torchOn
    try {
      await track.applyConstraints({ advanced: [{ torch: want }] } as unknown as MediaTrackConstraints)
      torchOn = want
    } catch {
      torchAvailable = false
    }
  }

  async function switchCamera() {
    if (cameras.length < 2) return
    const current = stream ? deviceOf(stream) : undefined
    const i = cameras.findIndex((d) => d.deviceId === current)
    const next = cameras[(i + 1) % cameras.length]
    localStorage.setItem(CAMERA_PREF, next.deviceId)
    await start()
  }

  // Tap to focus where the user tapped, then go back to continuous focus.
  async function focusAt(e: MouseEvent) {
    const track = stream?.getVideoTracks()[0]
    const modes = caps.focusMode ?? []
    const mode = modes.includes('single-shot') ? 'single-shot' : modes.includes('continuous') ? 'continuous' : null
    if (!track || !video || !mode) return
    const r = video.getBoundingClientRect()
    const x = (e.clientX - r.left) / r.width
    const y = (e.clientY - r.top) / r.height
    focusRing = { x: e.clientX - r.left, y: e.clientY - r.top, at: Date.now() }
    const point = caps.pointsOfInterest !== undefined ? { pointsOfInterest: [{ x, y }] } : {}
    await track.applyConstraints({ advanced: [{ ...point, focusMode: mode }] } as unknown as MediaTrackConstraints).catch(() => {})
    setTimeout(() => {
      if (canFocus(caps) && stream?.getVideoTracks()[0] === track) {
        track.applyConstraints({ advanced: [{ focusMode: 'continuous' }] } as unknown as MediaTrackConstraints).catch(() => {})
      }
    }, 1500)
    setTimeout(() => (focusRing = null), 800)
  }

  // --- fallbacks ---

  // The phone's own camera app focuses properly and shoots at full resolution. Our camera is
  // released first, or the camera app may find it busy.
  function takePhoto() {
    generation++
    stopCamera()
    view = { kind: 'photo' }
    if (photoInput) photoInput.value = ''
    photoInput?.click()
  }

  async function photoChosen() {
    const file = photoInput?.files?.[0]
    if (!file) return start()
    view = { kind: 'reading' }
    try {
      detector ??= await createDetector()
      const isbn = await detectImage(detector, file)
      if (isbn) return found(isbn)
      view = { kind: 'photofailed' }
    } catch {
      view = { kind: 'photofailed' }
    }
  }

  function typeISBN() {
    generation++
    stopCamera()
    typedError = ''
    view = { kind: 'typing' }
  }

  function submitTyped(e: SubmitEvent) {
    e.preventDefault()
    const isbn = parseISBN(typed)
    if (!isbn) {
      typedError = "That isn't a valid ISBN. Check the 10 or 13 digits under the barcode."
      return
    }
    found(isbn)
  }

  async function add(info: Info) {
    adding = true
    try {
      const { book, existing } = await addBook({ info })
      toast(existing ? 'Already in your library' : `Added "${book.title}"`)
      await goto(`/books/${book.id}`, { replaceState: true })
    } catch (e) {
      if (catalogsDown(e) && view.kind === 'found') view = { kind: 'down', isbn: view.isbn }
      else toast.error(errorMessage(e))
    } finally {
      adding = false
    }
  }

  const live = $derived(view.kind === 'scanning' || view.kind === 'starting')
  const sheet = $derived(!live && view.kind !== 'looking' && view.kind !== 'reading' && view.kind !== 'photo')
</script>

<svelte:head><title>Scan a barcode · Penqalam</title></svelte:head>

<input
  bind:this={photoInput}
  type="file"
  accept="image/*"
  capture="environment"
  class="hidden"
  aria-label="Photo of the barcode"
  onchange={photoChosen}
  oncancel={start}
/>

<div class="fixed inset-0 z-40 flex flex-col bg-black text-white">
  <div class="relative min-h-0 flex-1 overflow-hidden">
    {#if live}
      <!-- svelte-ignore a11y_media_has_caption, a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
      <video
        bind:this={video}
        class="absolute inset-0 size-full object-cover"
        playsinline
        muted
        autoplay
        onclick={focusAt}
      ></video>
      <!-- Framing guide: a clear window over a dimmed picture, shaped like a book barcode. -->
      <div class="pointer-events-none absolute inset-0 grid place-items-center">
        <div class="h-32 w-[min(85vw,24rem)] rounded-xl border-2 border-white/90 shadow-[0_0_0_100vmax_rgb(0_0_0/0.45)]"></div>
      </div>
      {#if focusRing}
        <div
          class="pointer-events-none absolute size-16 -translate-1/2 rounded-full border-2 border-white/90 animate-in zoom-in-150 fade-in"
          style:left="{focusRing.x}px"
          style:top="{focusRing.y}px"
        ></div>
      {/if}
      <div class="absolute inset-x-0 bottom-0 grid justify-items-center gap-4 px-6 pb-[max(1.5rem,env(safe-area-inset-bottom))]">
        <p class="max-w-sm text-center text-base text-balance text-white/90" aria-live="polite">
          {#if view.kind === 'starting'}
            Starting the camera…
          {:else if trouble}
            Having trouble? Take a photo instead (your camera app focuses better), or type the ISBN.
          {:else}
            Hold the barcode inside the frame, about a hand's length away. Tap to focus.
          {/if}
        </p>
        <div class="flex gap-2">
          <Button
            variant="ghost"
            class="h-11 gap-2 rounded-full bg-white/15 px-4 text-white hover:bg-white/25 hover:text-white"
            onclick={takePhoto}
          >
            <Camera class="size-4" /> Take a photo
          </Button>
          <Button
            variant="ghost"
            class="h-11 gap-2 rounded-full bg-white/15 px-4 text-white hover:bg-white/25 hover:text-white"
            onclick={typeISBN}
          >
            <Keyboard class="size-4" /> Type the ISBN
          </Button>
        </div>
      </div>
    {:else if view.kind === 'looking' || view.kind === 'reading' || view.kind === 'photo'}
      <div class="grid h-full place-items-center" role="status">
        <div class="grid justify-items-center gap-3 text-white/90">
          <LoaderCircle class="size-8 animate-spin" />
          <p>
            {view.kind === 'looking' ? `Looking up ISBN ${view.isbn}…` : view.kind === 'reading' ? 'Reading the barcode…' : 'Waiting for your photo…'}
          </p>
          {#if view.kind === 'photo'}
            <Button variant="ghost" class="mt-2 text-white hover:bg-white/15 hover:text-white" onclick={start}>Back to the scanner</Button>
          {/if}
        </div>
      </div>
    {/if}

    <div class="absolute inset-x-4 top-[max(1rem,env(safe-area-inset-top))] flex justify-between">
      <Button
        href="/library"
        variant="ghost"
        size="icon"
        class="size-11 rounded-full bg-black/40 text-white hover:bg-black/60 hover:text-white"
        aria-label="Close scanner"
      >
        <X class="size-6" />
      </Button>
      {#if view.kind === 'scanning'}
        <div class="flex gap-2">
          {#if torchAvailable}
            <Button
              variant="ghost"
              size="icon"
              class="size-11 rounded-full bg-black/40 text-white hover:bg-black/60 hover:text-white"
              aria-label={torchOn ? 'Turn the light off' : 'Turn the light on'}
              aria-pressed={torchOn}
              onclick={toggleTorch}
            >
              {#if torchOn}<FlashlightOff class="size-5" />{:else}<Flashlight class="size-5" />{/if}
            </Button>
          {/if}
          {#if cameras.length > 1}
            <Button
              variant="ghost"
              size="icon"
              class="size-11 rounded-full bg-black/40 text-white hover:bg-black/60 hover:text-white"
              aria-label="Switch camera"
              onclick={switchCamera}
            >
              <SwitchCamera class="size-5" />
            </Button>
          {/if}
        </div>
      {/if}
    </div>
  </div>

  {#if sheet}
    <div
      class="max-h-[85dvh] overflow-y-auto rounded-t-2xl bg-background p-5 pb-[max(1.25rem,env(safe-area-inset-bottom))] text-foreground"
      aria-live="polite"
    >
      <div class="mx-auto max-w-md">
        {#if view.kind === 'found'}
          {@const info = view.info}
          <div class="flex gap-4">
            <BookCover book={info} size="M" class="w-20 shrink-0" />
            <div class="grid min-w-0 content-start gap-1">
              <h1 class="font-serif text-xl leading-snug font-semibold">{info.title}</h1>
              {#if info.authors.length}<p class="text-sm">{byline(info.authors)}</p>{/if}
              {#if details(info)}<p class="text-xs text-muted-foreground">{details(info)}</p>{/if}
              <p class="text-xs text-muted-foreground">ISBN {view.isbn}</p>
            </div>
          </div>
          <div class="mt-5 grid gap-2">
            <Button class="h-11 text-base" disabled={adding} onclick={() => add(info)}>
              {adding ? 'Adding…' : 'Add to library'}
            </Button>
            <Button variant="outline" class="h-11 text-base" disabled={adding} onclick={start}>Scan another</Button>
          </div>
        {:else if view.kind === 'typing'}
          <h1 class="font-serif text-xl font-semibold">Type the ISBN</h1>
          <form class="mt-4 grid gap-3" onsubmit={submitTyped} novalidate>
            <div class="grid gap-2">
              <Label for="typed-isbn">ISBN (the numbers under the barcode)</Label>
              <!-- svelte-ignore a11y_autofocus -->
              <Input
                id="typed-isbn"
                inputmode="numeric"
                autocomplete="off"
                maxlength={20}
                placeholder="978-…"
                class="h-11 text-base tracking-wide"
                autofocus
                aria-invalid={!!typedError || undefined}
                oninput={() => (typedError = '')}
                bind:value={typed}
              />
            </div>
            {#if typedError}<p class="text-sm text-destructive" role="alert">{typedError}</p>{/if}
            <Button type="submit" class="h-11 text-base">Look it up</Button>
            <Button variant="outline" class="h-11 text-base" onclick={start}>Back to the scanner</Button>
          </form>
        {:else if view.kind === 'photofailed'}
          <h1 class="font-serif text-xl font-semibold">Couldn't read a barcode</h1>
          <p class="mt-1 text-muted-foreground">
            Try another photo with the barcode filling more of the picture, or type the ISBN.
          </p>
          <div class="mt-5 grid gap-2">
            <Button class="h-11 text-base" onclick={takePhoto}>Take another photo</Button>
            <Button variant="outline" class="h-11 text-base" onclick={typeISBN}>Type the ISBN</Button>
            <Button variant="ghost" class="h-11 text-base" onclick={start}>Back to the scanner</Button>
          </div>
        {:else if view.kind === 'notfound'}
          <h1 class="font-serif text-xl font-semibold">Book not found</h1>
          <p class="mt-1 text-muted-foreground">We couldn't find ISBN {view.isbn} in the book catalogs.</p>
          <div class="mt-5 grid gap-2">
            <Button href="/library?add" class="h-11 text-base">Search by title</Button>
            <Button variant="outline" class="h-11 text-base" onclick={start}>Scan another</Button>
          </div>
        {:else if view.kind === 'down'}
          <h1 class="font-serif text-xl font-semibold">Book search isn't working right now</h1>
          <p class="mt-1 mb-5 text-sm text-muted-foreground">
            Add the book by hand for now. It keeps the ISBN, so you can fetch its cover and details later.
          </p>
          <ManualBookForm isbn={view.isbn} />
        {:else if view.kind === 'nocamera'}
          <div class="flex items-center gap-3">
            <CameraOff class="size-6 shrink-0 text-muted-foreground" />
            <h1 class="font-serif text-xl font-semibold">
              {view.denied ? "Penqalam can't use the camera" : 'No camera available'}
            </h1>
          </div>
          <p class="mt-2 text-muted-foreground">
            {#if view.denied}
              Allow camera access for penqalam.com in your browser's site settings, then try again.
            {:else}
              This device or browser doesn't offer a camera here.
            {/if}
            You can also type the ISBN, or search by title.
          </p>
          <div class="mt-5 grid gap-2">
            {#if view.denied}<Button class="h-11 text-base" onclick={start}>Try again</Button>{/if}
            <Button variant="outline" class="h-11 text-base" onclick={typeISBN}>Type the ISBN</Button>
            <Button href="/library?add" variant="outline" class="h-11 text-base">Search by title instead</Button>
          </div>
        {:else if view.kind === 'error'}
          <p class="text-destructive" role="alert">{view.message}</p>
          <div class="mt-5 grid gap-2">
            <Button class="h-11 text-base" onclick={start}>Try again</Button>
            <Button variant="outline" class="h-11 text-base" onclick={typeISBN}>Type the ISBN</Button>
            <Button href="/library?add" variant="outline" class="h-11 text-base">Search by title instead</Button>
          </div>
        {/if}
      </div>
    </div>
  {/if}
</div>
