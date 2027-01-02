import { readFileSync, readdirSync } from 'node:fs'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import postcss from 'postcss'

const source = new URL('../src/', import.meta.url)

test('component styles use shared tokens for colors and pixel dimensions', () => {
  const theme = postcss.parse(readFileSync(new URL('theme.css', source), 'utf8'))
  const declared = new Set(['--split-ratio']) // User-controlled workspace ratio.
  theme.walkDecls(declaration => declared.add(declaration.prop))
  for (const file of readdirSync(source).filter(file => file.endsWith('.css'))) {
    const css = postcss.parse(readFileSync(new URL(file, source), 'utf8'))
    css.walkDecls(declaration => {
      if (file !== 'theme.css') {
        assert.doesNotMatch(declaration.value, /#[\da-f]{3,8}\b|\b(?:rgb|hsl)a?\(|\d+(?:\.\d+)?px\b/i, `${file}: ${declaration.prop} must use design tokens`)
      }
      for (const [, variable] of declaration.value.matchAll(/var\((--[\w-]+)/g)) {
        assert.ok(declared.has(variable), `${file}: undeclared token ${variable}`)
      }
    })
  }
})
