import test from 'node:test'
import assert from 'node:assert/strict'
import { aboveNormalQuality, applyPreset, defaultPreset, isCraftBase, presetsFor, priceKind, quickPicks, searchesBase, searchesRequirement, startFor } from '../src/lib/pricePreset.ts'

const mod = (key, text, tier, extra = {}) => ({ key, statId: `explicit.${key}`, text, tier, type: 'explicit', values: [1], ...extra })
const item = (over) => ({ name: 'Soul Claw', baseType: 'War Wraps', class: 'Gloves', rarity: 'rare', itemLevel: 80, requiredLevel: 65, quality: 0, mods: [], ...over })
const choices = (it) => it.mods.map((m) => ({ mod: m, selected: !!m.statId }))
const ticked = (list) => list.filter((c) => c.selected).map((c) => c.mod.key)

const gloves = item({
  mods: [
    mod('rune', '+18% to Fire Resistance', 0, { type: 'rune' }),
    mod('phys', 'Adds 7(6-10) to 14(12-17) Physical Damage to Attacks', 4),
    mod('light', 'Adds 1 to 29(28-32) Lightning damage to Attacks', 5),
    mod('fire', 'Adds 28(25-29) to 45(37-45) Fire damage to Attacks', 1),
    mod('crit', '25(25-29)% increased Critical Hit Chance', 2),
    mod('int', '+26(25-27) to Intelligence', 3),
    mod('deflect', 'Gain Deflection Rating equal to 23(21-23)% of Evasion Rating', 1),
    mod('mana', '+52 total maximum Mana', 0, { type: 'pseudo', statId: 'pseudo.pseudo_total_mana' }),
    mod('fireTotal', '+18% total to Fire Resistance', 0, { type: 'pseudo', statId: 'pseudo.pseudo_total_fire_resistance' }),
  ],
})

test('a rare is searched by its four best modifiers, on any base, without level or totals', () => {
  assert.equal(defaultPreset(gloves), 'quick')
  const list = choices(gloves)
  applyPreset('quick', gloves, list, [])
  assert.deepEqual(ticked(list), ['phys', 'light', 'fire', 'crit'])
  assert.ok(list.filter((c) => c.mod.type === 'pseudo').every((c) => c.folded))
  assert.equal(isCraftBase(gloves), false)
  assert.equal(searchesBase('quick', gloves, 'armour.gloves'), false)
  assert.equal(searchesBase('quick', gloves, ''), true) // a class the trade site does not list
})

test('exact ticks every modifier of the item but runes and totals', () => {
  const list = choices(gloves)
  applyPreset('exact', gloves, list, [])
  assert.deepEqual(ticked(list), ['phys', 'light', 'fire', 'crit', 'int', 'deflect'])
})

test('a weapon is searched by its damage per second, not by the lines inside it', () => {
  const mace = item({
    class: 'Two Hand Maces',
    mods: [mod('inc', '172(170-179)% increased Physical Damage', 1), mod('flat', 'Adds 44 to 78 Physical Damage', 1),
      mod('speed', '15% increased Attack Speed', 3), mod('crit', '+32% to Critical Damage Bonus', 2), mod('str', '+18 to Strength', 5)],
  })
  const props = [{ id: 'pdps', base: 304, enabled: true }, { id: 'edps', base: 20, enabled: true }]
  assert.deepEqual(quickPicks(mace, props).map((p) => p.key), ['prop:pdps', 'crit'])
  const list = choices(mace)
  applyPreset('quick', mace, list, props)
  assert.deepEqual(props.map((p) => p.enabled), [true, false])
  assert.deepEqual(ticked(list), ['crit'])
})

test('an armour piece is searched by its largest defence in place of the lines behind it', () => {
  const robe = item({
    class: 'Body Armours',
    mods: [mod('es', '+82(74-89) to maximum Energy Shield', 2), mod('incEs', '105(101-110)% increased Energy Shield', 1),
      mod('life', '+82(70-84) to maximum Life', 6), mod('cold', '+38(36-40)% to Cold Resistance', 2)],
  })
  assert.deepEqual(quickPicks(robe, [{ id: 'es', base: 412 }, { id: 'ev', base: 0 }]).map((p) => p.key), ['prop:es', 'cold'])
})

test('a poor item is still searched by its best modifier', () => {
  const ring = item({ class: 'Rings', mods: [mod('fire', 'Adds 5 to 9 Fire damage to Attacks', 7), mod('int', '+8 to Intelligence', 7)] })
  assert.deepEqual(quickPicks(ring, []).map((p) => p.key), ['fire'])
})

