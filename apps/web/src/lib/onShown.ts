import { nextTick, onActivated, onMounted } from 'vue'

/**
 * Roda quando o componente aparece e a cada volta à aba dele. O "activated"
 * sozinho não basta: ele não dispara para quem carrega depois da aba abrir.
 */
export function onShown(load: () => unknown) {
  let fresh = false
  onMounted(() => {
    fresh = true
    void nextTick(() => (fresh = false))
    load()
  })
  onActivated(() => {
    if (!fresh) load()
  })
}
