import { describe, expect, it } from 'vitest'
import { bodyEnd, bodyStart, firstSentenceEnd, joinPages, makePassage, nearestBox, pageRange, startsParagraph } from './text'
import { docTokens, type Block, type PageDoc } from './doc'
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

const page = (...blocks: Block[]): PageDoc => ({ engine: 'test', blocks })
const para = (text: string, more: Partial<Block> = {}): Block => ({ kind: 'paragraph', runs: [{ text }], ...more })
const flatOf = (doc: PageDoc) => docTokens(doc).flat()

describe('carrying on to the next page', () => {
  it('finds the foot of the page, above the footnotes', () => {
    const doc = page(para('one two'), para('three four'), para('25 See Hume.', { kind: 'footnote' }))
    expect(bodyEnd(doc, flatOf(doc))).toBe(3)
    const notes = page(para('a note', { kind: 'footnote' }))
    expect(bodyEnd(notes, flatOf(notes))).toBe(1)
    expect(bodyStart(notes, flatOf(notes))).toBe(0)
  })

  it('starts below a footnote carried over at the top', () => {
    const doc = page(para('a note', { kind: 'footnote' }), para('the text. More'))
    expect(bodyStart(doc, flatOf(doc))).toBe(2)
    expect(firstSentenceEnd(doc, flatOf(doc))).toBe(3)
  })

  it('finds the end of the first sentence, past closing quotes and markers', () => {
    const doc = page({ kind: 'paragraph', runs: [{ text: 'it already “believes.”' }, { text: '25', sup: true }, { text: ' Then he left.' }] })
    expect(firstSentenceEnd(doc, flatOf(doc))).toBe(2)
    const none = page(para('no end here'), para('Next one.'))
    expect(firstSentenceEnd(none, flatOf(none))).toBe(2)
  })

  it('joins the parts', () => {
    expect(joinPages('the mind turns to', 'what it believes.', false)).toBe('the mind turns to what it believes.')
    expect(joinPages('tran-', 'scendental', false)).toBe('transcendental')
    expect(joinPages('tran\u00ad', 'scendental', false)).toBe('transcendental')
    expect(joinPages('Anglo-', 'American', false)).toBe('Anglo-American')
    expect(joinPages('pages 10-', '12', false)).toBe('pages 10-12')
    expect(joinPages('he paused—', 'then left', false)).toBe('he paused—then left')
    expect(joinPages('he paused –', 'then left', false)).toBe('he paused – then left')
    expect(joinPages('The end.', 'A start.', true)).toBe('The end.\n\nA start.')
    expect(joinPages('', 'alone', false)).toBe('alone')
  })

  it('knows a new paragraph from one carrying on', () => {
    expect(startsParagraph('paragraph', para('x'))).toBe(false)
    expect(startsParagraph('paragraph', para('x', { indent: true }))).toBe(true)
    expect(startsParagraph('paragraph', para('x', { kind: 'quote' }))).toBe(true)
    expect(startsParagraph('quote', para('x', { kind: 'quote' }))).toBe(false)
  })

  it('names the pages', () => {
    expect(pageRange('135', '136')).toBe('135–136')
    expect(pageRange('135', '135')).toBe('135')
    expect(pageRange('135', '')).toBe('135')
    expect(pageRange('', '136')).toBe('136')
    expect(pageRange('', '')).toBe('')
  })
})
