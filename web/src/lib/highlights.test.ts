import { describe, expect, it } from 'vitest'
import { pagesLabel, place } from './highlights'

describe('where a highlight is from', () => {
  it('says one page, or the pages it spans', () => {
    expect(place({ pageNumber: '135', location: 0 })).toBe('p. 135')
    expect(place({ pageNumber: '135–136', location: 0 })).toBe('pp. 135–136')
    expect(place({ pageNumber: '', location: 1234 })).toBe('location 1,234')
    expect(place({ pageNumber: '', location: 0 })).toBe('')
    expect(pagesLabel('xii')).toBe('page xii')
    expect(pagesLabel('135–136')).toBe('pages 135–136')
  })
})
