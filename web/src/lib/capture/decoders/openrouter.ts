// Through OpenRouter, using the reader's own key (kept, sealed, on the server): the page is sent
// to penqalam.com, which asks the chosen model to transcribe it as rich text in the book's own
// style. Best results: italics, quotations, footnote markers, and the facing page left out.
import { api } from '../../api'
import { rotate, toJpeg } from '../image'
import type { PageDoc, Turn } from '../doc'
import type { Decoder } from './types'

/** The server takes up to 1.4 MB (internal/settings.MaxPhoto). */
const MAX_BYTES = 1_350_000
/** Vision models scale images to about 2048 px or less, so more is wasted upload. */
const MAX_EDGE = 2048

const base64 = (blob: Blob) =>
  new Promise<string>((ok, fail) => {
    const r = new FileReader()
    r.onload = () => ok(String(r.result).replace(/^data:[^,]*,/, ''))
    r.onerror = () => fail(r.error)
    r.readAsDataURL(blob)
  })

export const openrouter: Decoder = {
  id: 'openrouter',
  label: 'OpenRouter',
  async decode({ photo, turned, findUpright, highlights }, onProgress) {
    const t0 = performance.now()
    // The photo as taken, whatever way up: the model reads it anyway and says how to turn it.
    onProgress('Sending the page to be read…', 0.1)
    const image = await base64(await toJpeg(photo, MAX_BYTES, MAX_EDGE))

    // No progress comes back while the model reads; creep along so the bar shows life.
    let p = 0.2
    onProgress('Reading the page…', p)
    const timer = setInterval(() => {
      p += (0.95 - p) * 0.06
      onProgress('Reading the page…', p)
    }, 400)
    let doc: PageDoc
    try {
      doc = await api<PageDoc>('POST', '/decode', { image, ...(highlights ? { highlights } : {}) })
    } finally {
      clearInterval(timer)
    }
    const ms = performance.now() - t0
    const turn = (findUpright ? (doc.rotation ?? 0) : 0) as Turn
    return {
      doc,
      upright: turn ? rotate(photo, turn as 90 | 180 | 270) : photo,
      turned: ((turned + turn) % 360) as Turn,
      ms,
    }
  },
}
