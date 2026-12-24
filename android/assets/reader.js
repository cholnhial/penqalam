// Runs inside Amazon's notebook page, on the reader's phone. It reads the page's own data and
// hands it back to the app, which asks for one step at a time and polls take() for the answer.
// Nothing is changed on Amazon, and nothing is sent anywhere from here.
window.__pq = (() => {
  const BOOK = '.kp-notebook-library-each-book'
  const PART = '[class*="kp-notebook"], [id*="kp-notebook"]'
  const wait = (ms) => new Promise((r) => setTimeout(r, ms))
  const value = (d, sel) => d.querySelector(sel)?.value || ''
  const text = (d, sel) => d.querySelector(sel)?.textContent.trim() || ''
  /** The address of a book's cover. Pages fetched here have no address of their own to resolve against. */
  const picture = (b) => {
    const src = (b.querySelector('.kp-notebook-cover-image') || b.querySelector('img'))?.getAttribute('src')
    try { return src ? new URL(src, location.href).href : '' } catch { return '' }
  }
  let answer = null, turn = 0

  async function page(query) {
    // Amazon answers a notebook request with a redirect only to have the reader sign in again.
    // It may lead to another of its hosts, which fetch couldn't follow, so it isn't followed.
    const res = await fetch(location.pathname + query, { credentials: 'same-origin', redirect: 'manual' })
    if (res.type === 'opaqueredirect') throw new Error('signed-out')
    const d = new DOMParser().parseFromString(await res.text(), 'text/html')
    // Amazon's notice to automated visitors: the app stops at once and doesn't ask again.
    if (!d.querySelector(PART) && /unauthorized AI agent|violates Amazon.s Conditions/i.test(d.body.textContent)) throw new Error('refused')
    if (!res.ok) throw new Error('status-' + res.status)
    // Any page without the notebook's own markup is something else, not an empty or last page.
    if (!d.querySelector(PART)) throw new Error('unknown-page')
    return d
  }

  const steps = {
    /** Every book in the library: what is on the page, then any further pages Amazon offers. */
    async list() {
      const books = new Map()
      const add = (d) => {
        for (const b of d.querySelectorAll(BOOK)) {
          if (!b.id || books.has(b.id)) continue
          const by = text(b, 'p.kp-notebook-searchable')
          books.set(b.id, {
            asin: b.id,
            title: text(b, 'h2.kp-notebook-searchable'),
            author: by.includes(':') ? by.slice(by.indexOf(':') + 1).trim() : by,
            annotated: value(b, '[id^="kp-notebook-annotated-date"]'),
            cover: picture(b),
          })
        }
      }
      const known = document.querySelector(BOOK) || document.querySelector('#kp-notebook-library, #library')
      if (!known) throw new Error('unknown-page')
      // Scroll until the list stops growing.
      for (let n = -1, still = 0; still < 2; ) {
        const all = document.querySelectorAll(BOOK)
        still = all.length === n ? still + 1 : 0
        n = all.length
        all[n - 1]?.scrollIntoView()
        await wait(500)
      }
      add(document)
      const seen = new Set()
      for (let next = value(document, '.kp-notebook-library-next-page-start'); next && !seen.has(next); ) {
        seen.add(next)
        const d = await page('?library=list&token=' + encodeURIComponent(next))
        add(d)
        next = value(d, '.kp-notebook-library-next-page-start')
        await wait(250)
      }
      return { books: [...books.values()].filter((b) => b.title) }
    },

    /** One page of a book's highlights. */
    async book({ asin, limit, token }) {
      const d = await page(`?asin=${encodeURIComponent(asin)}&contentLimitState=${encodeURIComponent(limit)}&token=${encodeURIComponent(token)}`)
      const highlights = []
      let index = 0
      for (const h of d.querySelectorAll('.a-row.a-spacing-base')) {
        const id = h.id || h.closest('[id]')?.id || ''
        const passage = text(h, '#highlight'), note = h.querySelector('#note')
        const place = value(h, '#kp-annotation-location')
        if (!passage && !note && !place) continue
        index++
        if (note) for (const br of note.querySelectorAll('br')) br.replaceWith('\n')
        const head = text(h, '#annotationHighlightHeader') || text(h, '#annotationNoteHeader')
        highlights.push({
          id: id && !id.startsWith('kp-') ? id : '',
          text: passage,
          note: note?.textContent.trim() || '',
          page: /page:?\s*([\divxlc,]+)\s*$/i.exec(head)?.[1].replace(/,/g, '') || '',
          location: parseInt(place.replace(/\D/g, ''), 10) || 0,
        })
      }
      return { highlights, next: value(d, '.kp-notebook-annotations-next-page-start'), limit: value(d, '.kp-notebook-content-limit-state') }
    },
  }

  return {
    start(name, args) {
      // A step that was given up on may still answer later; that answer is ignored.
      const mine = ++turn
      const say = (a) => mine === turn && (answer = a)
      answer = null
      steps[name](args).then((ok) => say({ ok }), (e) => say({ error: String((e && e.message) || e).slice(0, 80) }))
      return true
    },
    take() {
      return answer && JSON.stringify(answer)
    },
  }
})()
