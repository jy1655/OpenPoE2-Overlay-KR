<script lang="ts">
  // The campaign's times in the tracker: every character's run read from
  // the game's log, its time act by act (in the world, in towns, in trials,
  // in the hideout), the deaths and the splits against the best run; and
  // the speedrun box over the game.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { SpeedrunService } from '../../bindings/poe2filter/internal/app'
  import type { SpeedrunActView, SpeedrunRunView, SpeedrunView } from '../../bindings/poe2filter/internal/app/models'
  import type { Best } from '../../bindings/poe2filter/internal/speedrun/models'
  import { t, locale } from './i18n.svelte'
  import Toggle from './Toggle.svelte'
  import { areaName, say } from './campaign'
  import { KINDS, actTotal, liveClocks, runClock, runDelta, segments, splitMark, type Kind } from './speedrun'

  let { overlayOn }: { overlayOn: boolean } = $props()

  let runs = $state<SpeedrunRunView[] | null>(null)
  let runsAt = $state(Date.now())
  let status = $state<SpeedrunView | null>(null)
  let picked = $state<string | null>(null)
  let best = $state<Best | null>(null)
  let now = $state(Date.now())
  let placeError = $state('')
  let deleting = $state('')

  // The list shows the characters played in the last week (and the one
  // picked); the rest open with "Show all".
  const recentMs = 7 * 24 * 3600 * 1000
  let showAll = $state(false)
  // With none played in the last week, the one played last.
  const recent = $derived.by(() => {
    const list = runs ?? []
    const out = list.filter((r) => r.live || r.new || r.id === picked || r.last >= runsAt - recentMs)
    if (out.length === 0 && list.length > 0) out.push(list.reduce((a, b) => (b.last > a.last ? b : a)))
    return out
  })
  const hidden = $derived((runs?.length ?? 0) - recent.length)
  const shown = $derived(showAll ? (runs ?? []) : recent)
  const run = $derived(runs?.find((r) => r.id === picked) ?? shown[0] ?? null)
  const clocks = $derived(run ? liveClocks(run, runsAt, now) : null)
  const acts = $derived(run?.acts ?? [])
  const segs = $derived(segments(acts))
  // The live area's time since the runs were read, on its act and kind.
  const liveDt = $derived(run?.live && clocks ? clocks.real - run.real : 0)
  const liveKind = $derived((run?.areaKind || 'world') as Kind)
  function extra(i: number, k: Kind): number {
    return i === acts.length - 1 && k === liveKind ? liveDt : 0
  }
  // The run's time by kind of area.
  const totals = $derived.by(() => {
    const out: Record<Kind, number> = { world: 0, town: 0, trial: 0, hideout: 0 }
    acts.forEach((a, i) => {
      for (const k of KINDS) out[k] += a[k] + extra(i, k)
    })
    return out
  })
  const sumAll = $derived(KINDS.reduce((n, k) => n + totals[k], 0))
  const maxAct = $derived(Math.max(1, ...acts.map((a, i) => actTotal(a) + (i === acts.length - 1 ? liveDt : 0))))

  let lastFetch = 0
  function refresh(force = false) {
    if (!force && Date.now() - lastFetch < 5000) return
    lastFetch = Date.now()
    SpeedrunService.GetSpeedrunRuns()
      .then((list) => {
        runs = list
        runsAt = Date.now()
      })
      .catch(() => {})
  }

  $effect(() => {
    const id = run?.id ?? ''
    SpeedrunService.GetSpeedrunBest(id).then((b) => (best = b)).catch(() => {})
  })

  onMount(() => {
    refresh(true)
    SpeedrunService.GetSpeedrunStatus().then((v) => (status = v)).catch(() => {})
    const off = Events.On('speedrun-status', (event) => {
      status = event.data as SpeedrunView
      refresh()
    })
    const timer = setInterval(() => (now = Date.now()), 1000)
    return () => {
      off()
      clearInterval(timer)
    }
  })

  async function setBox(on: boolean) {
    await SpeedrunService.SetSpeedrunBox(on)
    status = await SpeedrunService.GetSpeedrunStatus()
  }
  async function place() {
    placeError = (await SpeedrunService.PlaceSpeedrunBox()) ?? ''
  }
  async function remove(id: string) {
    if (deleting !== id) {
      deleting = id
      return
    }
    deleting = ''
    await SpeedrunService.DeleteSpeedrun(id).catch(() => {})
    if (picked === id) picked = null
    refresh(true)
  }

  function runLabel(r: SpeedrunRunView): string {
    const day = new Date(r.start).toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: 'numeric' })
    return `${r.new ? t('speedrun.newChar') : r.char} · ${day}`
  }
  function deathTitle(a: SpeedrunActView): string {
    return (a.deathAreas ?? []).map((d) => `${areaName({ name: d.name, ko: d.nameKo })} ×${d.count}`).join('\n')
  }
