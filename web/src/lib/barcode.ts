// Barcode detection for the scanner. Uses the browser's own BarcodeDetector where it reads
// EAN-13 (Android Chrome); elsewhere (iPhone, Firefox, desktop) it loads a WebAssembly build of
// ZXing. The .wasm file is bundled with the app and served by Penqalam, never from a CDN.
// Everything runs on the device: frames and photos are never uploaded, only the ISBN is.
import { isbnFromBarcode } from './books'

export type Detector = { detect(source: CanvasImageSource): Promise<{ rawValue: string }[]> }

type NativeDetectorClass = {
  new (opts: { formats: string[] }): Detector
  getSupportedFormats(): Promise<string[]>
}

export async function createDetector(): Promise<Detector> {
  const Native = (globalThis as { BarcodeDetector?: NativeDetectorClass }).BarcodeDetector
  if (Native) {
    try {
      if ((await Native.getSupportedFormats()).includes('ean_13')) return new Native({ formats: ['ean_13'] })
    } catch {
      // fall through to the WebAssembly reader
    }
  }
  const [{ BarcodeDetector, prepareZXingModule }, { default: wasmURL }] = await Promise.all([
    import('barcode-detector/ponyfill'),
    import('zxing-wasm/reader/zxing_reader.wasm?url'),
  ])
  await prepareZXingModule({
    overrides: { locateFile: (path: string, prefix: string) => (path.endsWith('.wasm') ? wasmURL : prefix + path) },
    fireImmediately: true,
  })
  return new BarcodeDetector({ formats: ['ean_13'] })
}

/** The first book ISBN among detected codes, ignoring other EAN-13s (price codes, groceries). */
async function readISBN(detector: Detector, source: CanvasImageSource): Promise<string | null> {
  try {
    for (const code of await detector.detect(source)) {
      const isbn = isbnFromBarcode(code.rawValue)
      if (isbn) return isbn
    }
  } catch {
    // an unreadable frame; the caller tries the next one
  }
  return null
}

type Size = { width: number; height: number }

/**
 * Draws the centre of `src` (a fraction `fw` × `fh` of it) onto `canvas`, scaled so the crop is
 * at most `maxWidth` wide and upscaled by up to `upscale`. A small barcode then has more pixels.
 */
function crop(src: CanvasImageSource, size: Size, canvas: HTMLCanvasElement, fw: number, fh: number, upscale: number, maxWidth: number) {
  const sw = Math.round(size.width * fw)
  const sh = Math.round(size.height * fh)
  const sx = Math.round((size.width - sw) / 2)
  const sy = Math.round((size.height - sh) / 2)
  const scale = Math.min(upscale, maxWidth / sw)
  canvas.width = Math.max(1, Math.round(sw * scale))
  canvas.height = Math.max(1, Math.round(sh * scale))
  const ctx = canvas.getContext('2d', { willReadFrequently: true })!
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(src, sx, sy, sw, sh, 0, 0, canvas.width, canvas.height)
  return canvas
}

/**
 * Looks for an ISBN in one video frame. Alternate `cropped` between calls: the whole frame finds
 * barcodes anywhere; the centre (where the framing guide is), enlarged 2×, finds small ones.
 */
export function detectFrame(detector: Detector, video: HTMLVideoElement, canvas: HTMLCanvasElement, cropped: boolean) {
  if (!cropped) return readISBN(detector, video)
  const size = { width: video.videoWidth, height: video.videoHeight }
  return readISBN(detector, crop(video, size, canvas, 0.8, 0.5, 2, 2400))
}

/** Looks for an ISBN in a photo: the whole picture, then its centre at two sizes. */
export async function detectImage(detector: Detector, file: Blob): Promise<string | null> {
  const bitmap = await createImageBitmap(file)
  try {
    const size = { width: bitmap.width, height: bitmap.height }
    const canvas = document.createElement('canvas')
    for (const [fw, fh, up] of [
      [1, 1, 1],
      [0.6, 0.6, 1.5],
      [0.35, 0.35, 2],
    ]) {
      const isbn = await readISBN(detector, crop(bitmap, size, canvas, fw, fh, up, 2400))
      if (isbn) return isbn
    }
    return null
  } finally {
    bitmap.close()
  }
}
