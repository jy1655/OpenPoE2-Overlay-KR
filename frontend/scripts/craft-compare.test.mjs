import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { compare, costPlan } from '../public/craft/compare.mjs';
import { targetOf } from '../public/craft/simulate.mjs';
import { createItem } from '../public/craft/engine.mjs';

const rules = JSON.parse(readFileSync(new URL('../public/craft/data/currency-rules.source.json', import.meta.url)));
const mod = (name, weight, affix = 'Prefix') => ({ source_id: name, name, text: name,
  affix, families: [name], pool: 'normal', tier: 1, required_ilvl: 1, weight, tags: [], spawn_tags: [] });
const wanted = mod('wanted', 1), miss = mod('miss', 3), suffix = mod('suffix', 4, 'Suffix');
const defaults = { item: createItem(), data: { mods: [wanted, miss, suffix], options: { ItemClassesCode: 'Ring' } },
  targets: [targetOf(wanted)], rules, specials: {}, omens: {},
  prices: { transmute: 1, aug: 2, regal: 3, exalted: 1, chaos: 2 }, basePrice: 10 };
const approx = (actual, n) => assert.ok(Math.abs(actual - n) < 1e-9, actual + ' != ' + n);

test('joint targets and tier cutoff, early stopping and fresh-base expense', () => {
  const weak = { ...wanted, tier: 2, weight: 2, source_id: 'weak' };
  const input = { ...defaults, targets: [targetOf(wanted), targetOf(suffix)],
    data: { ...defaults.data, mods: [wanted, weak, miss, suffix] } };
  const fresh = compare(input).find(r => r.restart && r.path.length === 3);
  // Initial wanted (1/10) or suffix then wanted (4/10 * 1/6) succeeds by aug.
  // Initial miss (3/10) or suffix then miss (4/10 * 3/6) can regal wanted (1/3).
  const p = 1/10 + 4/60 + (3/10 + 4/10 * 3/6) / 3;
  approx(fresh.probability, p);
  approx(fresh.attempts, 1/p);
  approx(fresh.cost, (10 + 1 + 2 + (1 - 1/10 - 4/60) * 3) / p);
});

test('owned slam charges identical replacements only after failure, and prices every omen', () => {
  const item = { ...defaults.item, rarity: 'Rare', mods: [suffix] };
  const omens = { 'omen-of-sinistral-exaltation': rules['omen-of-sinistral-exaltation'] };
  const result = compare({ ...defaults, item, omens, replicaPrice: 7,
    prices: { ...defaults.prices, 'omen-of-sinistral-exaltation': 3 } });
  const slam = result.find(r => r.path[0]?.length === 2);
  approx(slam.probability, 1/4);
  approx(slam.cost, 4 * (1 + 3) + 3 * 7);
  const chaos = result.find(r => r.chaos);
  approx(chaos.probability, 1/8);
  approx(chaos.cost, 16);
});

test('missing quotes preserve odds and prevent a partial total from ranking', () => {
  const fresh = compare({ ...defaults, basePrice: null }).find(r => r.restart);
  assert.ok(fresh.probability > 0);
  assert.equal(fresh.cost, null);
  assert.equal(fresh.reason, 'planner.missingPrice');
  assert.equal(costPlan([{id:'exalted',omen:'unpriced'}], [1], 2, {exalted:1}, 0, null).cost, null);
  assert.equal(compare(defaults).find(r => r.chaos).attempts, undefined);
});

test('unknown weights and absent essence paths carry reasons', () => {
  const rows = compare({ ...defaults, data: { ...defaults.data, mods: [wanted, { ...miss, weightNote: { kind: 'unknown' } }] } });
  assert.equal(rows.find(r => r.restart).reason, 'planner.weights');
  assert.ok(rows.some(r => r.reason === 'planner.noEssence'));
});

test('perfect essence counts only removals preserving the other wanted modifier', () => {
  const ess = { ...wanted, name: 'Essence', pool: 'perfect_essence' };
  const rule = { operation: 'essence', name: 'Essence', pool: ess.pool, removes: true, beforeRarity: ['Rare'] };
  const rows = compare({ ...defaults, item: { ...defaults.item, rarity: 'Rare', mods: [suffix, miss] },
    targets: [targetOf(wanted), targetOf(suffix)], specials: { 'perfect-example': rule },
    data: { ...defaults.data, mods: [wanted, miss, suffix, ess] } });
  const result = rows.find(r => r.path[0]?.[0] === 'perfect-example');
  approx(result.probability, 0.5);
});

test('fresh four-mod guide stops spending on the first missed target', () => {
  const fourth = mod('fourth', 1, 'Suffix'), third = mod('third', 1);
  const mods = [wanted, third, { ...suffix, weight: 1 }, fourth, miss];
  const rows = compare({ ...defaults, targets: mods.slice(0, 4).map(targetOf),
    data: { ...defaults.data, mods } });
  const route = rows.find(r => r.restartOnMiss);
  assert.ok(route.probability > 0 && route.probability < 1);
  assert.equal(route.parts.length, 5);
  assert.ok(route.parts.at(-1).count < route.attempts);
  approx(route.parts[0].cost, defaults.basePrice * route.attempts);
});
