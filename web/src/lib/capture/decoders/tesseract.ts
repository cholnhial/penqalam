// On the phone, with Tesseract: free and private, but plain text. Also the fallback when the
// reader has no OpenAI key or OpenAI fails.
import { centre, direction, keepColumn, ocrImage, rotate } from '../image'
import { confidence, ocrReady, readPage, type Progress } from '../ocr'
import { tidy } from '../layout'
import { ocrDoc, type Turn } from '../doc'
import type { Decoder, OnProgress } from './types'

const tickFrame = () => new Promise((r) => requestAnimationFrame(() => setTimeout(r, 0)))

function progress(onProgress: OnProgress) {
  return (p: Progress) => {
    if (p.stage === 'download') onProgress('Getting the text reader ready (7 MB, only the first time)…', p.progress * 0.3)
    else if (p.stage === 'start') onProgress('Starting the text reader…', 0.3)
    else onProgress('Reading the page…', 0.3 + p.progress * 0.65)
  }
}

export const tesseract: Decoder = {
  id: 'tesseract',
  label: 'On your phone',
  async decode({ page, turned, findUpright }, onProgress) {
    const report = progress(onProgress)
    const firstRun = !ocrReady()
    const t0 = performance.now()
    if (findUpright && direction(page) === 'down') {
      // Taken sideways: read a strip both ways round and keep the one that makes sense.
      onProgress('Turning the page upright…', 0.05)
      const cw = rotate(page, 90)
      const ccw = rotate(page, 270)
      const a = await confidence(centre(cw), report)
      const b = await confidence(centre(ccw), report)
      ;[page, turned] = a >= b ? [cw, ((turned + 90) % 360) as Turn] : [ccw, ((turned + 270) % 360) as Turn]
    }
    let text = keepColumn(page)
    onProgress(firstRun ? 'Starting the text reader…' : 'Reading the page…', 0.3)
    await tickFrame()
    let read = await readPage(ocrImage(text.canvas), report)
    if (findUpright && read.conf < 50) {
      // Very little made sense: perhaps the photo is upside down.
      onProgress('Trying the page the other way up…', 0.5)
      const flipped = rotate(page, 180)
      const flippedText = keepColumn(flipped)
      const again = await readPage(ocrImage(flippedText.canvas), report)
      if (again.conf > read.conf + 10) {
        page = flipped
        text = flippedText
        read = again
        turned = ((turned + 180) % 360) as Turn
      }
    }
    const doc = ocrDoc(tidy(read).words, read.conf)
    return { doc, upright: page, shown: text.canvas, turned, trimmed: text.trimmed, ms: performance.now() - t0, firstRun }
  },
}
