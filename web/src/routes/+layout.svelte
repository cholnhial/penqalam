<script lang="ts">
  import '../app.css'
  import { onMount } from 'svelte'
  import { Toaster } from '$lib/components/ui/sonner'
  import * as Tooltip from '$lib/components/ui/tooltip'
  import { initTheme } from '$lib/theme.svelte'

  let { children } = $props()

  onMount(initTheme)
</script>

<Tooltip.Provider delayDuration={200}>
  {@render children()}
</Tooltip.Provider>
<Toaster position="top-center" />
