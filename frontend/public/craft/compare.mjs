import { createItem, removable, removeMod, overfull, rollPools, sideLimit } from './engine.mjs';
import { orbOptions, weightedOrbRows } from './odds.mjs';
import { omenEffects, relevantOmens, orbOmenReason } from './omens.mjs';
import { essenceRows, availableEssences, essenceTier, applicable, specialReason } from './special.mjs';
import { isHit, hasTarget, fastRunner, simData } from './simulate.mjs';

const key = name => 'planner.' + name;
const complete = (item, targets) => targets.every(target => hasTarget(item, target));

// Weighted branches with identical family blocking and target membership have
// identical futures for these add-only paths. Stop spending as soon as all goals hit.
export function evaluatePath(start, data, targets, steps, restartOnMiss = false) {
  const uses = steps.map(() => 0);
  let probability = 0, blocked = '', failed = false;
  function visit(item, index, reach) {
    if (complete(item, targets)) { probability += reach; return; }
    if (index === steps.length) { failed = true; return; }
    const { id, rule, effects } = steps[index];
    const essence = rule.operation === 'essence';
    const reason = essence ? specialReason(item, data, rule) : orbOmenReason(item, data, id, rule, effects);
    if (reason) { blocked ||= reason; failed = true; return; }
    uses[index] += reach;
    const remove = essence ? rule.removes : rule.afterTrigger === 'del_add';
    const starts = remove ? removable(item, { skipOverfull: !essence }).map(i => removeMod(item, i)) : [item];
    const options = orbOptions(item, id, rule, effects);
    function draw(state, remaining, chance) {
      const rows = essence ? availableEssences(state, data, rule) : weightedOrbRows(state, data, options);
      if (essence && rows.length > 1) throw new Error(key('variants'));
      if (!essence && rows.some(r => r.weightNote?.kind === 'unknown')) throw new Error(key('weights'));
      const total = essence ? rows.length : rows.reduce((sum, r) => sum + r.weight, 0);
      if (!total) failed = true;
      const groups = new Map();
      for (const row of rows) {
        const hit = targets.findIndex(target => isHit(row, target));
        if (restartOnMiss && (hit < 0 || hasTarget(state, targets[hit]))) { failed = true; continue; }
        const groupKey = JSON.stringify([row.affix, row.families, hit, row.allows]);
        const group = groups.get(groupKey) || { row, weight: 0 };
        group.weight += essence ? 1 : row.weight;
        groups.set(groupKey, group);
      }
      for (const { row, weight } of groups.values()) {
        const next = { ...state, rarity: essence ? 'Rare' : options.rarity, mods: [...state.mods, row] };
        const branch = chance * weight / total;
        if (remaining > 1) draw(next, remaining - 1, branch);
        else visit(next, index + 1, branch);
      }
    }
    for (const state of starts) draw(state, options.quantity, reach / starts.length);
  }
  visit(start, 0, 1);
  return { probability: failed ? Math.min(1, probability) : 1, uses, blocked };
}

// Each independent trial starts with the same item. The first owned item
// is sunk cost; a restart buys a normal base even for the first trial.
export function costPlan(steps, uses, attempts, prices, baseCount, basePrice) {
  const parts = [];
  if (baseCount > 0) parts.push({ ids: [], count: baseCount, cost: basePrice == null ? null : baseCount * basePrice });
  steps.forEach(({ id, omen }, i) => {
    if (!uses[i]) return;
    const ids = omen ? [id, omen] : [id], count = uses[i] * attempts;
    parts.push({ ids, count, cost: ids.some(k => prices[k] == null) ? null : count * ids.reduce((v, k) => v + prices[k], 0) });
  });
  return { parts, cost: parts.some(p => p.cost == null) ? null : parts.reduce((sum, p) => sum + p.cost, 0) };
}

