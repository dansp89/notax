import { openPdf } from './openPdf'

const WIDTH = 1654 // A4 a 200 pontos por polegada

/** Imprime no navegador que não tem leitor de PDF: as folhas são desenhadas e só elas saem no papel. */
export async function printPages(file: Blob) {
  const task = await openPdf(file)
  const sheets = document.createElement('div')
  sheets.className = 'print-sheets'
  try {
    const pdf = await task.promise
    for (let n = 1; n <= pdf.numPages; n++) {
      const page = await pdf.getPage(n)
      const viewport = page.getViewport({ scale: WIDTH / page.getViewport({ scale: 1 }).width })
      const canvas = document.createElement('canvas')
      canvas.width = Math.floor(viewport.width)
      canvas.height = Math.floor(viewport.height)
      await page.render({ canvas, viewport, intent: 'print' }).promise
      sheets.append(canvas)
    }
  } finally {
    void task.destroy()
  }
  document.querySelector('.print-sheets')?.remove()
  document.body.append(sheets)
  addEventListener('afterprint', () => sheets.remove(), { once: true })
  print()
}
