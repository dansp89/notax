import { placeOf, type Found, type Point } from './frame'
import type { QrAnswer } from './qrWorker'
import { repairQr, type Pixels } from './repairQr'

interface Detector {
  detect(source: ImageBitmapSource): Promise<{ rawValue: string; cornerPoints?: Point[] }[]>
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
async function decode(source: Source): Promise<Found | null> {
  const detector = await (native ??= createNative())
  if (detector) {
    const code = (await detector.detect(source))[0]
    return code?.rawValue ? { value: code.rawValue, place: placeOf(code.cornerPoints ?? []) } : null
  }
  const image = pixels(source, 1200)
  if (!image) return null
  const code = await read(image)
  if (!code?.data) return null
  const { topLeftCorner, topRightCorner, bottomRightCorner, bottomLeftCorner } = code.location
  const scale = (source instanceof HTMLVideoElement ? source.videoWidth : source.width) / image.width
  const corners = [topLeftCorner, topRightCorner, bottomRightCorner, bottomLeftCorner].map(({ x, y }) => ({ x: x * scale, y: y * scale }))
  return { value: code.data, place: placeOf(corners) }
}

async function read({ data, width, height }: Pixels) {
  const { default: jsQR } = await import('jsqr')
  return jsQR(data, width, height)
}

async function decodeDamaged(source: Source, limits: number[]): Promise<string | null> {
  for (const limit of limits) {
    const image = pixels(source, limit)
    if (!image) return null
    for (const repaired of repairQr(image)) {
      const value = (await read(repaired))?.data
      if (value) return value
    }
  }
  return null
}

/** Lê uma foto. Se nenhum código for achado, procura um com a borda cortada. */
export async function decodePhoto(photo: ImageBitmap, limits = [1200, 1600, 1000, 2000, 2600]): Promise<string | null> {
  return (await decode(photo).catch(() => null))?.value ?? decodeDamaged(photo, limits)
}

/** Lê os quadros da câmera. O reparo é mais lento e roda só de vez em quando. */
export function frameDecoder() {
  let frames = 0
  let worker: Worker | undefined
  let broken = false // sem o processo separado, ainda dá para ler na página
  async function read(video: HTMLVideoElement): Promise<Found> {
    const turn = frames++
    const repair = turn % 4 === 3
    const own = !!(await (native ??= createNative()))
    // O leitor do aparelho já trabalha fora da página, mas não conserta códigos cortados.
    if (own) {
      const found = await decode(video).catch(() => null)
      if (found || !repair) return found ?? { value: null }
    }
    if (broken || typeof OffscreenCanvas === 'undefined') {
      return (own ? null : await decode(video).catch(() => null)) ?? { value: repair ? await decodeDamaged(video, [1200]) : null }
    }
    const { videoWidth, videoHeight } = video
    if (!videoWidth) return { value: null }
    // Um quadro sim, outro não em tamanho maior: acha também o código pequeno ou longe.
    const scale = Math.min(1, (turn % 4 === 1 ? 1900 : 1200) / Math.max(videoWidth, videoHeight))
    const frame = await createImageBitmap(video, { resizeWidth: Math.round(videoWidth * scale), resizeHeight: Math.round(videoHeight * scale), resizeQuality: 'medium' })
    worker ??= new Worker(new URL('./qrWorker.ts', import.meta.url), { type: 'module' })
    const { value, corners } = await ask(worker, frame, repair).catch((e) => {
      broken = true
      throw e
    })
    return { value, place: corners && placeOf(corners.map(({ x, y }) => ({ x: x / scale, y: y / scale }))) }
  }
  return { read, close: () => worker?.terminate() }
}

const ask = (worker: Worker, frame: ImageBitmap, repair: boolean) =>
  new Promise<QrAnswer>((resolve, reject) => {
    worker.onmessage = (e: MessageEvent<QrAnswer>) => resolve(e.data)
    worker.onerror = () => reject(new Error('o leitor de QR Code não abriu'))
    worker.postMessage({ frame, repair }, [frame])
  })
