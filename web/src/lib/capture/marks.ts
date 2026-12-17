// Finding highlighter and underlines on a photographed page, word by word.
//
// Colours are judged relative to the paper: every pixel is divided by the paper's colour first
// (a simple white balance), so cream or yellowed paper reads as white and only real ink or
// highlighter stands out. Thresholds are first guesses for the spike, to be tuned on real photos.
import type { Box, Colour, Line, Mark, RGB, Word } from './types'

export const T = {
  /** Brighter than this (0–1, after white balance) is paper or highlighter, not ink. */
  inkValue: 0.45,
  /** More saturated than this (0–1) is highlighter. */
  highlightSaturation: 0.22,
  /** Share of a word's non-ink pixels that must be highlighter. */
  highlightShare: 0.35,
  /** Darker than this (after white balance) can be an underline (pen or pencil). */
  underlineValue: 0.72,
  /** Saturated pen (blue, red) also counts as underline when at least this saturated. */
  penSaturation: 0.35,
  /** Share of the word's width an underline must cover. */
  underlineCover: 0.6,
}

export function hsv(r: number, g: number, b: number): { h: number; s: number; v: number } {
  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  const d = max - min
  let h = 0
  if (d) {
    if (max === r) h = ((g - b) / d) % 6
    else if (max === g) h = (b - r) / d + 2
    else h = (r - g) / d + 4
    h *= 60
    if (h < 0) h += 360
  }
  return { h, s: max ? d / max : 0, v: max / 255 }
}

/** The paper's colour: the median of the brightest third of the page (sampled). */
export function paperColour(data: Uint8ClampedArray, width: number, height: number): RGB {
  const step = Math.max(1, Math.floor(Math.sqrt((width * height) / 40000)))
  const samples: [number, number, number, number][] = []
  for (let y = 0; y < height; y += step) {
    for (let x = 0; x < width; x += step) {
      const o = (y * width + x) * 4
      const r = data[o], g = data[o + 1], b = data[o + 2]
      samples.push([r + g + b, r, g, b])
    }
  }
  samples.sort((a, b) => a[0] - b[0])
  const bright = samples.slice(Math.floor(samples.length * 0.67))
  const med = (k: 1 | 2 | 3) => {
    const v = bright.map((s) => s[k]).sort((a, b) => a - b)
    return Math.max(1, v[Math.floor(v.length / 2)] ?? 255)
  }
  return { r: med(1), g: med(2), b: med(3) }
}

/** A pixel divided by the paper colour, back on a 0–255 scale. */
export function balance(r: number, g: number, b: number, paper: RGB): [number, number, number] {
  return [Math.min(255, (r * 255) / paper.r), Math.min(255, (g * 255) / paper.g), Math.min(255, (b * 255) / paper.b)]
}

export function hueColour(h: number): Colour {
  if (h >= 15 && h < 40) return 'orange'
  if (h >= 40 && h < 75) return 'yellow'
  if (h >= 75 && h < 170) return 'green'
  if (h >= 170 && h < 260) return 'blue'
  return 'pink' // magenta, pink and red
}

/** Classifies one pixel (already white-balanced): ink, paper, or highlighter of some colour. */
export function classify(r: number, g: number, b: number): 'ink' | 'paper' | Colour {
  const { h, s, v } = hsv(r, g, b)
  if (v < T.inkValue) return 'ink'
  if (s < T.highlightSaturation) return 'paper'
  return hueColour(h)
}

type Img = { data: Uint8ClampedArray; width: number; height: number }

const clampBox = (b: Box, img: Img): Box => ({
  x0: Math.max(0, Math.floor(b.x0)),
  y0: Math.max(0, Math.floor(b.y0)),
  x1: Math.min(img.width, Math.ceil(b.x1)),
  y1: Math.min(img.height, Math.ceil(b.y1)),
})

/** Is this word highlighted, and in which colour? */
export function highlightOf(img: Img, box: Box, paper: RGB): Colour | null {
  const b = clampBox(box, img)
  const step = Math.max(1, Math.floor((b.y1 - b.y0) / 14))
  const counts: Record<string, number> = {}
  let open = 0
  let marked = 0
  for (let y = b.y0; y < b.y1; y += step) {
    for (let x = b.x0; x < b.x1; x += step) {
      const o = (y * img.width + x) * 4
      const c = classify(...balance(img.data[o], img.data[o + 1], img.data[o + 2], paper))
      if (c === 'ink') continue
      open++
      if (c !== 'paper') {
        marked++
        counts[c] = (counts[c] ?? 0) + 1
      }
    }
  }
  if (!open || marked / open < T.highlightShare) return null
  return Object.entries(counts).sort((a, b) => b[1] - a[1])[0][0] as Colour
}

/** y of the line's baseline at x. */
function baselineAt(line: Line, x: number): number {
  const { x0, y0, x1, y1 } = line.baseline
  return x1 === x0 ? y0 : y0 + ((y1 - y0) * (x - x0)) / (x1 - x0)
}

/**
 * Is this word underlined? Looks in a strip below the baseline for a band in which pen or pencil
 * marks cover most of the word's width. Descenders (g, p, y) only cover a few columns, so they
 * don't count; a slightly sloped hand-drawn line still falls inside one band.
 */
export function underlined(img: Img, word: Word, line: Line, nextLineTop: number, paper: RGB): boolean {
  const b = clampBox(word.box, img)
  const width = b.x1 - b.x0
  const h = Math.max(4, word.box.y1 - word.box.y0)
  if (width < 4) return false
  const base = Math.round(baselineAt(line, (b.x0 + b.x1) / 2))
  const top = Math.max(0, base + 1)
  const bottom = Math.min(img.height, Math.round(Math.min(base + h * 0.55, nextLineTop - 1)))
  if (bottom - top < 2) return false

  // mark[y][x]: is this pixel pen, pencil or ink?
  const rows = bottom - top
  const mark = new Uint8Array(rows * width)
  for (let y = top; y < bottom; y++) {
    for (let x = b.x0; x < b.x1; x++) {
      const o = (y * img.width + x) * 4
      const [r, g, bl] = balance(img.data[o], img.data[o + 1], img.data[o + 2], paper)
      const { s, v } = hsv(r, g, bl)
      if (v < T.underlineValue || (s > T.penSaturation && v < 0.9)) mark[(y - top) * width + (x - b.x0)] = 1
    }
  }
  const band = Math.max(3, Math.round(h * 0.15))
  for (let y = 0; y + band <= rows; y++) {
    let covered = 0
    for (let x = 0; x < width; x++) {
      for (let k = 0; k < band; k++) {
        if (mark[(y + k) * width + x]) {
          covered++
          break
        }
      }
    }
    if (covered / width >= T.underlineCover) return true
  }
  return false
}

/** Marks every word: highlighter colour, underline, or nothing. */
export function markWords(img: Img, words: Word[], lines: Line[]): Mark[] {
  const paper = paperColour(img.data, img.width, img.height)
  return words.map((w) => {
    const colour = highlightOf(img, w.box, paper)
    if (colour) return { kind: 'highlight', colour }
    const line = lines[w.line]
    // The next line below this word, if it overlaps horizontally: the strip must stop above it.
    let nextTop = Infinity
    for (const l of lines) {
      if (l.box.y0 > line.box.y0 + 2 && l.box.x0 < w.box.x1 && l.box.x1 > w.box.x0) nextTop = Math.min(nextTop, l.box.y0)
    }
    return underlined(img, w, line, nextTop, paper) ? { kind: 'underline' } : null
  })
}
