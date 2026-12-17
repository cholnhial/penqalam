<script lang="ts">
  import '../app.css'
  import { onMount } from 'svelte'
  import { Toaster } from '$lib/components/ui/sonner'
  import { initTheme } from '$lib/theme.svelte'

  let { children } = $props()

  onMount(initTheme)
</script>

{@render children()}
<Toaster position="top-center" />
