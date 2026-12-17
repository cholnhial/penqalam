import { describe, expect, it } from 'vitest'
import { textDirection, thumbnail, type Img } from './orient'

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

describe('textDirection', () => {
  it('tells lines across from lines down', () => {
    const a = img(900, 1200, PAPER)
    lines(a, 60, 60, 840, 1140, 'across')
    expect(textDirection(thumbnail(a, 400))).toBe('across')
    const d = img(1200, 900, PAPER)
    lines(d, 60, 60, 1140, 840, 'down')
    expect(textDirection(thumbnail(d, 400))).toBe('down')
  })

  it('works on a photo as taken, with the table around the page', () => {
    const a = img(1000, 1300, WOOD)
    rect(a, 120, 80, 900, 1220, PAPER)
    lines(a, 180, 140, 840, 1160, 'across')
    expect(textDirection(thumbnail(a, 500))).toBe('across')
    const d = img(1300, 1000, WOOD)
    rect(d, 80, 120, 1220, 900, PAPER)
    lines(d, 140, 180, 1160, 840, 'down')
    expect(textDirection(thumbnail(d, 500))).toBe('down')
  })
})
