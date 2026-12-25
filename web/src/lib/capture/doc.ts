// The digital page every decoder produces: blocks of styled text, like a page of an ebook.
// Mirrors internal/decode.Page on the server. Highlights are ranges of its tokens (words).
import type { Word } from './types'
import { tokens as ocrTokens } from './layout'
import type { HighlightColor } from '../highlightColor'

export type Run = { text: string; italic?: boolean; bold?: boolean; smallCaps?: boolean; sup?: boolean; highlight?: HighlightColor }
export type BlockKind = 'heading' | 'paragraph' | 'quote' | 'verse' | 'list' | 'footnote'
export type Block = { kind: BlockKind; runs: Run[]; indent?: boolean; align?: 'left' | 'center' }
export type Turn = 0 | 90 | 180 | 270

export type PageDoc = {
  blocks: Block[]
  runningHead?: string
  pageNumber?: string
  /** How far the photo had to turn clockwise to be upright, when the decoder says. */
  rotation?: Turn
  /** Which decoder read it: 'openrouter' or 'tesseract' ('openai' before Stage 3d). */
  engine: string
  model?: string
  /** Whose key read it: Penqalam's community key (the free reader) or the reader's own. */
  source?: 'community' | 'own'
  /** Tesseract's confidence, 0–100. */
  confidence?: number
}

/** A styled part of a word: "about" in "*ab*out", or a footnote marker after "them." */
export type Piece = Omit<Run, 'text'> & { text: string }

/** A word as shown, numbered across the page. `br`: it starts a new line (verse). */
export type DocToken = { k: number; block: number; pieces: Piece[]; text: string; br?: boolean }

const same = (a: Piece, b: Run) => !!a.italic === !!b.italic && !!a.bold === !!b.bold && !!a.smallCaps === !!b.smallCaps && !!a.sup === !!b.sup && a.highlight === b.highlight

/**
 * Splits each block's runs into words. A word can span runs (part italic, or a footnote marker
 * straight after it), so each token keeps its styled pieces. Returns the tokens of each block.
 */
export function docTokens(doc: PageDoc): DocToken[][] {
  let k = 0
  return doc.blocks.map((block, bi) => {
    const out: DocToken[] = []
    let cur: DocToken | null = null
    let br = false
    for (const run of block.runs) {
      for (const part of run.text.split(/(\s+)/)) {
        if (!part) continue
        if (/^\s+$/.test(part)) {
          if (cur) out.push(cur)
          cur = null
          if (part.includes('\n')) br = true
          continue
        }
        if (!cur) {
          cur = { k: 0, block: bi, pieces: [], text: '', ...(br && out.length ? { br: true } : {}) }
          br = false
        }
        const last = cur.pieces[cur.pieces.length - 1]
        if (last && same(last, run)) last.text += part
        else cur.pieces.push({ ...run, text: part })
        cur.text += part
      }
    }
    if (cur) out.push(cur)
    for (const t of out) t.k = k++
    return out
  })
}

/**
 * The text of tokens a to b (inclusive) as it should be copied or kept: words joined by spaces,
 * blocks by a blank line, without footnote markers.
 */
export function rangeText(flat: DocToken[], a: number, b: number): string {
  let out = ''
  for (let k = Math.min(a, b); k <= Math.max(a, b) && k < flat.length; k++) {
    const t = flat[k]
    const word = t.pieces
      .filter((p) => !p.sup)
      .map((p) => p.text)
      .join('')
    if (!word) continue
    if (out) out += flat[k - 1]?.block !== t.block ? '\n\n' : t.br ? '\n' : ' '
    out += word
  }
  return out
}

const PAGE_NUMBER = /^(\d{1,4}|[ivxlcdm]{1,7})$/i

/**
 * Tesseract's words as a page: each paragraph a block of plain text, hyphenated line ends
 * rejoined. A short first line on its own is the running head (with the page number when it
 * starts or ends with one); a number alone at the end is the page number.
 */
export function ocrDoc(words: Word[], confidence: number): PageDoc {
  const paras = ocrTokens(words).map((p) => p.map((t) => t.text))
  const lineCount = (p: number) => new Set(words.filter((w) => w.para === p).map((w) => w.line)).size
  const paraIds = [...new Set(words.map((w) => w.para))]
  const doc: PageDoc = { blocks: [], engine: 'tesseract', confidence }

  if (paras.length > 1 && paras[0].length <= 8 && lineCount(paraIds[0]) === 1) {
    const head = [...paras.shift()!]
    if (PAGE_NUMBER.test(head[0]) && head.length > 1) doc.pageNumber = head.shift()
    else if (PAGE_NUMBER.test(head[head.length - 1]) && head.length > 1) doc.pageNumber = head.pop()
    else if (head.length === 1 && PAGE_NUMBER.test(head[0])) doc.pageNumber = head.pop()
    if (head.length) doc.runningHead = head.join(' ')
  }
  const last = paras[paras.length - 1]
  if (!doc.pageNumber && paras.length > 1 && last.length === 1 && PAGE_NUMBER.test(last[0])) {
    doc.pageNumber = paras.pop()![0]
  }
  doc.blocks = paras.map((p) => ({ kind: 'paragraph', runs: [{ text: p.join(' ') }] }))
  return doc
}

/** The page as plain text, for tests and copying a whole page. */
export function docText(doc: PageDoc): string {
  const flat = docTokens(doc).flat()
  return rangeText(flat, 0, flat.length - 1)
}

/** Folds what shouldn't matter when searching: case, curly quotes, dash kinds. */
const fold = (s: string) =>
  s
    .toLowerCase()
    .replace(/[‘’‛′`]/g, "'")
    .replace(/[“”„″]/g, '"')
    .replace(/[‐‑‒–—―−]/g, '-')

/**
 * Finds a phrase on the page: every place it occurs, as token ranges [a, b] (whole words, so a
 * match that starts or ends inside a word takes the whole word). Ignores case, curly or straight
 * quotes, dash kinds and extra spaces, and footnote markers; matches across lines and blocks.
 */
export function findPhrase(flat: DocToken[], query: string): [number, number][] {
  const q = fold(query).replace(/\s+/g, ' ').trim()
  if (!q) return []
  // The page as one string of words separated by single spaces, remembering where each starts.
  const starts: number[] = []
  let text = ''
  for (const t of flat) {
    const word = fold(
      t.pieces
        .filter((p) => !p.sup)
        .map((p) => p.text)
        .join(''),
    )
    if (text) text += ' '
    starts.push(text.length)
    text += word
  }
  const tokenAt = (i: number) => {
    let lo = 0
    let hi = starts.length - 1
    while (lo < hi) {
      const mid = (lo + hi + 1) >> 1
      if (starts[mid] <= i) lo = mid
      else hi = mid - 1
    }
    return lo
  }
  const out: [number, number][] = []
  for (let i = text.indexOf(q); i !== -1; i = text.indexOf(q, i + q.length)) {
    out.push([tokenAt(i), tokenAt(i + q.length - 1)])
  }
  return out
}
