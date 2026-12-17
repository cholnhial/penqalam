// Turning a selection of words into text, and finding the word under a finger.
import type { Box, Passage } from './types'
import { rangeText, type DocToken } from './doc'

let seq = 0
const newId = () => `p${Date.now().toString(36)}${(seq++).toString(36)}`

/** A passage from one token of the page to another (either order). */
export function makePassage(flat: DocToken[], a: number, b: number): Passage {
  const start = Math.min(a, b)
  const end = Math.max(a, b)
  return { id: newId(), start, end, text: rangeText(flat, start, end), edited: false }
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
