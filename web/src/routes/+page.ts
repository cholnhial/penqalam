// The book (landing page) is the one prerendered page, so visitors and search engines get real
// HTML. The Go server already sends signed-in readers from / to /library; this covers
// navigating to / inside the app once the session is known. ?read=terms|privacy opens the book
// for anyone.
import { browser } from '$app/environment'
import { redirect } from '@sveltejs/kit'
import { session } from '$lib/session.svelte'

export const ssr = true
export const prerender = true

export function load() {
  if (!browser) return
  const reading = new URLSearchParams(location.search).has('read')
  if (!reading && session.loaded && session.user) redirect(307, '/library')
}
