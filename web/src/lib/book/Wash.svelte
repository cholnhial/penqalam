<script lang="ts">
  // A watercolour wash behind a drawing: a pre-rendered bleeding blob (art/wash-*.webp, made
  // from an SVG turbulence filter) used as a mask over one tint. Baked once, because live SVG
  // filters inside turning 3D pages paint too slowly on phones.
  import type { Tint } from './content'
  import w0 from './art/wash-0.webp'
  import w1 from './art/wash-1.webp'
  import w2 from './art/wash-2.webp'

  let { tint, variant = 0, class: className = '' }: { tint: Tint; variant?: number; class?: string } = $props()
  const masks = [w0, w1, w2]
</script>

<div class="wash wash-{tint} {className}" style:--mask="url({masks[variant % masks.length]})" aria-hidden="true"></div>

<style>
  /* The mask image has 15% bleed room on each side of the blob. */
  .wash {
    position: absolute;
    pointer-events: none;
    background: var(--wash);
    opacity: var(--wash-o);
    -webkit-mask: var(--mask) center / 100% 100% no-repeat;
    mask: var(--mask) center / 100% 100% no-repeat;
  }
  .wash-pen { --wash: #2b56c9; --wash-o: 0.3; }
  .wash-qalam { --wash: #a3283c; --wash-o: 0.26; }
  .wash-yellow { --wash: #e9c12f; --wash-o: 0.66; }
</style>
