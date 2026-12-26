import { watch } from 'vue'
import { ApiError, dataUrl } from './api'
import { session } from './session'

/** O id muda a cada troca: uma imagem já baixada vale até a conta sair. */
const loaded = new Map<string, Promise<string>>()
watch(() => session.user?.id, () => loaded.clear())

/** Imagem pronta para exibir. Vazia se não der para baixar: ficam as iniciais. */
export function workspaceImage(workspaceId: string, imageId: string): Promise<string> {
  let image = loaded.get(imageId)
  if (!image) {
    image = dataUrl(`/workspaces/${workspaceId}/image`).catch((e: unknown) => {
      loaded.delete(imageId) // tenta de novo na próxima vez
      if (e instanceof ApiError) return ''
      throw e
    })
    loaded.set(imageId, image)
  }
  return image
}
