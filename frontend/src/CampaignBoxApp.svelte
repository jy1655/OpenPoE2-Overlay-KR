<script lang="ts">
  // The campaign box: over the game while the player is in a campaign area,
  // it says what to watch for there; in an endgame map, the map's biomes,
  // its boss and the resistances the boss calls for. It lets clicks through and is only as
  // tall as its notes (boxFit); while being placed it takes the mouse.
  // With the layout pictures on (the grip's 지형 button), a campaign area
  // that has them shows one under its title, stepped through from the grip.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { CampaignService } from '../bindings/poe2filter/internal/app'
  import type { CampaignProgressView, CampaignStatusView } from '../bindings/poe2filter/internal/app/models'
  import PatchCheck from './lib/PatchCheck.svelte'
  import { boxDrag } from './lib/boxDrag'
  import { boxFit } from './lib/boxFit'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { areaLang, areaName, biomes, damageLabel, noteMark, resists, say } from './lib/campaign'

  let view = $state<CampaignStatusView | null>(null)
  const placing = $derived(!!view?.placing)
  const area = $derived(view?.area ?? null)
  const map = $derived(view?.map ?? null)
  const picture = $derived(view?.layoutOn ? (view.layout?.pictures?.[view.layoutAt] ?? null) : null)
  const pictureCount = $derived(view?.layout?.pictures?.length ?? 0)
  // The background's opacity (tracker > campaign); the text stays opaque.
  const background = $derived((view?.opacity || 62) / 100)
  // The shown character's checklist (tracker > campaign > 진행 기록): its
  // share done and which of this area's rewards are done.
  let progress = $state<CampaignProgressView | null>(null)
  const doneNotes = $derived.by(() => {
    const out = new Set<number>()
    if (!progress || !area) return out
    const done = new Set(progress.doneKeys ?? [])
    for (const r of progress.rewards ?? []) if (r.area === area.id && done.has(r.key)) out.add(r.note)
    return out
  })
  function loadProgress() {
    CampaignService.GetCampaignProgress().then((p) => (progress = p)).catch(() => {})
  }

  onMount(() => {
    for (const el of [document.documentElement, document.body]) {
      el.style.setProperty('background', 'transparent', 'important')
      el.style.overflow = 'hidden'
      el.style.userSelect = 'none'
    }
    CampaignService.GetCampaignStatus().then((v) => (view = v)).catch(() => {})
    loadProgress()
    const off = Events.On('campaign-status', (event) => {
      view = event.data as CampaignStatusView
      loadProgress()
    })
    const offProgress = Events.On('campaign-progress', (event) => (progress = event.data as CampaignProgressView))
    const offLang = followAppLanguage()
    return () => {
      off()
      offProgress()
      offLang()
    }
  })

  // A picture's branch of clues, "2_1" → "2 › 1" ("x": any).
  function layoutPath(path: string) {
    return path
      .split('_')
      .map((step) => (step === 'x' ? t('campaign.layoutAny') : step))
      .join(' › ')
  }

  // Clicks go through to the game except while placing.
  $effect(() => {
    for (const el of [document.documentElement, document.body]) el.style.pointerEvents = placing ? 'auto' : 'none'
  })
</script>

