<script lang="ts">
  import { onMount } from 'svelte'
  import { EconomyService } from '../../bindings/poe2filter/internal/app'
  import { categories, dateLabel, itemName, num, pct, type MarketView, type Result } from './economyMarket'
  import { locale, t } from './i18n.svelte'
  import { divineChange, offsetDate, rankMarket, type CategoryRecord } from './economyRanking'

  let { league }: { league: string } = $props()
  let records = $state.raw<Record<string, CategoryRecord>>({})
  let incomplete = $state<string[]>([])
  let stale = $state(false)
  let loading = $state(true)
  let tick = $state(0)
  let selected = $state('')
  let category = $state('currency')
  let page = $state(0)
  onMount(() => {
    const timer = setInterval(() => tick++, 3600000)
    return () => clearInterval(timer)
  })
  $effect(() => {
    const serverLeague = league
    tick
    let active = true
    loading = true
    async function load() {
      const data: Record<string, CategoryRecord> = {}, partial: string[] = []
      let cached = false
      for (const key of categories) {
        if (!active) return
        try {
          const r = await EconomyService.EconomyMarket(serverLeague, key, { day: -1, window: 1, base: 'exalted', metric: 'value', minTraded: 0, top: 1, width: 1, height: 1 }) as Result<MarketView>
          data[key] = { ...r.data, coveredThrough: r.data.truncated ? undefined : r.updated.slice(0, 10) }
          if (r.data.truncated) partial.push(key)
          if (r.updated !== r.attempt) cached = true
        } catch { partial.push(key) }
      }
      if (active) { records = data; incomplete = partial; stale = cached; loading = false }
    }
    void load()
    return () => { active = false }
  })

  const last = $derived(Object.values(records).flatMap(record => record.days?.slice(-1).map(d => d.slice(0,10)) ?? []).sort().at(-1) ?? '')
  const first = $derived(last ? offsetDate(last, -7) : '')
  const day = $derived(selected >= first && selected <= last && selected ? selected : last)
  const daily = $derived(day ? rankMarket(records, day) : null)
  const weekStart = $derived(last ? offsetDate(last, -6) : '')
  const week = $derived(last ? rankMarket(records, last, 7) : null)
  const change = $derived(last ? divineChange(records.currency, offsetDate(last, -7), last) : null)
  const rows = $derived(daily?.byCategory.get(category) ?? [])
  const pages = $derived(Math.max(1, Math.ceil(rows.length / 15)))
  const shown = $derived(Math.min(page, pages - 1))
  function share(n: number) {
    return (n / 100).toLocaleString(locale(), { style: 'percent', maximumFractionDigits: 1 })
  }
  function delta(n: number | null) {
    return n == null ? '—' : t('economy.points', n.toLocaleString(locale(), { maximumFractionDigits: 1, signDisplay: 'exceptZero' }))
  }
</script>
<div class="ranking">
  {#if loading}<p role="status">{t('economy.rankLoading')}</p>
  {:else if !daily || !week}<p role="alert">{t('economy.marketFailure')}</p>
  {:else}
    {#if incomplete.length}<small>{t('economy.rankPartial', incomplete.map(key => t('economy.cat.' + key)).join(', '))}</small>{/if}
    {#if stale}<small>{t('economy.stale')}</small>{/if}
    <section>
      <h3>{t('economy.weekSummary')} · {dateLabel(weekStart)} – {dateLabel(last)}</h3>
      {#if week.categories[0] && week.leader}
        <p>{t('economy.weekLeaders', t('economy.cat.' + week.categories[0].entry), share(week.categories[0].share), itemName(week.leader.entry), num(week.leader.value))} {#if change != null}{t('economy.weekFX', pct(change))}{/if}</p>
      {:else}<p>{t('economy.insufficient')}</p>{/if}
      <small>{t('economy.rankCoverage', week.covered, categories.length)}</small>
    </section>
    <div class="controls">
      <label>{t('economy.view.rankings')} (UTC)
        <input type="date" value={day} min={first} max={last} onchange={e => { selected = e.currentTarget.value; page = 0 }} />
      </label>
      <button disabled={day <= first} onclick={() => { selected = offsetDate(day, -1); page = 0 }}>{t('economy.prev')}</button>
      <button disabled={day >= last} onclick={() => { selected = offsetDate(day, 1); page = 0 }}>{t('economy.next')}</button>
    </div>
    <h3>{t('economy.categoryShare')}</h3>
    <small>{t('economy.rankBasis')} {t('economy.rankCoverage', daily.covered, categories.length)}</small>
    {#if daily.categories.length}
      <table>
        <thead><tr><th>{t('economy.category')}</th><th>{t('economy.sortValue')} (ex)</th><th>{t('economy.share')}</th><th>{t('economy.shareChange')}</th></tr></thead>
        <tbody>{#each daily.categories as row, i}<tr><th scope="row">{i + 1}. {t('economy.cat.' + row.entry)}</th><td>{num(row.value)}</td><td>{share(row.share)}</td><td>{delta(row.delta)}</td></tr>{/each}</tbody>
      </table>
    {:else}<p>{t('economy.replayEmpty')}</p>{/if}
    <label>{t('economy.itemShare')}
      <select bind:value={category} onchange={() => (page = 0)}>
        {#each categories as key}<option value={key}>{t('economy.cat.' + key)}</option>{/each}
      </select>
    </label>
    {#if rows.length}
      <table>
        <thead><tr><th>{t('economy.item')}</th><th>{t('economy.sortValue')} (ex)</th><th>{t('economy.share')}</th><th>{t('economy.shareChange')}</th></tr></thead>
        <tbody>{#each rows.slice(shown * 15, shown * 15 + 15) as row, i}<tr><th scope="row">{shown * 15 + i + 1}. {itemName(row.entry)}</th><td>{num(row.value)}</td><td>{share(row.share)}</td><td>{delta(row.delta)}</td></tr>{/each}</tbody>
      </table>
      {#if pages > 1}<div class="controls"><button disabled={!shown} onclick={() => (page = shown - 1)}>{t('economy.prev')}</button>{shown + 1} / {pages}<button disabled={shown === pages - 1} onclick={() => (page = shown + 1)}>{t('economy.next')}</button></div>{/if}
    {:else}<p>{t('economy.replayEmpty')}</p>{/if}
  {/if}
</div>
<style>
  .ranking {display:grid;gap:8px;min-width:0}
  h3 {margin:4px 0;font:600 15px var(--serif);color:var(--gold-bright)}
  p {margin:4px 0}
  small {color:var(--text-2)}
  .controls,label {display:flex;flex-wrap:wrap;align-items:center;gap:8px}
  table {width:100%;border-collapse:collapse;font-size:12px;font-variant-numeric:tabular-nums}
  th,td {text-align:right;border-bottom:1px solid var(--line);padding:4px}
  th:first-child {text-align:left}
</style>
