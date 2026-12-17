<script lang="ts">
  import MonitorSmartphone from '@lucide/svelte/icons/monitor-smartphone'
  import EmptyState from '$lib/components/EmptyState.svelte'
</script>

<svelte:head><title>Desk · Penqalam</title></svelte:head>

<h1 class="font-serif text-3xl font-semibold md:text-4xl">Desk</h1>
<EmptyState title="Coming in a later update">
  {#snippet icon()}<MonitorSmartphone class="size-7" />{/snippet}
  <p>Highlight with your mouse on the computer while your phone takes the photos.</p>
</EmptyState>
