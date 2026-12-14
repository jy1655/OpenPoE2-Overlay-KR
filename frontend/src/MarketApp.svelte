<script lang="ts">
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService } from '../bindings/poe2filter/internal/app'
  import type { Catalog, Item, ItemEntry, ItemMod, SavedSearch, SearchLibrary, Snapshot, StatEntry, Tier, TierTable, TradeFilter } from '../bindings/poe2filter/internal/overlay/models'
  import type { EvaluateRequest, Evaluation, EvaluatedListing, SelectedFilter, SelectedStat, SelectedStatGroup } from '../bindings/poe2filter/internal/trade/models'
  import TradeResults from './lib/TradeResults.svelte'
  import LiveSearch from './lib/LiveSearch.svelte'
  import QuotaBadge from './lib/QuotaBadge.svelte'
  import MarketRegexCopy from './lib/MarketRegexCopy.svelte'
  import SearchSelect from './lib/SearchSelect.svelte'
  import { wordMatcher } from './lib/wordMatch'
  import { marketItemFromDraft, editMarketIdentity } from './lib/marketIdentity'
  import { buildMarketRegex } from './lib/marketRegex'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { allOn, buildRequest, categoryFor, choicesFor, classForCategory, isGem, nextSort, searchLabel, searchedStats, statSortKey, type ModChoice, type SortOption, type SortState } from './lib/overlayQuery'

  type FilterState = { min?: number; max?: number; option?: string; input?: string }
  type StatGroupState = { key: number; type: string; min?: number; max?: number; choiceKeys: string[]; weights: Record<string, number | undefined> }

  // A fresh search starts from an empty item: the item box, stats and filters
  // are then filled by hand, and whatever is filled goes into the query.
  function blankItem(): Item {
    return {
      raw: '', class: '', rarity: '', name: '', baseType: '',
      itemLevel: 0, requiredLevel: 0, quality: 0, runeSockets: 0, gemLevel: 0, gemSockets: 0, gemCorruption: 0, exceptional: false, stackSize: 0, unidentified: false, fractured: false, corrupted: false, twiceCorrupted: false, mirrored: false, sanctified: false, properties: [], mods: [],
    }
  }

  let catalog = $state<Catalog | null>(null)
  let item = $state<Item | null>(blankItem())
  let choices = $state<ModChoice[]>([])
  let statGroups = $state<StatGroupState[]>([{ key: 0, type: 'and', choiceKeys: [], weights: {} }])
  let result = $state<Evaluation | null>(null)
  let searched = $state<string[]>([])
  let error = $state('')
  let itemQuery = $state('')
  let statQuery = $state('')
  let statTargetGroup = $state<number | null>(null)
  let showItemSuggestions = $state(false)
  let showStatSuggestions = $state(false)
  let filters = $state<Record<string, FilterState>>({})
  let status = $state('securable')
  let showAdvanced = $state(true)
  // The market's top tabs: the search itself or the live searches.
  let mode = $state<'search' | 'live'>('search')
  let savedCollapsed = $state(false)
  let library = $state<SearchLibrary>({ folders: [], searches: [] })
  let saveName = $state('')
  let saveError = $state('')
  let nextGroupKey = 1
  const defaultSort: SortState = { key: 'price', dir: 'asc' }
  let sort = $state<SortState>({ ...defaultSort })

  // ---- Search tabs ------------------------------------------------------------
  // Each tab is a search of its own. The open tab lives in the variables above;
  // the others keep a copy of them. Tabs last until the app quits (the window
  // only hides), as in POE2 Overlay.
  type TabState = {
    item: Item | null; choices: ModChoice[]; statGroups: StatGroupState[]; filters: Record<string, FilterState>
    status: string; sort: SortState; pickedStat: SortOption | null; itemQuery: string
    result: Evaluation | null; searched: string[]; error: string; saveName: string
  }
  // origin names what opened the tab (an overlay query or a saved search), so
  // opening the same thing again returns to its tab instead of adding one.
  type SearchTab = { id: number; label: string; origin: string; saved: TabState | null }
  const MAX_TABS = 12
  let tabs = $state<SearchTab[]>([{ id: 1, label: '', origin: '', saved: null }])
  let activeTab = $state(1)
  let nextTabId = 2
  // The tab a search is running for (0 = none). One search at a time: they
  // share GGG's quota. Its result goes to that tab even if another is open.
  let searchingTab = $state(0)
  const loading = $derived(searchingTab !== 0 && searchingTab === activeTab)

  function captureTab(): TabState {
    return $state.snapshot({ item, choices, statGroups, filters, status, sort, pickedStat, itemQuery, result, searched, error, saveName }) as TabState
  }

  function restoreTab(state: TabState) {
    ;({ item, choices, statGroups, filters, status, sort, pickedStat, itemQuery, result, searched, error, saveName } = state)
    statQuery = ''
    saveError = ''
    showItemSuggestions = false
    showStatSuggestions = false
  }

  function currentLabel() { return (item && searchLabel(item)) || itemQuery.trim() }

  function statLabel(mod: ItemMod) {
    // The copied count belongs in the bounds, not in the filter's name.
    if (/^(?:#|\d+(?:\([^)]*\))?)\s+uses remaining(?:\s+\((?:Tablets|implicit)\))?$/i.test(mod.text.trim())) return 'Uses remaining'
    return mod.text
  }

  function tabLabel(tab: SearchTab) {
    return (tab.id === activeTab ? currentLabel() : tab.label) || t('mk.blankTab')
  }

  function stashActive() {
    const current = tabs.find((tab) => tab.id === activeTab)
    if (current) { current.saved = captureTab(); current.label = currentLabel() }
  }

  function showTab(tab: SearchTab) {
    activeTab = tab.id
    if (tab.saved) { restoreTab(tab.saved); tab.saved = null } else newSearch()
  }

  function switchTab(id: number) {
    if (id === activeTab) return
    const next = tabs.find((tab) => tab.id === id)
    if (!next) return
    stashActive()
    showTab(next)
  }

  function addTab() {
    stashActive()
    // Past the limit the oldest tab in the background makes room.
    if (tabs.length >= MAX_TABS) {
      const oldest = tabs.find((tab) => tab.id !== activeTab)
      if (oldest) tabs = tabs.filter((tab) => tab !== oldest)
    }
    const tab: SearchTab = { id: nextTabId++, label: '', origin: '', saved: null }
    tabs = [...tabs, tab]
    showTab(tabs[tabs.length - 1])
  }

  function closeTab(id: number, event?: MouseEvent) {
    event?.stopPropagation()
    if (tabs.length === 1) { newSearch(); return }
    const index = tabs.findIndex((tab) => tab.id === id)
    tabs = tabs.filter((tab) => tab.id !== id)
    if (id === activeTab) showTab(tabs[Math.min(index, tabs.length - 1)])
  }

  // Something opened from outside gets a tab of its own, unless the open tab
  // is still empty; opening it again goes back to the tab it already has.
  function openInTab(origin: string, fill: () => void) {
    const existing = tabs.find((tab) => tab.origin === origin)
    if (existing) { switchTab(existing.id); return }
    if (canSearch || result) addTab()
    const current = tabs.find((tab) => tab.id === activeTab)
    if (current) current.origin = origin
    fill()
  }

  const itemEntries = $derived((catalog?.items ?? []).flatMap((group) => group.entries ?? []))
  const statEntries = $derived((catalog?.stats ?? []).flatMap((group) => group.entries ?? []))
  const itemSuggestions = $derived.by(() => {
    if (itemQuery.trim().length < 2) return []
    const matches = wordMatcher(itemQuery)
    return itemEntries.filter((entry) => matches(`${entry.name ?? ''} ${entry.type}`)).slice(0, 18)
  })
  const statSuggestions = $derived.by(() => {
    // "spell critical damage" finds "Critical Spell Damage Bonus".
    if (statQuery.trim().length < 2) return []
    const matches = wordMatcher(statQuery)
    const hits = statEntries.filter((entry) => matches(entry.text))
    // With a known base, the modifiers it rolls come first; ones it cannot
    // roll stay in the list, last and dimmed (the data can lag a new patch).
    // The list scrolls: a broad word ("critical") must not cut off the line
    // being looked for.
    if (rollable.size) hits.sort((a, b) => rollRank(b.id) - rollRank(a.id))
    return hits.slice(0, 80)
  })
  const statGroupTypes = [
    ['and', 'And'], ['not', 'Not'], ['if', 'If'], ['count', 'Count'],
    ['weight', 'Weighted Sum'], ['weight2', 'Weighted Sum v2'], ['skill', 'Mercenary Skill Group'],
  ] as const

  // Stats can be sorted by only while the query filters on them, as on the
  // trade site; each selected stat offers itself as a sort chip.
  const statSortOptions = $derived.by((): SortOption[] => {
    const seen = new Set<string>()
    const out: SortOption[] = []
    for (const group of statGroups) for (const key of group.choiceKeys) {
      const choice = choiceForKey(key)
      const sortKey = choice?.selected ? statSortKey(choice.mod.statId) : ''
      if (!sortKey || seen.has(sortKey)) continue
      seen.add(sortKey)
      out.push({ key: sortKey, label: shortStat(choice!.mod.text), title: choice!.mod.text })
    }
    return out
  })

  // A sort label names the stat, not this item's roll: "#% increased Armour".
  function shortStat(text: string) {
    const label = text.replace(/\n/g, ' ').replace(/\([^()]*\)/g, '').replace(/[+-]?\d+(\.\d+)?/g, '#')
    return label.length > 34 ? `${label.slice(0, 32)}…` : label
  }

  // A stat picked from a listing's affix need not be in the query (GGG sorts
  // by any stat); it keeps a chip of its own while it is the sort.
  let pickedStat = $state<SortOption | null>(null)
  const sortOptions = $derived(pickedStat && !statSortOptions.some((option) => option.key === pickedStat!.key)
    ? [...statSortOptions, pickedStat]
    : statSortOptions)

  // A new sort is a new search (GGG sorts all listings, not just the ones
  // shown). The cache still answers a sort that was run a moment ago.
  function setSort(key: string, label?: string) {
    if (searchingTab) return
    sort = nextSort(sort, key)
    if (key.startsWith('stat.') && label && !statSortOptions.some((option) => option.key === key)) {
      const text = label.replace(/\n/g, ' ')
      pickedStat = { key, label: shortStat(text.replace(/[+-]?\d+(\.\d+)?/g, '#')), title: text }
    } else if (!key.startsWith('stat.') || statSortOptions.some((option) => option.key === key)) {
      pickedStat = null
    }
    if (canSearch) search(false)
  }

  function groupNeedsMin(type: string) { return type === 'count' || type === 'weight' || type === 'weight2' }

  // ---- Modifier tiers -----------------------------------------------------------
  // The tier tables of the searched base, or of the chosen category's class.
  // Picking a tier writes its minimum into min (max stays open: "T2" means T2
  // or better); a min typed by hand shows the tier it falls in.
  let tierTables = $state<TierTable[]>([])
  let tierRequest = 0
  const tierKey = $derived.by(() => {
    const base = item?.baseType ?? ''
    const category = filters[stateKey('type_filters', 'category')]?.option ?? ''
    const itemClass = (category && classForCategory(category)) || item?.class || ''
    return base || itemClass ? JSON.stringify([base, itemClass]) : ''
  })
  $effect(() => {
    const key = tierKey
    const request = ++tierRequest
    if (!key) { tierTables = []; return }
    const [base, itemClass] = JSON.parse(key) as [string, string]
    AppService.StatTiers(base, itemClass)
      .then((tables) => { if (request === tierRequest) tierTables = tables ?? [] })
      .catch(() => { if (request === tierRequest) tierTables = [] })
  })

  // Only the rolled modifiers have tiers: not implicits, runes or pseudo sums.
  const tieredTypes = new Set(['explicit', 'fractured', 'desecrated', 'sanctum'])
  function statNumber(id: string) { return id.slice(id.indexOf('.') + 1) }

  // A unique rolls its own modifiers, not its base's: no tiers, no marking.
  const uniqueSearch = $derived(item?.rarity === 'unique' || filters[stateKey('type_filters', 'rarity')]?.option === 'unique')
  const rollable = $derived(uniqueSearch ? new Set<string>() : new Set(tierTables.map((table) => statNumber(table.stat))))

  // 1: the base rolls this modifier; 0: not a rolled modifier (implicit,
  // pseudo, rune…) or nothing known; -1: a modifier the base does not roll.
  function rollRank(id: string, alt: string[] = []): number {
    if (!rollable.size || !id || !tieredTypes.has(id.slice(0, id.indexOf('.')))) return 0
    return [id, ...alt].some((x) => rollable.has(statNumber(x))) ? 1 : -1
  }

  // Only stats added by hand are flagged: the copied item's own lines rolled
  // on it, whatever the data says.
  function cannotRoll(choice: ModChoice) {
    return !choice.mod.key.startsWith('mod-') && rollRank(choice.mod.statId, choice.mod.altStatIds ?? []) < 0
  }

  function tablesFor(choice: ModChoice): TierTable[] {
    const id = choice.mod.statId
    if (!id || uniqueSearch || !tieredTypes.has(id.slice(0, id.indexOf('.')))) return []
    const ids = new Set([id, ...(choice.mod.altStatIds ?? [])].map(statNumber))
    // Plain families first; a hybrid's tiers are smaller and listed apart.
    return tierTables.filter((table) => ids.has(statNumber(table.stat)) && table.tiers?.length)
      .sort((a, b) => Number(a.hybrid) - Number(b.hybrid) || a.affix.localeCompare(b.affix))
  }

  function tierId(table: TierTable, tier: Tier) { return `${table.stat}|${table.with ?? ''}|${tier.tier}` }

  // The tier the current min falls in: the one picked if min is still inside
  // it, else the first plain table's. '' when min is empty or fits no tier.
  function tierPick(choice: ModChoice, tables: TierTable[]): string {
    const min = choice.min
    if (min === undefined || min === null || !Number.isFinite(min)) return ''
    let first = ''
    for (const [ti, table] of tables.entries()) {
      for (const tier of table.tiers ?? []) {
        if (min < tier.min || min > tier.max) continue
        const value = `${ti}:${tier.tier}`
        if (choice.tier === tierId(table, tier)) return value
        if (!first) first = value
      }
    }
    return first
  }

  function tierLabel(tables: TierTable[], pick: string) {
    const [ti, tier] = pick.split(':').map(Number)
    return tables[ti]?.hybrid ? `T${tier}*` : `T${tier}`
  }

  function chooseTier(choice: ModChoice, tables: TierTable[], value: string) {
    if (!value) {
      choice.tier = undefined
      choice.min = undefined
    } else {
      const [ti, n] = value.split(':').map(Number)
      const table = tables[ti]
      const tier = table?.tiers?.find((row) => row.tier === n)
      if (!table || !tier) return
      choice.tier = tierId(table, tier)
      choice.min = tier.min
    }
    markDirty()
  }

  function tierGroupLabel(table: TierTable) {
    const affix = table.affix === 'prefix' ? 'Prefix' : 'Suffix'
    return table.hybrid ? `${affix} · ${t('mk.tierHybrid', table.with ?? '')}` : affix
  }

  function formatTierValue(v: number) { return Number.isInteger(v) ? String(v) : v.toFixed(1).replace(/\.0$/, '') }

  // The item's own affix is marked (●) when it came from the game.
  function tierOption(choice: ModChoice, tier: Tier) {
    const own = !!choice.mod.name && choice.mod.name === tier.name ? '● ' : ''
    return `${own}T${tier.tier}   ${formatTierValue(tier.min)}–${formatTierValue(tier.max)}   ilvl ${tier.level}`
  }

  // Rarity alone does not narrow a search; anything else the user filled does.
  const canSearch = $derived.by(() => {
    if (!item) return false
    if (item.baseType || (item.rarity === 'unique' && item.name)) return true
    if (requestGroups().length) return true
    return activeFilters().some((filter) => !(filter.group === 'type_filters' && filter.id === 'rarity'))
  })

  function newSearch() {
    item = blankItem()
    choices = []
    statGroups = [{ key: nextGroupKey++, type: 'and', choiceKeys: [], weights: {} }]
    filters = {}
    status = 'securable'
    sort = { ...defaultSort }
    pickedStat = null
    itemQuery = ''
    statQuery = ''
    saveName = ''
    saveError = ''
    showItemSuggestions = false
    showStatSuggestions = false
    result = null
    error = ''
    const current = tabs.find((tab) => tab.id === activeTab)
    if (current) current.origin = ''
  }

  function accept(snap: Snapshot, draft?: EvaluateRequest) {
    if (!snap.item) return
    const selectedItem = marketItemFromDraft(snap.item, draft)
    item = selectedItem
    sort = { ...defaultSort }
    pickedStat = null
    // A sum line is no trade stat: the market edits it as the Weighted Sum
    // group the overlay sends, with a row per stat.
    choices = choicesFor(selectedItem, false).filter((choice) => !choice.mod.weightStats?.length)
    statGroups = [{ key: nextGroupKey++, type: 'and', choiceKeys: choices.filter((choice) => choice.mod.statId).map((choice) => choice.mod.key), weights: {} }]
    itemQuery = searchLabel(selectedItem)
    seedTypeFilters(selectedItem.rarity, selectedItem.class)
    // An exceptional item is priced by its extra sockets.
    if (selectedItem.exceptional && selectedItem.runeSockets > 0) {
      filters = { ...filters, [stateKey('equipment_filters', 'rune_sockets')]: { min: selectedItem.runeSockets } }
    }
    // A gem is priced by its level, quality and sockets.
    if (isGem(selectedItem)) {
      if (selectedItem.gemLevel > 0) filters[stateKey('misc_filters', 'gem_level')] = { min: selectedItem.gemLevel }
      if (selectedItem.gemSockets > 0) filters[stateKey('misc_filters', 'gem_sockets')] = { min: selectedItem.gemSockets }
      if (selectedItem.quality > 0) filters[stateKey('type_filters', 'quality')] = { min: selectedItem.quality }
    }
    result = null
    error = ''
    if (draft?.status) {
      applyDraft(draft)
      setTimeout(() => search(false), 0)
    }
  }

  let liveSession = $state(0)

  onMount(() => {
    const offLiveReset = Events.On('live-reset', () => { liveSession++ })
    Promise.all([AppService.GetTradeCatalog(), AppService.GetMarketSnapshot(), AppService.GetOverlayDraft(), AppService.GetSavedOverlaySearches()]).then(([c, snap, draft, saved]) => {
      catalog = c
      if (saved) library = saved
      openFromOverlay(snap, draft)
    }).catch((e) => (error = String(e)))
    // The market follows the price check only when it is sent here (▣), not
    // on every Alt+E: each item sent over opens a tab of its own.
    const offQuery = Events.On('overlay-query', async (event) => {
      const snap = await AppService.GetMarketSnapshot()
      openFromOverlay(snap, event.data as EvaluateRequest)
    })
    const offLang = followAppLanguage()
    const openTrade = (event: Event) => AppService.OpenTradePage((event as CustomEvent<string>).detail)
    window.addEventListener('open-trade', openTrade)
    // The trade site's lists are fetched again while the app stays open.
    const offCatalog = Events.On('trade-catalog', () => {
      AppService.GetTradeCatalog().then((c) => (catalog = c)).catch(() => {})
    })
    return () => { offQuery(); offLang(); offLiveReset(); offCatalog(); window.removeEventListener('open-trade', openTrade) }
  })

  function openFromOverlay(snap: Snapshot, draft?: EvaluateRequest) {
    if (!snap.item) return
    const origin = 'overlay:' + JSON.stringify({ raw: snap.item.raw, draft: draft ?? null })
    openInTab(origin, () => accept(snap, draft))
  }

  // The type selects start from the item itself, so they show what is being
  // searched instead of "Any": the rarity select is the searched rarity, and the
  // category comes from the item class the game printed.
  function seedTypeFilters(rarity: string, itemClass: string) {
    const rarityKey = stateKey('type_filters', 'rarity')
    // "Gem" is not a trade rarity; gems are found by name.
    const tradeRarity = isGem({ rarity }) ? '' : rarity
    if (!filters[rarityKey]?.option) filters[rarityKey] = { ...filters[rarityKey], option: tradeRarity || undefined }
    const category = categoryFor(itemClass)
    const categoryKey = stateKey('type_filters', 'category')
    if (category && !filters[categoryKey]?.option) filters[categoryKey] = { ...filters[categoryKey], option: category }
  }

  function applyDraft(draft: EvaluateRequest) {
    if (!item) return
    status = draft.status || 'securable'
    filters = {}
    for (const filter of draft.filters ?? []) {
      filters[stateKey(filter.group, filter.id)] = { min: filter.min ?? undefined, max: filter.max ?? undefined, option: filter.option || undefined, input: filter.input || undefined }
    }
    for (const choice of choices) choice.selected = false
    const sourceGroups: SelectedStatGroup[] = draft.groups?.length
      ? draft.groups
      : [{ type: 'and', stats: draft.stats ?? [] }]
    const used = new Set<string>()
    const next: StatGroupState[] = []
    for (const source of sourceGroups) {
      const keys: string[] = []
      const weights: Record<string, number | undefined> = {}
      for (const selected of source.stats ?? []) {
        let choice = choices.find((candidate) => candidate.mod.statId === selected.id && !used.has(candidate.mod.key))
        if (!choice) {
          // A stat the item line does not name itself, such as the local or
          // global twin in a count group: it gets a row of its own.
          const stat = statEntries.find((entry) => entry.id === selected.id)
          if (!stat) continue
          choice = { selected: true, mod: { key: `draft-${selected.id}-${choices.length}`, statId: stat.id, text: stat.text, type: stat.type, affix: '', name: '', tier: 0, values: [], selected: true } }
          choices = [...choices, choice]
          // Keep working on the reactive copy the state now holds.
          choice = choices[choices.length - 1]
        }
        used.add(choice.mod.key)
        choice.selected = !selected.disabled
        choice.min = selected.min ?? undefined
        choice.max = selected.max ?? undefined
        keys.push(choice.mod.key)
        weights[choice.mod.key] = selected.weight ?? undefined
      }
      next.push({ key: nextGroupKey++, type: source.type || 'and', min: source.min ?? undefined, max: source.max ?? undefined, choiceKeys: keys, weights })
    }
    statGroups = next.length ? next : [{ key: nextGroupKey++, type: 'and', choiceKeys: [], weights: {} }]
    seedTypeFilters(draft.rarity, item.class)
    result = null
    error = ''
  }

  function chooseItem(entry: ItemEntry) {
    // A copied item's affixes belong to that item; stats picked by hand for a
    // fresh search stay when the base is chosen afterwards.
    const fromGame = !!item?.raw
    const rarityKey = stateKey('type_filters', 'rarity')
    const currentRarity = stateFor('type_filters', 'rarity').option ?? ''
    const rarity = entry.name ? 'unique' : currentRarity === 'unique' || fromGame ? '' : currentRarity
    itemQuery = entry.name || entry.type
    item = { ...blankItem(), rarity, name: entry.name ?? '', baseType: entry.type }
    if (fromGame) {
      choices = []
      statGroups = [{ key: nextGroupKey++, type: 'and', choiceKeys: [], weights: {} }]
    }
    filters = { ...filters, [rarityKey]: { option: rarity || undefined } }
    result = null
    showItemSuggestions = false
  }

  function editItemQuery(value: string) {
    itemQuery = value
    showItemSuggestions = true
    if (item) item = editMarketIdentity(item, value)
    markDirty()
  }

  // The same stat may be added again: once in an And group and once in a
  // Weighted Sum or Count group, or twice in one group for an item that rolls
  // it twice (Mageblood's "Legacy of Silver"). Each addition is its own row.
  function addStat(stat: StatEntry, groupKey: number) {
    if (!item || !statGroups.some((group) => group.key === groupKey)) return
    const choice: ModChoice = { selected: true, mod: { key: `manual-${stat.id}-${choices.length}`, statId: stat.id, text: stat.text, type: stat.type, affix: '', name: '', tier: 0, values: [], selected: true } }
    choices = [...choices, choice]
    statGroups = statGroups.map((group) => group.key === groupKey ? { ...group, choiceKeys: [...group.choiceKeys, choice.mod.key] } : group)
    statQuery = ''
    showStatSuggestions = false
    markDirty()
  }

  function choiceForKey(key: string) { return choices.find((choice) => choice.mod.key === key) }

  function focusStatGroup(groupKey: number) {
    if (statTargetGroup !== groupKey) statQuery = ''
    statTargetGroup = groupKey
    showStatSuggestions = true
  }

  function setWeight(groupKey: number, choiceKey: string, raw: string) {
    const value = raw === '' ? undefined : Number(raw)
    statGroups = statGroups.map((group) => group.key === groupKey
      ? { ...group, weights: { ...group.weights, [choiceKey]: Number.isFinite(value) ? value : undefined } }
      : group)
    markDirty()
  }

  function addStatGroup() {
    statGroups = [...statGroups, { key: nextGroupKey++, type: 'and', choiceKeys: [], weights: {} }]
    markDirty()
  }

  function removeStatGroup(key: number) {
    if (statGroups.length === 1) return
    if (statTargetGroup === key) { statTargetGroup = null; statQuery = ''; showStatSuggestions = false }
    statGroups = statGroups.filter((group) => group.key !== key)
    markDirty()
  }

  function removeChoice(groupKey: number, choiceKey: string) {
    statGroups = statGroups.map((group) => group.key === groupKey ? { ...group, choiceKeys: group.choiceKeys.filter((key) => key !== choiceKey) } : group)
    if (!statGroups.some((group) => group.choiceKeys.includes(choiceKey))) {
      const choice = choiceForKey(choiceKey)
      if (choice) choice.selected = false
    }
    markDirty()
  }

  function markDirty() {
    result = null
    error = ''
  }

  function stateKey(group: string, id: string) { return `${group}.${id}` }
  function stateFor(group: string, id: string): FilterState {
    return filters[stateKey(group, id)] ?? {}
  }

  function setNumber(group: string, id: string, field: 'min' | 'max', raw: string) {
    const value = raw === '' ? undefined : Number(raw)
    const key = stateKey(group, id)
    filters = {
      ...filters,
      [key]: { ...filters[key], [field]: Number.isFinite(value) ? value : undefined },
    }
    markDirty()
  }

  function setOption(group: string, id: string, value: string) {
    const key = stateKey(group, id)
    filters = { ...filters, [key]: { ...filters[key], option: value || undefined } }
    markDirty()
  }

  function setInput(group: string, id: string, value: string) {
    const key = stateKey(group, id)
    filters = { ...filters, [key]: { ...filters[key], input: value.trim() ? value : undefined } }
    markDirty()
  }

  function activeFilters(): SelectedFilter[] {
    const out: SelectedFilter[] = []
    for (const [key, value] of Object.entries(filters)) {
      const dot = key.indexOf('.')
      if (dot < 0) continue
      const input = value.input?.trim()
      if (value.min === undefined && value.max === undefined && !value.option && !input) continue
      out.push({ group: key.slice(0, dot), id: key.slice(dot + 1), min: value.min, max: value.max, option: value.option, input })
    }
    return out
  }

  async function search(refresh = true) {
    if (searchingTab) return
    if (!canSearch) { error = t('mk.pickSomething'); return }
    const tabId = activeTab
    searchingTab = tabId
    error = ''
    const request = currentRequest()
    searched = searchedStats(request)
    let found: Evaluation | null = null
    let failed = ''
    try { found = await AppService.EvaluateOverlay({ ...request, sort: sort.key, sortDir: sort.dir }, refresh) }
    catch (e) { failed = String(e).replace(/^RuntimeError:\s*/i, '') }
    finally { searchingTab = 0 }
    if (activeTab === tabId) { result = found; error = failed; return }
    // The user moved to another tab meanwhile: the answer goes to its own.
    const tab = tabs.find((candidate) => candidate.id === tabId)
    if (tab?.saved) { tab.saved.result = found; tab.saved.error = failed }
  }

  function currentRequest() {
    return buildRequest(item!, choices, status, activeFilters(), requestGroups(), { ...allOn, rarity: stateFor('type_filters', 'rarity').option ?? '' })
  }

  const regexCatalogue = $derived((catalog?.stats ?? []).flatMap((group) => (group.entries ?? []).map((stat) => stat.text)))
  const regexFilters = $derived(activeFilters().map((filter) => ({
    ...filter, min: filter.min ?? undefined, max: filter.max ?? undefined,
    option: filter.option ?? undefined, input: filter.input ?? undefined,
    label: catalog?.filters?.find((group) => group.id === filter.group)?.filters?.find((entry) => entry.id === filter.id)?.text ?? filter.id,
  })))
  const regexInput = $derived({
    // Read nested fields here so edits invalidate the input even when the
    // choices array itself is unchanged. The generator receives plain values.
    choices: choices.map((choice) => ({
      selected: choice.selected, min: choice.min, max: choice.max,
      mod: { key: choice.mod.key, statId: choice.mod.statId, text: choice.mod.text, type: choice.mod.type },
    })),
    groups: statGroups.map((group) => ({ type: group.type, choiceKeys: [...group.choiceKeys] })),
    filters: regexFilters, catalogue: regexCatalogue,
    baseType: item?.baseType, name: item?.rarity === 'unique' ? item.name : undefined,
  })
  const regexAll = $derived(buildMarketRegex({ ...regexInput, mode: 'all' }))
  const regexAny = $derived(buildMarketRegex({ ...regexInput, mode: 'any' }))

  // Every change to the saved list comes back as the whole library.
  async function libraryCall(call: Promise<SearchLibrary>): Promise<boolean> {
    saveError = ''
    try { library = (await call) ?? library; return true }
    catch (e) { saveError = String(e).replace(/^RuntimeError:\s*/i, ''); return false }
  }

  // The saved search this tab was opened from (or last saved as): Save writes
  // over it, "Save as new" adds another next to it.
  const linkedSaved = $derived.by(() => {
    const origin = tabs.find((tab) => tab.id === activeTab)?.origin ?? ''
    return origin.startsWith('saved:') ? searches.find((saved) => saved.id === origin.slice(6)) ?? null : null
  })

  // A new save never takes a name already in the list: the fourth "Abyss
  // Tablet" is saved as "Abyss Tablet 4".
  function freeName(name: string) {
    const taken = new Set(searches.map((saved) => saved.name.toLowerCase()))
    if (!taken.has(name.toLowerCase())) return name
    let n = 2
    while (taken.has(`${name} ${n}`.toLowerCase())) n++
    return `${name} ${n}`
  }

  async function saveCurrent(asNew = false) {
    if (!item || !canSearch) return
    const tab = tabs.find((candidate) => candidate.id === activeTab)
    const linked = linkedSaved
    const typed = saveName.trim()
    if (linked && !asNew) {
      const name = typed || linked.name
      if (await libraryCall(AppService.UpdateOverlaySearch(linked.id, name, currentRequest())) && activeTab === tab?.id) saveName = name
      return
    }
    const name = freeName(typed || searchLabel(item) || t('mk.searchFallback'))
    const before = new Set(searches.map((saved) => saved.id))
    if (!(await libraryCall(AppService.SaveOverlaySearch(name, linked?.folder ?? '', currentRequest())))) return
    // The tab is now that save: its next Save updates it.
    const added = searches.find((saved) => !before.has(saved.id))
    if (added && tab) tab.origin = 'saved:' + added.id
    if (activeTab === tab?.id) saveName = added?.name ?? ''
  }

  function deleteSaved(id: string, event: MouseEvent) {
    event.stopPropagation()
    libraryCall(AppService.DeleteOverlaySearch(id))
  }

  const folders = $derived(library.folders ?? [])
  const searches = $derived(library.searches ?? [])
  const topLevel = $derived(searches.filter((saved) => !saved.folder))
  function inFolder(id: string) { return searches.filter((saved) => saved.folder === id) }

  // Folders open or closed, remembered on this machine only.
  // ---- Collapsible filter sections --------------------------------------------
  // Stat and type filters start open; the long lists (equipment,
  // requirements, endgame…) start closed unless something in them is set. A
  // section the player opened or closed stays that way (per browser profile).
  const groupOpenKey = 'mrw.market.openGroups'
  let groupOpen = $state<Record<string, boolean>>(readGroupOpen())
  function readGroupOpen(): Record<string, boolean> {
    try { return JSON.parse(localStorage.getItem(groupOpenKey) ?? '{}') ?? {} } catch { return {} }
  }
  function activeCount(groupId: string): number {
    if (groupId === 'stats') {
      return statGroups.reduce((n, group) => n + group.choiceKeys.filter((key) => choiceForKey(key)?.selected).length, 0)
    }
    let n = Object.entries(filters).filter(([key, v]) => key.startsWith(groupId + '.') &&
      (v.min !== undefined || v.max !== undefined || !!v.option || !!v.input)).length
    if (groupId === 'trade_filters' && status !== 'securable') n++
    return n
  }
  // Every chosen filter across the groups, shown on the filters button so a
  // hidden panel still says that the search is narrowed.
  const activeFilterTotal = $derived(activeCount('stats') +
    Object.values(filters).filter((v) => v.min !== undefined || v.max !== undefined || !!v.option || !!v.input).length +
    (status !== 'securable' ? 1 : 0))
  function isOpen(groupId: string) {
    return groupOpen[groupId] ?? (groupId === 'stats' || groupId === 'type_filters' || activeCount(groupId) > 0)
  }
  function toggleGroup(groupId: string) {
    groupOpen = { ...groupOpen, [groupId]: !isOpen(groupId) }
    try { localStorage.setItem(groupOpenKey, JSON.stringify(groupOpen)) } catch { /* not kept */ }
  }

  const closedKey = 'mrw.market.closedFolders'
  let closedFolders = $state<Record<string, boolean>>(readClosed())
  function readClosed(): Record<string, boolean> {
    try { return JSON.parse(localStorage.getItem(closedKey) ?? '{}') ?? {} } catch { return {} }
  }
  function toggleFolder(id: string) {
    closedFolders = { ...closedFolders, [id]: !closedFolders[id] }
    try { localStorage.setItem(closedKey, JSON.stringify(closedFolders)) } catch { /* not kept */ }
  }

  let newFolderName = $state<string | null>(null)
  let renamingFolder = $state('')
  let renameValue = $state('')
  let confirmFolder = $state('')

  async function createFolder() {
    const name = (newFolderName ?? '').trim()
    if (!name) { newFolderName = null; return }
    if (await libraryCall(AppService.CreateSearchFolder(name))) newFolderName = null
  }

  function startRename(id: string, name: string) { renamingFolder = id; renameValue = name }

  async function commitRename() {
    const id = renamingFolder
    renamingFolder = ''
    if (id && renameValue.trim()) await libraryCall(AppService.RenameSearchFolder(id, renameValue))
  }

  // Saves of one item all start under its name; renaming tells them apart.
  let renamingSearch = $state('')
  function startSearchRename(saved: SavedSearch, event: MouseEvent) {
    event.stopPropagation()
    renamingSearch = saved.id
    renameValue = saved.name
  }

  async function commitSearchRename() {
    const id = renamingSearch
    renamingSearch = ''
    const name = renameValue.trim()
    if (!id || !name || searches.find((saved) => saved.id === id)?.name === name) return
    if (await libraryCall(AppService.RenameOverlaySearch(id, name)) && tabs.find((tab) => tab.id === activeTab)?.origin === 'saved:' + id) saveName = name
  }

  function deleteFolder(id: string) {
    if (confirmFolder !== id) { confirmFolder = id; return }
    confirmFolder = ''
    libraryCall(AppService.DeleteSearchFolder(id))
  }

  // Dragging a search onto a folder (or onto the loose list) moves it.
  let draggedSearch = $state('')
  let dropTarget = $state<string | null>(null)
  function dragOver(event: DragEvent, folder: string) {
    if (!draggedSearch) return
    event.preventDefault()
    dropTarget = folder
  }
  function drop(event: DragEvent, folder: string) {
    event.preventDefault()
    const id = draggedSearch
    draggedSearch = ''
    dropTarget = null
    const saved = searches.find((candidate) => candidate.id === id)
    if (saved && (saved.folder ?? '') !== folder) libraryCall(AppService.MoveOverlaySearch(id, folder))
  }

  function loadSaved(saved: SavedSearch) {
    mode = 'search'
    openInTab('saved:' + saved.id, () => fillSaved(saved))
  }

  function fillSaved(saved: SavedSearch) {
    const query = saved.query
    const selected = (query.groups?.length ? query.groups.flatMap((group) => group.stats ?? []) : query.stats ?? [])
    item = {
      raw: '', class: '', rarity: query.rarity, name: query.name, baseType: query.baseType,
      itemLevel: 0, requiredLevel: 0, quality: 0, runeSockets: 0, gemLevel: 0, gemSockets: 0, gemCorruption: 0, exceptional: false, stackSize: 0,
      unidentified: query.filters?.some((filter) => filter.group === 'misc_filters' && filter.id === 'identified' && filter.option === 'false') ?? false,
      fractured: query.filters?.some((filter) => filter.group === 'misc_filters' && filter.id === 'fractured_item' && filter.option === 'true') ?? false,
      corrupted: query.filters?.some((filter) => filter.group === 'misc_filters' && filter.id === 'corrupted' && filter.option === 'true') ?? false,
      twiceCorrupted: query.filters?.some((filter) => filter.group === 'misc_filters' && filter.id === 'twice_corrupted' && filter.option === 'true') ?? false,
      sanctified: query.filters?.some((filter) => filter.group === 'misc_filters' && filter.id === 'sanctified' && filter.option === 'true') ?? false,
      mirrored: query.filters?.some((filter) => filter.group === 'misc_filters' && filter.id === 'mirrored' && filter.option === 'true') ?? false,
      properties: [],
      mods: selected.map((stat, index) => {
        const catalogStat = statEntries.find((entry) => entry.id === stat.id)
        return {
          key: `saved-${index}-${stat.id}`, statId: stat.id,
          text: catalogStat?.text ?? stat.id, type: catalogStat?.type ?? 'explicit',
          affix: '', name: '', tier: 0, values: [], selected: true,
        }
      }),
    }
    choices = choicesFor(item, false)
    statGroups = [{ key: nextGroupKey++, type: 'and', choiceKeys: choices.map((choice) => choice.mod.key), weights: {} }]
    itemQuery = searchLabel(query)
    applyDraft(query)
    saveName = saved.name
  }

  // "Filter by item stats" on a listing, as on the trade site: a new tab
  // searching that base (or unique) with the listing's affixes, each from its
  // roll (Broad, 90%). Socketed runes start unselected: they are not the item.
  function filterByListing(row: EvaluatedListing) {
    const listed = row.item
    const rarity = (listed.rarity ?? '').toLowerCase()
    const mods: ItemMod[] = []
    for (const mod of listed.mods ?? []) {
      if (!mod.statId) continue
      const values = (mod.description.match(/[+-]?\d+(?:\.\d+)?/g) ?? []).map(Number)
      // GGG names a "reduced" line by its "increased" stat: the roll is then
      // searched as a negative maximum, the way the price check does it.
      const catalogText = statEntries.find((entry) => entry.id === mod.statId)?.text ?? ''
      const negated = /\b(reduced|less)\b/i.test(mod.description) && /\b(increased|more)\b/i.test(catalogText)
      const signed = negated ? values.map((v) => -Math.abs(v)) : values
      // Two affixes of one stat (a hybrid's 41% and a plain 74% increased
      // Energy Shield) are listed apart but searched as their sum. Option
      // stats (Mageblood's Legacies) stay apart: each one counts.
      const twin = !mod.statId.includes('|') && signed.length === 1
        ? mods.find((other) => other.statId === mod.statId && other.values?.length === 1)
        : undefined
      if (twin) {
        const sum = (twin.values?.[0] ?? 0) + signed[0]
        twin.values = [sum]
        twin.text = catalogText ? catalogText.replace('#', String(Math.abs(sum))) : twin.text
        continue
      }
      mods.push({
        key: `listing-${mods.length}-${mod.statId}`, statId: mod.statId, text: mod.description, type: mod.type,
        affix: '', name: mod.name ?? '', tier: 0, values: signed, negated, selected: mod.type !== 'rune',
      })
    }
    const next: Item = {
      ...blankItem(), rarity, name: rarity === 'unique' ? listed.name : '', baseType: listed.baseType,
      itemLevel: listed.itemLevel, quality: listed.quality, runeSockets: listed.sockets, gemLevel: listed.gemLevel, gemSockets: listed.gemSockets,
      unidentified: listed.unidentified, fractured: listed.fractured, corrupted: listed.corrupted, twiceCorrupted: listed.twiceCorrupted,
      mirrored: listed.mirrored, sanctified: listed.sanctified, mods,
    }
    openInTab('listing:' + row.id, () => {
      // openInTab keeps the open tab when it is still empty: start it clean.
      newSearch()
      const current = tabs.find((tab) => tab.id === activeTab)
      if (current) current.origin = 'listing:' + row.id
      item = next
      // A whole-number roll stays whole: 90% of 41 is searched as 36, not
      // 36.9. A decimal roll (1.5% crit) keeps one decimal.
      choices = choicesFor(next, true).map((choice) => {
        const step = (choice.mod.values ?? []).every(Number.isInteger) ? 1 : 10
        return {
          ...choice,
          min: choice.min === undefined ? undefined : Math.floor(choice.min * step) / step,
          max: choice.max === undefined ? undefined : Math.ceil(choice.max * step) / step,
        }
      })
      statGroups = [{ key: nextGroupKey++, type: 'and', choiceKeys: choices.map((choice) => choice.mod.key), weights: {} }]
      itemQuery = searchLabel(next)
      seedTypeFilters(rarity, '')
      if (isGem(next)) {
        if (next.gemLevel > 0) filters[stateKey('misc_filters', 'gem_level')] = { min: next.gemLevel }
        if (next.gemSockets > 0) filters[stateKey('misc_filters', 'gem_sockets')] = { min: next.gemSockets }
        if (next.quality > 0) filters[stateKey('type_filters', 'quality')] = { min: next.quality }
      }
    })
    mode = 'search'
  }

  function requestGroups(): SelectedStatGroup[] {
    return statGroups.map((group) => ({
      type: group.type,
      min: finiteOrUndefined(group.min),
      max: finiteOrUndefined(group.max),
      stats: group.choiceKeys.map(choiceForKey).filter((choice): choice is ModChoice => !!choice && choice.selected && !!choice.mod.statId).map((choice): SelectedStat => ({
        id: choice.mod.statId,
        min: group.type === 'weight' || group.type === 'weight2' ? undefined : choice.min,
        max: group.type === 'weight' || group.type === 'weight2' ? undefined : choice.max,
        weight: group.type === 'weight' || group.type === 'weight2' ? group.weights[choice.mod.key] ?? 1 : undefined,
      })),
    })).filter((group) => group.stats.length > 0)
  }

  function filterOptions(filter: TradeFilter) { return filter.option?.options ?? [] }

  // An emptied number box binds null; the query must not carry it.
  function finiteOrUndefined(value: number | null | undefined) { return typeof value === 'number' && Number.isFinite(value) ? value : undefined }
</script>

{#snippet savedRow(saved: SavedSearch)}
  <div class="saved-row" class:dragging={draggedSearch === saved.id} role="listitem" draggable={renamingSearch !== saved.id} ondragstart={(event) => { draggedSearch = saved.id; event.dataTransfer?.setData('text/plain', saved.id) }} ondragend={() => { draggedSearch = ''; dropTarget = null }}>
    {#if renamingSearch === saved.id}
      <!-- svelte-ignore a11y_autofocus -->
      <input class="folder-input saved-input" bind:value={renameValue} autofocus onfocus={(event) => event.currentTarget.select()} onkeydown={(event) => { if (event.key === 'Enter') commitSearchRename(); if (event.key === 'Escape') renamingSearch = '' }} onblur={commitSearchRename} />
    {:else}
      <button class="saved-load" onclick={() => loadSaved(saved)} ondblclick={(event) => startSearchRename(saved, event)}><span>♥</span><b>{saved.name}</b><i>{saved.query.name || saved.query.baseType}</i></button>
      <button class="saved-rename" title={t('mk.renameSaved')} onclick={(event) => startSearchRename(saved, event)}>✎</button>
    {/if}
    <button class="saved-delete" title={t('mk.deleteSaved')} onclick={(event) => deleteSaved(saved.id, event)}>×</button>
  </div>
{/snippet}

<main class="market-shell">
  <header>
    <img class="mark" src="/emblem.png" alt="" /><strong>OpenPoE2 Overlay KR · Market</strong>
    <span class="league">{currentLabel() || t('mk.advancedSearch')}</span>
    <QuotaBadge />
    <button title={t('window.close')} onclick={() => AppService.HideMarket()}>×</button>
  </header>
  <div class="workspace" class:no-advanced={!showAdvanced || mode === 'live'} class:saved-collapsed={savedCollapsed}>
    <aside class="saved-pane" class:collapsed={savedCollapsed}>
      <button class="saved-toggle" title={savedCollapsed ? t('mk.openSaved') : t('mk.closeSaved')} onclick={() => (savedCollapsed = !savedCollapsed)}>{savedCollapsed ? '›' : '‹'}</button>
      {#if !savedCollapsed}
        <div class="saved-title"><strong>{t('mk.explorer')}</strong></div>
        <div class="save-box">
          <input bind:value={saveName} placeholder={currentLabel() || t('mk.searchName')} />
          {#if linkedSaved}
            <div class="save-actions">
              <button disabled={!canSearch} title={t('mk.updateSavedTitle', linkedSaved.name)} onclick={() => saveCurrent()}>{t('mk.updateSaved')}</button>
              <button disabled={!canSearch} onclick={() => saveCurrent(true)}>{t('mk.saveAsNew')}</button>
            </div>
          {:else}
            <button disabled={!canSearch} onclick={() => saveCurrent()}>{t('mk.save')}</button>
          {/if}
        </div>
        {#if saveError}<p class="save-error">{saveError}</p>{/if}
        <div class="saved-list">
          {#each folders as folder (folder.id)}
            <div class="folder" class:drop={dropTarget === folder.id} role="group" ondragover={(event) => dragOver(event, folder.id)} ondragleave={() => dropTarget === folder.id && (dropTarget = null)} ondrop={(event) => drop(event, folder.id)}>
              <div class="folder-head">
                {#if renamingFolder === folder.id}
                  <!-- svelte-ignore a11y_autofocus -->
                  <input class="folder-input" bind:value={renameValue} autofocus onkeydown={(event) => { if (event.key === 'Enter') commitRename(); if (event.key === 'Escape') renamingFolder = '' }} onblur={commitRename} />
                {:else}
                  <button class="folder-toggle" onclick={() => toggleFolder(folder.id)} ondblclick={() => startRename(folder.id, folder.name)}>
                    <em>{closedFolders[folder.id] ? '▸' : '▾'}</em><b>{folder.name}</b><small>{inFolder(folder.id).length}</small>
                  </button>
                  <button class="folder-action" title={t('mk.renameFolder')} onclick={() => startRename(folder.id, folder.name)}>✎</button>
                  <button class="folder-action" class:confirm={confirmFolder === folder.id} title={confirmFolder === folder.id ? t('mk.confirmDelete') : t('mk.deleteFolder')} onclick={() => deleteFolder(folder.id)} onblur={() => confirmFolder === folder.id && (confirmFolder = '')}>{confirmFolder === folder.id ? '?' : '×'}</button>
                {/if}
              </div>
              {#if !closedFolders[folder.id]}
                <div class="folder-body">
                  {#each inFolder(folder.id) as saved (saved.id)}
                    {@render savedRow(saved)}
                  {:else}
                    <p>{t('mk.emptyFolder')}</p>
                  {/each}
                </div>
              {/if}
            </div>
          {/each}
          {#if newFolderName !== null}
            <!-- svelte-ignore a11y_autofocus -->
            <input class="folder-input new" bind:value={newFolderName} placeholder={t('mk.folderName')} autofocus onkeydown={(event) => { if (event.key === 'Enter') createFolder(); if (event.key === 'Escape') newFolderName = null }} onblur={createFolder} />
          {:else}
            <button class="new-folder" onclick={() => (newFolderName = '')}>{t('mk.newFolder')}</button>
          {/if}
          <div class="loose" class:drop={dropTarget === ''} role="group" ondragover={(event) => dragOver(event, '')} ondragleave={() => dropTarget === '' && (dropTarget = null)} ondrop={(event) => drop(event, '')}>
            <small>{folders.length ? t('mk.noFolder') : t('mk.saved')}</small>
            {#each topLevel as saved (saved.id)}
              {@render savedRow(saved)}
            {:else}
              {#if !searches.length}<p>{t('mk.noSaved')}</p>{/if}
            {/each}
            {#if folders.length && searches.length}<p class="hint">{t('mk.dragHint')}</p>{/if}
          </div>
        </div>
      {/if}
    </aside>
    {#snippet modeTabs()}
      <div class="tabs"><button class:on={mode === 'search'} onclick={() => (mode = 'search')}>{t('mk.tab.search')}</button><button disabled>{t('mk.tab.exchange')}</button><button class:on={mode === 'live'} onclick={() => (mode = 'live')}>{t('mk.tab.live')}</button></div>
    {/snippet}
    {#if mode === 'live'}
      <section class="live-pane">
        {@render modeTabs()}
        {#key liveSession}
          <LiveSearch {library} />
        {/key}
      </section>
    {:else}
    <section class="search-pane">
      {@render modeTabs()}
      <div class="search-tabs">
        {#each tabs as tab (tab.id)}
          <div class="search-tab" class:on={tab.id === activeTab} class:busy={searchingTab === tab.id}>
            <button class="search-tab-pick" title={tabLabel(tab)} onclick={() => switchTab(tab.id)}>{tabLabel(tab)}</button>
            <button class="search-tab-close" title={t('mk.closeTab')} onclick={(event) => closeTab(tab.id, event)}>×</button>
          </div>
        {/each}
        <button class="search-tab-add" title={t('mk.newTab')} onclick={addTab}>＋</button>
      </div>
      <button class="new-search" title={t('mk.newSearchTitle')} onclick={newSearch}>{t('mk.newSearch')}</button>
      <div class="item-search">
        <input value={itemQuery} onfocus={() => (showItemSuggestions = true)} onblur={() => (showItemSuggestions = false)} onkeydown={(event) => { if (event.key === 'Escape') showItemSuggestions = false }} oninput={(event) => editItemQuery(event.currentTarget.value)} placeholder={t('mk.searchItems')} spellcheck="false" />
        <button disabled={!canSearch || !!searchingTab} onclick={() => search(true)}>{loading ? '…' : '⌕'}</button>
        {#if showItemSuggestions && itemSuggestions.length}
          <!-- mousedown keeps the focus in the field (a click on the list or
               its scrollbar must not close it); leaving the field closes it. -->
          <div class="suggestions" role="presentation" onmousedown={(event) => event.preventDefault()}>
            {#each itemSuggestions as entry}<button onclick={() => chooseItem(entry)}><b>{entry.name || entry.type}</b>{#if entry.name}<span>{entry.type}</span>{/if}</button>{/each}
          </div>
        {/if}
      </div>
      <div class="search-actions">
        <button class="search-button" disabled={!canSearch || !!searchingTab} onclick={() => search(true)}>{loading ? t('ov.searching') : t('ov.search')}</button>
        <button class="filters-toggle" class:on={showAdvanced} title={t('mk.toggleFilters')} aria-pressed={showAdvanced} onclick={() => (showAdvanced = !showAdvanced)}>⌁ {t('mk.filters')}{#if activeFilterTotal}<small>{activeFilterTotal}</small>{/if}</button>
        <MarketRegexCopy all={regexAll} any={regexAny} />
      </div>
      <TradeResults {result} {loading} {error} {searched} expanded {sort} {sortOptions} onsort={setSort} onfilter={filterByListing} />
    </section>

    {#if showAdvanced}
      <aside class="advanced">
        <div class="advanced-title"><strong>⌁ {t('mk.advancedFilters')}</strong><button onclick={() => (showAdvanced = false)}>×</button></div>
        <div class="advanced-scroll">
          {#snippet groupHead(id: string, title: string)}
            {@const n = activeCount(id)}
            <h2><button type="button" class="group-toggle" aria-expanded={isOpen(id)} onclick={() => toggleGroup(id)}><em>{isOpen(id) ? '▾' : '▸'}</em><span>{title}</span>{#if n}<small>{t('mk.selectedN', n)}</small>{/if}</button></h2>
          {/snippet}
          <!-- Long option lists (item category, …) can be typed into like the
               affix search; short ones stay native selects. -->
          {#snippet optionPicker(groupId: string, filter: TradeFilter)}
            {@const options = filterOptions(filter)}
            {#if options.length > 8}
              <SearchSelect options={options.map((option) => ({ id: option.id, text: option.text ?? '' }))} value={stateFor(groupId, filter.id).option ?? ''} onchange={(value) => setOption(groupId, filter.id, value)} label={filter.text ?? ''} />
            {:else}
              <select value={stateFor(groupId, filter.id).option ?? ''} onchange={(e) => setOption(groupId, filter.id, e.currentTarget.value)}>
                {#each options as option}<option value={option.id ?? ''}>{option.text}</option>{/each}
              </select>
            {/if}
          {/snippet}
          <section class="filter-group" class:closed={!isOpen('stats')}>
            {@render groupHead('stats', t('mk.statFilters'))}
            {#if isOpen('stats')}
            {#each statGroups as statGroup (statGroup.key)}
              <div class="stat-group">
                <div class="stat-group-head">
                  <select bind:value={statGroup.type} onchange={markDirty}>
                    {#each statGroupTypes as option}<option value={option[0]}>{option[1]}</option>{/each}
                  </select>
                  {#if groupNeedsMin(statGroup.type)}<span class="group-range"><input type="number" bind:value={statGroup.min} oninput={markDirty} placeholder="min" title={statGroup.type === 'count' ? t('mk.countMin') : t('mk.sumMin')} /><input type="number" bind:value={statGroup.max} oninput={markDirty} placeholder="max" title={statGroup.type === 'count' ? t('mk.countMax') : t('mk.sumMax')} /></span>{:else}<span></span>{/if}
                  <span>{t('mk.filterN', statGroups.indexOf(statGroup) + 1)}</span>
                  <button disabled={statGroups.length === 1} title={t('mk.deleteGroup')} onclick={() => removeStatGroup(statGroup.key)}>×</button>
                </div>
                {#each statGroup.choiceKeys as choiceKey (choiceKey)}
                  {@const choice = choiceForKey(choiceKey)}
                  {#if choice}
                    <div class="stat-choice" class:off={!choice.selected} class:cannot={cannotRoll(choice)}>
                      <label><input type="checkbox" bind:checked={choice.selected} onchange={markDirty} /><i></i><span>{statLabel(choice.mod)}</span></label>
                      {#if statGroup.type === 'weight' || statGroup.type === 'weight2'}
                        <span></span>
                        <span class="weight"><input type="number" value={statGroup.weights[choiceKey] ?? 1} oninput={(event) => setWeight(statGroup.key, choiceKey, event.currentTarget.value)} placeholder="weight" /></span>
                      {:else}
                        {@const tables = tablesFor(choice)}
                        {#if tables.length}
                          {@const pick = tierPick(choice, tables)}
                          <span class="tier-pick" class:set={!!pick} title={t('mk.tierTitle')}>
                            <b>{pick ? tierLabel(tables, pick) : t('mk.tier')}</b><i>▾</i>
                            <select value={pick} onchange={(event) => chooseTier(choice, tables, event.currentTarget.value)}>
                              <option value="">{t('mk.tierNone')}</option>
                              {#each tables as table, ti}
                                <optgroup label={tierGroupLabel(table)}>
                                  {#each table.tiers ?? [] as tier}<option value={`${ti}:${tier.tier}`}>{tierOption(choice, tier)}</option>{/each}
                                </optgroup>
                              {/each}
                            </select>
                          </span>
                        {:else if cannotRoll(choice)}
                          <span class="tier-miss" title={t('mk.notOnBase')}>⚠</span>
                        {:else}
                          <span></span>
                        {/if}
                        <span class="minmax"><input type="number" bind:value={choice.min} oninput={markDirty} placeholder="min" /><input type="number" bind:value={choice.max} oninput={markDirty} placeholder="max" /></span>
                      {/if}
                      <button class="stat-sort" class:on={sort.key === statSortKey(choice.mod.statId)} disabled={!choice.selected || !choice.mod.statId || !!searchingTab} title={t('mk.sortByStat')} onclick={() => setSort(statSortKey(choice.mod.statId))}>{sort.key === statSortKey(choice.mod.statId) ? (sort.dir === 'asc' ? '▲' : '▼') : '⇅'}</button>
                      <button title={t('mk.removeAffix')} onclick={() => removeChoice(statGroup.key, choiceKey)}>×</button>
                    </div>
                  {/if}
                {/each}
                <div class="stat-add">
                  <input value={statTargetGroup === statGroup.key ? statQuery : ''} onfocus={() => focusStatGroup(statGroup.key)} onblur={() => (showStatSuggestions = false)} onkeydown={(event) => { if (event.key === 'Escape') showStatSuggestions = false }} oninput={(event) => { focusStatGroup(statGroup.key); statQuery = event.currentTarget.value }} placeholder={t('mk.addStat')} aria-label={`${t('mk.filterN', statGroups.indexOf(statGroup) + 1)}: ${t('mk.addStat')}`} spellcheck="false" />
                  {#if statTargetGroup === statGroup.key && showStatSuggestions && statSuggestions.length}
                    <div class="stat-suggestions" role="presentation" onmousedown={(event) => event.preventDefault()}>
                      {#each statSuggestions as stat}<button class:unlikely={rollRank(stat.id) < 0} title={rollRank(stat.id) < 0 ? t('mk.notOnBaseHint') : undefined} onclick={() => addStat(stat, statGroup.key)}><small>{stat.type}</small><span>{stat.text}</span></button>{/each}
                    </div>
                  {/if}
                </div>
              </div>
            {/each}
            <button class="add-group" onclick={addStatGroup}>{t('mk.addGroup')}</button>
            {/if}
          </section>
          {#each catalog?.filters ?? [] as group (group.id)}
            {#if group.id !== 'status_filters'}
              <section class="filter-group" class:closed={!isOpen(group.id)}>
                {@render groupHead(group.id, group.title)}
                {#if isOpen(group.id)}
                {#if group.id === 'trade_filters'}
                  <label class="status-line"><span>{t('mk.searchStatus')}</span><select bind:value={status} onchange={markDirty}><option value="securable">{t('ov.status.securable')}</option><option value="available">{t('ov.status.available')}</option><option value="onlineleague">{t('ov.status.online')}</option><option value="any">{t('ov.any')}</option></select></label>
                {/if}
                {#each group.filters ?? [] as filter (filter.id)}
                  <label class="filter-row">
                    <span>{filter.text}</span>
                    {#if filter.minMax}
                      <span class="filter-controls">
                        {#if filterOptions(filter).length}
                          {@render optionPicker(group.id, filter)}
                        {/if}
                        <span class="minmax"><input type="number" value={stateFor(group.id, filter.id).min ?? ''} oninput={(e) => setNumber(group.id, filter.id, 'min', e.currentTarget.value)} placeholder="min" /><input type="number" value={stateFor(group.id, filter.id).max ?? ''} oninput={(e) => setNumber(group.id, filter.id, 'max', e.currentTarget.value)} placeholder="max" /></span>
                      </span>
                    {:else if filterOptions(filter).length}
                      {@render optionPicker(group.id, filter)}
                    {:else}
                      <input value={stateFor(group.id, filter.id).input ?? ''} oninput={(e) => setInput(group.id, filter.id, e.currentTarget.value)} placeholder={filter.input?.placeholder || '…'} spellcheck="false" />
                    {/if}
                  </label>
                {/each}
                {/if}
              </section>
            {/if}
          {/each}
        </div>
      </aside>
    {/if}
    {/if}
  </div>
</main>

<style>
  .search-actions{display:flex;gap:5px;position:sticky;bottom:0;margin-top:7px;z-index:25}
  .search-actions .search-button{position:static;margin-top:0;flex:1;min-width:0}
  .filters-toggle{display:flex;align-items:center;gap:5px;padding:0 10px;border:1px solid var(--ui-line-strong,#8c7b50);background:var(--ui-surface,#171917);color:var(--gold-bright);font-family:var(--serif);font-size:10px;font-weight:700;white-space:nowrap}
  .filters-toggle:hover,.filters-toggle.on{background:var(--ui-hover,#25261f)}
  .filters-toggle small{min-width:16px;padding:0 4px;border-radius:8px;background:var(--gold-bright);color:var(--ui-bg,#101210);font-family:var(--sans,inherit);font-size:10px;line-height:16px;text-align:center}
  .market-shell{height:100%;display:flex;flex-direction:column;border:1px solid var(--line-strong);background:var(--grain),var(--ui-bg,#101210)}
  header{height:36px;flex:0 0 36px;display:flex;align-items:center;gap:7px;padding:0 8px;border-bottom:1px solid var(--ui-line-strong,#4b4a3e);background:var(--ui-surface-3,#151715);--wails-draggable:drag;font-size:11px}header .mark{width:20px;height:20px}header strong{font-family:var(--serif);color:var(--gold-bright)}header .league{flex:1;overflow:hidden;text-overflow:ellipsis;color:var(--muted);white-space:nowrap}header button{--wails-draggable:no-drag;border:0;background:none;color:var(--ui-text-2,#aaa);font-size:17px}
  .workspace{min-height:0;flex:1;display:grid;grid-template-columns:176px minmax(245px,.9fr) minmax(280px,1.1fr);overflow:hidden}.workspace.saved-collapsed{grid-template-columns:28px minmax(245px,.9fr) minmax(280px,1.1fr)}.workspace.no-advanced{grid-template-columns:176px 1fr}.workspace.no-advanced.saved-collapsed{grid-template-columns:28px 1fr}
  .saved-pane{position:relative;min-width:0;overflow:hidden;border-right:1px solid var(--ui-line,#3a392f);background:var(--ui-sunk,#11130f)}.saved-pane.collapsed{background:var(--ui-surface-2,#20221d)}.saved-toggle{position:absolute;z-index:3;top:7px;right:4px;width:19px;height:22px;border:1px solid var(--ui-line-strong,#45443a);background:var(--ui-surface-2,#24261f);color:var(--ui-gold-bright,#b8ae91)}.saved-title{height:36px;display:flex;align-items:center;padding:0 26px 0 8px;border-bottom:1px solid var(--ui-line,#38382f);color:var(--ui-gold-bright,#d6ccb0);font-family:var(--serif);font-size:10px}.save-box{display:grid;gap:5px;padding:7px}.save-box input{min-width:0;width:100%;padding:6px;border:1px solid var(--ui-line-strong,#414139);background:var(--ui-surface,#171916);color:var(--ui-gold-bright,#ccc6b2);font-size:9px}.save-box button{padding:6px;border:1px solid var(--ui-line-strong,#665b40);background:var(--ui-surface-2,#20221d);color:var(--gold-bright);font-size:9px}.save-box button:disabled{opacity:.4}.save-actions{display:grid;grid-template-columns:1fr 1fr;gap:5px}.save-error{margin:0 7px 7px;color:var(--ui-bad,#df8179);font-size:8px}.saved-list{height:calc(100% - 98px);overflow:auto;padding:3px 5px 8px}.saved-row{position:relative;display:grid;grid-template-columns:1fr 17px 17px;width:100%;margin-bottom:4px;border:1px solid var(--ui-line,#30322b);background:var(--ui-surface,#191b17)}.saved-row:hover{border-color:var(--ui-line-strong,#756847);background:var(--ui-hover,#23251e)}.saved-load{min-width:0;display:grid;grid-template-columns:12px 1fr;gap:2px 3px;padding:6px 3px 6px 5px;border:0;background:none;text-align:left}.saved-load>span{grid-row:1/3;color:var(--ui-gold,#9f9067)}.saved-load b{overflow:hidden;text-overflow:ellipsis;color:var(--ui-gold-bright,#d2c8aa);font-size:8px;white-space:nowrap}.saved-load i{overflow:hidden;text-overflow:ellipsis;color:var(--ui-muted,#737a78);font-size:7px;font-style:normal;white-space:nowrap}.saved-delete{padding:0;border:0;border-left:1px solid var(--ui-line,#2f302a);background:none;color:var(--ui-gold,#817a69);font-size:13px}.saved-delete:hover{color:var(--ui-bad,#df8179)}
  .search-pane{position:relative;min-width:0;padding:8px;overflow:auto;border-right:1px solid var(--ui-line,#37372f)}.tabs{display:grid;grid-template-columns:repeat(3,1fr);margin:-8px -8px 8px}.tabs button{padding:8px 3px;border:0;border-bottom:1px solid var(--ui-line,#34362f);background:var(--ui-surface,#171917);color:var(--ui-muted,#898d85);font-size:9px}.tabs button.on{color:var(--gold-bright);border-bottom:2px solid var(--gold);background:var(--ui-hover,#20221e)}.item-search{position:relative;display:grid;grid-template-columns:1fr 34px;gap:5px;margin-bottom:7px}.item-search>input{min-width:0;padding:7px;border:1px solid var(--ui-line-strong,#46463d);background:var(--ui-sunk,#111311);font-size:10px}.item-search>button{border:1px solid var(--ui-line-strong,#5b543f);background:var(--ui-surface-2,#20221e);color:var(--gold-bright);font-size:17px}.suggestions,.stat-suggestions{position:absolute;z-index:30;top:100%;left:0;right:39px;max-height:260px;overflow:auto;border:1px solid var(--ui-line-strong,#555042);background:var(--ui-sunk,#111310);box-shadow:0 10px 30px var(--ui-shadow,#000)}.suggestions button,.stat-suggestions button{display:flex;width:100%;justify-content:space-between;gap:8px;padding:7px;border:0;border-bottom:1px solid var(--ui-line,#282a25);background:transparent;text-align:left;font-size:9px}.suggestions button:hover,.stat-suggestions button:hover{background:var(--ui-hover,#25271f)}.suggestions span{color:var(--muted)}.search-button{position:sticky;bottom:0;width:100%;margin-top:7px;padding:8px;border:1px solid var(--ui-line-strong,#8c7b50);background:var(--ui-surface,#171917);color:var(--gold-bright);font-family:var(--serif);font-size:10px;font-weight:bold}.search-button:hover{background:var(--ui-hover,#25261f)}.search-button:disabled{opacity:.5}
  .advanced{min-width:0;min-height:0;display:flex;flex-direction:column;overflow:hidden;background:var(--ui-surface,#171914)}.advanced-title{display:flex;flex:0 0 auto;justify-content:space-between;padding:8px 10px;border-bottom:1px solid var(--ui-line-strong,#48483c);background:var(--ui-surface-2,#2b2d27);color:var(--ui-gold-bright,#d8cfb1);font-family:var(--serif);font-size:10px}.advanced-title button{border:0;background:none;color:var(--ui-muted,#999)}.advanced-scroll{min-height:0;flex:1 1 auto;overflow-y:auto;overflow-x:hidden;padding:7px}.filter-group{border:1px solid var(--ui-line,#33352f);margin-bottom:7px;background:var(--ui-sunk,#11130f)}.filter-group h2{margin:0 0 6px;padding:7px 8px;background:var(--ui-surface-3,#30322c);color:var(--ui-gold-bright,#ddd4b5);font-family:var(--serif);font-size:10px}.filter-row,.status-line{display:grid;grid-template-columns:minmax(90px,.85fr) minmax(112px,1.15fr);align-items:center;gap:6px;padding:4px 8px;color:var(--ui-gold-bright,#d0c7a9)}.filter-row>span:first-child{font-size:9px}.filter-row input,.filter-row select,.status-line select,.stat-add input{min-width:0;width:100%;padding:6px;border:1px solid var(--ui-line-strong,#414139);border-radius:2px;background:var(--ui-surface-2,#20221d);color:var(--ui-gold-bright,#ccc6b2);font-size:9px}.minmax{display:grid;grid-template-columns:1fr 1fr;gap:5px}.stat-add{position:relative;margin:7px 8px 9px}.stat-suggestions{right:0;max-height:320px}.stat-suggestions button{justify-content:flex-start}.stat-suggestions small{flex:0 0 52px;color:var(--ui-ok,#77a070);text-transform:uppercase}.stat-suggestions span{color:var(--ui-gold-bright,#c3bda8)}
  .stat-group{margin:7px 8px;border:1px solid var(--ui-line,#34362f);background:var(--ui-sunk,#0d0f0d)}.stat-group-head{display:grid;grid-template-columns:minmax(72px,105px) minmax(90px,120px) 1fr 22px;gap:5px;align-items:center;padding:5px;border-bottom:1px solid var(--ui-line,#303229)}.stat-group-head select,.stat-group-head input{min-width:0;width:100%;padding:5px;border:1px solid var(--ui-line-strong,#504b3c);background:var(--ui-surface-3,#20221d);color:var(--ui-gold-bright,#d7cfb5);font-size:9px}.stat-group-head>span{color:var(--ui-ok,#6f9c6c);font-size:8px;font-weight:bold}.stat-group-head button,.stat-choice>button{border:0;background:none;color:var(--ui-gold,#9b9380);font-size:14px}.stat-group-head button:disabled{opacity:.25}.stat-choice{display:grid;grid-template-columns:minmax(0,1fr) 42px 94px 18px 20px;gap:5px;align-items:center;padding:5px;border-top:1px solid var(--ui-line,#23251f)}.stat-choice.off{opacity:.5}.stat-choice>button.stat-sort{padding:0;font-size:11px;color:var(--ui-gold,#6f6a5a)}.stat-choice>button.stat-sort:hover:not(:disabled){color:var(--gold-bright)}.stat-choice>button.stat-sort.on{color:var(--gold-bright)}.stat-choice>button.stat-sort:disabled{opacity:.3}.stat-choice>label{display:flex;gap:6px;align-items:flex-start;min-width:0;color:var(--ui-text,#aeb9d5);font-size:9px}.stat-choice>label input{position:absolute;opacity:0}.stat-choice>label i{flex:0 0 10px;width:10px;height:10px;margin-top:2px;transform:rotate(45deg);border:1px solid var(--gold-dim)}.stat-choice>label input:checked+i{background:var(--gold);box-shadow:inset 0 0 0 3px var(--ui-shadow,#17191b)}.stat-choice>label span{overflow-wrap:anywhere}.stat-choice .minmax input,.stat-choice .weight input{min-width:0;width:100%;padding:4px;border:1px solid var(--ui-line,#3d3a31);background:var(--ui-sunk,#111313);color:var(--gold-bright)}.add-group{display:block;margin:0 8px 8px auto;padding:6px 8px;border:1px solid var(--ui-line-strong,#716342);background:var(--ui-surface,#191b17);color:var(--gold-bright);font-family:var(--serif);font-size:9px}
  /* Tier list: a native select laid invisibly over a short label, so the row
     shows "T2" while the open list shows every tier with its range. */
  .tier-pick{position:relative;display:flex;align-items:center;justify-content:space-between;height:100%;min-height:22px;padding:0 4px;border:1px solid var(--ui-line,#3d3a31);background:var(--ui-sunk,#111313);color:#6f6a5a;font-size:9px}.tier-pick.set{border-color:var(--ui-line-strong,#6d5f3e);color:var(--gold-bright)}.tier-pick b{font-weight:bold}.tier-pick i{font-style:normal;font-size:8px;opacity:.7}.tier-pick:hover{border-color:var(--gold-dim)}.tier-pick select{position:absolute;inset:0;width:100%;height:100%;opacity:0;cursor:pointer}
  .tier-miss{display:flex;align-items:center;justify-content:center;color:#d9924a;font-size:12px;cursor:help}.stat-choice.cannot>label span{color:var(--ui-gold-bright,#c9a27a)}
  .stat-suggestions button.unlikely{opacity:.45}.stat-suggestions button.unlikely:hover{opacity:.8}
  /* Collapsible section heads with the number of filters set in them. */
  .filter-group.closed{margin-bottom:4px}.filter-group.closed h2{margin:0}
  .filter-group h2{padding:0}.group-toggle{display:flex;align-items:center;gap:6px;width:100%;padding:7px 8px;border:0;background:none;color:inherit;font:inherit;text-align:left;cursor:pointer}
  .group-toggle em{font-style:normal;color:var(--ui-gold,#9f9067);font-size:9px}.group-toggle span{flex:1}.group-toggle small{padding:1px 6px;border:1px solid var(--ui-line-strong,#6d5f3e);border-radius:2px;color:var(--gold-bright);font-family:var(--sans,inherit);font-size:9px;letter-spacing:0}
  .group-toggle:hover{background:var(--ui-hover,#383a33)}
  /* One type scale for the market: 10px for text and fields, 9px for tags,
     10.5px for section heads. Stat rows' min/max used to be the browser
     default (≈13px) next to 9px filter rows. */
  .filter-row>span:first-child,.filter-row input,.filter-row select,.status-line,.status-line select,.stat-add input,
  .stat-choice>label,.stat-group-head select,.stat-group-head input,.stat-choice .minmax input,.stat-choice .weight input,
  .stat-suggestions button,.tier-pick,.item-search>input,.save-box input,.save-box button,.new-search,.search-tab-pick,.tabs button{font-size:10px}
  .filter-group h2,.advanced-title{font-size:10.5px}
  .stat-group-head>span,.stat-suggestions small{font-size:9px}
  .group-range{display:grid;grid-template-columns:1fr 1fr;gap:3px}.filter-controls{display:grid;gap:4px}
  .live-pane{min-width:0;min-height:0;display:flex;flex-direction:column;overflow:hidden}.live-pane>.tabs{margin:0}
  .new-search{display:block;width:100%;margin-bottom:7px;padding:6px;border:1px solid var(--ui-line-strong,#5b543f);background:var(--ui-surface,#191b17);color:var(--gold-bright);font-family:var(--serif);font-size:9px}.new-search:hover{background:var(--ui-hover,#25261f)}
  /* Saved searches with folders; the pane is wide enough to read the names. */
  .saved-load b{font-size:10px}.saved-load i{font-size:9px}.loose p,.folder-body p{padding:4px 3px;margin:0;color:var(--ui-muted,#6f746f);font-size:9px}.loose p.hint{margin-top:6px;font-size:8.5px;line-height:1.35}
  .loose{min-height:40px;padding:2px 0 8px;border:1px dashed transparent}.loose>small{display:block;padding:6px 3px 4px;color:var(--ui-muted,#777d76);text-transform:uppercase;font-size:8px}.loose.drop,.folder.drop{border-color:var(--gold-dim);background:var(--ui-surface,#1c1d17)}
  .folder{margin-bottom:5px;border:1px solid var(--ui-line,#2c2e27);background:var(--ui-surface,#141612)}.folder-head{display:grid;grid-template-columns:1fr 18px 18px;align-items:center;border-bottom:1px solid var(--ui-line,#2a2c25)}.folder-toggle{display:flex;align-items:center;gap:5px;min-width:0;padding:6px 5px;border:0;background:none;color:var(--ui-gold-bright,#d2c8aa);text-align:left;font-size:10px}.folder-toggle em{font-style:normal;color:var(--ui-gold,#9f9067);font-size:9px}.folder-toggle b{flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:600}.folder-toggle small{color:var(--ui-muted,#777d76);font-size:9px}
  .folder-action{padding:0;border:0;background:none;color:var(--ui-gold,#817a69);font-size:11px}.folder-action:hover{color:var(--gold-bright)}.folder-action.confirm{color:var(--ui-bad,#df8179);font-weight:bold}.folder-body{padding:4px 4px 1px 10px}
  .folder-input{width:100%;min-width:0;padding:5px 6px;border:1px solid var(--ui-line-strong,#665b40);background:var(--ui-surface,#171916);color:var(--ui-gold-bright,#ddd4b5);font-size:10px}.folder-input.new{margin:0 0 6px}.new-folder{display:block;width:100%;margin:0 0 6px;padding:5px;border:1px dashed var(--ui-line-strong,#45443a);background:none;color:var(--ui-gold,#9f9067);font-size:9.5px}.new-folder:hover{color:var(--gold-bright);border-color:var(--gold-dim)}
  .saved-row{cursor:grab}.saved-row.dragging{opacity:.4}
  .saved-rename{padding:0;border:0;border-left:1px solid var(--ui-line,#2f302a);background:none;color:var(--ui-gold,#817a69);font-size:10px}.saved-rename:hover{color:var(--gold-bright)}.saved-input{grid-column:1/3;width:auto;margin:4px}
  /* Search tabs */
  .search-tabs{display:flex;flex-wrap:wrap;gap:3px;margin:-2px 0 8px}.search-tab{display:flex;min-width:0;max-width:150px;border:1px solid var(--ui-line,#34362f);background:var(--ui-surface,#141613)}.search-tab.on{border-color:var(--ui-line-strong,#7a6c48);background:var(--ui-hover,#23241e)}.search-tab.busy .search-tab-pick::after{content:' …';color:var(--gold)}.search-tab-pick{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;padding:5px 4px 5px 7px;border:0;background:none;color:var(--ui-muted,#9a9c92);font-size:9.5px}.search-tab.on .search-tab-pick{color:var(--gold-bright)}.search-tab-close{padding:0 5px;border:0;background:none;color:var(--ui-gold,#6f6a5a);font-size:12px}.search-tab-close:hover{color:var(--ui-bad,#df8179)}.search-tab-add{padding:3px 8px;border:1px dashed var(--ui-line-strong,#45443a);background:none;color:var(--ui-gold,#9f9067);font-size:11px}.search-tab-add:hover{color:var(--gold-bright);border-color:var(--gold-dim)}
</style>
