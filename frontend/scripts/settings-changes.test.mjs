import assert from 'node:assert/strict'
import { test } from 'node:test'
import { settingsChanges } from '../src/lib/settingsChanges.ts'

test('a settings window sends only its edits, including inside whisper preferences', () => {
  const before = {
    campaign_box: true,
    custom_links: [{ id: 'custom-old' }],
    trade_whispers: { enabled: true, tab_sides: { Sales: 12 } },
    chat_commands: [{ hotkey: 'F5', text: '/hideout' }],
  }
  const draft = structuredClone(before)
  draft.trade_whispers.enabled = false
  draft.chat_commands = []
  assert.deepEqual(settingsChanges(before, draft), {
    trade_whispers: { enabled: false },
    chat_commands: [],
  })
})
