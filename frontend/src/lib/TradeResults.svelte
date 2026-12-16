<script lang="ts">
  import { tick } from 'svelte'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { Evaluation, EvaluatedListing, EvaluatedMod } from '../../bindings/poe2filter/internal/trade/models'
  import { currencyInfo } from './currencies.svelte'
  import { currentLang, t } from './i18n.svelte'
  import { uniqueListings } from './listingDedup'
  import { currencyLabel, listedAgo, PAGE_SIZE, propertySortKey, statSortKey, type SortOption, type SortState } from './overlayQuery'

  let { rememberSeller = false, result = null, loading = false, error = '', expanded = false, sort = null, sortOptions = [], onsort, onfilter, searched = [] }: {
    rememberSeller?: boolean; result?: Evaluation | null; loading?: boolean; error?: string; expanded?: boolean
    // Stat ids the search filtered on; their lines are tinted on each listing.
    searched?: string[]
    // Sorting is offered only where the caller can run a new search for it.
    sort?: SortState | null; sortOptions?: SortOption[]; onsort?: (key: string, label?: string) => void
    // "Filter by item stats": the market opens a search built from a listing.
    onfilter?: (row: EvaluatedListing) => void
  } = $props()
  let preview = $state<EvaluatedListing | null>(null)
  const searchedSet = $derived(new Set(searched))
  // Pages fetched after the first one. The search returns up to 100 ids; the
  // rest are fetched ten at a time as the list scrolls, spending fetch quota
  // only (never a search).
  let extra = $state<EvaluatedListing[]>([])
  let cursor = $state(0)
  let moreLoading = $state(false)
  let moreError = $state('')
  let sentinel = $state<HTMLElement | null>(null)
  let observer: IntersectionObserver | null = null
  const loadedRows = $derived([...(result?.listings ?? []), ...extra])
  const rows = $derived(uniqueListings(loadedRows))
  export function aiSummary(): string[] {
    return result ? [t('ai.matches', result.total), ...rows.slice(0, 5).map(l => l.amount + ' ' + l.currency)] : []
  }
  const hiddenDuplicates = $derived(loadedRows.length - rows.length)
  const ids = $derived(result?.resultIds ?? [])
  const hasMore = $derived(cursor < ids.length)
  // Weapons get a DPS column, as on the trade site.
  const hasDps = $derived(rows.some((row) => row.item.dps > 0))
  // Gems have no item level; their level, quality and sockets take its place.
  const gemList = $derived(rows.length > 0 && rows.every((row) => row.item.gemLevel > 0))
  // Chips for the properties the listings actually have, so a ring search
  // does not offer DPS and a weapon search does not offer Energy Shield.
  // Everything is sorted by clicking it on a listing (price, item level,
  // properties, affixes), so the bar only names the current sort; clicking it
  // flips the direction.
  const chips = $derived.by(() => {
    if (!onsort || !sort) return []
    const base: SortOption[] = [{ key: 'price', label: t('ov.sortPrice') }, { key: 'ilvl', label: 'Item Level' }]
    const active = [...base, ...PROPERTY_CHIPS, ...sortOptions].find((chip) => chip.key === sort.key)
    return [active ?? { key: sort.key, label: sort.key }]
  })
  const PROPERTY_CHIPS: SortOption[] = [
    { key: 'dps', label: 'DPS' }, { key: 'pdps', label: 'pDPS' }, { key: 'edps', label: 'eDPS' },
    { key: 'aps', label: 'APS' }, { key: 'crit', label: 'Crit' },
    { key: 'ar', label: 'Armour' }, { key: 'ev', label: 'Evasion' }, { key: 'es', label: 'ES' },
    { key: 'spirit', label: 'Spirit' }, { key: 'block', label: 'Block' }, { key: 'ward', label: 'Runic Ward' },
    { key: 'quality', label: 'Quality' },
    { key: 'gem_level', label: 'Gem Level' }, { key: 'gem_sockets', label: 'Gem Sockets' },
    { key: 'map_iir', label: 'Item Rarity' }, { key: 'map_packsize', label: 'Pack Size' },
    { key: 'map_rare_monsters', label: 'Monster Rarity' }, { key: 'map_magic_monsters', label: 'Monster Effectiveness' },
    { key: 'map_bonus', label: 'Drop Chance' }, { key: 'map_revives', label: 'Revives' },
  ]

  function rememberPage(list: EvaluatedListing[]) {
    if (!rememberSeller) return
    if (document.hidden) return
    let newest: EvaluatedListing | undefined
    for (const row of list) {
      if (row.hideoutToken && (!newest || row.listed > newest.listed)) newest = row
    }
    const token = newest?.hideoutToken
    if (token) void AppService.RememberSeller(token).catch(() => {})
  }

  $effect(() => {
    // A new result (new search or a new sort) starts the list over.
    const fresh = result
    rememberPage(uniqueListings(fresh?.listings ?? []))
    extra = []
    moreError = ''
    cursor = Math.min(fresh?.listings?.length ? PAGE_SIZE : 0, fresh?.resultIds?.length ?? 0)
    preview = null
  })

  $effect(() => {
    if (!rememberSeller) return
    const visible = () => rememberPage(rows)
    document.addEventListener('visibilitychange', visible)
    return () => document.removeEventListener('visibilitychange', visible)
  })

  $effect(() => {
    const target = sentinel
    if (!target) return
    observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) loadMore()
    }, { rootMargin: '240px 0px' })
    observer.observe(target)
    return () => { observer?.disconnect(); observer = null }
  })

  async function loadMore() {
    if (moreLoading || !result || cursor >= ids.length) return
    const searchId = result.searchId
    const page = ids.slice(cursor, cursor + PAGE_SIZE)
    moreLoading = true
    moreError = ''
    try {
      const listings = await AppService.FetchOverlayListings(searchId, page) ?? []
      if (result?.searchId !== searchId) return
      const previousCount = rows.length
      extra = [...extra, ...listings]
      rememberPage(rows.slice(previousCount))
      cursor += page.length
    } catch (e) {
      moreError = String(e).replace(/^RuntimeError:\s*/i, '')
    } finally {
      moreLoading = false
    }
    // A short page can leave the sentinel on screen; observing it again
    // reports it at once, so the list keeps filling until it scrolls.
    if (!moreError && sentinel && observer) {
      await tick()
      observer.unobserve(sentinel)
      observer.observe(sentinel)
    }
  }

  function toggle(row: EvaluatedListing) {
    preview = preview?.id === row.id ? null : row
  }

  // A line's ranged text has the roll range after each rolled number
  // ("+27(23–29)% to Chaos Resistance"); the card shows it in place of the
  // plain text while the pointer is on the line.
  type AffixLine = { mod: EvaluatedMod; text: string; ranged: string }
  type AffixGroup = { key: string; type: string; tier: string; name: string; lines: AffixLine[] }
  const rollRE = /(\(-?\d+(?:\.\d+)?–-?\d+(?:\.\d+)?\))/
  const rollPieces = (text: string) => text.split(rollRE).filter(Boolean).map((piece) => ({ text: piece, roll: rollRE.test(piece) }))

  // The trade site lists one line per stat, in stat order, naming the affixes
  // behind each line. Grouping lines by affix puts a hybrid's second stat
  // (Trickster's Stun Threshold) under its own affix, and gives each affix of
  // a summed line its share. Lines without affix details stand alone.
  function affixGroups(mods: EvaluatedMod[]): AffixGroup[] {
    const groups: AffixGroup[] = []
    const byKey = new Map<string, AffixGroup>()
    mods.forEach((mod, index) => {
      const parts = mod.parts?.length ? mod.parts : [{ name: mod.name ?? '', tier: mod.tier ?? '', description: mod.description, ranged: mod.ranged ?? '' }]
      for (const part of parts) {
        const named = !!(part.tier || part.name)
        const key = named ? `${mod.type}|${part.tier}|${part.name}` : `line-${index}`
        let group = byKey.get(key)
        if (!group) {
          group = { key, type: mod.type, tier: part.tier ?? '', name: part.name ?? '', lines: [] }
          byKey.set(key, group)
          groups.push(group)
        }
        group.lines.push({ mod, text: part.description, ranged: part.ranged ?? '' })
      }
    })
    return groups
  }

  // Option stats ("explicit.stat_264262054|6" = Legacy of Granite) share one
  // stat and differ by option. Mageblood rolls several of them and a repeat
  // matters, so each line is marked (× count when repeated) and the family
  // gets a "Sum" of its lines, like the trade site's companion tools.
  function optionStats(mods: EvaluatedMod[]) {
    const counts = new Map<string, number>()
    const families = new Map<string, number>()
    for (const mod of mods) {
      const id = mod.statId ?? ''
      const bar = id.indexOf('|')
      if (bar < 0) continue
      counts.set(id, (counts.get(id) ?? 0) + 1)
      families.set(id.slice(0, bar), (families.get(id.slice(0, bar)) ?? 0) + 1)
    }
    // A lone option stat (Legacy of Jade on its own) needs no marks.
    const kept = new Map([...counts].filter(([id]) => (families.get(id.slice(0, id.indexOf('|'))) ?? 0) > 1))
    return { counts: kept, sums: [...families.values()].filter((n) => n > 1) }
  }

  // Hideout travel per listing: 'busy', 'ok', or '!' + the error.
  let travel = $state<Record<string, string>>({})

  async function goToHideout(row: EvaluatedListing) {
    if (!row.hideoutToken) return
    travel[row.id] = 'busy'
    try {
      await AppService.TravelToHideout(row.hideoutToken)
      travel[row.id] = 'ok'
    } catch (e) {
      travel[row.id] = '!' + String(e).replace(/^RuntimeError:\s*/i, '')
    }
  }

  // A requirement's words around its number ("Level {0}", "{0} Str"), as the
  // language's tooltip orders them.
  function around(key: string): [string, string] {
    const text = t(key)
    const at = text.indexOf('{0}')
    return at < 0 ? [text + ' ', ''] : [text.slice(0, at), text.slice(at + 3)]
  }

  function hideoutTitle(row: EvaluatedListing) {
    const state = travel[row.id]
    if (state?.startsWith('!')) return state.slice(1)
    if (state === 'ok') return t('ov.hideout.sent')
    if (!row.hideoutToken) return t('ov.hideout.notInstant')
    if (!result?.signedIn) return t('ov.hideout.needLogin')
    return t('ov.hideout.go')
  }

  function arrow(key: string) {
    return sort?.key === key ? (sort.dir === 'asc' ? '▲' : '▼') : ''
  }

