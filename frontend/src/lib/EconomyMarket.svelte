<script lang="ts">
  // Currency Exchange map and relative strength for one category, over the
  // last eight traded days, with saved filter presets.
  import { EconomyService } from '../../bindings/poe2filter/internal/app'
  import { onMount } from 'svelte'
  import { locale, t } from './i18n.svelte'
  import Segmented from './Segmented.svelte'
  import EconomyTreemap from './EconomyTreemap.svelte'
  import {
    categories, changeColour, dateLabel, inDivine, itemName, loadScheme, mapHeight, mapWidth, num, pct,
    presetLimit, saveScheme, type MarketRow, type MarketView, type Preset, type Result, type Scheme,
  } from './economyMarket'

  let { league, mode }: { league: string; mode: 'map' | 'strength' } = $props()

  let category = $state('currency')
  let base = $state('divine')
  let span = $state(1)
  let metric = $state('value')
  let minTraded = $state(0)
  let sort = $state('value')
  let descending = $state(true)
  let day = $state(-1)
  let tick = $state(0)
  let scheme = $state<Scheme>(loadScheme())
  let result = $state<Result<MarketView> | null>(null)
  let failed = $state(false)
  let selected = $state(-1)
  let page = $state(0)
  let presets = $state<Preset[]>([])
  let presetName = $state('')
  let presetError = $state('')

  onMount(() => {
    EconomyService.EconomyPresets().then(list => (presets = (list as Preset[]) ?? [])).catch(() => {})
    const timer = setInterval(() => tick++, 3600000)
    return () => clearInterval(timer)
  })

  $effect(() => {
    const q = { day, window: span, base, metric, minTraded: Math.max(0, Number(minTraded) || 0), top: 20, width: mapWidth, height: mapHeight }
    const args = [league, category, q] as const
    tick
    let active = true
    failed = false
    EconomyService.EconomyMarket(...args)
      .then(r => { if (active) result = r as Result<MarketView> })
      .catch(() => { if (active) { failed = true; result = null } })
    return () => { active = false }
  })

  const view = $derived(result?.data)
  const items = $derived(view?.items ?? [])
  const rows = $derived(view?.rows ?? [])
  const days = $derived(view?.days ?? [])
  const divine = $derived(view && view.divine ? view.divine[view.dayIndex] ?? 0 : 0)

  function sortKey(r: MarketRow): number | string | null {
    switch (sort) {
      case 'name': return itemName(items[r.index])
      case 'price': return r.price
      case 'day': return r.day
      case 'three': return r.three
      case 'strength': return r.strength
      case 'change': return r.change
      default: return r.traded
    }
  }
  const sorted = $derived.by(() => {
    const list = [...rows]
    const dir = descending ? -1 : 1
    return list.sort((a, b) => {
      const x = sortKey(a), y = sortKey(b)
      if (x == null || y == null) return x == null ? (y == null ? 0 : 1) : -1
      if (typeof x === 'string' && typeof y === 'string') return dir * x.localeCompare(y, locale())
      return dir * ((x as number) - (y as number))
    })
  })
  const ranked = $derived(rows.filter(r => r.strength != null).sort((a, b) => b.strength! - a.strength!))
  const leaders = $derived(ranked.filter(r => r.strength! > 0).slice(0, 8))
  const laggards = $derived(ranked.filter(r => r.strength! < 0).reverse().slice(0, 8))
  const pageRows = $derived(sorted.slice(page * 15, page * 15 + 15))

  function setSort(key: string) {
    if (sort === key) descending = !descending
    else { sort = key; descending = key !== 'name' }
    page = 0
  }
  function arrow(key: string) {
    return sort === key ? (descending ? ' ▼' : ' ▲') : ''
  }
  function filtersChanged() {
    page = 0
    selected = -1
  }

  function applyPreset(p: Preset) {
    category = p.category
    base = p.base
    span = p.window
    metric = p.metric
    minTraded = p.minTraded
    sort = p.sort
    descending = p.sort !== 'name'
    presetName = p.name
    day = -1
    filtersChanged()
  }
  async function store(list: Preset[]) {
    presetError = ''
    try {
      presets = (await EconomyService.SaveEconomyPresets(list)) as Preset[]
    } catch {
      presetError = t('economy.presetFailed')
    }
  }
  function savePreset() {
    const name = presetName.trim()
    if (!name) return
    const exists = presets.some(p => p.name === name)
    if (!exists && presets.length >= presetLimit) {
      presetError = t('economy.presetFull', presetLimit)
      return
    }
    const p: Preset = { name, category, minTraded: Math.max(0, Number(minTraded) || 0), sort, base, window: span, metric }
    void store(exists ? presets.map(x => (x.name === name ? p : x)) : [...presets, p])
  }
  function deletePreset(name: string) {
    void store(presets.filter(p => p.name !== name))
  }

  function detailPath(values: number[], w: number, h: number) {
    const valid = values.filter(v => v > 0)
    if (!valid.length) return ''
    const lo = Math.min(...valid), hi = Math.max(...valid)
    return values.map((v, i) => {
      if (!(v > 0)) return ''
      const x = 10 + (i * (w - 20)) / Math.max(values.length - 1, 1)
      const y = hi === lo ? h / 2 : h - 6 - ((v - lo) / (hi - lo)) * (h - 12)
      return (i && values[i - 1] > 0 ? 'L' : 'M') + x.toFixed(1) + ',' + y.toFixed(1)
    }).join(' ')
  }
