<script lang="ts">
  // The photographed page as text to read, laid out like a page of an ebook (running head,
  // headings, quotations, italics, footnote markers) and highlighted like an e-reader: long-press
  // (or tap) a word to select it, then drag the two marks at the selection's ends; the selection snaps to
  // whole words. A toolbar over the selection highlights or copies it. Tapping a highlight
  // selects it again, so its marks can adjust it. The toolbar's arrow carries the passage on to
  // the next page; that page opens with its start selected (`carrying`), and stays so until the
  // reader finishes the passage, carries it on again, or stops.
  import { onDestroy, tick, untrack } from 'svelte'
  import ArrowRight from '@lucide/svelte/icons/arrow-right'
  import Highlighter from '@lucide/svelte/icons/highlighter'
  import Copy from '@lucide/svelte/icons/copy'
  import Check from '@lucide/svelte/icons/check'
  import Trash from '@lucide/svelte/icons/trash-2'
  import X from '@lucide/svelte/icons/x'
  import { docTokens, rangeText, type Block, type PageDoc, type Piece } from '$lib/capture/doc'
  import { bodyStart, firstSentenceEnd, nearestBox } from '$lib/capture/text'
  import type { Box, Passage } from '$lib/capture/types'
  import { highlightBg } from '$lib/highlightColor'
  import { cn } from '$lib/utils'

  let {
    doc,
    passages,
    onhighlight,
    onupdate,
    onremove,
    carrying = false,
    onnext,
    onfinish,
    onstop,
    onactive,
  }: {
    doc: PageDoc
    passages: Passage[]
    onhighlight: (start: number, end: number) => void
    onupdate: (id: string, start: number, end: number) => void
    onremove: (id: string) => void
    /** The page carries on a passage from the one before: the selection is its part here. */
    carrying?: boolean
    /** The selection carries on to the next page (`id` when it's an existing highlight). */
    onnext: (start: number, end: number, id: string | null) => void
    /** The carried passage ends here. */
    onfinish: (start: number, end: number) => void
    onstop: () => void
    /** A mark or a long-press is being dragged (search gets out of the way). */
    onactive?: (active: boolean) => void
  } = $props()

  /** The words of each block, numbered across the page; highlights are ranges of them. */
  const blocks = $derived(docTokens(doc))
  const flat = $derived(blocks.flat())

  /** The selection, in tokens (inclusive). `id` when it's an existing highlight being adjusted. */
  type Sel = { a: number; b: number; id: string | null }
  let sel = $state<Sel | null>(null)
  let dragging = $state(false)
  let copied = $state(false)

  $effect(() => onactive?.(dragging))

  /**
   * Selects words a to b, with marks and toolbar, and scrolls the first into view, a third of the
   * way down what's visible (above the keyboard, if it's open). Search uses this.
   */
  export function selectWords(a: number, b: number) {
    if (!flat.length) return
    a = Math.max(0, Math.min(flat.length - 1, a))
    b = Math.max(a, Math.min(flat.length - 1, b))
    // A carried passage runs up to what's searched for.
    sel = { a: carrying && sel ? Math.min(sel.a, a) : a, b, id: null }
    copied = false
    tick().then(() => {
      const el = spanOf(a)
      if (!el) return
      const vv = window.visualViewport
      const r = el.getBoundingClientRect()
      const want = (vv?.offsetTop ?? 0) + (vv?.height ?? window.innerHeight) * 0.3
      window.scrollBy({ top: r.top - want, behavior: 'smooth' })
    })
  }

  // A new page clears the selection, or starts it when a passage carries on here.
  $effect(() => {
    void doc
    const start = carrying
    untrack(() => {
      sel = start && flat.length ? { a: bodyStart(doc, flat), b: firstSentenceEnd(doc, flat), id: null } : null
    })
  })

  const highlightAt = (k: number) => passages.find((p) => k >= p.start && k <= p.end)
  const inSel = (k: number) => !!sel && k >= sel.a && k <= sel.b
  /** The highlight's colour behind token k. */
  const hlBg = (k: number) => {
    const p = highlightAt(k)
    return p && highlightBg(p.color)
  }
  /** Paint the space after token k too, when the run carries on past it. */
  const selSpace = (k: number) => !!sel && k >= sel.a && k < sel.b
  const hlSpace = (k: number) => {
    const p = highlightAt(k)
    return p && k + 1 <= p.end && highlightBg(p.color)
  }

  function select(next: Sel) {
    sel = next
    copied = false
    if (next.id) onupdate(next.id, next.a, next.b)
  }

  // --- measuring, for the marks and the toolbar ---
  let root = $state<HTMLDivElement | null>(null)
  type Rect = { x: number; y: number; w: number; h: number }
  let ends = $state<{ a: Rect; b: Rect } | null>(null)

  const spanOf = (k: number) => root?.querySelector<HTMLElement>(`[data-k="${k}"]`) ?? null
  function rectOf(k: number): Rect | null {
    const el = spanOf(k)
    if (!el || !root) return null
    const r = el.getBoundingClientRect()
    const o = root.getBoundingClientRect()
    return { x: r.left - o.left, y: r.top - o.top, w: r.width, h: r.height }
  }
  async function measure() {
    await tick()
    if (!sel) return (ends = null)
    const a = rectOf(sel.a)
    const b = rectOf(sel.b)
    ends = a && b ? { a, b } : null
  }
  $effect(() => {
    void sel
    void flat
    measure()
  })
  $effect(() => {
    if (!root) return
    const ro = new ResizeObserver(() => measure())
    ro.observe(root)
    return () => ro.disconnect()
  })

  /** The token nearest a point on screen. */
  function tokenAtPoint(x: number, y: number): number | null {
    if (!root) return null
    const boxes: Box[] = []
    root.querySelectorAll<HTMLElement>('[data-k]').forEach((el) => {
      const r = el.getBoundingClientRect()
      boxes[Number(el.dataset.k)] = { x0: r.left, y0: r.top, x1: r.right, y1: r.bottom }
    })
    return nearestBox(boxes, x, y)?.i ?? null
  }
  const tokenAtTarget = (t: EventTarget | null): number | null => {
    const el = (t as Element | null)?.closest?.('[data-k]') as HTMLElement | null
    return el ? Number(el.dataset.k) : null
  }

  // --- the marks ---
  let markDrag: { which: 'a' | 'b'; pointer: number; dx: number; dy: number; x: number; y: number } | null = null

  function moveMark(which: 'a' | 'b', k: number) {
    if (!sel) return
    let { a, b } = sel
    if (which === 'a') {
      if (k <= b) a = k
      else [a, b, which] = [b, k, 'b']
    } else {
      if (k >= a) b = k
      else [a, b, which] = [k, a, 'a']
    }
    if (markDrag) markDrag.which = which
    if (a !== sel.a || b !== sel.b) select({ ...sel, a, b })
  }

  function markDown(e: PointerEvent, which: 'a' | 'b') {
    if (!sel || !ends || !root) return
    e.preventDefault()
    e.stopPropagation()
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    // Aim where the mark points (the middle of its word's edge), not under the finger.
    const o = root.getBoundingClientRect()
    const r = which === 'a' ? ends.a : ends.b
    const cx = o.left + (which === 'a' ? r.x : r.x + r.w)
    const cy = o.top + r.y + r.h / 2
    markDrag = { which, pointer: e.pointerId, dx: cx - e.clientX, dy: cy - e.clientY, x: e.clientX, y: e.clientY }
    dragging = true
    startScroll()
  }
  function markMove(e: PointerEvent) {
    if (!markDrag || e.pointerId !== markDrag.pointer) return
    markDrag.x = e.clientX
    markDrag.y = e.clientY
    aimMark()
  }
  function aimMark() {
    if (!markDrag) return
    const k = tokenAtPoint(markDrag.x + markDrag.dx, markDrag.y + markDrag.dy)
    if (k !== null) moveMark(markDrag.which, k)
  }
  function markUp(e: PointerEvent) {
    if (!markDrag || e.pointerId !== markDrag.pointer) return
    markDrag = null
    dragging = false
  }
  function markKey(e: KeyboardEvent, which: 'a' | 'b') {
    if (!sel) return
    const cur = which === 'a' ? sel.a : sel.b
    const step = e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : 0
    if (!step) return
    e.preventDefault()
    moveMark(which, Math.max(0, Math.min(flat.length - 1, cur + step)))
  }

  // While a mark (or a long-press selection) is dragged near the top or bottom of the screen,
  // the page scrolls.
  let scrollFrame = 0
  function startScroll() {
    cancelAnimationFrame(scrollFrame)
    const loop = () => {
      const y = markDrag?.y ?? press?.y
      if (!dragging || y === undefined) return
      const top = 90
      const bottom = window.innerHeight - 130 // above the bottom bar
      const speed = y < top ? -(top - y) / 4 : y > bottom ? (y - bottom) / 4 : 0
      if (speed) {
        window.scrollBy(0, Math.max(-24, Math.min(24, speed)))
        if (markDrag) aimMark()
        else extendPress()
      }
      scrollFrame = requestAnimationFrame(loop)
    }
    scrollFrame = requestAnimationFrame(loop)
  }
  onDestroy(() => cancelAnimationFrame(scrollFrame))

  // --- pressing on the text ---
  // Touch: a long-press selects a word, and sliding on extends it; a quick tap selects a word
  // or a highlight. Mouse: press and drag selects; a click selects a word or a highlight.
  let press: {
    pointer: number
    mouse: boolean
    x0: number
    y0: number
    x: number
    y: number
    k: number | null
    anchor: number | null
    held: boolean
    moved: boolean
  } | null = null
  let holdTimer: ReturnType<typeof setTimeout> | undefined

  function down(e: PointerEvent) {
    if (e.button !== 0 || !e.isPrimary) return
    const k = tokenAtTarget(e.target)
    const mouse = e.pointerType === 'mouse'
    press = { pointer: e.pointerId, mouse, x0: e.clientX, y0: e.clientY, x: e.clientX, y: e.clientY, k, anchor: null, held: false, moved: false }
    clearTimeout(holdTimer)
    if (mouse) {
      if (k !== null) {
        e.preventDefault()
        root?.setPointerCapture(e.pointerId)
      }
      return
    }
    holdTimer = setTimeout(() => {
      if (!press || press.moved || press.k === null) return
      press.held = true
      press.anchor = press.k
      select({ a: press.k, b: press.k, id: null })
      navigator.vibrate?.(8)
      dragging = true
      startScroll()
    }, 400)
  }

  function move(e: PointerEvent) {
    if (!press || e.pointerId !== press.pointer) return
    press.x = e.clientX
    press.y = e.clientY
    const far = Math.hypot(e.clientX - press.x0, e.clientY - press.y0) > 8
    if (press.mouse) {
      if (press.k === null) return
      if (press.anchor === null && far) {
        press.anchor = press.k
        dragging = true
        startScroll()
      }
      if (press.anchor !== null) extendPress()
      return
    }
    if (!press.held && far) {
      press.moved = true // a scroll
      clearTimeout(holdTimer)
    }
  }

  /** Touch, after a long-press: slide to extend. Runs in a non-passive listener so the page
   * doesn't scroll instead. */
  function touchMove(e: TouchEvent) {
    if (!press?.held) return
    e.preventDefault()
    const t = e.touches[0]
    if (!t) return
    press.x = t.clientX
    press.y = t.clientY
    extendPress()
  }

  function extendPress() {
    if (!press || press.anchor === null) return
    // Aim a little above a finger, so the word stays visible.
    const k = tokenAtPoint(press.x, press.y - (press.mouse ? 0 : 24))
    if (k === null) return
    const a = Math.min(press.anchor, k)
    const b = Math.max(press.anchor, k)
    if (!sel || sel.a !== a || sel.b !== b || sel.id) select({ a, b, id: null })
  }

  function up(e: PointerEvent) {
    if (!press || e.pointerId !== press.pointer) return
    clearTimeout(holdTimer)
    const p = press
    press = null
    dragging = !!markDrag
    if (p.held || p.anchor !== null) return
    if (p.moved) return
    tap(p.k)
  }

  function cancel() {
    clearTimeout(holdTimer)
    if (press?.held) return // the touch listener carries on
    press = null
    dragging = !!markDrag
  }

  function tap(k: number | null) {
    if (carrying && sel) {
      // The tapped word is the passage's end (or its start, when it's above it).
      if (k !== null) select({ ...sel, ...(k < sel.a ? { a: k } : { b: k }) })
      return
    }
    const hl = k === null ? undefined : highlightAt(k)
    if (hl) {
      if (sel?.id === hl.id) sel = null
      else select({ a: hl.start, b: hl.end, id: hl.id })
      return
    }
    if (sel) {
      sel = null // a tap away dismisses the selection
      return
    }
    if (k !== null) select({ a: k, b: k, id: null })
  }

  $effect(() => {
    if (!root) return
    const el = root
    const end = (e: TouchEvent) => {
      if (!press?.held) return
      e.preventDefault()
      press = null
      dragging = !!markDrag
    }
    el.addEventListener('touchmove', touchMove, { passive: false })
    el.addEventListener('touchend', end)
    el.addEventListener('touchcancel', end)
    return () => {
      el.removeEventListener('touchmove', touchMove)
      el.removeEventListener('touchend', end)
      el.removeEventListener('touchcancel', end)
    }
  })

  // --- the toolbar ---
  function highlight() {
    if (!sel) return
    onhighlight(sel.a, sel.b)
    sel = null
  }
  function next() {
    if (!sel) return
    const { a, b, id } = sel
    sel = null
    onnext(a, b, id)
  }
  async function copy() {
    if (!sel) return
    const p = sel.id ? passages.find((q) => q.id === sel!.id) : null
    try {
      await navigator.clipboard.writeText(p ? p.text : rangeText(flat, sel.a, sel.b))
      copied = true
    } catch {
      // Clipboard blocked: nothing to do.
    }
  }
  function remove() {
    if (sel?.id) onremove(sel.id)
    sel = null
  }

  const TOOLBAR_H = 44
  const toolbarTop = $derived.by(() => {
    if (!ends || !root) return 0
    const above = ends.a.y - TOOLBAR_H - 14
    // Keep it on screen: below the end mark when the top is scrolled away.
    const o = root.getBoundingClientRect().top
    return o + above < 70 ? ends.b.y + ends.b.h + 36 : above
  })
  let toolbarW = $state(0)
  /** Over the selection, kept within the text; in the middle when it's wider than that. */
  const toolbarLeft = $derived.by(() => {
    const half = toolbarW / 2
    if (toolbarCentre === null || !root || toolbarW > root.clientWidth) return '50%'
    return `${Math.max(half, Math.min(root.clientWidth - half, toolbarCentre))}px`
  })
  const toolbarCentre = $derived(ends ? (ends.a.y === ends.b.y ? (ends.a.x + ends.b.x + ends.b.w) / 2 : null) : null)

  // --- the page's look ---
  const plain = (p: Piece) => !p.italic && !p.bold && !p.smallCaps
  const pieceClass = (p: Piece) => cn(p.italic && 'italic', p.bold && 'font-semibold', p.smallCaps && '[font-variant-caps:small-caps]')

  /** Ebook spacing: indented paragraphs run on with no gap; everything else is set apart. */
  function blockClass(b: Block, prev: Block | undefined, i: number): string {
    const runOn = b.kind === 'paragraph' && b.indent && prev?.kind === 'paragraph'
    return cn(
      i > 0 && !runOn && 'mt-4',
      b.indent && (b.kind === 'paragraph' || b.kind === 'footnote') && 'indent-[1.5em]',
      b.align === 'center' && 'text-center',
      b.kind === 'heading' && 'text-[1.15em] font-semibold',
      b.kind === 'quote' && 'mx-5 text-[0.94em]',
      b.kind === 'verse' && 'mx-5',
      b.kind === 'list' && 'pl-5',
      b.kind === 'footnote' && 'text-[0.8em] leading-normal',
      b.kind === 'footnote' && prev?.kind !== 'footnote' && 'mt-6 border-t pt-3',
    )
  }

  function keydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && sel && !carrying) sel = null
  }
