<script lang="ts">
  // The email with one question at an hour the reader picks. `offer`: a card after a finished
  // session, shown until it's answered once. Otherwise its section in Settings.
  import { onMount, tick } from 'svelte'
  import { page } from '$app/state'
  import { toast } from 'svelte-sonner'
  import { Button } from '$lib/components/ui/button'
  import { Switch } from '$lib/components/ui/switch'
  import { errorMessage } from '$lib/api'
  import { relogin } from '$lib/relogin'
  import { getReminders, hourName, setReminders, type Reminders } from '$lib/review'

  let { offer = false }: { offer?: boolean } = $props()

  const uid = $props.id()
  const hours = Array.from({ length: 24 }, (_, h) => h)
  let settings = $state<Reminders | null>(null)
  let error = $state('')
  let busy = $state(false)
  let answered = $state<'' | 'yes' | 'no'>('')
  let section = $state<HTMLElement | null>(null)
  let reply = $state<HTMLElement | null>(null)

  onMount(async () => {
    try {
      settings = await getReminders()
    } catch (e) {
      error = errorMessage(e) // the offer just isn't made
    }
    if (offer || page.url.searchParams.get('show') !== 'reminders') return
    await tick()
    section?.scrollIntoView() // from the link in the email
  })

  /**
   * Shows the change at once, and takes it back if it can't be saved. Changes are saved in the
   * order they're made: the arrow keys can go through several hours quickly.
   */
  let saving: Promise<unknown> = Promise.resolve()
  async function change(to: { emailOn?: boolean; hour?: number; hideOffer?: boolean }) {
    if (!settings) return false
    const before = settings
    const { hideOffer: _, ...shown } = to
    settings = { ...before, ...shown, paused: false }
    const save = saving.then(() => setReminders(to))
    saving = save.catch(() => {})
    try {
      const { zoneKnown } = await save
      if (!zoneKnown) toast('We don’t know this device’s time zone, so the email may come at a different hour.')
      return true
    } catch (e) {
      settings = await getReminders().catch(() => before) // what was really saved
      if (!relogin(e)) toast.error(errorMessage(e))
      return false
    }
  }

  async function answer(yes: boolean) {
    busy = true
    const saved = await change(yes ? { emailOn: true, hour: settings?.hour } : { hideOffer: true })
    busy = false
    if (!saved) return
    answered = yes ? 'yes' : 'no'
    await tick()
    reply?.focus() // the buttons are gone
  }
</script>

{#snippet hour(label: string)}
  <label class="flex items-center justify-between gap-3" for="{uid}-hour">
    <span class="font-medium">{label}</span>
    <select
      id="{uid}-hour"
      class="h-11 rounded-md border bg-background px-3 text-base"
      disabled={busy}
      bind:value={
        () => settings?.hour,
        (h) => {
          if (h === undefined || !settings) return
          if (offer) settings.hour = h
          else change({ emailOn: true, hour: h })
        }
      }
    >
      {#each hours as h (h)}<option value={h}>{hourName(h)}</option>{/each}
    </select>
  </label>
{/snippet}

{#snippet sent()}
  <p class="text-sm text-muted-foreground">The email shows one question with its book’s title and author, and is sent by Mailjet.</p>
{/snippet}

{#if offer}
  {#if answered === 'yes' && settings}
    <p bind:this={reply} tabindex="-1" class="mt-10 text-muted-foreground outline-none" role="status">
      You’ll get a question at {hourName(settings.hour)}, on days with something to review. Change it any time in
      <a class="font-medium text-foreground underline underline-offset-4" href="/settings?show=reminders">Settings</a>.
    </p>
  {:else if answered === '' && settings?.offer}
    <section class="mt-10 grid gap-4 rounded-xl border bg-card p-5 text-left" aria-labelledby="{uid}-title">
      <div>
        <h2 id="{uid}-title" class="font-serif text-xl font-medium">Want a nudge tomorrow?</h2>
        <p class="mt-1 text-muted-foreground">One question by email, on days with something to review.</p>
      </div>
      {@render hour('Send it at')}
      <div class="flex flex-wrap gap-2">
        <Button class="h-11 flex-1 px-5 text-base" disabled={busy} onclick={() => answer(true)}>Email me</Button>
        <Button variant="ghost" class="h-11 flex-1 px-5 text-base" disabled={busy} onclick={() => answer(false)}>No thanks</Button>
      </div>
      {@render sent()}
    </section>
  {/if}
{:else if error || !settings || settings.available}
  <section bind:this={section} class="mt-10 scroll-mt-20" aria-labelledby="{uid}-title">
    <h2 id="{uid}-title" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Review reminders</h2>
    {#if error}
      <p class="mt-3 text-sm text-destructive">{error}</p>
    {:else if !settings}
      <div class="mt-3 h-16 animate-pulse rounded-xl border bg-card"></div>
    {:else}
      <div class="mt-3 divide-y rounded-xl border bg-card">
        <label for="{uid}-on" class="flex min-h-16 cursor-pointer items-center justify-between gap-4 px-4 py-3">
          <span>
            <span id="{uid}-label" class="block font-semibold">Email me a question</span>
            <span id="{uid}-when" class="block text-sm text-muted-foreground">Only on days with something to review</span>
          </span>
          <Switch
            id="{uid}-on"
            aria-labelledby="{uid}-label"
            aria-describedby="{uid}-when"
            bind:checked={() => settings!.emailOn, (on) => change({ emailOn: on })}
          />
        </label>
        {#if settings.emailOn}
          <div class="px-4 py-3">{@render hour('Send it at')}</div>
        {/if}
      </div>
      {#if settings.paused}
        <p class="mt-3 text-sm" role="status">Paused, as the last few went unanswered. They start again after your next <a class="font-medium underline underline-offset-4" href="/review">review</a>.</p>
      {/if}
      <div class="mt-3">{@render sent()}</div>
    {/if}
  </section>
{/if}
