<script lang="ts">
  // The link in the confirmation email lands here. The token is only sent to the server from
  // the page, so email scanners that open the link don't use it up.
  import { onMount } from 'svelte'
  import { goto } from '$app/navigation'
  import { page } from '$app/state'
  import { api, ApiError, errorMessage } from '$lib/api'
  import type { User } from '$lib/session.svelte'
  import EmailField from '$lib/components/EmailField.svelte'
  import ResendButton from '$lib/components/ResendButton.svelte'
  import { Button } from '$lib/components/ui/button'

  let status = $state<'working' | 'invalid' | 'error'>('working')
  let message = $state('')
  let email = $state('')

  onMount(async () => {
    const token = page.url.searchParams.get('token')
    if (!token) {
      status = 'invalid'
      return
    }
    try {
      const res = await api<{ user: User }>('POST', '/auth/verify', { token })
      await goto(`/login?email=${encodeURIComponent(res.user.email)}&confirmed=1`, { replaceState: true })
    } catch (e) {
      if (e instanceof ApiError && e.code === 'invalid_token') {
        status = 'invalid'
      } else {
        status = 'error'
        message = errorMessage(e)
      }
    }
  })
</script>

<svelte:head><title>Confirm your email · Penqalam</title></svelte:head>

{#if status === 'working'}
  <h1 class="font-serif text-3xl font-semibold">Confirming your email…</h1>
  <p class="mt-3 text-muted-foreground" aria-live="polite">This takes a moment.</p>
{:else if status === 'error'}
  <h1 class="font-serif text-3xl font-semibold">We couldn't confirm your email</h1>
  <p class="mt-3 text-muted-foreground">{message}</p>
  <Button class="mt-6 h-11 w-full text-base" onclick={() => location.reload()}>Try again</Button>
{:else}
  <h1 class="font-serif text-3xl font-semibold">This link doesn't work anymore</h1>
  <p class="mt-3 leading-relaxed text-muted-foreground">
    It has expired or was already used. If you've already confirmed your email, just log in.
    Otherwise, enter your email and we'll send a new link.
  </p>
  <div class="mt-6 grid gap-4">
    <EmailField bind:value={email} />
    <ResendButton {email} />
  </div>
  <Button href="/login" variant="link" class="h-auto px-0 text-sm font-semibold">Log in</Button>
{/if}
