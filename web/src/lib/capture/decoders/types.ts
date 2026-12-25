// A decoder turns a photo of a page, as taken, into a PageDoc. Every strategy (on the phone, or on
// the server with a model) gives the same digital page, so Capture shows and highlights them
// all alike. To add one: a file here, a line in index.ts, and (for a server decoder) its Go
// side in internal/decode.
import type { PageDoc, Turn } from '../doc'

export type DecodeInput = {
  /** The photo as taken, upright as the camera recorded it (EXIF). Never cropped or painted. */
  photo: HTMLCanvasElement
  /** It has already been turned this far (Rotate). */
  turned: Turn
  /** Work out which way up the page is; false when the reader turned it by hand. */
  findUpright: boolean
  /** Lift the reader's highlighter marks too. Only the AI reader can; the phone never tries. */
  highlights?: boolean
}

export type Decoded = {
  doc: PageDoc
  /** The photo turned upright: shown on the Photo tab, and where Rotate starts from. */
  upright: HTMLCanvasElement
  turned: Turn
  /** How long the reading took. */
  ms: number
  /** Tesseract started in this read (its first run is slower). */
  firstRun?: boolean
}

export type OnProgress = (status: string, progress: number) => void

export interface Decoder {
  id: string
  label: string
  decode(input: DecodeInput, onProgress: OnProgress): Promise<Decoded>
}
