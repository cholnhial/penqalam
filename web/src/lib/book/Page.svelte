<script lang="ts">
  // One page of the book, drawn on a leaf's face or a base page. Sizes are in container units
  // of the page (cqi, cqh), so the type scales with the book.
  import InkPhone from './InkPhone.svelte'
  import BrushIcon from './BrushIcon.svelte'
  import Wash from './Wash.svelte'
  import { contact, lede, repo, title } from './content'
  import type { Feature, Page } from './pages'

  export type Entry = { id: string; label: string; folio: number | null; view: number }

  let { page, side, contents, onjump, eager = false }: {
    page: Page
    side: 'left' | 'right' | 'single'
    contents: Entry[]
    onjump: (view: number) => void
    eager?: boolean
  } = $props()

  // Features alternate tilt and wash shape so neighbouring spreads don't repeat.
  const featureIndex = (f: Feature) => contents.findIndex((c) => c.id === f.id)
  const tiltOf = (f: Feature) => (featureIndex(f) % 2 ? 1.6 : -1.8)
  const legalLinks = [
    { href: '/?read=privacy', text: 'Privacy' },
    { href: '/?read=terms', text: 'Terms' },
  ]
  // The cloth cover's foil mark: the Penqalam symbol (two offset bars) in one colour.
  const symbol = [
    'M28 134H184A12 12 0 0 1 196 146V198A12 12 0 0 1 184 210H28A12 12 0 0 1 16 198V146A12 12 0 0 1 28 134Z',
    'M72 50H224A12 12 0 0 1 236 62V110A12 12 0 0 1 224 122H72A12 12 0 0 1 60 110V62A12 12 0 0 1 72 50Z',
  ]
</script>

