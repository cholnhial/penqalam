// Cleaning up a photo of a page before it is read: find the page and blank out what's around it
// (table, fingers, the edge of the facing page), even out shadows, and work out whether the text
// runs across or down the photo. Pure functions on RGBA pixels, so they can be unit-tested; the
// canvas work lives in image.ts.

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

function boxBlur(a: Float32Array, w: number, h: number, r: number): Float32Array {
  const out = new Float32Array(a.length)
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      let sum = 0
      let n = 0
      for (let dy = -r; dy <= r; dy++) {
        const yy = y + dy
        if (yy < 0 || yy >= h) continue
        for (let dx = -r; dx <= r; dx++) {
          const xx = x + dx
          if (xx < 0 || xx >= w) continue
          sum += a[yy * w + xx]
          n++
        }
      }
      out[y * w + x] = sum / n
    }
  }
  return out
}

export type PageRegion = {
  /** 1 where the page is, per thumbnail cell. */
  mask: Uint8Array
  w: number
  h: number
  scale: number
  /** Bounding box of the page in thumbnail cells (inclusive). */
  box: { x0: number; y0: number; x1: number; y1: number }
}

/**
 * Finds the page: the largest connected area of bright, unsaturated "paper", with the text and
 * highlights inside it filled in (a cell is inside when it lies between the paper's left and right
 * edges on its row and between its top and bottom edges on its column). Returns null when no page
 * stands out, or when the page already fills the photo.
 */
export function findPage(t: Thumb): PageRegion | null {
  const { w, h } = t
  const v = boxBlur(t.v, w, h, 1) // blur text into the paper around it
  const cut = Math.max(0.35, otsu(v))
  const paper = new Uint8Array(w * h)
  for (let i = 0; i < w * h; i++) paper[i] = v[i] >= cut && t.s[i] < 0.4 ? 1 : 0

  // Largest 4-connected component.
  const label = new Int32Array(w * h).fill(-1)
  let bestLabel = -1
  let bestSize = 0
  const queue = new Int32Array(w * h)
  let next = 0
  for (let i = 0; i < w * h; i++) {
    if (!paper[i] || label[i] !== -1) continue
    let head = 0
    let tail = 0
    queue[tail++] = i
    label[i] = next
    while (head < tail) {
      const c = queue[head++]
      const x = c % w
      const y = (c - x) / w
      const ns = [x > 0 ? c - 1 : -1, x < w - 1 ? c + 1 : -1, y > 0 ? c - w : -1, y < h - 1 ? c + w : -1]
      for (const n of ns) {
        if (n >= 0 && paper[n] && label[n] === -1) {
          label[n] = next
          queue[tail++] = n
        }
      }
    }
    if (tail > bestSize) {
      bestSize = tail
      bestLabel = next
    }
    next++
  }
  if (bestLabel < 0 || bestSize < w * h * 0.12) return null

  // Fill: inside the component's span on both its row and its column.
  const rowMin = new Int32Array(h).fill(w)
  const rowMax = new Int32Array(h).fill(-1)
  const colMin = new Int32Array(w).fill(h)
  const colMax = new Int32Array(w).fill(-1)
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      if (label[y * w + x] !== bestLabel) continue
      if (x < rowMin[y]) rowMin[y] = x
      if (x > rowMax[y]) rowMax[y] = x
      if (y < colMin[x]) colMin[x] = y
      if (y > colMax[x]) colMax[x] = y
    }
  }
  let mask = new Uint8Array(w * h)
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      if (x >= rowMin[y] && x <= rowMax[y] && y >= colMin[x] && y <= colMax[x]) mask[y * w + x] = 1
    }
  }
  // Pull the edge in a little: the thumbnail's pixels are coarse, and a pixel only partly on
  // the page would leave a dark step along the edge (the page's margin is blank anyway).
  for (let k = 0; k < 2; k++) mask = erode(mask, w, h)
  const box = { x0: w, y0: h, x1: -1, y1: -1 }
  let area = 0
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      if (!mask[y * w + x]) continue
      area++
      if (x < box.x0) box.x0 = x
      if (x > box.x1) box.x1 = x
      if (y < box.y0) box.y0 = y
      if (y > box.y1) box.y1 = y
    }
  }
  if (area === 0) return null
  if (area > w * h * 0.94) return null // the page already fills the photo
  return { mask, w, h, scale: t.scale, box }
}

