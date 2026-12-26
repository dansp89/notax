import { ref } from 'vue'
import { platform } from './platform'

/** O tema claro é o padrão; o escuro só vale quando escolhido. */
export const dark = ref(typeof document !== 'undefined' && document.documentElement.classList.contains('dark'))

export function toggleTheme() {
  dark.value = !dark.value
  localStorage.setItem('notax:theme', dark.value ? 'dark' : 'light')
  applyTheme()
}

export function applyTheme() {
  document.documentElement.classList.toggle('dark', dark.value)
  const background = dark.value ? '#0d0d0d' : '#f5f5f5'
  document.querySelector('meta[name=theme-color]')?.setAttribute('content', background)
  platform.themeChanged?.(dark.value, background)
}
