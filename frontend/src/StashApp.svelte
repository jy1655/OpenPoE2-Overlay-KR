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
    Call.ByName('poe2filter/internal/app.AppService.GetStashView').then(v => accept(v as View)).catch(() => {})
    const lang = followAppLanguage()
    return () => { off(); lang() }
  })
  const amount = (n: number) => n.toLocaleString(undefined, { maximumFractionDigits: 2 }) + ' ' + view?.Unit
</script>

{#if view?.At}
  {#each view.Marks ?? [] as mark}
    <div class="mark" style:left={(view.Grid.X + mark.Col * view.Grid.Cell) / dpr + 'px'}
      style:top={(view.Grid.Y + mark.Row * view.Grid.Cell) / dpr + 'px'}
      style:width={mark.W * view.Grid.Cell / dpr + 'px'} style:height={mark.H * view.Grid.Cell / dpr + 'px'}>
      <span>{Number(mark.Value.toFixed(1))}</span>
    </div>
  {/each}
  <aside style:left={view.Grid.Cols ? (view.Grid.X + (view.Grid.Cols + 0.3) * view.Grid.Cell) / dpr + 'px' : '36%'}>
    <header>{t('stash.title')} <time>{clock(view.Recorded || view.At)}</time></header>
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
    {/if}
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
</style>
