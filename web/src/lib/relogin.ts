import { goto } from '$app/navigation'
import { toast } from 'svelte-sonner'
import { expired } from './session.svelte'

/** When an error is because the login ended: to the login page, then back here. */
export function relogin(e: unknown): boolean {
  if (!expired(e)) return false
  toast('Your login has ended. Log in to carry on.')
  goto(`/login?next=${encodeURIComponent(location.pathname)}`)
  return true
}
