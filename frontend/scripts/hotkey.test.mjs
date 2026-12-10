import assert from 'node:assert/strict'
import { test } from 'node:test'
import { recordedHotkey } from '../src/lib/hotkey.ts'

test('record single non-typing keys and modified typing keys', () => {
  for (const [code, expected] of [['CapsLock', 'CapsLock'], ['F12', 'F12'], ['End', 'End'], ['KeyF', null], ['Digit1', null], ['ShiftLeft', null]]) {
    assert.equal(recordedHotkey({ code }), expected)
  }
  assert.equal(recordedHotkey({ code: 'KeyG', altKey: true }), 'Alt+G')
  assert.equal(recordedHotkey({ code: 'CapsLock', repeat: true }), null)
})
