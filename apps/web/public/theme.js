// Aplica o tema antes da primeira pintura.
;(() => {
  const saved = localStorage.getItem('notax:theme')
  const dark = saved === 'dark' || (saved !== 'light' && matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.classList.toggle('dark', dark)
})()
