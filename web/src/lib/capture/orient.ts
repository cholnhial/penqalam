// Which way up is the photo? Lines of text make the ink rise and fall at the line spacing, so
// the direction they run can be told from a small brightness copy of the photo. Pure functions
// on RGBA pixels, so they can be unit-tested; the canvas work lives in image.ts.

export type Img = { data: Uint8ClampedArray; width: number; height: number }

/** A small brightness/saturation copy of an image (each cell averages a block of pixels). */
export type Thumb = { v: Float32Array; s: Float32Array; w: number; h: number; scale: number }

export function thumbnail(img: Img, maxSide: number): Thumb {
  const scale = Math.max(1, Math.ceil(Math.max(img.width, img.height) / maxSide))
  const w = Math.max(1, Math.floor(img.width / scale))
  const h = Math.max(1, Math.floor(img.height / scale))
  const v = new Float32Array(w * h)
  const s = new Float32Array(w * h)
  const step = Math.max(1, Math.floor(scale / 3)) // sample about 3×3 pixels per cell
  for (let ty = 0; ty < h; ty++) {
    for (let tx = 0; tx < w; tx++) {
      let sv = 0
      let ss = 0
      let n = 0
      for (let y = ty * scale; y < (ty + 1) * scale; y += step) {
        for (let x = tx * scale; x < (tx + 1) * scale; x += step) {
          const o = (y * img.width + x) * 4
          const r = img.data[o], g = img.data[o + 1], b = img.data[o + 2]
          const max = Math.max(r, g, b)
          sv += max / 255
          ss += max ? (max - Math.min(r, g, b)) / max : 0
          n++
        }
      }
      v[ty * w + tx] = sv / n
      s[ty * w + tx] = ss / n
    }
  }
  return { v, s, w, h, scale }
}

/** Otsu's threshold for values in 0–1. */
export function otsu(values: Float32Array): number {
  const bins = new Float64Array(64)
  for (const x of values) bins[Math.min(63, Math.max(0, Math.floor(x * 64)))]++
  const total = values.length
  let sum = 0
  for (let i = 0; i < 64; i++) sum += i * bins[i]
  let sumB = 0
  let wB = 0
  let best = 0
  let at = 32
  for (let i = 0; i < 64; i++) {
    wB += bins[i]
    if (!wB) continue
    const wF = total - wB
    if (!wF) break
    sumB += i * bins[i]
    const mB = sumB / wB
    const mF = (sum - sumB) / wF
    const between = wB * wF * (mB - mF) ** 2
    if (between > best) {
      best = between
      at = i
    }
  }
  return (at + 1) / 64
}

/**
 * How strongly a profile repeats: lines of text make the amount of ink rise and fall at the line
 * spacing. Measured as the autocorrelation's best peak above the trough before it, over the span
 * where there is text (a smooth or noisy profile has no such peak).
 */
export function periodicity(p: Float64Array, window = 24): number {
  const edge = Math.floor(p.length * 0.02)
  let max = 0
  for (let i = edge; i < p.length - edge; i++) max = Math.max(max, p[i])
  if (!max) return 0
  let first = edge
  let last = p.length - edge - 1
  while (first < last && p[first] < max * 0.1) first++
  while (last > first && p[last] < max * 0.1) last--
  const n = last - first + 1
  if (n < 12) return 0
  // Subtract a moving average, so only the line-to-line rhythm remains (not a block of text
  // next to an empty half page, or light falling off).
  const half = Math.max(4, Math.round(window / 2))
  const x = new Float64Array(n)
  let variance = 0
  for (let i = 0; i < n; i++) {
    let sum = 0
    let k = 0
    for (let j = Math.max(0, i - half); j <= Math.min(n - 1, i + half); j++) {
      sum += p[first + j]
      k++
    }
    x[i] = p[first + i] - sum / k
    variance += x[i] * x[i]
  }
  if (!variance) return 0
  let trough = Infinity
  let best = 0
  for (let lag = 1; lag <= Math.min(Math.floor(n / 3), window); lag++) {
    let ac = 0
    for (let i = 0; i + lag < n; i++) ac += x[i] * x[i + lag]
    ac /= variance
    if (ac < trough) trough = ac
    else best = Math.max(best, ac - trough)
  }
  return best
}

/**
 * Which way the lines of text run. Row by row, lines of text make the amount of ink rise and fall
 * at the line spacing; column by column it doesn't repeat. Turned 90°, it's the other way round.
 */
export function textDirection(t: Thumb): 'across' | 'down' | 'unknown' {
  const { v, w, h } = t
  const cut = Math.min(0.6, otsu(v))
  const rows = new Float64Array(h)
  const cols = new Float64Array(w)
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      if (v[y * w + x] < cut) {
        rows[y]++
        cols[x]++
      }
    }
  }
  const r = periodicity(rows)
  const c = periodicity(cols)
  if (r > 0.3 && r > c * 1.5) return 'across'
  if (c > 0.3 && c > r * 1.5) return 'down'
  return 'unknown'
}
