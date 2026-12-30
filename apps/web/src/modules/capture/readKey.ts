import type { Worker } from 'tesseract.js'
import { draftOf, findKey } from './findKey'
import { keyRegion, type Found, type Word } from './frame'
import { toGray } from './repairQr'
import { findTurn, flatten } from './straighten'

/** Lado maior da imagem na primeira leitura. */
const FIRST = 1600
/** Lado maior da imagem lida em cada nova tentativa, e se ela é virada de cabeça para baixo. */
const ATTEMPTS = [
  [1600, 180],
  [2400, 0],
  [2400, 180],
  [1100, 0],
] as const

/** Tempo sem uso até devolver a memória ao aparelho. Em um lote, o mesmo leitor serve a todas as fotos. */
const IDLE = 30_000
/** Sem isto, um leitor travado deixaria a pessoa esperando para sempre. */
const PATIENCE = 60_000
let reader: Promise<Worker> | undefined
let using = 0
let idle: ReturnType<typeof setTimeout> | undefined

/** Insiste em uma foto que `seeKey` não leu, em outros tamanhos e virada, até acabar o tempo. Tudo acontece no aparelho: a foto não é enviada. */
export const readKey = (photo: ImageBitmap, budget: number) => withReader(PATIENCE, async (worker) => {
  const until = Date.now() + budget
  const turn = measure(photo)
  for (const [limit, flip] of ATTEMPTS) {
    if (Date.now() > until) break
    const { data } = await worker.recognize(clean(draw(photo, limit, turn + flip)))
    const key = findKey(data.text)
    if (key) return key
  }
  return null
})

/**
 * Uma tentativa só, para os quadros da câmera: o próximo vem em seguida. Diz também
 * onde a chave está, mesmo que ainda não dê para lê-la.
 */
export const seeKey = (photo: ImageBitmap, patience = PATIENCE) => withReader(patience, async (worker): Promise<Found> => {
  const turn = measure(photo)
  const context = draw(photo, FIRST, turn)
  const { width, height } = context.canvas
  const { data } = await worker.recognize(clean(context), {}, { text: true, blocks: true })
  const words: Word[] = data.blocks?.flatMap((b) => b.paragraphs.flatMap((p) => p.lines.flatMap((l) => l.words))) ?? []
  const region = keyRegion(words)
  if (!region) return { value: findKey(data.text) }
  // Desfaz o giro e a escala da imagem preparada para a leitura.
  const scale = scaleOf(photo, FIRST), back = (-turn * Math.PI) / 180
  const x = (region.x0 + region.x1 - width) / 2, y = (region.y0 + region.y1 - height) / 2
  const { x0, y0, x1, y1 } = region
  const inside = words.filter(({ bbox: b }) => b.x0 >= x0 && b.x1 <= x1 && b.y0 >= y0 && b.y1 <= y1)
  return {
    value: findKey(data.text),
    draft: draftOf(inside.flatMap((w) => w.symbols ?? [])) ?? undefined,
    place: {
      x: photo.width / 2 + (x * Math.cos(back) - y * Math.sin(back)) / scale,
      y: photo.height / 2 + (x * Math.sin(back) + y * Math.cos(back)) / scale,
      width: (region.x1 - region.x0) / scale,
      height: (region.y1 - region.y0) / scale,
      turn: -turn,
    },
  }
})

async function withReader<T>(patience: number, read: (worker: Worker) => Promise<T>): Promise<T> {
  clearTimeout(idle)
  using++
  let late: ReturnType<typeof setTimeout> | undefined
  try {
    const stuck = new Promise<never>((_, reject) => (late = setTimeout(() => reject(new Error('o leitor não respondeu')), patience)))
    return await Promise.race([(reader ??= createReader()).then(read), stuck])
  } catch (e) {
    release() // uma falha de rede ou de memória não impede a próxima tentativa
    throw e
  } finally {
    clearTimeout(late)
    if (!--using) idle = setTimeout(release, IDLE)
  }
}

function release() {
  void reader?.then((worker) => worker.terminate()).catch(() => {})
  reader = undefined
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

const scaleOf = (photo: ImageBitmap, limit: number) => Math.min(2, limit / Math.max(photo.width, photo.height))

function draw(photo: ImageBitmap, limit: number, degrees: number): CanvasRenderingContext2D {
  const scale = scaleOf(photo, limit)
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
