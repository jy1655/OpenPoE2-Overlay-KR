import {test} from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {atLeast, compose, dangerMatches, fragment, movedChoices, movedIds, movedPreset, tradeSearch} from '../src/lib/regex/generator.ts'

const data = JSON.parse(readFileSync(new URL('../src/lib/regex/modifiers.json', import.meta.url)))
const movement = data.find(r => r.en === '#% increased Movement Speed' && r.category === 'core')
const recovery = data.find(r => r.en.includes('less Recovery Rate of Life'))
const effectiveness = data.find(r => r.en === 'Monsters have #% increased Effectiveness')
function printed(row, lang) {
  const samples = [row[lang].replaceAll('#','17')]
  for (const variant of row.variants ?? []) {
    samples.push(variant[lang][0].replace(/\((-?\d+(?:\.\d+)?)[—–]-?\d+(?:\.\d+)?\)/g, '$1'))
  }
  return [...new Set(samples)]
}

for (const lang of ['en','ko']) {
  test(lang + ' patterns select only their modifier across the full catalogue and source tiers', () => {
    const lines = data.map(r => printed(r,lang))
    for (const row of data) {
      const regex = new RegExp(fragment(row,lang),'i')
      for (const [j,variants] of lines.entries()) {
        // In 1.0 some modifiers print the same line in one language: waystones and
        // tablets share English Abyss lines, and Korean words two tablet stats alike.
        const same = row.en === data[j].en && row.ko === data[j].ko || row[lang] === data[j][lang]
        for (const line of variants) assert.equal(regex.test(line), same, [lang,row.en,regex,line].join(' / '))
      }
    }
  })
}

test('inclusive numeric ranges across digit boundaries and decimal rolls', () => {
  for (const min of [0,1,9,10,15,89,99,100,105,999,1000,9999]) {
    const regex = new RegExp('^'+atLeast(min)+'$')
    for (let i=0; i<=10001; i++) assert.equal(regex.test(String(i)),i>=min)
  }
  for (const lang of ['en','ko']) {
    const regex = new RegExp(fragment(movement,lang,25),'i')
    for (const n of [2,24,25,30,100]) assert.equal(regex.test(movement[lang].replace('#',String(n))),n>=25)
  }
  const distance = data.find(r => r.en.includes('metres to Dodge Roll distance'))
  const re = new RegExp(fragment(distance,'en',0.5))
  assert.equal(re.test('+0.4 metres to Dodge Roll distance'),false)
  assert.equal(re.test('+0.5 metres to Dodge Roll distance'),true)
  assert.equal(re.test('+1.0 metres to Dodge Roll distance'),true)
})

function matches(query, lines) {
  return [...query.matchAll(/"(!?)([^"]+)"/g)].every(([,not,body]) =>
    lines.some(line => new RegExp(body, 'i').test(line)) !== Boolean(not))
}

test('OR, AND, minimum count and exclusion retain their meaning together', () => {
  const words = ['cold','fire','chaos','life']
  for (const mode of ['or','and','count']) {
    const result = compose(words, ['spirit','lightning'],mode,2)
    assert.equal(result.length,result.text.length)
    for (let mask=0;mask<16;mask++) {
      const item = words.filter((_,i) => mask & (1 << i))
      assert.equal(matches(result.text,item),item.length >= ({or:1,and:4,count:2}[mode]))
      assert.equal(matches(result.text,[...item,'lightning']),false)
    }
  }
  assert.equal(compose([],['spirit'],'and').text,'"!spirit"')
  assert.equal(compose(['life'],[],'count',2).invalid,true)
})

test('250 characters are usable, excess conditions are never silently dropped', () => {
  assert.equal(compose(['a'.repeat(248)],[],'and').text.length,250)
  assert.deepEqual(compose(['a'.repeat(249)],[],'or'),{text:'',length:251,invalid:false})
  assert.ok(compose(Array(80).fill('a'),[],'count',40).length>250)
})

