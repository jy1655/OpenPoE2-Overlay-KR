<script lang="ts">
  import QuickRules from './lib/QuickRules.svelte'
  import { onMount } from 'svelte'
  import { Call, Events } from '@wailsio/runtime'
  import { AppService, QuickLinkService } from '../bindings/poe2filter/internal/app'
  import type { AlertMatch, Catalog, CurrencyQuote, Item, ItemEntry, Snapshot } from '../bindings/poe2filter/internal/overlay/models'
  import type { Evaluation, SelectedFilter } from '../bindings/poe2filter/internal/trade/models'
  import CurrencyCard from './lib/CurrencyCard.svelte'
  import FilterVerdict from './lib/FilterVerdict.svelte'
  import HidePanel from './lib/HidePanel.svelte'
  import ExoticAdd from './lib/ExoticAdd.svelte'
  import type { ExoticCandidate, FilterExplanation } from '../bindings/poe2filter/internal/app/models'
  import QuotaBadge from './lib/QuotaBadge.svelte'
  import PoBComparison from './lib/PoBComparison.svelte'
  import OverlayItemCard from './lib/OverlayItemCard.svelte'
  import ItemInfoCard from './lib/ItemInfoCard.svelte'
  import ModImpact from './lib/ModImpact.svelte'
  import TradeResults from './lib/TradeResults.svelte'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { aboveNormalQuality, applyPreset, isCraftBase, presetsFor, startFor, searchesBase, searchesRequirement, type PricePreset } from './lib/pricePreset'
  import { searchedStats, allOn, modifiableFilters, buildRequest, categoryFor, choicesFor, isGem, propertyFiltersFor, resetChoiceRanges, resetPropertyRanges, type ItemToggles, type ModChoice, type PropertyFilter } from './lib/overlayQuery'

  let currencyCard: CurrencyCard | undefined = $state()
  let tradeRows: TradeResults | undefined = $state()
  let asking = $state(false)
  let question = $state('')
  let feedback = $state('')
  let busy = $state(false)
  let pob: PoBComparison | undefined = $state()
  let impact: ModImpact | undefined = $state()

  function focusQuestion(input: HTMLInputElement) { input.focus() }
  function openQuestion() { asking = true; feedback = '' }
  async function sendQuestion(copyOnly = false) {
    if (busy) return
    busy = true
    try {
      const price = [...(currencyCard?.aiSummary() ?? []), ...(tradeRows?.aiSummary() ?? [])]
      const context = {
        Question: question,
        ItemName: item?.name ?? '', BaseName: item?.baseType ?? '',
        Item: item ? [item.displayName || '', item.displayBase || '', item.rarity, item.class,
          item.itemLevel ? 'Item Level: ' + item.itemLevel : '',
          item.quality ? 'Quality: ' + item.quality + '%' : '',
          item.gemLevel ? 'Gem Level: ' + item.gemLevel : '',
          item.requiredLevel ? 'Requires Level: ' + item.requiredLevel : '',
          item.corrupted ? 'Corrupted' : '', item.mirrored ? 'Mirrored' : '',
          item.fractured ? 'Fractured' : '', item.sanctified ? 'Sanctified' : '',
          item.unidentified ? 'Unidentified' : '', item.twiceCorrupted ? 'Twice Corrupted' : '',
          ...(item.properties ?? []).map(p => p.name + ': ' + p.value),
          ...(item.mods ?? []).map(m => m.text)] : [],
        Price: price, Comparison: pob?.aiSummary() ?? [], Impact: impact?.aiSummary() ?? [],
      }
      const status = await Call.ByName('poe2filter/internal/app.AppService.SendAIQuestion', context, copyOnly)
      feedback = status === 'copied' ? 'ai.copied' : 'ai.opened'
    } catch { feedback = 'ai.failed' }
    finally { busy = false }
  }

  let item = $state<Item | null>(null)
  // Set for stackable items the price list knows: they get a worth card
  // instead of the affix card.
  let quote = $state<CurrencyQuote | null>(null)
  // Set once the price list has answered for the current item.
  let quoteChecked = $state(false)
  let cardSaved = Promise.resolve()
  // Keep the last visible card even after the overlay closes. Only these
  // displayed fields cross into the read-only MCP tool.
  $effect(() => {
    if (!item) return
    const card = {
      item: item.displayName || item.name, base: item.displayBase || item.baseType,
      prices: [...(currencyCard?.aiSummary() ?? []), ...(tradeRows?.aiSummary() ?? [])],
      impact: impact?.aiSummary() ?? [], comparison: pob?.aiSummary(false) ?? [],
    }
    cardSaved = cardSaved.then(() => AppService.RememberMCPCard(card)).catch(() => {})
  })
  let catalog = $state<Catalog | null>(null)
  let choices = $state<ModChoice[]>([])
  let toggles = $state<ItemToggles>({ ...allOn })
  let propertyFilters = $state<PropertyFilter[]>([])
  let result = $state<Evaluation | null>(null)
  // The leagues of the worth shown (the price list's) and of the listings
  // (the search's), each named in the header when it is not the current
  // league. The backend is asked anew for every quote and every search, so
  // the answer is the current season's; a reply for a quote or search no
  // longer on screen is dropped.
  let pricesNote = $state('')
  let searchNote = $state('')
  function leagueNote(league: string | undefined, set: (note: string) => void) {
    set('')
    if (!league) return
    let live = true
    AppService.LeagueNote(league).then((note) => { if (live) set(note) }).catch(() => {})
    return () => { live = false }
  }
  $effect(() => leagueNote(quote?.league, (note) => { pricesNote = note }))
  $effect(() => leagueNote(result?.league, (note) => { searchNote = note }))
  // What the written loot filter does with the item (null while unknown).
  let explain = $state<FilterExplanation | null>(null)
  // What of the item can go to the Exotic group (base, named modifiers).
  let exoticCandidates = $state<ExoticCandidate[]>([])
  // "hide" when the item came with the hide shortcut (Alt+H), "info" with
  // the item info shortcut (Alt+W).
  let mode = $state('')
  // The player's item alert rules the item met.
  let alerts = $state<AlertMatch[]>([])

  // The item's worth for the filter's "hidden but valuable" warning: the
  // price list's figure for one item, else the median of the cheapest
  // listings found. One item, not the stack: the filter's threshold is a
  // single drop's, and a stack that drops as one is judged by the stack
  // rules, which the verdict already counts.
  const worthEx = $derived.by(() => {
    if (!item) return 0
    if (quote) return quote.valueEx
    const e = explain
    if (!e || !result?.listings?.length) return 0
    const rate = (c: string) => (c === 'exalted' ? 1 : c === 'divine' ? e.divineEx : c === 'chaos' ? e.chaosEx : 0)
    const values = result.listings.slice(0, 5).map((l) => l.amount * rate(l.currency)).filter((v) => v > 0).sort((a, b) => a - b)
    return values.length ? values[Math.floor((values.length - 1) / 2)] : 0
  })
  let searched = $state<string[]>([])
  let loading = $state(false)
  let error = $state('')
  // preset is what the search asks for; broad is it with ranges 10% lower.
  let preset = $state<PricePreset>('exact')
  let broad = $state(false)
  // What the player has each kind of item start with (Settings → Price check).
  let priceStart: Record<string, string | undefined> = {}
  const presets = $derived(item ? presetsFor(item) : [])
  let status = $state('securable')
  let currency = $state('')
  let indexed = $state('')
  let unidentified = $state('')
  let fractured = $state('')
  let corrupted = $state('')
  let twiceCorrupted = $state('')
  let mirrored = $state('')
  let sanctified = $state('')
  // Modifiable (as POE2 Overlay calls it): an item that is not corrupted,
  // mirrored or sanctified is priced against items that are not either.
  // Corrupted copies of a crafting base sell for a fraction and would
  // otherwise top the list.
  let modifiable = $state(true)
  const canModify = $derived(!!item && !item.stackSize && !item.corrupted && !item.twiceCorrupted && !item.mirrored && !item.sanctified)
  let useItemLevel = $state(false)
  let itemLevelMin = $state<number | undefined>(undefined)
  let itemLevelMax = $state<number | undefined>(undefined)
  let useQuality = $state(false)
  let qualityMin = $state<number | undefined>(undefined)
  let qualityMax = $state<number | undefined>(undefined)
  let useRequiredLevel = $state(false)
  let requiredLevelMin = $state<number | undefined>(undefined)
  let requiredLevelMax = $state<number | undefined>(undefined)
  let evaluateTimer: ReturnType<typeof setTimeout> | undefined
  let hotkey = $state('Alt+E')

  type MetaFilterID = 'itemLevel' | 'quality' | 'requiredLevel'
  type MetaFilterField = 'enabled' | 'min' | 'max'
  type StateFilterID = 'fractured' | 'corrupted' | 'twiceCorrupted' | 'mirrored' | 'sanctified' | 'unidentified'

  const unidentifiedCandidates = $derived.by(() => {
    if (!item || !needsUniqueSelection(item)) return []
    const seen = new Set<string>()
    return (catalog?.items ?? []).flatMap((group) => group.entries ?? []).filter((entry) => {
      if (!entry.name || entry.type !== item?.baseType || seen.has(entry.name)) return false
      seen.add(entry.name)
      return true
    })
  })

  // Unique art by name (from the price snapshot), so the candidates of an
  // unidentified unique can be told apart by their look, as in game.
  let uniqueIcons = $state<Record<string, string | undefined>>({})
  let uniqueIconRequest: Promise<void> | undefined
  function loadUniqueIcons() {
    uniqueIconRequest ??= AppService.UniqueIcons().then(icons => { uniqueIcons = icons ?? {} })
      .catch(() => {}).finally(() => { uniqueIconRequest = undefined })
  }
  $effect(() => {
    if (!unidentifiedCandidates.length) return
    loadUniqueIcons()
  })

  function needsUniqueSelection(value: Item): boolean {
    return value.unidentified && value.rarity === 'unique' && !value.name
  }

  // Boss keys, splinters, omens and other bulk items trade only on the
  // in-game currency exchange (Ange), which no API shows; the few trade site
  // listings are face-to-face offers and say nothing about the price. The
  // parser marks them; they get the price list's worth card alone, in a
  // window fitted to it, and no search.
  const exchangeId = $derived(item?.exchange ?? '')

  // Fit the window to the worth card. Page pixels: the window's own scale
  // multiplies them on the Go side.
  let compactEl = $state<HTMLElement | null>(null)
  $effect(() => {
    const el = compactEl
    if (!el) return
    // offsetHeight stays in page pixels when the page zooms itself (uiZoom).
    const fit = () => AppService.FitOverlay(el.offsetHeight + 37 + 22).catch(() => {})
    const observer = new ResizeObserver(fit)
    observer.observe(el)
    return () => observer.disconnect()
  })

  // A search grows the window (never shrinks it) until the item and its
  // first five listings fit; further listings scroll. The Go side keeps the
  // normal height as the floor and cuts the window to the screen.
  const shownListings = 5
  let pageEl = $state<HTMLElement | null>(null)
  $effect(() => {
    const el = pageEl
    if (!el) return
    const fit = () => {
      if (compactEl) return
      const rows = el.querySelectorAll<HTMLElement>('.result-table > article')
      const last = rows.length > shownListings ? rows[shownListings - 1] : null
      const content = last ? last.offsetTop + last.offsetHeight : el.offsetHeight
      // Header 37, body padding 2×8, shell border 2.
      AppService.FitOverlay(Math.ceil(content) + 37 + 16 + 2).catch(() => {})
    }
    const observer = new ResizeObserver(fit)
    observer.observe(el)
    return () => observer.disconnect()
  })

  let revision = $state(0)
  // Counts the items shown. The hide panel is made anew for each: a question
  // still open, or an answer on its way, was about the item before.
  let showing = $state(0)

  function accept(snap: Snapshot) {
    showing++
    asking = snap.mode === 'ai'
    question = ''
    feedback = ''
    markDirty()
    clearTimeout(evaluateTimer)
    error = snap.error ?? ''
    quote = null
    quoteChecked = false
    mode = snap.mode ?? ''
    alerts = snap.alerts ?? []
    if (!snap.item) {
      item = null
      choices = []
      return
    }
    const start = startFor(snap.item, priceStart)
    preset = start.preset
    broad = start.broad
    item = snap.item
    if (mode === 'quick') return
    loadQuote(snap.item)
    loadExplain(snap.item)
    choices = choicesFor(snap.item, false)
    propertyFilters = propertyFiltersFor(snap.item)
    applyPreset(preset, snap.item, choices, propertyFilters)
    toggles = { ...allOn, base: searchesBase(preset, snap.item, categoryFor(snap.item.class)) }
    unidentified = snap.item.unidentified ? 'true' : ''
    fractured = snap.item.fractured ? 'true' : ''
    corrupted = snap.item.corrupted ? 'true' : ''
    twiceCorrupted = snap.item.twiceCorrupted ? 'true' : ''
    mirrored = snap.item.mirrored ? 'true' : ''
    sanctified = snap.item.sanctified ? 'true' : ''
    modifiable = true
    // The item level says what can still be crafted on a base; on a finished
    // item it is worth nothing. The filter is shown all the same, not ticked.
    useItemLevel = snap.item.itemLevel > 0 && preset === 'base'
    itemLevelMin = snap.item.itemLevel || undefined
    itemLevelMax = undefined
    // Anyone can bring an item to its normal quality; more is what costs.
    useQuality = isGem(snap.item) ? snap.item.quality > 0 : aboveNormalQuality(snap.item)
    qualityMin = snap.item.quality || undefined
    qualityMax = undefined
    useRequiredLevel = searchesRequirement(snap.item)
    if (broad) {
      resetChoiceRanges(choices, true)
      resetPropertyRanges(propertyFilters, true)
    }
    requiredLevelMin = undefined
    requiredLevelMax = snap.item.requiredLevel || undefined
    // The hide window only needs the filter's answer, not a trade search.
    if (!needsUniqueSelection(snap.item) && mode !== 'quick' && mode !== 'hide' && mode !== 'info') queueEvaluate(40)
  }


  function loadExplain(value: Item) {
    explain = null
    exoticCandidates = []
    const raw = value.raw
    AppService.ExplainItem(raw).then((e) => {
      if (item?.raw === raw) explain = e
    }).catch(() => {})
    AppService.ExoticCandidates(raw).then((list) => {
      if (item?.raw === raw) exoticCandidates = list ?? []
    }).catch(() => {})
  }

  function loadQuote(value: Item) {
    // Lineage support gems trade on the currency exchange, so the item search
    // finds none; the price list has them. Other gems simply are not found.
    if (!(value.stackSize > 0 || value.rarity === 'currency' || isGem(value) || value.exchange)) return
    // item is a state proxy, so compare the copied text rather than identity.
    const raw = value.raw
    AppService.QuoteCurrency(value.baseType || value.name).then((q) => {
      if (item?.raw !== raw) return
      if (q.found) quote = q
      quoteChecked = true
    }).catch(() => { if (item?.raw === raw) quoteChecked = true })
  }

  onMount(() => {
    let receivedItem = false
    const off = Events.On('overlay-item', (event) => {
      receivedItem = true
      accept(event.data as Snapshot)
    })
    AppService.GetTradeCatalog().then(value => { catalog = value }).catch(e => { error = cleanError(e) })
    AppService.GetOverlaySettings().then((s) => {
      if (s?.hotkey) hotkey = s.hotkey
      priceStart = s?.price_start ?? {}
    }).catch(() => {}).then(() => AppService.GetOverlaySnapshot()).then(snap => { if (!receivedItem) accept(snap) }).catch(e => { error = cleanError(e) })
    const offStart = Events.On('price-start', (event) => (priceStart = (event.data as typeof priceStart) ?? {}))
    const offAI = Events.On('ai-question', openQuestion)
    const offLang = followAppLanguage()
    const openTrade = (event: Event) => AppService.OpenTradePage((event as CustomEvent<string>).detail)
    window.addEventListener('open-trade', openTrade)
    // The trade site's lists are fetched again while the app stays open.
    const offCatalog = Events.On('trade-catalog', () => {
      AppService.GetTradeCatalog().then((c) => (catalog = c)).catch(() => {})
    })
    return () => {
      off()
      offAI()
      offStart()
      offLang()
      offCatalog()
      window.removeEventListener('open-trade', openTrade)
    }
  })

  function selectedFilters(): SelectedFilter[] {
    const out: SelectedFilter[] = []
    if (unidentified) out.push({ group: 'misc_filters', id: 'identified', option: unidentified === 'true' ? 'false' : 'true' })
    if (fractured) out.push({ group: 'misc_filters', id: 'fractured_item', option: fractured })
    if (corrupted) out.push({ group: 'misc_filters', id: 'corrupted', option: corrupted })
    if (twiceCorrupted) out.push({ group: 'misc_filters', id: 'twice_corrupted', option: twiceCorrupted })
    if (mirrored) out.push({ group: 'misc_filters', id: 'mirrored', option: mirrored })
    if (sanctified) out.push({ group: 'misc_filters', id: 'sanctified', option: sanctified })
    if (canModify && modifiable) {
      out.push(...modifiableFilters)
    }
    for (const prop of propertyFilters) {
      if (prop.enabled) out.push({ group: prop.group, id: prop.id, min: prop.min, max: prop.max })
    }
    if (useItemLevel) out.push({ group: 'type_filters', id: 'ilvl', min: itemLevelMin, max: itemLevelMax })
    if (useQuality) out.push({ group: 'type_filters', id: 'quality', min: qualityMin, max: qualityMax })
    if (useRequiredLevel) out.push({ group: 'req_filters', id: 'lvl', min: requiredLevelMin, max: requiredLevelMax })
    if (currency) out.push({ group: 'trade_filters', id: 'price', option: currency })
    if (indexed) out.push({ group: 'trade_filters', id: 'indexed', option: indexed })
    return out
  }

  function queueEvaluate(delay = 320) {
    clearTimeout(evaluateTimer)
    if (exchangeId) return
    evaluateTimer = setTimeout(() => evaluate(false), delay)
  }

  function cardQuery(selected = choices) {
    return buildRequest(item!, selected, status, selectedFilters(), [], toggles)
  }

  const enabledChoices = $derived(choices.filter(choice => choice.selected && choice.mod.statId))
  function impactQueries() {
    return [cardQuery(), ...enabledChoices.map(omit => cardQuery(choices.filter(choice => choice !== omit)))]
  }

  async function evaluate(refresh: boolean) {
    if (!item || loading) return
    const version = revision
    loading = true
    error = ''
    try {
      const request = cardQuery()
      searched = searchedStats(request)
      const value = await AppService.EvaluateOverlay(request, refresh)
      if (version === revision) result = value
    } catch (e) {
      if (version !== revision) return
      error = cleanError(e)
      result = null
    } finally {
      if (version === revision) loading = false
    }
  }

  function choosePreset(next: PricePreset) {
    if (!item) return
    preset = next
    broad = false
    applyPreset(preset, item, choices, propertyFilters)
    toggles = { ...toggles, base: searchesBase(preset, item, categoryFor(item.class)) }
    useItemLevel = item.itemLevel > 0 && preset === 'base'
    resetChoiceRanges(choices, false)
    resetPropertyRanges(propertyFilters, false)
    markDirty()
  }

  // Broad keeps what is ticked and lowers what it asks for.
  function chooseBroad() {
    broad = true
    resetChoiceRanges(choices, true)
    resetPropertyRanges(propertyFilters, true)
    markDirty()
  }

  function toggleItemPart(part: 'name' | 'base') {
    const next = { ...toggles, [part]: !toggles[part] }
    // A search needs an anchor: keep the base type when neither the unique
    // name nor an item category can stand in for it.
    const namedUnique = next.name && item?.rarity === 'unique'
    if (!next.base && !namedUnique && !categoryFor(item?.class ?? '')) next.base = true
    toggles = next
    markDirty()
  }

  function changeRarity(value: string) {
    toggles = { ...toggles, rarity: value }
    markDirty()
  }

  function updatePropertyFilter(index: number, field: 'enabled' | 'min' | 'max', value: boolean | number | undefined) {
    const prop = propertyFilters[index]
    if (!prop) return
    if (field === 'enabled') prop.enabled = Boolean(value)
    else if (field === 'min') prop.min = value as number | undefined
    else prop.max = value as number | undefined
    markDirty()
  }

  function markDirty() {
    revision++
    loading = false
    result = null
    error = ''
  }

  function updateMetaFilter(id: MetaFilterID, field: MetaFilterField, value: boolean | number | undefined) {
    if (id === 'itemLevel') {
      if (field === 'enabled') useItemLevel = Boolean(value)
      else if (field === 'min') itemLevelMin = value as number | undefined
      else itemLevelMax = value as number | undefined
    } else if (id === 'quality') {
      if (field === 'enabled') useQuality = Boolean(value)
      else if (field === 'min') qualityMin = value as number | undefined
      else qualityMax = value as number | undefined
    } else {
      if (field === 'enabled') useRequiredLevel = Boolean(value)
      else if (field === 'min') requiredLevelMin = value as number | undefined
      else requiredLevelMax = value as number | undefined
    }
    markDirty()
  }

  function updateStateFilter(id: StateFilterID, value: string) {
    if (id === 'unidentified') unidentified = value
    else if (id === 'fractured') fractured = value
    else if (id === 'corrupted') corrupted = value
    else if (id === 'twiceCorrupted') twiceCorrupted = value
    else if (id === 'mirrored') mirrored = value
    else sanctified = value
    markDirty()
  }

  function chooseUnidentifiedUnique(entry: ItemEntry) {
    if (!item || !entry.name) return
    item = { ...item, name: entry.name }
    result = null
    error = ''
    queueEvaluate(40)
  }

  function cleanError(value: unknown) {
    return String(value).replace(/^RuntimeError:\s*/i, '')
  }

  function openMarket() {
    if (!item || needsUniqueSelection(item)) return
    AppService.ShowMarketWithQuery(buildRequest(item, choices, status, selectedFilters(), [], toggles))
  }
