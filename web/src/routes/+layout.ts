// A client-only single-page app: no server rendering, no prerendering. The Go server serves
// the fallback spa.html for every route except /, the prerendered book (routes/+page.ts).
export const ssr = false
export const prerender = false
