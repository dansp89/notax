import { reactive } from 'vue'
import { ApiError } from './api'

/** Estado de uma operação: em andamento, erro geral e erros por campo. */
export function useAction() {
  const state = reactive({ busy: false, error: '', fields: {} as Record<string, string> })

  async function run(action: () => Promise<void>): Promise<boolean> {
    if (state.busy) return false
    state.busy = true
    state.error = ''
    state.fields = {}
    try {
      await action()
      return true
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      state.fields = e.fields
      if (!Object.keys(e.fields).length) state.error = e.message
      return false
    } finally {
      state.busy = false
    }
  }

  return { state, run }
}
