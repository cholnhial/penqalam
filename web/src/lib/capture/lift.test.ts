import { describe, expect, it } from 'vitest'
import { docTokens, rangeText, type Block, type PageDoc, type Run } from './doc'
import { alreadySaved, carryOn, follows, lifted, midSentence, type Lifted } from './lift'

const para = (...runs: Run[]): Block => ({ kind: 'paragraph', runs })
const find = (...blocks: Block[]) => {
  const doc: PageDoc = { engine: 'openrouter', blocks }
  const flat = docTokens(doc).flat()
  return lifted(doc, flat).map((l) => [l.color, rangeText(flat, l.start, l.end)])
}

describe('lifted', () => {
  it('finds nothing on a page without marks', () => {
    expect(find(para({ text: 'one two' }))).toEqual([])
  })
  it('finds several highlights in several colours', () => {
    expect(
      find(para({ text: 'One two.', highlight: 'yellow' }, { text: ' Three ' }, { text: 'four', highlight: 'green' }, { text: ' five ' }, { text: 'six', highlight: 'yellow' })),
    ).toEqual([
      ['yellow', 'One two.'],
      ['green', 'four'],
      ['yellow', 'six'],
    ])
  })
  it('keeps touching colours apart', () => {
    expect(find(para({ text: 'one two ', highlight: 'pink' }, { text: 'three', highlight: 'blue' }))).toEqual([
      ['pink', 'one two'],
      ['blue', 'three'],
    ])
  })
  it('follows one over styles and paragraphs', () => {
    expect(find(para({ text: 'one ' }, { text: 'two', italic: true, highlight: 'yellow' }, { text: ' three', highlight: 'yellow' }), para({ text: 'four', highlight: 'yellow' }, { text: ' five' }))).toEqual([
      ['yellow', 'two three\n\nfour'],
    ])
  })
  it('takes a word when most of it is marked', () => {
    expect(find(para({ text: 'tran' }, { text: 'scendental', highlight: 'yellow' }, { text: ' abou' }, { text: 't', highlight: 'yellow' }))).toEqual([['yellow', 'transcendental']])
    expect(find(para({ text: 'them', highlight: 'yellow' }, { text: '.' }))).toEqual([['yellow', 'them.']])
  })
  it('goes over an unmarked footnote marker, but not into the footnotes', () => {
    expect(
      find(para({ text: 'one', highlight: 'yellow' }, { text: ' ' }, { text: '9', sup: true }, { text: ' two', highlight: 'yellow' }), {
        kind: 'footnote',
        runs: [{ text: 'note', highlight: 'yellow' }],
      }),
    ).toEqual([
      ['yellow', 'one two'],
      ['yellow', 'note'],
    ])
  })
})

describe('carryOn', () => {
  const yellow: Lifted = { start: 0, end: 3, color: 'yellow' }
  const offered = { text: 'It ended here.', color: 'yellow' as const, offered: true, last: '135', serverId: 1 }
  const broken = { ...offered, text: 'It broke off in the' }

  it('joins the same colour, or any when it broke off mid-sentence or was made by hand', () => {
    expect(carryOn(offered, '136', yellow)).toBe('join')
    expect(carryOn(broken, '136', { ...yellow, color: 'orange' })).toBe('join')
    expect(carryOn({ text: 'By hand.', last: '135', serverId: 1 }, '136', yellow)).toBe('join')
  })
  it('asks when it broke off mid-sentence, or the reader said it carries on', () => {
    expect(carryOn(broken, '136', undefined)).toBe('ask')
    expect(carryOn({ ...offered, offered: false }, '136', undefined)).toBe('ask')
    expect(carryOn({ ...offered, offered: false }, '136', { ...yellow, color: 'blue' })).toBe('ask')
  })
  it('drops a guess that ended its sentence', () => {
    expect(carryOn(offered, '136', undefined)).toBe('drop')
    expect(carryOn(offered, '136', { ...yellow, color: 'blue' })).toBe('drop')
  })
  it('drops a guess when this is another page, or the same one again', () => {
    expect(carryOn(broken, '150', yellow)).toBe('drop')
    expect(carryOn(broken, '135', yellow)).toBe('drop')
    expect(carryOn({ ...broken, offered: false }, '150', yellow)).toBe('join') // the reader said so
  })
  it('never drops what was not saved', () => {
    expect(carryOn({ ...offered, serverId: undefined }, '136', undefined)).toBe('ask')
    expect(carryOn({ ...offered, serverId: undefined }, '150', yellow)).toBe('ask')
  })
})

describe('midSentence and follows', () => {
  it('reads the end of a sentence through quotes and brackets', () => {
    expect(['the end.', 'the end.”', '(the end!)', 'why?'].map(midSentence)).toEqual([false, false, false, false])
    expect(['the', 'the sci-', 'the end,'].map(midSentence)).toEqual([true, true, true])
  })
  it('rules a page out only when both numbers are known', () => {
    expect([follows('135', '136'), follows('', '136'), follows('135', ''), follows('xii', '1')]).toEqual([true, true, true, true])
    expect([follows('135', '137'), follows('135', '134'), follows('xii', 'xii')]).toEqual([false, false, false])
  })
})

describe('alreadySaved', () => {
  const one = { text: 'There’s nothing\n\ntranscendental', pageNumber: '135' }
  const joined = { text: 'took the moral sciences off on a tangent.', pageNumber: '135–136' }
  const saved = [one, joined]
  it('finds a saved copy on the same page', () => {
    expect(alreadySaved(saved, 'There’s nothing transcendental', '135')).toBe(one)
    expect(alreadySaved(saved, 'There’s nothing transcendental', '136')).toBeUndefined()
    expect(alreadySaved(saved, 'There’s nothing', '135')).toBeUndefined()
  })
  it('finds either part of one joined over two pages', () => {
    expect(alreadySaved(saved, 'took the moral sci-', '135')).toBe('part')
    expect(alreadySaved(saved, 'ences off on a tangent.', '136')).toBe('part')
    expect(alreadySaved(saved, 'took the moral', '136')).toBeUndefined()
  })
  it('finds the middle page of three', () => {
    expect(alreadySaved([{ text: 'a b c d e f', pageNumber: '9–11' }], 'c d', '10')).toBe('part')
  })
})
