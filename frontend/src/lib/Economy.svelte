<script lang="ts">
  import { EconomyService } from '../../bindings/poe2filter/internal/app'
  import { onMount } from 'svelte'
  import { names } from './economyMarket'
  import { marketName } from './marketName'
  import { currentLang, locale, t } from './i18n.svelte'
  import Segmented from './Segmented.svelte'
  import EconomyMarket from './EconomyMarket.svelte'
  import EconomyRankings from './EconomyRankings.svelte'
  import EconomyTimeline from './EconomyTimeline.svelte'
  import EconomyConverter from './EconomyConverter.svelte'

  let { league, unit }: { league: string; unit: string } = $props()
  type Item = { id: number; key: string; name: string; korean?: string; category: string; price: number }
  type Series = { daily: number[]; day: number | null; week: number | null; trend: number | null; span: number }
  type Result<T> = { data: T; updated: string; attempt: string }
  const major = ['divine', 'exalted', 'chaos', 'annul', 'alch', 'regal', 'vaal', 'gcp', 'artificers', 'mirror']
  const categories = ['major', 'currency', 'ritual', 'essences', 'runes', 'fragments', 'all']
  let view = $state<'rates' | 'map' | 'strength' | 'timeline' | 'rankings' | 'convert'>('rates')
  let category = $state('major')
  let query = $state('')
  let page = $state(0)
  let tick = $state(0)
  let catalog = $state<Result<Item[]> | null>(null)
  let failed = $state(false)
  let histories = $state<Record<number, Result<Series> | null>>({})
  onMount(() => {
    const timer = setInterval(() => tick++, 3600000)
    return () => clearInterval(timer)
  })

  $effect(() => {
    const selected = league
    if (view !== 'rates') return
    tick
    let active = true
    catalog = null
    failed = false
    page = 0
    EconomyService.EconomyCatalog(selected).then(result => {
      if (active) catalog = result as Result<Item[]>
    }).catch(() => { if (active) failed = true })
    return () => { active = false }
  })

  function name(item: Item) {
    return marketName(item, currentLang(), names)
  }
  const filtered = $derived.by(() => {
    const needle = query.trim().toLowerCase()
    const list = (catalog?.data ?? []).filter(i =>
      (category === 'all' || (category === 'major' ? major.includes(i.key) : i.category === category)) &&
      [i.name, i.key, names.get(i.key) || '', i.korean || ''].some(s => s.toLowerCase().includes(needle)))
    return list.sort((a,b) => category === 'major' ? major.indexOf(a.key) - major.indexOf(b.key) : name(a).localeCompare(name(b), locale()))
  })
  const visible = $derived(filtered.slice(page * 10, page * 10 + 10))
  const denom = $derived(catalog?.data.find(i => i.key === unit)?.price ?? 0)
  $effect(() => {
    if (view !== 'rates') return
    const rows = visible
    const selected = league, reference = unit
    let active = true
    histories = {}
    async function load() {
      for (const item of rows) {
        if (!active) return
        let history: Result<Series> | null = null
        try {
          history = await EconomyService.EconomyHistory(selected, item.id, reference) as Result<Series>
        } catch { /* A row can fail independently of the catalog. */ }
        if (active) histories[item.id] = history
      }
    }
    void load()
    return () => { active = false }
  })

  function pct(value: number | null | undefined) {
    return value == null ? '—' : value.toLocaleString(locale(), { maximumFractionDigits: 1, signDisplay: 'exceptZero' }) + '%'
  }
  function plot(values: number[]) {
    const valid = values.filter(v => v > 0)
    const lo = Math.min(...valid), hi = Math.max(...valid)
    return values.map((v,i) => {
      if (!v) return ''
      const y = hi === lo ? 14 : 25 - (v-lo)/(hi-lo)*22
      const x = 2 + i*12
      return (i && values[i-1] ? 'L' : 'M') + x + ',' + y + ' l0.1,0'
    }).join(' ')
  }
</script>

