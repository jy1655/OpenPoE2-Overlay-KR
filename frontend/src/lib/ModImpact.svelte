<script lang="ts">
  import { onDestroy, onMount, untrack } from 'svelte'
  import { Call, Events } from '@wailsio/runtime'
  import type { EvaluateRequest } from '../../bindings/poe2filter/internal/trade/models'
  import { locale, t } from './i18n.svelte'

  let { labels, makeQueries, rare, evaluated, searching }: {
    labels: string[]
    makeQueries: () => EvaluateRequest[]
    rare: boolean
    evaluated: boolean
    searching: boolean
  } = $props()

  type Row = { ratio: number; label: string }
  const preference = 'openpoe2.autoModImpactRare'
  let auto = $state(localStorage.getItem(preference) === 'true')
  let attempted = false
  let active = $state('')
  let done = $state(0)
  let rows = $state<Row[]>([])
  let failed = $state(false)
  let pending: ReturnType<typeof Call.ByName> | undefined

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
        {active ? t('impact.cancel') : t('impact.start')}
      </button>
      {#if active}<small role="status">{t('impact.progress', done, labels.length + 1)}</small>{/if}
      <label><input type="checkbox" bind:checked={auto} onchange={(e) => localStorage.setItem(preference, String(e.currentTarget.checked))} />{t('impact.auto')}</label>
    </div>
    {#if !labels.length}<small>{t('impact.select')}</small>{/if}
    {#if failed}<p role="alert">{t('impact.failed')}</p>{/if}
    {#if rows.length}
      <strong>{t('impact.title')}</strong>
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
