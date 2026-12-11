import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createItem, setRarity, manualAdd, applyCurrency, currencyReason, fracturable, setCraftRules, mergeRules, supported, defaultCraftRules, isCrafted, removable } from '../public/craft/engine.mjs';
import { applySpecial, comesFractured } from '../public/craft/special.mjs';
import { fractureCount } from '../public/craft/engine.mjs';
import { setLang } from '../public/craft/i18n.mjs';
setLang('en');
const json = async name => JSON.parse(await readFile(new URL('../public/craft/data/' + name, import.meta.url)));
const data = await json('Gloves_int.mods.json'), rules = await json('currency-rules.source.json');
const shipped = await json('craft-rules.json');
const families = side => [...new Set(data.mods.filter(m => m.pool === 'normal' && m.affix === side).map(m => m.families[0]))];
const topOf = family => data.mods.filter(m => m.pool === 'normal' && m.families[0] === family).sort((a, b) => a.tier - b.tier)[0];
function rare(prefixes, suffixes) {
  let item = { ...setRarity(createItem('Gloves_int'), 'Rare'), ilvl: 82 };
  for (const family of [...families('Prefix').slice(0, prefixes), ...families('Suffix').slice(0, suffixes)]) item = manualAdd(item, topOf(family), () => 0);
  return item;
}
const fracture = item => currencyReason(item, data, 'fracturing-orb', rules['fracturing-orb']);

test('the shipped craft-rules.json holds the 1.0 Fracturing rule', () => {
  assert.deepEqual(shipped.fracture, { ...defaultCraftRules.fracture });
  setCraftRules(shipped);
  assert.match(fracture(rare(2, 1)), /at least 4/);
  assert.equal(fracture(rare(2, 2)), '');
});

test('a revealed Desecrated affix is not fracturable unless the rules say so', () => {
  const item = rare(2, 2);
  item.mods[3] = { ...item.mods[3], desecrated: true };
  setCraftRules(shipped);
  assert.equal(fracturable(item).length, 3);
  assert.match(fracture(item), /at least 4/);
  setCraftRules({ fracture: { desecratedFracturable: true } });
  assert.equal(fracturable(item).length, 4);
  assert.equal(fracture(item), '');
  setCraftRules(shipped);
});

test('allowIfFractured and fracturedCount let Fracturing lock a second affix', () => {
  setCraftRules(shipped);
  const once = applyCurrency(rare(3, 2), data, 'fracturing-orb', rules['fracturing-orb'], () => 0);
  assert.match(fracture(once), /already has a fractured/);
  setCraftRules({ fracture: { allowIfFractured: true } });
  assert.equal(fracturable(once).length, 4);
  const twice = applyCurrency(once, data, 'fracturing-orb', rules['fracturing-orb'], () => 0.99);
  assert.equal(twice.mods.filter(m => m.fractured).length, 2);
  // Four unfractured are needed; with one locked out of four that is short,
  // unless fractured ones count.
  const four = applyCurrency(rare(2, 2), data, 'fracturing-orb', rules['fracturing-orb'], () => 0);
  assert.match(fracture(four), /at least 4/);
  setCraftRules({ fracture: { allowIfFractured: true, fracturedCount: true } });
  assert.equal(fracture(four), '');
  setCraftRules(shipped);
});

test('a currency defined in the rules replaces affixes with fractured ones', () => {
  const league = { name: 'Test Replacer', beforeRarity: ['Rare'], afterTrigger: 'replace', type: 'Currency',
    remove: { count: 2 }, add: { count: 2, fractured: true } };
  setCraftRules({ ...shipped, currencies: { 'test-replacer': league } });
  const table = mergeRules(rules, { 'test-replacer': league, 'fracturing-orb': { beforeRarity: ['Rare', 'Magic'] } });
  assert.ok(supported('test-replacer'));
  assert.deepEqual(table['fracturing-orb'].beforeRarity, ['Rare', 'Magic']);
  assert.equal(table['fracturing-orb'].afterTrigger, 'fracture'); // the rest of a known rule stays
  const item = rare(3, 3);
  // A full item: two removed first, then two added.
  assert.equal(currencyReason(item, data, 'test-replacer', table['test-replacer']), '');
  for (const r of [0, 0.4, 0.99]) {
    const next = applyCurrency(item, data, 'test-replacer', table['test-replacer'], () => r);
    assert.equal(next.mods.length, 6);
    assert.equal(next.mods.filter(m => m.fractured).length, 2);
    // A fractured affix is never removed by a later replace.
    const again = applyCurrency(next, data, 'test-replacer', table['test-replacer'], () => r);
    assert.ok(next.mods.filter(m => m.fractured).every(f => again.mods.some(m => m.fractured && m.source_id === f.source_id)));
  }
  setCraftRules(shipped);
  assert.ok(!supported('test-replacer'));
});

test('fracturedResult makes an essence add its modifier fractured', async () => {
  const special = (await json('special-currencies.json')).rules;
  const perfect = Object.entries(special).find(([id, r]) => id.startsWith('perfect-essence') && r.operation === 'essence' &&
    data.mods.some(m => m.pool === r.pool && m.name === r.name));
  assert.ok(perfect, 'a Perfect essence for gloves');
  const [id, rule] = perfect;
  const item = rare(2, 2);
  const plain = applySpecial(item, data, rule, () => 0);
  assert.equal(plain.mods.filter(m => m.fractured).length, 0);
  const merged = mergeRules(special, { [id]: { fracturedResult: true } })[id];
  const locked = applySpecial(item, data, merged, () => 0);
  assert.equal(locked.mods.filter(m => m.fractured).length, 1);
  assert.ok(locked.mods.at(-1).fractured);
});

