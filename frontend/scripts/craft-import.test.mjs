import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { affixBlocks, pageFor, importItem } from '../public/craft/import.mjs';

const json = async name => JSON.parse(await readFile(new URL('../public/craft/data/' + name, import.meta.url)));
const classData = await json('classes.json');

const helmet = {
  class: 'Helmets', rarity: 'rare', baseType: 'Kamasan Tiara', itemLevel: 81,
  raw: `Item Class: Helmets
Rarity: Rare
Rapture Salvation
Kamasan Tiara
-------------
Energy Shield: 503 (augmented)
## Item Level: 81
{ Prefix Modifier "Pope's" (Tier: 1) — Life, Energy Shield }
41(39-42)% increased Energy Shield
+44(42-49) to maximum Life
{ Suffix Modifier "of the Ice" (Tier: 2) — Elemental, Cold, Resistance }
+39(36-40)% to Cold Resistance`,
};

test('advanced copy headers split into affix blocks', () => {
  const blocks = affixBlocks(helmet.raw);
  assert.deepEqual(blocks.map(b => [b.side, b.name, b.tier, b.lines.length]),
    [['Prefix', "Pope's", 1, 2], ['Suffix', 'of the Ice', 2, 1]]);
});

test('a copied helmet becomes an Energy Shield helmet draft with its rolls', async () => {
  const where = pageFor(helmet, classData);
  assert.equal(where.page, 'Helmets_int');
  assert.equal(where.guessed, false);
  const { item, unmatched } = importItem(helmet, where.page, await json('Helmets_int.mods.json'));
  assert.deepEqual(unmatched, []);
  assert.equal(item.rarity, 'Rare'); assert.equal(item.ilvl, 81); assert.equal(item.mods.length, 2);
  const hybrid = item.mods.find(m => m.name === "Pope's");
  assert.equal(hybrid.affix, 'Prefix'); assert.equal(hybrid.tier, 1); assert.deepEqual(hybrid.values, [41, 44]);
  const cold = item.mods.find(m => m.name === 'of the Ice');
  assert.equal(cold.tier, 2); assert.deepEqual(cold.values, [39]);
});

test('desecrated affixes keep their mark; unique and unknown classes are refused', async () => {
  const amulet = {
    class: 'Amulets', rarity: 'rare', baseType: 'Absent Amulet', itemLevel: 82,
    raw: `{ Fractured Prefix Modifier "Countess'" (Tier: 1) }
+50(47-50) to Spirit (fractured)
{ Desecrated Suffix Modifier "of Kurgal" (Tier: 1) }
+6(3-5)% to Quality of all Skills`,
  };
  const where = pageFor(amulet, classData);
  assert.equal(where.page, 'Amulets');
  const { item } = importItem(amulet, where.page, await json('Amulets.mods.json'));
  const spirit = item.mods.find(m => m.name === "Countess'");
  assert.ok(spirit, 'fractured affix is imported'); assert.deepEqual(spirit.values, [50]);
  const kurgal = item.mods.find(m => m.name === 'of Kurgal');
  // "of Kurgal" names many desecrated suffixes; the line's wording picks the one.
  assert.equal(kurgal.text, '+(3—5)% to Quality of all Skills'); assert.equal(kurgal.desecrated, true);
  assert.deepEqual(kurgal.values, [5], 'a roll above the range is clamped');
  assert.equal(pageFor({ ...amulet, rarity: 'unique' }, classData).error, 'unique');
  assert.equal(pageFor({ ...amulet, class: 'Life Flasks' }, classData).error, 'class');
});

test('an unknown base still opens the class, flagged as a guess', () => {
  const where = pageFor({ class: 'Gloves', rarity: 'magic', baseType: 'Nonexistent Mitts' }, classData);
  assert.equal(where.page, 'Gloves_str'); assert.equal(where.guessed, true);
});

// 1.0: Essence of the Breach's quality and Contempt's extra affix are both
// Crafted and Fractured; the copied item names both marks in the header.
test('an affix marked both fractured and crafted is imported with both marks', async () => {
  for (const marks of ['Fractured Crafted', 'Crafted Fractured']) {
    const ring = {
      class: 'Rings', rarity: 'rare', baseType: 'Breach Ring', itemLevel: 82,
      raw: `{ ${marks} Prefix Modifier "Breachlord's" }
+20% to Maximum Quality (fractured) (crafted)
{ Suffix Modifier "of the Brute" (Tier: 8) }
+7(5-8) to Strength`,
    };
    const where = pageFor(ring, classData);
    const { item, unmatched } = importItem(ring, where.page, await json('Rings.mods.json'));
    assert.deepEqual(unmatched, [], marks);
    const quality = item.mods.find(m => m.text === '+20% to Maximum Quality');
    assert.ok(quality && quality.fractured && quality.crafted, `${marks}: both marks kept`);
    assert.equal(quality.pool, 'perfect_essence');
    const strength = item.mods.find(m => m.name === 'of the Brute');
    assert.ok(strength && !strength.fractured && !strength.crafted, 'the next affix is its own block');
    assert.deepEqual(strength.values, [7]);
  }
  const jewel = {
    class: 'Jewels', rarity: 'rare', baseType: 'Ruby', itemLevel: 82,
    raw: `{ Fractured Crafted Prefix Modifier "Delirious" }
+1 Suffix Modifier allowed (fractured) (crafted)`,
  };
  const where = pageFor(jewel, classData);
  assert.equal(where.page, 'Ruby');
  const { item } = importItem(jewel, where.page, await json('Ruby.mods.json'));
  const extra = item.mods.find(m => m.text === '+1 Suffix Modifier allowed');
  assert.ok(extra && extra.fractured && extra.crafted && extra.pool === 'liquid', 'Contempt on a jewel');
});
