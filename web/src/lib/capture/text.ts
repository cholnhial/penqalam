// Turning a selection of words into text.
import type { Passage, Word } from './types'

/** Joins words in reading order: line ends with a hyphen are rejoined ("remark-" + "able"). */
export function joinWords(words: Word[]): string {
  let out = ''
  for (let i = 0; i < words.length; i++) {
    const w = words[i]
    if (i === 0) {
      out = w.text
      continue
    }
    const prev = words[i - 1]
    if (prev.line !== w.line && /[A-Za-z][-‐¬]$/.test(out)) out = out.slice(0, -1) + w.text
    else out += ' ' + w.text
  }
  return out.trim()
}

export function passageText(words: Word[], start: number, end: number): { text: string; conf: number } {
  const ws = words.slice(start, end + 1)
  const conf = ws.length ? ws.reduce((s, w) => s + w.conf, 0) / ws.length : 0
  return { text: joinWords(ws), conf }
}

let seq = 0
const newId = () => `p${Date.now().toString(36)}${(seq++).toString(36)}`

/** A passage from one word to another (either order). */
export function makePassage(words: Word[], a: number, b: number): Passage {
  const start = Math.min(a, b)
  const end = Math.max(a, b)
  return { id: newId(), start, end, ...passageText(words, start, end), edited: false }
}

/** The word nearest a point, preferring words on the same line (vertical distance counts 4×). */
export function nearestWord(words: Word[], x: number, y: number): { i: number; distance: number } | null {
  let best: { i: number; distance: number } | null = null
  for (const w of words) {
    const dx = x < w.box.x0 ? w.box.x0 - x : x > w.box.x1 ? x - w.box.x1 : 0
    const dy = y < w.box.y0 ? w.box.y0 - y : y > w.box.y1 ? y - w.box.y1 : 0
    const d = dx + dy * 4
    if (!best || d < best.distance) best = { i: w.i, distance: d }
  }
  return best
}
