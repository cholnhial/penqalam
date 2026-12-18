import { describe, expect, it } from 'vitest'
import { marks, queryWords } from './marks'

const show = (text: string, q: string) =>
  marks(text, q)
    .map((p) => (p.mark ? `[${p.text}]` : p.text))
    .join('')

describe('marks', () => {
  it('ignores case', () => {
    expect(show('Nothing in life is as important', 'NOTHING life')).toBe('[Nothing] in [life] is as important')
  })
  it('matches curly quotes with straight ones', () => {
    expect(show('There’s nothing “shall certainly”', `there's "shall`)).toBe('[There’s] nothing [“shall] certainly”')
  })
  it('merges overlapping words', () => {
    expect(show('transcendental', 'trans scend')).toBe('[transcend]ental')
  })
  it('marks every occurrence', () => {
    expect(show('a fire, a Fire', 'fire')).toBe('a [fire], a [Fire]')
  })
  it('treats regex characters as text', () => {
    expect(show('cost (approx.) $5', '(approx.) $5')).toBe('cost [(approx.)] [$5]')
  })
  it('leaves text alone without a query', () => {
    expect(marks('plain', '  ')).toEqual([{ text: 'plain', mark: false }])
    expect(marks('', 'x')).toEqual([])
  })
  it('folds and dedupes query words', () => {
    expect(queryWords(' Fire  fire There’s ')).toEqual(['fire', "there's"])
  })
})