</script>

<svelte:window onkeydown={keydown} />

{#snippet nextPage()}
  <button type="button" class="flex h-9 items-center gap-1.5 rounded-full px-3 hover:bg-muted" title="Continues on the next page" onclick={next}>
    Next page <ArrowRight class="size-4" />
  </button>
{/snippet}

{#snippet copyButton()}
  <button type="button" class="grid size-9 place-items-center rounded-full hover:bg-muted" aria-label={copied ? 'Copied' : 'Copy'} title="Copy" onclick={copy}>
    {#if copied}<Check class="size-4" />{:else}<Copy class="size-4" />{/if}
  </button>
{/snippet}

<div
  bind:this={root}
  class="relative font-serif text-[1.18rem] leading-[1.75] select-none [-webkit-touch-callout:none] [-webkit-user-select:none]"
  role="document"
  aria-label="The page's text. Long-press a word to start a highlight."
  onpointerdown={down}
  onpointermove={(e) => (markDrag ? markMove(e) : move(e))}
  onpointerup={(e) => (markDrag ? markUp(e) : up(e))}
  onpointercancel={(e) => (markDrag ? markUp(e) : cancel())}
  oncontextmenu={(e) => e.preventDefault()}
>
  {#if doc.runningHead}
    <p class="mb-5 text-center text-[0.8em] tracking-wide text-muted-foreground [font-variant-caps:small-caps]" data-testid="running-head">{doc.runningHead}</p>
  {/if}

  {#each blocks as words, bi (bi)}
    {@const block = doc.blocks[bi]}
    <p class={blockClass(block, doc.blocks[bi - 1], bi)} data-kind={block.kind}>
      {#each words as t, j (t.k)}
        {#if t.br}<br />{:else if j > 0}<span class={cn('py-[0.08em]', hlSpace(t.k - 1), selSpace(t.k - 1) && 'bg-pen/25')}>{' '}</span>{/if}<span
          data-k={t.k}
          data-word={t.text}
          class={cn('py-[0.08em]', hlBg(t.k), inSel(t.k) && 'bg-pen/25')}
          >{#each t.pieces as piece, pi (pi)}{#if piece.sup}<sup class="text-[0.65em] text-muted-foreground">{piece.text}</sup>{:else if plain(piece)}{piece.text}{:else}<span class={pieceClass(piece)}>{piece.text}</span>{/if}{/each}</span
        >
      {/each}
    </p>
  {/each}

  {#if doc.pageNumber}
    <p class="mt-5 text-center text-[0.8em] text-muted-foreground" data-testid="page-number">{doc.pageNumber}</p>
  {/if}

  {#if sel && ends}
    <!-- Carets at the selection's two ends -->
    <span class="pointer-events-none absolute w-0.5 rounded bg-pen" style:left="{ends.a.x - 1}px" style:top="{ends.a.y}px" style:height="{ends.a.h}px"></span>
    <span class="pointer-events-none absolute w-0.5 rounded bg-pen" style:left="{ends.b.x + ends.b.w - 1}px" style:top="{ends.b.y}px" style:height="{ends.b.h}px"></span>

    <!-- The two marks: teardrops under the carets, with a finger-sized grab area -->
    {#each [{ which: 'a' as const, x: ends.a.x, y: ends.a.y + ends.a.h, k: sel.a }, { which: 'b' as const, x: ends.b.x + ends.b.w, y: ends.b.y + ends.b.h, k: sel.b }] as m (m.which)}
      <button
        type="button"
        class="absolute size-11 cursor-grab touch-none rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ring"
        style:left="{m.which === 'a' ? m.x - 34 : m.x - 10}px"
        style:top="{m.y - 6}px"
        role="slider"
        aria-label={m.which === 'a' ? 'Start of the selection' : 'End of the selection'}
        aria-valuemin={0}
        aria-valuemax={flat.length - 1}
        aria-valuenow={m.k}
        aria-valuetext={flat[m.k]?.text}
        onpointerdown={(e) => markDown(e, m.which)}
        onkeydown={(e) => markKey(e, m.which)}
      >
        <span
          class="absolute top-1.5 size-[22px] bg-pen shadow-sm"
          style:left="{m.which === 'a' ? 12 : 10}px"
          style:border-radius={m.which === 'a' ? '50% 0 50% 50%' : '0 50% 50% 50%'}
        ></span>
      </button>
    {/each}

    {#if !dragging}
      <div
        bind:offsetWidth={toolbarW}
        class="absolute z-10 flex w-max -translate-x-1/2 items-center gap-0.5 rounded-full border bg-popover p-1 font-sans text-sm shadow-lg"
        style:top="{toolbarTop}px"
        style:left={toolbarLeft}
        role="toolbar"
        aria-label="Selection"
        tabindex="-1"
        onpointerdown={(e) => e.stopPropagation()}
      >
        {#if carrying}
          <button type="button" class="flex h-9 items-center gap-1.5 rounded-full bg-primary px-3.5 font-medium text-primary-foreground" onclick={() => sel && onfinish(sel.a, sel.b)}>
            <Check class="size-4" /> Finish
          </button>
          {@render nextPage()}
          <button type="button" class="grid size-9 place-items-center rounded-full hover:bg-muted" aria-label="Stop continuing" title="Stop continuing" onclick={onstop}>
            <X class="size-4" />
          </button>
        {:else if sel.id}
          {@render copyButton()}
          <button type="button" class="grid size-9 place-items-center rounded-full text-destructive hover:bg-muted" aria-label="Remove" title="Remove" onclick={remove}>
            <Trash class="size-4" />
          </button>
          {@render nextPage()}
          <button type="button" class="flex h-9 items-center rounded-full px-3 hover:bg-muted" onclick={() => (sel = null)}>Done</button>
        {:else}
          <button type="button" class="flex h-9 items-center gap-1.5 rounded-full bg-primary px-3.5 font-medium text-primary-foreground" onclick={highlight}>
            <Highlighter class="size-4" /> Highlight
          </button>
          {@render nextPage()}
          {@render copyButton()}
          <button type="button" class="grid size-9 place-items-center rounded-full hover:bg-muted" aria-label="Cancel selection" onclick={() => (sel = null)}>
            <X class="size-4" />
          </button>
        {/if}
      </div>
    {/if}
  {/if}
</div>
