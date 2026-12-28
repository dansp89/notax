/**
 * Reconstrói um QR Code cujos marcadores de canto foram danificados, em geral por
 * uma impressora que corta a margem do cupom. Os leitores comuns nem localizam um
 * código assim. Os marcadores são iguais em todo QR Code: aqui eles são achados pelo
 * que sobrou, redesenhados e devolvidos em uma imagem limpa. Os dados perdidos ficam
 * por conta da correção de erros do próprio código; nada é adivinhado.
 */
export interface Pixels {
  data: Uint8ClampedArray<ArrayBuffer>
  width: number
  height: number
}
interface Point {
  x: number
  y: number
}
interface Marker extends Point {
  /** Tamanho de um módulo em cada direção. Nulo quando ela está danificada. */
  mx: number | null
  my: number | null
}

const SCALE = 6
const QUIET = 4

/** Devolve as imagens a tentar, da mais provável para a menos provável. */
export function* repairQr(image: Pixels): Generator<Pixels> {
  const gray = toGray(image)
  const bits = binarize(gray, image.width, image.height)
  const markers = findMarkers(bits, image.width, image.height)
  for (const [tl, tr, bl] of corners(markers)) {
    for (const size of sizes(tl, tr, bl)) {
      const map = locate(bits, image.width, image.height, tl, tr, bl, size)
      const modules = sample(gray, image.width, image.height, map, size)
      if (timing(modules, size) < 0.8) continue
      drawPatterns(modules, size)
      yield render(modules, size)
    }
  }
}

export function toGray({ data, width, height }: Pixels) {
  const gray = new Uint8Array(width * height)
  for (let i = 0; i < gray.length; i++) gray[i] = (data[i * 4]! * 77 + data[i * 4 + 1]! * 150 + data[i * 4 + 2]! * 29) >> 8
  return gray
}

/** Limiar pela média da vizinhança, para tolerar sombras e dobras do papel. */
function binarize(gray: Uint8Array, w: number, h: number) {
  const sums = new Float64Array((w + 1) * (h + 1))
  for (let y = 0; y < h; y++) {
    let row = 0
    for (let x = 0; x < w; x++) {
      row += gray[y * w + x]!
      sums[(y + 1) * (w + 1) + x + 1] = sums[y * (w + 1) + x + 1]! + row
    }
  }
  const r = Math.max(8, Math.round(Math.max(w, h) / 40))
  const bits = new Uint8Array(w * h)
  for (let y = 0; y < h; y++) {
    const y0 = Math.max(0, y - r), y1 = Math.min(h, y + r + 1)
    for (let x = 0; x < w; x++) {
      const x0 = Math.max(0, x - r), x1 = Math.min(w, x + r + 1)
      const sum = sums[y1 * (w + 1) + x1]! - sums[y0 * (w + 1) + x1]! - sums[y1 * (w + 1) + x0]! + sums[y0 * (w + 1) + x0]!
      bits[y * w + x] = gray[y * w + x]! * (x1 - x0) * (y1 - y0) < sum * 0.88 ? 1 : 0
    }
  }
  return bits
}

/**
 * Procura a proporção 1:1:3:1:1 nas linhas e nas colunas. Um marcador cortado de
 * um lado ainda a mantém na outra direção.
 */
