// The colour of the paper in a photo of a page.
import type { RGB } from './types'

/** The paper's colour: the median of the brightest third of the image (sampled). */
export function paperColour(data: Uint8ClampedArray, width: number, height: number): RGB {
  const step = Math.max(1, Math.floor(Math.sqrt((width * height) / 40000)))
  const samples: [number, number, number, number][] = []
  for (let y = 0; y < height; y += step) {
    for (let x = 0; x < width; x += step) {
      const o = (y * width + x) * 4
      const r = data[o], g = data[o + 1], b = data[o + 2]
      samples.push([r + g + b, r, g, b])
    }
  }
  samples.sort((a, b) => a[0] - b[0])
  const bright = samples.slice(Math.floor(samples.length * 0.67))
  const med = (k: 1 | 2 | 3) => {
    const v = bright.map((s) => s[k]).sort((a, b) => a - b)
    return Math.max(1, v[Math.floor(v.length / 2)] ?? 255)
  }
  return { r: med(1), g: med(2), b: med(3) }
}
