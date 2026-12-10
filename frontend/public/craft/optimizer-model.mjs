import { supported, createItem, isCrafted, isDesecrated, rollPools, count, sideLimit, removable, removeMod } from './engine.mjs';
import { orbOptions, weightedOrbRows } from './odds.mjs';
import { t } from './i18n.mjs';
import { applyOrbOmens, relevantOmens, omenEffects, orbOmenReason } from './omens.mjs';
import { applySpecial, applicable, essenceTier, specialReason, startReveal, rerollReveal, revealChoice, unrevealedIndex } from './special.mjs';
import { corrupt, corruptReason } from './corrupt.mjs';
import { isHit, hasTarget } from './simulate.mjs';

const echo = 'omen-of-abyssal-echoes';
const priced = n => Number.isFinite(n) && n >= 0;
const unknown = Symbol('unknown weight');
class Draw {
  constructor(choices) { this.choices = choices; }
}

// Replay a finite decision tree, branching at the first unresolved random draw.
// Rolls inside a tier never affect a group/tier target. Removal indexes and
// repeated draws stay conditional on the outcomes already chosen.
function distribution(run, modKey, tick, emit) {
  const prefix = [];
  let depth;
  function draw(choices) {
    if (choices.length === 1) return choices[0][0];
    if (depth === prefix.length) throw new Draw(choices);
    return prefix[depth++];
  }
  function random() { throw new Error('Unspecified discrete draw'); }
  random.tiersOnly = true;
  random.index = size => {
    if (!size) throw new Error(t('err.noAffix'));
    return draw(Array.from({ length: size }, (_, i) => [i, 1 / size]));
  };
  random.chance = p => p === 0 ? false : p === 1 || draw([[true, p], [false, 1-p]]);
  random.weighted = (rows, total) => {
    const groups = new Map();
    for (const r of rows) {
      if (r.weightNote?.kind === 'unknown') throw unknown;
      const key = modKey(r);
      if (!groups.has(key)) groups.set(key, [r, 0]);
      groups.get(key)[1] += r.weight / total;
    }
    return draw([...groups.values()]);
  };
  function visit(p) {
    tick();
    depth = 0;
    try { emit(run(random), p); }
    catch (e) {
      if (!(e instanceof Draw)) throw e;
      for (const [value, chance] of e.choices) {
        prefix.push(value);
        visit(p * chance);
        prefix.pop();
      }
    }
  }
  visit(1);
}

