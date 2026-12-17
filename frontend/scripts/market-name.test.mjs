import assert from 'node:assert/strict'
import { test } from 'node:test'
import { marketName } from '../src/lib/marketName.ts'

const glossary = new Map([['crimson-copper', '진홍 구리'], ['only-traded', '거래소 이름']])

test('Korean market names are the game\'s, the glossary\'s where the game has none', () => {
  assert.equal(marketName({ key: 'crimson-copper', name: 'Sanguar Resin', korean: '혈귀 수지' }, 'ko', glossary), '혈귀 수지')
  assert.equal(marketName({ key: 'only-traded', name: 'Only Traded' }, 'ko', glossary), '거래소 이름')
  assert.equal(marketName({ key: 'unknown', name: 'Unknown' }, 'ko', glossary), 'Unknown')
  assert.equal(marketName({ key: 'crimson-copper', name: 'Sanguar Resin', korean: '혈귀 수지' }, 'en', glossary), 'Sanguar Resin')
})
