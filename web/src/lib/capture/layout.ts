// Turning OCR's words into a page to read: drop the junk it reads from specks and shadows, and
// rebuild the paragraphs from how the lines sit on the page (Tesseract's own paragraphs are
// erratic on photos: it splits single lines off and runs paragraphs together).
import type { Line, Word } from './types'

export type Page = { words: Word[]; lines: Line[] }

/** Line ends that are hyphenated words broken across lines ("remark-" + "able"). */
export const BROKEN = /[A-Za-z][-‐¬]$/

const median = (xs: number[]) => {
  if (!xs.length) return 0
  const s = [...xs].sort((a, b) => a - b)
  return s[Math.floor(s.length / 2)]
}

const letters = (t: string) => (t.match(/[\p{L}\p{N}]/gu) ?? []).length

/**
 * Drops what isn't text: short words OCR is unsure of ("i.", "|"), and short lines that are
 * mostly unsure (specks along the page's edge, a shadow). Renumbers words and lines.
 */
export function dropJunk(page: Page): Page {
  const kept = page.words.filter((w) => !(w.conf < 30 && letters(w.text) <= 2))
  const byLine = new Map<number, Word[]>()
  for (const w of kept) {
    const l = byLine.get(w.line)
    if (l) l.push(w)
    else byLine.set(w.line, [w])
  }
  const words: Word[] = []
  const lines: Line[] = []
  for (const line of page.lines) {
    const ws = byLine.get(line.i)
    if (!ws) continue
    const conf = ws.reduce((s, w) => s + w.conf, 0) / ws.length
    const chars = ws.reduce((s, w) => s + letters(w.text), 0)
    if ((ws.length <= 3 && conf < 60) || chars < 2) continue
    const li = lines.length
    lines.push({ ...line, i: li })
    for (const w of ws) words.push({ ...w, i: words.length, line: li })
  }
  return { words, lines }
}

/**
 * Numbers the paragraphs. A line starts a new paragraph when:
 * - there's a gap above it (more than 1.6× the usual line spacing);
 * - it's indented from the lines on both sides (a first-line indent);
 * - the line before it was short (book text is justified, so only a paragraph's last line, or
 *   a heading, stops short), unless that line ended in a hyphen;
 * - it sticks out left of the line before, which wasn't itself a paragraph's first line (the
 *   end of an indented quotation).
 */
export function paragraphs(page: Page): Page {
  const { lines } = page
  if (!lines.length) return page
  const height = median(lines.map((l) => l.box.y1 - l.box.y0))
  const spacings: number[] = []
  for (let i = 1; i < lines.length; i++) {
    const d = lines[i].box.y0 - lines[i - 1].box.y0
    if (d > 0 && d < height * 3) spacings.push(d)
  }
  const spacing = median(spacings) || height
  const width = median(lines.map((l) => l.box.x1 - l.box.x0))
  const indent = height * 0.4
  const lastWord = new Map<number, string>()
  for (const w of page.words) lastWord.set(w.line, w.text)

  const para = new Int32Array(lines.length)
  const starts = new Uint8Array(lines.length)
  starts[0] = 1
  for (let i = 1; i < lines.length; i++) {
    const cur = lines[i].box
    const prev = lines[i - 1].box
    const next = lines[i + 1]?.box
    const gap = cur.y0 - prev.y0 > spacing * 1.6
    const indented = cur.x0 - prev.x0 > indent && (!next || cur.x0 - next.x0 > indent)
    const short = prev.x1 - prev.x0 < width * 0.75 && !BROKEN.test(lastWord.get(i - 1) ?? '')
    const outdent = prev.x0 - cur.x0 > indent && !starts[i - 1]
    starts[i] = gap || indented || short || outdent ? 1 : 0
    para[i] = para[i - 1] + starts[i]
  }
  return { lines, words: page.words.map((w) => ({ ...w, para: para[w.line] })) }
}

export const tidy = (page: Page): Page => paragraphs(dropJunk(page))

/** A word as shown: usually one OCR word, or two when a hyphenated line end is rejoined. */
export type Token = { start: number; end: number; text: string }

/** The page's text as paragraphs of tokens, ready to show. */
export function tokens(words: Word[]): Token[][] {
  const paras: Token[][] = []
  let cur: Token[] = []
  for (let i = 0; i < words.length; i++) {
    const w = words[i]
    if (i > 0 && w.para !== words[i - 1].para) {
      paras.push(cur)
      cur = []
    }
    const prev = cur[cur.length - 1]
    const before = words[i - 1]
    if (prev && before && before.line !== w.line && before.para === w.para && BROKEN.test(prev.text)) {
      prev.text = prev.text.slice(0, -1) + w.text
      prev.end = i
    } else cur.push({ start: i, end: i, text: w.text })
  }
  if (cur.length) paras.push(cur)
  return paras
}