function findMarkers(bits: Uint8Array, w: number, h: number): Marker[] {
  const groups: { x: number; y: number; n: number; m: number; vertical: boolean }[] = []
  const scan = (vertical: boolean) => {
    const lines = vertical ? w : h, length = vertical ? h : w
    for (let line = 0; line < lines; line++) {
      const runs = [0, 0, 0, 0, 0]
      let color = 0
      for (let i = 0; i <= length; i++) {
        const bit = i === length ? 1 - color : bits[vertical ? i * w + line : line * w + i]!
        if (bit === color) {
          runs[4]!++
          continue
        }
        if (color === 1 && isMarker(runs)) {
          const m = (runs[0]! + runs[1]! + runs[2]! + runs[3]! + runs[4]!) / 7
          const middle = i - runs[4]! - runs[3]! - runs[2]! / 2
          const [x, y] = vertical ? [line, middle] : [middle, line]
          const near = groups.find((g) => g.vertical === vertical && Math.abs(g.x / g.n - x) < m * 2 && Math.abs(g.y / g.n - y) < m * 2)
          if (near) {
            near.x += x
            near.y += y
            near.m += m
            near.n++
          } else groups.push({ x, y, m, n: 1, vertical })
        }
        runs.shift()
        runs.push(1)
        color = bit
      }
    }
  }
  scan(false)
  scan(true)
  const found = groups.filter((g) => g.n >= 3 && g.n >= (g.m / g.n) * 0.8).map((g) => ({ x: g.x / g.n, y: g.y / g.n, m: g.m / g.n, n: g.n, vertical: g.vertical }))
  const markers: (Marker & { score: number })[] = []
  for (const v of found.filter((f) => f.vertical)) {
    const other = found.find((f) => !f.vertical && Math.hypot(f.x - v.x, f.y - v.y) < v.m * 2)
    markers.push({ x: other?.x ?? v.x, y: v.y, mx: other?.m ?? null, my: v.m, score: v.n + (other?.n ?? 0) })
  }
  for (const f of found.filter((f) => !f.vertical && !markers.some((m) => Math.hypot(f.x - m.x, f.y - m.y) < f.m * 2))) {
    markers.push({ x: f.x, y: f.y, mx: f.m, my: null, score: f.n })
  }
  return markers.sort((a, b) => b.score - a.score).slice(0, 12)
}

function isMarker(runs: number[]) {
  const m = runs.reduce((a, b) => a + b) / 7
  return m >= 1.5 && runs.every((r, i) => Math.abs(r - (i === 2 ? 3 : 1) * m) <= m * (i === 2 ? 1 : 0.65))
}

/** Trios que formam dois lados parecidos em ângulo quase reto: canto, direita e abaixo. */
function corners(markers: Marker[]): [Marker, Marker, Marker][] {
  const out: { trio: [Marker, Marker, Marker]; error: number }[] = []
  for (const a of markers)
    for (const b of markers)
      for (const c of markers) {
        const ab = { x: b.x - a.x, y: b.y - a.y }, ac = { x: c.x - a.x, y: c.y - a.y }
        const lb = Math.hypot(ab.x, ab.y), lc = Math.hypot(ac.x, ac.y)
        const m = unit(a)
        if (a === b || a === c || b === c || ab.x * ac.y - ab.y * ac.x <= 0 || Math.min(lb, lc) < m * 12) continue
        const cos = Math.abs((ab.x * ac.x + ab.y * ac.y) / (lb * lc)), ratio = Math.max(lb, lc) / Math.min(lb, lc)
        const sizes = Math.max(unit(a), unit(b), unit(c)) / Math.min(unit(a), unit(b), unit(c))
        if (cos > 0.35 || ratio > 1.35 || sizes > 1.4) continue
        out.push({ trio: [a, b, c], error: cos + (ratio - 1) + (sizes - 1) })
      }
  return out.sort((a, b) => a.error - b.error).slice(0, 3).map((o) => o.trio)
}

const unit = (m: Marker) => (m.mx !== null && m.my !== null ? (m.mx + m.my) / 2 : (m.mx ?? m.my)!)

/** Lados possíveis, em módulos, a partir do mais próximo da medida. */
function sizes(tl: Marker, tr: Marker, bl: Marker) {
  const m = (unit(tl) + unit(tr) + unit(bl)) / 3
  const estimate = (Math.hypot(tr.x - tl.x, tr.y - tl.y) + Math.hypot(bl.x - tl.x, bl.y - tl.y)) / 2 / m + 7
  const nearest = Math.round((estimate - 17) / 4)
  return [0, 1, -1, 2, -2].map((d) => (nearest + d) * 4 + 17).filter((s) => s >= 21 && s <= 101)
}

/** Centros dos padrões de alinhamento, conforme a norma ISO/IEC 18004. */
function alignments(size: number) {
  const version = (size - 17) / 4
  if (version < 2) return []
  const count = Math.floor(version / 7) + 2
  const step = version === 32 ? 26 : Math.ceil((version * 4 + 4) / (count * 2 - 2)) * 2
  return [6, ...Array.from({ length: count - 1 }, (_, i) => size - 7 - (count - 2 - i) * step)]
}

type Mapping = (row: number, col: number) => Point

