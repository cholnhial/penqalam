import { describe, expect, it } from 'vitest'
import { dropJunk, paragraphs, tidy, tokens, type Page } from './layout'
import type { Line, Word } from './types'

/** A page from lines of text: [x0, x1, words] per line, 40 px apart, with optional extra gaps. */
function page(rows: [number, number, string, number?][]): Page {
  const words: Word[] = []
  const lines: Line[] = []
  let y = 0
  rows.forEach(([x0, x1, text, gapBefore = 0], li) => {
    y += gapBefore
    lines.push({ i: li, box: { x0, y0: y, x1, y1: y + 30 }, baseline: { x0, y0: y + 24, x1, y1: y + 24 } })
    const ts = text.split(' ')
    const step = (x1 - x0) / ts.length
    ts.forEach((t, k) => {
      const conf = t.startsWith('?') ? 10 : 95
      words.push({ i: words.length, text: t.replace(/^\?/, ''), conf, box: { x0: x0 + k * step, y0: y, x1: x0 + (k + 1) * step - 8, y1: y + 30 }, line: li, para: 0 })
    })
    y += 40
  })
  return { words, lines }
}

const text = (p: Page) => tokens(p.words).map((para) => para.map((t) => t.text).join(' '))

describe('dropJunk', () => {
  it('drops unsure specks and short unsure lines, and renumbers', () => {
    const p = dropJunk(page([
      [200, 500, '?Lb ?- ?lil'],
      [300, 800, 'Taste Buds of the Mind ?i.'],
      [100, 900, 'by some of his contemporaries to reduce'],
    ]))
    expect(p.lines.length).toBe(2)
    expect(p.words.map((w) => w.text).join(' ')).toBe('Taste Buds of the Mind by some of his contemporaries to reduce')
    expect(p.words.map((w) => w.i)).toEqual(p.words.map((_, i) => i))
    expect(p.words.at(-1)!.line).toBe(1)
  })
})

describe('paragraphs', () => {
  it('finds headings, indents, short last lines, quotations and gaps', () => {
    const p = tidy(page([
      [320, 830, 'Taste Buds of the Righteous Mind 135'], // heading: short
      [116, 874, 'by some of his contemporaries to reduce all of'],
      [109, 563, 'replace them with laws.'], // short last line
      [152, 883, 'Because he thought that morality was based in'], // indented
      [109, 880, 'sentiments, which give us pleasure when we encounter'],
      [106, 843, 'upon sensory analogies, and the taste analogy:'],
      [145, 847, 'Morality is nothing in the abstract Nature', 36], // quotation after a gap
      [143, 848, 'but is entirely relative to the Sentiment or'],
      [134, 485, 'the Tastes or Sentiments.'],
      [131, 906, 'Moral judgment is a kind of perception, and', 44], // gap
      [86, 909, 'should begin with a careful study of the moral'],
      [84, 911, 'nothing transcendental about them. You have to'],
      [79, 189, 'tongues.'],
      [123, 921, 'Hume got it right. When he died, he and the'],
      [75, 920, 'sentimentalists had laid a superb foundation for sci-'],
      [73, 924, 'ence, one that has, in my view, been largely'],
    ]))
    expect(text(p)).toEqual([
      'Taste Buds of the Righteous Mind 135',
      'by some of his contemporaries to reduce all of replace them with laws.',
      'Because he thought that morality was based in sentiments, which give us pleasure when we encounter upon sensory analogies, and the taste analogy:',
      'Morality is nothing in the abstract Nature but is entirely relative to the Sentiment or the Tastes or Sentiments.',
      'Moral judgment is a kind of perception, and should begin with a careful study of the moral nothing transcendental about them. You have to tongues.',
      'Hume got it right. When he died, he and the sentimentalists had laid a superb foundation for science, one that has, in my view, been largely',
    ])
  })
  it('ends an indented quotation that has no gap after it', () => {
    const p = paragraphs(page([
      [100, 900, 'the philosopher wrote that'],
      [100, 900, 'it was so, and so on and so'],
      [160, 860, 'quoted words of another author'],
      [160, 860, 'running on for a line or two'],
      [100, 900, 'and then the text carries on'],
    ]))
    expect(new Set(p.words.map((w) => w.para)).size).toBe(2)
    expect(p.words.filter((w) => w.text === 'carries')[0].para).toBe(1)
  })
})

describe('tokens', () => {
  it('rejoins a hyphenated line end into one token that covers both words', () => {
    const p = paragraphs(page([
      [100, 900, 'a foundation for sci-'],
      [100, 900, 'ence and a two-hundred-year tangent'],
    ]))
    const t = tokens(p.words)[0]
    const sci = t.find((x) => x.text === 'science')!
    expect([sci.start, sci.end]).toEqual([3, 4])
    expect(t.map((x) => x.text)).toContain('two-hundred-year')
  })
})
