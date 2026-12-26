import { repairQr, type Pixels } from './repairQr'

interface Detector {
  detect(source: ImageBitmapSource): Promise<{ rawValue: string }[]>
}
interface DetectorClass {
  new (options: { formats: string[] }): Detector
  getSupportedFormats(): Promise<string[]>
}
type Source = HTMLVideoElement | ImageBitmap

let native: Promise<Detector | null> | undefined
const canvas = () => document.createElement('canvas').getContext('2d', { willReadFrequently: true })!
let context: CanvasRenderingContext2D | undefined

async function createNative() {
  const Native = (globalThis as { BarcodeDetector?: DetectorClass }).BarcodeDetector
  const formats = Native ? await Native.getSupportedFormats().catch((): string[] => []) : []
  return Native && formats.includes('qr_code') ? new Native({ formats: ['qr_code'] }) : null
}

function pixels(source: Source, limit: number): Pixels | null {
  const [w, h] = source instanceof HTMLVideoElement ? [source.videoWidth, source.videoHeight] : [source.width, source.height]
  if (!w || !h) return null
  const scale = Math.min(1, limit / Math.max(w, h))
  context ??= canvas()
  context.canvas.width = Math.round(w * scale)
  context.canvas.height = Math.round(h * scale)
  context.imageSmoothingQuality = 'high'
  context.drawImage(source, 0, 0, context.canvas.width, context.canvas.height)
  return context.getImageData(0, 0, context.canvas.width, context.canvas.height)
}

/** Usa o leitor do navegador ou, quando não existe, uma biblioteca carregada sob demanda. */
async function decode(source: Source): Promise<string | null> {
  const detector = await (native ??= createNative())
  if (detector) return (await detector.detect(source))[0]?.rawValue || null
  const image = pixels(source, 1200)
  return image && read(image)
}

async function read({ data, width, height }: Pixels) {
  const { default: jsQR } = await import('jsqr')
  return jsQR(data, width, height)?.data || null
}

async function decodeDamaged(source: Source, limits: number[]): Promise<string | null> {
  for (const limit of limits) {
    const image = pixels(source, limit)
    if (!image) return null
    for (const repaired of repairQr(image)) {
      const value = await read(repaired)
      if (value) return value
    }
  }
  return null
}

/** Lê uma foto. Se nenhum código for achado, procura um com a borda cortada. */
export async function decodePhoto(photo: ImageBitmap): Promise<string | null> {
  return (await decode(photo).catch(() => null)) ?? decodeDamaged(photo, [1200, 1600, 1000, 2000, 2600])
}

/** Lê os quadros da câmera. O reparo é mais lento e roda só de vez em quando. */
export function frameDecoder() {
  let frames = 0
  return async (video: HTMLVideoElement) => (await decode(video).catch(() => null)) ?? (++frames % 4 === 0 ? decodeDamaged(video, [1200]) : null)
}
