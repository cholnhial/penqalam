<script lang="ts">
  import Camera from '@lucide/svelte/icons/camera'
  import EmptyState from '$lib/components/EmptyState.svelte'
</script>

<svelte:head><title>Capture · Penqalam</title></svelte:head>

<h1 class="font-serif text-3xl font-semibold md:text-4xl">Capture</h1>
<EmptyState title="Coming in a later update">
  {#snippet icon()}<Camera class="size-7" />{/snippet}
  <p>Photograph a page and Penqalam picks out the passages you highlighted.</p>
</EmptyState>
