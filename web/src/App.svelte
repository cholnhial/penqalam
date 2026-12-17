<script lang="ts">
  // Stage 0 placeholder: proves the build → embed → deploy chain and shows the brand.
  let version = $state<string | null>(null)

  $effect(() => {
    fetch('/api/health')
      .then((r) => (r.ok ? r.json() : null))
      .then((h) => (version = h?.version ?? null))
      .catch(() => (version = null))
  })
</script>

<div class="min-h-dvh flex flex-col">
<main class="flex-1 flex flex-col items-center justify-center px-6 py-16 text-center">
  <h1 class="sr-only">Penqalam</h1>
  <img
    src="/logo/penqalam-lockup-stacked.svg"
    alt="Penqalam, memories in ink"
    width="517"
    height="416"
    class="w-64 sm:w-80 h-auto dark:hidden"
  />
  <img
    src="/logo/penqalam-lockup-stacked-dark.svg"
    alt="Penqalam, memories in ink"
    width="517"
    height="416"
    class="w-64 sm:w-80 h-auto hidden dark:block"
  />

  <p class="mt-12 max-w-md font-serif text-2xl leading-snug">
    Keep what you underline.
  </p>
  <p class="mt-4 max-w-md text-base leading-relaxed text-muted">
    Photograph a page of the book you are reading, and Penqalam keeps its highlights and your notes. It is being built.
  </p>
</main>

<footer class="pb-8 text-center text-xs text-muted tabular-nums">
  {#if version}build {version}{/if}
</footer>
</div>
