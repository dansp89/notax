import jsQR from 'jsqr'
import type { Point } from './frame'
import { repairQr } from './repairQr'

/** Lê os quadros da câmera fora da página: no processo dela, a imagem travaria a cada leitura. */
export interface QrAnswer {
  value: string | null
  corners?: Point[]
}

const context = new OffscreenCanvas(1, 1).getContext('2d', { willReadFrequently: true })!

self.onmessage = ({ data: { frame, repair } }: MessageEvent<{ frame: ImageBitmap; repair: boolean }>) => {
  let answer: QrAnswer = { value: null }
  try {
    const { width, height } = frame
    context.canvas.width = width
    context.canvas.height = height
    context.drawImage(frame, 0, 0)
    const image = context.getImageData(0, 0, width, height)
    const code = jsQR(image.data, width, height)
    if (code?.data) {
      const { topLeftCorner, topRightCorner, bottomRightCorner, bottomLeftCorner } = code.location
      answer = { value: code.data, corners: [topLeftCorner, topRightCorner, bottomRightCorner, bottomLeftCorner] }
    } else if (repair) {
      for (const fixed of repairQr(image)) {
        const value = jsQR(fixed.data, fixed.width, fixed.height)?.data
        if (value) {
          answer = { value }
          break
        }
      }
    }
  } finally {
    frame.close()
    self.postMessage(answer)
  }
}
