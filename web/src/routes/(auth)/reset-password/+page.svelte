<script lang="ts">
  import { goto } from '$app/navigation'
  import { page } from '$app/state'
  import { api, ApiError, errorMessage } from '$lib/api'
  import { session, type User } from '$lib/session.svelte'
  import PasswordField from '$lib/components/PasswordField.svelte'
  import { Button } from '$lib/components/ui/button'

  const token = page.url.searchParams.get('token') ?? ''
  let password = $state('')
  let busy = $state(false)
  let error = $state('')
  let expired = $state(!token)

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      const res = await api<{ user: User }>('POST', '/auth/reset-password', { token, password })
      // Resetting signs out every device, this one included.
      session.user = null
      session.loaded = true
      await goto(`/login?email=${encodeURIComponent(res.user.email)}&reset=1`, { replaceState: true })
    } catch (err) {
      if (err instanceof ApiError && err.code === 'invalid_token') expired = true
      else error = errorMessage(err)
    } finally {
      busy = false
    }
  }
</script>

<svelte:head><title>Choose a new password · Penqalam</title></svelte:head>

{#if expired}
  <h1 class="font-serif text-3xl font-semibold">This link doesn't work anymore</h1>
  <p class="mt-3 leading-relaxed text-muted-foreground">
    Reset links expire after an hour and work once. Ask for a new one and use the latest email.
  </p>
  <Button href="/forgot-password" class="mt-6 h-11 w-full text-base">Send a new link</Button>
{:else}
  <h1 class="font-serif text-3xl font-semibold">Choose a new password</h1>
  <p class="mt-2 text-muted-foreground">You'll be signed out on every device, then you can log in with the new password.</p>
  <form class="mt-6 grid gap-5" onsubmit={submit}>
    <PasswordField
      bind:value={password}
      label="New password"
      autocomplete="new-password"
      hint="At least 8 characters."
      invalid={!!error}
    />
    {#if error}<p class="text-sm text-destructive" role="alert">{error}</p>{/if}
    <Button type="submit" class="h-11 text-base" disabled={busy}>{busy ? 'Saving…' : 'Save password'}</Button>
  </form>
{/if}

<a class="mt-4 inline-block text-sm font-semibold text-primary underline-offset-4 hover:underline" href="/login">Back to log in</a>
