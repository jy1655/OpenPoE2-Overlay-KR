import assert from 'node:assert/strict'
import { test } from 'node:test'
import { divineChange, offsetDate, rankMarket } from '../src/lib/economyRanking.ts'

const end = '2026-12-04'
const days = Array.from({ length: 8 }, (_, i) => offsetDate(end, i - 7) + 'T00:00:00Z')
const item = (key, values) => ({ key, prices: values.map(() => 2), volumes: values.map(x => x / 2) })
const records = {
  currency: { days, items: [item('divine', [100, 0, 0, 0, 0, 0, 0, 10]), item('chaos', [0, 2, 2, 2, 2, 2, 0, 10])] },
  ritual: { days, items: [item('omen', [1, 0, 0, 0, 0, 0, 0, 80])] },
}

test('daily ranks use market and category denominators, including a pooled seven-day baseline', () => {
  const daily = rankMarket(records, end)
  assert.deepEqual(daily.categories.map(r => [r.entry, r.value, r.share]), [['ritual', 80, 80], ['currency', 20, 20]])
  assert.equal(daily.categories[0].delta, 80 - 100 / 111)
  const [divine, chaos] = daily.byCategory.get('currency')
  assert.equal(divine.share, 50)
  assert.equal(chaos.share, 50)
  assert.equal(divine.delta, 50 - 10000 / 110)
})

test('week uses only the selected seven UTC days and ranks accumulated item turnover', () => {
  const week = rankMarket(records, end, 7)
  assert.equal(week.leader.entry.key, 'omen')
  assert.equal(week.leader.value, 80)
  assert.equal(week.categories.find(r => r.entry === 'currency').value, 30)
  assert.equal(week.categories[0].delta, null)
})

test('aligns categories on dates and omits comparisons without the full baseline', () => {
  const older = { days: days.map(d => offsetDate(d, -1)), items: [item('old', Array(8).fill(5))] }
  const daily = rankMarket({ ...records, older }, end)
  assert.equal(daily.covered, 2)
  assert.equal(daily.categories.length, 2)
  assert.equal(daily.categories[0].delta, null)
  const earlier = rankMarket(records, offsetDate(end, -1))
  assert.equal(earlier.categories.length, 0)
  assert.equal(earlier.leader, undefined)
})

test('foreign exchange comparison needs both dates and two positive endpoint prices', () => {
  const record = { days, items: [{ key: 'divine', prices: [2, 0, 0, 0, 0, 0, 0, 3] }] }
  assert.equal(divineChange(record, '2026-11-27', end), 50)
  assert.equal(divineChange(record, '2026-11-26', end), null)
  assert.equal(divineChange(record, '2026-12-03', end), null)
  assert.equal(divineChange(record, end, end), null)
})

test('a successful fetch covers zero-trade days after the last trade, up to its own UTC date', () => {
  const earlier = days.map(d => offsetDate(d, -1))
  const quiet = { days: earlier, items: [item('omen', [0, 0, 0, 0, 0, 0, 0, 100])], coveredThrough: end }
  const stale = { ...quiet, coveredThrough: earlier.at(-1) }
  const currency = { days, items: [item('chaos', [0, 0, 0, 0, 0, 0, 0, 10])] }
  const week = rankMarket({ currency, ritual: quiet, stale }, end, 7)
  assert.deepEqual(week.categories.map(r => [r.entry, r.value]), [['ritual', 100], ['currency', 10]])
  assert.equal(week.covered, 2)
  const daily = rankMarket({ currency, ritual: quiet }, end)
  assert.equal(daily.covered, 2)
  assert.equal(daily.categories[0].delta, 100)
})