/** Ajusta a grade aos marcadores e aos padrões de alinhamento, inclusive em papel curvo. */
function locate(bits: Uint8Array, w: number, h: number, tl: Marker, tr: Marker, bl: Marker, size: number): Mapping {
  const span = size - 7
  const ux = { x: (tr.x - tl.x) / span, y: (tr.y - tl.y) / span }, uy = { x: (bl.x - tl.x) / span, y: (bl.y - tl.y) / span }
  const step = { ux, uy }
  const at = (x: number, y: number) => bits[Math.min(h - 1, Math.max(0, Math.round(y))) * w + Math.min(w - 1, Math.max(0, Math.round(x)))]!
  const fixed = [
    { row: 3, col: 3, ...refineCut(tl, at, step) },
    { row: 3, col: size - 4, ...refineCut(tr, at, step) },
    { row: size - 4, col: 3, ...refineCut(bl, at, step) },
  ]
  const points = [...fixed]
  const lines = alignments(size)
  let map = fit(points, size)
  // Do canto conhecido para o mais distante, corrigindo a grade a cada acerto.
  const targets = lines.flatMap((row) => lines.map((col) => ({ row, col }))).filter(({ row, col }) => !((row < 9 && col < 9) || (row < 9 && col > size - 10) || (row > size - 10 && col < 9)))
  for (const t of targets.sort((a, b) => a.row + a.col - b.row - b.col)) {
    const hit = findAlignment(at, map(t.row, t.col), step)
    if (!hit) continue
    points.push({ ...t, ...hit })
    map = fit(points, size)
  }
  return map
}

/** Sem uma das direções, o centro é medido a partir do lado que sobrou. */
function refineCut(m: Marker, at: (x: number, y: number) => number, { ux, uy }: { ux: Point; uy: Point }): Point {
  let best = { x: m.x, y: m.y }
  let top = -Infinity
  const range = 2.5
  for (let dy = -range; dy <= range; dy += 0.25)
    for (let dx = -range; dx <= range; dx += 0.25) {
      if ((m.mx !== null && Math.abs(dx) > 0.5) || (m.my !== null && Math.abs(dy) > 0.5)) continue
      const c = { x: m.x + dx * ux.x + dy * uy.x, y: m.y + dx * ux.y + dy * uy.y }
      // Um corte só tira tinta: um ponto claro onde se espera escuro pesa menos.
      let score = 0
      for (let j = -3.33; j <= 3.4; j += 0.333)
        for (let i = -3.33; i <= 3.4; i += 0.333) {
          const ring = Math.max(Math.abs(Math.round(i)), Math.abs(Math.round(j)))
          const dark = at(c.x + i * ux.x + j * uy.x, c.y + i * ux.y + j * uy.y)
          score += ring === 2 ? (dark ? -1 : 1) : dark ? 1 : -0.5
        }
      if (score > top) {
        top = score
        best = c
      }
    }
  return best
}

function findAlignment(at: (x: number, y: number) => number, near: Point, { ux, uy }: { ux: Point; uy: Point }): Point | null {
  let best: Point | null = null
  let top = 0.62
  for (let dy = -2.5; dy <= 2.5; dy += 0.25)
    for (let dx = -2.5; dx <= 2.5; dx += 0.25) {
      const c = { x: near.x + dx * ux.x + dy * uy.x, y: near.y + dx * ux.y + dy * uy.y }
      let score = 0
      for (let j = -2.25; j <= 2.3; j += 0.5)
        for (let i = -2.25; i <= 2.3; i += 0.5) {
          const ring = Math.max(Math.abs(Math.round(i)), Math.abs(Math.round(j)))
          score += (at(c.x + i * ux.x + j * uy.x, c.y + i * ux.y + j * uy.y) === 1) === (ring !== 1) ? 1 : -1
        }
      score = score / 100 - Math.hypot(dx, dy) * 0.02
      if (score > top) {
        top = score
        best = c
      }
    }
  return best
}