{#snippet art(f: Feature)}
  {#if f.art.kind === 'shot'}
    <InkPhone src={f.art.src} alt={f.art.alt} tint={f.art.tint} variant={featureIndex(f)} tilt={tiltOf(f)} {eager} />
  {:else}
    <div class="icons icons-{f.art.icons.length}" role="img" aria-label={f.art.alt}>
      <Wash tint={f.art.tint} variant={featureIndex(f)} class="icons-wash" />
      {#each f.art.icons as name, i (name)}
        <BrushIcon {name} class="icon icon-{i}" />
      {/each}
    </div>
  {/if}
{/snippet}

{#snippet words(f: Feature)}
  <h2 class="title">{f.title}</h2>
  <div class="prose">
    {#each f.body as p, i (i)}<p>{p}</p>{/each}
  </div>
  {#if f.link}
    <a class="more" href={f.link.href} rel="noopener">{f.link.text}</a>
  {/if}
{/snippet}

{#snippet colophon()}
  <p class="colophon">
    <a href={repo} rel="noopener">Open source</a>
    {#each legalLinks as l (l.href)}<span aria-hidden="true">·</span><a href={l.href}>{l.text}</a>{/each}
    <span aria-hidden="true">·</span><a href="mailto:{contact}">{contact}</a>
  </p>
{/snippet}

<div class="page {side} kind-{page.kind}">
  {#if page.kind === 'cover'}
    <div class="cover">
      <svg class="foil-mark" viewBox="0 0 256 256" aria-hidden="true" focusable="false">
        <g transform="translate(-6.89 -11.17) scale(1.0705)">{#each symbol as d (d)}<path {d} />{/each}</g>
      </svg>
      <h1 class="cover-title">
        <span class="cover-name">Penqalam</span>
        <span class="cover-sub">{title}</span>
      </h1>
      <p class="cover-lede">{lede}</p>
      <p class="cover-foot">memories in ink</p>
    </div>
  {:else if page.kind === 'endpaper'}
    <div class="endpaper">
      {#if page.at === 'back'}
        <div class="label">
          <img class="lockup" src="/logo/penqalam-lockup-stacked.svg" alt="Penqalam, memories in ink" width="160" height="120" loading="lazy" />
          {@render colophon()}
          <p class="made">Made by Chol Nhial Chol.</p>
        </div>
      {/if}
    </div>
  {:else if page.kind === 'contents'}
    <div class="body">
      <h2 class="title">Contents</h2>
      <ol class="toc">
        {#each contents as c (c.id)}
          <li>
            <button type="button" onclick={() => onjump(c.view)}>
              <span class="toc-label">{c.label}</span>
              <span class="toc-folio">{c.folio}</span>
            </button>
          </li>
        {/each}
      </ol>
      <p class="toc-hint">
        {side === 'single' ? 'Swipe to turn the page, or tap its edge.' : 'Turn a page by dragging its corner, scrolling, or with the arrow keys.'}
      </p>
    </div>
  {:else if page.kind === 'art'}
    <div class="art">{@render art(page.feature)}</div>
  {:else if page.kind === 'text'}
    <div class="body text">{@render words(page.feature)}</div>
  {:else if page.kind === 'feature'}
    <div class="body one">
      <div class="art art-small">{@render art(page.feature)}</div>
      {@render words(page.feature)}
    </div>
  {:else if page.kind === 'legal'}
    <div class="body legal">
      {#if page.part === 0}
        <BrushIcon name={page.legal.icon} class="legal-icon" />
        <h2 class="title">{page.legal.title}</h2>
        <p class="updated">{page.legal.updated}</p>
      {/if}
      {#each page.legal.columns[page.part] as s (s.heading)}
        <h3>{s.heading}</h3>
        {#each s.text as t, i (i)}<p>{t}</p>{/each}
      {/each}
    </div>
  {:else if page.kind === 'end'}
    <div class="body end">
      <h2 class="title">Start your shelf</h2>
      <p class="end-lede">Free, and yours to take with you. All it takes is an email address and a password.</p>
      <div class="actions">
        <a class="btn primary" href="/register">Create a free account</a>
        <a class="btn" href="/login">Log in</a>
      </div>
      {#if side === 'single'}{@render colophon()}{/if}
    </div>
  {/if}
  {#if page.folio !== null}<p class="folio" aria-hidden="true">{page.folio}</p>{/if}
</div>

<style>
  .page {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    container-type: size;
    overflow: hidden;
    background-color: var(--pg);
    background-image: var(--grain);
    color: var(--pg-ink);
  }
  /* The gutter: paper curving into the spine. */
  .page::after {
    content: '';
    position: absolute;
    inset: 0;
    pointer-events: none;
  }
  .left::after { background: linear-gradient(to left, rgb(70 50 30 / 0.16), rgb(70 50 30 / 0.04) 4%, transparent 10%); }
  .right::after { background: linear-gradient(to right, rgb(70 50 30 / 0.18), rgb(70 50 30 / 0.05) 4%, transparent 10%); }
  .single::after { background: linear-gradient(to right, rgb(70 50 30 / 0.12), transparent 4%); }

  .body {
    position: relative;
    flex: 1;
    min-height: 0;
    padding: 10cqh 11cqi 0;
    overflow-y: auto;
    overscroll-behavior: contain;
    scrollbar-width: none;
    /* A scroll container resets touch-action, so say it again: vertical scrolling and zoom are
       the browser's, a sideways swipe turns the page. */
    touch-action: pan-y pinch-zoom;
  }
  /* A page with more to read fades at its foot until it's scrolled to the end. Where the page
     doesn't scroll, the scroll timeline is inactive and nothing fades. */
  @property --fade { syntax: '<length>'; inherits: false; initial-value: 0px; }
  @keyframes -global-pq-fade { from { --fade: 2.75rem; } to { --fade: 0px; } }
  @supports (animation-timeline: scroll()) {
    .body {
      animation: pq-fade linear both;
      animation-timeline: scroll(self);
      mask-image: linear-gradient(to bottom, #000 calc(100% - var(--fade)), transparent);
    }
  }
  .single .body { padding: 6cqh 7.5cqi 0; }
  .folio {
    position: relative;
    margin: 0;
    padding: 1.5cqh 0 4cqh;
    text-align: center;
    font-family: var(--font-serif);
    font-size: max(0.75rem, 2.3cqi);
    color: var(--pg-muted);
    font-variant-numeric: oldstyle-nums;
  }

  .title {
    margin: 0;
    font-family: var(--font-serif);
    font-weight: 600;
    font-size: clamp(1.55rem, 7.4cqi, 3.4rem);
    line-height: 1.04;
    letter-spacing: -0.022em;
    text-wrap: balance;
    font-variation-settings: 'SOFT' 0, 'WONK' 0;
  }
  .prose p, .end-lede {
    margin: 0.85em 0 0;
    font-size: clamp(1rem, 3.3cqi, 1.22rem);
    line-height: 1.6;
    text-wrap: pretty;
  }
  .prose { margin-top: 0.6em; }
  .text, .end { display: flex; flex-direction: column; justify-content: center; padding-top: 6cqh; padding-bottom: 10cqh; }
  .more, .colophon a, .toc button { color: inherit; }
  .more {
    display: inline-block;
    margin-top: 1.1em;
    font-weight: 600;
    font-size: clamp(1rem, 3.1cqi, 1.15rem);
    color: var(--pg-pen);
    text-decoration: underline;
    text-underline-offset: 0.25em;
    text-decoration-thickness: 1.5px;
  }

  /* Art pages: the illustration centred on the page, slightly turned as if laid down by hand. */
  .art {
    position: relative;
    flex: 1;
    display: grid;
    place-items: center;
    padding: 11cqh 0 7cqh;
    min-height: 0;
  }
  .art-small { flex: none; height: 35cqh; padding: 0; margin: 1cqh 0 4.5cqh; }
  @container (max-height: 600px) {
    .art-small { height: 29cqh; margin-bottom: 3.5cqh; }
    .single .body { padding-top: 4.5cqh; }
    .single .toc button { padding: 0.28em 0; }
  }
  .icons {
    position: relative;
    display: flex;
    align-items: flex-end;
    justify-content: center;
    gap: 6cqi;
    width: 78cqi;
  }
  .art-small .icons { width: 70cqi; height: 100%; align-items: center; }
  .icons :global(.icons-wash) { left: -22%; top: -60%; width: 144%; height: 220%; }
  .art-small .icons :global(.icons-wash) { left: -10%; top: -12%; width: 120%; height: 124%; }
  .icons :global(.icon) { position: relative; width: 26cqi; height: auto; }
  .icons-2 :global(.icon-0) { width: 36cqi; }
  .icons-2 :global(.icon-1) { width: 28cqi; transform: translateY(-8cqi); }
  .icons-3 :global(.icon-0) { width: 19cqi; }
  .icons-3 :global(.icon-1) { width: 32cqi; transform: translateY(-5cqi); }
  .icons-3 :global(.icon-2) { width: 26cqi; }
  .art-small .icons { gap: 4cqi; }
  .art-small .icons :global(.icon) { max-height: 30cqh; }

  /* The cloth cover. */
  .kind-cover { background-color: #8a1c2e; background-image: var(--cloth); color: #ecd3a0; }
  .kind-cover::after {
    background: linear-gradient(to right, rgb(0 0 0 / 0.35), rgb(0 0 0 / 0.08) 3%, rgb(255 255 255 / 0.06) 5.5%, transparent 7%);
  }
  .cover {
    position: relative;
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 16cqh 12cqi 7cqh;
    text-align: center;
  }
  .foil-mark { width: 22cqi; height: auto; fill: currentColor; opacity: 0.95; }
  .cover-title { margin: 7cqh 0 0; font-weight: inherit; }
  .cover-name {
    display: block;
    font-family: var(--font-serif);
    font-weight: 600;
    font-size: clamp(2.6rem, 15cqi, 6.5rem);
    line-height: 0.95;
    letter-spacing: -0.03em;
    font-variation-settings: 'SOFT' 0, 'WONK' 0;
  }
  .cover-sub {
    display: block;
    margin-top: 3cqh;
    font-family: var(--font-serif);
    font-style: italic;
    font-weight: 450;
    font-size: clamp(1.15rem, 5.4cqi, 2.2rem);
    line-height: 1.15;
  }
  .cover-lede {
    max-width: 30ch;
    margin: auto 0 0;
    font-size: clamp(0.95rem, 3.3cqi, 1.2rem);
    line-height: 1.5;
    color: #f3e3c4;
    text-wrap: balance;
  }
  .cover-foot {
    margin: 4cqh 0 0;
    font-family: var(--font-serif);
    font-size: max(0.8rem, 2.6cqi);
    letter-spacing: 0.01em;
    opacity: 0.85;
  }

  /* Endpapers: a field of pen blue, patterned with the logo's two bars. */
  .kind-endpaper { background-color: #1d3f9e; background-image: var(--endpaper); }
  .endpaper { flex: 1; display: grid; place-items: center; padding: 10cqi; }
  .label {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 3.5cqh;
    width: 70cqi;
    padding: 8cqh 6cqi;
    background: var(--pg);
    border-radius: 2px;
    text-align: center;
  }
  .lockup { width: 36cqi; height: auto; }
  .made { margin: 0; font-size: max(0.8rem, 2.6cqi); color: var(--pg-muted); }

  .colophon {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 0.35em 0.6em;
    margin: 0;
    font-size: max(0.875rem, 2.7cqi);
    line-height: 1.5;
  }
  .colophon a { text-decoration: underline; text-underline-offset: 0.2em; text-decoration-color: rgb(27 27 32 / 0.35); }
  .colophon span { color: var(--pg-muted); }

  /* Contents. */
  .toc { margin: 2.5cqh 0 0; padding: 0; list-style: none; }
  .toc button {
    display: flex;
    width: 100%;
    align-items: baseline;
    gap: 1em;
    padding: 0.26em 0;
    background: none;
    border: 0;
    font: inherit;
    font-size: clamp(1rem, 3.3cqi, 1.2rem);
    text-align: left;
    cursor: pointer;
  }
  .toc-label { flex: 1; }
  .toc button:hover .toc-label { text-decoration: underline; text-underline-offset: 0.22em; text-decoration-thickness: 1.5px; }
  .toc-folio { font-family: var(--font-serif); color: var(--pg-muted); font-variant-numeric: oldstyle-nums; }
  .toc-hint { margin: 2.5cqh 0 0; font-size: max(0.875rem, 2.7cqi); line-height: 1.5; color: var(--pg-muted); }
  .single .toc button { padding: 0.32em 0; }

  /* Privacy and Terms. */
  .legal h3 {
    margin: 1.5em 0 0;
    font-family: var(--font-serif);
    font-weight: 600;
    font-size: clamp(1.05rem, 3.9cqi, 1.4rem);
    line-height: 1.2;
  }
  .legal h3:first-child { margin-top: 0; }
  .legal p { margin: 0.5em 0 0; font-size: clamp(0.9375rem, 2.95cqi, 1.06rem); line-height: 1.55; text-wrap: pretty; }
  .legal p.updated { margin-top: 0.6em; color: var(--pg-muted); }
  .legal :global(.legal-icon) { width: 13cqi; height: auto; margin-bottom: 3cqh; }
  .legal .title { font-size: clamp(1.45rem, 6.4cqi, 2.8rem); }
  .legal .title + .updated + h3 { margin-top: 1.4em; }

  /* The end: the one place the book asks for something. */
  .single .end { justify-content: flex-start; padding-top: 14cqh; padding-bottom: 0; }
  .actions { display: flex; flex-wrap: wrap; gap: 0.75rem; margin-top: 2em; }
  .btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-height: 2.9rem;
    padding: 0 1.25rem;
    border-radius: 0.5rem;
    font-weight: 600;
    font-size: 1rem;
    text-decoration: none;
    color: var(--pg-ink);
    background: rgb(27 27 32 / 0.07);
    transition: background-color 0.15s, transform 0.15s;
  }
  .btn:hover { background: rgb(27 27 32 / 0.12); }
  .btn.primary { color: #fff; background: var(--pg-pen); }
  .btn.primary:hover { background: #1a43ad; }
  .btn:active { transform: translateY(1px); }
  .single .end .colophon { margin-top: auto; padding: 3em 0 1em; justify-content: flex-start; }

  .page :global(a:focus-visible), .page button:focus-visible {
    outline: 2px solid var(--pg-pen);
    outline-offset: 3px;
    border-radius: 3px;
  }
</style>
