import test from 'node:test';
import assert from 'node:assert/strict';
import { modChanges, anyChange } from '../public/craft/changes.mjs';

const mod = (id, affix, values, extra = {}) => ({ source_id: id, affix, tier: 1, values, ...extra });
const life = mod('life3', 'Prefix', [45]), fire = mod('fire2', 'Prefix', [12, 20]), cold = mod('coldres4', 'Suffix', [30]);

test('an added modifier is new, the others are untouched', () => {
  const changes = modChanges({ mods: [life] }, { mods: [life, cold] });
  assert.deepEqual(changes, { added: [1], changed: [], removed: [], enchant: false });
  assert.equal(anyChange(changes), true);
});

test('a step that changes nothing gives no change', () => {
  assert.equal(anyChange(modChanges({ mods: [life, cold] }, { mods: [cold, life] })), false);
});

test('one removed and one added, as a Chaos Orb does', () => {
  const changes = modChanges({ mods: [life, cold] }, { mods: [fire, cold] });
  assert.deepEqual(changes.added, [0]);
  assert.deepEqual(changes.removed, [life]);
  assert.deepEqual(changes.changed, []);
});

test('rerolled values are a change that keeps the modifier as it was', () => {
  const changes = modChanges({ mods: [life, fire] }, { mods: [life, { ...fire, values: [14, 20] }] });
  assert.deepEqual(changes.added, []);
  assert.deepEqual(changes.changed, [{ index: 1, old: fire }]);
});

test('a mark put on a modifier is a change', () => {
  assert.deepEqual(modChanges({ mods: [life] }, { mods: [{ ...life, fractured: true }] }).changed, [{ index: 0, old: life }]);
});

test('a higher tier of the same line is removed and added', () => {
  const better = mod('life5', 'Prefix', [80]);
  const changes = modChanges({ mods: [life] }, { mods: [better] });
  assert.deepEqual([changes.added, changes.removed], [[0], [life]]);
});

test('the same source on the other side is another modifier', () => {
  const changes = modChanges({ mods: [mod('hybrid', 'Prefix', [5])] }, { mods: [mod('hybrid', 'Suffix', [5])] });
  assert.equal(changes.added.length + changes.removed.length, 2);
});

test('a revealed Desecrated modifier is new; its placeholder is not listed as removed', () => {
  const placeholder = mod('local-unrevealed', 'Suffix', [], { unrevealed: true, desecrated: true });
  const revealed = mod('abyss7', 'Suffix', [18], { desecrated: true });
  assert.deepEqual(modChanges({ mods: [life] }, { mods: [life, placeholder] }).added, [1]);
  const changes = modChanges({ mods: [life, placeholder] }, { mods: [life, revealed] });
  assert.deepEqual([changes.added, changes.removed], [[1], []]);
});

test('removed modifiers can be left out', () => {
  const changes = modChanges({ mods: [life, cold] }, { mods: [cold] }, { removed: false });
  assert.deepEqual(changes.removed, []);
  assert.equal(anyChange(changes), false);
});

test('a new enchantment is a change, one that stays is not', () => {
  const enchant = { name: 'x', values: [3] };
  assert.equal(modChanges({ mods: [] }, { mods: [], enchant }).enchant, true);
  assert.equal(modChanges({ mods: [], enchant }, { mods: [], enchant: { ...enchant } }).enchant, false);
  assert.equal(modChanges({ mods: [], enchant }, { mods: [] }).enchant, false);
});
