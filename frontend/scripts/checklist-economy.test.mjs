import assert from 'node:assert/strict'
import { test } from 'node:test'
import { offsetDate, rankMarket } from '../src/lib/economyRanking.ts'

// Fifteen UTC days, so every day of the calendar has its seven-day baseline.
const end = '2026-12-10'
const days = Array.from({ length: 15 }, (_, i) => offsetDate(end, i - 14) + 'T00:00:00Z')
const item = (key, values) => ({ key, prices: values.map(() => 1), volumes: values })
const on = (day, value) => days.map(d => (d.startsWith(day) ? value : 1))
const records = {
  currency: { days, items: [item('divine', on('2026-12-09', 90)), item('chaos', on('2026-12-09', 10))] },
  ritual: { days, items: [item('omen', on(end, 60)), item('rite', on(end, 20))] },
}

test('the ranking calendar: another UTC day changes the category ranking and the item shares together', () => {
  const before = rankMarket(records, '2026-12-09')
  const last = rankMarket(records, end)
  assert.deepEqual(before.categories.map(r => [r.entry, r.value]), [['currency', 100], ['ritual', 2]])
  assert.deepEqual(last.categories.map(r => [r.entry, r.value]), [['ritual', 80], ['currency', 2]])
  // Each item's share is of its own category's turnover that day.
  assert.deepEqual(before.byCategory.get('currency').map(r => [r.entry.key, r.share]), [['divine', 90], ['chaos', 10]])
  assert.deepEqual(last.byCategory.get('currency').map(r => [r.entry.key, r.share]), [['divine', 50], ['chaos', 50]])
  assert.deepEqual(last.byCategory.get('ritual').map(r => [r.entry.key, r.share]), [['omen', 75], ['rite', 25]])
  assert.equal(before.covered, 2)
})

test('a category fetched only in part, ending before the chosen day, is left out and counted as missing', () => {
  const partial = { days: days.slice(0, -1), items: [item('omen', Array(14).fill(500))] }
  const r = rankMarket({ currency: records.currency, ritual: partial }, end)
  assert.equal(r.covered, 1)
  assert.deepEqual(r.categories.map(c => [c.entry, c.share]), [['currency', 100]])
  assert.equal(r.byCategory.has('ritual'), false)
  // The same category, fetched in full the day before, still counts then.
  assert.equal(rankMarket({ currency: records.currency, ritual: partial }, '2026-12-09').covered, 2)
})
