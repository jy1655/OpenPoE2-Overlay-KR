import { mount } from 'svelte'
import '@fontsource/cinzel/500.css'
import '@fontsource/cinzel/700.css'
import './app.css'
import '../public/ui-theme.css'
import App from './App.svelte'
import * as views from './views'
import { installWheelNumbers } from './lib/wheelNumbers'
import { followUIZoom } from './lib/uiZoom'
import { followUITheme } from './lib/uiTheme'

import { UpdateService } from '../bindings/poe2filter/internal/app'
import { loadPackModifiers } from './lib/regex/catalog'
import { loadPackCurrency } from './lib/economyMarket'

const view = new URLSearchParams(location.search).get('view')
const target = document.getElementById('app')!
async function start() {
  if ((!view || view === 'overlay') && await UpdateService.ActiveDataPack().catch(() => false)) {
    await Promise.allSettled(view ? [loadPackModifiers()] : [loadPackModifiers(), loadPackCurrency()])
  }
  mountWindow()
}

function mountWindow() {
  followUITheme()
  const component = view && Object.hasOwn(views, view) ? views[view as keyof typeof views] : undefined
  if (view === 'quicklinks') mount(views.quicklinks, { target, props: { floating: true } })
  else if (component) mount(component, { target })
  else mount(App, { target, props: { win: view === 'settings' ? 'settings' : 'panel' } })
  installWheelNumbers()
  if (view === 'overlay' || view === 'craft' || view === 'market') followUIZoom(view)
  else if (!view || view === 'settings') followUIZoom(view ?? 'panel')
}
void start()
