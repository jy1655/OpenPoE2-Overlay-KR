import type { EvaluatedItem } from '../../bindings/poe2filter/internal/trade/models'
import type { Item, ItemMod } from '../../bindings/poe2filter/internal/overlay/models'

type Modifier = Pick<ItemMod, 'type' | 'text' | 'display' | 'tiers'>
export type ComparisonItem = Pick<Item, 'name' | 'baseType' | 'displayName' | 'displayBase' | 'rarity' | 'itemLevel'> & {
  mods?: Modifier[] | null
}

export function hoveredItem(parsed: ComparisonItem, pob?: ComparisonItem | null): ComparisonItem {
  if (!pob) return parsed
  let mods = parsed.mods?.filter(mod => group(mod.type))
  // The trade parser can sum two affixes into one search row. In that case
  // compare PoB's individual lines on both sides and reuse exact copied text.
  if (pob.mods?.length && (!mods?.length || mods.some(mod => (mod.tiers?.length ?? 0) > 1))) {
    const copied = new Map(mods?.filter(mod => mod.display).map(mod => [modKey(mod), mod.display]))
    mods = pob.mods.map(mod => ({ ...mod, display: copied.get(modKey(mod)) || mod.display }))
  } else if (mods?.length && pob.mods?.some(mod => mod.display)) {
    const localized = new Map(pob.mods.map(mod => [modKey(mod), mod.display]))
    mods = mods.map(mod => ({ ...mod, display: mod.display || localized.get(modKey(mod)) }))
  }
  return {
    ...parsed,
    displayName: parsed.displayName || pob.displayName,
    displayBase: parsed.displayBase || pob.displayBase,
    mods,
  }
}

function group(type: string) {
  if (type === 'implicit') return 'implicit'
  if (['explicit', 'fractured', 'desecrated', 'crafted', 'sanctum'].includes(type)) return 'explicit'
}

// Advanced clipboard copies include roll ranges that the equipped PoB item omits.
// Compare the rolled value, preserving parentheses that are part of the modifier.
function modKey(mod: Modifier) {
  const text = mod.text.replace(/(?<=\d)\([-+]?\d+(?:\.\d+)?\s*[-–]\s*[-+]?\d+(?:\.\d+)?\)/g, '')
  return group(mod.type) + ':' + text.replace(/\s+/g, ' ').trim()
}

export function compareMods(item: ComparisonItem, other?: ComparisonItem | null) {
  const counts = new Map<string, number>()
  for (const mod of other?.mods ?? []) {
    const key = modKey(mod)
    counts.set(key, (counts.get(key) ?? 0) + 1)
  }
  return (item.mods ?? []).flatMap(mod => {
    const kind = group(mod.type)
    if (!kind) return []
    const key = modKey(mod)
    const matches = counts.get(key) ?? 0
    if (matches) counts.set(key, matches - 1)
    return [{ kind, text: mod.display || mod.text, changed: matches === 0 }]
  })
}

type Listing = { item: Pick<EvaluatedItem, 'rarity' | 'name' | 'baseType' | 'icon'> }

export function listingIcon(item: ComparisonItem, listings: Listing[] | null | undefined) {
  const unique = item.rarity === 'unique'
  const names = unique ? [item.name, item.displayName] : [item.baseType, item.displayBase]
  for (const { item: candidate } of listings ?? []) {
    const rarity = candidate.rarity.toLowerCase()
    const identity = unique ? candidate.name : candidate.baseType
    if (identity && names.includes(identity) && candidate.icon &&
        (unique ? rarity === 'unique' : ['normal', 'magic', 'rare'].includes(rarity))) return candidate.icon
  }
  return ''
}
