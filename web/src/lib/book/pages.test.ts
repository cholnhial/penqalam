import { describe, expect, it } from 'vitest'
import { layout, mapView } from './pages'
import { units } from './content'

describe('layout', () => {
  it('lays a wide screen out as spreads, the closed cover first', () => {
    const l = layout(units, 'spread')
    // cover, contents, 8 features, privacy, terms, end
    expect(l.views.length).toBe(13)
    expect(l.views[0]).toEqual([null, expect.objectContaining({ kind: 'cover' })])
    expect(l.views[1].map((p) => p?.kind)).toEqual(['endpaper', 'contents'])
    expect(l.views[2].map((p) => p?.kind)).toEqual(['art', 'text'])
    expect(l.views[10].map((p) => p?.kind)).toEqual(['legal', 'legal'])
    expect(l.views[12].map((p) => p?.kind)).toEqual(['end', 'endpaper'])
  })

  it('binds each leaf from a right page to the next left page', () => {
    const l = layout(units, 'spread')
    expect(l.leaves.length).toBe(l.views.length - 1)
    l.leaves.forEach((leaf, i) => {
      expect(leaf.front).toBe(l.views[i][1])
      expect(leaf.back).toBe(l.views[i + 1][0])
    })
    expect(l.base).toEqual({ left: null, right: l.views[12][1] })
  })

  it('lays a phone out one page at a time, legal units over two pages', () => {
    const l = layout(units, 'single')
    expect(l.views.length).toBe(15)
    expect(l.views.every((v) => v.length === 1)).toBe(true)
    expect(l.leaves.map((x) => x.back)).toEqual(Array(14).fill(null))
    expect(l.base.right).toBe(l.views[14][0])
    expect(l.views[2][0]?.kind).toBe('feature')
  })

  it('finds the view each unit opens at', () => {
    expect(layout(units, 'spread').viewOf.terms).toBe(11)
    expect(layout(units, 'single').viewOf.terms).toBe(12)
    expect(layout(units, 'single').viewOf.start).toBe(14)
  })

  it('numbers pages from the contents, left pages even on a spread', () => {
    const l = layout(units, 'spread')
    expect(l.views[0][1]?.folio).toBeNull()
    expect(l.views[1][1]?.folio).toBe(1)
    expect(l.views[2].map((p) => p?.folio)).toEqual([2, 3])
    expect(l.views[12].map((p) => p?.folio)).toEqual([22, null])
    expect(layout(units, 'single').views[2][0]?.folio).toBe(2)
  })
})

describe('mapView', () => {
  const spread = layout(units, 'spread')
  const single = layout(units, 'single')
  it('keeps the reader on the same page when the layout changes', () => {
    expect(mapView(spread, 1, single)).toBe(1) // contents
    expect(mapView(spread, 4, single)).toBe(4) // a feature spread
    expect(mapView(single, 13, spread)).toBe(11) // second page of terms
    expect(mapView(spread, 11, single)).toBe(12) // terms opens at its first page
    expect(mapView(spread, 12, single)).toBe(14) // the end
    expect(mapView(single, 0, spread)).toBe(0)
  })
})
