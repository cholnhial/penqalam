// Highlights lifted off a marked page: the AI reader says which runs have highlighter ink behind
// them; here they become ranges of the page's words, ready to save, and to join over pages.
import type { HighlightColor } from '../highlightColor'
import type { DocToken, PageDoc } from './doc'
import { PAGE_DASH } from './text'

/** A highlight found on the page: words `start` to `end` (inclusive). */
export type Lifted = { start: number; end: number; color: HighlightColor }

/** The colour over most of a word's letters; undefined when most have none; null when the token is
 * only a footnote marker, which goes with whatever is around it. */
function colorOf(t: DocToken): HighlightColor | undefined | null {
  const by = new Map<HighlightColor | undefined, number>()
  let all = 0
  for (const p of t.pieces) {
    if (p.sup) continue
    all += p.text.length
    by.set(p.highlight, (by.get(p.highlight) ?? 0) + p.text.length)
  }
  if (!all) return null
  for (const [color, n] of by) if (color && n * 2 >= all) return color
  return undefined
}

/** The page's highlights, in order. Neighbouring words of one colour are one highlight, over
 * lines and paragraphs too, but not from the text into the footnotes. */
export function lifted(doc: PageDoc, flat: DocToken[]): Lifted[] {
  const out: Lifted[] = []
  const footnote = (k: number) => doc.blocks[flat[k].block].kind === 'footnote'
  let cur: Lifted | null = null
  for (let k = 0; k < flat.length; k++) {
    const color = colorOf(flat[k])
    if (color === null) continue // taken in when the highlight goes on after it
    if (cur && color === cur.color && footnote(cur.end) === footnote(k)) cur.end = k
    else if (color) out.push((cur = { start: k, end: k, color }))
    else cur = null
  }
  return out
}

/** Whether a text stops before its sentence does. */
export const midSentence = (text: string) => !/[.!?…]["'”’»)\]]*$/.test(text.trim())

/** Whether `next` can be the page after `last`: false only when both are numbers and it isn't. */
export function follows(last: string, next: string): boolean {
  if (last && last === next) return false
  const [a, b] = [last, next].map((p) => (/^\d+$/.test(p) ? Number(p) : NaN))
  return Number.isNaN(a) || Number.isNaN(b) || b === a + 1
}

/**
 * What to do with a passage carried over from the last page, now that the next is read:
 * - `join`: this page opens with the rest of it (`opening`, the highlight over its first words).
 * - `ask`: the reader says where it ends, as when highlighting by hand.
 * - `drop`: it ended on the last page after all. Only for a guess (`offered`) that's saved.
 */
export function carryOn(
  carry: { text: string; color?: HighlightColor; offered?: boolean; last?: string; serverId?: number },
  pageNumber: string,
  opening: Lifted | undefined,
): 'join' | 'ask' | 'drop' {
  const drop = carry.serverId === undefined ? 'ask' : 'drop'
  if (carry.offered && !follows(carry.last ?? '', pageNumber)) return drop
  const broken = midSentence(carry.text)
  if (opening && (broken || !carry.color || carry.color === opening.color)) return 'join'
  return carry.offered && !broken ? drop : 'ask'
}

const squash = (s: string) => s.replace(/\s+/g, ' ').trim()

/**
 * Whether the book already has a highlight found on this page, as when the page is photographed
 * again: the saved copy itself, `'part'` when it's within one that spans pages, or undefined.
 */
export function alreadySaved<H extends { text: string; pageNumber: string }>(saved: H[], text: string, pageNumber: string): H | 'part' | undefined {
  const t = squash(text)
  const same = saved.find((h) => h.pageNumber === pageNumber && squash(h.text) === t)
  if (same || !pageNumber) return same
  const part = saved.some((h) => {
    const [from, to] = h.pageNumber.split(PAGE_DASH)
    if (!to) return false
    const whole = squash(h.text)
    if (from === pageNumber) return whole.startsWith(t.replace(/[-‐\u00ad]$/, ''))
    if (to === pageNumber) return whole.endsWith(t)
    return Number(from) < Number(pageNumber) && Number(pageNumber) < Number(to) && whole.includes(t.replace(/[-‐\u00ad]$/, ''))
  })
  return part ? 'part' : undefined
}
