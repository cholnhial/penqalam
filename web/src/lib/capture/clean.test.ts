import { describe, expect, it } from 'vitest'
import { edgeAt, findPage, flatten, textColumn, textDirection, thumbnail, type Img } from './clean'

type RGB = [number, number, number]
function img(w: number, h: number, c: RGB): Img {
  const data = new Uint8ClampedArray(w * h * 4)
  for (let i = 0; i < w * h; i++) data.set([...c, 255], i * 4)
  return { data, width: w, height: h }
}
function rect(m: Img, x0: number, y0: number, x1: number, y1: number, c: RGB) {
  for (let y = Math.max(0, y0); y < Math.min(m.height, y1); y++)
    for (let x = Math.max(0, x0); x < Math.min(m.width, x1); x++) m.data.set([...c, 255], (y * m.width + x) * 4)
}
const px = (m: Img, x: number, y: number) => Array.from(m.data.slice((y * m.width + x) * 4, (y * m.width + x) * 4 + 3))

/** Lines of "text" (dashes like words) inside a box, running across or down. */
function lines(m: Img, x0: number, y0: number, x1: number, y1: number, dir: 'across' | 'down') {
  // Words of varied length, so only the lines repeat (as in real text).
  const ink: RGB = [30, 30, 30]
  let seed = 7
  const len = () => 20 + ((seed = (seed * 1103515245 + 12345) % 2147483648) % 60)
  if (dir === 'across') {
    for (let y = y0; y + 14 < y1; y += 36)
      for (let x = x0, l = len(); x + l < x1; x += l + 14, l = len()) rect(m, x, y, x + l, y + 14, ink)
  } else {
    for (let x = x0; x + 14 < x1; x += 36)
      for (let y = y0, l = len(); y + l < y1; y += l + 14, l = len()) rect(m, x, y, x + 14, y + l, ink)
  }
}

const WOOD: RGB = [120, 80, 45]
const PAPER: RGB = [236, 228, 208]

describe('findPage', () => {
  it('finds a page on a table, text and highlights included', () => {
    const m = img(1200, 900, WOOD)
    rect(m, 200, 100, 1000, 820, PAPER)
    lines(m, 260, 160, 940, 760, 'across')
    rect(m, 300, 300, 700, 330, [245, 225, 80]) // a highlighter stroke
    const page = findPage(thumbnail(m, 300))!
    expect(page).not.toBeNull()
    const s = page.scale
    expect(page.box.x0 * s).toBeGreaterThanOrEqual(190)
    expect(page.box.x0 * s).toBeLessThanOrEqual(212)
    expect(page.box.x1 * s).toBeGreaterThanOrEqual(985)
    expect(page.box.y0 * s).toBeLessThanOrEqual(112)
    expect(page.box.y1 * s).toBeGreaterThanOrEqual(805)
    // the text and the highlight are inside the page
    const at = (x: number, y: number) => page.mask[Math.floor(y / s) * page.w + Math.floor(x / s)]
    expect(at(500, 315)).toBe(1)
    expect(at(600, 500)).toBe(1)
    expect(at(100, 450)).toBe(0) // table
  })
  it('leaves out a dark object at the page edge (a finger)', () => {
    const m = img(1200, 900, WOOD)
    rect(m, 200, 100, 1000, 820, PAPER)
    lines(m, 260, 160, 940, 760, 'across')
    rect(m, 0, 600, 260, 700, [170, 110, 90]) // a thumb over the left edge
    const page = findPage(thumbnail(m, 300))!
    const s = page.scale
    expect(page.mask[Math.floor(650 / s) * page.w + Math.floor(220 / s)]).toBe(0)
  })
  it('does nothing when the page fills the photo or no page stands out', () => {
    const full = img(800, 600, PAPER)
    lines(full, 20, 20, 780, 580, 'across')
    expect(findPage(thumbnail(full, 200))).toBeNull()
    expect(findPage(thumbnail(img(800, 600, WOOD), 200))).toBeNull()
  })
})

describe('textDirection', () => {
  it('tells lines across from lines down', () => {
    const a = img(900, 1200, PAPER)
    lines(a, 60, 60, 840, 1140, 'across')
    expect(textDirection(thumbnail(a, 400))).toBe('across')
    const d = img(1200, 900, PAPER)
    lines(d, 60, 60, 1140, 840, 'down')
    expect(textDirection(thumbnail(d, 400))).toBe('down')
  })
})

describe('flatten', () => {
  it('evens out a shadow and keeps highlighter coloured', () => {
    // Light falling off across the page, as towards the spine.
    const m = img(600, 400, [240, 235, 225])
    for (let x = 0; x < 600; x++) {
      const k = 1 - (0.4 * x) / 600
      rect(m, x, 0, x + 1, 400, [240 * k, 235 * k, 225 * k])
    }
    rect(m, 400, 100, 500, 130, [150, 140, 50]) // yellow highlighter in the shadow
    rect(m, 420, 105, 430, 125, [20, 20, 20]) // ink
    flatten(m, 40)
    const lit = px(m, 100, 200)
    const shaded = px(m, 560, 300)
    expect(Math.abs(lit[0] - shaded[0])).toBeLessThan(25)
    expect(shaded[0]).toBeGreaterThan(215)
    const hl = px(m, 460, 115)
    expect(hl[0] - hl[2]).toBeGreaterThan(100) // still clearly yellow
    expect(px(m, 425, 115)[0]).toBeLessThan(80) // ink still dark
  })
})

describe('textColumn', () => {
  const WHITE: RGB = [245, 245, 245]
  const INK: RGB = [40, 40, 40]
  /** Body text from x0 to x1, slanting right by `slant` px per px down, with a short last line per paragraph. */
  function body(m: Img, x0: number, x1: number, slant = 0) {
    let seed = 3
    const len = () => 30 + ((seed = (seed * 1103515245 + 12345) % 2147483648) % 70)
    for (let y = 100, n = 0; y + 16 < m.height - 100; y += 34, n++) {
      const dx = Math.round(y * slant)
      const end = n % 7 === 6 ? x0 + (x1 - x0) / 3 : x1
      for (let x = x0 + dx, l = len(); x + l < end + dx; x += l + 12, l = len()) rect(m, x, y, x + l, y + 16, INK)
    }
  }
  /** The facing page's line ends: short bits of words hugging the left edge. */
  function fragments(m: Img, x1: number) {
    for (let y = 120; y < m.height - 200; y += 34) rect(m, x1 - 20 - ((y * 7) % 50), y, x1, y + 16, INK)
  }

  it('finds the body text and the stray text beside it, following a slant', () => {
    const m = img(1000, 1400, WHITE)
    body(m, 260, 900, 0.04)
    fragments(m, 110)
    const col = textColumn(m)!
    expect(col).not.toBeNull()
    for (const y of [150, 700, 1250]) {
      const l = edgeAt(col.left, y)
      expect(l).toBeGreaterThan(112) // the fragments are outside
      expect(l).toBeLessThan(260 + y * 0.04) // the body text is inside
      expect(edgeAt(col.right, y)).toBeGreaterThan(900 + y * 0.04 - 40)
    }
  })
  it('leaves a clean page alone', () => {
    const m = img(1000, 1400, WHITE)
    body(m, 120, 880)
    expect(textColumn(m)).toBeNull()
  })
  it("doesn't cut away a second column or page", () => {
    const m = img(1400, 1400, WHITE)
    body(m, 80, 640)
    body(m, 760, 1320)
    expect(textColumn(m)).toBeNull()
  })
})
