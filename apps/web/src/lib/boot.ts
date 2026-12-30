import { platform } from './platform'

/** No aplicativo tudo já está no aparelho: sem uma espera mínima, a abertura só piscaria. */
const SHOWN = 1_300

/** Tira a abertura quando a primeira tela está pronta. No navegador, na hora. */
export function closeBoot() {
  const boot = document.querySelector('.boot')
  if (!boot) return
  const wait = platform.native && !matchMedia('(prefers-reduced-motion: reduce)').matches ? Math.max(0, SHOWN - performance.now()) : 0
  setTimeout(() => {
    boot.classList.add('boot-leaving')
    setTimeout(() => boot.remove(), 320)
  }, wait)
}
