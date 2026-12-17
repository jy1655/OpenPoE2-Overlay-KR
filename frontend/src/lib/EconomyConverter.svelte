<script lang="ts">
  // The economy tab's converter and arbitrage hints (Arbiter's idea). The
  // converter uses the same poe2scout prices as the rates table; the hints
  // come from the filter's price snapshot, whose Currency Exchange markets
  // are averages of completed trades: indicative only, never an offer.
  import { Call } from '@wailsio/runtime'
  import { currency } from '../../../docs/ko/glossary.json'
  import { EconomyService } from '../../bindings/poe2filter/internal/app'
  import type { ArbitrageView } from '../../bindings/poe2filter/internal/app/models'
  import { currentLang, locale, t } from './i18n.svelte'
  import { convert, pairRates, rounded } from './exchangeCalc'
  import { marketName } from './marketName'

  let { league }: { league: string } = $props()
  type Item = { id: number; key: string; name: string; korean?: string; category: string; price: number }
  const names = new Map(Object.values(currency).map((i) => [i.id, i.ko]))
  const major = ['divine', 'exalted', 'chaos', 'annul', 'alch', 'regal', 'vaal', 'gcp', 'artificers', 'mirror']

  let items = $state<Item[]>([])
  let failed = $state(false)
  let amount = $state(1)
  let from = $state('divine')
  let to = $state('exalted')
  let threshold = $state(5)
  let arbitrage = $state<ArbitrageView | null>(null)
  let arbitrageFailed = $state(false)

  $effect(() => {
    const selected = league
    let active = true
    failed = false
    Call.ByName('poe2filter/internal/app.EconomyService.EconomyCatalog', selected)
      .then((r) => { if (active) items = ((r as { data: Item[] }).data ?? []).filter((i) => i.price > 0) })
      .catch(() => { if (active) failed = true })
    return () => { active = false }
  })

  function loadArbitrage() {
    arbitrageFailed = false
    EconomyService.ExchangeArbitrage(Number(threshold) || 0).then((v) => (arbitrage = v)).catch(() => (arbitrageFailed = true))
  }
  $effect(() => { loadArbitrage() })

  const label = (i: { key: string; name: string; korean?: string }) => marketName(i, currentLang(), names)
  const choices = $derived(items.filter((i) => major.includes(i.key) || i.category === 'currency')
    .sort((a, b) => {
      const ma = major.indexOf(a.key), mb = major.indexOf(b.key)
      if (ma >= 0 || mb >= 0) return (ma < 0 ? 99 : ma) - (mb < 0 ? 99 : mb)
      return label(a).localeCompare(label(b), locale())
    }))
  const price = (key: string) => items.find((i) => i.key === key)?.price ?? 0
  const result = $derived(convert(Number(amount), price(from), price(to)))
  const rates = $derived(pairRates(price(from), price(to)))
  const fmt = (v: number) => rounded(v).toLocaleString(locale(), { maximumFractionDigits: 8 })
  const nameOf = (key: string) => { const i = items.find((x) => x.key === key); return i ? label(i) : key }
  const baseName = (base: string) => (currentLang() === 'ko' && names.get(base)) || t('economy.' + base)
  const cycleItem = (c: { item: string; korean?: string }) => (currentLang() === 'ko' && c.korean) || c.item
  function swap() { [from, to] = [to, from] }
</script>

<section class="converter">
  <h3>{t('xc.title')}</h3>
  {#if failed}<p role="alert">{t('economy.failure')}</p>
  {:else if !items.length}<p role="status">{t('economy.loading')}</p>
  {:else}
    <div class="row">
      <input type="number" min="0" step="any" aria-label={t('xc.amount')} bind:value={amount} />
      <select aria-label={t('xc.from')} bind:value={from}>{#each choices as i (i.key)}<option value={i.key}>{label(i)}</option>{/each}</select>
      <button type="button" title={t('xc.swap')} aria-label={t('xc.swap')} onclick={swap}>⇄</button>
      <select aria-label={t('xc.to')} bind:value={to}>{#each choices as i (i.key)}<option value={i.key}>{label(i)}</option>{/each}</select>
    </div>
    <p class="answer">{#if result !== null}= <strong>{fmt(result)}</strong> {nameOf(to)}{:else}{t('xc.noPrice')}{/if}</p>
    {#if rates}<small>1 {nameOf(from)} = {fmt(rates.forward)} {nameOf(to)} · 1 {nameOf(to)} = {fmt(rates.back)} {nameOf(from)}</small>{/if}
    <small>{t('xc.source')}</small>
  {/if}

  <h3>{t('xc.arbTitle')}</h3>
  <p class="warn">{t('xc.arbWarn')}</p>
  <div class="row">
    <label>{t('xc.threshold')} <input type="number" min="0" max="500" step="1" bind:value={threshold} /> %</label>
    <button type="button" onclick={loadArbitrage}>{t('xc.refresh')}</button>
  </div>
  {#if arbitrageFailed}<p role="alert">{t('economy.failure')}</p>
  {:else if !arbitrage}<p role="status">{t('economy.loading')}</p>
  {:else if !arbitrage.updated || arbitrage.updated.startsWith('0001')}<p>{t('xc.noSnapshot')}</p>
  {:else if !arbitrage.paired}<p>{t('xc.noMarkets')}</p>
  {:else if !arbitrage.cycles?.length}<p>{t('xc.none', threshold)}</p>
  {:else}
    <div class="table-wrap"><table>
      <thead><tr><th>{t('xc.cycle')}</th><th>{t('xc.gain')}</th><th>{t('xc.buySell')}</th><th>{t('xc.units')}</th></tr></thead>
      <tbody>{#each arbitrage.cycles as c, i (i)}
        <tr>
          <th scope="row">{baseName(c.from)} → {cycleItem(c)} → {baseName(c.via)} → {baseName(c.from)}</th>
          <td><strong>+{(c.gain * 100).toLocaleString(locale(), { maximumFractionDigits: 1 })}%</strong></td>
          <td>{fmt(c.buyEx)} / {fmt(c.sellEx)}</td>
          <td>{Math.round(c.units).toLocaleString(locale())}</td>
        </tr>
      {/each}</tbody>
    </table></div>
    <small>{t('xc.arbSource', new Date(arbitrage.updated).toLocaleString(locale()))}</small>
  {/if}
</section>

<style>
  .converter { display:grid; gap:8px; min-width:0; }
  h3 { margin:6px 0 0; font:600 15px var(--serif); color:var(--gold-bright); }
  .row { display:flex; align-items:center; gap:6px; flex-wrap:wrap; }
  .row input[type=number] { width:110px; }
  .row select { flex:1; min-width:120px; }
  .answer { margin:0; font-size:16px; }
  small { color:var(--text-2); font-size:11px; }
  .warn { margin:0; padding:6px 8px; border:1px solid var(--ui-line-strong,#766b4f); border-radius:3px; color:var(--text-2); font-size:12px; }
  .table-wrap { overflow-x:auto; }
  table { width:100%; border-collapse:collapse; font-size:12px; font-variant-numeric:tabular-nums; }
  th, td { padding:6px 4px; border-bottom:1px solid var(--line); text-align:right; }
  th:first-child { text-align:left; font-weight:normal; }
  thead th { color:var(--text-2); font-weight:500; }
</style>