<section class="economy">
  <div class="heading"><h2>{t('economy.view.' + view)}</h2><span>{league}</span></div>
  <Segmented options={[
    { value: 'rates', label: t('economy.view.rates') },
    { value: 'map', label: t('economy.view.map') },
    { value: 'strength', label: t('economy.view.strength') },
    { value: 'timeline', label: t('economy.view.timeline') },
    { value: 'rankings', label: t('economy.view.rankings') },
    { value: 'convert', label: t('economy.view.convert') },
  ]} bind:value={view} />
  {#if view === 'map' || view === 'strength'}
    {#key league}<EconomyMarket {league} mode={view} />{/key}
  {:else if view === 'timeline'}
    {#key league}<EconomyTimeline {league} />{/key}
  {:else if view === 'rankings'}
    {#key league}<EconomyRankings {league} />{/key}
  {:else if view === 'convert'}
    {#key league}<EconomyConverter {league} />{/key}
  {:else}
  <div class="controls">
    <select aria-label={t('economy.category')} bind:value={category} onchange={() => page = 0}>
      {#each categories as c}<option value={c}>{t('economy.' + c)}</option>{/each}
    </select>
    <input type="search" aria-label={t('economy.search')} placeholder={t('economy.search')} bind:value={query} oninput={() => page = 0} />
  </div>
  {#if failed}<p role="alert">{t('economy.failure')}</p>
  {:else if !catalog}<p role="status">{t('economy.loading')}</p>
  {:else}
    <small>poe2scout · {t('economy.updated', new Date(catalog.updated).toLocaleString(locale()))}</small>
    {#if catalog.updated !== catalog.attempt}<p>{t('economy.stale')}</p>{/if}
    {#if filtered.length}
      <div class="table-wrap"><table>
        <thead><tr><th>{t('economy.item')}</th><th>{t('economy.' + unit)}</th><th>{t('economy.day')}</th><th>{t('economy.week')}</th><th>{t('economy.chart')}</th><th>{t('economy.trend')}</th></tr></thead>
        <tbody>{#each visible as item (item.id)}
          {@const result = histories[item.id]}
          {@const s = result?.data}
          {@const price = denom > 0 && item.price > 0 ? item.price / denom : s?.daily[7] || 0}
          <tr><th scope="row">{name(item)}</th>
            <td>{price > 0 ? price.toLocaleString(locale(), {maximumSignificantDigits: 4}) : '—'}</td>
            <td>{pct(s?.day)}</td><td>{pct(s?.week)}</td>
            <td>{#if s?.daily.some(v => v > 0)}
              <svg viewBox="0 0 88 28" role="img" aria-label={t('economy.chart') + ' · ' + name(item)}><title>{s.daily.map(v => v > 0 ? v.toLocaleString(locale(), {maximumSignificantDigits: 4}) : '—').join(' · ')}</title><path d={plot(s.daily)}/></svg>
            {:else}—{/if}</td>
            <td>{#if result === undefined}…
              {:else if result === null}{t('economy.unavailable')}
              {:else if s?.trend == null}{t('economy.insufficient')}
              {:else}<strong>{s.trend > 0 ? '↑' : s.trend < 0 ? '↓' : '→'} {pct(s.trend)}</strong><small>{t('economy.window', s.span)}</small>{/if}
              {#if result && result.updated !== result.attempt}<small>{t('economy.cached', new Date(result.updated).toLocaleString(locale()))}</small>{/if}
            </td></tr>
        {/each}</tbody>
      </table></div>
      {#if filtered.length > 10}<div class="paging"><button disabled={page===0} onclick={() => page--}>{t('economy.prev')}</button><span>{page+1} / {Math.ceil(filtered.length/10)}</span><button disabled={(page+1)*10 >= filtered.length} onclick={() => page++}>{t('economy.next')}</button></div>{/if}
      <small>{t('economy.method')}</small>
    {:else}<p>{t('economy.empty')}</p>{/if}
  {/if}
  {/if}
</section>

<style>
  .economy {display:grid;gap:10px;min-width:0}
  .economy > :global(.seg) {flex-wrap:wrap}
  .heading,.controls,.paging {display:flex;align-items:center;gap:8px}
  .heading {justify-content:space-between}
  h2 {margin:0;font:600 18px var(--serif);color:var(--gold-bright)}
  small,.heading span,.paging span {color:var(--text-2);font-size:11px}
  input {min-width:0;flex:1}
  .table-wrap {overflow-x:auto}
  table {width:100%;border-collapse:collapse;font-size:12px;font-variant-numeric:tabular-nums}
  th,td {padding:6px 4px;border-bottom:1px solid var(--line);text-align:right}
  th:first-child {text-align:left}
  td {white-space:nowrap}
  thead th {color:var(--text-2);font-weight:500}
  svg {display:block;width:64px;margin-left:auto}
  path {fill:none;stroke:var(--gold-bright);stroke-width:2;stroke-linecap:round}
  td small {display:block}
  .paging {justify-content:flex-end}
</style>
