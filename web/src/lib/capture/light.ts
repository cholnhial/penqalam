// Evening out the light for Tesseract. A photo as taken has shadows (a hand, the book's curve)
// and Tesseract thresholds the whole page at one level, so shadowed text turns to black blots
// and bright paper reads as specks. Dividing each pixel by the paper's brightness around it
// makes the paper white everywhere and leaves the ink dark. This only changes the grey copy
// Tesseract reads; the photo itself is never changed, and nothing is cropped or painted out.

/** Work at 1/STEP size: the paper's brightness changes slowly. */
const STEP = 4
/** Ink is thinner than this (in small pixels), so a max filter this wide sees only paper. */
const MAX_RADIUS = 7
/** Then smoothed over about this much (in small pixels). */
const BLUR_RADIUS = 8

function maxFilter(a: Float32Array, w: number, h: number, r: number): Float32Array {
  const tmp = new Float32Array(a.length)
  const out = new Float32Array(a.length)
  for (let y = 0; y < h; y++)
    for (let x = 0; x < w; x++) {
      let m = 0
      for (let i = Math.max(0, x - r); i <= Math.min(w - 1, x + r); i++) m = Math.max(m, a[y * w + i])
      tmp[y * w + x] = m
    }
  for (let x = 0; x < w; x++)
    for (let y = 0; y < h; y++) {
      let m = 0
      for (let j = Math.max(0, y - r); j <= Math.min(h - 1, y + r); j++) m = Math.max(m, tmp[j * w + x])
      out[y * w + x] = m
    }
  return out
}

function boxBlur(a: Float32Array, w: number, h: number, r: number): Float32Array {
  const tmp = new Float32Array(a.length)
  const out = new Float32Array(a.length)
  for (let y = 0; y < h; y++)
    for (let x = 0; x < w; x++) {
      let s = 0
      let n = 0
      for (let i = Math.max(0, x - r); i <= Math.min(w - 1, x + r); i++, n++) s += a[y * w + i]
      tmp[y * w + x] = s / n
    }
  for (let x = 0; x < w; x++)
    for (let y = 0; y < h; y++) {
      let s = 0
      let n = 0
      for (let j = Math.max(0, y - r); j <= Math.min(h - 1, y + r); j++, n++) s += tmp[j * w + x]
      out[y * w + x] = s / n
    }
  return out
}

/** The paper's brightness around each pixel of a grey image (0–255), at full size. */
export function paperLevel(v: Float32Array, w: number, h: number): Float32Array {
  const sw = Math.max(1, Math.ceil(w / STEP))
  const sh = Math.max(1, Math.ceil(h / STEP))
  const small = new Float32Array(sw * sh)
  for (let sy = 0; sy < sh; sy++)
    for (let sx = 0; sx < sw; sx++) {
      let s = 0
      let n = 0
      for (let y = sy * STEP; y < Math.min(h, (sy + 1) * STEP); y++)
        for (let x = sx * STEP; x < Math.min(w, (sx + 1) * STEP); x++, n++) s += v[y * w + x]
      small[sy * sw + sx] = s / n
    }
  const bg = boxBlur(boxBlur(maxFilter(small, sw, sh, MAX_RADIUS), sw, sh, BLUR_RADIUS / 2), sw, sh, BLUR_RADIUS / 2)
  // Back to full size, bilinear.
  const out = new Float32Array(w * h)
  for (let y = 0; y < h; y++) {
    const fy = Math.min(sh - 1, Math.max(0, (y + 0.5) / STEP - 0.5))
    const y0 = Math.floor(fy)
    const y1 = Math.min(sh - 1, y0 + 1)
    const ty = fy - y0
    for (let x = 0; x < w; x++) {
      const fx = Math.min(sw - 1, Math.max(0, (x + 0.5) / STEP - 0.5))
      const x0 = Math.floor(fx)
      const x1 = Math.min(sw - 1, x0 + 1)
      const tx = fx - x0
      const top = bg[y0 * sw + x0] * (1 - tx) + bg[y0 * sw + x1] * tx
      const bottom = bg[y1 * sw + x0] * (1 - tx) + bg[y1 * sw + x1] * tx
      out[y * w + x] = top * (1 - ty) + bottom * ty
    }
  }
  return out
}

/**
 * The grey image with the light evened out: each pixel divided by the paper around it, so paper
 * is 255 in light and in shadow alike and ink keeps its darkness relative to its paper.
 */
export function evenLight(v: Float32Array, w: number, h: number): Float32Array {
  const bg = paperLevel(v, w, h)
  const out = new Float32Array(v.length)
  for (let i = 0; i < v.length; i++) out[i] = Math.min(255, (v[i] / Math.max(bg[i], 1)) * 255)
  return out
}
