import { describe, expect, it } from 'vitest'
import { balance, classify, highlightOf, markWords, paperColour, underlined } from './marks'
import { group, handPassage, joinWords } from './group'
import type { Box, Line, Mark, RGB, Word } from './types'

// --- a tiny canvas ---
type Img = { data: Uint8ClampedArray; width: number; height: number }
function page(w: number, h: number, c: RGB): Img {
  const data = new Uint8ClampedArray(w * h * 4)
  for (let i = 0; i < w * h; i++) data.set([c.r, c.g, c.b, 255], i * 4)
  return { data, width: w, height: h }
}
function fill(img: Img, b: Box, c: RGB) {
  for (let y = b.y0; y < b.y1; y++)
    for (let x = b.x0; x < b.x1; x++) img.data.set([c.r, c.g, c.b, 255], (y * img.width + x) * 4)
}
// "Text": dark vertical strokes inside a box, like letters.
function text(img: Img, b: Box) {
  for (let x = b.x0 + 1; x < b.x1 - 1; x += 4) fill(img, { x0: x, y0: b.y0 + 2, x1: x + 2, y1: b.y1 - 2 }, { r: 30, g: 30, b: 35 })
}

const WHITE = { r: 250, g: 250, b: 248 }
const CREAM = { r: 238, g: 226, b: 196 } // yellowed paper
const YELLOW = { r: 250, g: 238, b: 90 }
const PINK = { r: 246, g: 150, b: 190 }
const GREEN = { r: 160, g: 235, b: 140 }

describe('classify', () => {
  it('tells ink, paper and highlighter apart', () => {
    expect(classify(...balance(30, 30, 30, WHITE))).toBe('ink')
    expect(classify(...balance(250, 250, 248, WHITE))).toBe('paper')
    expect(classify(...balance(YELLOW.r, YELLOW.g, YELLOW.b, WHITE))).toBe('yellow')
    expect(classify(...balance(PINK.r, PINK.g, PINK.b, WHITE))).toBe('pink')
    expect(classify(...balance(GREEN.r, GREEN.g, GREEN.b, WHITE))).toBe('green')
  })
  it('does not mistake yellowed paper for highlighter', () => {
    expect(classify(...balance(CREAM.r, CREAM.g, CREAM.b, CREAM))).toBe('paper')
    // ...while real highlighter on cream paper still counts
    const onCream = { r: 236, g: 216, b: 70 }
    expect(classify(...balance(onCream.r, onCream.g, onCream.b, CREAM))).toBe('yellow')
  })
})

describe('paperColour', () => {
  it('finds the paper under text', () => {
    const img = page(200, 100, CREAM)
    text(img, { x0: 10, y0: 10, x1: 190, y1: 40 })
    const p = paperColour(img.data, img.width, img.height)
    expect(p).toEqual({ r: CREAM.r, g: CREAM.g, b: CREAM.b })
  })
})

describe('highlightOf', () => {
  it('finds a highlighted word and its colour', () => {
    const img = page(300, 60, CREAM)
    fill(img, { x0: 10, y0: 10, x1: 120, y1: 40 }, { r: 236, g: 216, b: 70 })
    text(img, { x0: 12, y0: 12, x1: 118, y1: 38 })
    text(img, { x0: 150, y0: 12, x1: 260, y1: 38 })
    expect(highlightOf(img, { x0: 12, y0: 12, x1: 118, y1: 38 }, CREAM)).toBe('yellow')
    expect(highlightOf(img, { x0: 150, y0: 12, x1: 260, y1: 38 }, CREAM)).toBeNull()
  })
  it('ignores a highlighter stroke that only grazes the word', () => {
    const img = page(200, 60, WHITE)
    fill(img, { x0: 10, y0: 10, x1: 30, y1: 40 }, YELLOW) // 1/6 of the word
    text(img, { x0: 10, y0: 10, x1: 130, y1: 40 })
    expect(highlightOf(img, { x0: 10, y0: 10, x1: 130, y1: 40 }, WHITE)).toBeNull()
  })
})

const word = (i: number, t: string, box: Box, line = 0, para = 0): Word => ({ i, text: t, conf: 90, box, line, para })
const lineAt = (y: number, x0 = 0, x1 = 400): Line => ({
  i: 0,
  box: { x0, y0: y - 20, x1, y1: y + 6 },
  baseline: { x0, y0: y, x1, y1: y },
})

