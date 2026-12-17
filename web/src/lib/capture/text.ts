// Turning a selection of words into text.
import type { Box, Passage, Word } from './types'
import { BROKEN } from './layout'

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
    if (prev.line !== w.line && BROKEN.test(out)) out = out.slice(0, -1) + w.text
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

/**
 * The box nearest a point, preferring boxes on the same line (vertical distance counts 4×), so
 * a point just past a line's end picks that line's last word. Returns its index.
 */
export function nearestBox(boxes: Box[], x: number, y: number): { i: number; distance: number } | null {
  let best: { i: number; distance: number } | null = null
  boxes.forEach((b, i) => {
    const dx = x < b.x0 ? b.x0 - x : x > b.x1 ? x - b.x1 : 0
    const dy = y < b.y0 ? b.y0 - y : y > b.y1 ? y - b.y1 : 0
    const d = dx + dy * 4
    if (!best || d < best.distance) best = { i, distance: d }
  })
  return best
}
