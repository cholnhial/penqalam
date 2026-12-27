<script lang="ts">
  // Navigation from ui.md: on phones a bottom bar (Library, Capture in the middle, Search) with
  // Settings behind the gear in the Library header; on desktop a slim icon rail (Library,
  // Review, Search, Settings) beside a centred reading column. With a book open in Capture, the
  // big button takes the photo instead, and says which: a new one, the next page or a retake.
  import type { Snippet } from 'svelte'
  import { page } from '$app/state'
  import LibraryBig from '@lucide/svelte/icons/library-big'
  import Camera from '@lucide/svelte/icons/camera'
  import Brain from '@lucide/svelte/icons/brain'
  import Search from '@lucide/svelte/icons/search'
  import Settings from '@lucide/svelte/icons/settings'
  import Logo from './Logo.svelte'
  import { shutter } from '$lib/capture/shutter.svelte'

  let { children }: { children: Snippet } = $props()

  const current = (href: string) =>
    page.url.pathname.startsWith(href)
</script>

<!-- Desktop rail -->
<nav
  aria-label="Main"
  class="fixed inset-y-0 left-0 z-20 hidden w-16 flex-col items-center gap-2 border-r bg-card py-4 md:flex"
>
  <a href="/library" class="mb-4 grid size-10 place-items-center rounded-lg" aria-label="Penqalam, Library">
    <Logo class="h-auto w-8" alt="" />
  </a>
  {#each [
    { href: '/library', label: 'Library', icon: LibraryBig },
    { href: '/review', label: 'Review', icon: Brain },
    { href: '/search', label: 'Search', icon: Search },
  ] as item (item.href)}
    <a
      href={item.href}
      title={item.label}
      aria-label={item.label}
      aria-current={current(item.href) ? 'page' : undefined}
      class="grid size-11 place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-muted hover:text-foreground aria-[current=page]:bg-muted aria-[current=page]:text-primary"
    >
      <item.icon class="size-5" />
    </a>
  {/each}
  <a
    href="/settings"
    title="Settings"
    aria-label="Settings"
    aria-current={current('/settings') ? 'page' : undefined}
    class="mt-auto grid size-11 place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-muted hover:text-foreground aria-[current=page]:bg-muted aria-[current=page]:text-primary"
  >
    <Settings class="size-5" />
  </a>
</nav>

<main class="min-h-dvh pb-28 md:pb-12 md:pl-16">
  <div class="mx-auto w-full max-w-2xl px-5 pt-6 md:px-8 md:pt-12">
    {@render children()}
  </div>
</main>

<!-- Phone bottom bar -->
<nav
  aria-label="Main"
  class="fixed inset-x-0 bottom-0 z-20 grid grid-cols-[1fr_auto_1fr] items-end border-t bg-card px-6 pt-2 pb-[max(0.75rem,env(safe-area-inset-bottom))] md:hidden"
>
  <a
    href="/library"
    aria-current={current('/library') ? 'page' : undefined}
    class="grid min-h-11 justify-items-center gap-1 text-xs font-semibold text-muted-foreground aria-[current=page]:text-primary"
  >
    <LibraryBig class="size-5" />Library
  </a>
  {#if shutter.action}
    <button
      type="button"
      onclick={() => shutter.action?.take()}
      class="-mt-12 grid justify-items-center gap-1 text-xs font-semibold text-primary"
      data-testid="shutter"
    >
      <span class="grid size-15 place-items-center rounded-full bg-primary text-primary-foreground shadow-lg ring-4 ring-background">
        <Camera class="size-6" />
      </span>
      {shutter.action.label}
    </button>
  {:else}
    <a
      href="/capture"
      aria-label="Capture"
      aria-current={current('/capture') ? 'page' : undefined}
      class="-mt-7 grid size-15 place-items-center rounded-full bg-primary text-primary-foreground shadow-lg ring-4 ring-background"
    >
      <Camera class="size-6" />
    </a>
  {/if}
  <a
    href="/search"
    aria-current={current('/search') ? 'page' : undefined}
    class="grid min-h-11 justify-items-center gap-1 text-xs font-semibold text-muted-foreground aria-[current=page]:text-primary"
  >
    <Search class="size-5" />Search
  </a>
</nav>
