import { mount } from 'svelte'
import '@fontsource/cinzel/500.css'
import '@fontsource/cinzel/700.css'
import './app.css'
import '../public/ui-theme.css'
import QuickLinks from './lib/QuickLinks.svelte'
import App from './App.svelte'
import OverlayApp from './OverlayApp.svelte'
import MarketApp from './MarketApp.svelte'
import CraftApp from './CraftApp.svelte'
import ExpeditionApp from './ExpeditionApp.svelte'
import TrackerApp from './TrackerApp.svelte'
import EarningsApp from './EarningsApp.svelte'
import ExpeditionStripApp from './ExpeditionStripApp.svelte'
import StashApp from './StashApp.svelte'
import InvScanApp from './InvScanApp.svelte'
import LootBoxApp from './LootBoxApp.svelte'
import CampaignBoxApp from './CampaignBoxApp.svelte'
import SpeedrunBoxApp from './SpeedrunBoxApp.svelte'
import GripApp from './GripApp.svelte'
import TradeWhisperApp from './TradeWhisperApp.svelte'
import CheatSheetApp from './CheatSheetApp.svelte'
import { installWheelNumbers } from './lib/wheelNumbers'
import { followUIZoom } from './lib/uiZoom'
import { followUITheme } from './lib/uiTheme'

import { AppService } from '../bindings/poe2filter/internal/app'
import { loadPackModifiers } from './lib/regex/catalog'
import { loadPackCurrency } from './lib/economyMarket'

const view = new URLSearchParams(location.search).get('view')
const target = document.getElementById('app')!
async function start() {
  if ((!view || view === 'overlay') && await AppService.ActiveDataPack().catch(() => false)) {
    await Promise.allSettled(view ? [loadPackModifiers()] : [loadPackModifiers(), loadPackCurrency()])
  }
  mountWindow()
}

function mountWindow() {
  followUITheme()
  if (view === 'quicklinks') mount(QuickLinks, {target, props:{floating:true}})
  else if (view === 'overlay') mount(OverlayApp, { target })
  else if (view === 'craft') mount(CraftApp, { target })
  else if (view === 'market') mount(MarketApp, { target })
  else if (view === 'expedition') mount(ExpeditionApp, { target })
  else if (view === 'tracker') mount(TrackerApp, { target })
  else if (view === 'earnings') mount(EarningsApp, { target })
  else if (view === 'expstrip') mount(ExpeditionStripApp, { target })
  else if (view === 'stash') mount(StashApp, { target })
  else if (view === 'invscan') mount(InvScanApp, { target })
  else if (view === 'lootbox') mount(LootBoxApp, { target })
  else if (view === 'campaignbox') mount(CampaignBoxApp, { target })
  else if (view === 'speedrunbox') mount(SpeedrunBoxApp, { target })
  else if (view === 'grip') mount(GripApp, { target })
  else if (view === 'tradewhispers') mount(TradeWhisperApp, { target })
  else if (view === 'cheatsheet') mount(CheatSheetApp, { target })
  else mount(App, { target, props: { win: view === 'settings' ? 'settings' : 'panel' } })
  installWheelNumbers()
  if (view === 'overlay' || view === 'craft' || view === 'market') followUIZoom(view)
  else if (!view || view === 'settings') followUIZoom(view ?? 'panel')
}
void start()
