<script lang="ts">
  // The Penqalam book: the landing page as a book whose pages turn in 3D. Two-page spreads on a
  // wide screen, one page at a time on a phone. Pages turn by dragging, scrolling, keys, the
  // contents and the arrows under the book. The turning logic lives in flip.ts, the page
  // layout in pages.ts.
  import { onMount, untrack } from 'svelte'
  import { MediaQuery } from 'svelte/reactivity'
  import { page as route } from '$app/state'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import { units } from './content'
  import { layout, mapView, type Layout, type Mode, type Page as PageT } from './pages'
  import { completes, dragProgress, easeOut, leafAngle, leafZ, Nudger, turnFor, WheelGate, type Turn } from './flip'
  import Page, { type Entry } from './Page.svelte'
  import InkDefs from './InkDefs.svelte'
  import BookHeader from './BookHeader.svelte'
  import { session } from '$lib/session.svelte'

  const wide = new MediaQuery('(min-width: 960px) and (min-height: 620px)', true)
  const reduced = new MediaQuery('(prefers-reduced-motion: reduce)', false)
  // Signed-in readers only come here for Privacy or Terms from inside the app: open at the page
  // and turn without animation or nudges, as with reduced motion, so nothing distracts.
  const still = $derived(reduced.current || !!session.user)

  // Server-rendered as spreads; a phone switches to single pages once mounted. Until then its
  // closed cover, centred, looks the same as the phone's first page.
  let mounted = $state(false)
  const mode: Mode = $derived(!mounted || wide.current ? 'spread' : 'single')
  const book: Layout = $derived(layout(units, mode))
  const views = $derived(book.views.length)

  let current = $state(0)
  let turn = $state<Turn | null>(null)
  let bookEl = $state<HTMLElement>()

  // Keep the reader's place when the layout changes (rotating a tablet, resizing a window).
  let shownMode: Mode = 'spread'
  $effect.pre(() => {
    const next = mode
    untrack(() => {
      if (next === shownMode) return
      stop()
      current = mapView(layout(units, shownMode), current, book)
      shownMode = next
    })
  })

  const folioOf = (v: (PageT | null)[]) => v.find((p) => p?.folio != null)?.folio ?? null
  const contents: Entry[] = $derived(
    units
      .filter((u) => u.kind !== 'cover')
      .map((u) => ({ id: u.id, label: u.label, view: book.viewOf[u.id], folio: folioOf(book.views[book.viewOf[u.id]]) })),
  )
  const labelOf = (v: number) => {
    const pages = book.views[v].filter((p): p is PageT => !!p)
    if (pages.some((p) => p.kind === 'contents')) return 'Contents'
    return units.find((u) => u.id === pages[0]?.unit)?.label ?? ''
  }
  const visible = $derived(new Set(book.views[current].flatMap((p) => (p ? [p.key] : []))))

  // The closed book sits centred on the desk; opening the cover slides it to the right.
  const shift = $derived(
    mode !== 'spread' ? 0 : turn?.leaf === 0 ? -0.5 * (1 - turn.progress) : current === 0 ? -0.5 : 0,
  )

  // ---- Turning -------------------------------------------------------------------------

  let frame = 0
  const gate = new WheelGate()
  let nudger: Nudger | null = null

  function stop() {
    cancelAnimationFrame(frame)
    turn = null
    drag = null
  }

  /** Animate the turning leaf to `to` (0 or 1, or a nudge's small lift). */
  function animate(t: Turn, to: number, ms: number, settle = true): Promise<void> {
    cancelAnimationFrame(frame)
    gate.hold(performance.now() + ms)
    return new Promise((resolve) => {
      const from = t.progress
      const start = performance.now()
      const tick = (now: number) => {
        const k = Math.min(1, (now - start) / ms)
        turn = { leaf: t.leaf, progress: from + (to - from) * easeOut(k) }
        if (k < 1) frame = requestAnimationFrame(tick)
        else {
          if (settle) {
            current = to >= 1 ? t.leaf + 1 : t.leaf
            turn = null
          }
          resolve()
        }
      }
      frame = requestAnimationFrame(tick)
    })
  }

  /** Turn one page forward or back. Resolves false when there's no page to turn to. */
  async function step(dir: 1 | -1, ms = 720): Promise<boolean> {
    if (turn || drag?.turn) return false
    const t = turnFor(current, views, dir)
    if (!t) return false
    nudger?.turned()
    if (still) {
      current += dir
      return true
    }
    await animate(t, dir === 1 ? 1 : 0, ms)
    return true
  }

  async function goTo(target: number) {
    target = Math.max(0, Math.min(views - 1, target))
    if (turn || drag?.turn || target === current) return
    nudger?.turned()
    if (still) {
      current = target
      return
    }
    const far = Math.abs(target - current) > 1
    const dir = target > current ? 1 : -1
    while (current !== target) if (!(await step(dir, far ? 240 : 720))) break
  }

  // ---- Pointer: drag a page, or tap near its outer edge ---------------------------------

  type Drag = { id: number; x0: number; y0: number; dir: 1 | -1; turn: Turn | null; p: number; t: number; v: number }
  let drag: Drag | null = null

  const span = () => {
    const w = bookEl?.getBoundingClientRect().width ?? 800
    return mode === 'spread' ? w * 0.8 : w * 0.85
  }

  function onpointerdown(e: PointerEvent) {
    if (e.button !== 0 || turn) return
    // Links and buttons can start a drag too (Contents fills most of a phone page); a drag
    // that turns swallows their click. Fields keep the pointer for themselves.
    if ((e.target as Element).closest('input, select, textarea, label')) return
    swallowClick = false
    drag = { id: e.pointerId, x0: e.clientX, y0: e.clientY, dir: 1, turn: null, p: 0, t: e.timeStamp, v: 0 }
    nudger?.input(performance.now())
  }

  function onpointermove(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.id) return
    const dx = e.clientX - drag.x0
    const dy = e.clientY - drag.y0
    if (!drag.turn) {
      if (Math.abs(dy) > 10 && Math.abs(dy) > Math.abs(dx)) return void (drag = null) // scrolling a page
      if (Math.abs(dx) < 8) return
      const dir = dx < 0 ? 1 : -1
      const t = turnFor(current, views, dir)
      if (!t) return void (drag = null)
      drag.dir = dir
      drag.turn = t
      swallowClick = true
      drag.p = t.progress
      bookEl?.setPointerCapture(e.pointerId)
    }
    const p = dragProgress(drag.x0, e.clientX, span(), drag.dir)
    const dt = Math.max(1, e.timeStamp - drag.t)
    drag.v = drag.v * 0.6 + ((p - drag.p) / dt) * 0.4
    drag.p = p
    drag.t = e.timeStamp
    turn = { leaf: drag.turn.leaf, progress: p }
  }

  function onpointerup(e: PointerEvent) {
    if (!drag || e.pointerId !== drag.id) return
    const d = drag
    drag = null
    if (!d.turn) return tap(e, d)
    const t = turn ?? d.turn
    const done = e.type === 'pointerup' && completes(t.progress, d.v, d.dir)
    const to = d.dir === 1 ? (done ? 1 : 0) : done ? 0 : 1
    if (done) nudger?.turned()
    if (still) {
      turn = null
      if (done) current += d.dir
      return
    }
    animate(t, to, 180 + 420 * Math.abs(to - t.progress))
  }

  // Set when a drag turns, cleared by the click that follows it (or the next press).
  let swallowClick = false
  function onclickcapture(e: MouseEvent) {
    if (!swallowClick) return
    swallowClick = false
    e.preventDefault()
    e.stopPropagation()
  }

  function tap(e: PointerEvent, d: Drag) {
    if ((e.target as Element).closest('a, button')) return
    if (!bookEl || e.type !== 'pointerup' || Math.hypot(e.clientX - d.x0, e.clientY - d.y0) > 8) return
    if (window.getSelection()?.toString()) return
    const r = bookEl.getBoundingClientRect()
    const x = e.clientX
    const pw = mode === 'spread' ? r.width / 2 : r.width
    if (x > r.right - pw * 0.22) step(1)
    else if (x < r.left + pw * (mode === 'spread' ? 0.22 : 0.15) && current > 0) step(-1)
  }

  // ---- Wheel and keys --------------------------------------------------------------------

  /** Whether a wheel scroll belongs to a page that can still scroll that way. */
  function scrollsInside(target: EventTarget | null, dy: number): boolean {
    for (let el = target as HTMLElement | null; el && el !== bookEl; el = el.parentElement) {
      if (el.scrollHeight <= el.clientHeight + 1) continue
      const y = getComputedStyle(el).overflowY
      if (y !== 'auto' && y !== 'scroll') continue
      if (dy > 0 && el.scrollTop + el.clientHeight < el.scrollHeight - 1) return true
      if (dy < 0 && el.scrollTop > 0) return true
    }
    return false
  }

  function onwheel(e: WheelEvent) {
    if (e.ctrlKey || (e.target as Element).closest?.('[role="menu"], [role="dialog"]')) return
    const d = Math.abs(e.deltaY) >= Math.abs(e.deltaX) ? e.deltaY : e.deltaX
    if (bookEl?.contains(e.target as Node) && scrollsInside(e.target, d)) return
    e.preventDefault()
    nudger?.input(performance.now())
    const dir = gate.push(e.deltaMode === 1 ? d * 16 : d, performance.now())
    if (dir) step(dir)
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return
    const t = e.target as HTMLElement
    if (t.closest('input, textarea, select, [contenteditable], [role="menu"], [role="dialog"]')) return
    nudger?.input(performance.now())
    let dir: 0 | 1 | -1 = 0
    if (e.key === 'ArrowRight' || e.key === 'PageDown' || (e.key === ' ' && !e.shiftKey)) dir = 1
    else if (e.key === 'ArrowLeft' || e.key === 'PageUp' || (e.key === ' ' && e.shiftKey)) dir = -1
    else if (e.key === 'Home' || e.key === 'End') {
      e.preventDefault()
      goTo(e.key === 'Home' ? 0 : views - 1)
      return
    }
    if (!dir || (e.key === ' ' && t.closest('a, button'))) return
    e.preventDefault()
    step(dir)
  }

  // ---- The idle nudge: lift the page's corner if the visitor does nothing ---------------

  async function nudge() {
    const t = turnFor(current, views, 1)
    if (!t) return
    await animate(t, 0.09, 520, false)
    if (turn?.leaf !== t.leaf || drag) return
    await animate({ leaf: t.leaf, progress: turn.progress }, 0, 640)
  }

  // ---- Opening at a chapter: /?read=terms, /#privacy -------------------------------------

  let opened = false
  $effect(() => {
    if (!mounted) return
    const want = route.url.searchParams.get('read') || route.url.hash.slice(1)
    untrack(() => {
      const view = want ? book.viewOf[want] : undefined
      if (view === undefined) return
      if (!opened) current = view
      else goTo(view)
    })
    opened = true
  })

  onMount(() => {
    mounted = true
    nudger = new Nudger(performance.now())
    const timer = setInterval(() => {
      const now = performance.now()
      if (!nudger || turn || drag || document.hidden || still) return
      if (nudger.due(now, current === views - 1)) {
        nudger.nudged(now)
        nudge()
      }
    }, 500)
    window.addEventListener('wheel', onwheel, { passive: false })
    return () => {
      clearInterval(timer)
      window.removeEventListener('wheel', onwheel)
      cancelAnimationFrame(frame)
    }
  })

  const lift = (i: number) => (turn?.leaf === i ? Math.sin(turn.progress * Math.PI) : 0)
  const prog = (i: number) => (turn?.leaf === i ? turn.progress : i < current ? 1 : 0)
  // Leaves out of sight are skipped when painting; the text stays in the page for search.
  const shown = (i: number) =>
    turn?.leaf === i || (mode === 'spread' ? i >= current - 1 && i <= current + 1 : i >= current && i <= current + 1)
  const persp = $derived(mode === 'spread' ? 2800 : 1900)
