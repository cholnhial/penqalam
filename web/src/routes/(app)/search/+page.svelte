<script lang="ts">
  import Search from '@lucide/svelte/icons/search'
  import EmptyState from '$lib/components/EmptyState.svelte'
</script>

<svelte:head><title>Search · Penqalam</title></svelte:head>

<h1 class="font-serif text-3xl font-semibold md:text-4xl">Search</h1>
<EmptyState title="Coming in a later update">
  {#snippet icon()}<Search class="size-7" />{/snippet}
  <p>Search every highlight and note you've saved, across all your books.</p>
</EmptyState>
