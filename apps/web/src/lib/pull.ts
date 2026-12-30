/** Quanto o dedo precisa puxar, já com a resistência, para atualizar ao soltar. */
export const TRIGGER = 64
const MAX = 96

/** Quanto mais longe, mais pesado, como nos aplicativos do sistema. */
export const resist = (distance: number) => (distance <= 0 ? 0 : MAX * (1 - Math.exp(-distance / (MAX * 1.6))))

/** Só puxa a página: listas que rolam por dentro, janelas, a câmera e o PDF ficam com o próprio gesto. Com um campo em uso, atualizar perderia o texto. */
export function canPull(target: EventTarget | null): boolean {
  if (window.scrollY > 0 || !(target instanceof Element) || target.closest('dialog, video, canvas, textarea') || document.activeElement?.matches('input, textarea')) return false
  for (let e: Element | null = target; e && e !== document.body; e = e.parentElement) {
    const { overflowY, touchAction } = getComputedStyle(e)
    if (touchAction === 'none' || (/auto|scroll/.test(overflowY) && e.scrollHeight > e.clientHeight)) return false
  }
  return true
}
