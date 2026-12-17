// Barcode detection for the scanner. Uses the browser's own BarcodeDetector where it reads
// EAN-13 (Android Chrome); elsewhere (iPhone, Firefox, desktop) it loads a WebAssembly build of
// ZXing. The .wasm file is bundled with the app and served by Penqalam, never from a CDN.

export type Detector = { detect(source: CanvasImageSource): Promise<{ rawValue: string }[]> }

type NativeDetectorClass = {
  new (opts: { formats: string[] }): Detector
  getSupportedFormats(): Promise<string[]>
}

export async function createDetector(): Promise<Detector> {
  const Native = (globalThis as { BarcodeDetector?: NativeDetectorClass }).BarcodeDetector
  if (Native) {
    try {
      if ((await Native.getSupportedFormats()).includes('ean_13')) return new Native({ formats: ['ean_13'] })
    } catch {
      // fall through to the WebAssembly reader
    }
  }
  const [{ BarcodeDetector, prepareZXingModule }, { default: wasmURL }] = await Promise.all([
    import('barcode-detector/ponyfill'),
    import('zxing-wasm/reader/zxing_reader.wasm?url'),
  ])
  await prepareZXingModule({
    overrides: { locateFile: (path: string, prefix: string) => (path.endsWith('.wasm') ? wasmURL : prefix + path) },
    fireImmediately: true,
  })
  return new BarcodeDetector({ formats: ['ean_13'] })
}
