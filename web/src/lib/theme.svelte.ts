// System / Light / Dark. The choice lives in localStorage "theme"; app.html applies it before
// first paint, and this keeps it in sync afterwards.

export type ThemeChoice = 'system' | 'light' | 'dark'

const media = typeof window !== 'undefined' ? window.matchMedia('(prefers-color-scheme: dark)') : null

function stored(): ThemeChoice {
  try {
    const t = localStorage.getItem('theme')
    if (t === 'light' || t === 'dark') return t
  } catch {
    // storage blocked
  }
  return 'system'
}

export const theme = $state<{ choice: ThemeChoice; dark: boolean }>({ choice: 'system', dark: false })

function apply() {
  theme.dark = theme.choice === 'dark' || (theme.choice === 'system' && !!media?.matches)
  document.documentElement.classList.toggle('dark', theme.dark)
}

export function initTheme() {
  theme.choice = stored()
  apply()
  media?.addEventListener('change', () => {
    if (theme.choice === 'system') apply()
  })
}

export function setTheme(choice: ThemeChoice) {
  theme.choice = choice
  try {
    if (choice === 'system') localStorage.removeItem('theme')
    else localStorage.setItem('theme', choice)
  } catch {
    // storage blocked: the choice lasts for this visit
  }
  apply()
}