test('danger matches rolled Korean and English lines only for waystones and tablets', () => {
  const ids = [recovery.id,effectiveness.id]
  for (const [header,line] of [
    ['아이템 종류: 경로석','플레이어의 생명력 및 에너지 보호막 회복 속도 38(36-40)% 감폭'],
    ['Item Class: Waystones','Players have 38(36-40)% less Recovery Rate of Life and Energy Shield'],
    ['아이템 종류: 서판','몬스터의 효율 13% 증가'],
    ['Item Class: Precursor Tablets','Monsters have 13% increased Effectiveness'],
  ]) {
    assert.deepEqual(dangerMatches(header+'\r\n--------\r\n'+line,'',data,ids),[line.replace('(36-40)','')])
    assert.deepEqual(dangerMatches(header+'\n'+line,'',data,[]),[])
    assert.deepEqual(dangerMatches('Item Class: Relics\n'+line,'Relics',data,ids),[])
  }
  assert.deepEqual(dangerMatches('Item Class: Tablets\nMonsters have 13% increased Effectiveness while moving','',data,ids),[])
})

test('trade query preserves league, item category, matching mode and mapped minimums', () => {
  const unmapped = data.find(r => !r.stat && r.category === 'relic')
  const speed = data.find(r => r.en === movement.en && r.category === 'relic')
  assert.match(speed.stat,/^sanctum\./)
  assert.notEqual(speed.stat,movement.stat)
  const choices = {[speed.id]: {state:'include',min:15}, [unmapped.id]: {state:'include'}}
  const url = new URL(tradeSearch('relic','Test League',[unmapped,speed],choices,'or',1))
  assert.equal(decodeURIComponent(url.pathname),'/trade2/search/poe2/Test League')
  const {query} = JSON.parse(url.searchParams.get('q'))
  assert.equal(query.filters.type_filters.filters.category.option,'sanctum.relic')
  assert.deepEqual(query.stats,[{type:'count',value:{min:1},filters:[{id:speed.stat,value:{min:15}}]}])
  assert.equal(tradeSearch('relic','Test League',[unmapped],choices,'and',1),'')
  assert.equal(tradeSearch('relic','Test League',[unmapped,speed],choices,'count',2),'')
})

// The 1.0 tablet pages merged pairs of rows 0.2.1 listed apart; a favourite
// saved with an old id must land on the row that replaced it.
test('ids of merged rows lead to rows of the table', () => {
  const ids = new Set(data.map(r => r.id))
  for (const [old, now] of Object.entries(movedIds)) {
    assert.ok(!ids.has(old), old + ' is still a row')
    assert.ok(ids.has(now), now + ' is not a row')
  }
  const moved = movedChoices({'tablet-264c5ac1a276': {state: 'include', min: 2}, 'tablet-82489c72a9fd': {state: 'exclude'}, 'core-x': {state: 'include'}})
  assert.deepEqual(moved, {'tablet-f6c976c6cce6': {state: 'include', min: 2}, 'core-x': {state: 'include'}})
})

// A favourite that asked for both rows of a merged pair ("at least 2 of")
// must still make a regex once they are one row.
test('a count favourite over merged rows still generates', () => {
  const saved = {name: 'boxes', category: 'tablet', lang: 'ko', mode: 'count', count: 2,
    choices: {'tablet-264c5ac1a276': {state: 'include'}, 'tablet-82489c72a9fd': {state: 'include'}}}
  const preset = movedPreset(saved)
  assert.equal(preset.count, 1)
  const rows = data.filter(r => preset.choices[r.id]?.state === 'include')
  assert.equal(rows.length, 1)
  const regex = compose(rows.map(r => fragment(r, 'ko')), [], preset.mode, preset.count)
  assert.ok(!regex.invalid && regex.text.length > 0, 'no regex')
  assert.equal(movedPreset({...saved, count: 5, choices: {a: {state: 'include'}, b: {state: 'include'}, c: {state: 'exclude'}}}).count, 2)
})
