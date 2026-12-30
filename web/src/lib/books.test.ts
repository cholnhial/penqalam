import { describe, expect, it } from 'vitest'
import { findBooks } from './books'

describe('finding a book on the shelf', () => {
  const shelf = [
    { title: 'The Mind’s Eye', authors: ['Oliver Sacks'], highlightCount: 0 },
    { title: 'Good Omens', authors: ['Terry Pratchett', 'Neil Gaiman'], highlightCount: 2 },
    { title: 'An Eye for an Eye', authors: [], highlightCount: 1 },
  ]

  it('preserves shelf order and includes books without highlights or authors', () => {
    expect(findBooks(shelf, 'eye')).toEqual([shelf[0], shelf[2]])
    expect(findBooks(shelf, "mind's")).toEqual([shelf[0]])
  })

  it('matches partial words across the title and all authors in any order', () => {
    expect(findBooks(shelf, '  GAIM  omen terr ')).toEqual([shelf[1]])
    expect(findBooks(shelf, 'terry eye')).toEqual([])
  })

  it('shows the full shelf for a blank query and handles an empty shelf', () => {
    expect(findBooks(shelf, '   ')).toEqual(shelf)
    expect(findBooks([], 'eye')).toEqual([])
  })
})
