/// <reference path="./libheif.d.ts" />
/** Extensões explícitas: alguns sistemas não reconhecem estes formatos como imagem. */
export const PHOTO_TYPES = 'image/*,.heic,.heif,.avif'
const MAX_SIZE = 50 * 1024 * 1024

/** Abre a foto com o navegador. HEIC e HEIF, quando ele não os conhece, usam uma biblioteca carregada sob demanda. */
export async function loadPhoto(file: Blob): Promise<ImageBitmap> {
  if (file.size > MAX_SIZE) throw new Error('foto grande demais')
  try {
    return await createImageBitmap(file)
  } catch (e) {
    if (!isHeif(new Uint8Array(await file.slice(0, 64).arrayBuffer()))) throw e
    return createImageBitmap(await decodeHeif(new Uint8Array(await file.arrayBuffer())))
  }
}

const brands = new Set(['heic', 'heix', 'heim', 'heis', 'hevc', 'hevx', 'mif1', 'msf1'])

/** Reconhece pelo conteúdo: a extensão e o tipo informados podem faltar ou estar errados. */
export function isHeif(head: Uint8Array): boolean {
  const text = (from: number) => String.fromCharCode(...head.subarray(from, from + 4))
  if (head.length < 12 || text(4) !== 'ftyp') return false
  const end = Math.min(head.length, new DataView(head.buffer, head.byteOffset).getUint32(0))
  for (let i = 8; i + 4 <= end; i += 4) if (i !== 12 && brands.has(text(i))) return true
  return false
}

interface HeifImage {
  get_width(): number
  get_height(): number
  is_primary?(): boolean
  display(target: ImageData, done: (result: ImageData | null) => void): void
  free?(): void
}
interface Heif {
  HeifDecoder: new () => { decode(data: Uint8Array): HeifImage[] }
}
let heif: Promise<Heif> | undefined

async function loadHeif(): Promise<Heif> {
  const { default: create } = (await import('libheif-js/libheif-wasm/libheif-bundle.mjs')) as unknown as { default: () => Promise<Heif> | Heif }
  return create()
}

async function decodeHeif(data: Uint8Array): Promise<ImageData> {
  const { HeifDecoder } = await (heif ??= loadHeif().catch((e) => {
    heif = undefined // uma falha de rede não impede a próxima tentativa
    throw e
  }))
  const images = new HeifDecoder().decode(data)
  const image = images.find((i) => i.is_primary?.()) ?? images[0]
  if (!image) throw new Error('foto ilegível')
  try {
    const target = new ImageData(image.get_width(), image.get_height())
    return await new Promise((resolve, reject) => image.display(target, (r) => (r ? resolve(r) : reject(new Error('foto ilegível')))))
  } finally {
    for (const i of images) i.free?.()
  }
}
