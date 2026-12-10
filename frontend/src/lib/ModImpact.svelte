<script lang="ts">
  import { onDestroy, onMount, untrack } from 'svelte'
  import { Call, Events } from '@wailsio/runtime'
  import type { EvaluateRequest } from '../../bindings/poe2filter/internal/trade/models'
  import { locale, t } from './i18n.svelte'

  let { ids, itemClass, base, rarity, lang, level, labels, makeQueries, rare, evaluated, searching }: {
    ids: string[]
    itemClass: string
    base: string
    lang: string
    rarity: string
    level: number
    labels: string[]
    makeQueries: () => EvaluateRequest[]
    rare: boolean
    evaluated: boolean
    searching: boolean
  } = $props()

  type Row = { ratio: number; label: string }
  const preference = 'openpoe2-overlay-kr.autoModImpactRare'
  let auto = $state(localStorage.getItem(preference) === 'true')
  let attempted = false
  let active = $state('')
  let done = $state(0)
  let rows = $state<Row[]>([])
  let failed = $state(false)
  let pending: ReturnType<typeof Call.ByName> | undefined

  let local = $state<(Row & { samples: number })[]>([])
  let localFailed = $state(false)

  $effect(() => {
    const query = [itemClass, base, rarity, lang, level, ids]
    // Recheck after the card's own fetch has added its observations.
    void evaluated
    let current = true
    const request = Call.ByName('poe2filter/internal/app.AppService.LocalModImpact', ...query)
    request.then(result => { if (current) { local = result ?? []; localFailed = false } })
      .catch(() => { if (current) localFailed = true })
    function reset() { current = false; request.cancel(); local = []; localFailed = false }
    const off = Events.On('observations-cleared', reset)
    return () => { current = false; request.cancel(); off() }
  })

  export function aiSummary(): string[] {
    const describe = (row: Row, i: number) => labels[i] + ' · ' + (row.label ? t('impact.' + row.label) : '') + ' ' + (row.ratio ? row.ratio.toFixed(2) + '×' : t('impact.insufficient'))
    return [...local.flatMap((row, i) => row.samples ? [describe(row, i)] : []), ...rows.map(describe)]
  }

  async function start() {
    if (active || !labels.length) return
    attempted = true
    const run = crypto.randomUUID()
    active = run
    done = 0
    failed = false
    rows = []
    try {
      pending = Call.ByName('poe2filter/internal/app.AppService.AnalyzeModImpact', run, makeQueries())
      const result = await pending
      if (active === run) rows = result as Row[]
    } catch {
      if (active === run) failed = true
    } finally {
      if (active === run) {
        active = ''
        pending = undefined
      }
    }
  }

  function cancel() {
    active = ''
    pending?.cancel()
    pending = undefined
  }

  $effect(() => {
    if (auto && rare && evaluated && labels.length && !document.hidden) {
      untrack(() => { if (!attempted) void start() })
    }
  })
  onMount(() => {
    const off = Events.On('mod-impact-progress', ({ data }) => {
      if (active && data.run === active) done = data.done
    })
    function visibility() { if (document.hidden) cancel() }
    document.addEventListener('visibilitychange', visibility)
    return () => {
      off()
      document.removeEventListener('visibilitychange', visibility)
    }
  })
  onDestroy(cancel)
</script>

<section>
    <div class="controls">
      <button disabled={!labels.length || (searching && !active)} onclick={() => active ? cancel() : start()}>
        {active ? t('impact.cancel') : t(local.some(row => row.samples) ? 'obs.reanalyze' : 'impact.start')}
      </button>
      {#if active}<small role="status">{t('impact.progress', done, labels.length + 1)}</small>{/if}
      <label><input type="checkbox" bind:checked={auto} onchange={(e) => localStorage.setItem(preference, String(e.currentTarget.checked))} />{t('impact.auto')}</label>
    </div>
    {#if !labels.length}<small>{t('impact.select')}</small>{/if}
    {#if failed}<p role="alert">{t('impact.failed')}</p>{/if}
    {#if localFailed}<small role="alert">{t('obs.error')}</small>{/if}
    {#each local as row, index}
      {#if row.samples}
        <div class="row"><span>{labels[index]} <small>{t('obs.sample', row.samples)}</small></span>
          <b>{row.label ? t('impact.' + row.label) : ''} {row.ratio.toLocaleString(locale(), {maximumFractionDigits: 2})}×</b>
        </div>
      {/if}
    {/each}
    {#if rows.length}
      <strong>{t('obs.tradeResult')}</strong>
      {#each rows as row, index}
        <div class="row"><span>{labels[index]}</span>
          <b>{row.label ? t('impact.' + row.label) : ''} {row.ratio ? row.ratio.toLocaleString(locale(), {maximumFractionDigits: 2}) + '×' : t('impact.insufficient')}</b>
        </div>
      {/each}
    {/if}
</section>

<style>
  section { margin: 5px 0; padding: 6px 8px; border: 1px solid var(--line-strong); }
  .controls, .row { display: flex; align-items: center; gap: 8px; }
  .controls { flex-wrap: wrap; }
  label { display: inline-flex; align-items: center; gap: 4px; color: var(--muted); }
  strong { display: block; margin: 8px 0 4px; }
  .row { padding: 2px 0; justify-content: space-between; }
  b { white-space: nowrap; color: var(--gold-bright); }
</style>
