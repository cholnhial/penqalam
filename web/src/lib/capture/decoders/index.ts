// Picks the decoder for a page: an AI model through OpenRouter (Penqalam's free reader, then the
// reader's own key; the server picks) unless the reader chose the phone. When neither can read
// it, the phone reads the page instead and says why.
import { ApiError } from '../../api'
import { readsWithAI, type Decoding } from '../../decoding'
import { openrouter } from './openrouter'
import { tesseract } from './tesseract'
import type { DecodeInput, Decoded, Decoder, OnProgress } from './types'

export type { DecodeInput, Decoded, Decoder, OnProgress } from './types'

export const decoders: Record<string, Decoder> = { [tesseract.id]: tesseract, [openrouter.id]: openrouter }

/** Why the page couldn't be read by the chosen model, in a few words. */
export function whyFailed(e: unknown): string {
  const code = e instanceof ApiError ? e.code : ''
  switch (code) {
    case 'reader_key_invalid':
      return 'OpenRouter refused your key'
    case 'reader_credit':
      return 'your OpenRouter account is out of credit'
    case 'reader_quota':
      return 'OpenRouter is busy'
    case 'reader_model':
      return "your key can't use the chosen model"
    case 'reader_no_provider':
      return 'no provider can read it without keeping the page; try another model in Settings'
    case 'reader_content_filter':
      return 'the model’s safety filter stopped on some of the text; another model in Settings may read it'
    case 'decode_timeout':
      return 'no answer in time'
    case 'community_limit':
      return 'you’ve read today’s free pages; add your own OpenRouter key in Settings for more'
    case 'community_empty':
      return 'the free reader’s credit has run out for now'
    case 'no_reader_key':
    case 'reader_key_lost':
      return 'your key needs entering again in Settings'
    case 'network':
      return "couldn't reach Penqalam"
    case 'too_many_requests':
      return 'too many pages at once'
    default:
      return 'something went wrong'
  }
}

export async function decodePage(
  input: DecodeInput,
  settings: Decoding | null,
  onProgress: OnProgress,
): Promise<Decoded & { notice?: string }> {
  if (readsWithAI(settings)) {
    try {
      return await openrouter.decode(input, onProgress)
    } catch (e) {
      console.warn('OpenRouter decoding failed', e)
      const code = e instanceof ApiError ? e.code : ''
      const notice =
        code === 'community_limit'
          ? 'You’ve read today’s free pages, so this one was read on your phone. Add your own OpenRouter key in Settings to read more with AI.'
          : code === 'community_empty'
            ? 'The free reader’s credit has run out for now, so this page was read on your phone.'
            : `The page couldn't be read (${whyFailed(e)}). It was read on your phone instead.`
      const unlifted = input.highlights ? ' Your highlighter marks weren’t lifted; only the AI reader can do that.' : ''
      return { ...(await tesseract.decode(input, onProgress)), notice: notice + unlifted }
    }
  }
  return tesseract.decode(input, onProgress)
}
