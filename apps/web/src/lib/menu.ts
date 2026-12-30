import { ref } from 'vue'

const KEY = 'notax:menu'
/** Em telas largas, o menu pode ficar só com os ícones. A escolha vale para o aparelho. */
export const collapsed = ref(typeof localStorage !== 'undefined' && localStorage.getItem(KEY) === 'mini')

// A largura (--menu) fica no CSS: o menu, a página e a barra de salvar acompanham juntos.
const apply = () => document.documentElement.classList.toggle('menu-mini', collapsed.value)
if (typeof document !== 'undefined') apply()

export function toggleMenu() {
  collapsed.value = !collapsed.value
  localStorage.setItem(KEY, collapsed.value ? 'mini' : 'full')
  apply()
}
