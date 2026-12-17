// The craft window's Korean game texts (data/i18n-ko.json, built by
// build/craft/build_ko.py): every id the craft data uses has one or is a
// listed gap (build/craft/ko-gaps.json), and each Korean modifier text keeps
// the English text's numbers, signs and percent signs: the same ranges, and
// every other English number. Korean may have more numbers, since it writes
// some English puts in words ("an additional" -> "1회 추가", "Recently" ->
// "최근 4초 이내").
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { catalystRules } from '../public/craft/catalyst.mjs';
import { infuserRules } from '../public/craft/infuser.mjs';
import { setGameText, modText, modName, rolledLocal, currencyName, baseName, rangeOrder, localTexts } from '../public/craft/gametext.mjs';
import { importItem } from '../public/craft/import.mjs';

const data = async name => JSON.parse(await readFile(new URL('../public/craft/data/' + name, import.meta.url), 'utf8'));
const ko = await data('i18n-ko.json');
const gaps = JSON.parse(await readFile(new URL('../../build/craft/ko-gaps.json', import.meta.url), 'utf8'));
const manifest = await data('manifest.json');
// The pages the window lists (classes.json), as build_ko.py localizes them.
const scope = [...new Set([...manifest.scope, ...(await data('classes.json')).classes.flatMap(c => c.variants.map(v => v.page))])];
const pages = Object.fromEntries(await Promise.all(scope.map(async page => [page, await data(`${page}.mods.json`)])));
const entry = (page, row) => ko.pageMods?.[page]?.[row.source_id] || ko.mods[row.source_id];
const token = /[+-]?(?:\(-?\d+(?:\.\d+)?[—–]-?\d+(?:\.\d+)?\)|\d+(?:\.\d+)?)%?/g;
const tokens = text => (text.match(token) || []).sort();
const ranges = text => tokens(text).filter(t => t.includes('('));
const others = text => tokens(text).filter(t => !t.includes('('));
// build_data.py keeps a few internal stat lines ("local jewel effect base radius [150]") in jewel rows.
const internal = /^[a-z_ ]+\[[^\]]*\]$/;
const shown = text => text.split('\n').filter(line => !internal.test(line.trim())).join('\n');
function sameNumbers(en, local) {
  if (ranges(en).join() !== ranges(local).join()) return false;
  const left = others(local);
  return others(en).every(t => { const i = left.indexOf(t); if (i < 0) return false; left.splice(i, 1); return true; });
}

test('every modifier row has a Korean text or is a listed gap', () => {
  const listed = new Set(gaps.mods.map(([page, id]) => `${page} ${id}`));
  const missing = [], stale = [];
  let rows = 0, done = 0;
  const ids = new Set(), doneIds = new Set();
  for (const [page, file] of Object.entries(pages)) {
    for (const row of file.mods) {
      rows++; ids.add(row.source_id);
      const key = `${page} ${row.source_id}`;
      if (entry(page, row)) { done++; doneIds.add(row.source_id); if (listed.has(key)) stale.push(key); }
      else if (!listed.has(key)) missing.push(`${key} ${row.text}`);
    }
  }
  console.log(`Korean modifier texts: ${doneIds.size}/${ids.size} ids, ${done}/${rows} rows; listed gaps: ${gaps.mods.length} rows`);
  assert.deepEqual(missing, [], 'rows without a Korean text that build/craft/ko-gaps.json does not list');
  assert.deepEqual(stale, [], 'listed gaps that have a Korean text now');
});

test('Korean modifier texts keep the numbers, signs and percent signs', () => {
  const wrong = [];
  for (const [page, file] of Object.entries(pages)) {
    for (const row of file.mods) {
      const e = entry(page, row);
      if (!e) continue;
      assert.equal(typeof e[0], 'string'); assert.equal(typeof e[1], 'string');
      if (!sameNumbers(shown(row.text), e[0])) wrong.push(`${page} ${row.text} | ${e[0]}`);
      // Every range finds its English range, so rolls land in the right place.
      if (rangeOrder(row, e[0]).some(i => i < 0)) wrong.push(`${page} ranges: ${row.text} | ${e[0]}`);
    }
  }
  assert.deepEqual(wrong, []);
});

