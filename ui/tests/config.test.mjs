import { readFileSync } from 'node:fs'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import ts from 'typescript'

const source = readFileSync(new URL('../src/config.ts', import.meta.url), 'utf8')
const compiled = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText
const { clampSplit, limits, terminalCount } = await import('data:text/javascript;base64,' + Buffer.from(compiled).toString('base64'))

test('terminal limit counts split panes across workspaces', () => {
  assert.equal(terminalCount([]), 0)
  const tabs = [{ panes: Array(4) }, { panes: Array(4) }]
  assert.equal(terminalCount(tabs), limits.terminals)
  assert.ok(tabs.length < limits.terminals)
  assert.equal(terminalCount([{ panes: [1] }, { panes: [1, 2] }]), 3)
})

test('pointer and keyboard split changes stay within visible pane bounds', () => {
  assert.equal(clampSplit(-100), limits.split.min)
  assert.equal(clampSplit(200), limits.split.max)
  assert.equal(clampSplit(47.5), 47.5)
  assert.equal(clampSplit(limits.split.min - limits.split.step), limits.split.min)
  assert.equal(clampSplit(limits.split.max + limits.split.step), limits.split.max)
})
