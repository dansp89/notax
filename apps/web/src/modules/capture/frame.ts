import type { Reading } from './findKey'

export interface Point {
  x: number
  y: number
}
/** Onde algo está na imagem: centro, tamanho e inclinação em graus. */
export interface Place extends Point {
  width: number
  height: number
  turn: number
}
export interface Found {
  value: string | null
  /** O que se leu da chave quando ela não passou nas conferências. */
  draft?: Reading
  place?: Place
}

/** Cantos na ordem do leitor: superior esquerdo, superior direito, inferior direito, inferior esquerdo. */
export function placeOf([a, b, c, d]: Point[]): Place | undefined {
  if (!a || !b || !c || !d) return
  const side = (p: Point, q: Point) => Math.hypot(q.x - p.x, q.y - p.y)
  return {
    x: (a.x + b.x + c.x + d.x) / 4,
    y: (a.y + b.y + c.y + d.y) / 4,
    width: (side(a, b) + side(d, c)) / 2,
    height: (side(b, c) + side(a, d)) / 2,
    turn: nearest((Math.atan2(b.y - a.y, b.x - a.x) * 180) / Math.PI),
  }
}

/** O quadro é igual virado: um quarto de volta a menos evita que ele gire sem motivo. */
function nearest(turn: number): number {
  const rest = ((turn % 90) + 90) % 90
  return rest > 45 ? rest - 90 : rest
}

/** Leva um lugar do vídeo para a tela, onde ele aparece ampliado e cortado nas sobras. */
export function onScreen(p: Place, video: { videoWidth: number; videoHeight: number; clientWidth: number; clientHeight: number }, margin = 1): Place {
  const scale = Math.max(video.clientWidth / video.videoWidth, video.clientHeight / video.videoHeight)
  return {
    x: (p.x - video.videoWidth / 2) * scale + video.clientWidth / 2,
    y: (p.y - video.videoHeight / 2) * scale + video.clientHeight / 2,
    width: p.width * scale * margin,
    height: p.height * scale * margin,
    turn: p.turn,
  }
}

export interface Word {
  text: string
  bbox: { x0: number; y0: number; x1: number; y1: number }
  symbols?: { text: string; confidence: number }[]
}
/**
 * Região dos grupos de números da chave, mesmo quando ela ainda não pôde ser lida
 * inteira: o quadro vai até ela, e a pessoa sabe que está no caminho certo.
 */
export function keyRegion(words: Word[]): { x0: number; y0: number; x1: number; y1: number } | undefined {
  const groups = words.filter(({ text }) => text.length % 4 === 0 && /^[\dOQDILZSGTB]{4,}$/.test(text) && (text.match(/\d/g)?.length ?? 0) >= 3)
  const middle = (w: Word) => (w.bbox.y0 + w.bbox.y1) / 2, tall = (w: Word) => w.bbox.y1 - w.bbox.y0
  // Impressa em grupos de quatro. Outros números do cupom ficam longe: valem só os da linha com mais grupos e das vizinhas.
  const near = (a: Word) => groups.filter((b) => Math.abs(middle(a) - middle(b)) < 3 * tall(a) && tall(b) < 2 * tall(a) && tall(a) < 2 * tall(b))
  const best = groups.map(near).sort((a, b) => b.length - a.length)[0]
  if (!best || best.reduce((n, w) => n + w.text.length, 0) < 20) return
  return {
    x0: Math.min(...best.map((w) => w.bbox.x0)),
    y0: Math.min(...best.map((w) => w.bbox.y0)),
    x1: Math.max(...best.map((w) => w.bbox.x1)),
    y1: Math.max(...best.map((w) => w.bbox.y1)),
  }
}
