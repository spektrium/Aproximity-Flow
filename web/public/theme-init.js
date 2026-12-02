try {
  const savedTheme = localStorage.getItem('aflow.theme')
  document.documentElement.dataset.theme = savedTheme === 'light' || savedTheme === 'dark'
    ? savedTheme
    : (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')
} catch {
  // The application can still use its default theme if storage is unavailable.
}
