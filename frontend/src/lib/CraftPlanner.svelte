<script module lang="ts">
  type Choice = { id: string, label: string, target: { key: string, tier: number } }
  export type PlannerContext = {
    choices: Choice[], initial: string, finished: string[], names: Record<string, string>, prices: Record<string, number | null>,
    modNames: Record<string,string>, base: string, item: { ilvl: number }, date: string, league?: string, priceAt?: string, lang: string
  }
  type Row = { path: string[][], label?: string, restart?: boolean, restartOnMiss?: boolean, chaos?: boolean, estimated?: boolean,
    probability?: number, attempts?: number, cost?: number, reason?: string,
    parts?: { ids: string[], count: number, cost: number | null }[] }
  type Guide = { title: string, lines: string[], assumptions: string, alternatives: string[] }
  const storagePrefix = 'openpoe2-overlay-kr.craft.guide.v1.'
</script>

<script lang="ts">
  import CraftOptimizer from './CraftOptimizer.svelte'
  import { onMount } from 'svelte'
  import { t } from './i18n.svelte'
  let { context, close }: { context: PlannerContext, close: () => void } = $props()
  let selected = $state<string[]>([])
  let pick = $state('')
  let search = $state('')
  let freshOnly = $state(false)
  let basePrice = $state<number>()
  let replicaPrice = $state<number>()
  let unit = $state('exalted')
  let rows = $state.raw<Row[]>([])
  let busy = $state(false)
  let error = $state('')
  let saved = $state<Guide[]>([])
  let sortBy = $state<'probability' | 'attempts' | 'cost'>('cost')
  let ascending = $state(true)
  let dialog: HTMLDialogElement
  let worker: Worker | undefined
  const choice = (id: string) => context.choices.find(c => c.id === id)
  const fmt = (n: number) => n.toLocaleString(context.lang, { maximumSignificantDigits: 4 })
  const name = (id: string) => context.names[id] || id
  const rate = $derived(context.prices[unit])
  const money = (n?: number | null) => n == null || !rate ? '—' : fmt(n / rate) + ' ' + name(unit)
  const method = (r: Row) => [r.restart ? t('planner.fresh') : '', r.label ? t(r.label) :
    r.path.length ? r.path.map(ids => ids.map(name).join(' + ')).join(' → ') : t('planner.already')].filter(Boolean).join(' · ')
  const assumptions = $derived([t('planner.sources', context.date.slice(0, 10)), context.league,
    context.priceAt ? new Date(context.priceAt).toLocaleString(context.lang) : t('planner.offline')].filter(Boolean).join(' · '))
  const visible = $derived(freshOnly ? rows.filter(r => r.restart) : rows)
  const ranked = $derived(visible.filter(r => r.cost != null).sort((a,b) => a.cost! - b.cost!))
  const sorted = $derived([...visible].sort((a,b) => {
    const x = a[sortBy], y = b[sortBy]
    if (x == null || y == null) return Number(x == null) - Number(y == null)
    return ascending ? x - y : y - x
  }))
  const filtered = $derived(context.choices.filter(c => c.label.toLowerCase().includes(search.toLowerCase())))
  function invalidate() {
    worker?.terminate()
    rows = []; busy = false; error = ''
  }
  function calculate() {
    invalidate()
    if (!selected.length) return
    busy = true
    try {
      worker = new Worker('/craft/compare-worker.mjs', { type: 'module' })
      worker.onmessage = ({ data }) => { busy = false; rows = data.rows || []; error = data.error || ''; worker?.terminate() }
      worker.onerror = () => { invalidate(); error = t('planner.failed') }
      worker.postMessage({ ...context, targets: selected.map(id => choice(id)!.target), basePrice, replicaPrice })
    } catch { invalidate(); error = t('planner.failed') }
  }
  function add() {
    const next = choice(pick)
    if (!next) return
    selected = [...selected.filter(id => choice(id)?.target.key !== next.target.key), next.id]
    invalidate()
  }
  function sort(column: typeof sortBy) {
    ascending = column === sortBy ? !ascending : column !== 'probability'
    sortBy = column
  }
  function guide(row: Row): Guide {
    const parts = [...(row.parts || [])]
    if (!row.restart && parts.length && !parts[0].ids.length) parts.push(parts.shift()!)
    const lines = parts.map(p => {
      const material = p.ids.length ? p.ids.map(name).join(' + ') : t(row.restart ? 'planner.buy' : 'planner.replace')
      return t('planner.step', material, fmt(p.count), money(p.cost))
    })
    if (row.path.length) lines.push(t(row.chaos ? 'planner.repeatChaos' : row.restartOnMiss ? 'planner.restartMiss' : 'planner.repeat'))
    return {
      title: context.base + ' · iLv ' + context.item.ilvl + ' · ' + selected.map(id => choice(id)?.label).join(' / '),
      lines: [method(row) + ' · ' + money(row.cost), ...lines],
      assumptions: assumptions + (row.estimated ? ' · ' + t('planner.estimate') : ''),
      alternatives: ranked.slice(1, 4).map(r => method(r) + ' · ' + money(r.cost))
    }
  }
  function save(g: Guide) {
    try {
      localStorage.setItem(storagePrefix + crypto.randomUUID(), JSON.stringify(g))
      saved = [g, ...saved]
    } catch { error = t('planner.storage') }
  }
  onMount(() => {
    dialog.showModal()
    if (choice(context.initial)) { selected = [context.initial]; calculate() }
    try {
      for (const k of Object.keys(localStorage).filter(k => k.startsWith(storagePrefix))) {
        const value = JSON.parse(localStorage.getItem(k)!)
        if (value && Array.isArray(value.lines) && Array.isArray(value.alternatives)) saved.push(value)
      }
    } catch { error = t('planner.storage') }
    return () => worker?.terminate()
  })
