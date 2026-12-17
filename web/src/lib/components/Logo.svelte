<script lang="ts">
  // Light and dark versions of a logo file; the matching one shows with the theme.
  let { kind = 'symbol', class: className = '', alt = 'Penqalam' }: {
    kind?: 'symbol' | 'lockup-stacked'
    class?: string
    alt?: string
  } = $props()
</script>

<img src="/logo/penqalam-{kind}.svg" {alt} class="{className} dark:hidden" />
<img src="/logo/penqalam-{kind}-dark.svg" {alt} class="{className} hidden dark:block" />
