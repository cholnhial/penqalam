<script lang="ts" module>
  import type { Colour } from '$lib/capture/types'

  /** Highlighter colours as drawn on screen (outline and tint). */
  export const COLOURS: Record<Colour, string> = {
    yellow: '#E8B500',
    green: '#2FA05A',
    blue: '#2F7BEA',
    pink: '#E0559A',
    orange: '#EE7A1B',
  }
</script>

<script lang="ts">
  // A photographed page with what Capture found drawn over it: passages outlined in their colour,
  // every word a tap target, and drag handles on the selected passage that snap to words.
  import type { Box, Passage, Word } from '$lib/capture/types'

  let {
    src,
    width,
    height,
    words,
    passages,
    showAll = false,
    selectedId = null,
    pendingStart = null,
    onwordtap,
    onhandle,
  }: {
    src: string
    width: number
    height: number
    words: Word[]
    passages: Passage[]
    showAll?: boolean
    selectedId?: string | null
    pendingStart?: number | null
    onwordtap?: (i: number) => void
    onhandle?: (id: string, which: 'start' | 'end', word: number) => void
  } = $props()

  let svg = $state<SVGSVGElement | null>(null)
  let shownWidth = $state(1)
  /** Image pixels per screen pixel, so strokes and handles keep their size when zoomed. */
  const px = $derived(width / Math.max(1, shownWidth))

  const colourOf = (p: Passage) => (p.kind === 'highlight' && p.colour ? COLOURS[p.colour] : 'var(--pen)')

  /** One rectangle per line the passage covers. */
  function lineBoxes(p: Passage): Box[] {
    const byLine = new Map<number, Box>()
    for (let i = p.start; i <= p.end; i++) {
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

  // --- dragging a handle ---
  let dragging: { id: string; which: 'start' | 'end' } | null = null

  function toImage(e: PointerEvent): { x: number; y: number } | null {
    const m = svg?.getScreenCTM()
    if (!svg || !m) return null
    const pt = svg.createSVGPoint()
    pt.x = e.clientX
    pt.y = e.clientY
    const p = pt.matrixTransform(m.inverse())
    return { x: p.x, y: p.y }
  }

  /** The word nearest a point, preferring words on the same line. */
  function nearestWord(x: number, y: number): number | null {
    let best: number | null = null
    let bestD = Infinity
    for (const w of words) {
      const dx = x < w.box.x0 ? w.box.x0 - x : x > w.box.x1 ? x - w.box.x1 : 0
      const dy = y < w.box.y0 ? w.box.y0 - y : y > w.box.y1 ? y - w.box.y1 : 0
      const d = dx + dy * 4
      if (d < bestD) {
        bestD = d
        best = w.i
      }
    }
    return best
  }

  function down(e: PointerEvent, id: string, which: 'start' | 'end') {
    e.preventDefault()
    e.stopPropagation()
    ;(e.currentTarget as Element).setPointerCapture(e.pointerId)
    dragging = { id, which }
  }
  function move(e: PointerEvent) {
    if (!dragging) return
    const p = toImage(e)
    if (!p) return
    // Aim a little above the finger, so the word being picked isn't hidden under it.
    const i = nearestWord(p.x, p.y - (e.pointerType === 'touch' ? 24 * px : 0))
    if (i !== null) onhandle?.(dragging.id, dragging.which, i)
  }
  function up() {
    dragging = null
  }
</script>

<div class="relative w-full select-none" bind:clientWidth={shownWidth}>
  <img {src} alt="The photographed page" class="block h-auto w-full" draggable="false" />
  <svg
    bind:this={svg}
    viewBox="0 0 {width} {height}"
    class="absolute inset-0 size-full touch-pan-y"
    role="presentation"
    onpointermove={move}
    onpointerup={up}
    onpointercancel={up}
  >
    <!-- Passages -->
    {#each passages as p (p.id)}
      {@const c = colourOf(p)}
      {@const on = p.id === selectedId}
      {#each lineBoxes(p) as b, k (k)}
        {#if p.kind === 'underline'}
          <rect
            x={b.x0 - 4 * px}
            y={b.y0 - 3 * px}
            width={b.x1 - b.x0 + 8 * px}
            height={b.y1 - b.y0 + 6 * px}
            rx={4 * px}
            fill={c}
            fill-opacity={on ? 0.16 : 0.08}
            stroke={c}
            stroke-width={(on ? 3 : 1.5) * px}
          />
          <line x1={b.x0} x2={b.x1} y1={b.y1 + 2 * px} y2={b.y1 + 2 * px} stroke={c} stroke-width={3 * px} stroke-linecap="round" />
        {:else}
          <rect
            x={b.x0 - 4 * px}
            y={b.y0 - 3 * px}
            width={b.x1 - b.x0 + 8 * px}
            height={b.y1 - b.y0 + 6 * px}
            rx={4 * px}
            fill={c}
            fill-opacity={on ? 0.3 : 0.18}
            stroke={c}
            stroke-width={(on ? 3 : 2) * px}
            stroke-dasharray={p.kind === 'hand' ? `${6 * px} ${4 * px}` : undefined}
          />
        {/if}
      {/each}
    {/each}

    <!-- Every word: a tap target, outlined when "Show all text" is on -->
    {#each words as w (w.i)}
      <rect
        x={w.box.x0 - 2 * px}
        y={w.box.y0 - 2 * px}
        width={w.box.x1 - w.box.x0 + 4 * px}
        height={w.box.y1 - w.box.y0 + 4 * px}
        fill={w.i === pendingStart ? 'var(--pen)' : 'transparent'}
        fill-opacity={w.i === pendingStart ? 0.3 : 0}
        stroke={showAll ? (w.conf < 60 ? 'var(--qalam)' : 'var(--ink-muted)') : 'none'}
        stroke-width={1 * px}
        stroke-opacity="0.8"
        class="cursor-pointer"
        role="button"
        tabindex="-1"
        aria-label={w.text}
        onclick={() => onwordtap?.(w.i)}
        onkeydown={() => {}}
      />
    {/each}

    <!-- Handles on the selected passage -->
    {#if selected && words[selected.start] && words[selected.end]}
      {@const a = words[selected.start].box}
      {@const z = words[selected.end].box}
      {@const c = colourOf(selected)}
      {#each [{ which: 'start' as const, x: a.x0 - 4 * px, y0: a.y0 - 3 * px, y1: a.y1 + 3 * px, knob: a.y0 - 3 * px }, { which: 'end' as const, x: z.x1 + 4 * px, y0: z.y0 - 3 * px, y1: z.y1 + 3 * px, knob: z.y1 + 3 * px }] as h (h.which)}
        <line x1={h.x} x2={h.x} y1={h.y0} y2={h.y1} stroke={c} stroke-width={3 * px} />
        <circle
          cx={h.x}
          cy={h.knob}
          r={9 * px}
          fill={c}
          stroke="white"
          stroke-width={2 * px}
          class="cursor-grab touch-none"
          role="slider"
          tabindex="0"
          aria-label={h.which === 'start' ? 'Start of the passage' : 'End of the passage'}
          aria-valuenow={h.which === 'start' ? selected.start : selected.end}
          onpointerdown={(e) => down(e, selected.id, h.which)}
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
          class="cursor-grab touch-none"
          role="presentation"
          onpointerdown={(e) => down(e, selected.id, h.which)}
        />
      {/each}
    {/if}
  </svg>
</div>
