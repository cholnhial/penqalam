import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from './api'
import { expired, session, signedIn } from './session.svelte'

describe('a session that ended while a page was open', () => {
  beforeEach(() => signedIn({ email: 'reader@example.com', emailVerified: true }))

  it('forgets the reader, so the login page lets them in again', () => {
    expect(expired(new ApiError(401, 'unauthenticated', 'Please log in.'))).toBe(true)
    expect(session).toMatchObject({ user: null, loaded: true })
  })

  it('keeps the answer being written, to come back to', () => {
    const removeItem = vi.fn()
    vi.stubGlobal('localStorage', { removeItem })
    expired(new ApiError(401, 'unauthenticated', 'Please log in.'))
    vi.unstubAllGlobals()
    expect(removeItem).not.toHaveBeenCalled()
  })

  it('leaves other errors alone', () => {
    expect(expired(new ApiError(502, 'review_failed', 'No.'))).toBe(false)
    expect(expired(new Error('x'))).toBe(false)
    expect(session.user).not.toBeNull()
  })
})
