<script lang="ts">
  // A box's grip: the small "::" by the top-right corner of a box over the
  // game (?box=loot|expedition|earnings|campaign). The box lets clicks through to
  // the game; the grip takes them, and dragging it moves the box, which
  // stays where it is let go.
  // The campaign box's grip also holds its buttons: the layout pictures
  // (지형: show or hide them, ◀ ▶ step through them; for an area without
  // pictures, open its page on PoE2DB) and the AI question.
  import { onMount } from 'svelte'
  import { boxDrag } from './lib/boxDrag'

  import { Call, Events } from '@wailsio/runtime'
  import { AppService, CampaignService } from '../bindings/poe2filter/internal/app'
  import type { CampaignStatusView } from '../bindings/poe2filter/internal/app/models'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'

  const box = new URLSearchParams(location.search).get('box') || 'loot'

  let view = $state<CampaignStatusView | null>(null)
  const pictures = $derived(view?.layout?.pictures?.length ?? 0)
  const page = $derived(view?.layout?.page || view?.layout?.wiki || '')
  function layoutTitle() {
    if (pictures) return view?.layoutOn ? t('campaign.layoutHide') : t('campaign.layoutShow')
    return page ? t('campaign.layoutPage') : t('campaign.layoutNone')
  }

  onMount(() => {
    for (const el of [document.documentElement, document.body]) {
      el.style.setProperty('background', 'transparent', 'important')
      el.style.overflow = 'hidden'
      el.style.userSelect = 'none'
      el.style.margin = '0'
    }
    if (box !== 'campaign') return
    CampaignService.GetCampaignStatus().then((v) => (view = v)).catch(() => {})
    const off = Events.On('campaign-status', (event) => (view = event.data as CampaignStatusView))
    const offLang = followAppLanguage()
    return () => {
      off()
      offLang()
    }
  })
</script>

<div class="grip" use:boxDrag={{ box }}>::{#if box === 'campaign'}
    {#if view?.layoutOn && pictures > 1}<button class="step" title={t('campaign.layoutPrev')} onclick={() => CampaignService.StepCampaignLayout(-1)}>◀</button>{/if}
    <button class:on={view?.layoutOn} disabled={!pictures && !page} title={layoutTitle()} onclick={() => CampaignService.ToggleCampaignLayout()}>{pictures ? t('campaign.layout') : t('campaign.layoutLink')}</button>
    {#if view?.layoutOn && pictures > 1}<button class="step" title={t('campaign.layoutNext')} onclick={() => CampaignService.StepCampaignLayout(1)}>▶</button>{/if}
    <button onclick={() => Call.ByName('poe2filter/internal/app.AppService.OpenAIQuestion')}>{t('ai.ask')}</button>{/if}</div>

<style>
  /* Solid: a window that takes the mouse shows no see-through ground. */
  .grip {
    box-sizing: border-box;
    width: 100vw;
    height: 100vh;
    display: flex;
    align-items: center;
    justify-content: center;
    border: 1px solid #5c4c30;
    border-radius: 2px;
    background: #14110c;
    color: #b8a988;
    font: 700 9px/1 sans-serif;
    letter-spacing: -1px;
    cursor: move;
  }
  button { font: 10px sans-serif; padding: 1px 3px; margin-left: 3px; color: inherit; background: transparent; border: 0; cursor: pointer; }
  button.step { padding: 1px 1px; margin-left: 1px; }
  button.on { color: #f3d38a; }
  button:disabled { opacity: 0.4; cursor: default; }
  .grip:hover {
    color: #f3d38a;
    border-color: #b8975a;
  }
</style>
