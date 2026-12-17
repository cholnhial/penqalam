<script lang="ts">
  import { page } from '$app/state'
  import Mail from '@lucide/svelte/icons/mail'
  import ResendButton from '$lib/components/ResendButton.svelte'

  const email = page.url.searchParams.get('email') ?? ''
</script>

<svelte:head><title>Check your inbox · Penqalam</title></svelte:head>

<div class="grid size-12 place-items-center rounded-xl bg-muted text-primary"><Mail class="size-6" /></div>
<h1 class="mt-5 font-serif text-3xl font-semibold">Check your inbox</h1>
<p class="mt-3 leading-relaxed text-muted-foreground">
  We sent a confirmation link to
  {#if email}<span class="font-semibold text-foreground">{email}</span>{:else}your email{/if}.
  Open it to confirm your address, then log in. The link expires in 24 hours.
</p>
<p class="mt-3 text-sm text-muted-foreground">Nothing yet? It can take a minute, and it may be in your spam folder.</p>

<div class="mt-6">
  <ResendButton {email} startWaiting />
</div>

<a class="mt-2 inline-block text-sm font-semibold text-primary underline-offset-4 hover:underline" href="/login{email ? `?email=${encodeURIComponent(email)}` : ''}">
  Back to log in
</a>
