import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readdirSync } from 'node:fs'

// Every Korean message the settings pages can show, from each group's ko.ts.
async function koreanMessages() {
  const dir = new URL('../src/lib/locales/', import.meta.url)
  const all = {}
  for (const group of readdirSync(dir, { withFileTypes: true })) {
    if (!group.isDirectory()) continue
    const { default: messages } = await import(new URL(`${group.name}/ko.ts`, dir))
    Object.assign(all, messages)
  }
  return all
}

test('the inventory scan offers off and manual only, and the removed automatic switches have no label', async () => {
  const ko = await koreanMessages()
  assert.deepEqual(Object.keys(ko).filter((key) => key.startsWith('invscan.mode.')).sort(), ['invscan.mode.manual', 'invscan.mode.off'])
  for (const removed of ['창고를 열면 자동 환산', '게임 창을 열면 안내 창 숨기기']) {
    assert.deepEqual(Object.entries(ko).filter(([, text]) => text.includes(removed)), [], removed)
  }
})
