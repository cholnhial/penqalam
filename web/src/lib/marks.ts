// Marks the words of a search in a result, matching as the server does
// (internal/highlights/search.go): case aside, and curly quotes the same as straight ones.

export type Part = { text: string; mark: boolean }

export const fold = (s: string) => s.toLowerCase().replace(/[’‘‛]/g, "'").replace(/[“”„]/g, '"')

/** The distinct words of a query, folded. */
export const queryWords = (q: string) => [...new Set(fold(q).split(/\s+/).filter(Boolean))]

const pattern = (w: string) =>
  [...w]
    .map((c) => (c === "'" ? "['’‘‛]" : c === '"' ? '["“”„]' : c.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
    .join('')

/** Splits text into plain and marked parts; overlapping words merge into one mark. */
export function marks(text: string, q: string): Part[] {
  const words = queryWords(q)
  if (!words.length || !text) return text ? [{ text, mark: false }] : []
  const hit = new Array<boolean>(text.length).fill(false)
  for (const w of words) {
    const one = new RegExp(pattern(w), 'giu')
    for (const m of text.matchAll(one)) hit.fill(true, m.index, m.index + m[0].length)
  }
  const out: Part[] = []
  for (let i = 0; i < text.length; i++) {
    const last = out[out.length - 1]
    if (last && last.mark === hit[i]) last.text += text[i]
    else out.push({ text: text[i], mark: hit[i] })
  }
  return out
}
