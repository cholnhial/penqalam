<script lang="ts">
  import { goto } from '$app/navigation'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import Laptop from '@lucide/svelte/icons/laptop'
  import LogOut from '@lucide/svelte/icons/log-out'
  import Moon from '@lucide/svelte/icons/moon'
  import Sun from '@lucide/svelte/icons/sun'
  import { toast } from 'svelte-sonner'
  import { errorMessage } from '$lib/api'
  import { session, signOut } from '$lib/session.svelte'
  import { setTheme, theme, type ThemeChoice } from '$lib/theme.svelte'
  import { Button } from '$lib/components/ui/button'

  const themes: { value: ThemeChoice; label: string; icon: typeof Sun }[] = [
    { value: 'system', label: 'System', icon: Laptop },
    { value: 'light', label: 'Light', icon: Sun },
    { value: 'dark', label: 'Dark', icon: Moon },
  ]

  let signingOut = $state(false)

  async function logout() {
    signingOut = true
    try {
      await signOut()
      await goto('/login', { replaceState: true })
    } catch (e) {
      toast.error(errorMessage(e))
      signingOut = false
    }
  }
</script>

<svelte:head><title>Settings · Penqalam</title></svelte:head>

<h1 class="font-serif text-3xl font-semibold md:text-4xl">Settings</h1>

<section class="mt-8" aria-labelledby="appearance">
  <h2 id="appearance" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Appearance</h2>
  <div role="radiogroup" aria-label="Theme" class="mt-3 grid grid-cols-3 gap-1 rounded-xl border bg-card p-1">
    {#each themes as t (t.value)}
      <button
        type="button"
        role="radio"
        aria-checked={theme.choice === t.value}
        class="flex min-h-11 items-center justify-center gap-2 rounded-lg text-sm font-semibold text-muted-foreground transition-colors hover:text-foreground aria-checked:bg-muted aria-checked:text-primary aria-checked:ring-1 aria-checked:ring-border"
        onclick={() => setTheme(t.value)}
      >
        <t.icon class="size-4" />{t.label}
      </button>
    {/each}
  </div>
</section>

<section class="mt-10" aria-labelledby="account">
  <h2 id="account" class="text-sm font-semibold tracking-wide text-muted-foreground uppercase">Account</h2>
  <div class="mt-3 divide-y rounded-xl border bg-card">
    <div class="flex items-center justify-between gap-4 px-4 py-3">
      <div class="min-w-0">
        <div class="text-sm text-muted-foreground">Email</div>
        <div class="truncate font-medium">{session.user?.email}</div>
      </div>
      {#if session.user?.emailVerified}
        <span class="flex shrink-0 items-center gap-1.5 text-sm text-muted-foreground">
          <CircleCheck class="size-4 text-primary" />Confirmed
        </span>
      {/if}
    </div>
  </div>
  <Button variant="outline" class="mt-4 h-11 px-4 text-base" disabled={signingOut} onclick={logout}>
    <LogOut class="size-4" />{signingOut ? 'Signing out…' : 'Sign out'}
  </Button>
</section>
