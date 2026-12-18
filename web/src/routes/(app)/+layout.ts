import { redirect } from '@sveltejs/kit'
import { loadSession } from '$lib/session.svelte'

// Every page in (app) needs a signed-in user.
export async function load({ url }) {
  if (!(await loadSession())) {
    const next = url.pathname === '/library' ? '' : `?next=${encodeURIComponent(url.pathname + url.search)}`
    redirect(307, `/login${next}`)
  }
}
