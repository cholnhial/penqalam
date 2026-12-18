import { describe, expect, it } from 'vitest'
import { Nudger, WheelGate, completes, dragProgress, leafAngle, leafZ, turnFor } from './flip'

describe('leaves', () => {
  it('lie right of the current view, or turned to the left', () => {
    expect([0, 1, 2, 3].map((i) => leafAngle(i, 2, null))).toEqual([-180, -180, 0, 0])
    expect(leafAngle(2, 2, { leaf: 2, progress: 0.5 })).toBe(-90)
  })
  it('stack with the nearest leaves on top and the turning leaf above all', () => {
    // current view 2 of a 5-leaf book: left stack 0,1 (1 on top), right stack 2,3,4 (2 on top)
    const z = [0, 1, 2, 3, 4].map((i) => leafZ(i, 2, 5, null))
    expect(z[1]).toBeGreaterThan(z[0])
    expect(z[2]).toBeGreaterThan(z[3])
    expect(z[3]).toBeGreaterThan(z[4])
    expect(leafZ(3, 2, 5, { leaf: 3, progress: 0.2 })).toBeGreaterThan(Math.max(...z))
  })
  it('turn the right leaf in each direction, and stop at the ends', () => {
    expect(turnFor(0, 4, 1)).toEqual({ leaf: 0, progress: 0 })
    expect(turnFor(2, 4, -1)).toEqual({ leaf: 1, progress: 1 })
    expect(turnFor(3, 4, 1)).toBeNull()
    expect(turnFor(0, 4, -1)).toBeNull()
  })
})

describe('dragging', () => {
  it('maps pointer travel to progress', () => {
    expect(dragProgress(500, 300, 400, 1)).toBe(0.5)
    expect(dragProgress(500, 600, 400, 1)).toBe(0) // dragged the wrong way
    expect(dragProgress(100, 300, 400, -1)).toBe(0.5)
    expect(dragProgress(100, 900, 400, -1)).toBe(0)
  })
  it('completes past halfway, or on a fling either way', () => {
    expect(completes(0.6, 0, 1)).toBe(true)
    expect(completes(0.4, 0, 1)).toBe(false)
    expect(completes(0.2, 0.002, 1)).toBe(true) // quick flick forward
    expect(completes(0.8, -0.002, 1)).toBe(false) // flung back
    expect(completes(0.4, 0, -1)).toBe(true)
    expect(completes(0.8, -0.002, -1)).toBe(true)
  })
})

describe('WheelGate', () => {
  it('turns once per gesture and ignores momentum', () => {
    const g = new WheelGate(40, 200)
    const out: number[] = []
    // one gesture: many small deltas 16 ms apart, momentum trailing off over a second
    for (let t = 0; t < 1000; t += 16) out.push(g.push(t < 500 ? 12 : 4, t))
    expect(out.filter((d) => d !== 0)).toEqual([1])
  })
  it('turns again after a pause, and backwards for upward scrolls', () => {
    const g = new WheelGate(40, 200)
    expect(g.push(50, 0)).toBe(1)
    expect(g.push(50, 100)).toBe(0) // still shut
    expect(g.push(-50, 400)).toBe(-1)
  })
  it('lets small stray deltas fade out', () => {
    const g = new WheelGate(40, 200)
    expect(g.push(30, 0)).toBe(0)
    expect(g.push(30, 500)).toBe(0) // the first 30 was forgotten
  })
  it('stays shut while a turn animates', () => {
    const g = new WheelGate(40, 200)
    g.hold(1000)
    expect(g.push(80, 500)).toBe(0)
  })
})

describe('Nudger', () => {
  it('nudges after 6 s idle, then every 12 s, three times at most', () => {
    const n = new Nudger(0)
    expect(n.due(5999, false)).toBe(false)
    expect(n.due(6000, false)).toBe(true)
    n.nudged(6000)
    expect(n.due(17000, false)).toBe(false)
    expect(n.due(18000, false)).toBe(true)
    n.nudged(18000)
    n.nudged(30000)
    expect(n.due(99000, false)).toBe(false)
  })
  it('waits again after input, never on the last page, and stops once a page is turned', () => {
    const n = new Nudger(0)
    n.input(5000)
    expect(n.due(6000, false)).toBe(false)
    expect(n.due(11000, false)).toBe(true)
    expect(n.due(11000, true)).toBe(false)
    n.turned()
    expect(n.due(60000, false)).toBe(false)
  })
})
