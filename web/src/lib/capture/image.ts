// Getting a photo ready: decode it (honouring EXIF rotation) at a size OCR handles well on a
// phone, crop it to the page and blank out what's around it, even out the light, and turn it
// upright. Also the grey copy OCR reads, in which highlighter colours turn to white.
import { edgeAt, findPage, flatten, textColumn, textDirection, thumbnail, type Img } from './clean'
import { paperColour } from './paper'

/** Long edge of the working image. Enough for book text; small enough for a mid-range phone. */
export const WORK_SIZE = 2200
/** At most this much enlargement for small photos. */
const UPSCALE = 2
/**
 * Contrast for OCR: brightness 200 and up becomes white (the cleaned paper sits near 245, and
 * text showing through from the other side is light grey), 120 and below black. Measured on a
 * real photo: without it, a rounding-sized change in the input moved Tesseract between 93% and
 * 89% and garbled lines; with it, the read is stable.
 */
const PAPER_LEVEL = 200
const INK_LEVEL = 120

export type Photo = {
  /** The cleaned colour image. */
  canvas: HTMLCanvasElement
  width: number
  height: number
  /** A JPEG of the cleaned image, for showing on screen. */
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

/**
 * Crops to the page and fills everything around it (table, fingers, the facing page's edge)
 * with the paper's colour, then evens out the light. Returns a new canvas.
 */
export function cleanPage(src: HTMLCanvasElement): { canvas: HTMLCanvasElement; cropped: boolean } {
  const full = pixels(src)
  const page = findPage(thumbnail(asImg(full), 360))
  if (!page) {
    flatten(asImg(full))
    return { canvas: toCanvas(full), cropped: false }
  }
  const s = page.scale
  const x0 = Math.max(0, (page.box.x0 - 1) * s)
  const y0 = Math.max(0, (page.box.y0 - 1) * s)
  const x1 = Math.min(src.width, (page.box.x1 + 2) * s)
  const y1 = Math.min(src.height, (page.box.y1 + 2) * s)
  const out = ctx2d(src).getImageData(x0, y0, x1 - x0, y1 - y0)
  const paper = paperColour(out.data, out.width, out.height)
  const d = out.data
  for (let y = 0; y < out.height; y++) {
    const ty = Math.min(page.h - 1, Math.floor((y + y0) / s))
    for (let x = 0; x < out.width; x++) {
      const tx = Math.min(page.w - 1, Math.floor((x + x0) / s))
      if (page.mask[ty * page.w + tx]) continue
      const o = (y * out.width + x) * 4
      d[o] = paper.r
      d[o + 1] = paper.g
      d[o + 2] = paper.b
    }
  }
  flatten(asImg(out))
  return { canvas: toCanvas(out), cropped: true }
}

function toCanvas(img: ImageData): HTMLCanvasElement {
  const c = canvasOf(img.width, img.height)
  ctx2d(c).putImageData(img, 0, 0)
  return c
}

/**
 * Paints out stray text beside the page's body text (the facing page's line ends, marks along
 * the edge) and crops to the body text, so OCR doesn't mix them into the page's lines. Run it
 * on the upright page. Returns the same canvas when there's nothing to remove.
 */
export function keepColumn(src: HTMLCanvasElement): { canvas: HTMLCanvasElement; trimmed: boolean } {
  const img = pixels(src)
  const col = textColumn(asImg(img))
  if (!col) return { canvas: src, trimmed: false }
  const { width: W, height: H, data: d } = img
  const paper = paperColour(d, W, H)
  let minL = W
  let maxR = 0
  for (let y = 0; y < H; y++) {
    const l = Math.max(0, Math.floor(edgeAt(col.left, y)))
    const r = Math.min(W - 1, Math.ceil(edgeAt(col.right, y)))
    minL = Math.min(minL, l)
    maxR = Math.max(maxR, r)
    for (let x = 0; x < W; x++) {
      if (x >= l && x <= r) continue
      const o = (y * W + x) * 4
      d[o] = paper.r
      d[o + 1] = paper.g
      d[o + 2] = paper.b
    }
  }
  const tmp = canvasOf(W, H)
  ctx2d(tmp).putImageData(img, 0, 0)
  const w = Math.max(1, maxR - minL + 1)
  const c = canvasOf(w, H)
  ctx2d(c).drawImage(tmp, minL, 0, w, H, 0, 0, w, H)
  return { canvas: c, trimmed: true }
}

/** Do the lines of text run across the image or down it? */
export function direction(c: HTMLCanvasElement): 'across' | 'down' | 'unknown' {
  return textDirection(thumbnail(asImg(pixels(c)), 500))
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
 * The grey image OCR reads: each pixel becomes its brightest channel. Black ink stays dark, but
 * every highlighter colour (yellow, pink, green, blue, orange) is bright in at least one channel,
 * so highlighted words read as black on white instead of black on colour. The contrast is
 * then stretched (see PAPER_LEVEL).
 */
export function ocrImage(src: HTMLCanvasElement): HTMLCanvasElement {
  const data = pixels(src)
  const px = data.data
  for (let o = 0; o < px.length; o += 4) {
    const v = ((Math.max(px[o], px[o + 1], px[o + 2]) - INK_LEVEL) * 255) / (PAPER_LEVEL - INK_LEVEL)
    px[o] = px[o + 1] = px[o + 2] = v
  }
  const out = canvasOf(src.width, src.height)
  out.getContext('2d')!.putImageData(data, 0, 0)
  return out
}

/**
 * The page as a JPEG of at most `maxBytes`, for sending to a decoder: quality 0.85 at full size
 * (2200 px on the long edge), stepping the quality, then the size, down until it fits.
 */
export async function toJpeg(src: HTMLCanvasElement, maxBytes: number): Promise<Blob> {
  const encode = (c: HTMLCanvasElement, q: number) =>
    new Promise<Blob>((ok, fail) => c.toBlob((b) => (b ? ok(b) : fail(new Error('encode'))), 'image/jpeg', q))
  let canvas = src
  for (let attempt = 0; ; attempt++) {
    for (const q of [0.85, 0.75, 0.65]) {
      const blob = await encode(canvas, q)
      if (blob.size <= maxBytes || attempt >= 4) return blob
    }
    const c = canvasOf(Math.round(canvas.width * 0.8), Math.round(canvas.height * 0.8))
    const ctx = ctx2d(c)
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(canvas, 0, 0, c.width, c.height)
    canvas = c
  }
}
