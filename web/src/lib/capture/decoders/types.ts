// A decoder turns a cleaned photo of a page into a PageDoc. Every strategy (on the phone, or on
// the server with a model) gives the same digital page, so Capture shows and highlights them
// all alike. To add one: a file here, a line in index.ts, and (for a server decoder) its Go
// side in internal/decode.
import type { PageDoc, Turn } from '../doc'

export type DecodeInput = {
  /** The cleaned page (cropped, light evened out), as the photo was taken. */
  page: HTMLCanvasElement
  /** It has already been turned this far (Rotate). */
  turned: Turn
  /** Work out which way up the page is; false when the reader turned it by hand. */
  findUpright: boolean
}

export type Decoded = {
  doc: PageDoc
  /** The page upright, before trimming to the text: where Rotate starts from. */
  upright: HTMLCanvasElement
  /** What's shown on the Photo tab: upright, trimmed to the text column. */
  shown: HTMLCanvasElement
  turned: Turn
  trimmed: boolean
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
