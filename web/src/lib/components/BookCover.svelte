<script lang="ts">
  // A book's cover: the catalog image through our proxy, or a plain cloth-coloured cover with
  // the title when there is no image (or it fails to load). Books whose info couldn't be
  // fetched carry an alert badge; tapping it tries again, with a loader over the cover.
  import CircleAlert from '@lucide/svelte/icons/circle-alert'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import * as Tooltip from '$lib/components/ui/tooltip'
  import { coverURL, type CoverSize } from '$lib/books'
  import { cn } from '$lib/utils'

  type CoverBook = {
    title: string
    authors?: string[]
    coverKey?: string
    coverColor?: string
    infoMissing?: boolean
  }

  let {
    book,
    size = 'M',
    href,
    loading = false,
    onrefresh,
    class: className,
  }: {
    book: CoverBook
    size?: CoverSize
    /** Makes the cover a link (the badge stays a separate button beside it). */
    href?: string
    loading?: boolean
    onrefresh?: () => void
    class?: string
  } = $props()

  const src = $derived(coverURL(book.coverKey, size))
  let failed = $state<string | null>(null) // the src that failed to load
  let loaded = $state<string | null>(null)
  const showImage = $derived(!!src && failed !== src)

  const titleSize = { S: 'text-[0.55rem] leading-tight p-1', M: 'text-sm leading-snug p-2.5', L: 'text-xl leading-snug p-4' }
</script>

{#snippet face()}
  <div
    class="relative aspect-[2/3] w-full overflow-hidden rounded-[3px] shadow-[0_1px_2px_rgb(0_0_0/0.18),0_4px_12px_-4px_rgb(0_0_0/0.25)]"
    style:background-color={book.coverColor || 'var(--subtle)'}
    class:ring-1={!book.coverColor}
    class:ring-border={!book.coverColor}
  >
    {#if !showImage || loaded !== src}
      <!-- Cloth cover, also shown while the image loads. -->
      <!-- Books in the library have a cloth colour; catalog results without a cover get a plain
           paper placeholder instead. -->
      <div class={cn('flex h-full flex-col justify-between', book.coverColor ? 'text-[#F7F1E6]' : 'text-muted-foreground', titleSize[size])}>
        <span class="line-clamp-5 font-serif font-medium">{book.title}</span>
        {#if size !== 'S' && book.authors?.length}
          <span class="line-clamp-2 text-[0.7em] opacity-80">{book.authors[0]}</span>
        {/if}
      </div>
      <!-- A spine shadow, so the block reads as a book. -->
      <div class="pointer-events-none absolute inset-y-0 left-0 w-[6%] bg-black/15"></div>
    {/if}
    {#if showImage}
      <img
        {src}
        alt=""
        loading="lazy"
        decoding="async"
        class={cn('absolute inset-0 size-full object-cover transition-opacity', loaded === src ? 'opacity-100' : 'opacity-0')}
        onload={() => (loaded = src)}
        onerror={() => (failed = src)}
      />
    {/if}
    {#if loading}
      <div class="absolute inset-0 grid place-items-center bg-background/70 backdrop-blur-[1px]" role="status">
        <LoaderCircle class={cn('animate-spin text-primary', size === 'S' ? 'size-4' : 'size-7')} />
        <span class="sr-only">Fetching book info</span>
      </div>
    {/if}
  </div>
{/snippet}

<div class={cn('relative', className)}>
  {#if href}
    <a {href} class="block rounded-[3px] focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none" aria-label={book.title}>
      {@render face()}
    </a>
  {:else}
    {@render face()}
  {/if}

  {#if book.infoMissing && onrefresh && !loading}
    <Tooltip.Root>
      <Tooltip.Trigger
        onclick={onrefresh}
        aria-label="Failed to fetch book info. Try again"
        class={cn(
          'absolute grid place-items-center rounded-full bg-background text-destructive shadow-md ring-1 ring-border transition-transform hover:scale-110 focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none',
          size === 'S' ? '-top-1.5 -right-1.5 size-6' : '-top-2 -right-2 size-9',
        )}
      >
        <CircleAlert class={size === 'S' ? 'size-4' : 'size-5'} />
      </Tooltip.Trigger>
      <Tooltip.Content>Failed to fetch book info</Tooltip.Content>
    </Tooltip.Root>
  {/if}
</div>
