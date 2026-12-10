<script lang="ts">
  import { TradeService } from '../../bindings/poe2filter/internal/app'
  import type { Report } from '../../bindings/poe2filter/internal/tradehistory/models'
  import { t, locale } from './i18n.svelte'
  import { currencyInfo } from './currencies.svelte'

  let { current, revision }: { current: string; revision: object } = $props()
  let league = $state(''), from = $state(''), to = $state('')
  let weekly = $state(false), report = $state<Report>(), error = $state('')
  $effect(() => {
    void revision
    let active = true
    error = ''
    const result = TradeService.GetSalesReport(league || current, from, to)
    result.then(r => { if (active) { report = r; error = ''; if (league && !(r.leagues ?? []).includes(league)) league = '' } })
      .catch(e => { if (active) { report = undefined; error = String(e) } })
    return () => { active = false }
  })
  const buckets = $derived((weekly ? report?.weeks : report?.days) ?? [])
  const total = $derived(buckets.at(-1)?.cumulative ?? 0)
  const stamp = (date: string) => Date.parse(date)
  const points = $derived.by(() => {
    if (!buckets.length) return ''
    const first = stamp(buckets[0].date), span = stamp(buckets[buckets.length-1].date) - first
    return ['4,96', ...buckets.map(p =>
      `${span ? 4 + 492 * (stamp(p.date)-first)/span : 496},${96 - 92*p.cumulative/(total || 1)}`)].join(' ')
  })
  const fmt = (n: number) => n.toLocaleString(locale(), {maximumFractionDigits: 2})
  const unit = $derived(report && (currencyInfo(report.unit)?.text || t('selling.unit.' + report.unit)))
</script>

<section class="report">
  <div class="head"><h2>{t('selling.report')}</h2>
    <label>{t('tracker.league')} <select bind:value={league}><option value="">{current}</option>
      {#each (report?.leagues ?? []).filter(l => l !== current) as l}<option value={l}>{l}</option>{/each}
    </select></label>
    <label>{t('selling.from')} <input type="date" bind:value={from} max={to || undefined} /></label>
    <label>{t('selling.to')} <input type="date" bind:value={to} min={from || undefined} /></label>
  </div>
  <div class="head"><label>{t('selling.period')} <select bind:value={weekly}><option value={false}>{t('selling.day')}</option><option value={true}>{t('selling.week')}</option></select></label>
    <strong>{t('selling.cumulative')} · {fmt(total)} {unit ?? ''}</strong>
  </div>
  {#if error}<p role="alert">{error}</p>
  {:else if buckets.length}
    <svg viewBox="0 0 500 100" preserveAspectRatio="none" role="img" aria-label={t('selling.cumulative')}>
      <path d="M4 4 V96 H496" stroke="currentColor" opacity=".35" fill="none"/>
      <polyline {points} fill="none" stroke="var(--gold-bright)" stroke-width="2" vector-effect="non-scaling-stroke"/>
    </svg>
    <div class="axis"><span>{buckets[0].date}</span><span>{buckets[buckets.length-1].date}</span></div>
    <div class="columns"><div class="periods"><table><caption>{weekly ? t('selling.week') : t('selling.day')}</caption><tbody>
      {#each [...buckets].reverse() as b}<tr><th>{b.date}</th><td>{fmt(b.value)} {unit}</td></tr>{/each}
    </tbody></table></div><table><caption>{t('selling.top')}</caption><tbody>
      {#each report?.top ?? [] as item}<tr><th>{item.name}</th><td>{fmt(item.value)} {unit}</td></tr>{/each}
    </tbody></table></div>
  {:else if report}<p>{t('tracker.noMatch')}</p>{/if}
  {#if report?.unpriced}<p>{t('selling.unpriced', report.unpriced)}</p>{/if}
  <small>{t('selling.archive')}</small>
</section>

<style>
  .report {padding: 12px 14px; background: var(--surface);border:1px solid var(--line);border-radius: var(--radius-sm)}
  .head,.axis {display:flex;align-items:center;gap:12px;flex-wrap:wrap;margin-bottom:8px}
  h2 {font-size:15px;margin:0 auto 0 0;color:var(--gold-bright)}
  svg {display:block;width:100%;height:100px}
  .axis {justify-content:space-between;color:var(--muted);font-size:12px}
  .columns {display:grid;grid-template-columns:1fr 1fr;gap:16px;align-items:start}
  .periods {max-height:160px;overflow:auto}
  table {width:100%;font-size:12px}
  th,caption {text-align:left} td {text-align:right;white-space:nowrap}
  small {display:block;margin-top:8px;color:var(--muted)}
</style>
