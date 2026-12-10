import { test } from 'node:test'
import assert from 'node:assert/strict'
import { selectTarget } from '../src/lib/pobTarget.ts'

test('selects a remembered eligible chip or the first PoB candidate', () => {
  for (const names of [['Ring 1', 'Ring 2'], ['Weapon 2', 'Weapon 2 Swap'], ['Helmet']]) {
    const slots = names.map(name => ({ name }))
    assert.equal(selectTarget(slots, names.at(-1)), slots.at(-1))
    assert.equal(selectTarget(slots, 'missing'), slots[0])
  }
  assert.equal(selectTarget([], 'Ring 2'), undefined)
})
