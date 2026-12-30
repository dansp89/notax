import type { PDFDocumentLoadingTask } from 'pdfjs-dist'

type Fonts = Record<string, () => Promise<{ default: string }>>
/** Os PDFs do NotaX usam a Helvetica, que não vai dentro do arquivo: esta tem as mesmas medidas. */
const fonts: Fonts = {
  'LiberationSans-Regular.ttf': () => import('pdfjs-dist/standard_fonts/LiberationSans-Regular.ttf?url'),
  'LiberationSans-Bold.ttf': () => import('pdfjs-dist/standard_fonts/LiberationSans-Bold.ttf?url'),
  'LiberationSans-Italic.ttf': () => import('pdfjs-dist/standard_fonts/LiberationSans-Italic.ttf?url'),
  'LiberationSans-BoldItalic.ttf': () => import('pdfjs-dist/standard_fonts/LiberationSans-BoldItalic.ttf?url'),
}
class FontFiles {
  async fetch({ filename }: { filename: string }): Promise<Uint8Array> {
    const font = fonts[filename]
    if (!font) throw new Error(`Fonte não incluída: ${filename}`)
    const response = await fetch((await font()).default)
    if (!response.ok) throw new Error(`Fonte indisponível: ${filename}`)
    return new Uint8Array(await response.arrayBuffer())
  }
}

/** O leitor é grande: só é carregado no aparelho que não mostra PDF sozinho. */
export async function openPdf(file: Blob): Promise<PDFDocumentLoadingTask> {
  const [{ getDocument, GlobalWorkerOptions }, { default: workerSrc }] = await Promise.all([
    import('pdfjs-dist/legacy/build/pdf.mjs'), // esta versão também atende aparelhos sem atualização
    import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url'),
  ])
  GlobalWorkerOptions.workerSrc = workerSrc
  return getDocument({ data: new Uint8Array(await file.arrayBuffer()), BinaryDataFactory: FontFiles, useWorkerFetch: false, useSystemFonts: false, useWasm: false })
}
