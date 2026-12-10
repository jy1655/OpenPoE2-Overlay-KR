import { test } from 'node:test'
import assert from 'node:assert/strict'
import { selectTarget } from '../src/lib/pobTarget.ts'
import { compareMods, hoveredItem, listingIcon } from '../src/lib/pobItem.ts'

test('selects a remembered eligible chip or the first PoB candidate', () => {
  for (const names of [['Ring 1', 'Ring 2'], ['Weapon 2', 'Weapon 2 Swap'], ['Helmet']]) {
    const slots = names.map(name => ({ name }))
    assert.equal(selectTarget(slots, names.at(-1)), slots.at(-1))
    assert.equal(selectTarget(slots, 'missing'), slots[0])
  }
  assert.equal(selectTarget([], 'Ring 2'), undefined)
})

const mod = (type, text, display) => ({ type, text, display })
const ring = { rarity: 'rare', name: 'Doom Grip', baseType: 'Ruby Ring', displayBase: '루비 반지' }

test('compares actual rolls within each mod group and preserves copied language and duplicates', () => {
  const hovered = { ...ring, mods: [
    mod('implicit', '+20% to Fire Resistance', '화염 저항 +20%'),
    mod('explicit', '+44(42-49) to maximum Life', '최대 생명력 +44(42-49)'),
    mod('explicit', '+44 to maximum Life'),
    mod('pseudo', 'Total Life'),
  ] }
  const equipped = { ...ring, mods: [
    mod('explicit', '+20% to Fire Resistance'),
    mod('crafted', '+44 to maximum Life'),
    mod('implicit', '+19% to Fire Resistance'),
  ] }
  assert.deepEqual(compareMods(hovered, equipped).map(row => [row.text, row.changed]), [
    ['화염 저항 +20%', true], ['최대 생명력 +44(42-49)', false], ['+44 to maximum Life', true],
  ])
  assert.deepEqual(compareMods(equipped, hovered).map(row => row.changed), [true, false, true])
  assert.ok(compareMods(hovered, null).every(row => row.changed))
})

test('uses PoB lines when a clipboard copy lacks modifier headers', () => {
  const pob = { ...ring, displayBase: 'PoB base', mods: [mod('explicit', '+44 to maximum Life')] }
  const parsed = { ...ring, mods: [mod('pseudo', 'Total Life')] }
  assert.deepEqual(hoveredItem(parsed, pob).mods, pob.mods)
  assert.equal(hoveredItem(parsed, pob).displayBase, ring.displayBase)
  const copied = { ...ring, mods: [mod('explicit', '+64 to maximum Life')] }
  assert.deepEqual(hoveredItem(copied, pob).mods, copied.mods)
  assert.equal(hoveredItem(copied, null), copied)
})

test('compares individual PoB lines when the trade parser combined two affixes for a search', () => {
  const separate = [mod('explicit', '+10 to maximum Life'), mod('explicit', '+20 to maximum Life'), mod('implicit', '+10 to Strength')]
  const equipped = { ...ring, mods: separate }
  const hovered = hoveredItem({ ...ring, mods: [
    { ...mod('explicit', '+30 to maximum Life'), tiers: [1, 2] },
    mod('implicit', '+10 to Strength', '힘 +10'),
  ] }, { ...ring, mods: separate })
  assert.deepEqual(compareMods(hovered, equipped).map(row => row.changed), [false, false, false])
  assert.equal(hovered.mods[2].display, '힘 +10')
})

test('uses available Korean text for an English clipboard copy', () => {
  const hovered = hoveredItem({ ...ring, mods: [mod('implicit', '+10(8-12) to Strength')] },
    { ...ring, mods: [mod('implicit', '+10 to Strength', '힘 +10')] })
  assert.equal(hovered.mods[0].display, '힘 +10')
})

test('takes art only from a matching non-unique base or identified unique name', () => {
  const listings = [
    { item: { name: 'Different unique', rarity: 'Unique', baseType: ring.displayBase, icon: 'another' } },
    { item: { name: '', rarity: 'Rare', baseType: 'Iron Ring', icon: 'unrelated' } },
    { item: { name: '', rarity: 'Magic', baseType: ring.displayBase, icon: 'base' } },
    { item: { name: '고유 이름', rarity: 'Unique', baseType: ring.displayBase, icon: 'unique' } },
  ]
  assert.equal(listingIcon(ring, listings), 'base')
  assert.equal(listingIcon({ ...ring, rarity: 'unique', displayName: '고유 이름' }, listings), 'unique')
  assert.equal(listingIcon({ ...ring, rarity: 'unique' }, listings), '')
  assert.equal(listingIcon(ring, null), '')
})
