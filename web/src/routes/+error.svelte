<script lang="ts">
  import { page } from '$app/state'
  import Logo from '$lib/components/Logo.svelte'
  import { Button } from '$lib/components/ui/button'
</script>

<svelte:head><title>Not found · Penqalam</title></svelte:head>

<main class="grid min-h-dvh place-items-center px-6 text-center">
  <div class="max-w-sm">
    <Logo class="mx-auto h-auto w-16" alt="" />
    {#if page.status === 404}
      <h1 class="mt-6 font-serif text-3xl font-semibold">This page doesn't exist</h1>
      <p class="mt-2 text-muted-foreground">The link may be old or mistyped.</p>
    {:else}
      <h1 class="mt-6 font-serif text-3xl font-semibold">Something went wrong</h1>
      <p class="mt-2 text-muted-foreground">{page.error?.message ?? 'Try again in a moment.'}</p>
    {/if}
    <Button href="/library" class="mt-6 h-11 px-5 text-base">Go to your library</Button>
  </div>
</main>