test('every currency, essence, omen, bone, rune, catalyst and infuser has a Korean name or is a listed gap', async () => {
  const rules = await data('currency-rules.source.json'), special = await data('special-currencies.json');
  const ids = [...Object.keys(rules), ...Object.keys(special.rules), ...Object.keys(special.runes),
    ...Object.keys(catalystRules()), ...Object.keys(infuserRules())];
  const listed = new Set(gaps.currencies);
  const missing = ids.filter(id => !ko.currencies[id] && !listed.has(id));
  console.log(`Korean currency names: ${ids.filter(id => ko.currencies[id]).length}/${ids.length}; listed gaps: ${gaps.currencies.length}`);
  assert.deepEqual(missing, []);
  assert.deepEqual(gaps.currencies.filter(id => ko.currencies[id]), [], 'listed gaps that have a name now');
  for (const id of ids.filter(id => ko.currencies[id])) assert.match(ko.currencies[id], /[가-힣]/, id);
});

test('every base has a Korean name or is a listed gap', async () => {
  const bases = await data('bases.json');
  const names = [...new Set(Object.values(bases.pages).flat().map(b => b.name))];
  const listed = new Set(gaps.bases);
  console.log(`Korean base names: ${names.filter(n => ko.bases[n]).length}/${names.length}; listed gaps: ${gaps.bases.length}`);
  assert.deepEqual(names.filter(n => !ko.bases[n] && !listed.has(n)), []);
  assert.deepEqual(gaps.bases.filter(n => ko.bases[n]), [], 'listed gaps that have a name now');
});

test('the window shows Korean with Korean texts loaded and English without', () => {
  const page = 'Gloves_str';
  const row = pages[page].mods.find(m => m.text === '+(5—8) to Strength');
  const mod = { ...row, values: [7] };
  setGameText(ko);
  try {
    assert.equal(modText(row, page), '힘 +(5—8)');
    assert.equal(rolledLocal(mod, page), '힘 +7');
    assert.equal(rolledLocal(mod, page, { withRange: true }), '힘 +7(5-8)');
    assert.equal(currencyName('chaos', 'Chaos Orb'), '카오스 오브');
    assert.equal(baseName('Stocky Mitts'), ko.bases['Stocky Mitts']);
    assert.equal(currencyName('no-such-orb', 'Some Orb'), 'Some Orb');
    assert.equal(modText({ source_id: 'retired', text: 'Old text' }, page), 'Old text');
  } finally { setGameText(null); }
  assert.equal(modText(row, page), row.text);
  assert.equal(modName(row, page), row.name);
  assert.equal(rolledLocal(mod, page), null);
});

test('rolls go to the right range when the Korean text orders them differently', () => {
  const row = { source_id: 'x', text: 'Adds (1—2) to (3—4) Fire Damage', ranges: [{ min: 1, max: 2 }, { min: 3, max: 4 }] };
  setGameText({ mods: { x: ['화염 피해 (3—4) ~ (1—2) 추가', 'n'] } });
  try {
    assert.equal(rolledLocal({ ...row, values: [2, 3] }, 'P'), '화염 피해 3 ~ 2 추가');
  } finally { setGameText(null); }
});

test('a Korean client copy matches by its Korean affix name and Korean lines', () => {
  const page = 'Gloves_str';
  const rows = pages[page].mods.filter(m => m.pool === 'normal' && m.families[0] === 'Strength' && m.affix === 'Suffix');
  const t3 = rows.find(m => m.tier === 3), t4 = rows.find(m => m.tier === 4);
  const name = entry(page, t3)[1], line = entry(page, t3)[0];
  const value = t3.ranges[0].max;
  // The app left the line Korean (no trade catalog); the name stays Korean anyway.
  const raw = `Item Class: Gloves\nRarity: Rare\nX\nStocky Mitts\n--------\nItem Level: 81\n--------\n` +
    `{ Suffix Modifier "${name.replace(/^-\s*/, '')}" (Tier: 3) }\n` +
    line.replace(/\((-?\d+(?:\.\d+)?)—(-?\d+(?:\.\d+)?)\)/, `${value}($1-$2)`);
  const copied = { class: 'Gloves', rarity: 'rare', baseType: 'Stocky Mitts', itemLevel: 81, raw };
  const english = importItem(copied, page, pages[page]);
  assert.equal(english.item.mods.length, 0, 'without the Korean texts the Korean line is not read');
  const { item, unmatched } = importItem(copied, page, pages[page], localTexts(ko, page));
  assert.deepEqual(unmatched, []);
  assert.equal(item.mods[0].source_id, t3.source_id);
  assert.notEqual(item.mods[0].source_id, t4.source_id);
  assert.deepEqual(item.mods[0].values, [value]);
});
