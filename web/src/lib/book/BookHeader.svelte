<script lang="ts">
  // The book's header: a plain bar on the desk. Returning readers can log in at once and
  // newcomers can jump to any chapter.
  import List from '@lucide/svelte/icons/list'
  import Logo from '$lib/components/Logo.svelte'
  import { Button } from '$lib/components/ui/button'
  import * as DropdownMenu from '$lib/components/ui/dropdown-menu'
  import type { Entry } from './Page.svelte'

  let { entries, onjump }: { entries: Entry[]; onjump: (view: number) => void } = $props()
</script>

<header class="flex h-14 items-center justify-between gap-2 px-3 sm:px-5">
  <button
    type="button"
    class="flex items-center gap-2 rounded-md py-1 pr-2 font-serif text-[1.15rem] font-semibold tracking-tight focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none"
    onclick={() => onjump(0)}
    aria-label="Penqalam, back to the cover"
  >
    <Logo class="size-7" alt="" />
    <span class="max-[380px]:hidden">Penqalam</span>
  </button>
  <nav class="flex items-center gap-1 sm:gap-1.5" aria-label="Penqalam">
    <DropdownMenu.Root>
      <DropdownMenu.Trigger>
        {#snippet child({ props })}
          <Button {...props} variant="ghost" class="h-10 px-2.5 text-[0.95rem] sm:px-3" aria-label="Contents">
            <List class="size-[1.15rem]" />
            <span class="max-sm:hidden">Contents</span>
          </Button>
        {/snippet}
      </DropdownMenu.Trigger>
      <DropdownMenu.Content align="end" class="w-64">
        {#each entries as e (e.id)}
          <DropdownMenu.Item class="py-2 text-[0.95rem]" onSelect={() => onjump(e.view)}>
            {e.label}
            <span class="ml-auto font-serif text-muted-foreground">{e.folio}</span>
          </DropdownMenu.Item>
        {/each}
      </DropdownMenu.Content>
    </DropdownMenu.Root>
    <Button href="/login" variant="ghost" class="h-10 px-2.5 text-[0.95rem] sm:px-3">Log in</Button>
    <Button href="/register" class="h-10 px-3.5 text-[0.95rem]">
      <span class="sm:hidden">Sign up</span>
      <span class="max-sm:hidden">Create account</span>
    </Button>
  </nav>
</header>
