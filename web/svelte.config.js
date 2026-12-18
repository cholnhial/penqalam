import adapter from '@sveltejs/adapter-static'
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte'

/** @type {import('@sveltejs/kit').Config} */
export default {
  preprocess: vitePreprocess(),
  kit: {
    // A static single-page app with one prerendered page: the book at / is real HTML
    // (index.html) for visitors and search engines; every other route is client-rendered from
    // the spa.html shell, which the Go binary serves for client-side routes.
    adapter: adapter({ pages: 'dist', assets: 'dist', fallback: 'spa.html', strict: true }),
    prerender: { entries: ['/'], crawl: false },
  },
}
