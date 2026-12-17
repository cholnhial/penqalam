// With OpenAI, using the reader's own key (kept, sealed, on the server): the page is sent to
// penqalam.com, which asks OpenAI to transcribe it as rich text in the book's own style. Best
// results: italics, quotations, footnote markers, and the facing page left out.
import { api } from '../../api'
import { direction, keepColumn, rotate, toJpeg } from '../image'
import type { PageDoc, Turn } from '../doc'
import type { Decoder } from './types'

/** The server takes up to 1.4 MB (internal/settings.MaxPhoto). */
const MAX_BYTES = 1_350_000

const base64 = (blob: Blob) =>
  new Promise<string>((ok, fail) => {
    const r = new FileReader()
    r.onload = () => ok(String(r.result).replace(/^data:[^,]*,/, ''))
    r.onerror = () => fail(r.error)
    r.readAsDataURL(blob)
  })

export const openai: Decoder = {
  id: 'openai',
  label: 'OpenAI',
  async decode({ page, turned, findUpright }, onProgress) {
    const t0 = performance.now()
    // An upright page is trimmed to its text column first (less to send, no facing page). A
    // sideways one is sent as it is: the model reads it anyway and says how to turn it.
    const sideways = findUpright && direction(page) === 'down'
    const send = sideways ? page : keepColumn(page).canvas
    onProgress('Sending the page to OpenAI…', 0.1)
    const image = await base64(await toJpeg(send, MAX_BYTES))

    // No progress comes back while the model reads; creep along so the bar shows life.
    let p = 0.2
    onProgress('OpenAI is reading the page…', p)
    const timer = setInterval(() => {
      p += (0.95 - p) * 0.06
      onProgress('OpenAI is reading the page…', p)
    }, 400)
    let doc: PageDoc
    try {
      doc = await api<PageDoc>('POST', '/decode', { image })
    } finally {
      clearInterval(timer)
    }
    const ms = performance.now() - t0

    let upright = page
    const turn = (findUpright ? (doc.rotation ?? 0) : 0) as Turn
    if (turn) upright = rotate(page, turn as 90 | 180 | 270)
    const col = keepColumn(upright)
    return {
      doc,
      upright,
      shown: col.canvas,
      turned: ((turned + turn) % 360) as Turn,
      trimmed: col.trimmed,
      ms,
    }
  },
}