</script>

<dialog bind:this={dialog} onclose={close} aria-labelledby="plan-title">
  <header><h2 id="plan-title">{t('planner.title')}</h2><button onclick={close} aria-label={t('window.close')}>×</button></header>
  <p>{context.base} · iLv {context.item.ilvl}</p>
  <label>{t('planner.target')} <input type="search" bind:value={search} /></label>
  <select aria-label={t('planner.target')} bind:value={pick}>
    <option value="">—</option>{#each filtered as c}<option value={c.id}>{c.label}</option>{/each}
  </select>
  <button disabled={!pick} onclick={add}>{t('planner.add')}</button>
  <button disabled={!context.finished.some(id => choice(id))} onclick={() => {
    selected = [...new Set(context.finished.filter(id => choice(id)))]
    freshOnly = true; invalidate()
  }}>{t('planner.copy')}</button>
  <ul>{#each selected as id}<li>{choice(id)?.label} <button aria-label={t('planner.remove')} onclick={() => { selected = selected.filter(x => x !== id); invalidate() }}>×</button></li>{/each}</ul>
  <label><input type="checkbox" bind:checked={freshOnly} /> {t('planner.freshOnly')}</label>
  <div class="fields">
    <label>{t('planner.basePrice')}<input type="number" min="0" step="any" bind:value={basePrice} oninput={invalidate} /></label>
    <label>{t('planner.replicaPrice')}<input type="number" min="0" step="any" bind:value={replicaPrice} oninput={invalidate} /></label>
    <label>{t('planner.unit')}<select bind:value={unit}>{#each ['exalted','divine','chaos'] as id}<option value={id} disabled={!context.prices[id]}>{name(id)}</option>{/each}</select></label>
  </div>
  <button disabled={busy || !selected.length || (basePrice ?? 0) < 0 || (replicaPrice ?? 0) < 0} onclick={calculate}>{t(busy ? 'planner.busy' : 'planner.compare')}</button>
  <small>{assumptions}</small>
  {#if error}<p role="alert">{error}</p>{/if}
  {#if rows.length}
    <p>{t('planner.policy')}</p>
    <table><thead><tr><th>{t('planner.method')}</th>
      {#each ['probability','attempts','cost'] as col}
        <th aria-sort={sortBy === col ? ascending ? 'ascending' : 'descending' : 'none'}><button onclick={() => sort(col as typeof sortBy)}>{t('planner.' + col)} {sortBy === col ? ascending ? '↑' : '↓' : '↕'}</button></th>
      {/each}
    </tr></thead><tbody>{#each sorted as row}
      <tr class:best={row.cost != null && row.cost === ranked[0]?.cost}>
        <td>{method(row)}{#if row.reason}<small>{t(row.reason)}</small>{/if}</td>
        <td>{row.probability == null ? '—' : fmt(100 * row.probability) + '%'}</td>
        <td>{row.attempts == null ? '—' : (row.estimated ? '≈ ' : '') + fmt(row.attempts)}</td><td>{money(row.cost)}</td>
      </tr>
    {/each}</tbody></table>
    {#if rows.some(r => r.estimated)}<small>{t('planner.estimate')}</small>{/if}
    {#if ranked.length}
      {@const g = guide(ranked[0])}
      <h3>{t('planner.guide')}</h3><p>{g.title}</p><strong>{g.lines[0]}</strong>
      <ol>{#each g.lines.slice(1) as line}<li>{line}</li>{/each}</ol>
      {#if g.alternatives.length}<h4>{t('planner.alternatives')}</h4><ul>{#each g.alternatives as line}<li>{line}</li>{/each}</ul>{/if}
      <button onclick={() => save(g)}>{t('planner.save')}</button>
    {/if}
  {/if}
  <CraftOptimizer {context} targets={selected.map(id => choice(id)!.target)} {basePrice} {replicaPrice} {money} {fmt} />
  {#if saved.length}<h3>{t('planner.saved')}</h3>{#each saved as g}
    <details><summary>{g.title}</summary><strong>{g.lines[0]}</strong><ol>{#each g.lines.slice(1) as line}<li>{line}</li>{/each}</ol>
      {#if g.alternatives.length}<p>{t('planner.alternatives')} · {g.alternatives.join(' / ')}</p>{/if}<small>{g.assumptions}</small></details>
  {/each}{/if}
</dialog>

<style>
  dialog { width:min(900px,94vw); max-height:90vh; overflow:auto; color:var(--text); background:var(--bg); border:1px solid var(--line-strong); padding:18px; }
  dialog::backdrop { background:#0009; }
  header,.fields { display:flex; align-items:center; gap:12px; flex-wrap:wrap; }
  header { justify-content:space-between; }
  h2,h3,strong,.best { color:var(--gold-bright); }
  .fields { margin:12px 0; }
  .fields label,small { display:block; }
  .fields input { width:7em; display:block; }
  select { max-width:100%; }
  small { color:var(--muted); margin:5px 0; }
  table { border-collapse:collapse; width:100%; }
  th,td { text-align:start; padding:6px; border-bottom:1px solid var(--line-strong); }
  td:not(:first-child) { font-variant-numeric:tabular-nums; }
  .best { background:var(--surface); font-weight:600; }
  details { margin:8px 0; }
</style>
