import { expect, test } from 'bun:test'
import jsQR from 'jsqr'
import { repairQr, type Pixels } from './repairQr'

// QR Code fictício, versão 9: cada linha é um número em base 36.
const SIZE = 53
const rows = `2g8zbsolr3z 198ikpnr0ht 1sjh93au9nh 1spgvfnn6u5 1slj7obpwm5 192qrthnqrl 2g85mwsc2v3 7pkb55on4 1rj61sk9idn
1s6vap3k1op r8bvr624xm 4hdnblrm81 zhont17lvb 1yt8wlu1eh0 obc9eisrgn xflcm7rq8w 1rqii8oqt60 7j5xuqcdba
2eryjpwwci8 625l70fymu 1wpjj2iuapx ctt9n48f0x 1rn965nhjxo 268g8t898be 1dq020vmubi 8n3xpeawin 16heqeqsm6z
8m2jbldjx4 2gnxjsv07p6 1in0syqikf4 1hjifh9090o 29yii34rj 1eqk9073uf3 z0f2l5dg7l dpbphtmkvc 1o5bszmul1n
1knfcv0v626 18lt854eo6f 7td1qw6j1d hjc392k7u 2gh292azwh7 z069sx94ve 25fah8iz996 xnta71j1el 6auat3lmgp
af35pc657 2g852fv9vme 197xhlu8gsy 1sjneqaaaym 1so75m33t3q 1snnx220ong 192wmk1pvv6 2ga5w3mr9b6`.split(/\s+/)
const value = 'http://sistemas.sefaz.am.gov.br/nfceweb/consultarNFCe.jsp?p=13261211222333000181650010000000071123456785|2|1|1|' + 'A1'.repeat(20)

const modules = rows.map((row) => {
  let n = 0n
  for (const c of row) n = n * 36n + BigInt(parseInt(c, 36))
  return n.toString(2).padStart(SIZE, '0')
})

/** Desenha o código inclinado e com perspectiva, sem as primeiras colunas. */
function photo(cut: number, module = 9, turn = 0): Pixels {
  const width = 800, height = 760
  const data = new Uint8ClampedArray(width * height * 4)
  for (let y = 0; y < height; y++)
    for (let x = 0; x < width; x++) {
      const px = x - width / 2, py = y - height / 2
      const u = px * Math.cos(turn) + py * Math.sin(turn), v = py * Math.cos(turn) - px * Math.sin(turn)
      const row = Math.floor(v / (module * 1.04) + SIZE / 2)
      const col = Math.floor((u + v * 0.06) / (module * (1 + v * 0.00012)) + SIZE / 2)
      const dark = col >= cut && modules[row]?.[col] === '1'
      const o = (y * width + x) * 4
      data[o] = data[o + 1] = data[o + 2] = (dark ? 50 : 190) + ((x * 7919 + y * 104729) % 23) + Math.round(x / 30)
      data[o + 3] = 255
    }
  return { data, width, height }
}

const plain = (p: Pixels) => jsQR(p.data, p.width, p.height)?.data || null
function repaired(p: Pixels) {
  for (const r of repairQr(p)) {
    const found = plain(r)
    if (found) return found
  }
  return null
}

test('lê um código com a margem esquerda cortada', () => {
  expect(plain(photo(2))).toBeNull()
  for (const cut of [0, 1, 2]) for (const turn of [0, 0.08, -0.08, Math.PI / 2, Math.PI]) expect(repaired(photo(cut, 9, turn))).toBe(value)
})

test('não inventa um código onde não há', () => {
  const noise = photo(0)
  for (let i = 0; i < noise.data.length; i += 4) noise.data[i] = noise.data[i + 1] = noise.data[i + 2] = (i * 2654435761) % 251
  expect(repaired(noise)).toBeNull()
  expect(repaired(photo(20))).toBeNull()
})
