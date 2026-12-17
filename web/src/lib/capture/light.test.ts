import { describe, expect, it } from 'vitest'
import { evenLight } from './light'

describe('evenLight', () => {
  it('makes paper white in shadow and in light, and keeps ink dark', () => {
    const w = 400
    const h = 300
    const v = new Float32Array(w * h)
    // Paper from 230 (left) down to 120 (a shadow on the right), with dark strokes in both.
    for (let y = 0; y < h; y++)
      for (let x = 0; x < w; x++) {
        const paper = 230 - (110 * x) / w
        const ink = y % 20 < 3 && x % 30 < 18
        v[y * w + x] = ink ? paper * 0.3 : paper
      }
    const out = evenLight(v, w, h)
    const at = (x: number, y: number) => out[y * w + x]
    expect(at(10, 10)).toBeGreaterThan(235) // paper in the light (235 and up reads as white)
    expect(at(380, 10)).toBeGreaterThan(235) // paper in the shadow
    expect(at(5, 1)).toBeLessThan(100) // ink in the light
    expect(at(365, 1)).toBeLessThan(100) // ink in the shadow
  })
})
