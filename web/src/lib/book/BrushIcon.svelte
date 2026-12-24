<script lang="ts">
  // Ink-drawn icons for what the app can't show in a screenshot, in the same hand as InkPhone.
  import type { IconName } from './content'
  let { name, class: className = '' }: { name: IconName; class?: string } = $props()

  const paths: Record<IconName, string[]> = {
    phone: ['M26 6h12a5 5 0 0 1 5 5v42a5 5 0 0 1-5 5H26a5 5 0 0 1-5-5V11a5 5 0 0 1 5-5Z', 'M29 52h6'],
    ereader: ['M17 5h30a5 5 0 0 1 5 5v44a5 5 0 0 1-5 5H17a5 5 0 0 1-5-5V10a5 5 0 0 1 5-5Z', 'M18 11h28v37H18Z', 'M23 19h18M23 26h18M23 33h18M23 40h10', 'M29 53.5h6'],
    tablet: ['M16 8h32a5 5 0 0 1 5 5v38a5 5 0 0 1-5 5H16a5 5 0 0 1-5-5V13a5 5 0 0 1 5-5Z', 'M29 51h6'],
    laptop: ['M15 13h34a3 3 0 0 1 3 3v26H12V16a3 3 0 0 1 3-3Z', 'M5 46h54l-4 6H9Z'],
    house: ['M8 31 32 11l24 20', 'M15 26v29h34V26', 'M27 55V41h10v14'],
    server: ['M14 10h36a3 3 0 0 1 3 3v12a3 3 0 0 1-3 3H14a3 3 0 0 1-3-3V13a3 3 0 0 1 3-3Z', 'M14 32h36a3 3 0 0 1 3 3v12a3 3 0 0 1-3 3H14a3 3 0 0 1-3-3V35a3 3 0 0 1 3-3Z', 'M30 19h15M30 41h15', 'M32 50v6M22 57h20', 'M19 19h.5M19 41h.5'],
    'file-md': ['M16 6h22l11 11v41H16Z', 'M38 6v11h11', 'M22 46V32l5 6 5-6v14', 'M40 32v14M36 42l4 4 4-4'],
    'file-csv': ['M16 6h22l11 11v41H16Z', 'M38 6v11h11', 'M22 28h21M22 36h21M22 44h21M22 52h21', 'M30 28v24'],
    box: ['M8 26 32 16l24 10-24 10Z', 'M8 26v22l24 10 24-10V26', 'M32 36v22', 'M8 26 2 18l24-9 6 7M56 26l6-8-24-9-6 7'],
    shield: ['M32 6l20 7v17c0 14-9 23-20 28-11-5-20-14-20-28V13Z', 'M23 31l7 7 12-13'],
    scales: ['M32 9v46', 'M21 55h22', 'M11 17h42', 'M11 17 4 34M11 17l7 17M53 17l-7 17M53 17l7 17', 'M3 34c2 6 14 6 16 0ZM45 34c2 6 14 6 16 0Z'],
  }
</script>

<svg class="brush-icon {className}" viewBox="0 0 64 64" aria-hidden="true" focusable="false">
  <g filter="url(#ink-rough-sm)" fill="none" stroke="#1B1B20" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round">
    {#each paths[name] as d, i (i)}<path {d} />{/each}
  </g>
</svg>

<style>
  .brush-icon { display: block; overflow: visible; }
</style>
