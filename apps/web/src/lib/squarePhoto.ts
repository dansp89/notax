import { loadPhoto } from '../modules/capture/loadPhoto'

const SIDE = 512

/**
 * Deixa a imagem quadrada e pequena. "cover" recorta o centro, bom para rostos.
 * "contain" mantém tudo, com fundo transparente, bom para logotipos.
 */
export async function squarePhoto(file: Blob, fit: 'cover' | 'contain'): Promise<Blob> {
  const photo = await loadPhoto(file)
  try {
    const cut = (fit === 'cover' ? Math.min : Math.max)(photo.width, photo.height)
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = Math.min(SIDE, cut)
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('canvas indisponível')
    if (fit === 'cover') {
      ctx.fillStyle = '#fff' // JPEG não tem transparência
      ctx.fillRect(0, 0, canvas.width, canvas.height)
    }
    ctx.imageSmoothingQuality = 'high'
    const scale = canvas.width / cut
    const [w, h] = [photo.width * scale, photo.height * scale]
    ctx.drawImage(photo, (canvas.width - w) / 2, (canvas.height - h) / 2, w, h)
    return await new Promise((resolve, reject) =>
      canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('foto ilegível'))), fit === 'cover' ? 'image/jpeg' : 'image/png', 0.9),
    )
  } finally {
    photo.close()
  }
}
