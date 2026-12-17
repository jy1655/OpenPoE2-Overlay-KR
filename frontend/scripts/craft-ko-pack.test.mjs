// The Korean texts (data/i18n-ko.json) are built for the app's own craft
// tables. A game-data pack newer than the app may serve other tables with the
// same source_ids: a Korean text whose numbers no longer match the row it is
// shown for must give way to the row's English text, by the same rule
// craft-ko.test.mjs checks the built file with.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { setGameText, modText, modName, rolledLocal, localTexts } from '../public/craft/gametext.mjs';

const data = async name => JSON.parse(await readFile(new URL('../public/craft/data/' + name, import.meta.url), 'utf8'));
const ko = await data('i18n-ko.json');
const manifest = await data('manifest.json');
// The pages the window lists (classes.json), as build_ko.py localizes them.
const scope = [...new Set([...manifest.scope, ...(await data('classes.json')).classes.flatMap(c => c.variants.map(v => v.page))])];
const pages = Object.fromEntries(await Promise.all(scope.map(async page => [page, await data(`${page}.mods.json`)])));
const entry = (page, row) => ko.pageMods?.[page]?.[row.source_id] || ko.mods[row.source_id];

const page = 'Gloves_str';
const strength = pages[page].mods.find(m => m.text === '+(5—8) to Strength');

test('every Korean text of the app\'s own tables is still shown', () => {
  setGameText(ko);
  try {
    const english = [];
    for (const [p, file] of Object.entries(pages)) {
      for (const row of file.mods) {
        const e = entry(p, row);
        if (e && (modText(row, p) !== e[0] || modName(row, p) !== e[1])) english.push(`${p} ${row.text}`);
      }
    }
    assert.deepEqual(english, []);
  } finally { setGameText(null); }
});

test('a pack row with other ranges under the same source_id shows its English text', () => {
  const row = { ...strength, text: '+(6—9) to Strength', ranges: [{ min: 6, max: 9 }] };
  setGameText(ko);
  try {
    assert.equal(modText(strength, page), '힘 +(5—8)', 'the premise: the app\'s row is Korean');
    assert.equal(modText(row, page), '+(6—9) to Strength');
    assert.equal(modName(row, page), entry(page, strength)[1], 'the affix name has no numbers and stays Korean');
    assert.equal(rolledLocal({ ...row, values: [7] }, page), null);
    assert.equal(localTexts(ko, page).text(row), row.text, 'a Korean client copy is not read with the old numbers');
  } finally { setGameText(null); }
});

test('a pack row with another plain number shows its English text', () => {
  const row = { source_id: 'x', text: '(10—20)% increased Damage\n5% chance to Ignite', ranges: [{ min: 10, max: 20 }] };
  setGameText({ mods: { x: ['피해 (10—20)% 증가\n점화 확률 5%', '이름'] } });
  try {
    assert.equal(modText(row, 'P'), '피해 (10—20)% 증가\n점화 확률 5%');
    const changed = { ...row, text: '(10—20)% increased Damage\n6% chance to Ignite' };
    assert.equal(modText(changed, 'P'), changed.text);
    const sign = { ...row, text: '(10—20)% reduced Damage\n-5% chance to Ignite' };
    assert.equal(modText(sign, 'P'), sign.text, 'a sign is part of the number');
  } finally { setGameText(null); }
});

test('a pack row that lost a line without a number shows its English text', () => {
  const row = { source_id: 'z', text: '(10—20)% increased Damage\nCannot be Frozen', ranges: [{ min: 10, max: 20 }] };
  setGameText({ mods: { z: ['피해 (10—20)% 증가\n동결되지 않음', '이름'] } });
  try {
    assert.equal(modText(row, 'P'), '피해 (10—20)% 증가\n동결되지 않음');
    const shorter = { ...row, text: '(10—20)% increased Damage' };
    assert.equal(modText(shorter, 'P'), shorter.text);
  } finally { setGameText(null); }
});

test('Korean may write numbers English puts in words, and internal stat lines are left out', () => {
  const row = { source_id: 'y', text: 'Gain an additional Charge\nlocal jewel effect base radius [150]', ranges: [] };
  setGameText({ mods: { y: ['충전 1회 추가 획득', '이름'] } });
  try {
    assert.equal(modText(row, 'P'), '충전 1회 추가 획득');
  } finally { setGameText(null); }
});

test('a fixed skill level raised by corruption or Sanctify shows its new number', async () => {
  const { scaleValues } = await import('../public/craft/corrupt.mjs');
  const amulets = await data('Amulets.mods.json');
  const row = amulets.mods.find(m => m.text === '+2 to Level of all Spell Skills');
  const raised = scaleValues({ ...row, values: [] }, 1.22, true);
  assert.equal(raised.text, '+3 to Level of all Spell Skills');
  setGameText(ko);
  try {
    assert.equal(rolledLocal({ ...row, values: [] }, 'Amulets'), entry('Amulets', row)[0]);
    // The Korean text of the table's +2 row, with the scaled number.
    assert.equal(rolledLocal(raised, 'Amulets'), entry('Amulets', row)[0].replace('2', '3'));
    // Without the table's wording the Korean text would say +2: English is shown.
    assert.equal(rolledLocal({ ...raised, tableText: undefined }, 'Amulets'), null);
    assert.equal(modName(raised, 'Amulets'), entry('Amulets', row)[1]);
  } finally { setGameText(null); }
});

test('a row the pack adds has no Korean and shows English', () => {
  const row = { source_id: 'pack-only', text: '+(1—2) to Level of all Skills', name: 'of New' };
  setGameText(ko);
  try {
    assert.equal(modText(row, page), row.text);
    assert.equal(modName(row, page), row.name);
  } finally { setGameText(null); }
});

test('a catalyst-raised row checks the row it was raised from', () => {
  const raised = { ...strength, text: '+(6—10) to Strength', values: [9] };
  setGameText(ko);
  try {
    assert.notEqual(rolledLocal(raised, page, { original: strength }), null);
    // Without the check the old Korean text would get the new number: "힘 +(6—8)".
    const stale = { ...strength, text: '+(5—9) to Strength', ranges: [{ min: 5, max: 9 }] };
    assert.equal(rolledLocal(raised, page, { original: stale }), null);
  } finally { setGameText(null); }
});
