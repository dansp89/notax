/** A ordem importa: quase todo navegador também se apresenta como Chrome ou Safari. */
const browsers: [RegExp, string][] = [
  [/\bEdg(e|A|iOS)?\//, 'Edge'],
  [/\b(OPR|Opera|OPT)\//, 'Opera'],
  [/\bSamsungBrowser\//, 'Samsung Internet'],
  [/\b(Firefox|FxiOS)\//, 'Firefox'],
  [/\b(Chrome|CriOS)\//, 'Chrome'],
  [/\bSafari\//, 'Safari'],
]
const systems: [RegExp, string][] = [
  [/iPhone/, 'iPhone'],
  [/iPad/, 'iPad'],
  [/Android/, 'Android'],
  [/Windows/, 'Windows'],
  [/CrOS/, 'ChromeOS'],
  [/Mac OS X|Macintosh/, 'Mac'],
  [/Linux/, 'Linux'],
]
const find = (list: [RegExp, string][], text: string) => list.find(([mark]) => mark.test(text))?.[1]

/** "Chrome no Windows" no lugar da identificação técnica, longa demais para ler. */
export function deviceName(userAgent: string, app = false): string {
  const program = app ? 'Aplicativo NotaX' : find(browsers, userAgent)
  const system = find(systems, userAgent)
  if (program && system) return `${program} no ${system}`
  return program ?? system ?? 'Dispositivo não identificado'
}
