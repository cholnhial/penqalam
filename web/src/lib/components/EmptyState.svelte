<script lang="ts">
  import type { Snippet } from 'svelte'
  import Logo from './Logo.svelte'

  let { title, children, icon }: { title: string; children?: Snippet; icon?: Snippet } = $props()
</script>

<div class="mx-auto flex max-w-sm flex-col items-center py-16 text-center">
  {#if icon}
    <div class="grid size-16 place-items-center rounded-2xl bg-muted text-muted-foreground">{@render icon()}</div>
  {:else}
    <Logo class="h-auto w-20 opacity-90" alt="" />
  {/if}
  <h2 class="mt-6 font-serif text-2xl font-medium">{title}</h2>
  {#if children}<div class="mt-2 text-muted-foreground">{@render children()}</div>{/if}
</div>