/** Mínimos quadrados: afim com 3 pontos, com perspectiva a partir de 4 e curvatura a partir de 7. */
function fit(points: { row: number; col: number; x: number; y: number }[], size: number): Mapping {
  const terms = points.length >= 7 ? 6 : points.length >= 4 ? 4 : 3
  const basis = (row: number, col: number) => {
    const u = col / size, v = row / size
    return [1, u, v, u * v, u * u, v * v].slice(0, terms)
  }
  const solve = (pick: (p: Point) => number) => {
    const a = Array.from({ length: terms }, () => new Array<number>(terms + 1).fill(0))
    for (const p of points) {
      const b = basis(p.row, p.col)
      for (let i = 0; i < terms; i++) {
        for (let j = 0; j < terms; j++) a[i]![j]! += b[i]! * b[j]!
        a[i]![terms]! += b[i]! * pick(p)
      }
    }
    for (let i = 0; i < terms; i++) {
      let pivot = i
      for (let j = i + 1; j < terms; j++) if (Math.abs(a[j]![i]!) > Math.abs(a[pivot]![i]!)) pivot = j
      ;[a[i], a[pivot]] = [a[pivot]!, a[i]!]
      for (let j = 0; j < terms; j++) {
        if (j === i) continue
        const f = a[j]![i]! / (a[i]![i]! || 1e-9)
        for (let k = i; k <= terms; k++) a[j]![k]! -= f * a[i]![k]!
      }
    }
    return a.map((r, i) => r[terms]! / (r[i]! || 1e-9))
  }
  const cx = solve((p) => p.x), cy = solve((p) => p.y)
  return (row, col) => {
    const b = basis(row, col)
    return { x: b.reduce((s, v, i) => s + v * cx[i]!, 0), y: b.reduce((s, v, i) => s + v * cy[i]!, 0) }
  }
}

/** Lê a média do centro de cada módulo e compara com o claro e o escuro ao redor. */
function sample(gray: Uint8Array, w: number, h: number, map: Mapping, size: number): Uint8Array {
  const a = map(size / 2, size / 2), b = map(size / 2, size / 2 + 1)
  const r = Math.max(0, Math.floor(Math.hypot(b.x - a.x, b.y - a.y) / 4))
  const values = new Float32Array(size * size)
  for (let row = 0; row < size; row++)
    for (let col = 0; col < size; col++) {
      const p = map(row, col)
      let sum = 0, n = 0
      for (let j = -r; j <= r; j++)
        for (let i = -r; i <= r; i++) {
          const x = Math.round(p.x) + i, y = Math.round(p.y) + j
          if (x < 0 || y < 0 || x >= w || y >= h) continue
          sum += gray[y * w + x]!
          n++
        }
      values[row * size + col] = n ? sum / n : 255
    }
  const modules = new Uint8Array(size * size)
  for (let row = 0; row < size; row++)
    for (let col = 0; col < size; col++) {
      let low = 255, high = 0
      for (let j = Math.max(0, row - 5); j <= Math.min(size - 1, row + 5); j++)
        for (let i = Math.max(0, col - 5); i <= Math.min(size - 1, col + 5); i++) {
          const v = values[j * size + i]!
          if (v < low) low = v
          if (v > high) high = v
        }
      modules[row * size + col] = values[row * size + col]! < (low + high) / 2 ? 1 : 0
    }
  return modules
}

/** Parte das trilhas de sincronismo lida corretamente: descarta tamanhos e posições errados. */
function timing(modules: Uint8Array, size: number) {
  let right = 0
  for (let i = 8; i < size - 8; i++) right += Number(modules[6 * size + i] === (i + 1) % 2) + Number(modules[i * size + 6] === (i + 1) % 2)
  return right / (2 * (size - 16))
}

function drawPatterns(modules: Uint8Array, size: number) {
  for (const [top, left] of [[0, 0], [0, size - 7], [size - 7, 0]] as const)
    for (let r = -1; r < 8; r++)
      for (let c = -1; c < 8; c++) {
        const y = top + r, x = left + c
        if (y < 0 || x < 0 || y >= size || x >= size) continue
        const ring = Math.max(Math.abs(r - 3), Math.abs(c - 3))
        modules[y * size + x] = ring === 2 || ring === 4 ? 0 : 1
      }
  for (let i = 8; i < size - 8; i++) modules[6 * size + i] = modules[i * size + 6] = (i + 1) % 2
}

function render(modules: Uint8Array, size: number): Pixels {
  const width = (size + QUIET * 2) * SCALE
  const data = new Uint8ClampedArray(width * width * 4).fill(255)
  for (let y = 0; y < size * SCALE; y++)
    for (let x = 0; x < size * SCALE; x++) {
      if (!modules[Math.floor(y / SCALE) * size + Math.floor(x / SCALE)]) continue
      const o = ((y + QUIET * SCALE) * width + x + QUIET * SCALE) * 4
      data[o] = data[o + 1] = data[o + 2] = 0
    }
  return { data, width, height: width }
}
