<script lang="ts">
  // A real app screenshot inside a hand-inked phone outline, over a watercolour wash. A generic
  // phone shape, drawn rather than photographed, so the screenshot reads as an illustration. The
  // inked outline (art/bezel.webp) is pre-rendered from an SVG drawn on a 340 × 629 grid.
  import Wash from './Wash.svelte'
  import bezel from './art/bezel.webp'
  import type { Tint } from './content'

  let { src, alt, tint, variant = 0, tilt = 0, eager = false }: {
    src: string
    alt: string
    tint: Tint
    variant?: number
    tilt?: number
    eager?: boolean
  } = $props()
</script>

<figure class="ink-phone" style="--tilt: {tilt}deg">
  <Wash {tint} {variant} class="phone-wash" />
  <div class="device">
    <img class="screen" {src} {alt} width="640" height="1216" loading={eager ? 'eager' : 'lazy'} decoding="async" draggable="false" />
    <img class="bezel" src={bezel} alt="" width="720" height="1306" draggable="false" />
  </div>
</figure>

<style>
  .ink-phone {
    position: relative;
    margin: 0;
    height: 100%;
    aspect-ratio: 340 / 629;
    transform: rotate(var(--tilt));
  }
  .ink-phone :global(.phone-wash) { left: -62%; top: -18%; width: 224%; height: 136%; }
  .device { position: absolute; inset: 0; }
  /* The screen sits inside the inked bezel: 14 units in from the sides, 18 from top and bottom. */
  .screen {
    position: absolute;
    left: 4.12%; top: 2.86%; width: 91.76%; height: 94.28%;
    border-radius: 9% / 4.7%;
    object-fit: cover;
    background: #faf7f2;
    user-select: none;
  }
  /* The outline image has 10 grid units of room around the 340 × 629 phone. */
  .bezel { position: absolute; left: -2.94%; top: -1.59%; width: 105.88%; height: 103.82%; max-width: none; user-select: none; }
</style>