</script>

<svelte:window {onkeydown} />

<div class="pq">
  <InkDefs />
  <BookHeader entries={contents} onjump={goTo} />

  <main class="stage" class:ready={mounted}>
    <div
      class="book {mode}"
      bind:this={bookEl}
      style:transform="translateX(calc(var(--pw) * {shift}))"
      onpointerdown={onpointerdown}
      onpointermove={onpointermove}
      onpointerup={onpointerup}
      onpointercancel={onpointerup}
      onclickcapture={onclickcapture}
      role="presentation"
    >
      {#if mode === 'spread'}
        <div class="under left" class:has={current > 0 || turn?.leaf === 0}></div>
      {/if}
      <div class="under right" class:has={mode === 'spread' || current < views - 1} class:thin={current >= views - 2}></div>

      {#if book.base.left}
        <div class="base left"><Page page={book.base.left} side="left" {contents} onjump={goTo} /></div>
      {/if}
      {#if book.base.right}
        <div class="base right" inert={!visible.has(book.base.right.key)}>
          <Page page={book.base.right} side={mode === 'spread' ? 'right' : 'single'} {contents} onjump={goTo} />
        </div>
      {/if}

      {#if turn && mode === 'spread'}
        <div class="cast" style:opacity={lift(turn.leaf) * 0.55} class:to-left={turn.progress > 0.5}></div>
      {/if}

      {#each book.leaves as leaf, i (`${mode}-${i}`)}
        <div
          class="leaf"
          class:off={!shown(i)}
          style:transform="perspective({persp}px) rotateY({leafAngle(i, current, turn)}deg)"
          style:z-index={leafZ(i, current, book.leaves.length, turn)}
          style:--lift={lift(i)}
          style:--p={prog(i)}
        >
          <div class="face front" inert={!leaf.front || !visible.has(leaf.front.key)}>
            {#if leaf.front}
              <Page page={leaf.front} side={mode === 'spread' ? 'right' : 'single'} {contents} onjump={goTo} eager={i <= current + 2} />
            {/if}
            <div class="shade"></div>
          </div>
          <div class="face back" inert={!leaf.back || !visible.has(leaf.back.key)}>
            {#if leaf.back}
              <Page page={leaf.back} side="left" {contents} onjump={goTo} eager={i <= current + 2} />
            {:else}
              <div class="blank"></div>
            {/if}
            <div class="shade"></div>
          </div>
        </div>
      {/each}
    </div>
  </main>

  <footer class="counter">
    <button type="button" class="arrow" aria-label="Previous page" disabled={current === 0} onclick={() => step(-1)}>
      <ChevronLeft class="size-5" />
    </button>
    <p class="where" aria-live="polite">
      <span class="label">{labelOf(current)}</span>
      <span class="num">{current + 1} of {views}</span>
    </p>
    <button type="button" class="arrow" aria-label="Next page" disabled={current === views - 1} onclick={() => step(1)}>
      <ChevronRight class="size-5" />
    </button>
  </footer>
</div>

<noscript>
  <style>
    .pq { position: static !important; display: block !important; }
    .stage { overflow: visible !important; padding: 1rem 0; }
    .book { transform: none !important; width: var(--pw) !important; height: auto !important; margin: 0 auto; display: flex; flex-direction: column; gap: 1rem; }
    .leaf, .base, .face { position: relative !important; inset: auto !important; left: auto !important; width: var(--pw) !important; height: var(--ph) !important; transform: none !important; visibility: visible !important; }
    .leaf { height: auto !important; display: flex; flex-direction: column; gap: 1rem; }
    .blank, .shade, .under, .counter { display: none !important; }
  </style>
</noscript>

<style>
  .pq {
    --desk: #ebe3d5;
    --pg: #fbf8f3;
    --pg-ink: #1b1b20;
    --pg-muted: #5f5a54;
    --pg-pen: #1f4fcc;
    --grain: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='220' height='220'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.85' numOctaves='2' stitchTiles='stitch'/%3E%3CfeColorMatrix values='0 0 0 0 .35 0 0 0 0 .25 0 0 0 0 .15 0 0 0 .07 0'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E");
    --cloth: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='240' height='240'%3E%3Cfilter id='c'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.9 .06' numOctaves='2' seed='4' stitchTiles='stitch'/%3E%3CfeColorMatrix values='0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 .22 0'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23c)'/%3E%3C/svg%3E");
    --endpaper: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='96' height='96' viewBox='0 0 96 96'%3E%3Cg fill='%23ffffff' fill-opacity='.055'%3E%3Crect x='8' y='14' width='34' height='12' rx='3'/%3E%3Crect x='18' y='30' width='34' height='12' rx='3'/%3E%3Crect x='56' y='62' width='34' height='12' rx='3'/%3E%3Crect x='46' y='78' width='34' height='12' rx='3'/%3E%3C/g%3E%3C/svg%3E");
    position: fixed;
    inset: 0;
    display: grid;
    grid-template-rows: auto minmax(0, 1fr) auto;
    background: var(--desk);
    overflow: hidden;
  }
  :global(.dark) .pq { --desk: #0f1115; --pg: #ede6da; }

  .stage {
    --ph: calc(100dvh - 7.25rem);
    --pw: min(calc(100vw - 1.75rem), calc(var(--ph) * 0.78));
    position: relative;
    display: grid;
    place-items: center;
    min-height: 0;
    overflow: hidden;
    touch-action: pan-y pinch-zoom;
    user-select: none;
    -webkit-user-select: none;
  }
  @media (min-width: 960px) and (min-height: 620px) {
    .stage {
      --ph: min(calc(100dvh - 8.5rem), calc((100vw - 7rem) / 2 / 0.72), 54rem);
      --pw: calc(var(--ph) * 0.72);
    }
  }

  .book {
    position: relative;
    width: calc(var(--pw) * 2);
    height: var(--ph);
  }
  .book.single { width: var(--pw); }

  /* The paper block under the pages: its edge shows the pages still to read. */
  .under { position: absolute; top: 0; bottom: 0; border-radius: 3px; visibility: hidden; }
  .under.has { visibility: visible; }
  .under.left { left: 0; width: 50%; box-shadow: -2px 1px 0 -0.5px #e0d7c8, -4px 2px 0 -1px #d2c7b5, 0 18px 36px -18px rgb(60 40 20 / 0.45); }
  .under.right { right: 0; width: 50%; box-shadow: 2px 1px 0 -0.5px #e0d7c8, 4px 2px 0 -1px #d2c7b5, 0 18px 36px -18px rgb(60 40 20 / 0.45); }
  .under.right.thin { box-shadow: 1px 1px 0 -0.5px #e0d7c8, 0 18px 36px -18px rgb(60 40 20 / 0.45); }
  .single .under.right { width: 100%; }
  :global(.dark) .under { box-shadow: none !important; }

  .base { position: absolute; top: 0; width: 50%; height: 100%; }
  .base.left { left: 0; }
  .base.right { left: 50%; }
  .single .base.right { left: 0; width: 100%; }

  .leaf {
    position: absolute;
    top: 0;
    left: 50%;
    width: 50%;
    height: 100%;
    transform-origin: left center;
    transform-style: preserve-3d;
  }
  .single .leaf { left: 0; width: 100%; }
  .leaf.off { visibility: hidden; }
  .face {
    position: absolute;
    inset: 0;
    overflow: hidden;
    backface-visibility: hidden;
    -webkit-backface-visibility: hidden;
  }
  .face.front { border-radius: 0 3px 3px 0; }
  .face.back { transform: rotateY(180deg); border-radius: 3px 0 0 3px; }
  .single .face.front { border-radius: 2px 3px 3px 2px; }
  .blank { position: absolute; inset: 0; background-color: var(--pg); background-image: var(--grain); }

  /* Light and shadow across a turning page, so it reads as paper bending. */
  .shade { position: absolute; inset: 0; pointer-events: none; }
  .front .shade {
    background: linear-gradient(to right, rgb(40 25 10 / 0.3), rgb(40 25 10 / 0) 30%, rgb(255 255 255 / 0.14) 72%, rgb(40 25 10 / 0.12));
    opacity: calc(var(--lift) * 0.9 + var(--p) * 0.4);
  }
  .back .shade {
    background: linear-gradient(to left, rgb(40 25 10 / 0.3), rgb(40 25 10 / 0) 30%, rgb(255 255 255 / 0.14) 72%, rgb(40 25 10 / 0.12));
    opacity: calc(var(--lift) * 0.9 + (1 - var(--p)) * 0.4);
  }
  /* The shadow a turning page casts on the page beneath it. */
  .cast {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 50%;
    width: 50%;
    z-index: 900;
    pointer-events: none;
    background: linear-gradient(to right, rgb(40 25 10 / 0.35), rgb(40 25 10 / 0) 60%);
  }
  .cast.to-left { left: 0; background: linear-gradient(to left, rgb(40 25 10 / 0.35), rgb(40 25 10 / 0) 60%); }

  .counter {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    height: 3.5rem;
    padding-bottom: env(safe-area-inset-bottom);
    color: var(--foreground);
  }
  .arrow {
    display: grid;
    place-items: center;
    width: 2.75rem;
    height: 2.75rem;
    border-radius: 999px;
    color: inherit;
    transition: background-color 0.15s;
  }
  .arrow:hover:not(:disabled) { background: color-mix(in oklab, var(--foreground) 8%, transparent); }
  .arrow:disabled { opacity: 0.3; }
  .arrow:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
  .where {
    display: flex;
    align-items: baseline;
    justify-content: center;
    gap: 0.6rem;
    min-width: 13rem;
    margin: 0;
    font-size: 0.95rem;
  }
  .num { color: var(--muted-foreground); font-variant-numeric: tabular-nums; }
  @media (max-width: 420px) {
    .where { min-width: 0; flex-direction: column; align-items: center; gap: 0; line-height: 1.25; font-size: 0.875rem; }
  }
</style>
