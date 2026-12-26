// Aplica o tema antes da primeira pintura. O claro é o padrão.
document.documentElement.classList.toggle('dark', localStorage.getItem('notax:theme') === 'dark')
