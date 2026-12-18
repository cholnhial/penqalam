<!-- The SVG filter that gives the brush icons their hand-inked wobble, rendered once. Its units
     follow the icons' 64-wide viewBox. The phone outline and washes are pre-rendered images. -->
<svg class="ink-defs" width="0" height="0" aria-hidden="true" focusable="false">
  <defs>
    <filter id="ink-rough-sm" x="-10%" y="-10%" width="120%" height="120%">
      <feTurbulence type="fractalNoise" baseFrequency="0.09" numOctaves="2" seed="5" result="n" />
      <feDisplacementMap in="SourceGraphic" in2="n" scale="1.8" xChannelSelector="R" yChannelSelector="G" />
    </filter>
  </defs>
</svg>

<style>
  .ink-defs { position: absolute; width: 0; height: 0; overflow: hidden; }
</style>
