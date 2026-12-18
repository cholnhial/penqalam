// Picks the decoder for a page: OpenAI when the reader chose it and has a key, else the phone.
// When OpenAI fails, the phone reads the page instead and says why.
import { ApiError } from '../../api'
import type { Decoding } from '../../decoding'
import { openai } from './openai'
import { tesseract } from './tesseract'
import type { DecodeInput, Decoded, Decoder, OnProgress } from './types'

export type { DecodeInput, Decoded, Decoder, OnProgress } from './types'

export const decoders: Record<string, Decoder> = { [tesseract.id]: tesseract, [openai.id]: openai }

/** Why OpenAI couldn't read the page, in a few words. */
export function whyFailed(e: unknown): string {
  const code = e instanceof ApiError ? e.code : ''
  switch (code) {
    case 'openai_key_invalid':
      return 'OpenAI refused your key'
    case 'openai_quota':
      return 'your OpenAI account is out of credit or busy'
    case 'openai_model':
      return "your key can't use the chosen model"
    case 'openai_content_filter':
      return 'its safety filter stopped on some of the text, and other models do the same'
    case 'decode_timeout':
      return 'no answer in time'
    case 'no_openai_key':
    case 'openai_key_lost':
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
  if (settings?.decoder === 'openai' && settings.openai.hasKey) {
    try {
      return await openai.decode(input, onProgress)
    } catch (e) {
      console.warn('OpenAI decoding failed', e)
      const notice = `OpenAI couldn't read this page (${whyFailed(e)}). It was read on your phone instead.`
      return { ...(await tesseract.decode(input, onProgress)), notice }
    }
  }
  return tesseract.decode(input, onProgress)
}
