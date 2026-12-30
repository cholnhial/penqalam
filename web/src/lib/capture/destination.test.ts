import { describe, expect, it } from 'vitest'
import type { Book } from '../books'
import type { OpenPage } from './current.svelte'
import { destination, unfinished } from './destination'

const browsed = { id: 2 } as Book
const pinned = { id: 1 } as Book
const library = [browsed, pinned]
const resolve = (query: string, current: Book | null = pinned) =>
  destination(library, current, new URLSearchParams(query))

describe('capture destination', () => {
  it('opens the pinned book even if a different book was opened last', () => {
    expect(resolve('')).toEqual({ book: pinned, prompt: null })
    expect(resolve('book=1')).toEqual({ book: pinned, prompt: null })
  })

  it('requires confirmation when entering from a different book', () => {
    expect(resolve('book=2')).toEqual({ book: null, prompt: browsed })
    expect(resolve('book=2', null)).toEqual({ book: null, prompt: browsed })
  })

  it('never guesses a destination for a missing book, an empty pin or Change', () => {
    const none = { book: null, prompt: null }
    expect(resolve('book=42')).toEqual(none)
    expect(resolve('pick')).toEqual(none)
    expect(resolve('', null)).toEqual(none)
  })
})

describe('recovering the previous page', () => {
  it('protects failed or pending saves and passages spanning pages in another book', () => {
    for (const data of [
      { passages: [{ state: 'error' }] },
      { passages: [{ state: 'saving' }] },
      { continues: 'passage' },
      { carry: { id: 'passage' } },
    ]) {
      const page = { bookId: 2, ...data } as OpenPage
      expect(unfinished(page, 1)).toBe(true)
      expect(unfinished(page, 2)).toBe(false)
    }
  })

  it('does not interrupt for a fully saved page', () => {
    expect(unfinished({ bookId: 2, passages: [{ state: 'saved' }] } as OpenPage, 1)).toBe(false)
    expect(unfinished(null, 1)).toBe(false)
  })
})
