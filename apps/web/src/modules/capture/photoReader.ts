import { api, ApiError } from '../../lib/api'
import { once, one } from '../../lib/live'
import type { Reading } from './findKey'
import { readKey, seeKey } from './readKey'

/** Lado maior da foto enviada: os números continuam nítidos, e o envio é rápido. */
const SIDE = 2600
/** Com o serviço ligado, não vale esperar muito por um aparelho lento. */
const LOCAL_PATIENCE = 12_000

/** Nome do serviço que lê as fotos difíceis, ou vazio quando elas só são lidas no aparelho. */
export const photoReaderName = () =>
  once(one<{ name: string }>('/nfce/photo-reader'))
    .then((r) => r.name)
    .catch(() => '')

/**
 * Lê a chave de uma foto. O aparelho tenta primeiro; se não conseguir e houver um
 * serviço configurado na instalação, a foto é enviada a ele. Sem uma chave certa,
 * devolve o que foi lido, para a pessoa completar.
 */
export async function keyFromPhoto(photo: ImageBitmap, onSend?: () => void): Promise<Reading | null> {
  const service = await photoReaderName()
  const seen = await seeKey(photo, service ? LOCAL_PATIENCE : undefined).catch((e) => {
    if (!service) throw e
    return null
  })
  if (seen?.value) return sure(seen.value)
  const rest = async () => sure(await readKey(photo)) ?? seen?.draft ?? null
  if (!service) return rest()
  onSend?.()
  try {
    return await askService(photo)
  } catch (e) {
    if (e instanceof ApiError && e.code === 'KEY_NOT_FOUND') return seen?.draft ?? null
    // Sem o serviço, ainda restam as tentativas mais demoradas do aparelho.
    const reading = await rest().catch(() => seen?.draft ?? null)
    if (reading) return reading
    throw e
  }
}
const sure = (key: string | null): Reading | null => (key ? { key, doubts: [] } : null)

/** Pede a leitura ao serviço configurado. `live` é um quadro da câmera: uma tentativa só, e nada de rascunho. */
export async function askService(photo: ImageBitmap, live = false): Promise<Reading> {
  const { accessKey, draft, doubts } = await api<{ accessKey: string; draft: string; doubts: number[] }>('POST', `/nfce/photo-reader?${live ? 'live' : 'draft'}=true`, await toJpeg(photo))
  return { key: accessKey || draft, doubts: doubts ?? [] }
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
  return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('foto ilegível'))), 'image/jpeg', 0.85))
}
