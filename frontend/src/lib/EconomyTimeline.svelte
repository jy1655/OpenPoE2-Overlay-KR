<script lang="ts">
  // League timeline: key currencies' price index since the league start,
  // the exchange-wide traded value per day, and a season replay of the map.
  import { EconomyService } from '../../bindings/poe2filter/internal/app'
  import { onMount } from 'svelte'
  import { locale, t } from './i18n.svelte'
  import { divineChange, rankMarket } from './economyRanking'
  import Segmented from './Segmented.svelte'
  import EconomyTreemap from './EconomyTreemap.svelte'
  import {
    changeColour, dateLabel, inDivine, itemName, loadScheme, mapHeight, mapWidth, num, pct,
    type Result, type Timeline,
  } from './economyMarket'

  let { league }: { league: string } = $props()

  const W = 1000, H = 240, VH = 70
  const palette = ['#e0b354', '#7fb3e0', '#d9775f', '#8cc78a', '#b48ee0', '#e08bb8', '#6fd0c8', '#c9c37a', '#a0a0a0', '#f0f0f0']
  let day = $state(-1)
  let span = $state(1)
  let tick = $state(0)
  let result = $state<Result<Timeline> | null>(null)
  let failed = $state(false)
  let hidden = $state<Record<string, boolean>>({})
  let hover = $state(-1)
  let playing = $state(false)
  let selected = $state(-1)
  const scheme = loadScheme()

  onMount(() => {
    const timer = setInterval(() => tick++, 3600000)
    return () => clearInterval(timer)
  })

  $effect(() => {
    const args = [league, { day, window: span, base: 'divine', metric: 'value', minTraded: 0, top: 20, width: mapWidth, height: mapHeight }] as const
    tick
    let active = true
    failed = false
    EconomyService.EconomyTimeline(...args)
      .then(r => { if (active) result = r as Result<Timeline> })
      .catch(() => { if (active) { failed = true; result = null } })
    return () => { active = false }
  })

  // The replay advances one day at a time and stops at the last day.
  $effect(() => {
    if (!playing) return
    const timer = setInterval(() => {
      const n = result?.data.market.days.length ?? 0
      const current = day < 0 ? n - 1 : day
      if (current >= n - 1) { playing = false; return }
      day = current + 1
    }, 900)
    return () => clearInterval(timer)
  })

  const tl = $derived(result?.data)
  const days = $derived(tl?.market.days ?? [])
  const n = $derived(days.length)
  let weekNumber = $state(-1)
  const weekCount = $derived(Math.ceil(n / 7))
  const currentWeek = $derived(weekNumber < 0 ? weekCount - 1 : Math.min(weekNumber, weekCount - 1))
  const startOfWeek = $derived(currentWeek * 7)
  const endOfWeek = $derived(Math.min(startOfWeek + 6, n - 1))
  const weekly = $derived(tl && n ? rankMarket({ currency: tl.market }, days[endOfWeek].slice(0, 10), endOfWeek - startOfWeek + 1) : null)
  const weekFX = $derived(tl && n ? divineChange(tl.market, days[Math.max(0, startOfWeek - 1)].slice(0, 10), days[endOfWeek].slice(0, 10)) : null)
  const shown = $derived(day < 0 ? n - 1 : Math.min(day, n - 1))
  const lines = $derived.by(() => {
    if (!tl) return []
    const out = tl.market.items.map((item, i) => ({ key: item.key, label: itemName(item), values: tl.indices[i] ?? [], colour: palette[i % palette.length], bold: false }))
      .filter(l => l.key !== 'exalted')
    out.unshift({ key: 'basket', label: t('economy.basket'), values: tl.basket, colour: 'var(--gold-bright)', bold: true })
    return out
  })
  const visible = $derived(lines.filter(l => !hidden[l.key]))
  const range = $derived.by(() => {
    let lo = Infinity, hi = -Infinity
    for (const l of visible) for (const v of l.values) if (v > 0) { lo = Math.min(lo, v); hi = Math.max(hi, v) }
    if (!isFinite(lo)) return [50, 200]
    if (hi / lo < 1.2) { lo /= 1.1; hi *= 1.1 }
    return [lo, hi]
  })
  function x(i: number) {
    return n <= 1 ? W / 2 : (i * W) / (n - 1)
  }
  function y(v: number) {
    const [lo, hi] = range
    return H - 8 - ((Math.log(v) - Math.log(lo)) / (Math.log(hi) - Math.log(lo))) * (H - 16)
  }
  function path(values: number[]) {
    let d = '', pen = false
    values.forEach((v, i) => {
      if (v > 0) { d += (pen ? 'L' : 'M') + x(i).toFixed(1) + ',' + y(v).toFixed(1); pen = true } else pen = false
    })
    return d
  }
  const ticks = $derived.by(() => {
    const step = n > 180 ? 28 : n > 60 ? 14 : 7
    const out: number[] = []
    for (let i = 0; i < n; i += step) out.push(i)
    return out
  })
  const gridLines = $derived.by(() => {
    const [lo, hi] = range
    const out: number[] = []
    for (let p = Math.floor(Math.log10(lo)); p <= Math.ceil(Math.log10(hi)); p++)
      for (const m of [1, 2, 5]) { const v = m * 10 ** p; if (v >= lo && v <= hi) out.push(v) }
    return out
  })
  const peak = $derived(Math.max(...(tl?.volume ?? [0]), 1))
  const readout = $derived(hover >= 0 ? hover : shown)

  function pointer(e: PointerEvent) {
    const r = (e.currentTarget as SVGSVGElement).getBoundingClientRect()
    hover = Math.max(0, Math.min(n - 1, Math.round(((e.clientX - r.left) / r.width) * (n - 1))))
  }
  function divineOn(i: number) {
    return tl?.market.divine[i] ?? 0
  }
