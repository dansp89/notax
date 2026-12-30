/** Lado da cópia usada para medir o quadro, e da miniatura usada para comparar dois deles. */
const SIDE = 240
const GRID = 12
/** Diferença média de brilho, de 0 a 255, até a qual a cena ainda é a mesma. */
const SAME = 9
/** Contraste entre pontos vizinhos em um papel impresso e em foco. Mesa lisa e quadro borrado ficam abaixo. */
const DETAIL = 3
const PAUSE = 2_500
const TRIES_PER_SCENE = 2
const TRIES = 8

export interface Scene {
  thumb: number[]
  detail: number
}

/** Resume um quadro em tons de cinza. */
export function summarize(gray: ArrayLike<number>, width: number, height: number): Scene {
  const sums = new Array<number>(GRID * GRID).fill(0), counts = new Array<number>(GRID * GRID).fill(0)
  let edges = 0
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const v = gray[y * width + x]!
      const cell = Math.floor((y * GRID) / height) * GRID + Math.floor((x * GRID) / width)
      sums[cell]! += v
      counts[cell]!++
      if (x) edges += Math.abs(v - gray[y * width + x - 1]!)
    }
  }
  return { thumb: sums.map((s, i) => s / Math.max(1, counts[i]!)), detail: edges / Math.max(1, (width - 1) * height) }
}

const same = (a: Scene | undefined, b: Scene) => !!a && a.thumb.reduce((n, v, i) => n + Math.abs(v - b.thumb[i]!), 0) / a.thumb.length < SAME

/**
 * Decide quando um quadro vale uma leitura pelo serviço, que é paga: só com a câmera
 * parada em algo impresso, um pedido por vez e sem insistir na mesma imagem.
 */
export function createLive(now = Date.now) {
  let last: Scene | undefined, tried: Scene | undefined
  let onScene = 0, failures = 0, rest = 0
  return {
    /** Verdadeiro quando este quadro deve ser enviado. */
    offer(scene: Scene): boolean {
      const steady = same(last, scene)
      last = scene
      if (!steady || scene.detail < DETAIL || failures >= TRIES || now() < rest) return false
      if (!same(tried, scene)) onScene = 0
      if (onScene >= TRIES_PER_SCENE) return false
      tried = scene
      onScene++
      return true
    },
    failed() {
      failures++
      rest = now() + PAUSE
    },
    /** Um cupom foi lido: não há por que enviar a imagem dele, que ainda está na tela. */
    read() {
      failures = 0
      rest = now() + PAUSE
      tried = last
      onScene = TRIES_PER_SCENE
    },
    /** Muitas tentativas sem achar nada: espera a pessoa agir. */
    get tired() {
      return failures >= TRIES
    },
  }
}

/** Nitidez do meio da imagem. Só serve para comparar duas fotos da mesma cena. */
export function sharpness(photo: ImageBitmap): number {
  const side = 640, crop = Math.min(photo.width, photo.height) * 0.7
  const c = document.createElement('canvas').getContext('2d', { willReadFrequently: true })!
  c.canvas.width = c.canvas.height = side
  c.drawImage(photo, (photo.width - crop) / 2, (photo.height - crop) / 2, crop, crop, 0, 0, side, side)
  const { data } = c.getImageData(0, 0, side, side)
  let sum = 0
  for (let y = 1; y < side - 1; y++) {
    for (let x = 1; x < side - 1; x++) {
      const i = (y * side + x) * 4 + 1
      sum += Math.abs(4 * data[i]! - data[i - 4]! - data[i + 4]! - data[i - side * 4]! - data[i + side * 4]!)
    }
  }
  return sum / (side * side)
}

let context: CanvasRenderingContext2D | undefined
export function look(frame: ImageBitmap): Scene {
  const scale = SIDE / Math.max(frame.width, frame.height)
  const width = Math.max(1, Math.round(frame.width * scale)), height = Math.max(1, Math.round(frame.height * scale))
  context ??= document.createElement('canvas').getContext('2d', { willReadFrequently: true })!
  context.canvas.width = width
  context.canvas.height = height
  context.drawImage(frame, 0, 0, width, height)
  const { data } = context.getImageData(0, 0, width, height)
  const gray = new Uint8Array(width * height)
  for (let i = 0; i < gray.length; i++) gray[i] = (data[i * 4]! * 3 + data[i * 4 + 1]! * 6 + data[i * 4 + 2]!) / 10
  return summarize(gray, width, height)
}
