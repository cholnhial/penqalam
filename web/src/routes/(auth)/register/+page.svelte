<script lang="ts">
  import { goto } from '$app/navigation'
  import { api, ApiError, errorMessage } from '$lib/api'
  import EmailField from '$lib/components/EmailField.svelte'
  import PasswordField from '$lib/components/PasswordField.svelte'
  import { Button } from '$lib/components/ui/button'

  let email = $state('')
  let password = $state('')
  let busy = $state(false)
  let error = $state('')
  let code = $state('')

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    code = ''
    try {
      await api('POST', '/auth/register', { email, password })
      await goto(`/check-email?email=${encodeURIComponent(email.trim())}`)
    } catch (err) {
      code = err instanceof ApiError ? err.code : ''
      error = errorMessage(err)
    } finally {
      busy = false
    }
  }
</script>

<svelte:head><title>Create an account · Penqalam</title></svelte:head>

<h1 class="font-serif text-3xl font-semibold">Create your account</h1>
<p class="mt-2 text-muted-foreground">Keep the highlights and notes from the books you read.</p>

<form class="mt-6 grid gap-5" onsubmit={submit}>
  <EmailField bind:value={email} autofocus invalid={code === 'invalid_email' || code === 'email_taken'} />
  <PasswordField
    bind:value={password}
    autocomplete="new-password"
    hint="At least 8 characters."
    invalid={code === 'weak_password'}
  />
  {#if error}
    <p class="text-sm text-destructive" role="alert">
      {error}
      {#if code === 'email_taken'}
        <a class="font-semibold underline" href="/login?email={encodeURIComponent(email.trim())}">Log in</a>
        or <a class="font-semibold underline" href="/forgot-password?email={encodeURIComponent(email.trim())}">reset your password</a>.
      {/if}
    </p>
  {/if}
  <Button type="submit" class="h-11 text-base" disabled={busy}>{busy ? 'Creating your account…' : 'Create account'}</Button>
  <p class="text-sm text-muted-foreground">
    By creating an account you agree to the
    <a class="font-medium text-foreground underline underline-offset-4" href="/?read=terms">Terms</a>
    and <a class="font-medium text-foreground underline underline-offset-4" href="/?read=privacy">Privacy</a>.
  </p>
</form>

<p class="mt-6 text-sm text-muted-foreground">
  Already have an account? <a class="font-semibold text-primary underline-offset-4 hover:underline" href="/login">Log in</a>
</p>
