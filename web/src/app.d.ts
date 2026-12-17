// See https://svelte.dev/docs/kit/types#app.d.ts
declare global {
  /** static/ocr/<this>/ holds the self-hosted OCR engine and model (see ocr.config.js). */
  const __OCR_DIR__: string
  namespace App {}
}

export {}
