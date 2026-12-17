// Shared shapes for Capture: words found by OCR and the passages the user selects from them.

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

/** A run of words the user selected, from `start` to `end` (inclusive) in reading order. */
export type Passage = {
  id: string
  start: number
  end: number
  text: string
  /** Mean OCR confidence of its words. */
  conf: number
  /** The user changed the text by hand. */
  edited: boolean
}

export type RGB = { r: number; g: number; b: number }
