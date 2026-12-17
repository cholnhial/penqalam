<script lang="ts">
  // Signed-out pages: the stacked lockup above a narrow column (ui.md: login uses the
  // stacked lockup).
  import Logo from '$lib/components/Logo.svelte'

  let { children } = $props()
</script>

<main class="flex min-h-dvh flex-col items-center px-5 py-10 sm:justify-center sm:py-16">
  <a href="/login" class="mb-8 block" aria-label="Penqalam, memories in ink">
    <Logo kind="lockup-stacked" class="h-auto w-40 sm:w-48" alt="Penqalam, memories in ink" />
  </a>
  <div class="w-full max-w-sm">
    {@render children()}
  </div>
</main>
