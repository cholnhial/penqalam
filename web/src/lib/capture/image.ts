// Getting a photo ready: decode it (honouring EXIF rotation), scale it to a size OCR handles
// well on a phone, and make a grey copy for OCR in which highlighter colours turn to white.

/** Long edge of the working image. Enough for book text; small enough for a mid-range phone. */
export const WORK_SIZE = 2200

export type Photo = {
  /** The colour image, for finding highlights. */
  canvas: HTMLCanvasElement
  width: number
  height: number
  /** A JPEG of the working image, for showing on screen. */
  url: string
}

export async function loadPhoto(file: Blob): Promise<Photo> {
  const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
  try {
    const scale = Math.min(1, WORK_SIZE / Math.max(bitmap.width, bitmap.height))
    const width = Math.round(bitmap.width * scale)
    const height = Math.round(bitmap.height * scale)
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const ctx = canvas.getContext('2d', { willReadFrequently: true })!
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(bitmap, 0, 0, width, height)
    const blob = await new Promise<Blob>((ok, fail) =>
      canvas.toBlob((b) => (b ? ok(b) : fail(new Error('encode'))), 'image/jpeg', 0.9),
    )
    return { canvas, width, height, url: URL.createObjectURL(blob) }
  } finally {
    bitmap.close()
  }
}

/**
 * The grey image OCR reads: each pixel becomes its brightest channel. Black ink stays dark, but
 * every highlighter colour (yellow, pink, green, blue, orange) is bright in at least one channel,
 * so highlighted words read as black on white instead of black on colour.
 */
export function ocrImage(src: HTMLCanvasElement): HTMLCanvasElement {
  const { width, height } = src
  const data = src.getContext('2d', { willReadFrequently: true })!.getImageData(0, 0, width, height)
  const px = data.data
  for (let o = 0; o < px.length; o += 4) {
    const v = Math.max(px[o], px[o + 1], px[o + 2])
    px[o] = px[o + 1] = px[o + 2] = v
  }
  const out = document.createElement('canvas')
  out.width = width
  out.height = height
  out.getContext('2d')!.putImageData(data, 0, 0)
  return out
}
