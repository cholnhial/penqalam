import type { HighlightColor } from '../highlightColor'

// Shared shapes for Capture: words found by OCR, and the passages the user selects on the page.

export type Box = { x0: number; y0: number; x1: number; y1: number }

export type Word = {
  /** Position in reading order (block → paragraph → line → word). */
  i: number
  text: string
  /** OCR confidence, 0–100. */
  conf: number
  box: Box
  line: number
  para: number
}

export type Line = {
  i: number
  box: Box
  /** Baseline from (x0, y0) to (x1, y1), in image pixels. */
  baseline: Box
}

/** A run of words the user selected: tokens `start` to `end` (inclusive) of the page (see doc.ts). */
export type Passage = {
  id: string
  start: number
  end: number
  text: string
  /** The user changed the text by hand. */
  edited: boolean
  /** The highlighter's colour, when it was lifted off the page. */
  color?: HighlightColor
}
