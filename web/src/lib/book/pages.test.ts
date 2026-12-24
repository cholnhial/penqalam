import { describe, expect, it } from 'vitest'
import { layout, mapView } from './pages'
import { units } from './content'

describe('layout', () => {
  it('lays a wide screen out as spreads, the closed cover first', () => {
    const l = layout(units, 'spread')
    // cover, contents, 9 features, privacy, terms, end
    expect(l.views.length).toBe(14)
    expect(l.views[0]).toEqual([null, expect.objectContaining({ kind: 'cover' })])
    expect(l.views[1].map((p) => p?.kind)).toEqual(['endpaper', 'contents'])
    expect(l.views[2].map((p) => p?.kind)).toEqual(['art', 'text'])
    expect(l.views[11].map((p) => p?.kind)).toEqual(['legal', 'legal'])
    expect(l.views[13].map((p) => p?.kind)).toEqual(['end', 'endpaper'])
  })

  it('binds each leaf from a right page to the next left page', () => {
    const l = layout(units, 'spread')
    expect(l.leaves.length).toBe(l.views.length - 1)
    l.leaves.forEach((leaf, i) => {
      expect(leaf.front).toBe(l.views[i][1])
      expect(leaf.back).toBe(l.views[i + 1][0])
    })
    expect(l.base).toEqual({ left: null, right: l.views[13][1] })
  })

  it('lays a phone out one page at a time, legal units over two pages', () => {
    const l = layout(units, 'single')
    expect(l.views.length).toBe(16)
    expect(l.views.every((v) => v.length === 1)).toBe(true)
    expect(l.leaves.map((x) => x.back)).toEqual(Array(15).fill(null))
    expect(l.base.right).toBe(l.views[15][0])
    expect(l.views[2][0]?.kind).toBe('feature')
  })

  it('finds the view each unit opens at', () => {
    expect(layout(units, 'spread').viewOf.terms).toBe(12)
    expect(layout(units, 'single').viewOf.terms).toBe(13)
    expect(layout(units, 'single').viewOf.start).toBe(15)
  })

  it('brings in Kindle highlights after the paper books, and before taking them out', () => {
    const ids = units.map((u) => u.id)
    expect(ids.indexOf('kindle')).toBe(ids.indexOf('anywhere') + 1)
    expect(ids.indexOf('kindle')).toBeLessThan(ids.indexOf('your-data'))
  })

  it('numbers pages from the contents, left pages even on a spread', () => {
    const l = layout(units, 'spread')
    expect(l.views[0][1]?.folio).toBeNull()
    expect(l.views[1][1]?.folio).toBe(1)
    expect(l.views[2].map((p) => p?.folio)).toEqual([2, 3])
    expect(l.views[13].map((p) => p?.folio)).toEqual([24, null])
    expect(layout(units, 'single').views[2][0]?.folio).toBe(2)
  })
})

describe('mapView', () => {
  const spread = layout(units, 'spread')
  const single = layout(units, 'single')
  it('keeps the reader on the same page when the layout changes', () => {
    expect(mapView(spread, 1, single)).toBe(1) // contents
    expect(mapView(spread, 4, single)).toBe(4) // a feature spread
    expect(mapView(single, 14, spread)).toBe(12) // second page of terms
    expect(mapView(spread, 12, single)).toBe(13) // terms opens at its first page
    expect(mapView(spread, 13, single)).toBe(15) // the end
    expect(mapView(single, 0, spread)).toBe(0)
  })
})
