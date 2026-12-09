export type Theme = 'light' | 'dark'

const darkQuery = '(prefers-color-scheme: dark)'

export function parseTheme(value: string | null): Theme | null {
  return value === 'light' || value === 'dark' ? value : null
}

export function systemTheme(): Theme {
  return matchMedia(darkQuery).matches ? 'dark' : 'light'
}

export function subscribeToSystemTheme(onChange: () => void): () => void {
  const query = matchMedia(darkQuery)
  query.addEventListener('change', onChange)
  return () => query.removeEventListener('change', onChange)
}