</script>

<div class="market">
  <div class="controls">
    <label>{t('economy.category')}
      <select bind:value={category} onchange={filtersChanged}>
        {#each categories as c}<option value={c}>{t('economy.cat.' + c)}</option>{/each}
      </select>
    </label>
    <label>{t('economy.base')}
      <select bind:value={base} onchange={filtersChanged}>
        <option value="divine">{t('economy.baseDivine')}</option>
        <option value="exalted">{t('economy.baseExalted')}</option>
        <option value="median">{t('economy.baseMedian')}</option>
      </select>
    </label>
    <div class="seg"><Segmented small options={[{ value: 1, label: t('economy.h24') }, { value: 3, label: t('economy.h72') }]} bind:value={span} onchange={filtersChanged} /></div>
    {#if mode === 'map'}
      <div class="seg"><Segmented small options={[{ value: 'value', label: t('economy.sizeValue') }, { value: 'quantity', label: t('economy.sizeQuantity') }]} bind:value={metric} /></div>
    {/if}
    <label>{t('economy.minTraded')}
      <input type="number" min="0" step="10" bind:value={minTraded} onchange={filtersChanged} />
    </label>
    <label>{t('economy.sort')}
      <select bind:value={sort} onchange={() => { descending = sort !== 'name'; page = 0 }}>
        <option value="value">{t('economy.sortValue')}</option>
        <option value="strength">{t('economy.sortStrength')}</option>
        <option value="change">{t('economy.sortChange')}</option>
        <option value="day">{t('economy.h24')}</option>
        <option value="three">{t('economy.h72')}</option>
        <option value="price">{t('economy.sortPrice')}</option>
        <option value="name">{t('economy.sortName')}</option>
      </select>
    </label>
  </div>

  <details class="presets">
    <summary>{t('economy.presets')} <span>{presets.length}/{presetLimit}</span></summary>
    <div class="preset-list">
      {#each presets as p (p.name)}
        <span class="chip"><button type="button" onclick={() => applyPreset(p)}>{p.name}</button><button type="button" class="x" aria-label={t('economy.presetDelete', p.name)} onclick={() => deletePreset(p.name)}>×</button></span>
      {:else}<small>{t('economy.presetNone')}</small>{/each}
    </div>
    <div class="preset-save">
      <input type="text" maxlength="40" placeholder={t('economy.presetName')} bind:value={presetName} />
      <button type="button" onclick={savePreset} disabled={!presetName.trim()}>{t('economy.presetSave')}</button>
    </div>
    {#if presetError}<p role="alert">{presetError}</p>{/if}
  </details>

  {#if failed}<p role="alert">{t('economy.marketFailure')}</p>
  {:else if !result}<p role="status">{t('economy.loading')}</p>
  {:else if view}
    <div class="summary">
      <span>{t('economy.asOf', dateLabel(days[view.dayIndex]))}</span>
      {#if divine > 0}<span>1 div = {num(divine)} ex</span>{/if}
      <span>{t('economy.tradedTotal')} {divine > 0 ? num(inDivine(view.traded, divine)) + ' div' : num(view.traded) + ' ex'}</span>
      <span class="up" style:color={changeColour(10, scheme)}>{t('economy.up', view.up)}</span>
      <span class="down" style:color={changeColour(-10, scheme)}>{t('economy.down', view.down)}</span>
      {#if base === 'median' && view.median != null}<span>{t('economy.medianIs', pct(view.median))}</span>{/if}
    </div>
    {#if days.length > 1}
      <label class="days">{t('economy.replayWeek')}
        <input type="range" min="0" max={days.length - 1} value={view.dayIndex} oninput={e => { day = Number((e.currentTarget as HTMLInputElement).value); selected = -1 }} />
        <span>{dateLabel(days[view.dayIndex])}</span>
        {#if day !== -1}<button type="button" onclick={() => (day = -1)}>{t('economy.latest')}</button>{/if}
      </label>
    {/if}

    {#if mode === 'map'}
      {#if view.tiles?.length}
        <EconomyTreemap tiles={view.tiles} {rows} {items} {divine} {scheme} {metric} window={span} {selected} onselect={i => (selected = selected === i ? -1 : i)} />
        <div class="legend">
          {#each [-10, -5, -2, 0, 2, 5, 10] as c}<span style:background={changeColour(c, scheme)}>{c > 0 ? '+' : ''}{c}%</span>{/each}
          <button type="button" class="link" onclick={() => { scheme = scheme === 'kr' ? 'global' : 'kr'; saveScheme(scheme) }}>{scheme === 'kr' ? t('economy.schemeKr') : t('economy.schemeGlobal')}</button>
        </div>
        <small>{t('economy.mapHint')}</small>
      {:else}<p>{t('economy.empty')}</p>{/if}
      {#if selected >= 0 && items[selected]}
        {@const item = items[selected]}
        {@const row = rows.find(r => r.index === selected)}
        {@const peak = Math.max(...item.volumes, 1)}
        <section class="detail" aria-label={itemName(item)}>
          <div class="detail-head"><strong>{itemName(item)}</strong><button type="button" onclick={() => (selected = -1)}>{t('economy.close')}</button></div>
          {#if row}<p>{t('economy.price')} {num(row.price)} ex · {t('economy.h24')} {pct(row.day)} · {t('economy.h72')} {pct(row.three)} · {t('economy.changeEx')} {pct(row.change)}</p>{/if}
          <svg viewBox="0 0 400 120" role="img" aria-label={t('economy.history')}>
            {#each item.volumes as v, i}
              {@const x = 10 + (i * 380) / Math.max(item.volumes.length - 1, 1)}
              <rect x={x - 12} y={120 - (v / peak) * 40} width="24" height={(v / peak) * 40} class="vol"><title>{dateLabel(days[i])} · {t('economy.quantity')} {num(v)}</title></rect>
            {/each}
            <path d={detailPath(item.prices, 400, 80)} />
            {#each item.prices as p, i}{#if p > 0}
              {@const valid = item.prices.filter(v => v > 0)}
              {@const lo = Math.min(...valid)}
              {@const hi = Math.max(...valid)}
              <circle cx={10 + (i * 380) / Math.max(item.prices.length - 1, 1)} cy={hi === lo ? 40 : 74 - ((p - lo) / (hi - lo)) * 68} r="3"><title>{dateLabel(days[i])} · {num(p)} ex</title></circle>
            {/if}{/each}
          </svg>
          <div class="axis"><span>{dateLabel(days[0])}</span><span>{dateLabel(days[days.length - 1])}</span></div>
          <small>{t('economy.historyHint')}</small>
        </section>
      {/if}
    {:else}
      <div class="lists">
        <section><h3>{t('economy.leaders')}</h3>
          <ol>{#each leaders as r, i (r.index)}<li><span>{i + 1}. {itemName(items[r.index])}</span><b style:color={changeColour(10, scheme)}>{pct(r.strength)}</b></li>{:else}<li>—</li>{/each}</ol>
        </section>
        <section><h3>{t('economy.laggards')}</h3>
          <ol>{#each laggards as r, i (r.index)}<li><span>{i + 1}. {itemName(items[r.index])}</span><b style:color={changeColour(-10, scheme)}>{pct(r.strength)}</b></li>{:else}<li>—</li>{/each}</ol>
        </section>
      </div>
      {#if sorted.length}
        <div class="table-wrap"><table>
          <thead><tr>
            <th><button type="button" onclick={() => setSort('name')}>{t('economy.item')}{arrow('name')}</button></th>
            <th><button type="button" onclick={() => setSort('price')}>{t('economy.price')} (ex){arrow('price')}</button></th>
            <th><button type="button" onclick={() => setSort('day')}>{t('economy.h24')}{arrow('day')}</button></th>
            <th><button type="button" onclick={() => setSort('three')}>{t('economy.h72')}{arrow('three')}</button></th>
            <th><button type="button" onclick={() => setSort('value')}>{t('economy.traded')}{arrow('value')}</button></th>
          </tr></thead>
          <tbody>{#each pageRows as r (r.index)}
            <tr><th scope="row">{itemName(items[r.index])}</th><td>{num(r.price)}</td>
              <td style:color={r.day ? changeColour(r.day > 0 ? 10 : -10, scheme) : ''}>{pct(r.day)}</td>
              <td style:color={r.three ? changeColour(r.three > 0 ? 10 : -10, scheme) : ''}>{pct(r.three)}</td>
              <td>{divine > 0 ? num(inDivine(r.traded, divine)) + ' div' : num(r.traded) + ' ex'}</td></tr>
          {/each}</tbody>
        </table></div>
        {#if sorted.length > 15}<div class="paging"><button disabled={page === 0} onclick={() => page--}>{t('economy.prev')}</button><span>{page + 1} / {Math.ceil(sorted.length / 15)}</span><button disabled={(page + 1) * 15 >= sorted.length} onclick={() => page++}>{t('economy.next')}</button></div>{/if}
      {:else}<p>{t('economy.empty')}</p>{/if}
      <small>{t('economy.strengthHint')}</small>
    {/if}
    <small>poe2scout · {t('economy.updated', new Date(result.updated).toLocaleString(locale()))}{#if view.truncated} · {t('economy.truncated')}{/if}</small>
    {#if result.updated !== result.attempt}<p>{t('economy.stale')}</p>{/if}
  {/if}
</div>

<style>
  .market {display:grid;gap:10px;min-width:0}
  .controls {display:flex;flex-wrap:wrap;gap:8px;align-items:end}
  .controls label {display:grid;gap:2px;font-size:11px;color:var(--text-2)}
  .controls input[type=number] {width:90px}
  .seg {min-width:150px}
  .presets summary {cursor:pointer;color:var(--text-2);font-size:12px}
  .presets summary span {margin-left:4px}
  .preset-list {display:flex;flex-wrap:wrap;gap:6px;margin:6px 0}
  .chip {display:inline-flex;border:1px solid var(--line-strong);border-radius:var(--radius-sm);overflow:hidden}
  .chip button {border:0;background:var(--sunk);padding:3px 8px;font-size:12px}
  .chip .x {color:var(--text-2);border-left:1px solid var(--line)}
  .preset-save {display:flex;gap:6px}
  .preset-save input {flex:1;min-width:0}
  .summary {display:flex;flex-wrap:wrap;gap:4px 12px;font-size:12px;color:var(--text-2);font-variant-numeric:tabular-nums}
  .days {display:flex;align-items:center;gap:8px;font-size:12px;color:var(--text-2)}
  .days input {flex:1}
  .legend {display:flex;flex-wrap:wrap;gap:2px;align-items:center;font-size:11px}
  .legend span {padding:2px 6px;color:#f2ede4;min-width:38px;text-align:center}
  .link {margin-left:auto;background:none;border:0;color:var(--text-2);text-decoration:underline;font-size:11px}
  small {color:var(--text-2);font-size:11px}
  .detail {display:grid;gap:4px;padding:8px;border:1px solid var(--line);border-radius:var(--radius-sm)}
  .detail-head {display:flex;justify-content:space-between;align-items:center}
  .detail-head strong {color:var(--gold-bright)}
  .detail p {margin:0;font-size:12px}
  .detail svg {width:100%;height:auto}
  .detail path {fill:none;stroke:var(--gold-bright);stroke-width:2}
  .detail circle {fill:var(--gold-bright)}
  .vol {fill:var(--line-strong)}
  .axis {display:flex;justify-content:space-between;font-size:11px;color:var(--text-2)}
  .lists {display:grid;grid-template-columns:1fr 1fr;gap:10px}
  h3 {margin:0 0 4px;font-size:13px;color:var(--gold-bright)}
  ol {margin:0;padding:0;list-style:none;font-size:12px}
  li {display:flex;justify-content:space-between;gap:6px}
  li b {font-variant-numeric:tabular-nums}
  .table-wrap {overflow-x:auto}
  table {width:100%;border-collapse:collapse;font-size:12px;font-variant-numeric:tabular-nums}
  th,td {padding:5px 4px;border-bottom:1px solid var(--line);text-align:right;white-space:nowrap}
  th:first-child {text-align:left;white-space:normal}
  thead button {background:none;border:0;padding:0;color:var(--text-2);font:inherit;cursor:pointer}
  .paging {display:flex;justify-content:flex-end;align-items:center;gap:8px}
  .paging span {color:var(--text-2);font-size:11px}
</style>
