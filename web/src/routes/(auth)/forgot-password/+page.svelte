<script lang="ts">
  import { page } from '$app/state'
  import Mail from '@lucide/svelte/icons/mail'
  import { api, errorMessage } from '$lib/api'
  import EmailField from '$lib/components/EmailField.svelte'
  import ResendButton from '$lib/components/ResendButton.svelte'
  import { Button } from '$lib/components/ui/button'

  let email = $state(page.url.searchParams.get('email') ?? '')
  let busy = $state(false)
  let error = $state('')
  let sentTo = $state('')

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      await api('POST', '/auth/forgot-password', { email })
      sentTo = email.trim()
    } catch (err) {
      error = errorMessage(err)
    } finally {
      busy = false
    }
  }
</script>

<svelte:head><title>Reset your password · Penqalam</title></svelte:head>

{#if sentTo}
  <div class="grid size-12 place-items-center rounded-xl bg-muted text-primary"><Mail class="size-6" /></div>
  <h1 class="mt-5 font-serif text-3xl font-semibold">Check your inbox</h1>
  <p class="mt-3 leading-relaxed text-muted-foreground">
    If there's an account for <span class="font-semibold text-foreground">{sentTo}</span>, we've sent it a link
    to choose a new password. The link expires in 1 hour.
  </p>
  <div class="mt-6">
    <ResendButton email={sentTo} path="/auth/forgot-password" startWaiting />
  </div>
{:else}
  <h1 class="font-serif text-3xl font-semibold">Reset your password</h1>
  <p class="mt-2 text-muted-foreground">Enter your account's email and we'll send you a link to choose a new password.</p>
  <form class="mt-6 grid gap-5" onsubmit={submit}>
    <EmailField bind:value={email} autofocus invalid={!!error} />
    {#if error}<p class="text-sm text-destructive" role="alert">{error}</p>{/if}
    <Button type="submit" class="h-11 text-base" disabled={busy}>{busy ? 'Sending…' : 'Send reset link'}</Button>
  </form>
{/if}

<a class="mt-4 inline-block text-sm font-semibold text-primary underline-offset-4 hover:underline" href="/login{email ? `?email=${encodeURIComponent(email)}` : ''}">
  Back to log in
</a>