function erode(m: Uint8Array, w: number, h: number): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(w * h)
  for (let y = 1; y < h - 1; y++) {
    for (let x = 1; x < w - 1; x++) {
      const i = y * w + x
      out[i] = m[i] & m[i - 1] & m[i + 1] & m[i - w] & m[i + w]
    }
  }
  return out
}

/** Straight line x = a + b·y. */
export type Edge = { a: number; b: number }
export const edgeAt = (e: Edge, y: number) => e.a + e.b * y

/** Where the page's body text sits: its left and right edges, which may slant in a photo. */
export type Column = { left: Edge; right: Edge }

const INK = 150

function fitLine(pts: [number, number][]): Edge {
  if (pts.length === 1) return { a: pts[0][1], b: 0 }
  let sy = 0, sx = 0, syy = 0, sxy = 0
  for (const [y, x] of pts) {
    sy += y
    sx += x
    syy += y * y
    sxy += x * y
  }
  const n = pts.length
  const d = n * syy - sy * sy
  if (Math.abs(d) < 1e-9) return { a: sx / n, b: 0 }
  const b = (n * sxy - sx * sy) / d
  return { a: (sx - b * sy) / n, b }
}

/**
 * Finds the column of body text, and whether there is stray text beside it: the edge of the
 * facing page, or marks along the photo's edge. Works on the cleaned page, where the paper is
 * near white. Lines of text are found in horizontal bands; within a band, ink closer together
 * than a wide gap counts as one run, and the band's main run is the one with the most ink. The
 * column's edges are straight lines fitted through the full-width bands, so a page photographed
 * at a slant is followed. Returns null when there's nothing beside the column to remove.
 */
export function textColumn(img: Img): Column | null {
  const { data, width: W, height: H } = img
  const step = Math.max(1, Math.round(Math.max(W, H) / 600))
  const gw = Math.floor(W / step)
  const gh = Math.floor(H / step)
  if (gw < 20 || gh < 20) return null
  // Ink cells: the darkest "brightest channel" in each cell, so highlighter isn't ink.
  const ink = new Uint8Array(gw * gh)
  for (let gy = 0; gy < gh; gy++) {
    for (let gx = 0; gx < gw; gx++) {
      let dark = 255
      for (let y = gy * step; y < (gy + 1) * step; y++) {
        for (let x = gx * step; x < (gx + 1) * step; x++) {
          const o = (y * W + x) * 4
          const v = Math.max(data[o], data[o + 1], data[o + 2])
          if (v < dark) dark = v
        }
      }
      ink[gy * gw + gx] = dark < INK ? 1 : 0
    }
  }

  const gap = Math.max(3, Math.round(gw * 0.035))
  const bandH = Math.max(6, Math.round(gh * 0.05))
  type Run = { a: number; b: number; ink: number }
  const bands: { y: number; main: Run; runs: Run[] }[] = []
  const cols = new Int32Array(gw)
  for (let y0 = 0; y0 < gh; y0 += bandH) {
    const y1 = Math.min(gh, y0 + bandH)
    cols.fill(0)
    for (let y = y0; y < y1; y++) for (let x = 0; x < gw; x++) cols[x] += ink[y * gw + x]
    const runs: Run[] = []
    let cur: Run | null = null
    let blank = 0
    for (let x = 0; x < gw; x++) {
      if (cols[x] > 0) {
        if (cur && blank <= gap) {
          cur.b = x
          cur.ink += cols[x]
        } else {
          cur = { a: x, b: x, ink: cols[x] }
          runs.push(cur)
        }
        blank = 0
      } else blank++
    }
    if (!runs.length) continue
    const main = runs.reduce((m, r) => (r.ink > m.ink ? r : m))
    bands.push({ y: (y0 + y1) / 2, main, runs })
  }
  if (!bands.length) return null

  // The body text: bands whose main run is nearly as wide as the widest.
  const widest = Math.max(...bands.map((b) => b.main.b - b.main.a))
  if (widest < gw * 0.3) return null
  const body = bands.filter((b) => b.main.b - b.main.a >= widest * 0.75)
  const left = fitLine(body.map((b) => [b.y, b.main.a]))
  const right = fitLine(body.map((b) => [b.y, b.main.b]))
  // Room for indents, a hanging word or a page number: how far any band's main run reaches
  // past the fitted edges (up to a limit), plus a margin.
  const margin = gw * 0.02
  const cap = gw * 0.06
  let outL = 0
  let outR = 0
  for (const b of body) {
    outL = Math.max(outL, Math.min(cap, edgeAt(left, b.y) - b.main.a))
    outR = Math.max(outR, Math.min(cap, b.main.b - edgeAt(right, b.y)))
  }
  const l: Edge = { a: left.a - outL - margin, b: left.b }
  const r: Edge = { a: right.a + outR + margin, b: right.b }

  // Is there anything beside the column? Only narrow strips count as stray: a run as wide as a
  // third of the column might be a second column or the other page, so then nothing is removed.
  const colWidth = edgeAt(r, gh / 2) - edgeAt(l, gh / 2)
  let stray = false
  for (const b of bands) {
    for (const run of b.runs) {
      const outside = run.b < edgeAt(l, b.y) || run.a > edgeAt(r, b.y)
      if (!outside) continue
      if (run.b - run.a > colWidth / 3) return null
      stray = true
    }
  }
  if (!stray) return null
  const scale = (e: Edge): Edge => ({ a: e.a * step, b: e.b })
  return { left: scale(l), right: scale(r) }
}

