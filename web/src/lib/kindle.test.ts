import { describe, expect, it } from 'vitest'
import { deviceKind, lastSync, openAppLink } from './kindle'

describe('openAppLink', () => {
  it('names our app, so no other app can take the code, and falls back to Settings', () => {
    expect(openAppLink('a-b_c', 'https://penqalam.com')).toBe(
      'intent://link?code=a-b_c#Intent;scheme=penqalamkindle;package=com.penqalam.kindle;S.browser_fallback_url=https%3A%2F%2Fpenqalam.com%2Fsettings%3Fkindle%3Dmissing;end',
    )
  })
})

describe('deviceKind', () => {
  it('tells Android, iPhone and iPad, and computers apart', () => {
    expect(deviceKind('Mozilla/5.0 (Linux; Android 15; K) Mobile', 5)).toBe('android')
    expect(deviceKind('Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)', 5)).toBe('apple')
    expect(deviceKind('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', 5)).toBe('apple') // iPad
    expect(deviceKind('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', 0)).toBe('computer')
    expect(deviceKind('Mozilla/5.0 (X11; Linux x86_64)', 0)).toBe('computer')
  })
})

describe('lastSync', () => {
  const at = new Date(2026, 11, 24, 12).getTime() / 1000
  it('says when, and what was new', () => {
    expect(lastSync({ lastSyncAt: at, lastBooks: 2, lastHighlights: 1041 })).toBe('Last synced 24 December: 2 new books, 1,041 new highlights')
    expect(lastSync({ lastSyncAt: at, lastBooks: 0, lastHighlights: 1 })).toBe('Last synced 24 December: 1 new highlight')
    expect(lastSync({ lastSyncAt: at, lastBooks: 0, lastHighlights: 0 })).toBe('Last synced 24 December: nothing new')
  })
  it('is empty before the first sync', () => {
    expect(lastSync({ lastSyncAt: 0, lastBooks: 0, lastHighlights: 0 })).toBe('')
  })
})
