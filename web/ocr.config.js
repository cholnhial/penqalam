// The OCR engine (Tesseract.js) and its English model are served by Penqalam itself, never from
// a CDN: photos of pages stay on the phone, and nothing about them reaches a third party.
// This copies the files out of node_modules into static/ocr/<versions>/; the folder name
// changes with the package versions, so the server can cache it forever.
import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { join } from 'node:path'

/** @param {string} name */
const pkg = (name) => JSON.parse(readFileSync(new URL(`./node_modules/${name}/package.json`, import.meta.url), 'utf8'))

export const ocrDir = `${pkg('tesseract.js').version}-${pkg('tesseract.js-core').version}-eng${pkg('@tesseract.js-data/eng').version}`

const files = [
  ['tesseract.js/dist/worker.min.js', 'worker.min.js'],
  // LSTM-only builds; the browser loads the one its CPU supports.
  ['tesseract.js-core/tesseract-core-lstm.wasm.js', 'tesseract-core-lstm.wasm.js'],
  ['tesseract.js-core/tesseract-core-simd-lstm.wasm.js', 'tesseract-core-simd-lstm.wasm.js'],
  ['tesseract.js-core/tesseract-core-relaxedsimd-lstm.wasm.js', 'tesseract-core-relaxedsimd-lstm.wasm.js'],
  // The integer "best" English model (2.9 MB gzipped).
  ['@tesseract.js-data/eng/4.0.0_best_int/eng.traineddata.gz', 'eng.traineddata.gz'],
]

export function copyOCRFiles() {
  const root = new URL('./static/ocr/', import.meta.url).pathname
  const dir = join(root, ocrDir)
  if (existsSync(root)) {
    for (const old of readdirSync(root)) if (old !== ocrDir) rmSync(join(root, old), { recursive: true, force: true })
  }
  mkdirSync(dir, { recursive: true })
  for (const [from, to] of files) {
    const target = join(dir, to)
    if (!existsSync(target)) cpSync(new URL(`./node_modules/${from}`, import.meta.url).pathname, target)
  }
}

/** Vite plugin: copies the files when dev or build starts and exposes the folder as __OCR_DIR__. */
export function selfHostOCR() {
  return {
    name: 'penqalam-self-host-ocr',
    config: () => ({ define: { __OCR_DIR__: JSON.stringify(ocrDir) } }),
    buildStart: copyOCRFiles,
  }
}
