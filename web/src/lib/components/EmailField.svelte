<script lang="ts">
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'

  let { value = $bindable(''), id = 'email', invalid = false, autofocus = false }: {
    value?: string
    id?: string
    invalid?: boolean
    autofocus?: boolean
  } = $props()
</script>

<div class="grid gap-2">
  <Label for={id}>Email</Label>
  <!-- svelte-ignore a11y_autofocus -->
  <Input
    {id}
    name="email"
    type="email"
    autocomplete="email"
    inputmode="email"
    autocapitalize="off"
    spellcheck={false}
    required
    maxlength={254}
    {autofocus}
    aria-invalid={invalid || undefined}
    class="h-11 text-base"
    bind:value
  />
</div>
