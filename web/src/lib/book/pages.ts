// Turns the book's units into pages, views and leaves for Book.svelte. On a wide screen each
// view is a two-page spread; on a phone each view is one page. See flip.ts for how leaves turn.
import type { Unit } from './content'

export type Feature = Extract<Unit, { kind: 'feature' }>
export type Legal = Extract<Unit, { kind: 'legal' }>
export type Mode = 'spread' | 'single'

type PageDef =
  | { kind: 'cover' }
  | { kind: 'endpaper'; at: 'front' | 'back' }
  | { kind: 'contents' }
  | { kind: 'art'; feature: Feature }
  | { kind: 'text'; feature: Feature }
  | { kind: 'feature'; feature: Feature }
  | { kind: 'legal'; legal: Legal; part: 0 | 1 }
  | { kind: 'end' }

/** A page: what it shows, the unit it belongs to, and its printed number (folio). */
export type Page = PageDef & { key: string; unit: string; folio: number | null }

export type Layout = {
  mode: Mode
  /** [left, right] on a spread, [page] on a phone. */
  views: (Page | null)[][]
  /** Leaf i turns between view i and view i+1. A phone page's back is blank paper (null). */
  leaves: { front: Page | null; back: Page | null }[]
  /** Pages that never turn: the first view's left page and the last view's right page. */
  base: { left: Page | null; right: Page | null }
  /** The view each unit opens at. */
  viewOf: Record<string, number>
}

export function layout(units: Unit[], mode: Mode): Layout {
  const views: (PageDef & { unit: string })[][] = []
  const at = (unit: string, ...pages: (PageDef | null)[]) =>
    views.push(pages.map((p) => (p ? { ...p, unit } : (null as never))))

  for (const u of units) {
    if (u.kind === 'cover') {
      if (mode === 'spread') {
        at(u.id, null, { kind: 'cover' })
        at(u.id, { kind: 'endpaper', at: 'front' }, { kind: 'contents' })
      } else {
        at(u.id, { kind: 'cover' })
        at(u.id, { kind: 'contents' })
      }
    } else if (u.kind === 'feature') {
      if (mode === 'spread') at(u.id, { kind: 'art', feature: u }, { kind: 'text', feature: u })
      else at(u.id, { kind: 'feature', feature: u })
    } else if (u.kind === 'legal') {
      const a = { kind: 'legal', legal: u, part: 0 } as const
      const b = { kind: 'legal', legal: u, part: 1 } as const
      if (mode === 'spread') at(u.id, a, b)
      else (at(u.id, a), at(u.id, b))
    } else {
      if (mode === 'spread') at(u.id, { kind: 'end' }, { kind: 'endpaper', at: 'back' })
      else at(u.id, { kind: 'end' })
    }
  }

  // Number the pages from the contents page, skipping the cover and endpapers.
  let n = 0
  const numbered: (Page | null)[][] = views.map((v, vi) =>
    v.map((p, pi) => {
      if (!p) return null
      const plain = p.kind === 'cover' || p.kind === 'endpaper'
      if (!plain) n++
      return { ...p, key: `${vi}-${pi}`, folio: plain ? null : n }
    }),
  )

  const viewOf: Record<string, number> = {}
  numbered.forEach((v, i) => {
    const unit = v.find((p) => p)?.unit
    // The cover unit opens at the cover itself, not at the contents.
    if (unit && !(unit in viewOf)) viewOf[unit] = i
  })

  const last = numbered.length - 1
  if (mode === 'spread') {
    return {
      mode,
      views: numbered,
      leaves: numbered.slice(0, -1).map((v, i) => ({ front: v[1], back: numbered[i + 1][0] })),
      base: { left: numbered[0][0], right: numbered[last][1] },
      viewOf,
    }
  }
  return {
    mode,
    views: numbered,
    leaves: numbered.slice(0, -1).map((v) => ({ front: v[0], back: null })),
    base: { left: null, right: numbered[last][0] },
    viewOf,
  }
}

/** What a page shows, the same on a spread and a phone (a feature's art and text are one). */
function sameAs(p: Page): string | null {
  if (p.kind === 'endpaper') return null
  if (p.kind === 'art' || p.kind === 'text' || p.kind === 'feature') return `f:${p.unit}`
  if (p.kind === 'legal') return `l:${p.unit}:${p.part}`
  return `${p.kind}:${p.unit}`
}

/** The view in `to` that shows what view `at` of `from` shows, for when the screen resizes. */
export function mapView(from: Layout, at: number, to: Layout): number {
  const want = new Set((from.views[at] ?? []).flatMap((p) => (p && sameAs(p) ? [sameAs(p)] : [])))
  const found = to.views.findIndex((v) => v.some((p) => p && want.has(sameAs(p))))
  return found >= 0 ? found : 0
}
