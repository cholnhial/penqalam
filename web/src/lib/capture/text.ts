// Turning a selection of words into text, and finding the word under a finger.
import type { Box, Passage } from './types'
import { rangeText, type Block, type BlockKind, type DocToken, type PageDoc } from './doc'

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

// --- passages that carry on to the next page ---

const inBody = (doc: PageDoc) => (t: DocToken) => doc.blocks[t.block].kind !== 'footnote'

/** The page's first word, below any footnote carried over at the top. */
export const bodyStart = (doc: PageDoc, flat: DocToken[]) => Math.max(0, flat.findIndex(inBody(doc)))

/** The page's last word, above its footnotes. */
export function bodyEnd(doc: PageDoc, flat: DocToken[]): number {
  const i = flat.findLastIndex(inBody(doc))
  return i === -1 ? flat.length - 1 : i
}

/** The last word of the page's first sentence, or of its first block if no sentence ends there. */
export function firstSentenceEnd(doc: PageDoc, flat: DocToken[]): number {
  const start = bodyStart(doc, flat)
  let k = start
  for (; k < flat.length && flat[k].block === flat[start].block; k++) {
    const word = flat[k].pieces
      .filter((p) => !p.sup)
      .map((p) => p.text)
      .join('')
    if (/[.!?…]["'”’»)\]]*$/.test(word)) return k
  }
  return Math.max(start, k - 1)
}

/** Whether a page's block is a new paragraph, not the rest of the one the last page ended in. */
export const startsParagraph = (before: BlockKind, block: Block) => !!block.indent || block.kind !== before

/** A passage's part from earlier pages and its part from this one, as one text. A word split by
 * a hyphen over the page break is put back together. */
export function joinPages(before: string, after: string, newParagraph: boolean): string {
  if (!before || !after) return before || after
  if (newParagraph) return `${before}\n\n${after}`
  if (/\p{L}[-‐\u00ad]$/u.test(before) && /^\p{Ll}/u.test(after)) return before.slice(0, -1) + after
  return before + (/\S[-‐—]$/.test(before) ? '' : ' ') + after
}

/** Between the first and last page of a range; the server sorts by it (highlights.go). */
export const PAGE_DASH = '–'

/** "135–136"; one page when they're the same or only one is known; '' when neither is. */
export const pageRange = (from: string, to: string) => (from && to && from !== to ? from + PAGE_DASH + to : from || to)