/**
 * Evens out the lighting: estimates the paper's brightness across the page (the bright end of
 * each block, so text doesn't count) and scales every pixel so the paper comes out near white.
 * Colours keep their hue and saturation, so highlighter stays highlighter. Works in place.
 */
export function flatten(img: Img, block = 48) {
  const gw = Math.ceil(img.width / block)
  const gh = Math.ceil(img.height / block)
  const grid = new Float32Array(gw * gh)
  const vals: number[] = []
  for (let gy = 0; gy < gh; gy++) {
    for (let gx = 0; gx < gw; gx++) {
      vals.length = 0
      for (let y = gy * block; y < Math.min(img.height, (gy + 1) * block); y += 3) {
        for (let x = gx * block; x < Math.min(img.width, (gx + 1) * block); x += 3) {
          const o = (y * img.width + x) * 4
          vals.push(Math.max(img.data[o], img.data[o + 1], img.data[o + 2]))
        }
      }
      vals.sort((a, b) => a - b)
      grid[gy * gw + gx] = vals[Math.floor(vals.length * 0.9)] ?? 255
    }
  }
  // A block full of ink or a picture has no paper to measure: lift it to its neighbours' median
  // (a median, not a max, so a block beside a brighter area isn't lifted too), then smooth.
  const lifted = new Float32Array(grid.length)
  const near: number[] = []
  for (let gy = 0; gy < gh; gy++) {
    for (let gx = 0; gx < gw; gx++) {
      near.length = 0
      for (let dy = -1; dy <= 1; dy++)
        for (let dx = -1; dx <= 1; dx++) {
          const x = gx + dx
          const y = gy + dy
          if (x >= 0 && y >= 0 && x < gw && y < gh) near.push(grid[y * gw + x])
        }
      near.sort((a, b) => a - b)
      lifted[gy * gw + gx] = Math.max(grid[gy * gw + gx], near[Math.floor(near.length / 2)])
    }
  }
  const bg = boxBlur(lifted, gw, gh, 1)
  const target = 245
  for (let y = 0; y < img.height; y++) {
    // Bilinear interpolation between block centres.
    const fy = Math.min(gh - 1, Math.max(0, y / block - 0.5))
    const y0 = Math.floor(fy)
    const y1 = Math.min(gh - 1, y0 + 1)
    const ty = fy - y0
    for (let x = 0; x < img.width; x++) {
      const fx = Math.min(gw - 1, Math.max(0, x / block - 0.5))
      const x0 = Math.floor(fx)
      const x1 = Math.min(gw - 1, x0 + 1)
      const tx = fx - x0
      const b =
        (bg[y0 * gw + x0] * (1 - tx) + bg[y0 * gw + x1] * tx) * (1 - ty) +
        (bg[y1 * gw + x0] * (1 - tx) + bg[y1 * gw + x1] * tx) * ty
      const k = Math.min(2.5, Math.max(0.8, target / Math.max(1, b)))
      const o = (y * img.width + x) * 4
      img.data[o] = img.data[o] * k
      img.data[o + 1] = img.data[o + 1] * k
      img.data[o + 2] = img.data[o + 2] * k
    }
  }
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
