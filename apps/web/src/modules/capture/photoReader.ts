import { api, ApiError } from '../../lib/api'
import { once, one } from '../../lib/live'
import { readKey, seeKey } from './readKey'

/** Lado maior da foto enviada: os números continuam nítidos, e o envio é rápido. */
const SIDE = 2000
/** Com o serviço ligado, não vale esperar muito por um aparelho lento. */
const LOCAL_PATIENCE = 12_000

/** Nome do serviço que lê as fotos difíceis, ou vazio quando elas só são lidas no aparelho. */
export const photoReaderName = () =>
  once(one<{ name: string }>('/nfce/photo-reader'))
    .then((r) => r.name)
    .catch(() => '')

/**
 * Lê a chave de uma foto. O aparelho tenta primeiro; se não conseguir e houver um
 * serviço configurado na instalação, a foto é enviada a ele.
 */
export async function keyFromPhoto(photo: ImageBitmap, onSend?: () => void): Promise<string | null> {
  if (!(await photoReaderName())) return readKey(photo)
  const seen = await seeKey(photo, LOCAL_PATIENCE).catch(() => null)
  if (seen?.value) return seen.value
  onSend?.()
  try {
    return (await api<{ accessKey: string }>('POST', '/nfce/photo-reader', await toJpeg(photo))).accessKey
  } catch (e) {
    if (e instanceof ApiError && e.code === 'KEY_NOT_FOUND') return null
    // Sem o serviço, ainda restam as tentativas mais demoradas do aparelho.
    const key = await readKey(photo).catch(() => null)
    if (key) return key
    throw e
  }
}

async function toJpeg(photo: ImageBitmap): Promise<Blob> {
  const scale = Math.min(1, SIDE / Math.max(photo.width, photo.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(photo.width * scale))
  canvas.height = Math.max(1, Math.round(photo.height * scale))
  const context = canvas.getContext('2d')!
  context.fillStyle = '#fff'
  context.fillRect(0, 0, canvas.width, canvas.height)
  context.imageSmoothingQuality = 'high'
  context.drawImage(photo, 0, 0, canvas.width, canvas.height)
  return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('foto ilegível'))), 'image/jpeg', 0.88))
}