export function compare({ item, data, targets, rules, specials, omens, prices, basePrice, replicaPrice }) {
  if (!targets.length) return [];
  const fresh = { ...createItem(item.base), baseName: item.baseName, baseSlots: item.baseSlots, ilvl: item.ilvl };
  const plainOwnedBase = item.rarity === 'Normal' && !item.mods.length && rollPools(item).length === 1 &&
    !item.corrupted && !item.sanctified && !item.suffixBonus && !item.catalyst?.quality;
  const replacement = replicaPrice ?? (plainOwnedBase ? basePrice : null);
  const rows = [];
  const orb = (id, omen) => ({ id, omen, rule: rules[id], effects: omenEffects(omens, omen ? [omen] : [], id, rules[id], data) });
  function add(start, steps, restart = false, chaos = false, restartOnMiss = false) {
    const row = { path: steps.map(s => [s.id, s.omen].filter(Boolean)), restart, chaos, restartOnMiss };
    rows.push(row);
    try {
      const pool = steps.some(s => s.rule.operation === 'essence') ? data : simData(start, data);
      const { probability, uses, blocked } = evaluatePath(start, pool, targets, steps, restartOnMiss);
      row.probability = probability;
      if (!uses[0]) { row.reason = blocked || key('already'); row.probability = null; return; }
      let attempts = probability > 0 ? 1 / probability : null;
      if (chaos && start.mods.filter(m => !m.fractured).length !== 1) {
        // Later presses see different families and may remove earlier hits.
        if (start.mods.some(m => m.allows || overfull(start, m.affix)) ||
            pool.mods.some(m => m.required_ilvl <= start.ilvl && m.weightNote?.kind === 'unknown')) {
          row.reason = key('chaosUnknown'); return;
        }
        const run = fastRunner(start, pool, steps[0].rule, steps[0].effects, targets);
        let total = 0, seed = 20261210;
        const random = () => ((seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0) / 4294967296);
        for (let i = 0; i < 128; i++) {
          const sample = run(random, 4096);
          if (sample.stuck || sample.capped) { row.reason = key('capped'); return; }
          total += sample.orbs;
        }
        attempts = total / 128;
        row.estimated = true;
      }
      if (!attempts) { row.reason = key('unreachable'); return; }
      row.attempts = attempts;
      const baseCount = chaos ? 0 : restart ? attempts : Math.max(0, attempts - 1);
      Object.assign(row, costPlan(steps, uses, attempts, prices, baseCount, restart ? basePrice : replacement));
      if (row.cost == null) row.reason = key('missingPrice');
    } catch (e) { row.reason = e.message; }
  }
  if (complete(item, targets)) rows.push({ path: [], probability: 1, attempts: 0, cost: 0, parts: [] });
  add(item, [orb('chaos')], false, true);
  add(item, [orb('exalted')]);
  for (const [id] of relevantOmens(omens, 'exalted', rules.exalted, data)) add(item, [orb('exalted', id)]);
  const path = item.rarity === 'Normal' ? ['transmute', 'aug', 'regal'] :
    item.rarity === 'Magic' && item.mods.length === 1 ? ['aug', 'regal'] : ['regal'];
  add(item, path.map(id => orb(id)));
  if (path.length > 1) add(item, [orb(path[0])]);
  if (item.rarity === 'Magic' && path.length > 1) add(item, [orb('regal')]);
  add(fresh, [orb('transmute')], true);
  add(fresh, ['transmute', 'aug', 'regal'].map(id => orb(id)), true);
  // For a longer finished item, keep a base only while each roll adds a
  // missing goal. Only successful prefixes of the path need enumeration.
  if (targets.length > 3) {
    const steps = ['transmute', 'aug', 'regal', ...Array(targets.length - 3).fill('exalted')];
    const fits = ['Prefix', 'Suffix'].every(side =>
      targets.filter(t => t.affix === side).length <= sideLimit(fresh, side, 'Rare'));
    if (fits) add(fresh, steps.map(id => orb(id)), true, false, true);
    else rows.push({ path: steps.map(id => [id]), restart: true, probability: 0, reason: key('unreachable') });
  }
  let found = false;
  for (const [id, rule] of Object.entries(specials)) {
    if (!essenceTier(id, rule) || !applicable(rule, data) ||
        !essenceRows(data, rule).some(r => targets.some(target => isHit(r, target)))) continue;
    found = true;
    const step = { id, rule, effects: {} };
    add(item, [step]);
    if (!rule.removes) add(fresh, [orb('transmute'), step], true);
  }
  if (!found) rows.push({ path: [], label: key('essence'), reason: key('noEssence') });
  return rows;
}