</script>

<div class="card overlay-row">
  <p class="muted small">{t('speedrun.intro')}</p>
  <Toggle checked={!!status?.on} disabled={!overlayOn} label={t('speedrun.box')} hint={t('speedrun.boxHint', status?.hotkey || '—')} onchange={(v) => setBox(v)} />
  {#if status?.on}
    <div class="place">
      {#if status.placing}
        <span class="muted small">{t('tracker.placeHint')}</span>
        <button class="primary" onclick={() => SpeedrunService.FinishSpeedrunBoxPlace(true)}>{t('tracker.placeSave')}</button>
        <button onclick={() => SpeedrunService.FinishSpeedrunBoxPlace(false)}>{t('tracker.placeCancel')}</button>
      {:else}
        <button onclick={place}>{t('tracker.place')}</button>
        <button onclick={() => SpeedrunService.ToggleSpeedrunExpanded()}>{status.expanded ? t('speedrun.collapse') : t('speedrun.expand')}</button>
        {#if placeError === 'noGame'}<span class="muted small">{t('tracker.placeNoGame')}</span>{/if}
      {/if}
    </div>
  {/if}
</div>

{#if runs === null}
  <p class="muted">…</p>
{:else if runs.length === 0}
  <div class="card"><p class="muted">{status?.read ? t('speedrun.none') : t('speedrun.noLog')}</p></div>
{:else}
  <div class="runs">
    {#each shown as r (r.id)}
      <button class:on={run?.id === r.id} onclick={() => (picked = r.id)}>
        <span lang="en">{runLabel(r)}</span>
        {#if r.done}<span class="tag done">{t('speedrun.done')}</span>{:else if r.live}<span class="tag live">{t('speedrun.live')}</span>{/if}
        {#if best?.pb === r.id}<span class="tag pb">PB</span>{/if}
      </button>
    {/each}
    {#if hidden > 0}
      <button class="more" onclick={() => (showAll = !showAll)}>{showAll ? t('speedrun.showRecent') : t('speedrun.showAll', String(hidden))}</button>
    {/if}
  </div>

  {#if run && clocks}
    <div class="card summary">
      <div class="head">
        <div>
          <div class="char" lang="en">{run.new ? t('speedrun.newChar') : run.char}</div>
          <div class="muted small">
            {#if run.class}<span lang="en">{run.class}</span>{' · '}{/if}{t('speedrun.levelShort', run.level || 1)} · ☠ {run.deaths}
            {#if !run.done}{' · '}{t('speedrun.unfinished')}{/if}
          </div>
        </div>
        <div class="big">
          <div class="clock">{runClock(clocks.loadless)}</div>
          <div class="muted small">{t('speedrun.realLong', runClock(clocks.real), runClock(run.load))}</div>
        </div>
      </div>
      {#if sumAll > 0}
        <div class="bar">
          {#each KINDS as k (k)}
            {#if totals[k] > 0}<span class="seg {k}" style:width="{(totals[k] / sumAll) * 100}%"></span>{/if}
          {/each}
        </div>
        <div class="legend">
          {#each KINDS as k (k)}
            <span><i class="dot {k}"></i>{t(`speedrun.kind.${k}`)} <b>{runClock(totals[k])}</b></span>
          {/each}
        </div>
      {/if}
    </div>

    <div class="card">
      <h3>{t('speedrun.perAct')}</h3>
      <div class="acts">
        {#each acts as a, i (a.act)}
          {@const total = actTotal(a) + (i === acts.length - 1 ? liveDt : 0)}
          <div class="act-name">{say(a)}</div>
          <div class="act-bar" title={KINDS.map((k) => `${t(`speedrun.kind.${k}`)}: ${runClock(a[k])}`).join('\n')}>
            {#each KINDS as k (k)}
              {@const v = a[k] + extra(i, k)}
              {#if v > 0}<span class="seg {k}" style:width="{(v / maxAct) * 100}%"></span>{/if}
            {/each}
          </div>
          <div class="act-time">{runClock(total)}</div>
          <div class="act-deaths" title={deathTitle(a)}>{a.deaths ? `☠ ${a.deaths}` : ''}</div>
        {/each}
      </div>
      <p class="muted small note">{t('speedrun.loadNote')}</p>
    </div>

    <div class="card">
      <h3>{t('speedrun.splits')}</h3>
      <table class="splits">
        <thead>
          <tr>
            <th>{t('speedrun.col.act')}</th>
            <th>{t('speedrun.col.segment')}</th>
            <th>{t('speedrun.col.split')}</th>
            <th>{t('speedrun.col.pb')}</th>
            <th>{t('speedrun.col.delta')}</th>
            <th>{t('speedrun.col.level')}</th>
          </tr>
        </thead>
        <tbody>
          {#each acts as a, i (a.act)}
            {@const pb = best?.splits?.[a.act]}
            {@const mark = splitMark(a, segs[i], best)}
            <tr>
              <td>{say(a)}</td>
              <td class:gold={mark === 'gold'}>{a.split > 0 ? runClock(segs[i]) : '—'}</td>
              <td>{a.split > 0 ? runClock(a.split) : '—'}</td>
              <td class="muted">{pb !== undefined ? runClock(pb) : '—'}</td>
              <td class={mark}>{a.split > 0 && pb !== undefined ? runDelta(a.split - pb) : ''}</td>
              <td class="muted">{a.level || ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
      {#if best?.pb}
        <p class="muted small note">{t('speedrun.bestNote', runClock(best.total), runClock(best.sumOfBest))}</p>
      {:else}
        <p class="muted small note">{t('speedrun.noPb')}</p>
      {/if}
      <div class="danger">
        <button onclick={() => remove(run.id)}>{deleting === run.id ? t('speedrun.deleteSure') : t('speedrun.delete')}</button>
      </div>
    </div>
  {/if}
{/if}

<style>
  .card {
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface);
    padding: 12px 14px;
    margin-bottom: 10px;
  }
  .card p {
    margin: 0 0 10px;
    line-height: 1.5;
  }
  .card p.note {
    margin: 8px 0 0;
  }
  h3 {
    margin: 0 0 8px;
    font-size: 13.5px;
    color: var(--gold-bright);
  }
  .muted {
    color: var(--muted);
  }
  .small {
    font-size: 12px;
  }
  .place {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: 6px;
  }
  .runs {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0 0 10px;
  }
  .runs button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .runs button.on {
    border-color: var(--gold);
    color: var(--gold-bright);
  }
  .runs button.more {
    border-style: dashed;
    color: var(--text-2);
  }
  .tag {
    font-size: 10.5px;
    padding: 0 5px;
    border-radius: 3px;
    border: 1px solid var(--line-strong);
    color: var(--text-2);
  }
  .tag.live {
    color: #8fd18a;
    border-color: #4c7a48;
  }
  .tag.pb {
    color: #ffd75e;
    border-color: #8a7330;
  }
  .summary .head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
    margin-bottom: 10px;
  }
  .char {
    font-size: 15px;
    color: var(--gold-bright);
  }
  .big {
    text-align: right;
  }
  .clock {
    font-size: 26px;
    font-weight: 600;
    color: var(--gold-bright);
    font-variant-numeric: tabular-nums;
  }
  .bar,
  .act-bar {
    display: flex;
    height: 14px;
    border-radius: 3px;
    overflow: hidden;
    background: var(--surface-3);
  }
  .bar {
    height: 18px;
  }
  .act-bar {
    background: transparent;
  }
  .seg.world,
  .dot.world {
    background: #b8955a;
  }
  .seg.town,
  .dot.town {
    background: #6f8fae;
  }
  .seg.trial,
  .dot.trial {
    background: #9a7bc2;
  }
  .seg.hideout,
  .dot.hideout {
    background: #5f9e72;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
    margin-top: 8px;
    font-size: 12px;
    color: var(--text-2);
  }
  .legend b {
    color: var(--text);
    font-variant-numeric: tabular-nums;
  }
  .dot {
    display: inline-block;
    width: 9px;
    height: 9px;
    margin-right: 5px;
    border-radius: 2px;
  }
  .acts {
    display: grid;
    grid-template-columns: max-content 1fr max-content 42px;
    gap: 6px 10px;
    align-items: center;
    font-size: 12.5px;
  }
  .act-time {
    font-variant-numeric: tabular-nums;
    text-align: right;
  }
  .act-deaths {
    color: #e0a090;
    font-size: 12px;
  }
  table.splits {
    width: 100%;
    border-collapse: collapse;
    font-size: 12.5px;
    font-variant-numeric: tabular-nums;
  }
  .splits th {
    text-align: left;
    font-weight: 500;
    color: var(--muted);
    border-bottom: 1px solid var(--line);
    padding: 4px 6px;
  }
  .splits td {
    padding: 4px 6px;
    border-bottom: 1px solid var(--line);
  }
  .splits .ahead {
    color: #8fd18a;
  }
  .splits .behind {
    color: #e88a7a;
  }
  .splits .gold {
    color: #ffd75e;
  }
  .danger {
    margin-top: 10px;
    text-align: right;
  }
</style>
