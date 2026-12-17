// Shared shapes for Capture: words found by OCR and the passages made from them.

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

export type Colour = 'yellow' | 'green' | 'blue' | 'pink' | 'orange'

/** What was found on one word. */
export type Mark = { kind: 'highlight'; colour: Colour } | { kind: 'underline' } | null

export type PassageKind = 'highlight' | 'underline' | 'hand'

export type Passage = {
  id: string
  kind: PassageKind
  colour?: Colour
  /** First and last word (inclusive), by reading order. */
  start: number
  end: number
  text: string
  /** Mean OCR confidence of its words. */
  conf: number
  /** The user changed the text by hand. */
  edited: boolean
}

export type RGB = { r: number; g: number; b: number }
