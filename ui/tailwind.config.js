import { readFileSync } from 'node:fs'

const design = JSON.parse(readFileSync(new URL('./design.json', import.meta.url), 'utf8'))

/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  // Keep the existing element styles while introducing utility classes.
  corePlugins: { preflight: false },
  theme: {
    screens: design.screens,
    extend: {
      spacing: {
        '1.5': 'var(--space-6)',
        '2.5': 'var(--space-10)',
      },
      fontSize: {
        xs: 'var(--text-xs)',
        sm: 'var(--text-sm)',
        base: 'var(--text-body)',
      },
      borderRadius: {
        sm: 'var(--radius-sm)',
        md: 'var(--radius-md)',
        lg: 'var(--radius-lg)',
      },
      colors: {
        background: 'var(--background)',
        foreground: 'var(--foreground)',
        primary: 'var(--primary)',
        muted: 'var(--muted)',
        border: 'var(--border)',
      },
    },
  },
  plugins: [],
}
