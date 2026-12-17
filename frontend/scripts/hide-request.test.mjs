import test from 'node:test'
import assert from 'node:assert/strict'
import { settled } from '../src/lib/hideRequest.ts'

test('the answer is for the item the question was about', async () => {
  let item = 'Gold Ring'
  let answer
  const hide = settled(() => ({ base: item }), true, () => new Promise((resolve) => (answer = resolve)))
  item = 'Breach Ring' // another item is copied while the question is open
  answer(true)
  assert.deepEqual(await hide, { base: 'Gold Ring' })
})

test('no hides nothing, and without a question nothing is asked', async () => {
  assert.equal(await settled(() => 'Gold Ring', true, async () => false), null)
  assert.equal(await settled(() => 'Gold Ring', false, () => assert.fail('asked')), 'Gold Ring')
})
