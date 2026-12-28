import { reactive, ref, type Ref } from 'vue'
import { api, ApiError, type Page, type RequestOptions } from './api'
import { live, one } from './live'

/** Lista paginada em que somente a consulta mais recente vale. */
export function usePagedList<T>(path: () => string, options?: RequestOptions) {
  const items = ref([]) as Ref<T[]>
  const cursor = ref<string | null>(null)
  const state = reactive({ busy: false, loaded: false, error: '' })
  let latest = 0

  async function load(reset: boolean) {
    const current = ++latest
    const base = path()
    const next = reset ? null : cursor.value
    state.busy = true
    state.error = ''
    try {
      const show = (page: Page<T>) => {
        if (current !== latest) return
        items.value = reset ? page.items : [...items.value, ...page.items]
        cursor.value = page.nextCursor
        state.loaded = true
      }
      if (next) show(await api<Page<T>>('GET', `${base}${base.includes('?') ? '&' : '?'}cursor=${next}`, undefined, options))
      else await live(one<Page<T>>(base, options), show)
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (current === latest) state.error = e.message
    } finally {
      if (current === latest) state.busy = false
    }
  }

  return { items, cursor, state, reload: () => load(true), more: () => load(false) }
}
