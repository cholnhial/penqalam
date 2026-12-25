import { redirect } from '@sveltejs/kit'
import { api, ApiError } from './api'
import { clearDraft } from './review'

export type User = { email: string; emailVerified: boolean }

// The signed-in user, shared by every page. Loaded once from /api/auth/me, then kept up to
// date by login and logout.
export const session = $state<{ user: User | null; loaded: boolean }>({ user: null, loaded: false })

export async function loadSession(): Promise<User | null> {
  if (session.loaded) return session.user
  try {
    const res = await api<{ user: User }>('GET', '/auth/me')
    session.user = res.user
  } catch (e) {
    if (!(e instanceof ApiError) || e.status !== 401) throw e
    session.user = null
  }
  session.loaded = true
  return session.user
}

export function signedIn(user: User) {
  session.user = user
  session.loaded = true
}

export async function signOut() {
  try {
    await api('POST', '/auth/logout')
  } finally {
    await forget()
  }
}

/**
 * Erase the account and everything in it. `email` must be the account's email, typed again as
 * confirmation. The server ends every session; this forgets the reader here too.
 */
export async function deleteAccount(email: string) {
  await api('POST', '/auth/delete-account', { email })
  await forget()
}

async function forget() {
  session.user = null
  session.loaded = true
  // The answer being written in Review, and the page open in Capture, belong to this reader.
  clearDraft()
  await import('./capture/current.svelte').then((m) => m.clearCurrent()).catch(() => {})
}

/**
 * Whether an error is because the session ended while a page was open. If so the reader is signed
 * out here too, but what they were writing is kept, as they are about to log in again.
 */
export function expired(e: unknown): boolean {
  if (!(e instanceof ApiError) || e.code !== 'unauthenticated') return false
  session.user = null
  session.loaded = true
  return true
}

/** For load functions of pages that only make sense signed out (login, register). */
export async function redirectIfSignedIn() {
  if (await loadSession()) redirect(307, '/library')
}
