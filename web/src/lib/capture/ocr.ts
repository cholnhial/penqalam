// On-device OCR with Tesseract.js. The engine and English model are served by Penqalam from
// /ocr/<versions>/ (see web/ocr.config.js); the model is kept in IndexedDB after the first
// download. Nothing about the page leaves the phone.
import type Tesseract from 'tesseract.js'
import type { Line, Word } from './types'

export type Progress = { stage: 'download' | 'start' | 'read'; progress: number }

let worker: Promise<Tesseract.Worker> | null = null
let report: ((p: Progress) => void) | null = null

function stageOf(status: string): Progress['stage'] {
  if (status.includes('traineddata') || status.includes('core')) return 'download'
  if (status.includes('recogniz')) return 'read'
  return 'start'
}

function getWorker(): Promise<Tesseract.Worker> {
  worker ??= (async () => {
    const { createWorker } = await import('tesseract.js')
    const base = new URL(`/ocr/${__OCR_DIR__}/`, location.origin).href
    return createWorker('eng', 1 /* OEM.LSTM_ONLY */, {
      workerPath: base + 'worker.min.js',
      corePath: base,
      langPath: base.replace(/\/$/, ''),
      cachePath: `penqalam-ocr-${__OCR_DIR__}`,
      workerBlobURL: false,
      logger: (m) => report?.({ stage: stageOf(m.status), progress: m.progress }),
    })
  })().catch((e) => {
    worker = null // let the next photo try again
    throw e
  })
  return worker
}

/** Has the engine been started in this session (so no download message is needed)? */
export const ocrReady = () => worker !== null

export type PageText = { words: Word[]; lines: Line[]; conf: number }

/** Reads a page: every word with its box, in reading order. */
export async function readPage(image: HTMLCanvasElement, onProgress: (p: Progress) => void): Promise<PageText> {
  report = onProgress
  try {
    const w = await getWorker()
    const { data } = await w.recognize(image, {}, { blocks: true, text: false })
    const words: Word[] = []
    const lines: Line[] = []
    let para = 0
    for (const block of data.blocks ?? []) {
      for (const p of block.paragraphs) {
        for (const l of p.lines) {
          const li = lines.length
          lines.push({ i: li, box: { ...l.bbox }, baseline: { ...l.baseline } })
          for (const wd of l.words) {
            const text = wd.text.trim()
            if (!text) continue
            words.push({ i: words.length, text, conf: wd.confidence, box: { ...wd.bbox }, line: li, para })
          }
        }
        para++
      }
    }
    return { words, lines, conf: data.confidence }
  } finally {
    report = null
  }
}

/** A quick test read of a small image: how confident is OCR that it sees text this way up? */
export async function confidence(image: HTMLCanvasElement, onProgress: (p: Progress) => void): Promise<number> {
  report = (p) => p.stage !== 'read' && onProgress(p)
  try {
    const w = await getWorker()
    const { data } = await w.recognize(image, {}, { text: true })
    // Upside-down or sideways text reads as a few low-confidence fragments.
    return data.text.replace(/\W/g, '').length < 20 ? 0 : data.confidence
  } finally {
    report = null
  }
}
