<script lang="ts">
  // "Turn off reminders" in the review email lands here, signed in or not. It waits for a tap:
  // mail scanners open links by themselves.
  import { page } from '$app/state'
  import { ApiError, errorMessage } from '$lib/api'
  import { unsubscribe } from '$lib/review'
  import { Button } from '$lib/components/ui/button'

  const token = page.url.searchParams.get('token') ?? ''
  let status = $state<'ask' | 'busy' | 'done' | 'invalid'>(token ? 'ask' : 'invalid')
  let error = $state('')

  async function off() {
    status = 'busy'
    error = ''
    try {
      await unsubscribe(token)
      status = 'done'
    } catch (e) {
      if (e instanceof ApiError && e.code === 'bad_link') return void (status = 'invalid')
      status = 'ask'
      error = errorMessage(e)
    }
  }
</script>

<svelte:head><title>Review reminders · Penqalam</title></svelte:head>

<div aria-live="polite">
  {#if status === 'done'}
    <h1 class="font-serif text-3xl font-semibold">Reminders are off</h1>
    <p class="mt-3 text-muted-foreground">Your books and your review stay as they are. You can turn reminders on again in Settings.</p>
    <Button href="/library" variant="outline" class="mt-6 h-11 w-full text-base">Open Penqalam</Button>
  {:else if status === 'invalid'}
    <h1 class="font-serif text-3xl font-semibold">This link isn’t complete</h1>
    <p class="mt-3 text-muted-foreground">Try the one in your latest reminder, or turn reminders off in Settings.</p>
    <Button href="/settings?show=reminders" class="mt-6 h-11 w-full text-base">Go to Settings</Button>
  {:else}
    <h1 class="font-serif text-3xl font-semibold">Turn off review reminders?</h1>
    <p class="mt-3 text-muted-foreground">You won’t get the email with a question any more. Nothing else changes.</p>
    {#if error}<p class="mt-3 text-sm text-destructive" role="alert">{error}</p>{/if}
    <Button class="mt-6 h-11 w-full text-base" disabled={status === 'busy'} onclick={off}>{status === 'busy' ? 'Turning off…' : 'Turn off reminders'}</Button>
  {/if}
</div>
