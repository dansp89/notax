import type { Worker } from 'tesseract.js'
import { findKey } from './findKey'
import { toGray } from './repairQr'
import { findTurn, flatten } from './straighten'

/** Lado maior da imagem lida em cada tentativa, e se ela é virada de cabeça para baixo. */
const ATTEMPTS = [
  [1600, 0],
  [1600, 180],
  [2400, 0],
  [2400, 180],
  [1100, 0],
] as const

/** Lê a chave de acesso impressa. Tudo acontece no aparelho: a foto não é enviada. */
export async function readKey(photo: ImageBitmap): Promise<string | null> {
  const worker = await createReader()
  const turn = measure(photo)
  try {
    for (const [limit, flip] of ATTEMPTS) {
      const { data } = await worker.recognize(clean(draw(photo, limit, turn + flip)))
      const key = findKey(data.text)
      if (key) return key
    }
    return null
  } finally {
    await worker.terminate() // devolve a memória ao aparelho
  }
}

/** O leitor é grande: só é carregado quando alguém fotografa uma chave. */
async function createReader(): Promise<Worker> {
  const [{ default: tesseract }, { default: workerPath }, { default: corePath }, { default: language }] = await Promise.all([
    import('tesseract.js'),
    import('tesseract.js/dist/worker.min.js?url'),
    import('tesseract.js-core/tesseract-core-simd-lstm.wasm.js?url'),
    import('@tesseract.js-data/eng/4.0.0_best_int/eng.traineddata.gz?url'),
  ])
  const absolute = (path: string) => new URL(path, location.href).href
  const worker = await tesseract.createWorker('eng', tesseract.OEM.LSTM_ONLY, {
    workerPath: absolute(workerPath),
    corePath: absolute(corePath),
    // A biblioteca acrescenta o nome do arquivo ao endereço: depois de "?", ele não muda o que é pedido.
    langPath: `${absolute(language)}?`,
    workerBlobURL: false, // a política de segurança só aceita arquivos do próprio site
    cacheMethod: 'none',
  })
  // Linhas soltas: em papel curvo ou foto de lado, cada uma tem a própria inclinação.
  await worker.setParameters({ tessedit_pageseg_mode: tesseract.PSM.SPARSE_TEXT })
  return worker
}

/** Mede a inclinação em uma cópia pequena: o resultado é o mesmo, muito mais rápido. */
function measure(photo: ImageBitmap): number {
  const { canvas } = draw(photo, 1000, 0)
  const image = canvas.getContext('2d')!.getImageData(0, 0, canvas.width, canvas.height)
  return findTurn(flatten(toGray(image), image.width, image.height), image.width, image.height)
}

function clean(context: CanvasRenderingContext2D): HTMLCanvasElement {
  const { width, height } = context.canvas
  const image = context.getImageData(0, 0, width, height)
  const flat = flatten(toGray(image), width, height)
  for (let i = 0; i < flat.length; i++) image.data[i * 4] = image.data[i * 4 + 1] = image.data[i * 4 + 2] = flat[i]!
  context.putImageData(image, 0, 0)
  return context.canvas
}

function draw(photo: ImageBitmap, limit: number, degrees: number): CanvasRenderingContext2D {
  const scale = Math.min(2, limit / Math.max(photo.width, photo.height))
  const w = photo.width * scale, h = photo.height * scale
  const turn = (degrees * Math.PI) / 180
  const sin = Math.abs(Math.sin(turn)), cos = Math.abs(Math.cos(turn))
  const canvas = document.createElement('canvas')
  canvas.width = Math.round(w * cos + h * sin)
  canvas.height = Math.round(w * sin + h * cos)
  const context = canvas.getContext('2d', { willReadFrequently: true })!
  context.fillStyle = '#fff'
  context.fillRect(0, 0, canvas.width, canvas.height)
  context.imageSmoothingQuality = 'high'
  context.translate(canvas.width / 2, canvas.height / 2)
  context.rotate(turn)
  context.drawImage(photo, -w / 2, -h / 2, w, h)
  context.resetTransform()
  return context
}
