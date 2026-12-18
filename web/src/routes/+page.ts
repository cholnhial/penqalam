// The book (landing page) is the one prerendered page, so visitors and search engines get real
// HTML. The Go server already sends signed-in readers from / to /library; this covers
// navigating to / inside the app once the session is known. ?read=terms|privacy opens the book
// for anyone.
import { browser } from '$app/environment'
import { redirect } from '@sveltejs/kit'
import { loadSession, session } from '$lib/session.svelte'

export const ssr = true
export const prerender = true

export function load({ url }) {
  if (!browser) return
  // The URL being opened, not location: on a click inside the app (Settings → Terms), location
  // still holds the page being left.
  if (!url.searchParams.has('read') && session.loaded && session.user) redirect(307, '/library')
  // Privacy or Terms opened straight from a link or a new tab: find out (without holding up the
  // page) whether it's a signed-in reader, so the header offers the way back and pages turn quietly.
  if (url.searchParams.has('read') && !session.loaded) loadSession().catch(() => {})
}
