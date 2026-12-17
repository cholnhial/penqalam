<script lang="ts">
  // A photographed page with its text laid over it. Drag across the words to select a passage,
  // like selecting text with a cursor; the selection snaps to whole words. A selected passage
  // has two handles to adjust where it starts and ends. One finger selects; two fingers pan
  // and pinch.
  import type { Box, Passage, Word } from '$lib/capture/types'
  import { onDestroy } from 'svelte'
  import { nearestWord } from '$lib/capture/text'

  let {
    src,
    width,
    height,
    words,
    passages,
    showAll = false,
    selectedId = null,
    onselect,
    oncreate,
    onhandle,
  }: {
    src: string
    width: number
    height: number
    words: Word[]
    passages: Passage[]
    showAll?: boolean
    selectedId?: string | null
    onselect?: (id: string | null) => void
    oncreate?: (start: number, end: number) => void
    onhandle?: (id: string, which: 'start' | 'end', word: number) => void
  } = $props()

  let svg = $state<SVGSVGElement | null>(null)
  let shownWidth = $state(1)
  /** Image pixels per screen pixel, so strokes and handles keep their size when zoomed. */
  const px = $derived(width / Math.max(1, shownWidth))

  /** One rectangle per line a run of words covers. */
  function lineBoxes(start: number, end: number): Box[] {
    const byLine = new Map<number, Box>()
    for (let i = start; i <= end; i++) {
      const w = words[i]
      if (!w) continue
      const b = byLine.get(w.line)
      byLine.set(
        w.line,
        b
          ? { x0: Math.min(b.x0, w.box.x0), y0: Math.min(b.y0, w.box.y0), x1: Math.max(b.x1, w.box.x1), y1: Math.max(b.y1, w.box.y1) }
          : { ...w.box },
      )
    }
    return [...byLine.values()]
  }

  const selected = $derived(passages.find((p) => p.id === selectedId) ?? null)

  function toImage(e: PointerEvent): { x: number; y: number } | null {
    const m = svg?.getScreenCTM()
    if (!svg || !m) return null
    const pt = svg.createSVGPoint()
    pt.x = e.clientX
    pt.y = e.clientY
    const p = pt.matrixTransform(m.inverse())
    return { x: p.x, y: p.y }
  }

  // Aim a little above a finger, so the word being picked isn't hidden under it.
  const lift = (e: PointerEvent) => (e.pointerType === 'touch' ? 28 * px : 0)

  // --- selecting by dragging ---
  let drag = $state<{ anchor: number; current: number; moved: boolean; pointer: number; x: number; y: number } | null>(null)
  let handleDrag: { id: string; which: 'start' | 'end'; pointer: number } | null = null

  function down(e: PointerEvent) {
    if (e.button !== 0 || !e.isPrimary || handleDrag) return
    const p = toImage(e)
    if (!p) return
    const hit = nearestWord(words, p.x, p.y)
    // Only start on (or right next to) a word; elsewhere, a tap clears the selection.
    if (!hit || hit.distance > 30 * px) {
      onselect?.(null)
      return
    }
    e.preventDefault()
    svg?.setPointerCapture(e.pointerId)
    drag = { anchor: hit.i, current: hit.i, moved: false, pointer: e.pointerId, x: e.clientX, y: e.clientY }
  }

  function move(e: PointerEvent) {
    if (handleDrag && e.pointerId === handleDrag.pointer) {
      const p = toImage(e)
      const hit = p && nearestWord(words, p.x, p.y - lift(e))
      if (hit) onhandle?.(handleDrag.id, handleDrag.which, hit.i)
      return
    }
    if (!drag || e.pointerId !== drag.pointer) return
    if (!drag.moved && Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 6) return
    const p = toImage(e)
    const hit = p && nearestWord(words, p.x, p.y - lift(e))
    if (hit) drag = { ...drag, current: hit.i, moved: true }
  }

  function up(e: PointerEvent) {
    if (handleDrag && e.pointerId === handleDrag.pointer) {
      endHandleDrag()
      return
    }
    if (!drag || e.pointerId !== drag.pointer) return
    const { anchor, current, moved } = drag
    drag = null
    if (!moved) {
      // A tap: on a passage, select it; on any other word, select that word to start with.
      const inside = passages.find((q) => anchor >= q.start && anchor <= q.end)
      if (inside) onselect?.(inside.id === selectedId ? null : inside.id)
      else oncreate?.(anchor, anchor)
      return
    }
    oncreate?.(Math.min(anchor, current), Math.max(anchor, current))
  }

  function cancel() {
    drag = null
    if (handleDrag) endHandleDrag()
  }

  // While a handle moves, the passage's text below the photo grows and shrinks. If the page got
  // shorter, the browser would scroll and the photo would jump under the finger, so the page
  // keeps its height until the handle is let go.
  let heldHeight: string | null = null
  function holdPageHeight() {
    if (heldHeight !== null) return
    const body = document.body
    heldHeight = body.style.minHeight
    body.style.minHeight = `${document.documentElement.scrollHeight}px`
  }
  function endHandleDrag() {
    handleDrag = null
    if (heldHeight !== null) document.body.style.minHeight = heldHeight
    heldHeight = null
  }
  onDestroy(endHandleDrag)

  function handleDown(e: PointerEvent, id: string, which: 'start' | 'end') {
    e.preventDefault()
    e.stopPropagation()
    svg?.setPointerCapture(e.pointerId)
    handleDrag = { id, which, pointer: e.pointerId }
    holdPageHeight()
  }
