import { describe, expect, it } from 'vitest'
import { docText, docTokens, findPhrase, ocrDoc, rangeText, type PageDoc } from './doc'
import type { Word } from './types'

const page: PageDoc = {
  engine: 'openrouter',
  runningHead: 'Taste Buds of the Righteous Mind',
  pageNumber: '135',
  blocks: [
    {
      kind: 'paragraph',
      indent: true,
      runs: [{ text: 'Intuitions come first, ' }, { text: 'strategic', italic: true }, { text: ' reasoning second.' }, { text: '9', sup: true }],
    },
    { kind: 'paragraph', runs: [{ text: 'There’s nothing transcendental about them.' }] },
    { kind: 'verse', runs: [{ text: 'Memory is a river\nthat runs ' }, { text: 'un', italic: true }, { text: 'seen' }] },
  ],
}

describe('docTokens', () => {
  it('splits runs into numbered words, keeping their styles', () => {
    const blocks = docTokens(page)
    const flat = blocks.flat()
    expect(blocks.map((b) => b.length)).toEqual([6, 5, 7])
    expect(flat.map((t) => t.k)).toEqual(flat.map((_, i) => i))
    expect(flat[3].pieces).toEqual([{ text: 'strategic', italic: true }])
    // A footnote marker straight after a word belongs to that word.
    expect(flat[5].pieces).toEqual([{ text: 'second.' }, { text: '9', sup: true }])
    expect(flat[5].text).toBe('second.9')
  })

  it('keeps a word that is part italic together, and line breaks in verse', () => {
    const verse = docTokens(page)[2]
    expect(verse.map((t) => t.text)).toEqual(['Memory', 'is', 'a', 'river', 'that', 'runs', 'unseen'])
    const unseen = verse[verse.length - 1]
    expect(unseen.pieces).toEqual([{ text: 'un', italic: true }, { text: 'seen' }])
    expect(verse.find((t) => t.text === 'that')?.br).toBe(true)
    expect(verse[0].br).toBeUndefined()
  })
})

describe('rangeText', () => {
  it('joins words, breaks blocks, drops footnote markers', () => {
    const flat = docTokens(page).flat()
    expect(rangeText(flat, 6, 10)).toBe('There’s nothing transcendental about them.')
    expect(rangeText(flat, 10, 6)).toBe('There’s nothing transcendental about them.')
    expect(rangeText(flat, 4, 7)).toBe('reasoning second.\n\nThere’s nothing')
    expect(rangeText(flat, 14, 17)).toBe('river\nthat runs unseen')
  })

  it('reads a whole page', () => {
    expect(docText(page)).toContain('first, strategic reasoning second.\n\nThere’s')
  })
})

const word = (i: number, text: string, line: number, para: number): Word => ({
  i,
  text,
  conf: 90,
  box: { x0: 0, y0: line * 40, x1: 50, y1: line * 40 + 20 },
  line,
  para,
})

describe('ocrDoc', () => {
  it('turns paragraphs into blocks, finding the running head and page number', () => {
    const words = [
      word(0, '135', 0, 0),
      word(1, 'Taste', 0, 0),
      word(2, 'Buds', 0, 0),
      word(3, 'It', 1, 1),
      word(4, 'was', 1, 1),
      word(5, 'remark-', 1, 1),
      word(6, 'able.', 2, 1),
      word(7, 'Next', 3, 2),
      word(8, 'one.', 3, 2),
    ]
    const doc = ocrDoc(words, 88)
    expect(doc).toMatchObject({ engine: 'tesseract', confidence: 88, pageNumber: '135', runningHead: 'Taste Buds' })
    expect(doc.blocks).toEqual([
      { kind: 'paragraph', runs: [{ text: 'It was remarkable.' }] },
      { kind: 'paragraph', runs: [{ text: 'Next one.' }] },
    ])
  })

  it('leaves a page without a running head alone, and finds a page number at the foot', () => {
    const words = [
      word(0, 'A', 0, 0),
      word(1, 'long', 0, 0),
      word(2, 'line', 1, 0),
      word(3, 'here.', 1, 0),
      word(4, '12', 2, 1),
    ]
    const doc = ocrDoc(words, 70)
    expect(doc.runningHead).toBeUndefined()
    expect(doc.pageNumber).toBe('12')
    expect(doc.blocks).toEqual([{ kind: 'paragraph', runs: [{ text: 'A long line here.' }] }])
  })
})

describe('findPhrase', () => {
  const flat = docTokens(page).flat()
  const words = (r: [number, number]) => rangeText(flat, r[0], r[1])

  it('finds a phrase, ignoring case and curly or straight quotes', () => {
    expect(findPhrase(flat, "there's NOTHING").map(words)).toEqual(['There’s nothing'])
    expect(findPhrase(flat, 'There’s nothing transcendental about them.').map(words)).toEqual(['There’s nothing transcendental about them.'])
  })

  it('takes whole words when the match starts or ends inside one', () => {
    expect(findPhrase(flat, 'ere’s nothing transc').map(words)).toEqual(['There’s nothing transcendental'])
  })

  it('matches across blocks and lines, and skips footnote markers', () => {
    expect(findPhrase(flat, 'second. there’s').map(words)).toEqual(['second.\n\nThere’s'])
    expect(findPhrase(flat, 'river that').map(words)).toEqual(['river\nthat'])
  })

  it('finds every match, and nothing for an absent or empty phrase', () => {
    expect(findPhrase(flat, 'a').length).toBeGreaterThan(3)
    expect(findPhrase(flat, 'not on this page')).toEqual([])
    expect(findPhrase(flat, '   ')).toEqual([])
  })

  it('treats extra spaces and dash kinds alike', () => {
    const dashes = docTokens({ engine: 'test', blocks: [{ kind: 'paragraph', runs: [{ text: 'a two‑hundred–year tangent' }] }] }).flat()
    expect(findPhrase(dashes, 'two-hundred-year   tangent')).toEqual([[1, 2]])
  })
})
