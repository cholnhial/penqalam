import { describe, expect, it } from 'vitest'
import { makePassage, nearestBox } from './text'
import { docTokens } from './doc'
import type { Word } from './types'

const word = (i: number, text: string, x0: number, line = 0, y0 = line * 40): Word => ({
  i,
  text,
  conf: 80 + i,
  box: { x0, y0, x1: x0 + 50, y1: y0 + 20 },
  line,
  para: 0,
})

describe('makePassage', () => {
  it('selects in either direction', () => {
    const flat = docTokens({ engine: 'test', blocks: [{ kind: 'paragraph', runs: [{ text: 'one two three four' }] }] }).flat()
    const p = makePassage(flat, 2, 0)
    expect([p.start, p.end, p.text]).toEqual([0, 2, 'one two three'])
  })
})

describe('nearestBox', () => {
  const words = [word(0, 'top', 0, 0), word(1, 'right', 100, 0), word(2, 'below', 0, 1)]
  it('finds the word under or nearest the cursor, preferring the same line', () => {
    expect(nearestBox(words.map((w) => w.box), 10, 10)?.i).toBe(0) // on it
    expect(nearestBox(words.map((w) => w.box), 160, 12)?.i).toBe(1) // past the end of the line
    expect(nearestBox(words.map((w) => w.box), 60, 22)?.i).toBe(0) // between lines but nearer the first
    expect(nearestBox(words.map((w) => w.box), 20, 45)?.i).toBe(2)
    expect(nearestBox([], 0, 0)).toBeNull()
  })
})