</script>

{#snippet alertBadges()}
  {#if alerts.length}
    <div class="alert-badges" role="status">
      <strong>{t('alert.matched')}</strong>
      {#each alerts as a (a.id)}<span>{a.name || t('alert.unnamed')}</span>{/each}
    </div>
  {/if}
{/snippet}

<main class="overlay-shell">
  <header>
    <img class="mark" src="/emblem.png" alt="" />
    <strong>OpenPoE2 Overlay KR</strong>
    {#if item}<span class="league">{mode === 'quick' ? t('quick.title') : mode === 'hide' ? t('hide.title') : mode === 'info' ? t('ii.title') : t('ov.priceCheck', item.rarity)}</span>{/if}
    {#if item && mode !== 'quick' && mode !== 'info'}
      {#if pricesNote}<span class="basis" title={t('league.pricesHint', pricesNote)}>⚠ {t('league.prices', pricesNote)}</span>{/if}
      {#if searchNote && searchNote !== pricesNote}<span class="basis" title={t('league.searchHint', searchNote)}>⚠ {searchNote}</span>{/if}
    {/if}
    <QuotaBadge />
    {#if mode !== 'quick'}
    {#if item && mode !== 'hide'}
      <button class="ai-button" title={t('links.dbAction')} aria-label={t('links.dbAction')}
        onclick={() => item && QuickLinkService.OpenCardItemDB(item.rarity, item.name, item.baseType).catch(() => { error = t('links.failed') })}>DB</button>
    {/if}
    <button class="ai-button" onclick={() => AppService.OpenAIQuestion()}>{t('ai.ask')}</button>
    <button title={t('craft.open')} aria-label={t('craft.open')} onclick={() => AppService.ShowCraftFromOverlay()}>⚒</button>
    <button title={t('ov.openMarket')} onclick={openMarket}>▣</button>
    {/if}
    <button title={t('window.close')} onclick={() => AppService.HideOverlay()}>×</button>
  </header>

  {#if asking}
    <form onsubmit={e => { e.preventDefault(); void sendQuestion() }}>
      <input use:focusQuestion aria-label={t('ai.ask')} placeholder={t('ai.placeholder')} maxlength="360" bind:value={question} />
      <button disabled={busy}>{t('ai.send')}</button>
      {#if feedback}<span role="status">{t(feedback)}</span>{/if}
      {#if feedback === 'ai.failed'}<button type="button" disabled={busy} onclick={() => sendQuestion(true)}>{t('ai.copy')}</button>{/if}
    </form>
  {/if}
  {#if item}
    <div class="body">
      <div class="page" bind:this={pageEl}>
      {#if mode === 'quick'}
        <div bind:this={compactEl}>{#key item}<QuickRules {item} {catalog} />{/key}</div>
      {:else if mode === 'hide'}
        <div bind:this={compactEl}>
          {#key showing}<HidePanel {item} {quote} {explain} {catalog} />{/key}
        </div>
      {:else if mode === 'info'}
        <div bind:this={compactEl}>
          {@render alertBadges()}
          <ItemInfoCard {item} />
        </div>
      {:else if needsUniqueSelection(item)}
        <section class="unique-picker">
          <small>Unidentified · {item.baseType}</small>
          <h2>{t('ov.whichItem')}</h2>
          {#if unidentifiedCandidates.length}
            <div class="unique-options">
              {#each unidentifiedCandidates as candidate (`${candidate.name}-${candidate.type}`)}
                <button type="button" onclick={() => chooseUnidentifiedUnique(candidate)}>
                  {#if candidate.name && uniqueIcons[candidate.name]}<img src={uniqueIcons[candidate.name]} alt="" />{/if}
                  <strong>{candidate.name}</strong><span>{candidate.type}</span>
                </button>
              {/each}
            </div>
          {:else}
            <p>{t('ov.noUnique')}</p>
          {/if}
        </section>
      {:else}
        {@render alertBadges()}
        {#if exchangeId}
        <div bind:this={compactEl}>
          {#if quote}
          <CurrencyCard bind:this={currencyCard} {item} {quote} />
          {:else}
          <section class="exchange-title"><strong>{item.baseType || item.name}</strong>{#if quoteChecked}<p>{t('ov.ex.unpriced')}</p>{/if}</section>
          {/if}
          {#if explain}<FilterVerdict {explain} {worthEx} />{/if}
        </div>
        {:else if quote}
        <CurrencyCard bind:this={currencyCard} {item} {quote} />
        {:else}
        <OverlayItemCard
          {item}
          {choices}
          compact
          onchange={markDirty}
          metaFilters={{
            itemLevel: { enabled: useItemLevel, min: itemLevelMin, max: itemLevelMax },
            quality: { enabled: useQuality, min: qualityMin, max: qualityMax },
            requiredLevel: { enabled: useRequiredLevel, min: requiredLevelMin, max: requiredLevelMax },
          }}
          onmetachange={updateMetaFilter}
          stateFilters={{ unidentified, fractured, corrupted, twiceCorrupted, mirrored, sanctified }}
          modifiable={canModify ? modifiable : undefined}
          onmodifiable={() => { modifiable = !modifiable; markDirty() }}
          onstatechange={updateStateFilter}
          {toggles}
          ontoggle={toggleItemPart}
          onrarity={changeRarity}
          {propertyFilters}
          onpropertychange={updatePropertyFilter}
        />
        {#key item}<PoBComparison bind:this={pob} {item} listings={result?.listings} {uniqueIcons} {loadUniqueIcons} onask={() => AppService.OpenAIQuestion()} />{/key}
        {/if}
        {#if explain && !exchangeId}<FilterVerdict {explain} {worthEx} />{/if}
        {#if exoticCandidates.length && !exchangeId}<ExoticAdd candidates={exoticCandidates} />{/if}
      {#if !exchangeId}
      <div class="mode-row">
        {#each presets as p (p)}
          <button class:on={!broad && preset === p} title={t(`ov.preset.${p}.hint`)} onclick={() => choosePreset(p)}><i></i> {t(p === 'exact' ? 'ov.exact' : `ov.preset.${p}`)}</button>
        {/each}
        <button class:on={broad} title={t('ov.broad.hint')} onclick={chooseBroad}><i></i> {t('ov.broad')}</button>
      </div>
      <div class="filters">
        <select bind:value={currency} onchange={markDirty} title={t('ov.currency')}>
          <option value="">{t('ov.cur.equivalent')}</option>
          <option value="exalted_divine">{t('ov.cur.exaltedDivine')}</option>
          <option value="exalted">Exalted Orb</option>
          <option value="chaos">Chaos Orb</option>
          <option value="divine">Divine Orb</option>
          <option value="annul">Orb of Annulment</option>
        </select>
        <select bind:value={status} onchange={markDirty} title={t('ov.saleType')}>
          <option value="securable">{t('ov.status.securable')}</option>
          <option value="available">{t('ov.status.available')}</option>
          <option value="onlineleague">{t('ov.status.online')}</option>
          <option value="any">{t('ov.any')}</option>
        </select>
        <select bind:value={indexed} onchange={markDirty} title={t('ov.age')}>
          <option value="">{t('ov.age.any')}</option>
          <option value="3hours">{t('ov.age.3hours')}</option>
          <option value="12hours">{t('ov.age.12hours')}</option>
          <option value="1day">{t('ov.age.1day')}</option>
          <option value="3days">{t('ov.age.3days')}</option>
          <option value="1week">{t('ov.age.1week')}</option>
          <option value="1month">{t('ov.age.1month')}</option>
        </select>
      </div>
      <button class="search-button" disabled={loading} onclick={() => evaluate(true)}>{loading ? t('ov.searching') : t('ov.search')}</button>
      {#if !quote && choices.some(choice => choice.mod.statId)}
        {#key revision}
          <ModImpact bind:this={impact} itemClass={item.class} base={item.baseType} lang={item.lang ?? ''} rarity={item.rarity} level={item.itemLevel}
            ids={enabledChoices.map(({ mod }) => mod.weightStats?.length || mod.altStatIds?.length ? '' : mod.statId)}
            labels={enabledChoices.map(({ mod }) => mod.display || mod.text)} makeQueries={impactQueries}
            rare={item.rarity === 'rare'} evaluated={!!result} searching={loading} />
        {/key}
      {/if}
      <TradeResults rememberSeller bind:this={tradeRows} {result} {loading} {error} {searched} />
      {/if}
      {/if}
      </div>
    </div>
  {:else if mode !== 'ai'}
    <div class="capture-error">
      <span>◇</span>
      <strong>{t('ov.cantRead')}</strong>
      <p>{error || t('ov.hoverHint', hotkey)}</p>
    </div>
  {/if}
</main>

<style>
  .overlay-shell { height:100%; display:flex; flex-direction:column; border:1px solid var(--line-strong); background:linear-gradient(180deg,var(--ui-tint,rgba(255,255,255,.025)),transparent 180px),var(--grain),var(--ui-tint,rgba(12,14,16,.97)); }
  header { height:37px; flex:0 0 37px; display:flex; align-items:center; gap:8px; padding:0 8px; border-bottom:1px solid var(--ui-line-strong,#47483e); background:var(--ui-surface-3,#151817); --wails-draggable:drag; }
  header .mark { width:20px; height:20px; }
  header strong { color:var(--gold-bright); font-family:var(--serif); font-size:12px; text-transform:uppercase; }
  header .league { color:var(--muted); flex:1; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
  header .basis { flex:0 1 auto; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; padding:1px 6px; border:1px solid var(--warn,#c9a04a); border-radius:3px; color:var(--warn,#c9a04a); font-size:11px; }
  header button { --wails-draggable:no-drag; width:26px; height:25px; border:0; background:transparent; color:var(--ui-text-2,#a6a89e); font-size:18px; }
  header button:hover { color:var(--gold-bright); background:var(--ui-surface-3,#252722); }
  header .ai-button { width:auto; font-size:12px; white-space:nowrap; }
  form { display:flex; align-items:center; flex-wrap:wrap; padding:6px; gap:4px; }
  form input { flex:1; min-width:120px; }
  .body { min-height:0; overflow:auto; padding:8px; }
  .page { position:relative; }
  .unique-picker{padding:18px;border:1px solid var(--ui-line-strong,#4a4030);background:radial-gradient(circle at top,var(--ui-tint,rgba(120,76,25,.12)),transparent 60%),var(--ui-sunk,#0b0d0d);text-align:center}.unique-picker>small{color:var(--ui-bad,#d54a45);text-transform:uppercase;letter-spacing:.08em}.unique-picker h2{margin:6px 0 14px;color:var(--gold-bright);font:16px var(--serif)}.unique-picker>p{color:var(--muted)}.unique-options{display:grid;grid-template-columns:repeat(auto-fit,minmax(125px,1fr));gap:8px}.unique-options button{padding:14px 8px;border:1px solid var(--ui-line-strong,#625337);background:var(--ui-surface,#151713);color:var(--gold-bright)}.unique-options button:hover{border-color:var(--ui-line-strong,#b59b62);background:var(--ui-hover,#24251e)}.unique-options img{display:block;width:64px;height:96px;margin:0 auto 8px;object-fit:contain;filter:drop-shadow(0 2px 6px #000)}.unique-options strong,.unique-options span{display:block}.unique-options strong{font:12px var(--serif)}.unique-options span{margin-top:5px;color:var(--muted);font-size:10px}
  .mode-row { display:flex; justify-content:center; gap:20px; padding:4px; border:1px solid var(--ui-line,#34342e); border-top:0; background:var(--ui-sunk,#111311); }
  .mode-row button { border:0; background:none; color:var(--ui-text-2,#a7a89e); white-space:nowrap; }
  .mode-row i { display:inline-block; width:11px; height:11px; margin-right:6px; transform:rotate(45deg); border:1px solid var(--ui-line-strong,#766b4f); }
  .mode-row button.on { color:var(--gold-bright); }.mode-row button.on i{background:var(--gold);box-shadow:inset 0 0 0 3px var(--ui-shadow,#151615)}
  .filters { display:grid; grid-template-columns:1.05fr 1fr 1fr; gap:6px; padding:5px 0 2px; }
  select { min-width:0; width:100%; padding:5px 22px 5px 7px; border:1px solid var(--ui-line-strong,#4b473b); border-radius:2px; background:var(--ui-surface,#191b18); color:var(--ui-gold-bright,#c6c2ad); }
  .exchange-title { padding:12px; text-align:center; border:1px solid var(--ui-line-strong,#4a4030); background:var(--ui-tint,rgba(7,8,9,.88)); }
  .exchange-title strong { font-family:var(--serif); letter-spacing:.04em; color:var(--ui-gold-bright,#d7b76d); font-size:14px; }
  .exchange-title p { margin:8px 0 0; color:var(--muted); }
  .search-button{width:100%;margin:5px 0 2px;padding:7px;border:1px solid var(--ui-line-strong,#8c7b50);background:var(--ui-surface,#171917);color:var(--gold-bright);font-family:var(--serif);font-weight:bold}.search-button:hover{background:var(--ui-hover,#25261f)}.search-button:disabled{opacity:.55}
  .alert-badges { display:flex; flex-wrap:wrap; align-items:center; justify-content:center; gap:4px 8px; margin-bottom:6px; padding:5px 8px; border:1px solid var(--gold,#b89650); background:linear-gradient(90deg,transparent,rgba(227,193,111,.16),transparent); color:var(--gold-bright); font-size:12px; }
  .alert-badges strong { font-family:var(--serif); }
  .alert-badges span { padding:1px 6px; border:1px solid var(--ui-line-strong,#766b4f); border-radius:2px; background:var(--ui-sunk,#111313); }
  .capture-error { box-sizing:border-box; width:calc(100% - 40px); min-width:0; max-width:460px; margin:auto; padding:28px 20px; overflow:hidden; text-align:center; border:1px solid var(--ui-line-strong,#4a4435); background:var(--ui-sunk,#121412); }
  .capture-error>span { display:block; color:var(--gold); font-size:34px; }.capture-error strong{display:block;font-family:var(--serif);color:var(--gold-bright);margin:8px}.capture-error p{margin:8px 0 0;color:var(--muted);overflow-wrap:anywhere}
</style>
