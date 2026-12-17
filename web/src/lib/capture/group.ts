// Turning marked words into passages, and passages into text.
import type { Mark, Passage, Word } from './types'

const key = (m: Mark) => (m ? (m.kind === 'highlight' ? `h:${m.colour}` : 'u') : '')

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
export const newId = () => `p${Date.now().toString(36)}${(seq++).toString(36)}`

/**
 * Runs of words with the same mark become passages. One short unmarked word inside a run is
 * kept (highlighter strokes often skip "a" or "of"); a new paragraph ends a run. A lone short
 * word is dropped as noise.
 */
export function group(words: Word[], marks: Mark[]): Passage[] {
  const out: Passage[] = []
  let i = 0
  while (i < words.length) {
    const k = key(marks[i])
    if (!k) {
      i++
      continue
    }
    const start = i
    let end = i
    let j = i + 1
    while (j < words.length && words[j].para === words[start].para) {
      if (key(marks[j]) === k) {
        end = j
        j++
      } else if (
        j + 1 < words.length &&
        key(marks[j + 1]) === k &&
        words[j].text.length <= 3 &&
        words[j + 1].para === words[start].para
      ) {
        end = j + 1
        j += 2
      } else break
    }
    const m = marks[start]!
    const { text, conf } = passageText(words, start, end)
    const lone = start === end && text.replace(/\W/g, '').length < 4
    if (!lone) {
      out.push({
        id: newId(),
        kind: m.kind,
        colour: m.kind === 'highlight' ? m.colour : undefined,
        start,
        end,
        text,
        conf,
        edited: false,
      })
    }
    i = end + 1
  }
  return out
}

/** A passage the user selected by hand, from one word to another (either order). */
export function handPassage(words: Word[], a: number, b: number): Passage {
  const start = Math.min(a, b)
  const end = Math.max(a, b)
  return { id: newId(), kind: 'hand', start, end, ...passageText(words, start, end), edited: false }
}