</script>

<div class="relative w-full select-none" bind:clientWidth={shownWidth}>
  <img {src} alt="The photographed page" class="block h-auto w-full" draggable="false" />
  <svg
    bind:this={svg}
    viewBox="0 0 {width} {height}"
    class="absolute inset-0 size-full cursor-text [touch-action:pinch-zoom]"
    role="application"
    aria-label="Page text. Drag across words to select a passage."
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onpointercancel={cancel}
  >
    <!-- Every word OCR found (outlined when "Show all text" is on; low confidence in red) -->
    {#each words as w (w.i)}
      <rect
        x={w.box.x0 - 2 * px}
        y={w.box.y0 - 2 * px}
        width={w.box.x1 - w.box.x0 + 4 * px}
        height={w.box.y1 - w.box.y0 + 4 * px}
        fill="none"
        stroke={showAll ? (w.conf < 60 ? 'var(--qalam)' : 'var(--ink-muted)') : 'none'}
        stroke-width={1 * px}
        stroke-opacity="0.8"
        data-word={w.text}
        pointer-events="none"
      />
    {/each}

    <!-- Selected passages -->
    {#each passages as p (p.id)}
      {@const on = p.id === selectedId}
      {#each lineBoxes(p.start, p.end) as b, k (k)}
        <rect
          x={b.x0 - 4 * px}
          y={b.y0 - 3 * px}
          width={b.x1 - b.x0 + 8 * px}
          height={b.y1 - b.y0 + 6 * px}
          rx={4 * px}
          fill="var(--pen)"
          fill-opacity={on ? 0.28 : 0.16}
          stroke="var(--pen)"
          stroke-width={(on ? 2.5 : 1.5) * px}
          pointer-events="none"
        />
      {/each}
    {/each}

    <!-- The selection being dragged out -->
    {#if drag?.moved}
      {#each lineBoxes(Math.min(drag.anchor, drag.current), Math.max(drag.anchor, drag.current)) as b, k (k)}
        <rect
          x={b.x0 - 4 * px}
          y={b.y0 - 3 * px}
          width={b.x1 - b.x0 + 8 * px}
          height={b.y1 - b.y0 + 6 * px}
          rx={4 * px}
          fill="var(--pen)"
          fill-opacity="0.22"
          stroke="var(--pen)"
          stroke-width={2 * px}
          stroke-dasharray="{6 * px} {4 * px}"
          pointer-events="none"
        />
      {/each}
    {/if}

    <!-- Handles on the selected passage -->
    {#if selected && words[selected.start] && words[selected.end]}
      {@const a = words[selected.start].box}
      {@const z = words[selected.end].box}
      {#each [{ which: 'start' as const, x: a.x0 - 4 * px, y0: a.y0 - 3 * px, y1: a.y1 + 3 * px, knob: a.y0 - 3 * px }, { which: 'end' as const, x: z.x1 + 4 * px, y0: z.y0 - 3 * px, y1: z.y1 + 3 * px, knob: z.y1 + 3 * px }] as h (h.which)}
        <line x1={h.x} x2={h.x} y1={h.y0} y2={h.y1} stroke="var(--pen)" stroke-width={3 * px} pointer-events="none" />
        <circle
          cx={h.x}
          cy={h.knob}
          r={9 * px}
          fill="var(--pen)"
          stroke="white"
          stroke-width={2 * px}
          class="cursor-grab"
          role="slider"
          tabindex="0"
          aria-label={h.which === 'start' ? 'Start of the passage' : 'End of the passage'}
          aria-valuenow={h.which === 'start' ? selected.start : selected.end}
          onpointerdown={(e) => handleDown(e, selected.id, h.which)}
          onkeydown={(e) => {
            const cur = h.which === 'start' ? selected.start : selected.end
            if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') onhandle?.(selected.id, h.which, Math.max(0, cur - 1))
            if (e.key === 'ArrowRight' || e.key === 'ArrowDown') onhandle?.(selected.id, h.which, Math.min(words.length - 1, cur + 1))
          }}
        />
        <!-- A bigger invisible grab area for fingers -->
        <circle
          cx={h.x}
          cy={h.knob}
          r={22 * px}
          fill="transparent"
          class="cursor-grab"
          role="presentation"
          onpointerdown={(e) => handleDown(e, selected.id, h.which)}
        />
      {/each}
    {/if}
  </svg>
</div>
