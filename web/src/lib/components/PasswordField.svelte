<script lang="ts">
  import Eye from '@lucide/svelte/icons/eye'
  import EyeOff from '@lucide/svelte/icons/eye-off'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'

  let {
    value = $bindable(''),
    id = 'password',
    label = 'Password',
    autocomplete = 'current-password',
    hint = '',
    invalid = false,
  }: {
    value?: string
    id?: string
    label?: string
    autocomplete?: 'current-password' | 'new-password'
    hint?: string
    invalid?: boolean
  } = $props()

  let visible = $state(false)
</script>

<div class="grid gap-2">
  <Label for={id}>{label}</Label>
  <div class="relative">
    <Input
      {id}
      name={id}
      type={visible ? 'text' : 'password'}
      {autocomplete}
      required
      minlength={autocomplete === 'new-password' ? 8 : undefined}
      maxlength={128}
      aria-invalid={invalid || undefined}
      aria-describedby={hint ? `${id}-hint` : undefined}
      class="h-11 pr-11 text-base"
      bind:value
    />
    <button
      type="button"
      class="absolute inset-y-0 right-0 grid w-11 place-items-center rounded-r-md text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
      aria-label={visible ? 'Hide password' : 'Show password'}
      aria-pressed={visible}
      onclick={() => (visible = !visible)}
    >
      {#if visible}<EyeOff class="size-4" />{:else}<Eye class="size-4" />{/if}
    </button>
  </div>
  {#if hint}<p id="{id}-hint" class="text-sm text-muted-foreground">{hint}</p>{/if}
</div>