export function craftGraph(input, { limit, tick, exclude }) {
  const { item, targets, data, rules, omens, specials, prices } = input;
  const specs = [];
  const consideredOmens = new Set();
  const available = (id, price) => {
    if (!priced(price)) { exclude('price', id); return false; }
    if (input.materials && !input.materials.includes(id)) { exclude('selection', id); return false; }
    return true;
  };
  for (const [id, rule] of Object.entries({ ...rules, ...specials })) {
    const special = specials[id];
    if (omens[id] || id === echo) continue;
    if (special ? !applicable(rule, data) || (rule.operation === 'essence' && !essenceTier(id, rule))
        : !supported(id) || id === 'divine') { exclude('unused', id); continue; }
    if (!available(id, prices[id])) continue;
    const variants = [[]];
    for (const [omen] of relevantOmens(omens, id, rule, data)) {
      consideredOmens.add(omen);
      if (!available(omen, prices[omen])) continue;
      for (const chosen of variants.slice()) {
        const combo = [...chosen, omen];
        if (!combo.some(o => omens[o].exclusives?.some(x => combo.includes(x)))) variants.push(combo);
      }
    }
    for (const chosen of variants) {
      const ids = [id, ...chosen], effects = omenEffects(omens, chosen, id, rule, data);
      specs.push({ ids, parts: ids.map(k => prices[k]), rule, effects, special });
    }
  }
  for (const id of Object.keys(omens)) if (!consideredOmens.has(id)) exclude('unused',id);
  // Rows outside the goal share a bucket only when their occupied families and
  // all properties observed by a future action agree. Keep concrete families
  // during a draw (especially during a multi-family reveal).
  const lowest = specs.some(s => s.effects.removal.lowest);
  const keys = new WeakMap();
  function modKey(m) {
    if (!keys.has(m)) keys.set(m, JSON.stringify([m.affix, m.families, targets.map(t => isHit(m,t)),
      lowest && m.required_ilvl, isCrafted(m), isDesecrated(m), !!m.fractured, !!m.unrevealed,
      m.revealWith, m.allows, m.text.match(/\+\d+% to Maximum Quality/i)?.[0]]));
    return keys.get(m);
  }
  // Two single-family blockers are interchangeable if every future draw sees
  // the same multiset of eligible outcomes, weights, tags and target hits.
  // Multi-family rows connect blockers and must keep their original identities.
  const profiles = new Map(), linked = new Set();
  for (const m of [...data.mods,...item.mods]) {
    if (m.families?.length !== 1) for (const f of m.families || []) linked.add(JSON.stringify([m.affix,f]));
  }
  for (const m of data.mods) {
    if (m.families?.length !== 1 || !['Prefix','Suffix'].includes(m.affix)) continue;
    const group = JSON.stringify([m.affix,m.families[0]]);
    const signature = JSON.stringify([m.pool,m.required_ilvl,m.weight,m.weightNote,m.tags,m.spawn_tags,
      // Guaranteed rows are selected by name; normal rows are selected by weight.
      !['normal','desecrated'].includes(m.pool) && m.name, targets.map(t => isHit(m,t)),
      m.allows, isCrafted(m), isDesecrated(m), m.text.match(/\+\d+% to Maximum Quality/i)?.[0]]);
    if (!profiles.has(group)) profiles.set(group,[]);
    profiles.get(group).push(signature);
  }
  const classes = new Map(), buckets = new Map();
  for (const [group,profile] of profiles) {
    if (linked.has(group)) continue;
    const signature = JSON.stringify(profile.sort());
    if (!classes.has(signature)) classes.set(signature,classes.size);
    buckets.set(group,classes.get(signature));
  }
  function bucketKey(m) {
    const key = modKey(m);
    if (m.families.length !== 1) return key;
    const bucket = buckets.get(JSON.stringify([m.affix,m.families[0]]));
    if (bucket == null) return key;
    const fields = JSON.parse(key);
    fields[1] = bucket;
    return JSON.stringify(fields);
  }
  const states = [], graph = [], lookup = new Map();
  const goal = s => targets.every(t => hasTarget(s,t));
  function stateKey(s) {
    // Pending offers refer to concrete families; preserve their relation to the
    // other occupants until the player has chosen one.
    return goal(s) ? 'goal' : JSON.stringify([s.rarity, s.mods.map(s.reveal ? modKey : bucketKey).sort(), s.baseSlots, s.suffixBonus,
      s.craftedLimit, rollPools(s), s.corrupted, s.sanctified, s.catalyst, s.quality, !!s.enchant,
      s.reveal && [s.reveal.choices.map(modKey), s.reveal.echo, s.reveal.rerolled, modKey(s.mods[s.reveal.index])]]);
  }
  function intern(s) {
    const key = stateKey(s);
    if (lookup.has(key)) return lookup.get(key);
    if (states.length >= limit) throw new Error('stateCap');
    const i = states.length;
    lookup.set(key, i); states.push(s); graph.push([]);
    tick(states.length);
    return i;
  }
  intern(item);
  const fresh = { ...createItem(item.base), baseName: item.baseName, ilvl: item.ilvl, baseSlots: item.baseSlots };
  for (let i = 0; i < states.length; i++) {
    tick(states.length);
    const s = states[i];
    if (goal(s)) continue;
    function add(ids, parts, outcomes) {
      const mass = new Map();
      for (const [state, p] of outcomes) {
        const j = intern(state);
        mass.set(j, (mass.get(j) || 0) + p);
      }
      if (mass.size === 1 && mass.has(i)) return;
      graph[i].push({ ids, parts, cost: parts.reduce((a,b) => a+b,0), to: [...mass] });
    }
    function explore(ids, parts, run) {
      try {
        const outcomes = new Map();
        distribution(run, modKey, tick, (state,p) => {
          const key = stateKey(state);
          if (!outcomes.has(key)) {
            if (outcomes.size >= limit) throw new Error('stateCap');
            outcomes.set(key,[state,0]);
          }
          outcomes.get(key)[1] += p;
        });
        add(ids,parts,outcomes.values());
      }
      catch (e) {
        if (e === unknown) exclude('weights', ids.join(' + '));
        else if ([t('err.noAffix'),t('err.noDesecratePool')].includes(e.message)) exclude('unused',ids.join(' + '));
        else throw e;
      }
    }
    if (priced(input.basePrice)) add(['restart'], [input.basePrice], [[fresh,1]]);
    else exclude('price', 'restart');
    if (priced(input.replicaPrice)) add(['replica'], [input.replicaPrice], [[item,1]]);
    if (s.reveal) {
      s.reveal.choices.forEach((_, k) => add(['pick' + k], [], [[revealChoice(s,k),1]]));
      if (s.reveal.echo && !s.reveal.rerolled) explore(['reroll'], [], r => rerollReveal(s,data,r));
      continue;
    }
    if (unrevealedIndex(s) >= 0) {
      explore(['reveal'], [], r => startReveal(s,data,{},r));
      if (rules[echo] && available(echo, prices[echo]))
        explore(['reveal', echo], [prices[echo]], r => startReveal(s,data,{echo:true},r));
    }
    for (const { ids, parts, rule, effects, special } of specs) {
      tick();
      const id = ids[0];
      if (id === 'vaal-orb') {
        if (!input.corruption) { exclude('unused',id); continue; }
        if (!corruptReason(s)) explore(ids, parts, r => corrupt(s,data,{ ...input.corruption,
          quality: s.quality ?? 20, sockets: s.sockets ?? 0 },r).item);
      } else if (special) {
        if (!specialReason(s,data,rule,effects)) explore(ids,parts,r => applySpecial(s,data,rule,r,effects));
      } else if (!orbOmenReason(s,data,id,rule,effects)) {
        const o = orbOptions(s,id,rule,effects);
        if (o.quantity===1 && ['add','del_add'].includes(rule.afterTrigger)) {
          const starts = rule.afterTrigger==='add' ? [s] :
            removable(s,{...effects.removal,skipOverfull:true}).map(k => removeMod(s,k));
          const draws = [];
          let failure;
          for (const start of starts) {
            const rows = weightedOrbRows(start,data,o);
            if (!rows.length) { failure='unused'; break; }
            if (rows.some(m=>m.weightNote?.kind==='unknown')) { failure='weights'; break; }
            const total = rows.reduce((n,m)=>n+m.weight,0);
            for (const m of rows) draws.push([{ ...start, rarity:o.rarity, mods:[...start.mods,m],
              ...(o.catalyse ? {catalyst:{...start.catalyst,quality:0}} : {}) }, m.weight/total/starts.length]);
          }
          if (failure) exclude(failure,ids.join(' + '));
          else add(ids,parts,draws);
        } else explore(ids,parts,r => applyOrbOmens(s,data,id,rule,effects,r));
      }
    }
  }
  const describe = s => ({ rarity: s.rarity, hits: targets.filter(t => hasTarget(s,t)).length,
    prefix: sideLimit(s,'Prefix') - count(s,'Prefix'), suffix: sideLimit(s,'Suffix') - count(s,'Suffix'),
    mods: s.mods.map(m => [m.source_id, m.tier, !!m.fractured]),
    catalyst: s.catalyst, quality:s.quality, offers:s.reveal?.choices.map(m=>m.source_id) });
  return { graph, goal: lookup.get('goal'), states: states.map(describe) };
}