test('a crafting base keeps its type, level, implicits and fractured modifier', () => {
  const amulet = item({
    class: 'Amulets', fractured: true,
    mods: [mod('spirit', '+13 to Spirit', 0, { type: 'implicit' }), mod('skill', '+3 to Level of all Spell Skills', 1, { type: 'fractured' }), mod('life', '+101 to maximum Life', 4)],
  })
  assert.equal(defaultPreset(amulet), 'base')
  assert.deepEqual(presetsFor(amulet), ['base', 'quick', 'exact'])
  const list = choices(amulet)
  applyPreset('base', amulet, list, [])
  assert.deepEqual(ticked(list), ['spirit', 'skill'])
  assert.equal(searchesBase('base', amulet, 'accessory.amulet'), true)
  assert.deepEqual(presetsFor(item({ rarity: 'normal' })), ['base'])
  assert.equal(isCraftBase(item({ exceptional: true })), true)
})

test('uniques and waystones keep the selection they were read with', () => {
  for (const it of [item({ rarity: 'unique' }), item({ class: 'Waystones' })]) {
    it.mods = [mod('a', '+10 to Strength', 0), mod('total', '+10 total to Attributes', 0, { type: 'pseudo' })]
    const list = choices(it)
    list[0].selected = false
    applyPreset(defaultPreset(it), it, list, [])
    assert.deepEqual(ticked(list), ['total'])
    assert.equal(searchesBase('exact', it, 'x'), true)
  }
})

test('a corrupted item is searched by everything it has', () => {
  const helm = item({ class: 'Helmets', corrupted: true, fractured: true, mods: [mod('life', '+20 to maximum Life', 9), mod('ench', '+1 to Level of all Skills', 0, { type: 'enchant' })] })
  assert.equal(defaultPreset(helm), 'exact')
  const list = choices(helm)
  applyPreset('exact', helm, list, [])
  assert.deepEqual(ticked(list), ['life', 'ench'])
})

test('the requirement counts for levelling gear and for uniques', () => {
  assert.equal(searchesRequirement(item({ requiredLevel: 49 })), true)
  assert.equal(searchesRequirement(item({ requiredLevel: 50 })), false)
  assert.equal(searchesRequirement(item({ requiredLevel: 80, rarity: 'unique' })), true)
  assert.equal(searchesRequirement(item({ requiredLevel: 0, rarity: 'unique' })), false)
  assert.equal(searchesRequirement(item({ requiredLevel: 20, rarity: 'normal' })), false)
})

test('quality counts above what the base can be given', () => {
  assert.equal(aboveNormalQuality(item({ quality: 20 })), false)
  assert.equal(aboveNormalQuality(item({ quality: 25 })), true)
  assert.equal(aboveNormalQuality(item({ quality: 40, mods: [mod('q', 'Maximum Quality is 50%', 0, { type: 'implicit' })] })), false)
})

test('the player chooses what each kind of item starts with', () => {
  const rare = gloves
  assert.deepEqual(startFor(rare, null), { preset: 'quick', broad: false })
  assert.deepEqual(startFor(rare, { affixed: 'quick-broad' }), { preset: 'quick', broad: true })
  assert.deepEqual(startFor(rare, { affixed: 'exact', unique: 'exact-broad' }), { preset: 'exact', broad: false })
  assert.deepEqual(startFor(rare, { affixed: 'nonsense' }), { preset: 'quick', broad: false })
  const unique = item({ rarity: 'unique', mods: gloves.mods })
  assert.deepEqual(startFor(unique, { unique: 'exact-broad' }), { preset: 'exact', broad: true })
  // A white base has no modifiers to price quickly.
  const white = item({ rarity: 'normal' })
  assert.deepEqual(startFor(white, { base: 'quick-broad' }), { preset: 'base', broad: true })
  const fractured = item({ fractured: true, mods: gloves.mods })
  assert.deepEqual(startFor(fractured, { base: 'quick' }), { preset: 'quick', broad: false })
  assert.equal(priceKind(item({ corrupted: true })), 'finished')
  assert.equal(priceKind(item({ class: 'Waystones', corrupted: true })), 'other')
  assert.equal(priceKind(item({ rarity: 'gem' })), null)
})

test('an item starts only with a preset it offers', () => {
  // A rare none of whose lines matched a trade stat: nothing to price quickly.
  const unread = item({ mods: [mod('m', '+5 to Something new', 1, { statId: '' })] })
  assert.deepEqual(presetsFor(unread), ['exact'])
  assert.deepEqual(startFor(unread, null), { preset: 'exact', broad: false })
  assert.deepEqual(startFor(unread, { affixed: 'quick-broad' }), { preset: 'exact', broad: true })
})
