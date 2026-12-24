<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { page } from '$app/state'
  import Download from '@lucide/svelte/icons/download'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import ShieldCheck from '@lucide/svelte/icons/shield-check'
  import { toast } from 'svelte-sonner'
  import { errorMessage } from '$lib/api'
  import { appDownload, deviceKind, getKindle, kindleCode, lastSync, openAppLink, readAllAgain, unlinkKindle, type KindleStatus } from '$lib/kindle'
  import { Button } from '$lib/components/ui/button'

  /** The sections above have loaded. */
  let { settled }: { settled: boolean } = $props()

  let status = $state<KindleStatus | null>(null)
  let busy = $state<'' | 'open' | 'all' | 'unlink'>('')
  const device = deviceKind(navigator.userAgent, navigator.maxTouchPoints)
  // Leaving this page for the app proves it's installed.
  let tried = false
  let installed = $state(false)
  // Android came back here because the app isn't installed.
  const missing = $derived(page.url.searchParams.get('kindle') === 'missing' && !installed)
  const needsApp = $derived(!status?.linked || missing)

  // Not worth an error on the page: without a status, the section simply isn't there.
  const load = () => getKindle().then((s) => (status = s), () => {})
  onMount(load)

  // Sent back without the app: go to the install steps, once the page above has its final height.
  let shown = false
  $effect(() => {
    if (!missing || !settled || !status || shown) return
    shown = true
    tick().then(() => document.getElementById('kindle')?.scrollIntoView())
  })

  function visibility() {
    if (document.visibilityState === 'visible') load() // back from the app: show how the import went
    else if (tried) installed = true
  }

  async function open(all = false) {
    busy = all ? 'all' : 'open'
    try {
      if (all) await readAllAgain()
      const { code } = await kindleCode()
      tried = true
      location.href = openAppLink(code, location.origin)
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      busy = ''
    }
  }

  async function unlink() {
    busy = 'unlink'
    try {
      await unlinkKindle()
      await load()
      toast.success('Unlinked. Your imported highlights stay in your library.')
    } catch (e) {
      toast.error(errorMessage(e))
    } finally {
      busy = ''
    }
  }
</script>

<svelte:document onvisibilitychange={visibility} />

{#if status?.enabled}
  <section class="mt-10 scroll-mt-20" id="kindle" aria-labelledby="kindle-title">
    <h2 id="kindle-title" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Kindle</h2>
    <p class="mt-3 text-muted-foreground">
      Bring in your Kindle books, highlights and notes. Sync again whenever you’ve highlighted more.
    </p>
    {#if lastSync(status)}<p class="mt-2 font-medium" data-testid="kindle-last">{lastSync(status)}</p>{/if}

    {#if device === 'android'}
      {#if needsApp}
        <div class="mt-4 rounded-xl border bg-card p-4">
          <p class="font-semibold">{missing ? 'The Penqalam Kindle app isn’t on this phone yet' : 'You need the Penqalam Kindle app'}</p>
          <ol class="mt-2 list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
            <li>Tap <strong class="text-foreground">Get the app</strong>, then open the downloaded file.</li>
            <li>Android warns you because it isn’t from the Play Store. Allow the install.</li>
            <li>Come back here and tap <strong class="text-foreground">Sync Kindle</strong>.</li>
          </ol>
        </div>
      {/if}
      <div class="mt-4 flex flex-wrap gap-3">
        {#if needsApp}
          <Button href={appDownload} class="h-11 px-4 text-base"><Download class="size-4" />Get the app</Button>
        {/if}
        <Button variant={needsApp ? 'outline' : 'default'} class="h-11 px-4 text-base" disabled={!!busy} onclick={() => open()}>
          <RefreshCw class="size-4" />{busy === 'open' ? 'Opening…' : 'Sync Kindle'}
        </Button>
      </div>
    {:else}
      <p class="mt-3 rounded-xl border bg-card p-4 text-sm">
        {device === 'apple' ? 'Importing needs an Android phone for now.' : 'To import, open Penqalam on your Android phone and come to Settings.'}
      </p>
    {/if}
    {#if device === 'android' && status.lastSyncAt}
      <div class="mt-4 rounded-xl border bg-card p-4">
        <p class="font-semibold">Import everything again</p>
        <p class="mt-1 text-sm text-muted-foreground">
          Brings back Kindle books you deleted from Penqalam. Nothing is added twice, and your edits stay.
        </p>
        <Button variant="outline" class="mt-3 h-11 px-4 text-base" disabled={!!busy} onclick={() => open(true)}>
          <RotateCcw class="size-4" />{busy === 'all' ? 'Opening…' : 'Re-import all books'}
        </Button>
      </div>
    {/if}
    {#if device === 'android' && !needsApp}
      <p class="mt-3 text-sm text-muted-foreground">
        New phone, missing Kindle covers, or the app asks for an update? <a class="font-medium text-foreground underline underline-offset-4" href={appDownload}>Get the app</a>.
      </p>
    {/if}
    {#if status.linked}
      <Button variant="ghost" class="mt-2 h-11 px-4 text-base text-muted-foreground" disabled={!!busy} onclick={unlink}>
        {busy === 'unlink' ? 'Unlinking…' : 'Unlink the app'}
      </Button>
    {/if}

    <p class="mt-3 flex items-start gap-2 text-sm text-muted-foreground">
      <ShieldCheck class="mt-0.5 size-4 shrink-0" />
      <span>You sign in on Amazon’s own page, on your phone. Penqalam never receives your Amazon password.</span>
    </p>
  </section>
{/if}
