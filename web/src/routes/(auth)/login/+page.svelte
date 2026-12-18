<script lang="ts">
  import { goto } from '$app/navigation'
  import { page } from '$app/state'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import MailWarning from '@lucide/svelte/icons/mail-warning'
  import { api, ApiError, errorMessage } from '$lib/api'
  import { signedIn, type User } from '$lib/session.svelte'
  import EmailField from '$lib/components/EmailField.svelte'
  import PasswordField from '$lib/components/PasswordField.svelte'
  import ResendButton from '$lib/components/ResendButton.svelte'
  import * as Alert from '$lib/components/ui/alert'
  import { Button } from '$lib/components/ui/button'

  const params = page.url.searchParams
  let email = $state(params.get('email') ?? '')
  let password = $state('')
  let busy = $state(false)
  let error = $state('')
  // The address that was refused for being unconfirmed (kept even if the field changes).
  let unconfirmed = $state('')

  const notice = params.has('confirmed')
    ? 'Your email is confirmed. Log in to open your library.'
    : params.has('reset')
      ? 'Your password is changed. Log in with the new one.'
      : ''

  // Only same-site paths, so a crafted link can't send someone elsewhere after login.
  function nextPath() {
    const next = params.get('next') ?? '/library'
    return next.startsWith('/') && !next.startsWith('//') ? next : '/library'
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    unconfirmed = ''
    try {
      const res = await api<{ user: User }>('POST', '/auth/login', { email, password })
      signedIn(res.user)
      await goto(nextPath(), { replaceState: true })
    } catch (err) {
      if (err instanceof ApiError && err.code === 'email_unverified') unconfirmed = email.trim()
      else error = errorMessage(err)
    } finally {
      busy = false
    }
  }
</script>

<svelte:head><title>Log in · Penqalam</title></svelte:head>

<h1 class="font-serif text-3xl font-semibold">Log in</h1>

{#if notice && !unconfirmed && !error}
  <Alert.Root class="mt-6">
    <CircleCheck />
    <Alert.Description class="text-foreground">{notice}</Alert.Description>
  </Alert.Root>
{/if}

{#if unconfirmed}
  <Alert.Root class="mt-6 border-primary/40">
    <MailWarning class="text-primary" />
    <Alert.Title>Your email isn't confirmed yet</Alert.Title>
    <Alert.Description>
      Open the link we sent to <span class="font-semibold text-foreground">{unconfirmed}</span>, then log in.
      It can take a minute to arrive.
    </Alert.Description>
  </Alert.Root>
  <div class="mt-3">
    <ResendButton email={unconfirmed} />
  </div>
{/if}

<form class="mt-6 grid gap-5" onsubmit={submit} novalidate={false}>
  <EmailField bind:value={email} autofocus={!email} invalid={!!error} />
  <PasswordField bind:value={password} invalid={!!error} />
  {#if error}<p class="text-sm text-destructive" role="alert">{error}</p>{/if}
  <Button type="submit" class="h-11 text-base" disabled={busy}>{busy ? 'Logging in…' : 'Log in'}</Button>
</form>

<div class="mt-6 grid gap-3 text-sm">
  <a class="text-primary underline-offset-4 hover:underline" href="/forgot-password{email ? `?email=${encodeURIComponent(email)}` : ''}">
    Forgot your password?
  </a>
  <p class="text-muted-foreground">
    New to Penqalam? <a class="font-semibold text-primary underline-offset-4 hover:underline" href="/register">Create an account</a>
  </p>
</div>
