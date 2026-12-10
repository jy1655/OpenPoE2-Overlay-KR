<script lang="ts">
  import { settingsChanges } from "./lib/settingsChanges"
  import PatchCheck from './lib/PatchCheck.svelte'
  // The tracker: an ordinary window meant to stay open beside the game. Its
  // tabs grow one by one: the account's merchant sales, and the Expedition
  // rewards chosen map by map.
  import { onDestroy, onMount } from 'svelte'
  import { Events, Window } from '@wailsio/runtime'
  import { AppService, ExpeditionHistoryService, LootService, CampaignService, TradeService } from '../bindings/poe2filter/internal/app'
  import type { CampaignStatusView, ExpeditionEntry, ExpeditionHistoryView, LootLogView, LootMap, LootSessionView, TradeHistoryView, TradeSale } from '../bindings/poe2filter/internal/app/models'
  import type { Guide } from '../bindings/poe2filter/internal/campaign/models'
  import type { Run } from '../bindings/poe2filter/internal/lootlog/models'
  import type { Settings } from '../bindings/poe2filter/internal/overlay/models'
  import type { Total } from '../bindings/poe2filter/internal/tradehistory/models'
  import { t, locale } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { clock, money, relative, until } from './lib/format'
  import { currencyInfo } from './lib/currencies.svelte'
  import SalesReport from './lib/SalesReport.svelte'
  import Toggle from './lib/Toggle.svelte'
  import { BOX_ONLY, FIGURES, doubtText, duration, fieldLabel, fieldValue, liveTimes, signedShort, type FarmData } from './lib/farm'
  import { areaLang, areaName, noteMark, say } from './lib/campaign'
  import CampaignProgress from './lib/CampaignProgress.svelte'
  import NewDot from './lib/NewDot.svelte'
  import { isNew, opened } from './lib/home.svelte'
  import SpeedrunTimes from './lib/SpeedrunTimes.svelte'
  import { fold } from './lib/wordMatch'
  import ConfirmDialog from './lib/ConfirmDialog.svelte'

  type Tab = 'sales' | 'expedition' | 'loot' | 'campaign'
  let tab = $state<Tab>('sales')
  let view = $state<TradeHistoryView | null>(null)
  let exp = $state<ExpeditionHistoryView | null>(null)
  let loot = $state<LootLogView | null>(null)
  let guide = $state<Guide | null>(null)
  let campaign = $state<CampaignStatusView | null>(null)
  // The campaign tab shows the guide or the speedrun's times.
  let campaignView = $state<'guide' | 'times' | 'progress'>('guide')
  // When the view arrived, for the quota countdown.
  let viewAt = $state(Date.now())
  let now = $state(Date.now())
  let query = $state('')
  let busy = $state(false)
  let clearError = $state('')
  let settings = $state<Settings | null>(null)

  function accept(next: TradeHistoryView) {
    view = next
    viewAt = Date.now()
  }

  let timer: ReturnType<typeof setInterval> | undefined
  onMount(() => {
    TradeService.GetTradeHistory().then(accept).catch(() => {})
    ExpeditionHistoryService.GetExpeditionHistory().then((v) => (exp = v)).catch(() => {})
    LootService.GetLootLog().then((v) => (loot = v)).catch(() => {})
    AppService.GetOverlaySettings().then((s) => (settings = s)).catch(() => {})
    CampaignService.GetCampaignGuide().then((g) => (guide = g)).catch(() => {})
    CampaignService.GetCampaignStatus().then((v) => (campaign = v)).catch(() => {})
    const offGuideToggle = Events.On('campaign-box-enabled', (event) => { if (settings) settings.campaign_box = Boolean(event.data) })
    const offCampaign = Events.On('campaign-status', (event) => (campaign = event.data as CampaignStatusView))
    const off = Events.On('trade-history', (event) => accept(event.data as TradeHistoryView))
    const offExp = Events.On('expedition-history', (event) => (exp = event.data as ExpeditionHistoryView))
    const offLoot = Events.On('loot-log', (event) => (loot = event.data as LootLogView))
    const offLang = followAppLanguage()
    timer = setInterval(() => (now = Date.now()), 1000)
    return () => {
      off()
      offExp()
      offLoot()
      offGuideToggle()
      offCampaign()
      offLang()
    }
  })
  onDestroy(() => clearInterval(timer))

  const nextAt = $derived(view ? viewAt + view.nextInSec * 1000 : 0)
  const canRefresh = $derived(!!view && view.enabled && view.signedIn && !view.fetching && !busy && nextAt <= now)

  async function refresh() {
    busy = true
    try {
      accept(await TradeService.RefreshTradeHistory())
    } finally {
      busy = false
    }
  }

  async function saveSettings(change: (s: Settings) => void) {
    const current = await AppService.GetOverlaySettings()
    const before = structuredClone(current)
    change(current)
    settings = await AppService.SaveOverlaySettings(settingsChanges(before, current))
  }

  // A question asked in the app's own dialog before something is deleted or
  // merged: the action's own name is the answer that goes ahead.
  type Ask = { message: string; confirmLabel: string; warn: boolean; resolve: (ok: boolean) => void }
  let ask = $state<Ask | null>(null)
  function confirmAsk(message: string, confirmLabel: string, warn = true) {
    return new Promise<boolean>((resolve) => (ask = { message, confirmLabel, warn, resolve }))
  }
  function answer(ok: boolean) {
    ask?.resolve(ok)
    ask = null
  }

  async function clearAll() {
    if (!(await confirmAsk(t('tracker.clearConfirm'), t('tracker.clear')))) return
    clearError = ''
    try { accept(await TradeService.ClearTradeHistory()) }
    catch (e) { clearError = String(e) }
  }

  async function resetMap() {
    if (!(await confirmAsk(t('expedition.hist.resetConfirm'), t('expedition.hist.reset')))) return
    exp = await ExpeditionHistoryService.ResetExpeditionMap()
  }

  async function deleteChoice(e: ExpeditionEntry) {
    exp = await ExpeditionHistoryService.DeleteExpeditionChoice(String(e.at))
  }

  async function clearExpedition() {
    if (!(await confirmAsk(t('expedition.hist.clearConfirm'), t('expedition.hist.clear')))) return
    exp = await ExpeditionHistoryService.ClearExpeditionHistory()
  }

  let expPlaceError = $state('')
  async function placeExpedition() {
    expPlaceError = (await ExpeditionHistoryService.PlaceExpeditionStrip()) ?? ''
  }

  async function setStrip(on: boolean) {
    exp = await ExpeditionHistoryService.SetExpeditionStrip(on)
    settings = await AppService.GetOverlaySettings()
  }

  function rewardName(e: ExpeditionEntry) {
    const name = e.display || e.name || e.text
    return e.countKnown && e.count > 1 ? `${e.count}× ${name}` : name
  }

  function expWorth(valueEx: number) {
    return valueEx > 0 ? money(valueEx, exp?.divineEx ?? 0) : '—'
  }

  // The history by day, and in a day by map: one group per map instance
  // (same id and seed), its choices newest first.
  type ExpMap = { key: string; map: string; area: string; level: number; entries: ExpeditionEntry[]; valueEx: number; open: boolean; from: number; to: number }
  type ExpDay = { key: string; label: string; maps: ExpMap[]; valueEx: number; count: number }
  const expDays = $derived.by(() => {
    const out: ExpDay[] = []
    for (const e of exp?.entries ?? []) {
      const d = new Date(e.at)
      const key = `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`
      let day = out[out.length - 1]
      if (!day || day.key !== key) {
        day = { key, label: d.toLocaleDateString(locale(), { weekday: 'long', day: 'numeric', month: 'long' }), maps: [], valueEx: 0, count: 0 }
        out.push(day)
      }
      const at = d.getTime()
      const mapKey = `${e.area}|${e.seed ?? ''}`
      let group = day.maps[day.maps.length - 1]
      if (!group || group.key !== mapKey) {
        group = { key: mapKey, map: e.map, area: e.area, level: e.level, entries: [], valueEx: 0, open: false, from: at, to: at }
        day.maps.push(group)
      }
      group.entries.push(e)
      group.valueEx += e.valueEx
      group.open ||= !e.done
      group.from = Math.min(group.from, at)
      group.to = Math.max(group.to, at)
      day.valueEx += e.valueEx
      day.count++
    }
    return out
  })


  // The loot log: the league's sessions, newest first, each with its maps
  // by day and map, newest first.
  function lootWorth(valueEx: number) {
    return valueEx > 0 ? money(valueEx, loot?.divineEx ?? 0) : '—'
  }
  type LootDay = { key: string; label: string; maps: LootMap[]; valueEx: number }
  function lootDays(maps: LootMap[]) {
    const out: LootDay[] = []
    for (const m of maps) {
      const d = new Date(m.at)
      const key = `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`
      let day = out[out.length - 1]
      if (!day || day.key !== key) {
        day = { key, label: d.toLocaleDateString(locale(), { weekday: 'long', day: 'numeric', month: 'long' }), maps: [], valueEx: 0 }
        out.push(day)
      }
      day.maps.push(m)
      day.valueEx += m.valueEx
    }
    return out
  }
  let lootOpen = $state<Record<string, boolean>>({})
  // A run's items, most worth first (unpriced last, by count).
  function runRows(r: Run) {
    return (r.items ?? [])
      .map((i) => ({ name: i.name, count: i.count, eachEx: i.eachEx, totalEx: i.eachEx * i.count }))
      .sort((a, b) => b.totalEx - a.totalEx || b.count - a.count || a.name.localeCompare(b.name))
  }
  function runNote(r: Run) {
    if (r.unread) return t('loot.unread')
    if (r.noBase) return t('loot.noBase')
    const notes = []
    if (!r.fresh) notes.push(t('loot.stale'))
    if (r.unsure) notes.push(t('loot.unsure', r.unsure))
    return notes.join(' · ')
  }
  function mapWarned(m: LootMap) {
    return (m.runs ?? []).some((r) => r.unread || r.noBase || !r.fresh || (r.unsure ?? 0) > 0)
  }
  async function deleteLoot(m: LootMap) {
    loot = await LootService.DeleteLootMap(String(m.at))
  }
  let lootPlaceError = $state('')
  async function placeLoot() {
    lootPlaceError = (await LootService.PlaceLootBox()) ?? ''
  }
  async function setLootBox(on: boolean) {
    await LootService.SetLootBox(on)
    settings = await AppService.GetOverlaySettings()
    loot = await LootService.GetLootLog()
  }
  const sessions = $derived(loot?.sessions ?? [])
  const current = $derived(sessions[0]?.open ? sessions[0] : null)
  // A session's figures, the last map's gain from its newest run.
  function sessionData(ss: LootSessionView): FarmData {
    const m = ss.maps?.[0]
    const r = m?.runs?.[m.runs.length - 1]
    const lastRun = m && r ? { name: m.map, runEx: r.valueEx, mapEx: m.valueEx, runs: m.runs?.length ?? 1, fresh: r.fresh, noBase: !!(r.noBase || r.unread), unsure: r.unsure ?? 0, exp: r.exp ?? null, gold: r.gold ?? null } : null
    return { farm: ss.farm, session: ss.total, divineEx: loot?.divineEx ?? 0, lastRun, costEx: ss.costEx, expLeft: ss.open ? (loot?.expLeft ?? null) : null }
  }
  // Which sessions are folded open: the open one unless closed, the others
  // only when opened (earlier maps: -1).
  let sessionUnfolded = $state<Record<number, boolean>>({})
  function sessionShown(ss: LootSessionView) {
    return sessionUnfolded[ss.id] ?? ss.open
  }
  function sessionTitle(ss: LootSessionView) {
    return ss.name || t('loot.sessionN', ss.n)
  }
  function sessionWhen(ss: LootSessionView) {
    const day = new Date(ss.start).toLocaleDateString(locale(), { day: 'numeric', month: 'short' })
    return `${day} ${clock(ss.start)}–${ss.open ? t('loot.sessionNow') : clock(ss.end)}`
  }
  function sessionNet(ss: LootSessionView) {
    const net = ss.total.valueEx - ss.costEx
    return net < 0 ? `-${lootWorth(-net)}` : lootWorth(net)
  }
  // The session being renamed or given its cost, and the drafts.
  let editing = $state<{ id: number; what: 'name' | 'cost' } | null>(null)
  let nameDraft = $state('')
  let costDraft = $state('')
  let costUnit = $state<'div' | 'ex'>('div')
  function editName(ss: LootSessionView) {
    editing = { id: ss.id, what: 'name' }
    nameDraft = ss.name
  }
  function editCost(ss: LootSessionView) {
    editing = { id: ss.id, what: 'cost' }
    const div = loot?.divineEx ?? 0
    costUnit = div > 0 ? 'div' : 'ex'
    costDraft = ss.costEx > 0 ? String(+(costUnit === 'div' ? ss.costEx / div : ss.costEx).toFixed(2)) : ''
  }
  async function saveEdit(ss: LootSessionView) {
    if (!editing) return
    if (editing.what === 'name') {
      loot = await LootService.RenameLootSession(ss.id, nameDraft)
    } else {
      const n = parseFloat(costDraft.replace(',', '.'))
      const ex = n > 0 ? (costUnit === 'div' ? n * (loot?.divineEx ?? 0) : n) : 0
      loot = await LootService.SetLootSessionCost(ss.id, ex)
    }
    editing = null
  }
  function editKey(e: KeyboardEvent, ss: LootSessionView) {
    if (e.key === 'Enter') saveEdit(ss)
    if (e.key === 'Escape') editing = null
  }
  async function mergeSession(ss: LootSessionView) {
    if (!(await confirmAsk(t('loot.mergeConfirm', sessionTitle(ss)), t('loot.merge'), false))) return
    loot = await LootService.MergeLootSession(ss.id)
  }
  async function deleteSession(ss: LootSessionView) {
    if (!(await confirmAsk(t('loot.deleteSessionConfirm', sessionTitle(ss)), t('loot.deleteSession')))) return
    loot = await LootService.DeleteLootSession(ss.id)
  }
  function inBox(key: string) {
    return (settings?.loot_box_fields ?? []).includes(key)
  }
  function toggleBox(key: string) {
    saveSettings((s) => {
      const fields = s.loot_box_fields ?? []
      s.loot_box_fields = fields.includes(key) ? fields.filter((k) => k !== key) : [...fields, key]
    })
  }
  async function newLootSession() {
    loot = await LootService.StartLootSession()
  }
  async function clearLoot() {
    if (!(await confirmAsk(t('loot.clearConfirm'), t('loot.clear')))) return
    loot = await LootService.ClearLootLog()
  }
  // The league's maps as a CSV file for a spreadsheet (Excel reads it as
  // UTF-8: it starts with a byte order mark).
  let csvNote = $state('')
  async function exportLoot() {
    csvNote = ''
    try {
      const path = await LootService.ExportLootCSV()
      if (path) csvNote = t('loot.csvSaved', path)
    } catch (e) {
      csvNote = String(e).replace(/^RuntimeError:\s*/i, '')
    }
  }

  // Which map groups are folded open: the current map unless closed, the
  // others only when opened.
  let unfolded = $state<Record<string, boolean>>({})
  function isUnfolded(g: ExpMap) {
    return unfolded[g.key] ?? g.open
  }
  function toggleMap(g: ExpMap) {
    unfolded[g.key] = !isUnfolded(g)
  }

  // The campaign tab: the act picked, or the one the player is in.
  let actPicked = $state<string | null>(null)
  const actShown = $derived(guide?.acts?.find((a) => a.id === (actPicked ?? campaign?.actId)) ?? guide?.acts?.[0] ?? null)
  let campaignPlaceError = $state('')
  async function placeCampaign() {
    campaignPlaceError = (await CampaignService.PlaceCampaignBox()) ?? ''
  }
  async function setCampaignOverPanels(on: boolean) {
    await CampaignService.SetCampaignOverPanels(on)
    settings = await AppService.GetOverlaySettings()
  }
  async function setCampaignOverPanel(panel: string, on: boolean) {
    await CampaignService.SetCampaignOverPanel(panel, on)
    settings = await AppService.GetOverlaySettings()
  }
  async function setCampaignLayout(on: boolean) {
    await CampaignService.SetCampaignLayout(on)
    settings = await AppService.GetOverlaySettings()
  }
  async function setCampaignBox(on: boolean) {
    await CampaignService.SetCampaignBox(on)
    settings = await AppService.GetOverlaySettings()
    campaign = await CampaignService.GetCampaignStatus()
  }

  // Placing the overlay over the game: "" or "noGame" from the last try.
  let placeError = $state('')
  async function place() {
    placeError = (await TradeService.PlaceEarnings()) ?? ''
  }

  function amount(total: Total | undefined) {
    if (!total || !view) return '—'
    return total.valueEx > 0 ? money(total.valueEx, view.divineEx) : '0'
  }

  function unpriced(total: Total | undefined) {
    const list = Object.entries(total?.unpriced ?? {}).filter(([, n]) => (n ?? 0) > 0)
    return list.map(([id, n]) => `${n} ${currencyInfo(id)?.text ?? id}`).join(', ')
  }

  function itemName(s: TradeSale) {
    const it = s.item
    return it.name ? `${it.name}, ${it.typeLine}` : it.typeLine
  }

  // The trade site draws item images on first request (gen/image); with a
  // whole list asking at once some fail. A failed one is asked again a few
  // times, then left as an empty slot rather than a broken-image mark.
  function retryIcon(event: Event) {
    const img = event.currentTarget as HTMLImageElement
    const tries = Number(img.dataset.tries ?? 0)
    if (tries >= 3) {
      img.classList.add('gone')
      return
    }
    img.dataset.tries = String(tries + 1)
    const src = img.dataset.src ?? img.src
    img.dataset.src = src
    setTimeout(() => (img.src = `${src}${src.includes('?') ? '&' : '?'}retry=${tries + 1}`), 2000 * 2 ** tries)
  }

  function rarityClass(s: TradeSale) {
    return (s.item.rarity ?? 'currency').toLowerCase()
  }

  function tooltip(s: TradeSale) {
    const lines = [itemName(s)]
    if (s.item.ilvl) lines.push(`${t('tracker.itemLevel')}: ${s.item.ilvl}`)
    lines.push(...(s.item.mods ?? []))
    if (s.item.corrupted) lines.push('Corrupted')
    return lines.join('\n')
  }

  type Day = { key: string; label: string; sales: TradeSale[]; valueEx: number }
  const days = $derived.by(() => {
    const out: Day[] = []
    const q = fold(query.trim())
    for (const s of view?.sales ?? []) {
      if (q && !fold(itemName(s)).includes(q)) continue
      const d = new Date(s.time)
      const key = `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`
      let day = out[out.length - 1]
      if (!day || day.key !== key) {
        day = { key, label: d.toLocaleDateString(locale(), { weekday: 'long', day: 'numeric', month: 'long' }), sales: [], valueEx: 0 }
        out.push(day)
      }
      day.sales.push(s)
      day.valueEx += s.valueEx
    }
    return out
  })
