/** Prepara a foto de um texto impresso para a leitura: tira a sombra e acha a inclinação das linhas. */

/** Divide cada ponto pela claridade ao redor: papel vira branco, com ou sem sombra, e a tinta continua escura. */
export function flatten(gray: Uint8Array, w: number, h: number): Uint8Array {
  const sums = new Float64Array((w + 1) * (h + 1))
  for (let y = 0; y < h; y++) {
    let row = 0
    for (let x = 0; x < w; x++) {
      row += gray[y * w + x]!
      sums[(y + 1) * (w + 1) + x + 1] = sums[y * (w + 1) + x + 1]! + row
    }
  }
  const r = Math.max(8, Math.round(Math.max(w, h) / 50))
  const out = new Uint8Array(w * h)
  for (let y = 0; y < h; y++) {
    const y0 = Math.max(0, y - r), y1 = Math.min(h, y + r + 1)
    for (let x = 0; x < w; x++) {
      const x0 = Math.max(0, x - r), x1 = Math.min(w, x + r + 1)
      const sum = sums[y1 * (w + 1) + x1]! - sums[y0 * (w + 1) + x1]! - sums[y1 * (w + 1) + x0]! + sums[y0 * (w + 1) + x0]!
      const mean = sum / ((x1 - x0) * (y1 - y0))
      out[y * w + x] = Math.max(0, Math.min(255, ((gray[y * w + x]! / (mean || 1) - 0.45) / 0.45) * 255))
    }
  }
  return out
}

/**
 * Giro, em graus, que deixa as linhas de texto na horizontal. Com o giro certo, a
 * tinta se concentra em algumas faixas e some entre elas. Não distingue o texto de
 * cabeça para baixo.
 */
export function findTurn(flat: Uint8Array, w: number, h: number): number {
  const dots: number[] = []
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) if (flat[y * w + x]! < 128) dots.push(x - w / 2, y - h / 2)
  const step = Math.max(1, Math.floor(dots.length / 2 / 40_000)) * 2
  const size = Math.ceil(Math.hypot(w, h)) + 2
  const score = (degrees: number) => {
    const sin = Math.sin((degrees * Math.PI) / 180), cos = Math.cos((degrees * Math.PI) / 180)
    const rows = new Float64Array(size)
    for (let i = 0; i < dots.length; i += step) {
      // Dividido entre as duas faixas vizinhas: senão a grade de pontos favorece ângulos como 45°.
      const at = dots[i]! * sin + dots[i + 1]! * cos + size / 2, row = Math.floor(at)
      rows[row]! += 1 - (at - row)
      rows[row + 1]! += at - row
    }
    let total = 0
    for (let i = 1; i < size; i++) total += (rows[i]! - rows[i - 1]!) ** 2
    return total
  }
  const best = (from: number, to: number, by: number) => {
    let top = -1, turn = 0
    for (let d = from; d <= to; d += by) {
      const s = score(d)
      if (s > top) [top, turn] = [s, d]
    }
    return turn
  }
  const rough = best(-45, 134, 1)
  return best(rough - 1, rough + 1, 0.25)
}