</script>

{#snippet priceCell(row: EvaluatedListing, coin: ReturnType<typeof currencyInfo>, sortable: boolean)}
  {#if sortable}
    <button type="button" class="price sortable" class:on={sort?.key === 'price'} title={t('ov.sortByPrice', `${row.amount} × ${coin?.text || currencyLabel(row.currency)}`)} onclick={() => onsort?.('price')}>{row.amount}{#if coin?.image}<i>×</i><img src={coin.image} alt={coin.text} />{:else} <small>{currencyLabel(row.currency)}</small>{/if}<em>{arrow('price') || '⇅'}</em></button>
  {:else}
    <strong class="price" title={`${row.amount} × ${coin?.text || currencyLabel(row.currency)}`}>{row.amount}{#if coin?.image}<i>×</i><img src={coin.image} alt={coin.text} />{:else} <small>{currencyLabel(row.currency)}</small>{/if}</strong>
  {/if}
{/snippet}

{#snippet hideoutButton(row: EvaluatedListing)}
  <button type="button" class="hideout" class:sent={travel[row.id] === 'ok'} class:failed={travel[row.id]?.startsWith('!')} disabled={!row.hideoutToken || !result?.signedIn || travel[row.id] === 'busy'} title={hideoutTitle(row)} onclick={() => goToHideout(row)}>{travel[row.id] === 'busy' ? '…' : travel[row.id] === 'ok' ? '✓' : '↪'}</button>
{/snippet}

{#snippet affixText(line: AffixLine)}{#if line.ranged}<span class="roll-off">{line.text}</span><span class="roll-on">{#each rollPieces(line.ranged) as piece}{#if piece.roll}<em class="roll">{piece.text}</em>{:else}{piece.text}{/if}{/each}</span>{:else}{line.text}{/if}{/snippet}

{#snippet itemPreview(row: EvaluatedListing)}
  {@const rarity = (row.item.rarity ?? '').toLowerCase()}
  {@const options = optionStats(row.item.mods ?? [])}
  {@const req = row.item.requires}
  <div class="preview" class:full={expanded}>
    {#if onfilter}<button type="button" class="filter-item" title={t('ov.filterByItem')} onclick={() => onfilter?.(row)}>⊞</button>{/if}
    <div class="preview-title rarity-{rarity}">
      {#if row.item.icon}<img src={row.item.icon} alt="" />{/if}
      <!-- A magic item has one title line, its full name, as in the game. -->
      <div><strong>{row.item.name || row.item.baseType}</strong>{#if row.item.name && rarity !== 'magic'}<span>{row.item.baseType}</span>{/if}</div>
    </div>
    <div class="item-meta">
      {#if row.item.rarity && rarity !== 'gem'}<span>Rarity <b>{row.item.rarity}</b></span>{/if}
      {#if row.item.itemLevel}
        {#if onsort}
          <button type="button" class="prop-sort" class:on={sort?.key === 'ilvl'} title={t('ov.sortByIlvl')} onclick={() => onsort?.('ilvl')}>Item Level <b>{row.item.itemLevel}</b> <i>{arrow('ilvl') || '⇅'}</i></button>
        {:else}
          <span>Item Level <b>{row.item.itemLevel}</b></span>
        {/if}
      {/if}
      {#if row.item.gemSockets}<span class="sockets gem" title={`${row.item.gemSockets} Gem Sockets`}>{#each Array(row.item.gemSockets) as _}<i></i>{/each}</span>{/if}
      {#if row.item.sockets}<span class="sockets" title={`${row.item.sockets} Augmentable Sockets`}>{#each Array(row.item.sockets) as _}<i></i>{/each}</span>{/if}
    </div>
    <div class="preview-props">
      {#each row.item.properties ?? [] as prop}
        {@const key = onsort ? propertySortKey(prop.name) : ''}
        {#if key}
          <button type="button" class="prop-sort" class:on={sort?.key === key} title={t('ov.sortByProp')} onclick={() => onsort?.(key)}>{prop.name}{#if prop.value}: <b>{prop.value}</b>{/if} <i>{arrow(key) || '⇅'}</i></button>
        {:else}
          <span>{prop.name}{#if prop.value}: <b>{prop.value}</b>{/if}</span>
        {/if}
      {/each}
      <!-- What the item needs to be equipped, worded as the game's tooltip does
           in the app's language;
           a requirement its modifiers changed is in the game's augmented colour. -->
      {#if req && (req.level || req.str || req.dex || req.int)}
        <span class="requires">{t('ov.req.title')}{#if req.level}{@const [a, b] = around('ov.req.level')}<span class:changed={req.levelChanged} title={req.levelChanged ? t('ov.req.changed') : undefined}>{a}<b>{req.level}</b>{b}</span>{/if}{#if req.str}{@const [a, b] = around('ov.req.str')}<span class="str" class:changed={req.strChanged} title={req.strChanged ? t('ov.req.changed') : undefined}>{a}<b>{req.str}</b>{b}</span>{/if}{#if req.dex}{@const [a, b] = around('ov.req.dex')}<span class="dex" class:changed={req.dexChanged} title={req.dexChanged ? t('ov.req.changed') : undefined}>{a}<b>{req.dex}</b>{b}</span>{/if}{#if req.int}{@const [a, b] = around('ov.req.int')}<span class="int" class:changed={req.intChanged} title={req.intChanged ? t('ov.req.changed') : undefined}>{a}<b>{req.int}</b>{b}</span>{/if}</span>
      {/if}
    </div>
    <div class="preview-mods">
      {#each affixGroups(row.item.mods ?? []) as group (group.key)}
        <div class="affix" class:type-implicit={group.type === 'implicit'} class:type-fractured={group.type === 'fractured'} class:type-crafted={group.type === 'crafted'} class:type-desecrated={group.type === 'desecrated'} class:type-rune={group.type === 'rune'}>
          {#each group.lines as line, i}
            {@const key = onsort && line.mod.statId ? statSortKey(line.mod.statId) : ''}
            <!-- Only the tier sits at the line's left edge (P1/S1, like the trade
                 site); the affix name moved to its tooltip to save a row. -->
            {@const repeat = options.counts.get(line.mod.statId ?? '') ?? 0}
            <div class="affix-line">
              {#if repeat}
                <small class="tier option" class:repeat={repeat > 1}>{repeat > 1 ? `×${repeat}` : '+'}</small>
              {:else}
                <!-- A fractured affix reads "P1-F", in the game's fractured gold. -->
                <small class="tier" class:prefix={group.tier.startsWith('P')} class:suffix={group.tier.startsWith('S')} class:fractured={group.type === 'fractured'} title={group.type === 'fractured' ? `Fractured${group.name ? ` · ${group.name}` : ''}` : group.name || undefined}>{i === 0 ? (group.tier ? group.tier + (group.type === 'fractured' ? '-F' : '') : group.name ? '•' : '') : ''}</small>
              {/if}
              <p class:searched={!!line.mod.statId && searchedSet.has(line.mod.statId)} title={line.mod.parts?.length ? t('ov.summedAffix', line.mod.description) : undefined}>
                {#if key}
                  <button type="button" class="mod-sort" class:on={sort?.key === key} title={t('ov.sortByAffix')} onclick={() => onsort?.(key, line.mod.description)}>{@render affixText(line)} <i>{arrow(key) || '⇅'}</i></button>
                {:else}
                  {@render affixText(line)}
                {/if}
              </p>
              <span></span>
            </div>
          {/each}
        </div>
      {/each}
      {#each options.sums as total}<p class="option-sum">Sum: {total}</p>{/each}
    </div>
    {#if row.item.unidentified || row.item.fractured || row.item.corrupted || row.item.mirrored || row.item.sanctified}
      <div class="item-states">
        {#if row.item.unidentified}<span class="unidentified">Unidentified</span>{/if}
        {#if row.item.fractured}<span class="fractured">Fractured</span>{/if}
        {#if row.item.corrupted}<span class="corrupted">{row.item.twiceCorrupted ? 'Twice Corrupted' : 'Corrupted'}</span>{/if}
        {#if row.item.mirrored}<span class="mirrored">Mirrored</span>{/if}
        {#if row.item.sanctified}<span class="sanctified">Sanctified</span>{/if}
      </div>
    {/if}
  </div>
{/snippet}

<div class="results-head">
  <span>{loading ? t('ov.searching') : t('ov.results', result?.total ?? 0)}{#if !loading && rows.length && ids.length}<small>&nbsp;· {t('ov.shown', rows.length)}</small>{/if}{#if !loading && hiddenDuplicates}<small>&nbsp;· {t('ov.duplicatesHidden', hiddenDuplicates)}</small>{/if}</span>
  {#if result?.tradeUrl}<button type="button" onclick={() => window.dispatchEvent(new CustomEvent('open-trade', { detail: result!.tradeUrl }))}>pathofexile.com/trade ↗</button>{/if}
</div>
{#if chips.length}
  <div class="sort-bar" class:busy={loading}>
    <span lang={currentLang()}>{t('ov.sort')}</span>
    {#each chips as chip (chip.key)}
      <button type="button" class:on={sort?.key === chip.key} disabled={loading} title={chip.title ?? chip.label} onclick={() => onsort?.(chip.key)}>{chip.label}{#if arrow(chip.key)} <i>{arrow(chip.key)}</i>{/if}</button>
    {/each}
  </div>
{/if}
{#if error}<p class="result-error">{error}</p>{/if}
{#if loading}<div class="loading"><i></i><span></span><i></i></div>{/if}
{#if !loading && rows.length}
  <div class="result-table" class:expanded class:dps={hasDps && !gemList} class:gem={gemList}>
    {#if !expanded && gemList}<div class="table-head"><span></span><span>{t('ov.sortPrice')}</span><span>Lvl</span><span>Q%</span><span>S</span><span>{t('ov.col.account')}</span><span>{t('ov.col.listed')}</span></div>
    {:else if !expanded}<div class="table-head"><span></span><span>{t('ov.sortPrice')}</span><span>iLvl</span>{#if hasDps}<span>DPS</span>{/if}<span>{t('ov.col.account')}</span><span>{t('ov.col.listed')}</span></div>{/if}
    {#each rows as row (row.id)}
      {@const coin = currencyInfo(row.currency)}
      <article class="listing-card" class:full={expanded}>
        {#if expanded}
          {@render itemPreview(row)}
          <!-- A full card already shows level, quality, sockets and states;
               its footer is only what the card lacks: price, seller, age. -->
          <div class="listing footer">
            {@render priceCell(row, coin, !!onsort)}
            {#if hasDps && !gemList && row.item.dps}<span class="dps" title={`pDPS ${row.item.physicalDps} · eDPS ${row.item.elementalDps}`}>{Math.round(row.item.dps)} DPS</span>{/if}
            <span class="account" title={row.account}>{row.account}</span>
            <span class="age">{listedAgo(row.listed)}</span>
            {@render hideoutButton(row)}
          </div>
        {:else}
          <div class="listing" class:on={preview?.id === row.id}>
          <button type="button" class="eye" title={t('ov.showItem')} onclick={(event) => { event.stopPropagation(); toggle(row) }}>◉</button>
          {#if onsort}
            {@render priceCell(row, coin, true)}
            {#if gemList}
              <button type="button" class="sortable" class:on={sort?.key === 'gem_level'} title="Gem Level" onclick={() => onsort?.('gem_level')}>{row.item.gemLevel}<em>{arrow('gem_level')}</em></button>
              <button type="button" class="sortable" class:on={sort?.key === 'quality'} title="Quality" onclick={() => onsort?.('quality')}>{row.item.quality ? `${row.item.quality}%` : ''}<em>{arrow('quality')}</em></button>
              <button type="button" class="sortable" class:on={sort?.key === 'gem_sockets'} title="Gem Sockets" onclick={() => onsort?.('gem_sockets')}>{row.item.gemSockets || ''}<em>{arrow('gem_sockets')}</em></button>
            {:else}
              <button type="button" class="sortable" class:on={sort?.key === 'ilvl'} title={t('ov.sortByIlvl')} onclick={() => onsort?.('ilvl')}>{row.item.itemLevel}{#if row.item.corrupted || row.item.twiceCorrupted}<b class="corr" title={row.item.twiceCorrupted ? 'Twice Corrupted' : 'Corrupted'}>C</b>{/if}<em>{arrow('ilvl')}</em></button>
            {/if}
          {:else}
            {@render priceCell(row, coin, false)}
            {#if gemList}
              <span>{row.item.gemLevel}</span><span>{row.item.quality ? `${row.item.quality}%` : ''}</span><span>{row.item.gemSockets || ''}</span>
            {:else}
              <span>{row.item.itemLevel}{#if row.item.corrupted || row.item.twiceCorrupted}<b class="corr" title={row.item.twiceCorrupted ? 'Twice Corrupted' : 'Corrupted'}>C</b>{/if}</span>
            {/if}
          {/if}
          {#if hasDps && !gemList}<span class="dps" title={row.item.dps ? `pDPS ${row.item.physicalDps} · eDPS ${row.item.elementalDps}` : ''}>{row.item.dps ? Math.round(row.item.dps) : ''}</span>{/if}
          <span class="account">{row.account}</span>
          <span>{listedAgo(row.listed)}</span>
          {@render hideoutButton(row)}
          </div>
          {#if preview?.id === row.id}{@render itemPreview(row)}{/if}
        {/if}
      </article>
    {/each}
  </div>
  {#if moreError}<p class="result-error">{moreError} <button type="button" onclick={loadMore}>{t('ov.retry')}</button></p>{/if}
  {#if hasMore}
    <div class="more" bind:this={sentinel}>{#if moreLoading}<div class="loading"><i></i><span></span><i></i></div>{:else}<button type="button" onclick={loadMore}>{t('ov.more', ids.length - cursor)}</button>{/if}</div>
  {:else if ids.length && result && result.total > ids.length}
    <p class="end">{t('ov.cap', ids.length)}</p>
  {/if}
{:else if !loading && result}
  <p class="empty">{t('ov.noListings')}</p>
{/if}

<style>
  .sockets { display:inline-flex; align-items:center; gap:5px; vertical-align:middle; }
  .sockets i { width:8px; height:8px; transform:rotate(45deg); border:1px solid var(--gold); background:var(--ui-surface,#15130e); box-shadow:0 0 4px var(--ui-shadow,rgba(194,174,126,.35)); }
  .results-head { display:flex; align-items:center; justify-content:space-between; min-height:31px; color:var(--muted); font-size:11px; }
  .results-head small { color:var(--ui-muted,#6f746c); }
  .sort-bar { display:flex; flex-wrap:wrap; align-items:center; gap:4px; margin:0 0 8px; }
  .sort-bar > span { color:var(--muted); font-size:9px; text-transform:uppercase; letter-spacing:.08em; margin-right:3px; }
  .sort-bar button { max-width:220px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; padding:4px 8px; border:1px solid var(--ui-line-strong,#45443a); border-radius:2px; background:var(--ui-surface,#181a17); color:var(--ui-gold-bright,#b6ad93); font-size:10px; }
  .sort-bar button:hover:not(:disabled) { background:var(--ui-hover,#24261f); color:var(--ui-gold-bright,#e7d8a8); }
  .sort-bar button.on { border-color:var(--gold); color:var(--gold-bright); background:var(--ui-hover,#2a281f); }
  .sort-bar button i { font-style:normal; font-size:8px; }
  .sort-bar.busy { opacity:.6; }
  .item-meta .prop-sort { text-transform:inherit; letter-spacing:inherit; }
  .mod-sort { border:0; padding:0 3px; background:none; color:inherit; font:inherit; white-space:pre-line; cursor:pointer; border-radius:2px; }
  .mod-sort i { font-style:normal; font-size:8px; opacity:0; color:var(--ui-gold,#8a7a52); }
  .mod-sort:hover { background:var(--ui-hover,#1b1f28); }.mod-sort:hover i { opacity:1; }
  .mod-sort.on { color:var(--ui-gold-bright,#e0c98f); }.mod-sort.on i { opacity:1; color:var(--gold-bright); }
  .prop-sort { border:0; padding:0 3px; background:none; color:inherit; font:inherit; cursor:pointer; border-radius:2px; }
  .prop-sort i { font-style:normal; font-size:8px; color:var(--ui-muted,#5f6a86); }
  .prop-sort:hover { background:var(--ui-hover,#1b1f28); color:var(--ui-text,#b4c0e3); }
  .prop-sort.on { color:var(--ui-gold-bright,#d9c07a); }.prop-sort.on i { color:var(--gold-bright); }
  .more { display:flex; justify-content:center; padding:10px 0; }
  .more button,.result-error button { padding:5px 12px; border:1px solid var(--ui-line-strong,#56523f); background:var(--ui-surface,#181a17); color:var(--ui-bad,#b8ae91); font-size:10px; }
  .end { margin:10px 0; text-align:center; color:var(--ui-muted,#6f746c); font-size:10px; }
  .results-head button { border:0; background:none; color:var(--gold); padding:4px; }
  .result-error { margin:7px 0; padding:8px; color:var(--ui-bad,#e88b84); border:1px solid var(--ui-line-strong,rgba(192,86,79,.5)); background:var(--ui-tint,rgba(90,20,20,.2)); user-select:text; }
  .result-table { border:1px solid var(--ui-line,#34332e); background:var(--ui-sunk,#0d0f10); }
  .result-table.expanded { display:grid; gap:9px; border:0; background:transparent; }
  .listing-card.full { overflow:hidden; border:1px solid var(--ui-line-strong,#4a4030); background:var(--ui-sunk,#090a0b); box-shadow:inset 0 0 28px var(--ui-shadow,#000); }
  .table-head { display:grid; grid-template-columns:27px 1.1fr 42px 1fr 48px; gap:5px; align-items:center; width:100%; }
  /* The account column may shrink to nothing (it ellipsises) so the hideout
     button always fits, even in the market's narrow results column. */
  .listing { display:grid; grid-template-columns:23px minmax(56px,1.1fr) 30px minmax(0,1fr) 38px 25px; gap:4px; align-items:center; width:100%; }
  .dps .table-head { grid-template-columns:27px 1.1fr 42px 42px 1fr 48px; }
  .dps .listing { grid-template-columns:23px minmax(56px,1.1fr) 30px 36px minmax(0,1fr) 38px 25px; }
  .listing .dps { color:var(--ui-gold-bright,#e0c98f); }
  .gem .table-head { grid-template-columns:27px 1.1fr 30px 34px 22px 1fr 48px; }
  .gem .listing { grid-template-columns:23px minmax(56px,1.1fr) 24px 30px 18px minmax(0,1fr) 34px 25px; }
  .sockets.gem i { border-color:var(--ui-line-strong,#1ba29b); box-shadow:0 0 4px var(--ui-shadow,rgba(27,162,155,.4)); }
  .table-head { padding:5px 6px; color:var(--ui-text-2,#aeb8c2); background:var(--ui-surface-3,#252824); font-size:11px; }
  .listing { border:0; border-top:1px solid var(--ui-line,#20221f); padding:4px 5px; text-align:left; color:var(--ui-text-2,#aeb4b9); background:var(--ui-sunk,#0d0f10); font-size:9px; }
  .listing:hover,.listing.on { background:var(--ui-hover,#171a19); }
  .listing-card.full .listing { border-top:1px solid var(--ui-line-strong,#57472d); background:var(--ui-surface-2,#20221e); }
  .listing-card.full .listing:hover { background:var(--ui-hover,#292b25); }
  .listing.footer { display:flex; gap:10px; padding:6px 8px; }
  .listing.footer .price { flex:0 0 auto; font-size:11px; }
  .listing.footer .dps { flex:0 0 auto; }
  .listing.footer .account { flex:1 1 auto; min-width:0; font-size:10px; }
  .listing.footer .age { flex:0 0 auto; color:var(--ui-muted,#8b8f86); }
  .listing.footer .hideout { flex:0 0 28px; width:28px; }
  .listing strong { color:var(--ui-gold-bright,#e7d8a8); white-space:nowrap; }
  .listing small { color:var(--ui-gold-bright,#b7a575); font-size:9px; }
  .listing .price { display:inline-flex; align-items:center; gap:2px; }
  .listing .price i { font-style:normal; color:var(--ui-gold,#8f866c); font-weight:normal; font-size:9px; }
  .listing .price img { width:20px; height:20px; object-fit:contain; margin:-3px 0; }
  .listing .sortable { min-width:0; padding:1px 3px; border:0; border-radius:2px; background:none; color:var(--ui-text-2,#aeb4b9); font:inherit; text-align:left; cursor:pointer; white-space:nowrap; }
  .listing .price.sortable { color:var(--ui-gold-bright,#e7d8a8); font-weight:bold; }
  .listing .sortable em { font-style:normal; font-size:8px; margin-left:2px; color:var(--ui-gold,#6f6a5a); opacity:0; }
  .listing .sortable:hover { background:var(--ui-hover,#2b2d27); }.listing .sortable:hover em,.listing .sortable.on em { opacity:1; }
  .listing .sortable.on em { color:var(--gold-bright); }
  .eye,.hideout { min-width:0;height:22px;padding:0;color:var(--ui-gold,#a99c72);border:1px solid var(--ui-line-strong,#56523f);text-align:center;border-radius:2px;background:var(--ui-surface,#181a17); }
  .hideout { color:var(--ui-gold-bright,#d6ccb0);font-size:15px;background:var(--ui-surface-3,#696855); }
  .hideout:hover:not(:disabled) { background:var(--ui-hover,#89856d);color:var(--ui-text,#fff); }.hideout:disabled{opacity:.3}
  .hideout.sent { background:var(--ui-surface-3,#4d6b3f); color:var(--ui-ok,#e4f5d6); }
  .hideout.failed { background:var(--ui-surface-3,#7a3a34); color:var(--ui-bad,#ffe1dd); }
  .account { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; color:var(--ui-ok,#a6b887); }
  .preview { padding:10px 12px 12px; border-top:1px solid var(--ui-item-line,#594527); background:radial-gradient(circle at top,var(--ui-item-bg,rgba(120,76,25,.11)),transparent 55%),var(--ui-item-bg,#090a0b); text-align:center; }
  .preview.full { padding:13px 14px 14px; border-top:0; }
  .preview { position:relative; }
  .filter-item { position:absolute; top:8px; left:8px; width:24px; height:24px; padding:0; border:1px solid var(--ui-line-strong,#56523f); border-radius:2px; background:var(--ui-surface,#181a17); color:var(--ui-gold,#a99c72); font-size:14px; line-height:20px; }
  .filter-item:hover { background:var(--ui-hover,#2b2d27); color:var(--gold-bright); border-color:var(--gold); }
  .preview-title { display:flex; justify-content:center; align-items:center; gap:10px; color:var(--ui-item-text,#d7b76d); font-family:var(--serif); }
  .preview-title img { width:42px; height:42px; object-fit:contain; }
  .preview-title strong,.preview-title span { display:block; }
  .preview.full .preview-title strong { color:var(--ui-item-text,#e2bd66); font-size:16px; letter-spacing:.035em; }
  .preview.full .preview-title span { color:var(--ui-item-text,#c88a42); }
  /* Title colours by rarity, after the game's item headers. */
  .preview .preview-title.rarity-normal strong,.preview .preview-title.rarity-normal span { color:#c8c8c8; }
  .preview .preview-title.rarity-magic strong,.preview .preview-title.rarity-magic span { color:#8f94ff; }
  .preview .preview-title.rarity-rare strong,.preview .preview-title.rarity-rare span { color:#ebe27a; }
  .preview .preview-title.rarity-gem strong,.preview .preview-title.rarity-gem span { color:#1ba29b; }
  .preview .preview-title.rarity-unique strong,.preview .preview-title.rarity-unique span { color:#d68d45; }
  .item-meta { display:flex; justify-content:center; gap:14px; margin:7px 0 3px; color:var(--muted); font-size:9px; text-transform:uppercase; }
  .item-meta b { color:var(--ui-item-property,#d7d2c0); }
  .preview-props { display:flex; flex-direction:column; align-items:center; gap:1px; color:var(--ui-item-property,#8493b9); font-size:10px; margin:6px 0; text-align:center; }
  .requires { display:flex; flex-wrap:wrap; justify-content:center; gap:0 9px; margin-top:3px; color:var(--muted); }
  .requires b { color:var(--ui-item-property,#d7d2c0); font-weight:600; }
  .requires .str b { color:#e2735f; }
  .requires .dex b { color:#8fce6e; }
  .requires .int b { color:#7aa9f2; }
  .requires .changed b { color:#5ed2de; }
  .preview-mods { padding-top:3px; }
  .preview p { margin:4px 0; color:var(--ui-item-text,#9aa8d2); font-size:11px; white-space:pre-line; }
  .preview p.searched { background:linear-gradient(90deg,transparent,var(--ui-item-bg,rgba(122,138,214,.16)) 18%,var(--ui-item-bg,rgba(122,138,214,.16)) 82%,transparent); }
  .preview .affix { margin:2px 0; }
  .preview .affix p { margin:0; line-height:16px; }
  /* Tier column left, an equal empty column right so the text stays centred. */
  /* The tier sits on the first line of its text: a wrapped line's button
     would otherwise pull a baseline-aligned label down to its last line. */
  .preview .affix-line { display:grid; grid-template-columns:30px 1fr 30px; align-items:start; gap:4px; }
  /* With the pointer on an affix line, each rolled number shows its roll range. */
  .roll-on { display:none; }
  .affix-line:hover .roll-on { display:inline; }
  .affix-line:hover .roll-off { display:none; }
  .roll { font-style:normal; color:var(--muted); }
  .preview .affix .tier { text-align:left; color:#9d76b6; font-size:9.5px; line-height:16px; font-weight:bold; cursor:default; }
  .preview .affix .tier.prefix { color:#d0675c; }
  .preview .affix .tier.suffix { color:#6f9bd6; }
  .preview .affix .tier.fractured { color:#c9aa71; }
  .preview .affix .tier.option { color:#7e899d; }
  .preview .affix .tier.option.repeat { color:#d6b36a; }
  .preview p.option-sum { margin:3px 0 0; color:var(--ui-item-text,#8a8f99); text-align:center; }
  .preview .type-implicit p { color:#7188c4; }
  /* The game's colours: explicit blue, fractured gold, crafted a near-white
     blue, desecrated the explicit blue on Abyss green. The sort button
     carries the text, so it takes the colour too. */
  .preview .type-fractured p, .preview .type-fractured .mod-sort { color:#c9aa71; }
  .preview .type-crafted p, .preview .type-crafted .mod-sort { color:#c6d2f2; }
  .preview .type-desecrated p { background:linear-gradient(90deg,transparent,rgba(52,128,72,.34) 18%,rgba(52,128,72,.34) 82%,transparent); }
  .preview .type-desecrated p,.preview .type-desecrated .mod-sort { color:#9aa8d2; }
  .preview .affix.type-desecrated .tier { color:#7fc48f; }
  .preview .type-rune p { color:#7e899d; }
  .listing-card b.corr { margin-left:3px; color:var(--ui-bad,#d54a45); font-size:9px; font-weight:700; }
  /* Item states as small badges, in the colours the game uses for them. */
  .item-states { display:flex;flex-wrap:wrap;justify-content:center;gap:5px;margin-top:8px; }
  .item-states span { padding:1px 6px;border:1px solid currentColor;border-radius:2px;font-size:8.5px;line-height:14px;text-transform:uppercase;letter-spacing:.06em;background:var(--ui-tint,rgba(0,0,0,.35)); }
  .item-states .unidentified,.item-states .corrupted { color:#d54a45; }
  .item-states .fractured { color:#c9aa71; }
  .item-states .mirrored { color:#8fa8e6; }
  .item-states .sanctified { color:#d7bd74; }
  .loading { display:flex; justify-content:center; gap:5px; padding:18px; }
  .loading i,.loading span { width:7px; height:7px; transform:rotate(45deg); background:var(--gold-dim); animation:pulse 1s infinite alternate; }
  .loading span { animation-delay:.2s; }.loading i:last-child{animation-delay:.4s}
  .empty { text-align:center; color:var(--muted); padding:16px; border:1px solid var(--ui-line,#2b2d2b); }
  @keyframes pulse { to { background:var(--gold-bright); } }
</style>
