import assert from 'node:assert/strict'
import { test } from 'node:test'
import { convert, pairRates, rounded } from '../src/lib/exchangeCalc.ts'

test('converts at the listed prices', () => {
  // Divine 150 Ex, Chaos 0.25 Ex: 2 Divine are 1,200 Chaos.
  assert.equal(convert(2, 150, 0.25), 1200)
  assert.equal(convert(300, 0.25, 150), 0.5)
  assert.equal(convert(0, 150, 1), 0)
})

test('refuses missing or broken prices', () => {
  assert.equal(convert(1, 0, 1), null)
  assert.equal(convert(1, 1, 0), null)
  assert.equal(convert(1, -1, 1), null)
  assert.equal(convert(Number.NaN, 1, 1), null)
  assert.equal(pairRates(1, 0), null)
})

test('pair rates go both ways', () => {
  const r = pairRates(150, 0.25)
  assert.equal(r.forward, 600)
  assert.ok(Math.abs(r.back - 1 / 600) < 1e-12)
  assert.ok(Math.abs(r.forward * r.back - 1) < 1e-12)
})

test('rounds to four significant digits', () => {
  assert.equal(rounded(1234.5678), 1235)
  assert.equal(rounded(12.34567), 12.35)
  assert.equal(rounded(0.0041666), 0.004167)
  assert.equal(rounded(0), 0)
})
