import { readonly, ref } from 'vue'

/**
 * O teclado do celular está aberto. Ele toma metade da tela, e o que fica preso
 * embaixo cobriria o campo em que a pessoa escreve.
 */
const open = ref(false)
export const keyboardOpen = readonly(open)

const view = window.visualViewport
if (view && matchMedia('(pointer: coarse)').matches) {
  let width = 0
  let tallest = 0
  view.addEventListener('resize', measure)
  measure()

  function measure() {
    const height = view!.height * view!.scale // o zoom não é teclado
    const wide = Math.round(view!.width * view!.scale)
    if (Math.abs(wide - width) > 1) {
      // Aparelho girado: outra tela, outra medida.
      width = wide
      tallest = 0
    }
    tallest = Math.max(tallest, height)
    // As barras do navegador também mudam a altura, mas bem menos que um teclado.
    open.value = tallest - height > 150
  }
}