describe('underlined', () => {
  const box = { x0: 20, y0: 20, x1: 140, y1: 46 } // baseline at 40, descenders to 46
  it('sees a pen line under the word, even a sloped one', () => {
    const img = page(300, 100, WHITE)
    text(img, { x0: 20, y0: 20, x1: 140, y1: 40 })
    for (let x = 18; x < 142; x++) fill(img, { x0: x, y0: 44 + Math.floor((x - 18) / 60), x1: x + 1, y1: 46 + Math.floor((x - 18) / 60) }, { r: 20, g: 40, b: 160 })
    expect(underlined(img, word(0, 'word', box), lineAt(40), 80, WHITE)).toBe(true)
  })
  it('sees a faint pencil line', () => {
    const img = page(300, 100, WHITE)
    text(img, { x0: 20, y0: 20, x1: 140, y1: 40 })
    fill(img, { x0: 20, y0: 45, x1: 140, y1: 47 }, { r: 160, g: 160, b: 165 })
    expect(underlined(img, word(0, 'word', box), lineAt(40), 80, WHITE)).toBe(true)
  })
  it('is not fooled by descenders', () => {
    const img = page(300, 100, WHITE)
    text(img, { x0: 20, y0: 20, x1: 140, y1: 40 })
    for (const x of [30, 60, 95, 120]) fill(img, { x0: x, y0: 40, x1: x + 3, y1: 48 }, { r: 30, g: 30, b: 35 })
    expect(underlined(img, word(0, 'gypsy', box), lineAt(40), 80, WHITE)).toBe(false)
  })
  it('stops before the next line', () => {
    const img = page(300, 100, WHITE)
    text(img, { x0: 20, y0: 20, x1: 140, y1: 40 })
    fill(img, { x0: 0, y0: 48, x1: 300, y1: 50 }, { r: 20, g: 20, b: 20 }) // part of the next line
    expect(underlined(img, word(0, 'word', box), lineAt(40), 47, WHITE)).toBe(false)
  })
})

describe('markWords', () => {
  it('marks highlighted, underlined and plain words', () => {
    const img = page(500, 60, WHITE)
    fill(img, { x0: 10, y0: 15, x1: 120, y1: 42 }, YELLOW)
    text(img, { x0: 10, y0: 15, x1: 120, y1: 40 })
    text(img, { x0: 150, y0: 15, x1: 260, y1: 40 })
    fill(img, { x0: 150, y0: 44, x1: 260, y1: 46 }, { r: 20, g: 20, b: 20 })
    text(img, { x0: 300, y0: 15, x1: 400, y1: 40 })
    const words = [
      word(0, 'one', { x0: 10, y0: 15, x1: 120, y1: 40 }),
      word(1, 'two', { x0: 150, y0: 15, x1: 260, y1: 40 }),
      word(2, 'three', { x0: 300, y0: 15, x1: 400, y1: 40 }),
    ]
    expect(markWords(img, words, [lineAt(40, 0, 500)])).toEqual([
      { kind: 'highlight', colour: 'yellow' },
      { kind: 'underline' },
      null,
    ])
  })
})

describe('grouping', () => {
  const b = { x0: 0, y0: 0, x1: 1, y1: 1 }
  const ws = (texts: string[], lines?: number[], paras?: number[]) =>
    texts.map((t, i) => word(i, t, b, lines?.[i] ?? 0, paras?.[i] ?? 0))
  const Y: Mark = { kind: 'highlight', colour: 'yellow' }
  const P: Mark = { kind: 'highlight', colour: 'pink' }
  const U: Mark = { kind: 'underline' }

  it('makes one passage per run, splitting on colour', () => {
    const words = ws(['The', 'quick', 'brown', 'fox', 'jumps', 'over'])
    const got = group(words, [null, Y, Y, P, P, null])
    expect(got.map((p) => [p.kind, p.colour, p.text])).toEqual([
      ['highlight', 'yellow', 'quick brown'],
      ['highlight', 'pink', 'fox jumps'],
    ])
  })
  it('bridges one short unmarked word', () => {
    const words = ws(['memory', 'is', 'a', 'river', 'of', 'ink'])
    expect(group(words, [Y, Y, null, Y, Y, Y])[0].text).toBe('memory is a river of ink')
    expect(group(words, [U, U, U, null, null, U]).map((p) => p.text)).toEqual(['memory is a'])
  })
  it('joins lines and rejoins hyphenated words', () => {
    const words = ws(['a', 'remark-', 'able', 'thing'], [0, 0, 1, 1])
    expect(joinWords(words)).toBe('a remarkable thing')
    expect(joinWords(ws(['well-', 'known'], [0, 0]))).toBe('well- known') // same line: kept
  })
  it('ends a run at a new paragraph, and drops lone short words', () => {
    const words = ws(['End', 'of', 'one.', 'Start', 'two'], [0, 0, 0, 1, 1], [0, 0, 0, 1, 1])
    expect(group(words, [Y, Y, Y, Y, Y]).map((p) => p.text)).toEqual(['End of one.', 'Start two'])
    expect(group(ws(['an', 'idea']), [Y, null])).toEqual([])
  })
  it('selects by hand in either direction', () => {
    const words = ws(['one', 'two', 'three', 'four'])
    const p = handPassage(words, 2, 0)
    expect([p.kind, p.start, p.end, p.text]).toEqual(['hand', 0, 2, 'one two three'])
  })
})
