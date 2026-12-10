<script lang="ts">
  import { onMount } from 'svelte'
  import { Call, Events } from '@wailsio/runtime'
  import { t } from './lib/i18n.svelte'
  import { clock } from './lib/format'
  import { followAppLanguage } from './lib/windowLang'

  interface View {
    Recorded:number; Tabs:{Name:string;Value:number}[] | null
    At: number; Unit: string; Total: number; Unknown: number; Delta: number | null; Message: string
    Grid: { X: number; Y: number; Cell: number; Cols: number }
    Items: { Name: string; Count: number; Value: number }[] | null
    Marks: { Col: number; Row: number; W:number; H:number; Value: number }[] | null
    // Special tabs and the Ritual window: priced places in client pixels.
    Kind: string; Tribute: number; Note: string
    Slots: { X: number; Y: number; W: number; H: number; Name: string; Count: number; Value: number; Unsure: boolean
      Rank: number; DeferRank: number; Cost: number; PerTribute: number }[] | null
  }
  let view = $state<View>()
  let dpr = $state(1)
  function accept(next: View) {
    if (!view || next.At >= view.At) {
      view = next
      dpr = window.devicePixelRatio || 1
    }
  }
  onMount(() => {
    for (const el of [document.documentElement, document.body]) {
      el.style.setProperty('background', 'transparent', 'important')
      el.style.overflow = 'hidden'
      el.style.pointerEvents = 'none'
    }
    const off = Events.On('stash-view', e => accept(e.data as View))
    Call.ByName('poe2filter/internal/app.StashService.GetStashView').then(v => accept(v as View)).catch(() => {})
    const lang = followAppLanguage()
    return () => { off(); lang() }
  })
  const amount = (n: number) => n.toLocaleString(undefined, { maximumFractionDigits: 2 }) + ' ' + view?.Unit
  const short = (n: number) => Number(n.toFixed(n >= 10 ? 0 : n >= 1 ? 1 : 2)).toLocaleString()
  const ritual = $derived(view?.Kind === 'ritual')
  const title = $derived(ritual ? t('ritual.title') : view?.Kind ? t('stash.kind.' + view.Kind) : t('stash.title'))
  // The card stands right of the grid, or right of the special tab's slots.
  const cardLeft = $derived.by(() => {
    if (!view) return '36%'
    if (view.Grid?.Cols) return (view.Grid.X + (view.Grid.Cols + 0.3) * view.Grid.Cell) / dpr + 'px'
    const right = Math.max(0, ...(view.Slots ?? []).map(s => s.X + s.W))
    return right ? (right + 16) / dpr + 'px' : '36%'
  })
</script>

{#if view?.At}
  {#each view.Marks ?? [] as mark}
    <div class="mark" style:left={(view.Grid.X + mark.Col * view.Grid.Cell) / dpr + 'px'}
      style:top={(view.Grid.Y + mark.Row * view.Grid.Cell) / dpr + 'px'}
      style:width={mark.W * view.Grid.Cell / dpr + 'px'} style:height={mark.H * view.Grid.Cell / dpr + 'px'}>
      <span>{Number(mark.Value.toFixed(1))}</span>
    </div>
  {/each}
  {#each view.Slots ?? [] as slot}
    {#if slot.Value > 0 || slot.DeferRank > 0}
      <div class="slot" class:best={ritual && slot.Rank > 0 && slot.Rank <= 3} class:deferred={slot.DeferRank > 0}
        style:left={slot.X / dpr + 'px'} style:top={slot.Y / dpr + 'px'}
        style:width={slot.W / dpr + 'px'} style:height={slot.H / dpr + 'px'}>
        {#if ritual && (slot.Rank || slot.DeferRank)}
          <em>{slot.Rank ? t('ritual.rank', slot.Rank) : t('ritual.defer', slot.DeferRank)}</em>
        {/if}
        <span class:unsure={slot.Unsure}>{short(slot.Value)}</span>
      </div>
    {/if}
  {/each}
  <aside style:left={cardLeft}>
    <header>{title} <time>{clock(view.Recorded || view.At)}</time></header>
    {#if view.Message}
      <p>{t((['loading','error'].includes(view.Message) ? 'invscan.' : 'stash.') + view.Message)}</p>
    {:else}
      {#if view.Recorded}<small>{t('publicStash.source')}</small>{/if}
      <strong>{amount(view.Total)}</strong>
      {#each view.Tabs??[] as tab}<div class="item"><span>{tab.Name}</span><b>{amount(tab.Value)}</b></div>{/each}
      {#if view.Delta != null}<p>{t('stash.delta', (view.Delta >= 0 ? '+' : '') + amount(view.Delta))}</p>{/if}
      {#each view.Items ?? [] as item}
        <div class="item"><span>{item.Name} ×{item.Count}</span><b>{amount(item.Value)}</b></div>
      {/each}
      <small>{t('stash.unknown', view.Unknown)}</small>
      {#if ritual}
        {#if view.Tribute >= 0}<p>{t('ritual.tribute', view.Tribute.toLocaleString())}</p>{/if}
        {#each (view.Slots ?? []).filter(s => s.Rank > 0 && s.Rank <= 3) .sort((a, b) => a.Rank - b.Rank) as s}
          <div class="item"><span>{t('ritual.rank', s.Rank)} {s.Name}</span>
            <b>{s.PerTribute > 0 ? t('ritual.perTribute', amount(s.PerTribute)) : amount(s.Value)}</b></div>
        {/each}
        <small>{t('ritual.costHint')}</small>
      {/if}
    {/if}
    {#if view.Note === 'ocrMissing'}<p class="note">{t('ritual.ocrMissing')}</p>{/if}
  </aside>
{/if}

<style>
  aside { position: fixed; top: 12%; padding: .55em .8em; border: 1px solid var(--ui-line-strong,#555042);
    border-radius: 4px; background: var(--ui-sunk,#111310); color: var(--ui-gold-bright,#e2d6b8);
    font-size: clamp(12px,1.25vh,24px); line-height: 1.4; font-variant-numeric: tabular-nums; }
  header,.item { display: flex; justify-content: space-between; gap: 1em; }
  header,small,time { color: var(--ui-muted,#aaa); }
  strong { font-size: 1.4em; }
  p { margin: .15em 0; }
  .mark { position: fixed; box-sizing: border-box; border: 1px solid #edc261; text-align: right;
    display: grid; justify-items: end; align-items: end; }
  .mark span { background: #17140e; color: #ffdb86; font: 10px sans-serif; }
  /* A special tab's slot or a Ritual item: its worth on the lower edge,
     the Ritual rank on the upper. */
  .slot { position: fixed; box-sizing: border-box; display: flex; flex-direction: column;
    justify-content: space-between; align-items: flex-end; pointer-events: none;
    font: 600 clamp(10px, 1.05vh, 18px) sans-serif; font-variant-numeric: tabular-nums; }
  .slot span, .slot em { background: rgb(23 20 14 / 88%); color: #ffdb86; padding: 0 .25em; border-radius: 2px; font-style: normal; }
  .slot em { align-self: flex-start; color: #e2d6b8; }
  .slot.best { border: 2px solid #edc261; }
  .slot.best em { background: #edc261; color: #17140e; }
  .slot.deferred em { color: #9fc4e8; }
  .slot .unsure { opacity: .65; }
  .note { max-width: 22em; color: #f0b27a; white-space: normal; }
</style>
