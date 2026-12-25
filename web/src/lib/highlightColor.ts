// The highlighter colours a lifted highlight can have (internal/decode.Colours). One made by hand
// or imported has none, and looks yellow. Class names are written out so Tailwind finds them.
export type HighlightColor = 'yellow' | 'green' | 'blue' | 'pink' | 'orange' | 'purple'

const looks: Record<HighlightColor, { bg: string; edge: string }> = {
  yellow: { bg: 'bg-hl-yellow', edge: 'border-l-hl-yellow' },
  green: { bg: 'bg-hl-green', edge: 'border-l-hl-green' },
  blue: { bg: 'bg-hl-blue', edge: 'border-l-hl-blue' },
  pink: { bg: 'bg-hl-pink', edge: 'border-l-hl-pink' },
  orange: { bg: 'bg-hl-orange', edge: 'border-l-hl-orange' },
  purple: { bg: 'bg-hl-purple', edge: 'border-l-hl-purple' },
}

const look = (c?: HighlightColor | '') => looks[c || 'yellow'] ?? looks.yellow

/** Behind the words. */
export const highlightBg = (c?: HighlightColor | '') => look(c).bg
/** The left edge of its card. */
export const highlightEdge = (c?: HighlightColor | '') => look(c).edge
/** "Green highlight", for screen readers. */
export const highlightName = (c: HighlightColor) => `${c[0].toUpperCase()}${c.slice(1)} highlight`
