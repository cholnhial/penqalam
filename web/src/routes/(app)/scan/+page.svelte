<script lang="ts">
  // Full-screen barcode scanner: point the camera at the barcode on the back of a book, then
  // confirm the edition we found. Nothing leaves the phone but the ISBN.
  import { onDestroy, onMount } from 'svelte'
  import { goto } from '$app/navigation'
  import { toast } from 'svelte-sonner'
  import X from '@lucide/svelte/icons/x'
  import CameraOff from '@lucide/svelte/icons/camera-off'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import BookCover from '$lib/components/BookCover.svelte'
  import ManualBookForm from '$lib/components/ManualBookForm.svelte'
  import { Button } from '$lib/components/ui/button'
  import { ApiError, errorMessage } from '$lib/api'
  import { createDetector, type Detector } from '$lib/barcode'
  import { addBook, byline, catalogsDown, details, isbnFromBarcode, lookupISBN, type Info } from '$lib/books'

  type State =
    | { kind: 'starting' }
    | { kind: 'scanning' }
    | { kind: 'looking'; isbn: string }
    | { kind: 'found'; isbn: string; info: Info }
    | { kind: 'notfound'; isbn: string }
    | { kind: 'down'; isbn: string }
    | { kind: 'nocamera'; denied: boolean }
    | { kind: 'error'; message: string }
  let view = $state<State>({ kind: 'starting' })
  let adding = $state(false)

  let video = $state<HTMLVideoElement | null>(null)
  let stream: MediaStream | null = null
  let detector: Detector | null = null
  let timer: ReturnType<typeof setTimeout> | undefined
  let stopped = false

  onMount(start)
  onDestroy(() => {
    stopped = true
    stopCamera()
  })

  async function start() {
    view = { kind: 'starting' }
    if (!navigator.mediaDevices?.getUserMedia) {
      view = { kind: 'nocamera', denied: false }
      return
    }
    try {
      stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: { ideal: 'environment' }, width: { ideal: 1280 }, height: { ideal: 720 } },
        audio: false,
      })
    } catch (e) {
      const name = e instanceof DOMException ? e.name : ''
      view = { kind: 'nocamera', denied: name === 'NotAllowedError' || name === 'SecurityError' }
      return
    }
    if (stopped) return stopCamera()
    try {
      detector ??= await createDetector()
    } catch {
      stopCamera()
      view = { kind: 'error', message: "The barcode reader couldn't start on this device." }
      return
    }
    if (stopped) return stopCamera()
    view = { kind: 'scanning' }
    await Promise.resolve() // let the <video> mount
    if (video && stream) {
      video.srcObject = stream
      await video.play().catch(() => {})
    }
    scan()
  }

  function stopCamera() {
    clearTimeout(timer)
    stream?.getTracks().forEach((t) => t.stop())
    stream = null
    if (video) video.srcObject = null
  }

  // Read a frame every ~150 ms until a book barcode (an ISBN) turns up.
  async function scan() {
    if (stopped || view.kind !== 'scanning' || !detector || !video) return
    if (video.readyState >= 2) {
      try {
        for (const code of await detector.detect(video)) {
          const isbn = isbnFromBarcode(code.rawValue)
          if (isbn) return found(isbn)
        }
      } catch {
        // a frame that couldn't be read; try the next one
      }
    }
    timer = setTimeout(scan, 150)
  }

  async function found(isbn: string) {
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
</script>

<svelte:head><title>Scan a barcode · Penqalam</title></svelte:head>

<div class="fixed inset-0 z-40 flex flex-col bg-black text-white">
  <div class="relative min-h-0 flex-1 overflow-hidden">
    {#if view.kind === 'scanning' || view.kind === 'starting'}
      <!-- svelte-ignore a11y_media_has_caption -->
      <video bind:this={video} class="absolute inset-0 size-full object-cover" playsinline muted autoplay></video>
      <!-- Framing guide: a clear window over a dimmed picture. -->
      <div class="pointer-events-none absolute inset-0 grid place-items-center">
        <div class="h-36 w-[min(80vw,22rem)] rounded-xl border-2 border-white/90 shadow-[0_0_0_100vmax_rgb(0_0_0/0.45)]"></div>
      </div>
      <p class="absolute inset-x-6 bottom-10 text-center text-base text-balance text-white/90">
        {view.kind === 'starting' ? 'Starting the camera…' : 'Point the camera at the barcode on the back of the book.'}
      </p>
    {:else if view.kind === 'looking'}
      <div class="grid h-full place-items-center" role="status">
        <div class="grid justify-items-center gap-3 text-white/90">
          <LoaderCircle class="size-8 animate-spin" />
          <p>Looking up ISBN {view.isbn}…</p>
        </div>
      </div>
    {/if}

    <Button
      href="/"
      variant="ghost"
      size="icon"
      class="absolute top-[max(1rem,env(safe-area-inset-top))] left-4 size-11 rounded-full bg-black/40 text-white hover:bg-black/60 hover:text-white"
      aria-label="Close scanner"
    >
      <X class="size-6" />
    </Button>
  </div>

  {#if view.kind === 'found' || view.kind === 'notfound' || view.kind === 'down' || view.kind === 'nocamera' || view.kind === 'error'}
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
            </div>
          </div>
          <div class="mt-5 grid gap-2">
            <Button class="h-11 text-base" disabled={adding} onclick={() => add(info)}>
              {adding ? 'Adding…' : 'Add to library'}
            </Button>
            <Button variant="outline" class="h-11 text-base" disabled={adding} onclick={start}>Scan another</Button>
          </div>
        {:else if view.kind === 'notfound'}
          <h1 class="font-serif text-xl font-semibold">Book not found</h1>
          <p class="mt-1 text-muted-foreground">We couldn't find ISBN {view.isbn} in the book catalogs.</p>
          <div class="mt-5 grid gap-2">
            <Button href="/?add" class="h-11 text-base">Search by title</Button>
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
              This device or browser doesn't offer a camera here. You can search by title instead.
            {/if}
          </p>
          <div class="mt-5 grid gap-2">
            {#if view.denied}<Button class="h-11 text-base" onclick={start}>Try again</Button>{/if}
            <Button href="/?add" variant={view.denied ? 'outline' : 'default'} class="h-11 text-base">Search by title instead</Button>
          </div>
        {:else if view.kind === 'error'}
          <p class="text-destructive" role="alert">{view.message}</p>
          <div class="mt-5 grid gap-2">
            <Button class="h-11 text-base" onclick={start}>Try again</Button>
            <Button href="/?add" variant="outline" class="h-11 text-base">Search by title instead</Button>
          </div>
        {/if}
      </div>
    </div>
  {/if}
</div>
