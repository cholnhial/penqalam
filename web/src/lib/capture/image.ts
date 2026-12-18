// Getting a photo ready: decode it (honouring EXIF rotation) at a size that reads well, and tell
// which way up it is. The photo is used as taken: no cropping, painting out or light-levelling
// (that cut text off real pages, Stage 3a.4). Also the grey copy Tesseract reads, in which
// highlighter colours turn to white, and the JPEG sent to be read by a model.
import { textDirection, thumbnail, type Img } from './orient'
import { evenLight } from './light'

/** Long edge of the working image. Enough for book text; small enough for a mid-range phone. */
export const WORK_SIZE = 2200
/** At most this much enlargement for small photos. */
const UPSCALE = 2
/**
 * Contrast for OCR, after the light is evened out (light.ts: paper is 255 everywhere): 235 and up
 * becomes white (paper, and text showing through from the other side), 150 and below black.
 * A fixed stretch keeps Tesseract's read stable: without one, a rounding-sized change in the
 * input moved it between 93% and 89% on Chol's photo.
 */
const PAPER_LEVEL = 235
const INK_LEVEL = 150

export type Photo = {
  /** The photo as taken, upright. */
  canvas: HTMLCanvasElement
  width: number
  height: number
  /** A JPEG of it, for showing on screen. */
  url: string
}

const ctx2d = (c: HTMLCanvasElement) => c.getContext('2d', { willReadFrequently: true })!

function canvasOf(width: number, height: number): HTMLCanvasElement {
  const c = document.createElement('canvas')
  c.width = width
  c.height = height
  return c
}

const pixels = (c: HTMLCanvasElement): ImageData => ctx2d(c).getImageData(0, 0, c.width, c.height)
const asImg = (d: ImageData): Img => ({ data: d.data, width: d.width, height: d.height })

/** Decodes a photo, upright as the camera recorded it, scaled to WORK_SIZE. */
export async function decode(file: Blob): Promise<HTMLCanvasElement> {
  const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
  try {
    // Small photos (a shared or screenshotted page) are enlarged: OCR reads small type poorly.
    const scale = Math.min(UPSCALE, WORK_SIZE / Math.max(bitmap.width, bitmap.height))
    const c = canvasOf(Math.round(bitmap.width * scale), Math.round(bitmap.height * scale))
    const ctx = ctx2d(c)
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(bitmap, 0, 0, c.width, c.height)
    return c
  } finally {
    bitmap.close()
  }
}

/** Do the lines of text run across the image or down it? */
export function direction(c: HTMLCanvasElement): 'across' | 'down' | 'unknown' {
  const t = thumbnail(asImg(pixels(c)), 500)
  // Even out the light first: the table, a thumb or a shadow are large dark areas that would
  // otherwise swamp the rhythm of the lines. Evened out, they turn white and only text is left.
  const even = evenLight(t.v.map((x) => x * 255), t.w, t.h)
  return textDirection({ ...t, v: even.map((x) => x / 255) })
}

/** The image turned clockwise by 90, 180 or 270 degrees. */
export function rotate(src: HTMLCanvasElement, deg: 90 | 180 | 270): HTMLCanvasElement {
  const swap = deg !== 180
  const c = canvasOf(swap ? src.height : src.width, swap ? src.width : src.height)
  const ctx = ctx2d(c)
  ctx.translate(c.width / 2, c.height / 2)
  ctx.rotate((deg * Math.PI) / 180)
  ctx.drawImage(src, -src.width / 2, -src.height / 2)
  return c
}

/** A centre strip of the image (where the body text is), for a quick test read. */
export function centre(src: HTMLCanvasElement): HTMLCanvasElement {
  const w = Math.round(src.width * 0.7)
  const h = Math.round(src.height * 0.3)
  const c = canvasOf(w, h)
  ctx2d(c).drawImage(src, (src.width - w) / 2, (src.height - h) / 2, w, h, 0, 0, w, h)
  return c
}

export async function toPhoto(canvas: HTMLCanvasElement): Promise<Photo> {
  const blob = await new Promise<Blob>((ok, fail) =>
    canvas.toBlob((b) => (b ? ok(b) : fail(new Error('encode'))), 'image/jpeg', 0.9),
  )
  return { canvas, width: canvas.width, height: canvas.height, url: URL.createObjectURL(blob) }
}

/**
 * The grey image Tesseract reads: each pixel becomes its brightest channel, so black ink stays
 * dark but every highlighter colour (yellow, pink, green, blue, orange) is bright in at least one
 * channel and highlighted words read as black on white. The light is then evened out (shadows
 * from a hand or the book's curve) and the contrast stretched (see PAPER_LEVEL).
 */
export function ocrImage(src: HTMLCanvasElement): HTMLCanvasElement {
  const data = pixels(src)
  const px = data.data
  const grey = new Float32Array(src.width * src.height)
  for (let i = 0, o = 0; i < grey.length; i++, o += 4) grey[i] = Math.max(px[o], px[o + 1], px[o + 2])
  const even = evenLight(grey, src.width, src.height)
  for (let i = 0, o = 0; i < even.length; i++, o += 4) {
    px[o] = px[o + 1] = px[o + 2] = ((even[i] - INK_LEVEL) * 255) / (PAPER_LEVEL - INK_LEVEL)
  }
  const out = canvasOf(src.width, src.height)
  out.getContext('2d')!.putImageData(data, 0, 0)
  return out
}

/**
 * The photo as a JPEG for sending to a decoder: at most `maxEdge` px on the long edge and
 * `maxBytes` in size. Quality 0.85, stepping the quality, then the size, down until it fits.
 */
export async function toJpeg(src: HTMLCanvasElement, maxBytes: number, maxEdge: number): Promise<Blob> {
  const encode = (c: HTMLCanvasElement, q: number) =>
    new Promise<Blob>((ok, fail) => c.toBlob((b) => (b ? ok(b) : fail(new Error('encode'))), 'image/jpeg', q))
  const shrink = (c: HTMLCanvasElement, k: number) => {
    const out = canvasOf(Math.round(c.width * k), Math.round(c.height * k))
    const ctx = ctx2d(out)
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(c, 0, 0, out.width, out.height)
    return out
  }
  let canvas = src
  const long = Math.max(src.width, src.height)
  if (long > maxEdge) canvas = shrink(src, maxEdge / long)
  for (let attempt = 0; ; attempt++) {
    for (const q of [0.85, 0.75, 0.65]) {
      const blob = await encode(canvas, q)
      if (blob.size <= maxBytes || attempt >= 4) return blob
    }
    canvas = shrink(canvas, 0.8)
  }
}
