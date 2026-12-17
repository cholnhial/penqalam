<script lang="ts">
  // Asks for a new confirmation or reset email, then waits a minute before allowing another
  // (the server ignores repeats inside a minute anyway).
  import { onDestroy } from 'svelte'
  import { api, errorMessage } from '$lib/api'
  import { Button } from '$lib/components/ui/button'

  let {
    email,
    path = '/auth/resend-verification',
    label = 'Send a new link',
    startWaiting = false,
  }: { email: string; path?: string; label?: string; startWaiting?: boolean } = $props()

  let wait = $state(0)
  let busy = $state(false)
  let note = $state('')
  let timer: ReturnType<typeof setInterval> | undefined

  function countdown(seconds: number) {
    wait = seconds
    clearInterval(timer)
    timer = setInterval(() => {
      wait -= 1
      if (wait <= 0) clearInterval(timer)
    }, 1000)
  }

  $effect.pre(() => {
    if (startWaiting) countdown(60)
  })
  onDestroy(() => clearInterval(timer))

  async function send() {
    busy = true
    note = ''
    try {
      await api('POST', path, { email })
      note = 'Sent. Check your inbox, and your spam folder too.'
      countdown(60)
    } catch (e) {
      note = errorMessage(e)
    } finally {
      busy = false
    }
  }
</script>

<div class="grid gap-2">
  <Button variant="outline" class="h-11 w-full text-base" disabled={busy || wait > 0 || !email} onclick={send}>
    {#if busy}Sending…{:else if wait > 0}{label} ({wait} s){:else}{label}{/if}
  </Button>
  <p class="min-h-5 text-sm text-muted-foreground" aria-live="polite">{note}</p>
</div>
