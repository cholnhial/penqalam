<script lang="ts">
  import Plus from '@lucide/svelte/icons/plus'
  import Settings from '@lucide/svelte/icons/settings'
  import EmptyState from '$lib/components/EmptyState.svelte'
  import { Button } from '$lib/components/ui/button'
</script>

<svelte:head><title>Library · Penqalam</title></svelte:head>

<header class="flex items-center justify-between gap-4">
  <h1 class="font-serif text-3xl font-semibold md:text-4xl">Library</h1>
  <div class="flex items-center gap-1">
    <Button
      variant="ghost"
      size="icon"
      class="size-11"
      disabled
      title="Adding books comes in the next update"
      aria-label="Add a book (coming in the next update)"
    >
      <Plus class="size-5" />
    </Button>
    <Button href="/settings" variant="ghost" size="icon" class="size-11 md:hidden" aria-label="Settings">
      <Settings class="size-5" />
    </Button>
  </div>
</header>

<EmptyState title="Your shelf is empty">
  <p>Add the book you're reading, and its highlights will gather here.</p>
  <Button class="mt-6 h-11 px-5 text-base" disabled>
    <Plus class="size-4" /> Add a book
  </Button>
  <p class="mt-3 text-sm">Adding books comes in the next update.</p>
</EmptyState>
