<script lang="ts">
  // The cheat sheet box over the game (Alt+C steps through the picked
  // sheets). It lets clicks through; its grip moves it, and its size follows
  // the sheet scale setting. The app's own sheets are drawn from its data,
  // the player's are their text or image.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService, CheatSheetService, CampaignService } from '../bindings/poe2filter/internal/app'
  import type { CheatSheetView } from '../bindings/poe2filter/internal/app/models'
  import type { Guide } from '../bindings/poe2filter/internal/campaign/models'
  import type { Settings } from '../bindings/poe2filter/internal/overlay/models'
  import { currentLang, t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { areaName, say } from './lib/campaign'
  import { keyLines, rewardLines, waystoneLines, type SheetLine } from './lib/cheatSheets'

  let view = $state<CheatSheetView | null>(null)
  let settings = $state<Settings | null>(null)
  let guide = $state<Guide | null>(null)
  let image = $state('')

  function load(v: CheatSheetView) {
    view = v
    image = ''
    if (v.sheet?.kind === 'image') {
      const id = v.sheet.id
      CheatSheetService.CheatSheetImage(id).then((url) => { if (view?.sheet?.id === id) image = url }).catch(() => {})
    }
    if (v.id === 'builtin:keys') AppService.GetOverlaySettings().then((s) => (settings = s)).catch(() => {})
    if (v.id === 'builtin:rewards' && !guide) CampaignService.GetCampaignGuide().then((g) => (guide = g)).catch(() => {})
  }

  onMount(() => {
    for (const el of [document.documentElement, document.body]) {
      el.style.setProperty('background', 'transparent', 'important')
      el.style.overflow = 'hidden'
      el.style.userSelect = 'none'
      el.style.pointerEvents = 'none'
    }
    CheatSheetService.CurrentCheatSheet().then(load).catch(() => {})
    const off = Events.On('cheatsheet', (event) => load(event.data as CheatSheetView))
    const offLang = followAppLanguage()
    return () => { off(); offLang() }
  })

  const title = $derived.by(() => {
    if (!view?.id) return ''
    if (view.sheet) return view.sheet.name
    return t('sheet.builtin.' + view.id.slice('builtin:'.length))
  })
  const lines = $derived.by((): SheetLine[] => {
    switch (view?.id) {
      case 'builtin:keys': return settings ? keyLines(settings, t) : []
      case 'builtin:rewards': return guide ? rewardLines(guide, say, areaName) : []
      case 'builtin:waystone': return waystoneLines(currentLang() === 'ko')
    }
    return []
  })
  const zoom = $derived((view?.scale || 100) / 100)
</script>

{#if view?.id}
  <div class="sheet" style="zoom: {zoom}; width: {100 / zoom}vw; height: {100 / zoom}vh">
    <div class="head">
      <span class="name">{title}</span>
      {#if view.count > 1}<span class="count">{view.index + 1} / {view.count}</span>{/if}
    </div>
    {#if view.sheet?.kind === 'image'}
      {#if image}<img src={image} alt={view.sheet.name} />{/if}
    {:else if view.sheet}
      <pre>{view.sheet.text}</pre>
    {:else}
      <ul class:columns={view.id === 'builtin:rewards'}>
        {#each lines as line, i (i)}
          <li class:head={line.head}><span>{line.label}</span>{#if line.value}<b>{line.value}</b>{/if}</li>
        {:else}
          <li class="empty">{t('sheet.empty')}</li>
        {/each}
      </ul>
      {#if view.id === 'builtin:waystone'}<p class="foot">{t('sheet.waystoneFoot')}</p>{/if}
    {/if}
  </div>
{/if}

<style>
  .sheet {
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    padding: 6px 10px 8px;
    border: 1px solid rgba(175, 145, 90, 0.5);
    border-radius: 5px;
    background: rgba(10, 8, 6, 0.78);
    color: #e8dcc0;
    font-size: 13px;
    line-height: 17px;
    text-shadow: 0 1px 2px #000, 0 0 3px #000;
    overflow: hidden;
  }
  .head { display:flex; justify-content:space-between; align-items:baseline; gap:10px; margin-bottom:4px; padding-bottom:3px; border-bottom:1px solid rgba(175,145,90,.35); }
  .name { color:#f3d38a; font-weight:600; }
  .count { color:#b9a982; font-size:11px; }
  ul { margin:0; padding:0; list-style:none; overflow:hidden; }
  li { display:flex; justify-content:space-between; gap:10px; padding:1px 0; }
  li b { color:#f3d38a; font-weight:600; white-space:nowrap; }
  li.head { margin-top:5px; color:#f3d38a; font-weight:600; border-bottom:1px solid rgba(175,145,90,.2); }
  li.empty { color:#b9a982; }
  /* The rewards are many: two columns, each reward on one line with its area. */
  ul.columns { columns:2; column-gap:12px; font-size:11px; line-height:14px; }
  ul.columns li { display:block; break-inside:avoid; }
  ul.columns li b { margin-left:4px; color:#b9a982; font-weight:normal; white-space:normal; }
  ul.columns li.head { break-after:avoid; }
  pre { margin:0; white-space:pre-wrap; font:inherit; overflow:hidden; }
  img { flex:1; min-height:0; width:100%; object-fit:contain; }
  .foot { margin:6px 0 0; color:#b9a982; font-size:11px; }
</style>