</script>

<div class="timeline">
  {#if failed}<p role="alert">{t('economy.timelineFailure')}</p>
  {:else if !result}<p role="status">{t('economy.timelineLoading')}</p>
  {:else if tl && n}
    <div class="summary">
      <span>{t(tl.historyTruncated ? 'economy.historyPartial' : 'economy.leagueStart', dateLabel(tl.start))}</span>
      <span>{t('economy.dayN', n)}</span>
      <span>{t('economy.basketNow', num(tl.basket[n - 1]))}</span>
    </div>
    <div class="legend">
      {#each lines as l (l.key)}
        <label style:--c={l.colour}><input type="checkbox" checked={!hidden[l.key]} onchange={() => (hidden[l.key] = !hidden[l.key])} /><i></i>{l.label}</label>
      {/each}
    </div>
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
    <svg class="chart" viewBox="0 0 {W} {H + VH + 18}" role="img" aria-label={t(tl.historyTruncated ? 'economy.historyPartial' : 'economy.timeline', dateLabel(tl.start))}
      onpointermove={pointer} onpointerleave={() => (hover = -1)} onclick={() => { if (hover >= 0) { day = hover; playing = false } }}>
      {#each gridLines as g}<line x1="0" x2={W} y1={y(g)} y2={y(g)} class="grid" /><text x="4" y={y(g) - 3} class="axis">{num(g)}</text>{/each}
      {#each ticks as i}
        <line x1={x(i)} x2={x(i)} y1="0" y2={H + VH} class="tick" />
        <text x={x(i) + 3} y={H + VH + 14} class="axis">{tl.historyTruncated ? dateLabel(days[i]) : t('economy.dayLabel', i + 1)}</text>
      {/each}
      {#each tl.volume as v, i}{#if v > 0}
        <rect x={x(i) - W / n / 2} y={H + VH - (v / peak) * (VH - 6)} width={Math.max(W / n - 1, 1)} height={(v / peak) * (VH - 6)} class="vol" />
      {/if}{/each}
      {#each visible as l (l.key)}<path d={path(l.values)} stroke={l.colour} stroke-width={l.bold ? 3 : 1.5} vector-effect="non-scaling-stroke" />{/each}
      <line x1={x(shown)} x2={x(shown)} y1="0" y2={H + VH} class="cursor" />
      {#if hover >= 0}<line x1={x(hover)} x2={x(hover)} y1="0" y2={H + VH} class="hover" />{/if}
    </svg>
    <div class="readout">
      <strong>{dateLabel(days[readout])}{#if !tl.historyTruncated} · {t('economy.dayLabel', readout + 1)}{/if}</strong>
      {#each visible as l (l.key)}{#if (l.values[readout] ?? 0) > 0}<span style:color={l.colour}>{l.label} {num(l.values[readout])}</span>{/if}{/each}
      {#if tl.volume[readout] > 0}<span>{t('economy.tradedTotal')} {divineOn(readout) > 0 ? num(inDivine(tl.volume[readout], divineOn(readout))) + ' div' : num(tl.volume[readout]) + ' ex'}</span>{/if}
    </div>
    <small>{t('economy.timelineHint')}{#if !tl.volumeFull} {t('economy.volumePartial')}{/if}{#if tl.missing?.length} {t('economy.timelineMissing', tl.missing.join(', '))}{/if}</small>

    <section>
      <h3>{t('economy.weekSummary')}</h3>
      <select aria-label={t('economy.weekSummary')} value={currentWeek} onchange={e => (weekNumber = Number(e.currentTarget.value))}>
        {#each Array.from({ length: weekCount }, (_, i) => weekCount - i - 1) as w}
          <option value={w}>{dateLabel(days[w * 7])} – {dateLabel(days[Math.min(w * 7 + 6, n - 1)])}</option>
        {/each}
      </select>
      {#if weekly?.leader}
        <p>{t('economy.timelineLeader', itemName(weekly.leader.entry), num(weekly.leader.value))} {#if weekFX != null}{t('economy.periodFX', pct(weekFX))}{/if}</p>
      {:else}<p>{t('economy.insufficient')}</p>{/if}
    </section>
    <h3>{t('economy.replay')}</h3>
    <div class="replay-controls">
      <button type="button" onclick={() => { if (!playing && shown >= n - 1) day = 0; playing = !playing }}>{playing ? t('economy.pause') : t('economy.play')}</button>
      <input type="range" min="0" max={n - 1} value={shown} aria-label={t('economy.replay')} oninput={e => { day = Number((e.currentTarget as HTMLInputElement).value); playing = false; selected = -1 }} />
      <span>{dateLabel(days[shown])}{#if !tl.historyTruncated} · {t('economy.dayLabel', shown + 1)}{/if}</span>
      <div class="seg"><Segmented small options={[{ value: 1, label: t('economy.h24') }, { value: 3, label: t('economy.h72') }]} bind:value={span} /></div>
    </div>
    {#if tl.replay.tiles?.length}
      <EconomyTreemap tiles={tl.replay.tiles} rows={tl.replay.rows ?? []} items={tl.market.items} divine={divineOn(shown)} {scheme} metric="value" window={span} {selected} onselect={i => (selected = selected === i ? -1 : i)} />
      <small>{t('economy.replayHint')} · {t('economy.up', tl.replay.up)} · {t('economy.down', tl.replay.down)}</small>
      {#if selected >= 0 && tl.market.items[selected]}
        {@const row = tl.replay.rows?.find(r => r.index === selected)}
        <p class="pick" style:border-color={changeColour(row?.strength, scheme)}>
          <strong>{itemName(tl.market.items[selected])}</strong>
          {#if row}{num(row.price)} ex · {t('economy.h24')} {pct(row.day)} · {t('economy.h72')} {pct(row.three)} · {t('economy.indexIs', num(tl.indices[selected]?.[shown] ?? 0))}{/if}
        </p>
      {/if}
    {:else}<p>{t('economy.replayEmpty')}</p>{/if}
    <small>poe2scout · {t('economy.updated', new Date(result.updated).toLocaleString(locale()))}</small>
    {#if result.updated !== result.attempt}<p>{t('economy.stale')}</p>{/if}
  {:else}<p>{t('economy.empty')}</p>{/if}
</div>

<style>
  .timeline {display:grid;gap:8px;min-width:0}
  .summary,.readout {display:flex;flex-wrap:wrap;gap:4px 12px;font-size:12px;color:var(--text-2);font-variant-numeric:tabular-nums}
  .readout strong {color:var(--text)}
  .legend {display:flex;flex-wrap:wrap;gap:4px 10px;font-size:12px}
  .legend label {display:inline-flex;align-items:center;gap:4px;cursor:pointer}
  .legend input {margin:0}
  .legend i {display:inline-block;width:12px;height:3px;background:var(--c)}
  .chart {width:100%;height:auto;display:block;cursor:crosshair}
  .chart path {fill:none}
  .grid {stroke:var(--line);stroke-width:1;vector-effect:non-scaling-stroke}
  .tick {stroke:var(--line);stroke-dasharray:2 4;vector-effect:non-scaling-stroke}
  .axis {fill:var(--text-2);font-size:15px}
  .vol {fill:var(--line-strong)}
  .cursor {stroke:var(--gold-bright);stroke-width:1.5;vector-effect:non-scaling-stroke}
  .hover {stroke:var(--text-2);stroke-width:1;vector-effect:non-scaling-stroke}
  h3 {margin:6px 0 0;font:600 15px var(--serif);color:var(--gold-bright)}
  .replay-controls {display:flex;align-items:center;gap:8px;font-size:12px;color:var(--text-2)}
  .replay-controls input {flex:1}
  .seg {min-width:130px}
  small {color:var(--text-2);font-size:11px}
  .pick {margin:0;padding:6px 8px;border-left:4px solid;font-size:12px}
  .pick strong {margin-right:6px;color:var(--gold-bright)}
</style>