</script>

<main class="tracker-win">
  <header class="titlebar">
    <img src="/emblem.png" alt="" class="emblem" />
    <h1 lang="en">{t('app.title')}</h1>
    <span class="crumb">{t('tracker.title')}</span>
    <span class="grow"></span>
    <button class="wbtn" title={t('window.minimise')} aria-label={t('window.minimise')} onclick={() => Window.Minimise()}>
      <svg viewBox="0 0 24 24"><path d="M6 12h12" /></svg>
    </button>
    <button class="wbtn" title={t('window.maximise')} aria-label={t('window.maximise')} onclick={() => Window.ToggleMaximise()}>
      <svg viewBox="0 0 24 24"><rect x="6" y="6" width="12" height="12" /></svg>
    </button>
    <button class="wbtn close" title={t('window.close')} aria-label={t('window.close')} onclick={() => Window.Close()}>
      <svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18" /></svg>
    </button>
  </header>

  <nav class="tabs" aria-label={t('tracker.title')}>
    <button class:on={tab === 'sales'} onclick={() => (tab = 'sales')}>{t('tracker.tab.sales')}</button>
    <button class:on={tab === 'expedition'} onclick={() => (tab = 'expedition')}>{t('tracker.tab.expedition')}</button>
    <button class:on={tab === 'loot'} onclick={() => (tab = 'loot')}>{t('tracker.tab.loot')}</button>
    <button class:on={tab === 'campaign'} onclick={() => (tab = 'campaign')}>{t('tracker.tab.campaign')}{#if isNew('tracker.progress')}<NewDot />{/if}</button>
  </nav>

  <section class="body">
    {#if tab === 'campaign'}
      <PatchCheck tools={['atlas','passives','layouts','campaign']} />
      <div class="act-picker sub-tabs">
        <button class:on={campaignView === 'guide'} onclick={() => (campaignView = 'guide')}>{t('speedrun.tabGuide')}</button>
        <button class:on={campaignView === 'times'} onclick={() => (campaignView = 'times')}>{t('speedrun.tabTimes')}</button>
        <button class:on={campaignView === 'progress'} onclick={() => { campaignView = 'progress'; opened('tracker.progress') }}>{t('cp.tab')}{#if isNew('tracker.progress')}<NewDot />{/if}</button>
      </div>
      {#if settings && !settings.enabled}
        <div class="card warn">
          <p>{t('campaign.needOverlay')}</p>
          <button onclick={() => AppService.ShowSettings('')}>{t('header.settings')}</button>
        </div>
      {/if}
      {#if campaignView === 'times'}
        <SpeedrunTimes overlayOn={!!settings?.enabled} />
      {:else if campaignView === 'progress'}
        <CampaignProgress {guide} actId={campaign?.actId ?? ''} areaId={campaign?.area?.id ?? ''} />
      {:else}
        <div class="card overlay-row">
          <p class="muted small">{t('campaign.intro')}</p>
          <Toggle checked={!!settings?.campaign_box} label={t('campaign.box')} hint={t('campaign.boxHintAtlas')} onchange={(v) => setCampaignBox(v)} />
          {#if settings?.campaign_box}
            <Toggle checked={!settings?.campaign_over_panels} label={t('campaign.hideOnPanels')} hint={t('campaign.hideOnPanelsHint')} onchange={(v) => setCampaignOverPanels(!v)} />
            {#if !settings?.campaign_over_panels}
              <div class="panel-kinds">
                <Toggle checked={!settings?.campaign_over_character} label={t('campaign.hideCharacter')} onchange={(v) => setCampaignOverPanel('character', !v)} />
                <Toggle checked={!settings?.campaign_over_skills} label={t('campaign.hideSkills')} onchange={(v) => setCampaignOverPanel('skills', !v)} />
                <Toggle checked={!settings?.campaign_over_passives} label={t('campaign.hidePassives')} onchange={(v) => setCampaignOverPanel('passives', !v)} />
                <p class="muted small">{t('campaign.hidePanelsNote')}</p>
              </div>
            {/if}
            <Toggle checked={!!settings?.campaign_layout} label={t('campaign.layoutSetting')} hint={t('campaign.layoutSettingHint')} onchange={(v) => setCampaignLayout(v)} />
            <div class="place">
              {#if campaign?.placing}
                <span class="muted small">{t('tracker.placeHint')}</span>
                <button class="primary" onclick={() => CampaignService.FinishCampaignBoxPlace(true)}>{t('tracker.placeSave')}</button>
                <button onclick={() => CampaignService.FinishCampaignBoxPlace(false)}>{t('tracker.placeCancel')}</button>
              {:else}
                <button onclick={placeCampaign}>{t('tracker.place')}</button>
                {#if campaignPlaceError === 'noGame'}<span class="muted small">{t('tracker.placeNoGame')}</span>{/if}
              {/if}
            </div>
          {/if}
        </div>
        {#if guide}
          <div class="act-picker">
            {#each guide.acts ?? [] as act (act.id)}
              <button class:on={actShown?.id === act.id} onclick={() => (actPicked = act.id)}>{say(act)}</button>
            {/each}
          </div>
          {#each actShown?.areas ?? [] as area (area.id)}
            <div class="card campaign-area" class:here={campaign?.area?.id === area.id}>
              <h3><span lang={areaLang(area)}>{areaName(area)}</span>{#if campaign?.area?.id === area.id}<span class="here-tag">{t('campaign.here')}</span>{/if}</h3>
              <ul>
                {#each area.notes ?? [] as note, i (i)}
                  <li class={note.kind}><span class="mark">{noteMark(note.kind)}</span><span>{say(note)}</span></li>
                {/each}
              </ul>
            </div>
          {/each}
          <details class="campaign-credit muted small">
            <summary>{t('campaign.credit')}</summary>
            <pre>{guide.credit}</pre>
          </details>
          <p class="muted small">{t('atlas.credit')}</p>
          <p class="muted small">{t('campaign.layoutCredit')}</p>
        {/if}
      {/if}
    {:else if tab === 'loot'}
      {#if !loot}
        <p class="muted">…</p>
      {:else}
        {#if loot.mode === 'off' || (settings && !settings.enabled)}
          <div class="card warn">
            <p>{t('loot.needScan')}</p>
            <button onclick={() => AppService.ShowSettings('')}>{t('header.settings')}</button>
          </div>
        {/if}
        <div class="card overlay-row">
          <p class="muted small">{loot.mode === 'auto' ? t('loot.introAuto') : t('loot.intro', settings?.inventory_scan_hotkey || 'Alt+I')}</p>
          <Toggle checked={loot.box} label={t('loot.box')} hint={t('loot.boxHint')} onchange={(v) => setLootBox(v)} />
          {#if loot.box}
            <div class="place">
              {#if loot.placing}
                <span class="muted small">{t('tracker.placeHint')}</span>
                <button class="primary" onclick={() => LootService.FinishLootBoxPlace(true)}>{t('tracker.placeSave')}</button>
                <button onclick={() => LootService.FinishLootBoxPlace(false)}>{t('tracker.placeCancel')}</button>
              {:else}
                <button onclick={placeLoot}>{t('tracker.place')}</button>
                {#if lootPlaceError === 'noGame'}<span class="muted small">{t('tracker.placeNoGame')}</span>{/if}
              {/if}
            </div>
          {/if}
        </div>
        {#if loot.waiting}
          <div class="card pending">
            <span class="muted small">{loot.mode === 'auto' ? t('loot.waitingAuto', loot.waiting) : t('loot.waiting', loot.waiting, settings?.inventory_scan_hotkey || 'Alt+I')}</span>
          </div>
        {/if}

        {#snippet farmCard(ss: LootSessionView)}
          {@const data = sessionData(ss)}
          <div class="card farm">
            <div class="farm-head">
              <span class="label">{t('farm.title')}</span>
              {#if ss.open}<span class="muted small">{t('farm.pinHint')}</span>{/if}
            </div>
            {#if !ss.farm.timed}<p class="muted small">{t('farm.noLog')}</p>{/if}
            <div class="farm-grid">
              {#each FIGURES as key (key)}
                {#if key !== 'sessionNet' || ss.costEx > 0}
                  <div class="farm-cell">
                    <span class="label" title={fieldLabel(key, data)}>{fieldLabel(key, data)}</span>
                    <span class="value num">{fieldValue(key, data, now)}</span>
                    {#if ss.open}<button class="pin" class:on={inBox(key)} aria-pressed={inBox(key)} title={t('farm.pinHint')} onclick={() => toggleBox(key)}>{inBox(key) ? '■' : '□'} {t('farm.pin')}</button>{/if}
                  </div>
                {/if}
              {/each}
            </div>
            {#if ss.open}
              <div class="farm-only">
                <span class="muted small">{t('farm.boxOnly')}</span>
                {#each BOX_ONLY as key (key)}
                  <button class="pin" class:on={inBox(key)} aria-pressed={inBox(key)} onclick={() => toggleBox(key)}>{inBox(key) ? '■' : '□'} {t(`farm.${key}`)}</button>
                {/each}
              </div>
            {/if}
            <p class="muted small">{t('farm.restNote')}{#if ss.farm.breaks > 0}&nbsp;· {t('farm.breaks', duration(ss.farm.breaks))}{/if}</p>
          </div>
          {#if ss.farm.top?.length}
            <div class="card farm-top">
              <span class="label">{t('farm.top')}</span>
              {#each ss.farm.top as it (it.name)}
                <div class="loot-item">
                  <span class="count num muted">{it.count}×</span>
                  <span class="name currency">{it.name}</span>
                  <span class="each num muted">{it.eachEx > 0 ? lootWorth(it.eachEx) : '?'}</span>
                  <span class="worth num">{it.eachEx > 0 ? lootWorth(it.eachEx * it.count) : ''}</span>
                </div>
              {/each}
            </div>
          {/if}
        {/snippet}

        {#snippet mapList(maps: LootMap[])}
          {#if maps.length === 0}
            <p class="muted empty">{t('loot.empty')}</p>
          {:else}
            <div class="list">
              {#each lootDays(maps) as day (day.key)}
                <div class="day">
                  <span>{day.label}</span>
                  <span class="num">{t('loot.maps', day.maps.length)} · {lootWorth(day.valueEx)}</span>
                </div>
                {#each day.maps as m (String(m.at))}
                  <div class="map-line">
                    <button class="map-head" aria-expanded={!!lootOpen[String(m.at)]} onclick={() => (lootOpen[String(m.at)] = !lootOpen[String(m.at)])}>
                      <span class="chev">{lootOpen[String(m.at)] ? '▾' : '▸'}</span>
                      <span class="time num">{clock(new Date(m.at).getTime())}</span>
                      <span class="map" title={m.area}>{m.map}{#if m.level}&nbsp;<span class="muted">({m.level})</span>{/if}</span>
                      <span class="count muted">{#if m.exp != null}{t('loot.exp', signedShort(m.exp))}&nbsp;·&nbsp;{/if}{#if m.gold != null}{t('loot.gold', signedShort(m.gold))}&nbsp;·&nbsp;{/if}{#if m.secs}{duration(m.secs)}&nbsp;·&nbsp;{/if}{t('loot.runs', (m.runs ?? []).length)}{#if mapWarned(m)}&nbsp;·&nbsp;<span class="warn-text">⚠</span>{/if}</span>
                      <span class="worth num">{lootWorth(m.valueEx)}</span>
                    </button>
                    <button class="del" title={t('loot.delete')} aria-label={t('loot.delete')} onclick={() => deleteLoot(m)}>✕</button>
                  </div>
                  {#if lootOpen[String(m.at)]}
                    {#each m.runs ?? [] as r, i (i)}
                      <div class="loot-run">
                        <div class="run-head">
                          <span class="time num">{clock(new Date(r.from).getTime())}–{clock(new Date(r.to).getTime())}</span>
                          <span class="muted small">{(m.runs ?? []).length > 1 ? t('loot.trip', i + 1) : ''}{#if (m.runs ?? []).length > 1 && r.exp != null}&nbsp;·&nbsp;{t('loot.exp', signedShort(r.exp))}{/if}{#if (m.runs ?? []).length > 1 && r.gold != null}&nbsp;·&nbsp;{t('loot.gold', signedShort(r.gold))}{/if}</span>
                          <span class="worth num">{lootWorth(r.valueEx)}</span>
                        </div>
                        {#if runNote(r)}<p class="small warn-text run-note">{runNote(r)}</p>{/if}
                        {#each r.doubts ?? [] as d, k (k)}<p class="small warn-text run-note">{d.after ? t('loot.after') : t('loot.before')} · {doubtText(d)}</p>{/each}
                        {#each runRows(r) as it (it.name)}
                          <div class="loot-item">
                            <span class="count num muted">{it.count}×</span>
                            <span class="name currency">{it.name}</span>
                            <span class="each num muted">{it.eachEx > 0 ? lootWorth(it.eachEx) : '?'}</span>
                            <span class="worth num">{it.eachEx > 0 ? lootWorth(it.totalEx) : ''}</span>
                          </div>
                        {/each}
                      </div>
                    {/each}
                  {/if}
                {/each}
              {/each}
            </div>
          {/if}
        {/snippet}

        <div class="totals">
          <div class="total">
            <span class="label">{t('tracker.session')}</span>
            <span class="value num">{lootWorth(current?.total.valueEx ?? 0)}</span>
            <span class="sub">{#if current}{t('loot.maps', current.total.maps)} · {t('tracker.since', clock(current.start))}{:else}—{/if}</span>
            <button class="link small" title={t('loot.newSessionHint')} onclick={newLootSession}>{t('loot.newSession')}</button>
          </div>
          <div class="total">
            <span class="label">{t('tracker.today')}</span>
            <span class="value num">{lootWorth(loot.today.valueEx)}</span>
            <span class="sub">{t('loot.maps', loot.today.maps)}</span>
          </div>
          <div class="total">
            <span class="label">{t('tracker.league')}</span>
            <span class="value num">{lootWorth(loot.leagueTotal.valueEx)}</span>
            <span class="sub">{t('loot.maps', loot.leagueTotal.maps)} · {loot.league}</span>
          </div>
        </div>

        {#each sessions as ss (ss.id)}
          <div class="session" class:current={ss.open}>
            <button class="session-head" aria-expanded={sessionShown(ss)} onclick={() => (sessionUnfolded[ss.id] = !sessionShown(ss))}>
              <span class="chev">{sessionShown(ss) ? '▾' : '▸'}</span>
              <span class="title">{sessionTitle(ss)}</span>
              <span class="when muted num">{sessionWhen(ss)}</span>
              <span class="count muted">{#if ss.farm.timed}{t('loot.active', duration(liveTimes(ss.farm, now).active))}&nbsp;·&nbsp;{/if}{t('loot.maps', ss.total.maps)}</span>
              <span class="worth num">{lootWorth(ss.total.valueEx)}{#if ss.costEx > 0}<span class="muted net">&nbsp;· {t('loot.net', sessionNet(ss))}</span>{/if}</span>
            </button>
            {#if sessionShown(ss)}
              <div class="session-body">
                <div class="session-tools">
                  {#if editing?.id === ss.id && editing.what === 'name'}
                    <input class="name-input" maxlength="40" placeholder={t('loot.namePlaceholder')} bind:value={nameDraft} onkeydown={(e) => editKey(e, ss)} />
                    <button class="primary small-btn" onclick={() => saveEdit(ss)}>{t('loot.save')}</button>
                    <button class="small-btn" onclick={() => (editing = null)}>{t('loot.cancel')}</button>
                  {:else if editing?.id === ss.id && editing.what === 'cost'}
                    <span class="muted small" title={t('loot.costHint')}>{t('loot.cost')}</span>
                    <input class="cost-input num" inputmode="decimal" placeholder="0" bind:value={costDraft} onkeydown={(e) => editKey(e, ss)} />
                    <select bind:value={costUnit}>
                      {#if loot.divineEx > 0}<option value="div">div</option>{/if}
                      <option value="ex">ex</option>
                    </select>
                    <button class="primary small-btn" onclick={() => saveEdit(ss)}>{t('loot.save')}</button>
                    <button class="small-btn" onclick={() => (editing = null)}>{t('loot.cancel')}</button>
                    <span class="muted small">{t('loot.costHint')}</span>
                  {:else}
                    <button class="link small" onclick={() => editName(ss)}>{t('loot.rename')}</button>
                    <button class="link small" title={t('loot.costHint')} onclick={() => editCost(ss)}>{ss.costEx > 0 ? `${t('loot.cost')}: ${lootWorth(ss.costEx)}` : t('loot.costSet')}</button>
                    {#if ss.n > 1}<button class="link small" onclick={() => mergeSession(ss)}>{t('loot.merge')}</button>{/if}
                    <button class="link small danger" onclick={() => deleteSession(ss)}>{t('loot.deleteSession')}</button>
                  {/if}
                </div>
                {@render farmCard(ss)}
                {@render mapList(ss.maps ?? [])}
              </div>
            {/if}
          </div>
        {/each}

        {#if (loot.before ?? []).length}
          <div class="session">
            <button class="session-head" aria-expanded={!!sessionUnfolded[-1]} title={t('loot.earlierHint')} onclick={() => (sessionUnfolded[-1] = !sessionUnfolded[-1])}>
              <span class="chev">{sessionUnfolded[-1] ? '▾' : '▸'}</span>
              <span class="title">{t('loot.earlier')}</span>
              <span class="when muted"></span>
              <span class="count muted">{t('loot.maps', loot.beforeTotal.maps)}</span>
              <span class="worth num">{lootWorth(loot.beforeTotal.valueEx)}</span>
            </button>
            {#if sessionUnfolded[-1]}
              <div class="session-body">
                {@render mapList(loot.before ?? [])}
              </div>
            {/if}
          </div>
        {/if}
        {#if sessions.length === 0 && !(loot.before ?? []).length}
          <p class="muted empty">{t('loot.empty')}</p>
        {/if}

        <div class="card options">
          <p class="muted small">{t('loot.note')}</p>
          <button class="link" title={t('loot.csvHint')} onclick={exportLoot}>{t('loot.csv')}</button>
          {#if csvNote}<p class="muted small" role="status">{csvNote}</p>{/if}
          <button class="link" onclick={clearLoot}>{t('loot.clear')}</button>
        </div>
      {/if}
    {:else if tab === 'expedition'}
      {#if !exp}
        <p class="muted">…</p>
      {:else}
        {#if settings && !settings.enabled}
          <div class="card warn">
            <p>{t('expedition.hist.needOverlay')}</p>
            <button onclick={() => AppService.ShowSettings('')}>{t('header.settings')}</button>
          </div>
        {/if}
        <div class="card overlay-row">
          <p class="muted small">{t('expedition.hist.intro')}</p>
          <Toggle checked={exp.strip} label={t('expedition.hist.strip')} hint={t('expedition.hist.stripHint')} onchange={(v) => setStrip(v)} />
          {#if exp.strip}
            <div class="sub-toggle">
              <Toggle checked={exp.names} label={t('expedition.hist.names')} hint={t('expedition.hist.namesHint')} onchange={(v) => saveSettings((s) => (s.expedition_strip_names = v))} />
            </div>
            <div class="place">
              {#if exp.placing}
                <span class="muted small">{t('tracker.placeHint')}</span>
                <button class="primary" onclick={() => ExpeditionHistoryService.FinishExpeditionPlace(true)}>{t('tracker.placeSave')}</button>
                <button onclick={() => ExpeditionHistoryService.FinishExpeditionPlace(false)}>{t('tracker.placeCancel')}</button>
              {:else}
                <button onclick={placeExpedition}>{t('tracker.place')}</button>
                {#if expPlaceError === 'noGame'}<span class="muted small">{t('tracker.placeNoGame')}</span>{/if}
              {/if}
            </div>
          {/if}
        </div>

        {#if exp.pending}
          <div class="card pending">
            <span class="muted small">{t('expedition.hist.current', exp.pending.map)}</span>
            <span class="pending-reward">{t('expedition.hist.maps', exp.mapTotal.maps)} · {rewardName(exp.pending)}</span>
            <span class="value num">{expWorth(exp.mapTotal.valueEx)}</span>
            <button class="small-btn" onclick={resetMap}>{t('expedition.hist.reset')}</button>
          </div>
        {/if}

        <div class="totals">
          <div class="total">
            <span class="label">{t('tracker.session')}</span>
            <span class="value num">{expWorth(exp.session.valueEx)}</span>
            <span class="sub">{t('expedition.hist.maps', exp.session.maps)} · {t('tracker.since', clock(exp.sessionStart))}</span>
          </div>
          <div class="total">
            <span class="label">{t('tracker.today')}</span>
            <span class="value num">{expWorth(exp.today.valueEx)}</span>
            <span class="sub">{t('expedition.hist.maps', exp.today.maps)}</span>
          </div>
          <div class="total">
            <span class="label">{t('tracker.league')}</span>
            <span class="value num">{expWorth(exp.leagueTotal.valueEx)}</span>
            <span class="sub">{t('expedition.hist.maps', exp.leagueTotal.maps)} · {exp.league}</span>
          </div>
        </div>

        {#if expDays.length === 0}
          <p class="muted empty">{t('expedition.hist.empty')}</p>
        {:else}
          <div class="list">
            {#each expDays as day (day.key)}
              <div class="day">
                <span>{day.label}</span>
                <span class="num">{t('expedition.hist.maps', day.count)} · {expWorth(day.valueEx)}</span>
              </div>
              {#each day.maps as g (g.key + g.from)}
                <button class="map-head" class:open={g.open} aria-expanded={isUnfolded(g)} onclick={() => toggleMap(g)}>
                  <span class="chev">{isUnfolded(g) ? '▾' : '▸'}</span>
                  <span class="time num">{clock(g.from)}{g.to !== g.from ? `–${clock(g.to)}` : ''}</span>
                  <span class="map" title={g.area}>{g.map}{#if g.level}&nbsp;<span class="muted">({g.level})</span>{/if}</span>
                  <span class="count muted">{t('expedition.hist.maps', g.entries.length)}{#if g.open}&nbsp;·&nbsp;<span class="open-label">{t('expedition.hist.inProgress')}</span>{/if}</span>
                  <span class="worth num">{expWorth(g.valueEx)}</span>
                </button>
                {#if isUnfolded(g)}
                  {#each g.entries as e (e.at)}
                    <div class="row exp-row" class:open={!e.done}>
                      <span class="time num">{clock(new Date(e.at).getTime())}</span>
                      <span class="name currency">{rewardName(e)}</span>
                      <span class="worth num">{e.valueEx > 0 ? `≈ ${expWorth(e.valueEx)}` : ''}</span>
                      <button class="del" title={t('expedition.hist.delete')} aria-label={t('expedition.hist.delete')} onclick={() => deleteChoice(e)}>✕</button>
                    </div>
                  {/each}
                {/if}
              {/each}
            {/each}
          </div>
        {/if}

        <div class="card options">
          <p class="muted small">{t('expedition.hist.note')}</p>
          <div class="end">
            <button class="link" onclick={clearExpedition}>{t('expedition.hist.clear')}</button>
          </div>
        </div>
      {/if}
    {:else if !view}
      <p class="muted">…</p>
    {:else if !view.enabled}
      <div class="card intro">
        <h2>{t('tracker.off.title')}</h2>
        <p>{t('tracker.off.text')}</p>
        <button class="primary" onclick={() => saveSettings((s) => (s.trade_history = true))}>{t('tracker.off.turnOn')}</button>
      </div>
    {:else}
      {#if !view.signedIn || view.status === 'signedOut'}
        <div class="card warn">
          <p>{t('tracker.signedOut')}</p>
          <button onclick={() => AppService.ShowSettings('account')}>{t('tracker.connect')}</button>
        </div>
      {/if}

      {#if settings}
        <div class="card overlay-row">
          <Toggle
            checked={settings.earnings_overlay ?? false}
            label={t('tracker.overlay')}
            hint={t('tracker.overlayHint')}
            onchange={(v) => saveSettings((s) => (s.earnings_overlay = v))}
          />
          {#if settings.earnings_overlay}
            <div class="place">
              {#if view.placing}
                <span class="muted small">{t('tracker.placeHint')}</span>
                <button class="primary" onclick={() => TradeService.FinishEarningsPlace(true)}>{t('tracker.placeSave')}</button>
                <button onclick={() => TradeService.FinishEarningsPlace(false)}>{t('tracker.placeCancel')}</button>
              {:else}
                <button onclick={place}>{t('tracker.place')}</button>
                {#if placeError === 'noGame'}<span class="muted small">{t('tracker.placeNoGame')}</span>{/if}
              {/if}
            </div>
          {/if}
        </div>
      {/if}

      <div class="totals">
        <div class="total">
          <span class="label">{t('tracker.session')}</span>
          <span class="value num">{amount(view.session)}</span>
          <span class="sub">{t('tracker.sales', view.session.count)} · {t('tracker.since', clock(view.sessionStart))}</span>
        </div>
        <div class="total">
          <span class="label">{t('tracker.today')}</span>
          <span class="value num">{amount(view.today)}</span>
          <span class="sub">{t('tracker.sales', view.today.count)}</span>
        </div>
        <div class="total">
          <span class="label">{t('tracker.league')}</span>
          <span class="value num">{amount(view.leagueTotal)}</span>
          <span class="sub">{t('tracker.sales', view.leagueTotal.count)} · {view.league}</span>
        </div>
      </div>
      <SalesReport current={view.league} revision={view} />
      {#if unpriced(view.leagueTotal)}
        <p class="muted small">{t('tracker.unpriced', unpriced(view.leagueTotal))}</p>
      {/if}

      <div class="toolbar">
        <input type="search" placeholder={t('tracker.search')} bind:value={query} />
        <span class="status">
          {#if view.fetching || busy}
            {t('tracker.fetching')}
          {:else if view.status === 'error'}
            <span class="bad" title={view.error}>{t('tracker.error')}</span>
          {:else if view.fetchedAt}
            {t('tracker.updated', relative(view.fetchedAt, now))}
          {:else}
            {t('tracker.never')}
          {/if}
        </span>
        <button onclick={refresh} disabled={!canRefresh}>
          {nextAt > now && !view.fetching ? t('tracker.refreshIn', until(nextAt, now)) : t('tracker.refresh')}
        </button>
      </div>

      {#if days.length === 0}
        <p class="muted empty">{query ? t('tracker.noMatch') : t('tracker.empty')}</p>
      {:else}
        <div class="list">
          {#each days as day (day.key)}
            <div class="day">
              <span>{day.label}</span>
              <span class="num">{t('tracker.sales', day.sales.length)} · {money(day.valueEx, view.divineEx)}</span>
            </div>
            {#each day.sales as s (s.itemId + s.time)}
              <div class="row" title={tooltip(s)}>
                <span class="time num">{clock(new Date(s.time).getTime())}</span>
                {#if s.item.icon}<img class="icon" src={s.item.icon} alt="" loading="lazy" onerror={retryIcon} />{:else}<span class="icon"></span>{/if}
                <span class="name {rarityClass(s)}">{itemName(s)}</span>
                <span class="price num">
                  {s.amount}
                  {#if currencyInfo(s.currency)?.image}
                    <img class="cur" src={currencyInfo(s.currency)?.image} alt={currencyInfo(s.currency)?.text ?? s.currency} title={currencyInfo(s.currency)?.text} />
                  {:else}
                    {s.currency}
                  {/if}
                </span>
                <span class="worth num">{s.valueEx > 0 ? `≈ ${money(s.valueEx, view.divineEx)}` : ''}</span>
              </div>
            {/each}
          {/each}
        </div>
      {/if}

      <div class="card options">
        <p class="muted small">
          {t('tracker.note', view.divineEx > 0 ? view.divineEx.toFixed(0) : '?')}
        </p>
        <div class="end">
          <button class="link" onclick={() => saveSettings((s) => (s.trade_history = false))}>{t('tracker.turnOff')}</button>
          <button class="link" onclick={clearAll}>{t('tracker.clear')}</button>
          {#if clearError}<span role="alert">{clearError}</span>{/if}
        </div>
      </div>
    {/if}
  </section>
</main>
{#if ask}
  <ConfirmDialog warn={ask.warn} message={ask.message} confirmLabel={ask.confirmLabel} cancelLabel={t('loot.cancel')} onconfirm={() => answer(true)} oncancel={() => answer(false)} />
{/if}

<style>
  main.tracker-win {
    height: 100%;
    display: flex;
    flex-direction: column;
    background:
      linear-gradient(180deg, var(--ui-tint, rgba(255, 255, 255, 0.03)), transparent 260px),
      var(--grain),
      var(--bg);
    border: 1px solid var(--line-strong);
    overflow: hidden;
  }
  .titlebar {
    flex: none;
    display: flex;
    align-items: center;
    gap: 10px;
    height: 40px;
    padding: 0 4px 0 12px;
    border-bottom: 1px solid var(--line-strong);
    background: linear-gradient(var(--ui-surface-2, #1b1f25), var(--ui-surface, #121518));
    --wails-draggable: drag;
  }
  .titlebar button {
    --wails-draggable: no-drag;
  }
  .emblem {
    width: 22px;
    height: 22px;
  }
  h1 {
    margin: 0;
    font-family: var(--serif);
    font-weight: 600;
    font-size: 12.5px;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    white-space: nowrap;
    color: var(--gold-bright);
  }
  .crumb {
    color: var(--muted);
    font-size: 12px;
  }
  .grow {
    flex: 1;
  }
  .wbtn {
    width: 38px;
    height: 30px;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-2);
  }
  .wbtn:hover {
    background: var(--surface-3);
    color: var(--text);
  }
  .wbtn.close:hover {
    background: var(--ui-hover, #8a2c27);
    color: var(--ui-text, #fff);
  }
  .wbtn svg {
    width: 14px;
    height: 14px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
  }
  .tabs {
    flex: none;
    display: flex;
    gap: 2px;
    padding: 8px 14px 0;
    border-bottom: 1px solid var(--line);
  }
  .tabs button {
    border: 0;
    border-bottom: 2px solid transparent;
    background: transparent;
    color: var(--text-2);
    padding: 6px 12px 8px;
    font-size: 13px;
  }
  .tabs button.on {
    color: var(--gold-bright);
    border-bottom-color: var(--gold);
  }
  .body {
    flex: 1;
    min-height: 0;
    overflow: auto;
    padding: 14px 16px 18px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .card {
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface);
    padding: 12px 14px;
  }
  .card p {
    margin: 0 0 10px;
    line-height: 1.5;
  }
  .card.intro {
    max-width: 640px;
  }
  .card.intro h2 {
    margin: 0 0 8px;
    font-family: var(--serif);
    font-size: 15px;
    color: var(--gold-bright);
  }
  .card.warn {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    border-color: var(--warn);
  }
  .card.warn p {
    margin: 0;
  }
  button {
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text);
    padding: 6px 12px;
  }
  button:hover:not(:disabled) {
    background: var(--surface-3);
  }
  button:disabled {
    opacity: 0.55;
  }
  button.primary {
    border-color: var(--gold-dim);
    color: var(--gold-bright);
  }
  button.link {
    border: 0;
    background: transparent;
    color: var(--muted);
    padding: 2px 4px;
    text-decoration: underline;
  }
  .totals {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 10px;
  }
  .total {
    display: flex;
    flex-direction: column;
    gap: 4px;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface);
    padding: 12px 14px;
  }
  .total .label {
    color: var(--muted);
    font-size: 12px;
  }
  .total .value {
    font-size: 22px;
    color: var(--gold-bright);
  }
  .total .sub {
    color: var(--text-2);
    font-size: 12px;
  }
  .toolbar {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .toolbar input {
    flex: 1;
    max-width: 320px;
  }
  .toolbar .status {
    flex: 1;
    color: var(--muted);
    font-size: 12px;
    text-align: right;
  }
  .bad {
    color: var(--bad);
  }
  .muted {
    color: var(--muted);
  }
  .small {
    font-size: 12px;
  }
  .empty {
    padding: 24px 0;
    text-align: center;
  }
  .list {
    display: flex;
    flex-direction: column;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--sunk);
  }
  .day {
    display: flex;
    justify-content: space-between;
    padding: 8px 12px;
    background: var(--surface-2);
    border-bottom: 1px solid var(--line);
    color: var(--text-2);
    font-size: 12px;
  }
  .row {
    display: grid;
    grid-template-columns: 48px 28px 1fr auto 90px;
    align-items: center;
    gap: 10px;
    padding: 5px 12px;
    border-bottom: 1px solid var(--line);
  }
  .row:last-child {
    border-bottom: 0;
  }
  .row:hover {
    background: var(--surface);
  }
  .time {
    color: var(--muted);
    font-size: 12px;
  }
  .icon {
    width: 28px;
    height: 28px;
    object-fit: contain;
  }
  .icon:global(.gone) {
    visibility: hidden;
  }
  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .name.unique {
    color: #af6025;
  }
  .name.rare {
    color: #ffff77;
  }
  .name.magic {
    color: #8888ff;
  }
  .name.normal {
    color: #c8c8c8;
  }
  .name.currency {
    color: #aa9e82;
  }
  .price {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .cur {
    width: 20px;
    height: 20px;
  }
  .worth {
    color: var(--text-2);
    font-size: 12px;
    text-align: right;
  }
  .options {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .options p {
    margin: 0;
  }
  .overlay-row {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .place {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
  }
  .act-picker {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 12px 0 10px;
  }
  .act-picker button.on {
    border-color: var(--gold);
    color: var(--gold-bright);
  }
  .campaign-area {
    margin-bottom: 8px;
  }
  .campaign-area.here {
    border-color: var(--gold);
  }
  .campaign-area h3 {
    margin: 0 0 6px;
    font-size: 13.5px;
    color: var(--gold-bright);
  }
  .here-tag {
    margin-left: 8px;
    font-size: 11.5px;
    font-weight: 400;
    color: var(--muted);
  }
  .campaign-area ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .campaign-area li {
    display: flex;
    gap: 6px;
    line-height: 1.5;
  }
  .campaign-area .mark {
    flex: none;
    width: 14px;
    text-align: center;
  }
  .campaign-area li.must {
    color: var(--gold-bright);
    font-weight: 600;
  }
  .campaign-area li.next {
    color: var(--muted);
  }
  .panel-kinds {
    margin-left: 14px;
    padding-left: 10px;
    border-left: 1px solid rgba(175, 145, 90, 0.3);
  }
  .campaign-credit {
    margin-top: 12px;
  }
  .campaign-credit pre {
    white-space: pre-wrap;
    font-size: 11px;
  }
  .end {
    display: flex;
    gap: 12px;
  }
  .card.pending {
    display: grid;
    grid-template-columns: auto 1fr auto auto;
    align-items: center;
    gap: 12px;
    border-color: var(--gold-dim);
  }
  .pending-reward {
    color: var(--gold-bright);
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .card.pending .value {
    color: var(--gold-bright);
  }
  .row.exp-row {
    grid-template-columns: 48px 1fr 110px 24px;
    padding-left: 44px;
  }
  .row.exp-row .del {
    width: 24px;
    height: 22px;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--muted);
    visibility: hidden;
  }
  .row.exp-row:hover .del {
    visibility: visible;
  }
  .row.exp-row .del:hover {
    color: var(--bad);
  }
  .small-btn {
    padding: 3px 10px;
    font-size: 12px;
  }
  .map-head {
    display: grid;
    grid-template-columns: 16px 96px minmax(120px, 1fr) auto 110px;
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 7px 12px;
    border: 0;
    border-bottom: 1px solid var(--line);
    border-radius: 0;
    background: var(--surface);
    color: var(--text);
    text-align: left;
  }
  .map-head:hover:not(:disabled) {
    background: var(--surface-2);
  }
  .map-head .chev {
    color: var(--muted);
  }
  .map-head .count {
    font-size: 12px;
  }
  .map-head .worth {
    color: var(--text);
  }
  .map-head.open .worth,
  .open-label {
    color: var(--gold);
  }
  .row.exp-row.open .worth {
    color: var(--gold);
  }
  .sub-toggle {
    padding-left: 18px;
    border-left: 2px solid var(--line);
  }
  .map {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-2);
  }
  .map-line { display: flex; align-items: stretch; gap: 4px; }
  .session {
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--sunk);
  }
  .session.current { border-color: var(--gold-dim); }
  .session-head {
    display: grid;
    grid-template-columns: 16px minmax(90px, auto) 1fr auto auto;
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 9px 12px;
    border: 0;
    border-radius: 0;
    background: var(--surface);
    color: var(--text);
    text-align: left;
  }
  .session-head:hover { background: var(--surface-2); }
  .session-head .chev { color: var(--muted); }
  .session-head .title { color: var(--gold-bright); font-family: var(--serif); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .session-head .when, .session-head .count { font-size: 12px; white-space: nowrap; }
  .session-head .worth { white-space: nowrap; }
  .session-head .net { font-size: 12px; }
  .session-body { display: flex; flex-direction: column; gap: 10px; padding: 10px 12px 12px; border-top: 1px solid var(--line); }
  .session-tools { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; }
  .session-tools .danger { color: var(--bad); }
  .session-tools .name-input { width: 220px; }
  .session-tools .cost-input { width: 80px; }
  .farm { display: flex; flex-direction: column; gap: 10px; }
  .farm-head { display: flex; align-items: baseline; justify-content: space-between; gap: 10px; }
  .farm .label, .farm-top .label { color: var(--muted); font-size: 12px; }
  .farm-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 8px; }
  .farm-cell {
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface);
    padding: 8px 10px;
  }
  .farm-cell .label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .farm-cell .value { font-size: 17px; color: var(--gold-bright); }
  .farm-only { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  button.pin {
    align-self: flex-start;
    padding: 1px 7px;
    font-size: 11.5px;
    color: var(--muted);
  }
  button.pin.on { color: var(--gold-bright); border-color: var(--gold-dim); }
  .farm-top { display: flex; flex-direction: column; gap: 2px; }
  .map-line .map-head { flex: 1; }
  .loot-run {
    padding: 6px 14px 8px 52px;
    border-bottom: 1px solid var(--ui-line, #2e2b24);
    background: color-mix(in srgb, var(--ui-sunk, #111310) 60%, transparent);
  }
  .run-head {
    display: grid;
    grid-template-columns: 110px 1fr 110px;
    align-items: baseline;
    padding: 2px 0 4px;
  }
  .run-head .worth { text-align: right; font-weight: 600; }
  .run-note { margin: 0 0 4px; }
  .loot-item {
    display: grid;
    grid-template-columns: 56px minmax(0, 1fr) 90px 110px;
    align-items: baseline;
    padding: 1px 0;
  }
  .loot-item .count, .loot-item .each, .loot-item .worth { text-align: right; }
  .loot-item .name { padding-left: 10px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .warn-text { color: #e0a060; }
</style>
