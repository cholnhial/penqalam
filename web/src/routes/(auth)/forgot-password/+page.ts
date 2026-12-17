import { redirectIfSignedIn } from '$lib/session.svelte'

export const load = redirectIfSignedIn
