// The book's page-turning logic, kept free of the DOM so it can be tested. Book.svelte feeds it
// pointer, wheel and key input and draws what it says.
//
// A book is a list of views: two-page spreads on a wide screen, single pages on a phone. Leaf i
// is the sheet between view i and view i+1: its front is the right-hand page of view i (or the
// whole page on a phone) and its back the left-hand page of view i+1. A turn moves one leaf
// from flat on the right (progress 0) to flat on the left (progress 1).

export type Turn = { leaf: number; progress: number }

/** The angle of leaf i, in degrees: 0 lies on the right, -180 on the left. */
export function leafAngle(i: number, current: number, turn: Turn | null): number {
  if (turn && turn.leaf === i) return -180 * clamp(turn.progress, 0, 1)
  return i < current ? -180 : 0
}

/** Stacking order: the leaf being turned on top, then the nearest leaves on each side. */
export function leafZ(i: number, current: number, leaves: number, turn: Turn | null): number {
  if (turn && turn.leaf === i) return leaves * 2 + 1
  return i < current ? i + 1 : leaves * 2 - i
}

/** Which leaf turns, and from which side, to go one view forward (+1) or back (-1). */
export function turnFor(current: number, views: number, dir: 1 | -1): Turn | null {
  if (dir === 1 && current < views - 1) return { leaf: current, progress: 0 }
  if (dir === -1 && current > 0) return { leaf: current - 1, progress: 1 }
  return null
}

/**
 * Whether a released drag completes the turn. Past halfway it completes; a quick fling
 * completes or cancels it from anywhere. velocity is progress per millisecond.
 */
export function completes(progress: number, velocity: number, dir: 1 | -1): boolean {
  const fling = 0.0012
  if (dir === 1) return velocity > fling || (velocity > -fling && progress > 0.5)
  return velocity < -fling || (velocity < fling && progress < 0.5)
}

/** Drag progress for a turn: how far the pointer has travelled across `span` pixels. */
export function dragProgress(startX: number, x: number, span: number, dir: 1 | -1): number {
  const moved = clamp((startX - x) / span, -1, 1)
  return dir === 1 ? clamp(moved, 0, 1) : clamp(1 + moved, 0, 1)
}

/**
 * Wheel and trackpad input to page turns: deltas add up to a threshold, then one turn. Input
 * keeps the gate shut until it has been quiet for `quiet` ms, so a trackpad's momentum can't
 * race through the book; a new gesture after the pause turns again.
 */
export class WheelGate {
  private sum = 0
  private last = -Infinity
  private shutUntil = -Infinity

  constructor(
    private threshold = 40,
    private quiet = 220,
  ) {}

  push(delta: number, now: number): -1 | 0 | 1 {
    const idle = now - this.last
    this.last = now
    if (now < this.shutUntil) {
      this.shutUntil = now + this.quiet
      return 0
    }
    if (idle > this.quiet) this.sum = 0
    this.sum += delta
    if (Math.abs(this.sum) < this.threshold) return 0
    const dir = this.sum > 0 ? 1 : -1
    this.sum = 0
    this.shutUntil = now + this.quiet
    return dir
  }

  /** Keep the gate shut until `until` (while a turn animates). */
  hold(until: number) {
    this.shutUntil = Math.max(this.shutUntil, until)
  }
}

/**
 * The idle nudge: after `first` ms without input the page corner lifts, then every `every` ms,
 * at most `max` times, and never again once the visitor has turned a page themselves.
 */
export class Nudger {
  private lastInput: number
  private lastNudge = -Infinity
  private count = 0
  private done = false

  constructor(
    now: number,
    private first = 6000,
    private every = 12000,
    private max = 3,
  ) {
    this.lastInput = now
  }

  input(now: number) {
    this.lastInput = now
  }

  turned() {
    this.done = true
  }

  /** Whether to nudge now (call it on a timer). */
  due(now: number, atEnd: boolean): boolean {
    if (this.done || atEnd || this.count >= this.max) return false
    const wait = this.count === 0 ? this.first : this.every
    return now - Math.max(this.lastInput, this.lastNudge) >= wait
  }

  nudged(now: number) {
    this.count++
    this.lastNudge = now
  }
}

export const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

/** Ease out, for turns finishing under their own weight. */
export const easeOut = (t: number) => 1 - Math.pow(1 - t, 3)
