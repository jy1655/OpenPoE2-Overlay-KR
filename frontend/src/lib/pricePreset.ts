import type { Item, ItemMod } from '../../bindings/poe2filter/internal/overlay/models'
import type { ModChoice, PropertyFilter } from './overlayQuery'

// What a price check searches for before the player touches anything.
//   base:  a crafting base: its type, item level, implicits and fractured
//          modifiers, which are what a crafter pays for.
//   quick: the few modifiers the price hangs on, on any base of the class.
//   exact: every modifier of the item's own.
export type PricePreset = 'base' | 'quick' | 'exact'

// quickLimit is how many modifiers (and totals such as DPS) quick searches
// by; quickFloor is the worth below which one is left out.
export const quickLimit = 4
export const quickFloor = 3.5

const keepsBase = new Set(['Waystones', 'Tablet', 'Tablets', 'Relics', 'Charms', 'Life Flasks', 'Mana Flasks'])
const casterClasses = new Set(['Wands', 'Staves', 'Sceptres', 'Foci'])
const martialClasses = new Set(['Claws', 'One Hand Swords', 'One Hand Axes', 'One Hand Maces', 'Spears', 'Flails', 'Two Hand Swords',
  'Two Hand Axes', 'Two Hand Maces', 'Quarterstaves', 'Talismans', 'Bows', 'Crossbows', 'Quivers'])
const armourClasses = new Set(['Helmets', 'Body Armours', 'Gloves', 'Boots', 'Shields', 'Tower Shields', 'Targes', 'Crest Shields', 'Bucklers', 'Foci'])

const low = (value: string | undefined) => (value ?? '').toLowerCase()

// An item nothing can change any more is worth what it already has.
function finished(item: Item): boolean {
  return item.corrupted || item.twiceCorrupted || item.mirrored || item.sanctified
}

// qualityLimit is the quality a base can be given; some raise it
// ("Maximum Quality is 40%").
function qualityLimit(item: Item): number {
  for (const mod of item.mods ?? []) {
    const m = /Maximum Quality is (\d+)%/i.exec(mod.text)
    if (m) return Number(m[1])
  }
  return 20
}

export function aboveNormalQuality(item: Item): boolean {
  return item.quality > qualityLimit(item)
}

// fixedSelection tells the items whose default stays what the reader of the
// copied text chose: they are priced by their base and totals.
export function fixedSelection(item: Item): boolean {
  return low(item.rarity) === 'gem' || low(item.rarity) === 'currency' || keepsBase.has(item.class)
}

export function isCraftBase(item: Item): boolean {
  if (fixedSelection(item) || finished(item) || low(item.rarity) === 'unique') return false
  return low(item.rarity) === 'normal' || item.unidentified || item.fractured || item.exceptional || aboveNormalQuality(item)
}

export function defaultPreset(item: Item): PricePreset {
  if (isCraftBase(item)) return 'base'
  if (fixedSelection(item) || finished(item) || low(item.rarity) === 'unique') return 'exact'
  return 'quick'
}

// The kinds of item the settings tell apart, and what each can start with,
// the app's own choice first (overlay.PriceStarts holds the same list).
export type PriceKind = 'affixed' | 'base' | 'unique' | 'finished' | 'other'
export const priceStarts: Record<PriceKind, string[]> = {
  affixed: ['quick', 'quick-broad', 'exact', 'exact-broad'],
  base: ['base', 'base-broad', 'quick', 'quick-broad', 'exact', 'exact-broad'],
  unique: ['exact', 'exact-broad'],
  finished: ['exact', 'exact-broad', 'quick', 'quick-broad'],
  other: ['exact', 'exact-broad'],
}

// A gem has no kind: its level and sockets are counts, nothing to widen.
export function priceKind(item: Item): PriceKind | null {
  if (low(item.rarity) === 'gem' || low(item.rarity) === 'currency') return null
  if (fixedSelection(item)) return 'other'
  if (low(item.rarity) === 'unique') return 'unique'
  if (isCraftBase(item)) return 'base'
  return finished(item) ? 'finished' : 'affixed'
}

// startFor is what the item's search starts with: the player's choice for
// its kind where the item has it (a white base has no modifiers to price
// quickly), else the app's.
export function startFor(item: Item, chosen: Record<string, string | undefined> | null | undefined): { preset: PricePreset; broad: boolean } {
  const kind = priceKind(item)
  // An affixed item none of whose lines matched a stat has nothing to price
  // quickly: it starts with what it does offer.
  const offered = presetsFor(item)
  const own = offered.includes(defaultPreset(item)) ? defaultPreset(item) : offered[0]
  const choice = kind ? chosen?.[kind] : undefined
  if (!kind || !choice || !priceStarts[kind].includes(choice)) return { preset: own, broad: false }
  const [preset, broad] = choice.split('-') as [PricePreset, string | undefined]
  return { preset: offered.includes(preset) ? preset : own, broad: !!broad }
}