test('unrevealedCounts brings back the old 1/3: the unrevealed affix counts but is never locked', async () => {
  const special = (await json('special-currencies.json')).rules;
  const item = applySpecial(rare(2, 1), data, special['preserved-rib'], () => 0);
  assert.ok(item.mods[3].unrevealed);
  setCraftRules(shipped);
  assert.equal(fractureCount(item), 3);
  assert.match(fracture(item), /at least 4/);
  setCraftRules({ ...shipped, fracture: { ...shipped.fracture, unrevealedCounts: true } });
  assert.equal(fractureCount(item), 4);
  assert.equal(fracture(item), '');
  assert.equal(fracturable(item).length, 3); // 1/3 each
  for (const r of [0, 0.5, 0.99]) {
    const done = applyCurrency(item, data, 'fracturing-orb', rules['fracturing-orb'], () => r);
    assert.ok(!done.mods[3].fractured);
    assert.equal(done.mods.filter(m => m.fractured).length, 1);
  }
  setCraftRules(shipped);
});

test('desecratedCounts counts a revealed Desecrated affix without letting it be locked', () => {
  const item = rare(2, 2);
  item.mods[3] = { ...item.mods[3], desecrated: true };
  setCraftRules({ ...shipped, fracture: { ...shipped.fracture, desecratedCounts: true } });
  assert.equal(fractureCount(item), 4);
  assert.equal(fracture(item), '');
  assert.deepEqual(fracturable(item), [0, 1, 2]);
  for (const r of [0, 0.5, 0.99]) assert.ok(!applyCurrency(item, data, 'fracturing-orb', rules['fracturing-orb'], () => r).mods[3].fractured);
  // An unrevealed one is not covered by desecratedCounts.
  setCraftRules(shipped);
});

// 1.0: the items' own descriptions name exactly three currencies whose
// modifier is "Crafted Fractured": Essence of the Breach, Potent Liquid
// Contempt and Ancient Potent Liquid Contempt. Every other essence, alloy and
// liquid emotion adds a modifier that is only Crafted.
test('exactly the three 1.0 currencies add a crafted modifier that is also fractured', async () => {
  const special = mergeRules((await json('special-currencies.json')).rules, shipped.specials);
  const fractured = Object.entries(special).filter(([, r]) => r.fracturedResult).map(([id]) => id).sort();
  assert.deepEqual(fractured, ['ancient-potent-liquid-contempt', 'essence-of-the-breach', 'potent-liquid-contempt']);

  setCraftRules(shipped);
  const rings = await json('Rings.mods.json'), ruby = await json('Ruby.mods.json'), lost = await json('Time-Lost_Ruby.mods.json');
  const ring = { ...setRarity(createItem('Rings'), 'Rare'), ilvl: 82, mods: [] };
  let item = ring;
  for (const text of ['+(5—8) to Strength', '+(6—10)% to Fire Resistance', '+(10—19) to maximum Life']) {
    const row = rings.mods.find(m => m.pool === 'normal' && m.text === text);
    if (row) item = manualAdd(item, row, () => 0);
  }
  const breach = applySpecial(item, rings, special['essence-of-the-breach'], () => 0);
  const quality = breach.mods.find(m => m.text === '+20% to Maximum Quality');
  assert.ok(quality.fractured && isCrafted(quality), 'Breach quality is crafted and fractured');
  // It is a Fractured item now: the Fracturing Orb refuses it, Chaos and
  // Annulment never remove the modifier.
  assert.match(currencyReason(breach, rings, 'fracturing-orb', rules['fracturing-orb']), /fractured/i);
  assert.ok(!removable(breach).includes(breach.mods.indexOf(quality)));

  for (const [page, id] of [[ruby, 'potent-liquid-contempt'], [lost, 'ancient-potent-liquid-contempt']]) {
    const jewel = { ...setRarity(createItem(page.page), 'Rare'), ilvl: 82, mods: [] };
    const out = applySpecial(jewel, page, special[id], () => 0).mods.at(-1);
    assert.match(out.text, /Modifier allowed/);
    assert.ok(out.fractured && isCrafted(out), `${id} is crafted and fractured`);
  }
  // Ferocity on the same jewel, and a Perfect essence on the ring, stay plain crafted.
  const ferocity = applySpecial({ ...setRarity(createItem('Ruby'), 'Rare'), ilvl: 82, mods: [] }, ruby, special['potent-liquid-ferocity'], () => 0).mods.at(-1);
  assert.ok(isCrafted(ferocity) && !ferocity.fractured);

  // The same holds for a row put on by hand.
  const row = name => [...rings.mods, ...ruby.mods, ...lost.mods].filter(m => m.name === name);
  for (const name of ['Essence of the Breach', 'Potent Liquid Contempt', 'Ancient Potent Liquid Contempt']) {
    assert.ok(row(name).length && row(name).every(m => comesFractured(m, special)), name);
  }
  for (const name of ['Potent Liquid Ferocity', 'Perfect Essence of the Mind', 'Sovereign Alloy']) {
    assert.ok(row(name).length && row(name).every(m => !comesFractured(m, special)), name);
  }
  assert.ok(!comesFractured(rings.mods.find(m => m.pool === 'normal'), special));
});