{#if placing}
  <div class="box placing" use:boxDrag={{ box: 'campaign' }}>
    <div class="line"><span class="drag">⠿ {t('earnings.drag')}</span></div>
    <div class="buttons">
      <button title={t('tracker.placeSave')} onclick={() => CampaignService.FinishCampaignBoxPlace(true)}>✓ {t('earnings.save')}</button>
      <button title={t('tracker.placeCancel')} onclick={() => CampaignService.FinishCampaignBoxPlace(false)}>✕</button>
    </div>
  </div>
{:else if area}
  <div class="box" class:pictured={!!picture} style:--bg={background} use:boxFit={'campaign'}>
    <div class="head">
      <span class="name" lang={areaLang(area)}>{areaName(area)}</span>
      {#if view}<span class="act">{say({ en: view.actEn, tr: view.actTr, ko: view.actKo })}{#if progress?.character && progress.total} · <span class="num" title={t('cp.boxHint', progress.character)}>{progress.percent}%</span>{/if}</span>{/if}
    </div>
    {#if picture}
      <figure class="layout">
        <img src={picture.url} alt={t('campaign.layoutAlt', areaName(area))} />
        <figcaption>{t('campaign.layoutCaption', layoutPath(picture.path), view!.layoutAt + 1, pictureCount)}</figcaption>
      </figure>
    {/if}
    <ul>
      {#each area.notes as note, i (i)}
        <li class={note.kind} class:done={doneNotes.has(i)}><span class="mark">{doneNotes.has(i) ? '✓' : noteMark(note.kind)}</span><span>{say(note)}</span></li>
      {/each}
    </ul>
  </div>
{:else if map}
  <div class="box" style:--bg={background} use:boxFit={'campaign'}>
    <div class="head">
      <span class="name" lang={areaLang(map)}>{areaName(map)}</span>
      <span class="act">{t('atlas.map')}</span>
    </div>
    <PatchCheck tools={['atlas']} />
    <ul>
      {#if biomes(map).length}
        <li class="tip"><span class="mark">·</span><span>{t('atlas.biomes')}: {biomes(map).join(', ')}</span></li>
      {/if}
      {#each map.bosses ?? [] as boss, i (i)}
        <li class="must"><span class="mark">★</span><span lang={areaLang(boss)}>{t('atlas.boss')}: {areaName(boss)}</span></li>
        {#if boss.damage?.length}
          <li class="tip"><span class="mark">·</span><span>{t('atlas.damage')}: {boss.damage.map(damageLabel).join(', ')}</span></li>
        {/if}
        {#if resists(boss).length}
          <li class="next"><span class="mark">→</span><span>{t('atlas.resists')}: {resists(boss).map(damageLabel).join(', ')}</span></li>
        {/if}
      {:else}
        <li class="tip"><span class="mark">·</span><span>{t('atlas.noBoss')}</span></li>
      {/each}
    </ul>
  </div>
{/if}

<style>
  .box {
    box-sizing: border-box;
    width: 100vw;
    max-height: 330px;
    padding: 5px 10px 6px;
    border: 1px solid rgba(175, 145, 90, 0.5);
    border-radius: 5px;
    background: rgba(10, 8, 6, var(--bg, 0.62));
    color: #e8dcc0;
    font-size: 13px;
    line-height: 17px;
    text-shadow: 0 1px 2px #000, 0 0 3px #000;
    overflow: hidden;
  }
  /* campaignBoxHeight, and campaignLayoutHeight more with a picture */
  .box.pictured {
    max-height: 680px;
  }
  .box.placing {
    height: 100vh;
    border: 1px dashed #f3d38a;
    background: rgba(10, 8, 6, 0.8);
    cursor: move;
  }
  .head {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 10px;
    margin-bottom: 3px;
    padding-bottom: 3px;
    border-bottom: 1px solid rgba(175, 145, 90, 0.35);
  }
  .name {
    color: #f3d38a;
    font-weight: 600;
  }
  .act {
    flex: none;
    max-width: 55%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: #a89a7c;
    font-size: 11.5px;
  }
  .layout {
    margin: 2px 0 4px;
    text-align: center;
  }
  .layout img {
    display: block;
    width: 100%;
    max-height: 320px;
    object-fit: contain;
    border-radius: 3px;
    background: #000;
  }
  .layout figcaption {
    color: #a89a7c;
    font-size: 11px;
    line-height: 15px;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    gap: 6px;
  }
  .mark {
    flex: none;
    width: 12px;
    text-align: center;
  }
  li.must {
    color: #f3d38a;
    font-weight: 600;
  }
  li.must.done {
    color: #a89a7c;
    font-weight: 400;
    text-decoration: line-through;
  }
  li.optional {
    color: #b9c9a8;
  }
  li.tip {
    color: #d8ccb0;
  }
  li.next {
    color: #a9cbe8;
  }
  .drag {
    color: #cbbd9c;
  }
  .buttons {
    display: flex;
    gap: 6px;
    margin-top: 2px;
  }
  .buttons button {
    border: 1px solid rgba(175, 145, 90, 0.7);
    border-radius: 3px;
    background: #2a2217;
    color: #f3d38a;
    font-size: 11.5px;
    padding: 0 7px;
    line-height: 17px;
    cursor: pointer;
  }
</style>