// presetsFor lists the presets that mean something for the item.
export function presetsFor(item: Item): PricePreset[] {
  if (fixedSelection(item) || low(item.rarity) === 'unique') return ['exact']
  const out: PricePreset[] = isCraftBase(item) ? ['base'] : []
  return (item.mods ?? []).some(isAffix) ? [...out, 'quick', 'exact'] : out.length ? out : ['exact']
}

function isAffix(mod: ItemMod): boolean {
  return !!mod.statId && ['explicit', 'fractured', 'crafted', 'desecrated'].includes(mod.type)
}

// wording is a line with its rolls and ranges taken out: "Adds # to # Fire
// damage to Attacks", "+#% to Cold Resistance".
function wording(line: string): string {
  return line.replace(/\([^()]*\)/g, '').replace(/\d+(?:\.\d+)?/g, '#').replace(/\s+/g, ' ').trim()
}

// How much buyers pay for a modifier at its best tier, 0 to 10; the first
// match counts. These are judgements about the market, not game data.
const worths: [RegExp, number][] = [
  [/to Level of all .*Skills?$/i, 10],
  [/additional (?:Arrow|Projectile)/i, 10],
  [/increased Movement Speed$/i, 10],
  [/to Spirit$|increased Spirit$/i, 9],
  [/Rarity of Items found/i, 8],
  [/of (?:Elemental )?Damage as Extra|as Extra .* Damage/i, 8],
  [/increased (?:Attack|Cast) Speed$|increased Attack and Cast Speed$/i, 8],
  [/to all maximum|to maximum .*Resistance/i, 8],
  [/% increased maximum (?:Life|Energy Shield)$/i, 8],
  [/Critical (?:Damage Bonus|Spell Damage Bonus)|Critical Damage/i, 7],
  [/Penetrat/i, 7],
  [/^Adds # to # .*damage to (?:Attacks|Spells)/i, 7],
  [/increased .*Spell.* Damage$|increased Spell Damage/i, 7.5],
  [/to all Elemental Resistances$/i, 7],
  [/to maximum Life$/i, 6.5],
  [/Critical Hit Chance/i, 6],
  [/to Chaos Resistance$/i, 6],
  [/Cooldown Recovery/i, 6],
  [/Minions? /i, 3.5],
  [/to (?:Fire|Cold|Lightning)(?: and (?:Fire|Cold|Lightning|Chaos))? Resistances?$/i, 5.5],
  [/% increased .*Damage/i, 5.5],
  [/to maximum Energy Shield$/i, 5],
  [/increased (?:Armour|Evasion|Energy Shield)/i, 5],
  [/to all Attributes$/i, 5],
  [/Area of Effect/i, 4.5],
  [/Deflection Rating/i, 4],
  [/to (?:Strength|Dexterity|Intelligence)/i, 3.5],
  [/Leech/i, 3.5],
  [/to (?:Armour|Evasion Rating)$/i, 3],
  [/Accuracy Rating/i, 3],
  [/to maximum Mana$/i, 3],
  [/Mana Regeneration/i, 3],
  [/Threshold|Life Regeneration|Regenerate/i, 2.5],
  [/per Enemy (?:Killed|Hit)|on Kill/i, 2],
  [/Thorns|Physical Damage taken/i, 2],
  [/reduced Attribute Requirements|Light Radius/i, 1],
]
const otherWorth = 4

const casterLine = /Spell|Cast Speed|Mana Regeneration/i
const attackLine = /Attack|Melee|Projectile|Arrow|Accuracy/i

function lineWorth(line: string, itemClass: string): number {
  const text = wording(line)
  let worth = worths.find(([re]) => re.test(text))?.[1] ?? otherWorth
  // A sceptre is bought for minions and allies.
  if (itemClass === 'Sceptres' && /Minion|Allies|Presence/i.test(text)) worth = 7.5
  if (casterClasses.has(itemClass) && attackLine.test(text) && !casterLine.test(text) && !/Skills?$/i.test(text)) worth *= 0.4
  if (martialClasses.has(itemClass) && casterLine.test(text)) worth *= 0.4
  return worth
}

// Tier 1 is the best roll of a modifier; each step down takes a tenth off.
// A modifier without a tier (an essence's, a desecrated one) counts as a
// good one.
function tierShare(tier: number): number {
  return tier > 0 ? Math.max(0.4, 1.1 - tier * 0.1) : 0.8
}

// Two affixes of one stat are one line; the second adds to the first.
function rollShare(mod: ItemMod): number {
  if (!mod.tiers?.length) return tierShare(mod.tier)
  const shares = mod.tiers.map(tierShare).sort((a, b) => b - a)
  return shares[0] + shares.slice(1).reduce((sum, share) => sum + share * 0.3, 0)
}

// The lines a weapon's DPS and an armour piece's defences already contain:
// with any base of the class searched, the total compares, the line does not.
const damageLine = /^#% increased Physical Damage$|^Adds # to # (?:Physical|Fire|Cold|Lightning|Chaos) Damage$|^#% increased Attack Speed$/i
const defenceLine = /^#% increased (?:Armour|Evasion Rating|Evasion|Energy Shield)(?:(?:,| and) ?(?:Armour|Evasion Rating|Evasion|Energy Shield))*$|^\+?# to (?:Armour|Evasion Rating|maximum Energy Shield)$/i

export type QuickPick = { key: string; worth: number }

// quickPicks ranks the item's affixes and totals and returns the ones quick
// searches by, best first: a modifier by its key, a property by "prop:" and
// its filter id.
export function quickPicks(item: Item, properties: Pick<PropertyFilter, 'id' | 'base'>[]): QuickPick[] {
  const picks: QuickPick[] = []
  const value = (id: string) => properties.find((p) => p.id === id)?.base ?? 0
  const pdps = value('pdps'), edps = value('edps')
  const weapon = pdps + edps > 0 && !casterClasses.has(item.class)
  if (weapon) {
    for (const [id, dps] of [['pdps', pdps], ['edps', edps]] as [string, number][]) {
      const share = dps / (pdps + edps)
      if (share >= 0.3) picks.push({ key: `prop:${id}`, worth: share >= 0.5 ? 9 : 6 })
    }
  }
  const defences = armourClasses.has(item.class) ? ['ar', 'ev', 'es'].map((id) => ({ id, value: value(id) })).sort((a, b) => b.value - a.value) : []
  const defence = defences[0]?.value ? defences[0].id : ''
  let defenceWorth = 0
  for (const mod of item.mods ?? []) {
    if (!isAffix(mod)) continue
    const share = rollShare(mod)
    let worth = 0
    for (const line of mod.text.split('\n')) {
      const text = wording(line)
      if (weapon && damageLine.test(text)) continue
      const lineWorthNow = lineWorth(line, item.class) * share
      if (defence && defenceLine.test(text)) {
        defenceWorth = Math.max(defenceWorth, lineWorthNow) + (defenceWorth ? 0.5 : 0)
        continue
      }
      worth = Math.max(worth, lineWorthNow)
    }
    if (worth > 0) picks.push({ key: mod.key, worth })
  }
  if (defenceWorth) picks.push({ key: `prop:${defence}`, worth: defenceWorth })
  // The order of equals is the item's own.
  const ranked = picks.map((p, i) => ({ ...p, worth: Math.round(p.worth * 100) / 100, i })).sort((a, b) => b.worth - a.worth || a.i - b.i)
  const good = ranked.filter((p) => p.worth >= quickFloor).slice(0, quickLimit)
  // A poor item still needs something to be searched by.
  return (good.length ? good : ranked.slice(0, 1)).map(({ key, worth }) => ({ key, worth }))
}

// Modifiers that change how many affixes the item may have are always part
// of it (Tenebrous jewellery's implicits).
const affixCountStat = /\.stat_(?:3182714256|718638445)$/

// applyPreset ticks what the preset searches for and folds the lines that
// only repeat another one away. Items with a fixed selection keep theirs.
export function applyPreset(preset: PricePreset, item: Item, choices: ModChoice[], properties: PropertyFilter[]): void {
  if (fixedSelection(item) || low(item.rarity) === 'unique') return
  const picks = new Set(preset === 'quick' ? quickPicks(item, properties).map((p) => p.key) : [])
  for (const choice of choices) {
    const { mod } = choice
    const own = mod.type !== 'pseudo'
    // Open affix slots are of interest on a crafting base.
    choice.folded = !own && !(preset === 'base' && mod.statId.includes('number_of_empty_'))
    if (!mod.statId) choice.selected = false
    else if (affixCountStat.test(mod.statId) && own) choice.selected = true
    else if (preset === 'exact') choice.selected = own && mod.type !== 'rune'
    else if (preset === 'base') choice.selected = ['implicit', 'fractured', 'skill'].includes(mod.type)
    else choice.selected = picks.has(mod.key) || (mod.type === 'skill' && (item.class === 'Amulets' || (mod.values?.[0] ?? 0) >= 19))
  }
  for (const prop of properties) {
    if (['pdps', 'edps'].includes(prop.id)) prop.enabled = preset === 'quick' ? picks.has(`prop:${prop.id}`) : preset === 'exact'
    if (['ar', 'ev', 'es'].includes(prop.id)) prop.enabled = picks.has(`prop:${prop.id}`)
  }
}

// searchesBase: a base is searched by its type; an affixed item by its
// class, any base of it, as long as the trade site has the class.
export function searchesBase(preset: PricePreset, item: Item, category: string): boolean {
  return preset === 'base' || fixedSelection(item) || low(item.rarity) === 'unique' || !category
}

// The requirement matters to levelling characters; a unique always carries
// its own, so a copy made easier to wear is told from one that is not.
export function searchesRequirement(item: Item): boolean {
  if (item.requiredLevel <= 0 || low(item.rarity) === 'gem') return false
  return low(item.rarity) === 'unique' || (!isCraftBase(item) && item.requiredLevel < 50)
}
