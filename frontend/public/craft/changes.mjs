// What one step changed on an item's modifiers, for the item card: the
// modifiers it added (their place in after.mods), the ones whose rolls or
// marks it changed (with the modifier as it was), and the ones it removed.
// A modifier is the same one before and after when its side and source
// match, so a higher tier of the same line is a removal and an addition.
// Revealing a Desecrated modifier adds the revealed one; the placeholder it
// replaces is not listed as removed.
const key = mod => `${mod.affix}|${mod.source_id}`;
const state = mod => JSON.stringify([mod.values, mod.tier, Boolean(mod.fractured), Boolean(mod.crafted), Boolean(mod.desecrated)]);

export function modChanges(before, after, { removed = true } = {}) {
  const left = new Map();
  for (const mod of before.mods) left.set(key(mod), [...(left.get(key(mod)) || []), mod]);
  const added = [], changed = [];
  after.mods.forEach((mod, index) => {
    const old = left.get(key(mod))?.shift();
    if (!old) added.push(index);
    else if (state(old) !== state(mod)) changed.push({ index, old });
  });
  return {
    added, changed,
    removed: removed ? [...left.values()].flat().filter(mod => !mod.unrevealed) : [],
    enchant: Boolean(after.enchant) && JSON.stringify(after.enchant) !== JSON.stringify(before.enchant ?? null),
  };
}

export const anyChange = changes => Boolean(changes.added.length || changes.changed.length || changes.removed.length || changes.enchant);
