<script lang="ts">
  import { settingsChanges } from "./lib/settingsChanges"
  import QuickRules from './lib/QuickRules.svelte'
  import BuildFilter from './lib/BuildFilter.svelte'
  import { onMount } from 'svelte'
  import MCPSettings from './lib/MCPSettings.svelte'
  import { Events, Window } from '@wailsio/runtime'
  import { AppService, UpdateService, PoBService, TradeService, type Meta } from '../bindings/poe2filter/internal/app'
  import type { Config } from '../bindings/poe2filter/internal/filter/models'
  import type { State } from '../bindings/poe2filter/internal/engine/models'
  import ObservationData from './lib/ObservationData.svelte'
  import RegexTools from './lib/regex/RegexTools.svelte'
  import Economy from './lib/Economy.svelte'
  import Toggle from './lib/Toggle.svelte'
  import QuickLinks from "./lib/QuickLinks.svelte"
  import HotkeyInput from './lib/HotkeyInput.svelte'
  import AccountLink from './lib/AccountLink.svelte'
  import PublicProfiles from './lib/PublicProfiles.svelte'
  import AccountBadge from './lib/AccountBadge.svelte'
  import LeagueMenu from './lib/LeagueMenu.svelte'
  import Segmented from './lib/Segmented.svelte'
  import { priceStarts } from './lib/pricePreset'
  import ConfirmDialog from './lib/ConfirmDialog.svelte'
  import ListEditor from './lib/ListEditor.svelte'
  import ExoticGroup from './lib/ExoticGroup.svelte'
  import StylePreview from './lib/StylePreview.svelte'
  import ThemePicker from './lib/ThemePicker.svelte'
  import UIThemeEditor from './lib/UIThemeEditor.svelte'
  import TierSlider from './lib/TierSlider.svelte'
  import Swatch from './lib/Swatch.svelte'
  import { lookOf, fromHex } from './lib/look'
  import type { CustomStyle, ItemGroup, ProfileTemplate } from '../bindings/poe2filter/internal/filter/models'
  import type { StyleOptions } from '../bindings/poe2filter/internal/app/models'
  import type { StyleGroup, Theme } from '../bindings/poe2filter/internal/filter/models'
  import { clock, relative, until, money, strictnessNames } from './lib/format'
  import { t, setLang } from './lib/i18n.svelte'
  import type { LanguageOption } from '../bindings/poe2filter/internal/app/models'
  import type { ProfileInfo } from '../bindings/poe2filter/internal/engine/models'
  import type { State as AppUpdateState } from '../bindings/poe2filter/internal/appupdate/models'
  import PublicStashSettings from './PublicStashSettings.svelte'
  import TradeWhisperSettings from './lib/TradeWhisperSettings.svelte'
  import ItemAlertSettings from './lib/ItemAlertSettings.svelte'
  import CheatSheetSettings from './lib/CheatSheetSettings.svelte'
  import PatchCheck from './lib/PatchCheck.svelte'
  import PatchNotes from './lib/PatchNotes.svelte'
  import BuildGuide from './lib/BuildGuide.svelte'
  import Notices from './lib/Notices.svelte'
  import Feedback from './lib/Feedback.svelte'
  import NewDot from './lib/NewDot.svelte'
  import { isNew, opened } from './lib/home.svelte'
  import type { HotkeySpec, Settings as OverlaySettings } from '../bindings/poe2filter/internal/overlay/models'

  // The same component drives two windows: the small tray panel and the
  // settings window. Each keeps its own copy of the config; the "config"
  // event keeps them in step.
  let { win = 'panel' }: { win?: 'panel' | 'settings' } = $props()

  type OverlayPage = 'priceCheck' | 'craft' | 'expedition' | 'tracker' | 'campaign'
  type GuidePage = 'patchNotes' | 'buildGuide'
  type Section = 'rules' | 'groups' | 'look' | OverlayPage | GuidePage | 'account' | 'aiSetup' | 'pobSetup' | 'profiles' | 'updates' | 'trade' | 'commands' | 'general' | 'feedback'
  const sections: { head: string; items: { id: Section; label: string }[] }[] = $derived([
    {
      head: t('nav.filter'),
      items: [
        { id: 'rules', label: t('nav.rules') },
        { id: 'groups', label: t('groups.title') },
        { id: 'look', label: t('nav.look') },
      ],
    },
    {
      head: t('nav.overlay'),
      items: [
        { id: 'priceCheck', label: t('hk.price') },
        { id: 'craft', label: t('hk.craftNav') },
        { id: 'expedition', label: t('hk.expedition') },
        { id: 'tracker', label: t('hk.tracker') },
        { id: 'campaign', label: t('hk.campaign') },
      ],
    },
    {
      head: t('nav.guides'),
      items: [
        { id: 'patchNotes', label: t('pn.title') },
        { id: 'buildGuide', label: t('bg.title') },
      ],
    },
    {
      head: t('nav.app'),
      items: [
        { id: 'profiles', label: t('profile.title') },
        { id: 'updates', label: t('nav.updates') },
        { id: 'trade', label: t('trade.title') },
        { id: 'commands', label: t('chat.title') },
        { id: 'general', label: t('general.title') },
        { id: 'account', label: t('nav.account') },
        { id: 'aiSetup', label: t('ai.setupTitle') },
        { id: 'pobSetup', label: t('pob.setupTitle') },
        { id: 'feedback', label: t('fb.nav') },
      ],
    },
  ])
  const sectionDesc: Record<Section, string> = {
    rules: 'page.rules',
    groups: 'groups.desc',
    look: 'look.desc',
    priceCheck: 'page.priceCheck',
    craft: 'page.craft',
    expedition: 'page.expedition',
    tracker: 'page.tracker',
    campaign: 'page.campaign',
    patchNotes: 'page.patchNotes',
    buildGuide: 'page.buildGuide',
    account: 'account.setupIntro',
    aiSetup: 'ai.setupIntro',
    pobSetup: 'pob.setupIntro',
    profiles: 'page.profiles',
    updates: 'page.updates',
    trade: 'page.trade',
    commands: 'page.commands',
    general: 'page.general',
    feedback: 'page.feedback',
  }
  // Menu entries that wear a "new" dot until opened (internal/notices).
  const sectionFeature: Partial<Record<Section, string>> = {
    patchNotes: 'settings.patchNotes',
    buildGuide: 'settings.buildGuide',
    feedback: 'settings.feedback',
  }
  let section = $state<Section>('rules')
  let panelTab = $state<'filter' | 'economy' | 'regex'>('filter')
  // Opening a page or a panel tab takes its "new" dot off.
  $effect(() => {
    const f = win === 'settings' ? sectionFeature[section] : undefined
    if (f) opened(f)
  })
  $effect(() => {
    if (win === 'panel' && panelTab !== 'filter') opened('panel.' + panelTab)
  })
  const sectionLabel = $derived(sections.flatMap((s) => s.items).find((s) => s.id === section)?.label ?? '')
  // Index of the user group open in the Groups page.
  let groupSel = $state(0)

  let meta = $state<Meta | null>(null)
  let cfg = $state<Config | null>(null)
  let st = $state<State | null>(null)
  let now = $state(Date.now())
  // Settings changed since the filter was last written.
  // dirty covers an edit still on its way to Go; after that the engine's
  // configPending says whether the written filter is out of date.
  let dirty = $state(false)
  const pending = $derived((dirty || Boolean(st?.configPending)) && !st?.running)
  let saveState = $state<'idle' | 'saving' | 'saved' | 'error'>('idle')
  let saveTimer: ReturnType<typeof setTimeout> | undefined
  let saveSeq = 0
  let actionError = $state('')
  let autoDownload = $state(false)
  async function setAuto(enabled: boolean) {
    try { await UpdateService.SetAutoDownloadUpdates(enabled); autoDownload = enabled }
    catch (err) { appUpdateActionError = String(err) }
  }
  let appUpdateActionError = $state('')
  let themes = $state<Theme[]>([])
  let nsThemes = $state<Theme[]>([])
  let styleOptions = $state<StyleOptions>({ colours: [], shapes: [], preset: {}, sounds: [] })
  let groups = $state<StyleGroup[]>([])
  let styleGroup = $state('divine')
  let sounds = $state<string[]>([])
  let soundError = $state('')
  let leagues = $state<string[]>([])
  let languages = $state<LanguageOption[]>([])
  let groupTemplate = $state<StyleGroup | null>(null)
  // Group waiting for a second click on Delete.
  let confirmDelete = $state('')
  // Result line under the share buttons: what the last export/import did.
  let shareMsg = $state('')
  let shareErr = $state('')
  let profiles = $state<ProfileInfo[]>([])
  let newProfile = $state('')
  let profileMsg = $state('')
  let profileErr = $state('')
  let confirmProfileDelete = $state(false)
  // Index the user is dragging a group from, and the card it hovers over.
  let dragFrom = $state<number | null>(null)
  let dragOver = $state<number | null>(null)
  let appUpdate = $state<AppUpdateState | null>(null)
  let hotkeys = $state<HotkeySpec[]>([])
  let overlaySettings = $state<OverlaySettings | null>(null)
  // Community buttons that have an address (Go owns the URLs).
  let community = $state<string[]>([])
  let overlaySaveState = $state<'idle' | 'saving' | 'saved' | 'error'>('idle')
  let overlayError = $state('')
  let startup = $state<{enabled: boolean; canChange: boolean; state: string} | null>(null)
  let startupBusy = $state(false)
  let startupError = $state('')
  async function refreshStartup() {
    try { startup = await AppService.GetStartupStatus(); startupError = '' } catch (e) { startupError = String(e) }
  }
  async function changeStartup(enabled: boolean) {
    startupBusy = true
    startupError = ''
    try { startup = await AppService.SetStartupEnabled(enabled) } catch (e) { startupError = String(e); try { startup = await AppService.GetStartupStatus() } catch {} }
    finally { startupBusy = false }
  }
  let catalogStats = $state(0)
  let catalogItems = $state(0)
  let catalogUpdatedAt = $state(0)
  let overlaySaveTimer: ReturnType<typeof setTimeout> | undefined
  // Counts the edits of the overlay settings made here and their saves: a
  // reload asked for before one of them must not replace what it left.
  let overlayBaseline: OverlaySettings
  let savingOverlay = false
  function acceptOverlay(value: OverlaySettings) {
    overlayEdit++
    overlayBaseline = structuredClone(value)
    overlaySettings = value
  }
  let overlayEdit = 0

  // "auto" resolves to whatever the first entry (the system language) reports.
  function languageOf(setting: string | undefined): string {
    if (!setting || setting === 'auto') return languages.find((l) => l.auto)?.id ?? 'auto'
    return setting
  }

  // The language this window shows. The select is bound straight to
  // cfg.language, so cfg cannot tell whether a switch is still to be applied.
  let shownLang = ''

  function applyLanguage(setting: string) {
    shownLang = setting
    const lang = setting === 'auto' ? (languages.find((l) => l.auto)?.resolved ?? 'en') : setting
    setLang(lang)
    // CSS uppercase follows the document language: with lang="tr" the browser
    // turns "i" into "İ", which is wrong in the other two languages.
    document.documentElement.lang = lang
  }

  async function refresh() {
    if (win === 'settings') void refreshStartup()
    st = await AppService.GetState()
    leagues = (await AppService.Leagues()) ?? leagues
    profiles = (await AppService.Profiles()) ?? profiles
    // An edit made here meanwhile, or still on its way to be saved, wins over
    // what was stored when this was asked (the window takes the focus back
    // when a confirm dialog closes, right as the edit is made).
    const edit = overlayEdit
    const stored = await AppService.GetOverlaySettings()
    if (stored && edit === overlayEdit && overlaySaveState !== 'saving') acceptOverlay(stored)
  }

  // Settings saved by the other window (or by this one, echoed back). While
  // this window still has an edit on its way, its own reply wins.
  // The league is the engine's (PickLeague, a profile, the season moving on):
  // the latest one an event brought is kept apart, so it reaches the picker
  // while this window is saving and outlives a save's older reply.
  // (The event of a commit is sent before that commit's reply, so the latest
  // event is never older than a reply in hand.)
  let eventLeague: Pick<Config, 'league_name' | 'league_auto' | 'league_season'> | null = null
  function withEventLeague(c: Config): Config {
    return eventLeague ? { ...c, ...eventLeague } : c
  }

  async function adoptConfig(next: Config) {
    eventLeague = { league_name: next.league_name, league_auto: next.league_auto, league_season: next.league_season }
    if (cfg && saveState === 'saving') Object.assign(cfg, eventLeague)
    if (!cfg || saveState === 'saving') return
    // Whether the filter needs rewriting comes from the engine's state
    // (configPending), which both windows receive.
    const langChanged = languageOf(next.language) !== languageOf(shownLang)
    cfg = next
    if (langChanged) {
      applyLanguage(next.language)
      themes = (await AppService.Themes()) ?? themes
      groups = (await AppService.StyleGroups()) ?? groups
      languages = (await AppService.Languages()) ?? languages
    }
    profiles = (await AppService.Profiles()) ?? profiles
  }

  onMount(() => {
    ;(async () => {
      meta = await AppService.GetMeta()
      appUpdate = await UpdateService.GetAppUpdateState()
      autoDownload = await UpdateService.AutoDownloadUpdates()
      themes = (await AppService.Themes()) ?? []
      nsThemes = (await AppService.NeverSinkThemes()) ?? []
      styleOptions = (await AppService.StyleOptions()) ?? styleOptions
      groups = (await AppService.StyleGroups()) ?? []
      groupTemplate = await AppService.UserGroupTemplate()
      sounds = (await AppService.ListSounds()) ?? []
      leagues = (await AppService.Leagues()) ?? []
      languages = (await AppService.Languages()) ?? []
      profiles = (await AppService.Profiles()) ?? []
      profileTemplates = (await AppService.ProfileTemplates()) ?? []
      hotkeys = (await AppService.GetHotkeyTable()) ?? []
      acceptOverlay(await AppService.GetOverlaySettings())
      community = (await AppService.CommunityLinks()) ?? []
      cfg = withEventLeague(await AppService.GetConfig())
      applyLanguage(cfg.language)
      await refresh()
      AppService.GetTradeCatalog().then(setCatalogSummary).catch(() => {})
    })()
    const off = Events.On('state', (ev) => {
      const prevRunning = st?.running
      st = ev.data
      if (prevRunning && !st.running && !st.lastError) {
        AppService.NeverSinkThemes().then((t) => (nsThemes = t ?? []))
        // The strictness may have changed, and NeverSink's own looks with it.
        AppService.StyleGroups().then((g) => (groups = g ?? groups))
      }
    })
    const offAppUpdate = Events.On('app-update', (ev) => (appUpdate = ev.data))
    const offConfig = Events.On('config', (ev) => adoptConfig(ev.data as Config))
    const offProfiles = Events.On('profiles', (ev) => (profiles = (ev.data as ProfileInfo[]) ?? profiles))
    const offSection = Events.On('settings-section', (ev) => {
      if (win !== 'settings') return
      // The lists moved into My groups, at its top.
      if (ev.data === 'lists') {
        section = 'groups'
        groupSel = -3
      } else section = ev.data as Section
    })
    const tick = setInterval(() => (now = Date.now()), 1000)
    window.addEventListener('focus', refresh)
    return () => {
      off()
      offAppUpdate()
      offConfig()
      offProfiles()
      offSection()
      clearInterval(tick)
      window.removeEventListener('focus', refresh)
    }
  })

  function setCatalogSummary(catalog: Awaited<ReturnType<typeof AppService.GetTradeCatalog>>) {
    catalogStats = (catalog.stats ?? []).reduce((sum, group) => sum + (group.entries?.length ?? 0), 0)
    catalogItems = (catalog.items ?? []).reduce((sum, group) => sum + (group.entries?.length ?? 0), 0)
    catalogUpdatedAt = catalog.updatedAtMs
  }

  // The defaults live in Go (overlay.DefaultChatCommands); an empty list
  // there means "the player removed them all", so ask Go for them.
  async function resetChatCommands() {
    if (!overlaySettings) return
    const defaults = await AppService.DefaultChatCommands()
    overlaySettings.chat_commands = defaults ?? []
    queueOverlaySave()
  }

  // The main panel's "price check is off" and "game commands are off" cards
  // save at once: a taken shortcut must show up on the card, not in the
  // settings window.
  let overlayOffBusy = $state(false)
  let overlayOffError = $state<Record<string, string>>({})
  async function saveOverlayOff(kind: string, change: Partial<OverlaySettings>) {
    if (!overlaySettings) return
    overlayOffBusy = true
    overlayOffError = {}
    try {
      acceptOverlay(await AppService.SaveOverlaySettings(change))
    } catch (e) {
      overlayOffError = { [kind]: String(e) }
    } finally {
      overlayOffBusy = false
    }
  }

  // The first two commands as examples ("F5 /hideout, F6 /dnd").
  function chatSample(s: OverlaySettings): string {
    return (s.chat_commands ?? []).filter((c) => c.hotkey && c.text).slice(0, 2).map((c) => `${c.hotkey} ${c.text}`).join(', ') || 'F5 /hideout'
  }

  async function pickPoBPath(key: 'pob_build' | 'pob_folder') {
    try {
      const path = await PoBService.PickPoBPath(key === 'pob_build')
      if (path && overlaySettings) {
        overlaySettings[key] = path
        queueOverlaySave()
      }
    } catch (error) { overlayError = String(error) }
  }

  function queueOverlaySave() {
    if (!overlaySettings) return
    overlayEdit++
    overlaySaveState = 'saving'
    overlayError = ''
    clearTimeout(overlaySaveTimer)
    overlaySaveTimer = setTimeout(flushOverlaySave, 300)
  }

  async function flushOverlaySave() {
    if (savingOverlay || !overlaySettings) return
    savingOverlay = true
    const edit = overlayEdit
    const draft = $state.snapshot(overlaySettings) as OverlaySettings
    let stored: OverlaySettings | undefined
    try {
      stored = await AppService.SaveOverlaySettings(settingsChanges(overlayBaseline, draft))
    } catch (e) {
      overlaySaveState = 'error'
      overlayError = String(e)
    } finally {
      savingOverlay = false
    }
    if (edit !== overlayEdit) {
      if (stored) overlayBaseline = draft
      clearTimeout(overlaySaveTimer)
      void flushOverlaySave()
    } else if (stored) {
      acceptOverlay(stored)
      overlaySaveState = 'saved'
      setTimeout(() => overlaySaveState === 'saved' && (overlaySaveState = 'idle'), 1500)
    }
  }

  function setPriceStart(kind: string, start: string) {
    if (!overlaySettings) return
    overlaySettings.price_start = { ...overlaySettings.price_start, [kind]: start }
    queueOverlaySave()
  }

  async function refreshCatalog() {
    overlayError = ''
    try {
      setCatalogSummary(await AppService.RefreshTradeCatalog())
    } catch (e) {
      overlayError = String(e)
    }
  }

  // Save shortly after the last change; the filter is rebuilt only on demand.
  function queueSave(affectsFilter = true) {
    if (affectsFilter) dirty = true
    saveState = 'saving'
    saveSeq++ // invalidates any reply still in flight
    clearTimeout(saveTimer)
    saveTimer = setTimeout(async () => {
      const seq = ++saveSeq
      try {
        const saved = await AppService.SaveConfig($state.snapshot(cfg) as Config)
        // Ignore stale replies: the user may have kept editing meanwhile.
        if (seq !== saveSeq) return
        // Saved: from here the engine says whether the filter is out of date,
        // so undoing a change also clears the notice.
        dirty = false
        st = await AppService.GetState()
        const langChanged = languageOf(saved.language) !== languageOf(shownLang)
        cfg = withEventLeague(saved)
        if (langChanged) {
          applyLanguage(saved.language)
          // Group and theme names come from Go, so they need fetching again.
          themes = (await AppService.Themes()) ?? themes
          groups = (await AppService.StyleGroups()) ?? groups
          languages = (await AppService.Languages()) ?? languages
          await refresh()
        }
        saveState = 'saved'
        setTimeout(() => saveState === 'saved' && (saveState = 'idle'), 1500)
      } catch (e) {
        saveState = 'error'
      }
    }, 450)
  }

  const activeProfile = $derived(profiles.find((p) => p.active)?.name ?? '')
  // A followed profile's filter settings come from its author.
  const followedActive = $derived(profiles.find((p) => p.active)?.follow ?? null)
  const filterSections: Section[] = ['rules', 'groups', 'look']

  function profileChanges(before: Config | null, after: Config): string {
    if (before && after.league_name !== before.league_name) {
      return t('profile.leagueChanged', after.league_name)
    }
    return ''
  }

  async function afterProfileChange(saved: Config, before: Config | null, msg: string) {
    cfg = withEventLeague(saved)
    applyLanguage(saved.language)
    profiles = (await AppService.Profiles()) ?? profiles
    themes = (await AppService.Themes()) ?? themes
    groups = (await AppService.StyleGroups()) ?? groups
    sounds = (await AppService.ListSounds()) ?? sounds
    styleGroup = 'divine'
    dirty = false
    profileMsg = [msg, profileChanges(before, saved)].filter(Boolean).join(' ')
    await refresh()
  }

  async function switchProfile(name: string) {
    if (!name || name === activeProfile) return
    profileMsg = profileErr = ''
    const before = cfg ? ({ ...$state.snapshot(cfg) } as Config) : null
    try {
      await afterProfileChange(await AppService.SwitchProfile(name), before, t('profile.switched', name))
    } catch (e) {
      profileErr = String(e)
    }
  }

  async function saveProfileAs() {
    const name = newProfile.trim()
    if (!name) return
    profileMsg = profileErr = ''
    try {
      profiles = (await AppService.SaveProfileAs(name)) ?? profiles
      newProfile = ''
      profileMsg = t('profile.switched', name)
    } catch (e) {
      profileErr = String(e)
    }
  }

  // A new profile at the default settings, under the typed name.
  async function createProfile() {
    const name = newProfile.trim()
    if (!name) return
    profileMsg = profileErr = ''
    const before = cfg ? ({ ...$state.snapshot(cfg) } as Config) : null
    try {
      await afterProfileChange(await AppService.NewProfile(name), before, t('profile.created', name))
      newProfile = ''
    } catch (e) {
      profileErr = String(e)
    }
  }

  // A new profile from a ready-made template, named after it.
  let profileTemplates = $state<ProfileTemplate[]>([])
  async function createFromTemplate(tpl: ProfileTemplate) {
    profileMsg = profileErr = ''
    const before = cfg ? ({ ...$state.snapshot(cfg) } as Config) : null
    try {
      const saved = await AppService.NewProfileFromTemplate('', tpl.id)
      const list = (await AppService.Profiles()) ?? []
      const name = list.find((p) => p.active)?.name ?? tpl.name
      await afterProfileChange(saved, before, t('profile.createdFrom', name, tpl.name))
    } catch (e) {
      profileErr = String(e)
    }
  }
  // What a template sets, in one line; its value groups in another.
  function templateLine(tpl: ProfileTemplate): string {
    const base = strictnessNames[tpl.strictness] ?? ''
    const line = tpl.threshold_off ? t('profile.tplNoThreshold', base) : t('profile.tplThreshold', base, tpl.min_value)
    return tpl.waystone_tier > 0 ? line + ' ' + t('profile.tplWaystones', tpl.waystone_tier) : line
  }
  function templateGroups(tpl: ProfileTemplate): string {
    const all = tpl.groups ?? []
    const names = all.filter((g) => g.mode === 'value').map((g) => g.name)
    return [names.length ? t('profile.tplGroups', names.join(', ')) : '', all.length > names.length ? t('profile.tplExamples') : '']
      .filter(Boolean)
      .join(' ')
  }

  // The panel's start card, on a new install: a template to begin with. Picking
  // one or hiding the card puts it away for good.
  let startBusy = $state(false)
  async function hideStartCard() {
    if (!overlaySettings) return
    acceptOverlay(await AppService.SaveOverlaySettings({start_notice_hidden:true}))
  }
  async function startFromTemplate(tpl: ProfileTemplate) {
    startBusy = true
    try {
      await createFromTemplate(tpl)
      if (!profileErr) await hideStartCard()
    } catch (e) {
      profileErr = String(e)
    } finally {
      startBusy = false
    }
  }

  async function renameProfile() {
    const name = newProfile.trim()
    if (!name || !activeProfile) return
    profileMsg = profileErr = ''
    try {
      profiles = (await AppService.RenameProfile(activeProfile, name)) ?? profiles
      newProfile = ''
      profileMsg = t('profile.renamed', name)
    } catch (e) {
      profileErr = String(e)
    }
  }

  // "Back to defaults" for the active profile: two clicks, like deleting.
  let confirmProfileReset = $state(false)
  async function resetProfile() {
    profileMsg = profileErr = ''
    confirmProfileReset = false
    const before = cfg ? ({ ...$state.snapshot(cfg) } as Config) : null
    try {
      await afterProfileChange(await AppService.ResetProfile(), before, t('profile.resetDone'))
    } catch (e) {
      profileErr = String(e)
    }
  }

  // Each overlay feature has its own page: what it does, pictures, buttons
  // that open its window, and its shortcuts.
  const overlayPages: Record<OverlayPage, { points: string[]; images: string[]; open: { label: string; run: () => unknown }[] }> = {
    priceCheck: {
      points: ['ovp.price.1', 'ovp.price.2', 'ovp.price.3', 'ovp.price.4', 'ovp.price.5'],
      images: ['/hotkeys/price.jpg', '/hotkeys/market.jpg', '/hotkeys/hide.jpg'],
      open: [
        { label: 'overlay.openMarket', run: () => AppService.ShowMarket() },
        { label: 'overlay.preview', run: () => AppService.PreviewOverlay() },
      ],
    },
    craft: {
      points: ['ovp.craft.1', 'ovp.craft.2', 'ovp.craft.3'],
      images: ['/hotkeys/craft.jpg'],
      open: [{ label: 'ov.openCraft', run: () => AppService.ShowCraft() }],
    },
    expedition: {
      points: ['ovp.expedition.1', 'ovp.expedition.2', 'ovp.expedition.3', 'ovp.expedition.4'],
      images: ['/hotkeys/expedition.jpg', '/hotkeys/well.jpg'],
      open: [{ label: 'ov.openTracker', run: () => TradeService.ShowTracker() }],
    },
    tracker: {
      points: ['ovp.tracker.1', 'ovp.tracker.2', 'ovp.tracker.3'],
      images: ['/hotkeys/tracker.jpg', '/hotkeys/loot.jpg'],
      open: [{ label: 'ov.openTracker', run: () => TradeService.ShowTracker() }],
    },
    campaign: {
      points: ['ovp.campaign.1', 'ovp.campaign.2', 'ovp.campaign.3'],
      images: ['/hotkeys/campaign-box.jpg', '/hotkeys/campaign.jpg'],
      open: [{ label: 'ov.openTracker', run: () => TradeService.ShowTracker() }],
    },
  }
  const isOverlayPage = (id: Section): id is OverlayPage => id in overlayPages

  // The Rules page's cards put their own settings back at the defaults, on
  // a second click.
  const cardDefaults: Record<'gear' | 'rules', (keyof Config)[]> = {
    gear: ['include_gear', 't5_rare_tier', 'rare_jewel_tier', 'quality_threshold', 'show_low_level_exceptional'],
    rules: ['waystone_tier', 'uncut_gem_level', 'uncut_support_level', 'boss_keys_and_tablets', 'hide_exalt', 'hide_gold'],
  }
  let confirmCardReset = $state<'' | 'gear' | 'rules'>('')
  async function resetCard(card: 'gear' | 'rules') {
    if (confirmCardReset !== card) {
      confirmCardReset = card
      return
    }
    confirmCardReset = ''
    if (!cfg) return
    const defaults = await AppService.DefaultConfig()
    const target = cfg as unknown as Record<string, unknown>
    for (const key of cardDefaults[card]) target[key] = defaults[key]
    queueSave()
  }

  async function deleteProfile() {
    profileMsg = profileErr = ''
    confirmProfileDelete = false
    const before = cfg ? ({ ...$state.snapshot(cfg) } as Config) : null
    try {
      const saved = await AppService.DeleteProfile(activeProfile)
      await afterProfileChange(saved, before, '')
    } catch (e) {
      profileErr = String(e)
    }
  }

  async function exportProfile() {
    profileMsg = profileErr = ''
    try {
      const path = await AppService.ExportProfile(activeProfile)
      if (path) profileMsg = t('profile.exported', path)
    } catch (e) {
      profileErr = String(e)
    }
  }

  async function importProfile() {
    profileMsg = profileErr = ''
    const before = cfg ? ({ ...$state.snapshot(cfg) } as Config) : null
    try {
      const name = await AppService.ImportProfile()
      if (!name) return
      await afterProfileChange(await AppService.GetConfig(), before, t('profile.imported', name))
    } catch (e) {
      profileErr = String(e)
    }
  }

  let creatingFilter = $state(false)
  let createdFilter = $state('')
  async function createPersonalFilter() {
    if (creatingFilter || saveState === 'saving') return
    creatingFilter = true
    createdFilter = actionError = ''
    try {
      const path = await AppService.CreatePersonalFilter()
      createdFilter = path.split(/[\\/]/).pop() ?? path
    } catch (e) {
      actionError = String(e)
    } finally {
      creatingFilter = false
    }
  }

  async function exportScan() {
    shareMsg = shareErr = ''
    try {
      const path = await AppService.ExportScan()
      if (path) shareMsg = t('share.exported', path)
    } catch (e) {
      shareErr = String(e)
    }
  }

  async function importScan() {
    shareMsg = shareErr = ''
    try {
      const res = await AppService.ImportScan()
      if (res) shareMsg = t('share.imported', res.added, res.updated, res.skipped)
    } catch (e) {
      shareErr = String(e)
    }
  }

  async function updateNow() {
    actionError = ''
    try {
      await AppService.UpdateNow()
    } catch (e) {
      actionError = String(e)
    }
  }

  async function checkForAppUpdate() {
    appUpdateActionError = ''
    try {
      appUpdate = await UpdateService.CheckForAppUpdate()
    } catch (e) {
      appUpdateActionError = String(e)
    }
  }

  async function downloadAppUpdate() {
    appUpdateActionError = ''
    try {
      appUpdate = await UpdateService.DownloadAppUpdate()
    } catch (e) {
      appUpdateActionError = String(e)
    }
  }

  async function installAppUpdate() {
    appUpdateActionError = ''
    try {
      if (appUpdate?.status === 'available') appUpdate = await UpdateService.DownloadAppUpdate()
      await UpdateService.InstallAppUpdate()
    } catch (e) {
      appUpdateActionError = String(e)
    }
  }

  async function openAppUpdatePage() {
    appUpdateActionError = ''
    try {
      await UpdateService.OpenAppUpdatePage()
    } catch (e) {
      appUpdateActionError = String(e)
    }
  }

  const last = $derived(st?.last ?? null)

  let activeGameFilter = $state('')
  $effect(() => {
    if (win !== 'settings' || section !== 'general') return
    let current = true
    const refreshFiles = () => AppService.ActiveGameFilterName().then(name => {
      if (current) activeGameFilter = name
    }).catch(() => { if (current) activeGameFilter = '' })
    void refreshFiles()
    window.addEventListener('focus', refreshFiles)
    return () => { current = false; window.removeEventListener('focus', refreshFiles) }
  })
  const divineEx = $derived(last?.divineEx ?? 0)
  const chaosEx = $derived(last?.chaosEx ?? 0)

  // Live conversion of the threshold, shown under the input.
  // 0 while the threshold is off, as the filter takes it.
  const thresholdEx = $derived.by(() => {
    if (!cfg || cfg.threshold_off) return 0
    if (cfg.min_value_unit === 'divine') return cfg.min_value * divineEx
    if (cfg.min_value_unit === 'chaos') return cfg.min_value * chaosEx
    return cfg.min_value
  })

  function groupMode(g: ItemGroup): 'show' | 'hide' | 'value' {
    if (g.mode === 'show' || g.mode === 'hide' || g.mode === 'value') return g.mode
    return g.hide ? 'hide' : 'show'
  }

  function valueInEx(value: number, unit: string): number {
    if (unit === 'divine') return divineEx > 0 ? value * divineEx : 0
    if (unit === 'chaos') return chaosEx > 0 ? value * chaosEx : 0
    return value
  }

  function groupThresholdEx(g: ItemGroup): number {
    return valueInEx(g.threshold_value ?? 0, g.threshold_unit || 'exalted')
  }

  function groupThresholdTooLow(g: ItemGroup): boolean {
    const value = groupThresholdEx(g)
    return value > 0 && thresholdEx > 0 && value <= thresholdEx
  }

  function setGroupMode(index: number, mode: 'show' | 'hide' | 'value') {
    if (!cfg) return
    const g = cfg.item_groups![index]
    g.mode = mode
    g.hide = mode === 'hide'
    if (mode !== 'show') g.always = false
    if (mode === 'value' && !((g.threshold_value ?? 0) > 0)) {
      g.threshold_value = Math.max(1, cfg.min_value * 2)
      g.threshold_unit = cfg.min_value_unit
    }
    queueSave()
  }

  const status = $derived.by(() => {
    if (!st) return { tone: 'idle', title: t('status.starting'), sub: '' }
    if (st.running) return { tone: 'busy', title: t('status.updating'), sub: st.step }
    if (st.lastError) return { tone: 'bad', title: t('status.failed'), sub: st.lastError }
    if (st.lastRunAtMs) return { tone: 'ok', title: t('status.fresh'), sub: t('status.lastUpdate', relative(st.lastRunAtMs, now)) }
    return { tone: 'idle', title: t('status.never'), sub: '' }
  })

  // The picker's value for the automatic league; no real league has this name.
  const AUTO_LEAGUE = '__auto__'

  // The league is set by its own command (PickLeague), never by a settings
  // save: the backend keeps the league in force on those, so a window with
  // older settings cannot put a league back. Automatic follows the current
  // league; a league picked by hand stays until the season changes.
  async function setLeague(value: string) {
    if (!cfg) return false
    try {
      const saved = await AppService.PickLeague(value === AUTO_LEAGUE ? '' : value, value === AUTO_LEAGUE)
      if (!cfg) return false
      // The event of a commit is sent before its reply: the latest event's
      // league is never older than this reply's.
      Object.assign(cfg, {
        league_name: saved.league_name, league_auto: saved.league_auto, league_season: saved.league_season,
      }, eventLeague ?? {})
      return true
    } catch {
      saveState = 'error'
      return false
    }
  }

  async function pickLeague(value: string) {
    if (await setLeague(value)) queueSave()
  }

  // The header menu saves at once and rewrites the filter for the new league:
  // switching league there means wanting its prices now.
  async function switchLeague(value: string) {
    if (!cfg || !(await setLeague(value))) return
    clearTimeout(saveTimer)
    const seq = ++saveSeq
    saveState = 'saving'
    try {
      const saved = await AppService.SaveConfig($state.snapshot(cfg) as Config)
      if (seq !== saveSeq) return
      cfg = withEventLeague(saved)
      dirty = false
      saveState = 'idle'
      await updateNow()
    } catch {
      saveState = 'error'
    }
    st = await AppService.GetState()
  }

  // The configured league is always offered, even if the live list lost it.
  const leagueOptions = $derived.by(() => {
    const list = leagues.length ? [...leagues] : []
    const current = cfg?.league_name ?? ''
    if (current && !list.some((l) => l.toLowerCase() === current.toLowerCase())) list.push(current)
    return list
  })
  const leagueUnlisted = $derived(
    !!cfg?.league_name &&
      !cfg.league_auto &&
      leagues.length > 0 &&
      !leagues.some((l) => l.toLowerCase() === cfg!.league_name.toLowerCase()),
  )

  // The Appearance tabs cover the built-in groups and every user group, which
  // all share one look template.
  const allGroups = $derived.by<StyleGroup[]>(() => {
    if (!groupTemplate || !cfg?.item_groups?.length) return groups
    // A hidden group draws nothing, so it has no colours to pick.
    const own = cfg.item_groups!
      .filter((g) => groupMode(g) !== 'hide')
      .map((g) => ({ ...groupTemplate!, id: 'user:' + g.id, label: g.name }) as StyleGroup)
    return [...groups, ...own]
  })

  const selGroup = $derived(allGroups.find((g) => g.id === styleGroup))

  function addGroup() {
    if (!cfg || (cfg.item_groups ?? []).length >= (meta?.maxItemGroups ?? 12)) return
    cfg.item_groups = [
      ...(cfg.item_groups ?? []),
      {
        id: '',
        name: '',
        items: [],
        mode: 'show',
        hide: false,
        always: false,
        threshold_value: 0,
        threshold_unit: 'exalted',
      } as ItemGroup,
    ]
    groupSel = cfg.item_groups.length - 1
    queueSave()
  }

  // Jump to the group's colours: the picker lives in the Appearance section.
  function openLook(id: string) {
    styleGroup = 'user:' + id
    section = 'look'
  }

  function openSection(id: Section) {
    section = id
    // A page is read from the top; the previous one's scroll means nothing here.
    requestAnimationFrame(() => document.querySelector('.page')?.scrollTo(0, 0))
  }

  function itemCount(g: ItemGroup): string {
    if (groupMode(g) === 'value') {
      return `≥ ${g.threshold_value ?? 0} ${g.threshold_unit || 'exalted'}`
    }
    return t('groups.itemCount', g.items?.length ?? 0)
  }

  // Order decides which group's rules reach the filter first, so moving a card
  // is a real setting, not decoration.
  function moveGroup(from: number, to: number) {
    if (!cfg) return
    const list = [...(cfg.item_groups ?? [])]
    if (from < 0 || to < 0 || from >= list.length || to >= list.length || from === to) return
    const [g] = list.splice(from, 1)
    list.splice(to, 0, g)
    cfg.item_groups = list
    // The open group travels with its card.
    if (groupSel === from) groupSel = to
    else if (groupSel > from && groupSel <= to) groupSel--
    else if (groupSel < from && groupSel >= to) groupSel++
    queueSave()
  }

  function onGripKey(e: KeyboardEvent, i: number) {
    if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return
    e.preventDefault()
    moveGroup(i, i + (e.key === 'ArrowUp' ? -1 : 1))
  }

  // The same item in two lists is legal but confusing: the earlier rule wins
  // and the later one silently does nothing, so say where the clash is.
  function duplicatesOf(index: number): string {
    const groupsList = cfg?.item_groups ?? []
    if (groupMode(groupsList[index]) === 'value') return ''
    const key = (v: string) => v.split('|')[0].trim().toLowerCase()
    const mine = new Set(groupsList[index]?.items?.map(key) ?? [])
    const hits: string[] = []
    const scan = (items: string[] | null, where: string) => {
      for (const it of items ?? []) {
        if (mine.has(key(it))) hits.push(`${it} (${where})`)
      }
    }
    groupsList.forEach((g, i) => i !== index && groupMode(g) !== 'value' && scan(g.items, g.name || t('groups.title')))
    scan(cfg?.whitelist ?? [], t('lists.showTop'))
    scan(cfg?.chance_bases ?? [], t('lists.chance'))
    return hits.join(', ')
  }

  function removeGroup(id: string) {
    if (!cfg) return
    confirmDelete = ''
    cfg.item_groups = (cfg.item_groups ?? []).filter((g) => g.id !== id)
    groupSel = Math.max(0, Math.min(groupSel, cfg.item_groups.length - 1))
    if (styleGroup === 'user:' + id) styleGroup = 'divine'
    queueSave()
  }

  // Groups without a built-in look (Divine Orb) default to their first theme.
  function styleValue(g: StyleGroup): string {
    const v = cfg?.styles?.[g.id]
    if (v) return v
    return g.allowDefault ? 'default' : g.default.id
  }

  function paletteOf(g: StyleGroup): Theme {
    const v = cfg?.styles?.[g.id] ?? ''
    const cs = cfg?.custom_styles?.[g.id]
    if (v === 'custom' && cs) {
      return { id: 'custom', label: t('picker.custom'), full: true, bg: fromHex(cs.bg), text: fromHex(cs.text),
        border: fromHex(cs.border), beam: cs.beam, icon: cs.icon, shape: cs.shape } as Theme
    }
    const pool = v.startsWith('ns:') ? nsThemes : themes
    return pool.find((t) => t.id === v) ?? g.default
  }

  function setCustom(group: string, cs: CustomStyle) {
    if (!cfg) return
    cfg.custom_styles = { ...(cfg.custom_styles ?? {}), [group]: cs }
    cfg.styles = { ...(cfg.styles ?? {}), [group]: 'custom' }
    queueSave()
  }

  // Every group to the NeverSink style closest in spirit (when present).
  function applyNeverSink() {
    if (!cfg) return
    const next = { ...(cfg.styles ?? {}) }
    for (const g of allGroups) {
      // NeverSink's own rules go back to their own colours.
      if (g.base) delete next[g.id]
      const id = 'ns:' + (styleOptions.preset?.[g.id] ?? '')
      if (nsThemes.some((t) => t.id === id)) next[g.id] = id
    }
    cfg.styles = next
    queueSave()
  }

  function resetStyles() {
    if (!cfg) return
    cfg.styles = {}
    queueSave()
  }

  function customised(g: StyleGroup): boolean {
    const v = styleValue(g)
    return g.allowDefault ? v !== 'default' : v !== g.default.id
  }

  // Label sizes the game accepts (filter.MinFontSize..MaxFontSize); Go clamps
  // too, so a typed value can never break the filter.
  const FONT_MIN = 18
  const FONT_MAX = 45
  function fontSizeOf(g: StyleGroup): number {
    return cfg?.font_sizes?.[g.id] || g.fontSize
  }
  // Returns the size now in effect. Empty or the group's own size means
  // "built-in", so the setting disappears instead of pinning today's value.
  function setFontSize(group: string, raw: string): number {
    const g = allGroups.find((x) => x.id === group)
    if (!cfg || !g) return 0
    const next = { ...(cfg.font_sizes ?? {}) }
    const n = Math.round(Number(raw))
    if (raw === '' || !Number.isFinite(n) || n === g.fontSize) delete next[group]
    else next[group] = Math.min(FONT_MAX, Math.max(FONT_MIN, n))
    cfg.font_sizes = next
    queueSave()
    return next[group] ?? g.fontSize
  }

  // Alert sound volume (filter.MinSoundVolume..MaxSoundVolume). Rules always
  // played at the maximum, so that is the default and is not stored.
  const VOL_MIN = 1
  const VOL_MAX = 300
  function volumeOf(g: StyleGroup): number {
    return cfg?.volumes?.[g.id] || VOL_MAX
  }
  function setVolume(group: string, raw: string): number {
    if (!cfg) return VOL_MAX
    const next = { ...(cfg.volumes ?? {}) }
    const n = Math.round(Number(raw))
    if (raw === '' || !Number.isFinite(n) || n >= VOL_MAX) delete next[group]
    else next[group] = Math.max(VOL_MIN, n)
    cfg.volumes = next
    queueSave()
    return next[group] ?? VOL_MAX
  }

  function setSound(group: string, v: string) {
    if (!cfg) return
    const next = { ...(cfg.sounds ?? {}) }
    if (v) next[group] = v
    else delete next[group]
    cfg.sounds = next
    soundError = ''
    queueSave()
  }

  function soundFile(g: StyleGroup): string {
    const v = cfg?.sounds?.[g.id] ?? ''
    return v.startsWith('file:') ? v.slice(5) : ''
  }

  // A game sound belongs to the game itself; the app can only play a copy of
  // it, and only once the user has downloaded one.
  function soundIsGame(g: StyleGroup): boolean {
    const v = cfg?.sounds?.[g.id] ?? ''
    if (v === 'none' || v.startsWith('file:')) return false
    return v !== '' || !!g.defaultSound
  }

  function soundLabel(g: StyleGroup): string {
    const v = cfg?.sounds?.[g.id] ?? ''
    if (v === 'none') return t('look.soundDefaultSilent')
    if (v.startsWith('file:')) return v.slice(5)
    if (v) return t('look.soundDefaultGame', soundName(v))
    return g.defaultSound
      ? t('look.soundDefaultGame', soundName(g.defaultSound))
      : t('look.soundDefaultSilent')
  }

  // "ShDivine" means nothing to a reader; "24 · Divine Orb" does.
  function soundName(id: string): string {
    const i = (styleOptions.sounds ?? []).indexOf(id)
    const name = soundCurrency[id]
    if (!name) return id
    return `${i >= 0 ? i + 1 : id} · ${name}`
  }

  // The game sound a group ends up with, '' when it plays a file or nothing.
  function soundGameID(g: StyleGroup): string {
    const v = cfg?.sounds?.[g.id] ?? ''
    if (v === 'none' || v.startsWith('file:')) return ''
    return v || g.defaultSound || ''
  }

  async function previewSound(g: StyleGroup) {
    soundError = ''
    try {
      const id = soundGameID(g)
      if (soundFile(g)) await AppService.PreviewSound(soundFile(g), volumeOf(g))
      else if (id) await AppService.PreviewGameSound(id, volumeOf(g))
    } catch (e) {
      soundError = String(e)
    }
  }

  // Sounds 17-26 are named after the currency whose drop they announce; the
  // filter spells them "ShAlchemy" and so on, but nobody thinks of them that
  // way, so the menu shows the number and the currency.
  const soundCurrency: Record<string, string> = {
    ShAlchemy: 'Orb of Alchemy',
    ShBlessed: 'Blessed Orb',
    ShChaos: 'Chaos Orb',
    ShFusing: 'Orb of Fusing',
    ShGeneral: 'Orb of immense power',
    ShRegal: 'Regal Orb',
    ShVaal: 'Vaal Orb',
    ShDivine: 'Divine Orb',
    ShExalted: 'Exalted Orb',
    ShMirror: 'Mirror of Kalandra',
  }

  // The list comes from Go so the menu can never offer something the filter
  // writer would refuse.
  const gameSoundIDs = $derived(styleOptions.sounds ?? [])

  function gameSoundLabel(id: string, i: number): string {
    const name = soundCurrency[id]
    return t('look.soundGame', name ? `${i + 1} · ${name}` : id)
  }

  async function addSound() {
    soundError = ''
    try {
      const name = await AppService.AddSound()
      if (!name) return // dialog cancelled
      sounds = (await AppService.ListSounds()) ?? sounds
      if (selGroup) setSound(selGroup.id, 'file:' + name)
    } catch (e) {
      soundError = String(e)
    }
  }

  function setStyle(group: string, id: string) {
    if (!cfg) return
    cfg.styles = { ...(cfg.styles ?? {}), [group]: id }
    queueSave()
  }

  const scanPct = $derived(st && st.scan.keys ? Math.min(1, st.scan.scanned / st.scan.keys) : 0)
</script>

{#snippet pobPathField(settings: OverlaySettings, key: 'pob_folder' | 'pob_build')}
  <label class="field stack">
    <span>{t('pob.' + key)}</span>
    <input bind:value={settings[key]} onchange={queueOverlaySave}
      placeholder={t(key === 'pob_folder' ? 'pob.auto' : 'pob.disabled')} />
  </label>
  <button type="button" aria-label={t('pob.' + key) + ' · ' + t('pob.browse')} onclick={() => pickPoBPath(key)}>{t('pob.browse')}</button>
{/snippet}

{#snippet thresholdCard(c: Config)}
  <section class="card">
    <div class="card-title">
      <h2>{t('threshold.title')}</h2>
      {#if divineEx && c.min_value_unit !== 'exalted' && !c.threshold_off}<span class="aside num">≈ {money(thresholdEx, 0)}</span>{/if}
    </div>
    <Toggle
      checked={!c.threshold_off}
      label={t('threshold.use')}
      hint={c.threshold_off ? t('threshold.offHint') : ''}
      onchange={(v) => {
        c.threshold_off = !v
        queueSave()
      }}
    />
    <div class="threshold-body" class:off={c.threshold_off} inert={c.threshold_off}>
    <p class="desc">
      {t(c.filter_mode === 'dim' ? 'threshold.dim' : c.filter_mode === 'show_only' ? 'threshold.show' : 'threshold.hide')}
    </p>
    <div class="threshold">
      <input
        type="number"
        class="num"
        min="0"
        step={c.min_value_unit === 'divine' ? 0.1 : 1}
        bind:value={c.min_value}
        oninput={() => queueSave()}
      />
      <Segmented
        small
        bind:value={c.min_value_unit}
        onchange={() => queueSave()}
        options={[
          { value: 'exalted', label: 'Exalted' },
          { value: 'chaos', label: 'Chaos' },
          { value: 'divine', label: 'Divine' },
        ]}
      />
    </div>
    <div class="chips">
      {#each c.min_value_unit === 'divine' ? [0.1, 0.5, 1, 5] : [5, 10, 50, 100] as v}
        <button class:on={c.min_value === v} onclick={() => { c.min_value = v; queueSave() }}>{v}</button>
      {/each}
    </div>
    </div>
    {@render modeBlock(c)}
  </section>
{/snippet}

{#snippet baseCard(c: Config)}
  <section class="card">
    <div class="card-title">
      <h2>{t('base.title')}</h2>
      <span class="aside gold">{strictnessNames[c.strictness]}</span>
    </div>
    <input
      type="range"
      class="strict"
      min="0"
      max="6"
      step="1"
      bind:value={c.strictness}
      onchange={() => queueSave()}
      style="--p: {(c.strictness / 6) * 100}%"
    />
    <div class="scale"><span>{t('base.soft')}</span><span>{t('base.strict')}</span><span>{t('base.uber')}</span></div>
  </section>
{/snippet}

<!-- One shortcut on the Hotkeys page: what it does, and its key. -->
{#snippet hkRow(row: HotkeySpec)}
  {@const key = row.jsonKey as Extract<keyof OverlaySettings, `${string}hotkey`>}
  <div class="hk-row">
    <div class="hk-text">
      <strong>{t(row.labelKey)}</strong>
      <span class="desc hint">{t(row.hintKey)}</span>
    </div>
    <div class="hk-input">
      <HotkeyInput
        compact
        label={t(row.labelKey)}
        bind:value={() => overlaySettings?.[key] ?? '', (v) => { if (overlaySettings) overlaySettings[key] = v }}
        onchange={queueOverlaySave}
      />
    </div>
  </div>
{/snippet}

<!-- A list kept on the My groups page like a group: fixed, never deleted. -->
{#snippet fixedList(sel: number, name: string, items: string[] | null | undefined)}
  <div class="ld-item fixed" class:on={groupSel === sel} role="listitem">
    <span class="grip lock" title={t('hidden.locked')} aria-label={t('hidden.locked')}>
      <svg viewBox="0 0 24 24"><path d="M7 11V8a5 5 0 0 1 10 0v3M6 11h12v9H6z" /></svg>
    </span>
    <button type="button" class="ld-pick" onclick={() => (groupSel = sel)}>
      <span class="mode-badge show">{t('groups.modeShow')}</span>
      <span class="ld-text">
        <span class="ld-name">{name}</span>
        <small class="num">{t('hidden.count', (items ?? []).length)}</small>
      </span>
    </button>
  </div>
{/snippet}

{#snippet cardReset(card: 'gear' | 'rules')}
  <button
    type="button"
    class="card-reset"
    class:confirm={confirmCardReset === card}
    onclick={() => resetCard(card)}
    onblur={() => confirmCardReset === card && (confirmCardReset = '')}
  >{confirmCardReset === card ? t('rules.resetConfirm') : t('rules.reset')}</button>
{/snippet}

<!-- What happens below the threshold, at the threshold card's foot. -->
{#snippet modeBlock(c: Config)}
  <h2 class="sub-title">{t('mode.title')}</h2>
  <div class="threshold-body" class:off={c.threshold_off} inert={c.threshold_off}>
    <Segmented
      bind:value={c.filter_mode}
      onchange={() => queueSave()}
      options={[
        { value: 'hide', label: t('mode.hide') },
        { value: 'dim', label: t('mode.dim') },
        { value: 'show_only', label: t('mode.show') },
      ]}
    />
  </div>
  {#if c.threshold_off}<p class="desc hint">{t('mode.offHint')}</p>{/if}
{/snippet}

{#snippet statusHead()}
  <div class="status-head">
    <span class="dot"></span>
    <div class="status-text">
      <strong>{status.title}</strong>
      {#if status.sub}<span class="sub" title={status.sub}>{status.sub}</span>{/if}
    </div>
  </div>
{/snippet}

{#if win === 'panel'}
  <main class="panel-win">
    <header>
      <img src="/emblem.png" alt="" class="emblem" />
      <div class="brand">
        <h1 lang="en">{t('app.title')}{#if appUpdate?.currentVersion}<small class="app-version"> v{appUpdate.currentVersion}</small>{/if}</h1>
        {#if cfg}
          <LeagueMenu
            league={cfg.league_name}
            auto={cfg.league_auto}
            unlisted={leagueUnlisted}
            options={leagueOptions}
            AUTO={AUTO_LEAGUE}
            onpick={switchLeague}
          />
          {#if activeProfile}
            <button
              class="profile-chip"
              title={t('header.profileHint', activeProfile)}
              aria-label={t('header.profileHint', activeProfile)}
              onclick={() => AppService.ShowSettings('profiles')}
            >
              <span class="tag">{t('header.profile')}</span>
              <span class="name">{activeProfile}</span>
            </button>
          {/if}
        {/if}
      </div>
      <AccountBadge />
      <button class="icon" title={t('header.settings')} aria-label={t('header.settings')} onclick={() => AppService.ShowSettings('')}>
        <svg viewBox="0 0 24 24"><path d="M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7Z" /><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1Z" /></svg>
      </button>
      <button class="icon" title={t('header.hide')} aria-label={t('header.hide')} onclick={() => AppService.HidePanel()}>
        <svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18" /></svg>
      </button>
    </header>

    {#if cfg}
      <div class="panel-tabs">
        <Segmented small bind:value={panelTab} options={[
          { value: 'filter', label: t('nav.filter') },
          { value: 'economy', label: t('economy.title'), dot: isNew('panel.economy') },
          { value: 'regex', label: t('rx.title'), dot: isNew('panel.regex') },
        ]} />
      </div>
      {#if panelTab === 'regex'}
        <div class="scroll"><PatchCheck tools={['regex']} /><RegexTools league={cfg.league_name} /></div>
      {:else if panelTab === 'economy'}
        <div class="scroll"><Economy league={cfg.league_name} unit={cfg.min_value_unit || 'exalted'} /></div>
      {:else}
      <div class="scroll panel-content">
        <div class="panel-column">
        <PatchCheck home />
        {#if appUpdate && ['available','ready','downloading'].includes(appUpdate.status)}
          <section class="card">
            <h2>{t('patch.newApp', appUpdate.latestVersion ?? '')}</h2>
            {#if appUpdate.releaseNotes}<details><summary>{t('patch.notes')}</summary><p style="white-space:pre-wrap">{appUpdate.releaseNotes}</p></details>{/if}
            {#if appUpdate.canInstall}<button disabled={appUpdate.status === 'downloading'} onclick={installAppUpdate}>{appUpdate.status === 'downloading' ? t('appUpdate.downloading', appUpdate.progress ?? 0) : t('patch.install')}</button>{/if}
            <button onclick={openAppUpdatePage}>{t('appUpdate.release')}</button>
            {#if appUpdateActionError || appUpdate.error}<p class="error">{appUpdateActionError || appUpdate.error}</p>{/if}
          </section>
        {/if}
        <Notices />
        <!-- Status -->
        <section class="card status {status.tone}">
          {@render statusHead()}
          {#if st?.running}
            <div class="bar"><span style="width: {Math.round((st.progress || 0.05) * 100)}%"></span></div>
          {/if}
          {#if pending}
            <p class="notice">{t('status.dirty')}</p>
          {/if}
          {#if overlaySettings && overlaySettings.observe_listings && !overlaySettings.observe_notice_seen}
            <div class="notice">
              <p>{t('obs.notice')}</p>
              <button type="button" onclick={() => { if (overlaySettings) { overlaySettings.observe_notice_seen = true; queueOverlaySave() } }}>{t('obs.noticeOk')}</button>
              <button type="button" onclick={() => { if (overlaySettings) { overlaySettings.observe_listings = false; overlaySettings.observe_notice_seen = true; queueOverlaySave() } }}>{t('obs.noticeOff')}</button>
            </div>
          {/if}
          <button class="primary" class:pulse={pending} disabled={creatingFilter || st?.running || saveState === 'saving' || saveState === 'error'} onclick={createPersonalFilter}>
            {t('general.createFilter')}
          </button>
          {#if createdFilter}<p class="notice">{t('general.outputFile', createdFilter)}</p>{/if}
          <div class="meta-row">
            {#if st?.running}
              <span>&nbsp;</span>
            {:else if st?.nextRetryAtMs}
              <span>{t('meta.autoRetry', clock(st.nextRetryAtMs))} <em>({until(st.nextRetryAtMs, now)})</em></span>
            {:else if st?.nextRunAtMs}
              <span>{t('meta.next', clock(st.nextRunAtMs))} <em>({until(st.nextRunAtMs, now)})</em></span>
            {:else if !cfg.auto_update_enabled}
              <span>{t('meta.autoOff')}</span>
            {/if}
          </div>
          {#if actionError}<p class="error">{actionError}</p>{/if}
        </section>

        {@render baseCard(cfg)}
        {@render thresholdCard(cfg)}
        </div>
        <div class="panel-column">

        <!-- Exceptional prices: shared by the scan servers, else scanned here -->
        <section class="card">
          <Toggle
            bind:checked={cfg.shared_scan}
            label={t('shared.toggle')}
            hint={t('shared.hint')}
            onchange={() => queueSave()}
          />
          {#if st && cfg.shared_scan}
            <div class="scan-line num">
              {#if st.sharedUsed}
                <span>{t('shared.keys', st.shared.keys)}</span>
                <span class="muted">{t('shared.newest', relative(st.shared.newestMs, now))}</span>
              {:else if st.shared.error}
                <span class="muted ellipsis" title={st.shared.error}>{t('shared.error')}</span>
              {:else}
                <span class="muted">{t('shared.none', cfg.league_name)}</span>
              {/if}
            </div>
          {/if}
          <Toggle
            bind:checked={cfg.exceptional_scan}
            label={t('scan.toggle')}
            hint={st?.sharedUsed ? t('scan.hintShared') : t('scan.hint')}
            onchange={() => queueSave(false)}
          />
          {#if st && cfg.exceptional_scan && !st.sharedUsed}
            <div class="bar thin"><span class="cyan" style="width: {scanPct * 100}%"></span></div>
            <div class="scan-line num">
              <span>{t('scan.scanned', st.scan.scanned, st.scan.keys || '—')}</span>
              <span class="cyan-text">{t('scan.valuable', st.scan.valuable)}</span>
            </div>
            {#if st.scan.current}
              <div class="scan-line muted">
                <span class="ellipsis">{t('scan.next', st.scan.current)}</span>
                <span class="num">{st.scan.nextAtMs > now + 1000 ? until(st.scan.nextAtMs, now) : t('scan.searching')}</span>
              </div>
            {/if}
            {#if st.scan.last}
              <div class="scan-line muted"><span class="ellipsis">{t('scan.last', st.scan.last)}</span></div>
            {/if}
            {#if st.scan.etaSec > 0}
              <p class="scan-note">
                {t(
                  'scan.note',
                  Math.round(st.scan.etaSec / Math.max(1, st.scan.keys - st.scan.scanned)),
                  until(now + st.scan.etaSec * 1000, now),
                )}
              </p>
            {/if}
          {/if}
        </section>

        <!-- Summary -->
        {#if last}
          <section class="stats">
            <div><strong class="num">{last.valuableCurrency}</strong><span>{t('stats.currency')}</span></div>
            <div><strong class="num">{last.valuableUniques}</strong><span>{t('stats.uniqueBases')}</span></div>
            <div><strong class="num cyan-text">{last.valuableExcept}</strong><span>{t('stats.exceptional')}</span></div>
          </section>
          <p class="stats-caption">{t('stats.caption', Math.round(divineEx))}</p>
        {/if}

        {#snippet offCard(kind: string, body: string, enable: Partial<OverlaySettings>, hide: Partial<OverlaySettings>)}
          <section class="card overlay-off">
            <h2>{t(kind + '.title')}</h2>
            <p class="desc">{body}</p>
            {#if overlayOffError[kind]}<p class="error">{overlayOffError[kind]}</p>{/if}
            <div class="overlay-off-actions">
              <button class="primary" disabled={overlayOffBusy} onclick={() => saveOverlayOff(kind, enable)}>{t('overlayOff.enable')}</button>
              <button disabled={overlayOffBusy} title={t(kind + '.hideHint')} onclick={() => saveOverlayOff(kind, hide)}>{t('overlayOff.hide')}</button>
            </div>
          </section>
        {/snippet}
        {#if overlaySettings && !overlaySettings.start_notice_hidden && profileTemplates.length}
          <section class="card overlay-off">
            <h2>{t('start.title')}</h2>
            <p class="desc">{t('start.body')}</p>
            <div class="start-list">
              {#each profileTemplates as tpl (tpl.id)}
                <button lang="en" disabled={startBusy} title={[templateLine(tpl), templateGroups(tpl)].filter(Boolean).join(' ')} onclick={() => startFromTemplate(tpl)}>{tpl.name}</button>
              {/each}
            </div>
            {#if profileErr}<p class="error">{profileErr}</p>{/if}
            <div class="overlay-off-actions">
              <span class="desc hint start-note">{t('start.note')}</span>
              <button disabled={startBusy} title={t('start.hideHint')} onclick={hideStartCard}>{t('overlayOff.hide')}</button>
            </div>
          </section>
        {/if}
        {#if overlaySettings && !overlaySettings.enabled && !overlaySettings.off_notice_hidden}
          {@render offCard('overlayOff', t('overlayOff.body', overlaySettings.hotkey, overlaySettings.market_hotkey, overlaySettings.hide_hotkey), { enabled: true }, { off_notice_hidden: true })}
        {/if}
        {#if overlaySettings && !overlaySettings.chat_enabled && !overlaySettings.chat_notice_hidden}
          {@render offCard('chatOff', t('chatOff.body', chatSample(overlaySettings)), { chat_enabled: true }, { chat_notice_hidden: true })}
        {/if}

        <section class="actions">
          <button onclick={() => AppService.ShowSettings('')}>{t('header.settings')}</button>
          <button title={overlaySettings?.craft_hotkey || 'Alt+F'} onclick={() => AppService.ShowCraft()}>{t('craft.open')}</button>
          <button onclick={() => TradeService.ShowTracker()}>{t('tracker.title')}</button>
          {#if overlaySettings?.enabled}
            <button onclick={() => AppService.ShowMarket()}>{t('panel.market')} · {overlaySettings.market_hotkey}</button>
          {/if}
        </section>

        <section class="card"><QuickLinks editable /></section>

        {#if community.length}
          <section class="card community">
            <h2>{t('community.title')}</h2>
            <p class="desc">{t('community.hint')}</p>
            <div class="community-links">
              {#each community as kind (kind)}
                <button class={kind} onclick={() => AppService.OpenCommunityLink(kind)}>
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    {#if kind === 'discord'}
                      <path d="M19.3 5.3A17 17 0 0 0 15 4l-.5 1.1a15.7 15.7 0 0 0-5 0L9 4a17 17 0 0 0-4.3 1.3C2 9.4 1.3 13.4 1.6 17.3A17.2 17.2 0 0 0 6.9 20l1.1-1.8c-.6-.2-1.2-.5-1.7-.9l.4-.3a12.2 12.2 0 0 0 10.6 0l.4.3c-.5.4-1.1.7-1.7.9l1.1 1.8a17.1 17.1 0 0 0 5.3-2.7c.4-4.5-.7-8.5-3.1-12ZM8.7 15c-1 0-1.9-1-1.9-2.1s.8-2.1 1.9-2.1 1.9 1 1.9 2.1-.8 2.1-1.9 2.1Zm6.6 0c-1 0-1.9-1-1.9-2.1s.8-2.1 1.9-2.1 1.9 1 1.9 2.1-.8 2.1-1.9 2.1Z" />
                    {:else if kind === 'contact'}
                      <path d="M3 5h18v14H3V5Zm2 2v.5l7 4.6 7-4.6V7H5Zm14 2.9-7 4.6-7-4.6V17h14V9.9Z" />
                    {:else}
                      <path d="M12 20.5 4.2 13A5 5 0 0 1 12 6.6 5 5 0 0 1 19.8 13L12 20.5Z" />
                    {/if}
                  </svg>
                  <span>{t('community.' + kind)}</span>
                </button>
              {/each}
              <button class="feedback" onclick={() => AppService.ShowSettings('feedback')}>
                <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 4h16v12H8l-4 4V4Zm7 3v4h2V7h-2Zm0 6v2h2v-2h-2Z" /></svg>
                <span>{t('fb.nav')}</span>
                {#if isNew('settings.feedback')}<NewDot />{/if}
              </button>
            </div>
          </section>
        {/if}
      </div>
      </div>
      {/if}
    {/if}
  </main>
{:else}
  <main class="settings-win">
    <header class="titlebar">
      <button type="button" class="settings-back" onclick={() => AppService.ReturnFromSettings()}>
        <span aria-hidden="true">←</span> {t('header.previousScreen')}
      </button>
      <img src="/emblem.png" alt="" class="emblem small" />
      <h1 lang="en">{t('app.title')}</h1>
      <span class="crumb">{t('header.settings')} · {sectionLabel}</span>
      <span class="save {saveState}">
        {#if saveState === 'saving'}{t('save.saving')}{:else if saveState === 'saved'}{t('save.saved')}{:else if saveState === 'error'}{t('save.error')}{/if}
      </span>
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

    {#if cfg}
      <div class="frame">
        <aside class="side">
          <nav aria-label={t('settings.section')}>
            {#each sections as s (s.head)}
              <div class="nav-head">{s.head}</div>
              {#each s.items as it (it.id)}
                <button class:on={section === it.id} aria-current={section === it.id ? 'page' : undefined} onclick={() => openSection(it.id)}>
                  <span>{it.label}</span>
                  {#if sectionFeature[it.id] && isNew(sectionFeature[it.id] ?? '')}<NewDot />{/if}
                  {#if it.id === 'groups' && cfg.item_groups?.length}<span class="count num">{cfg.item_groups.length}</span>{/if}
                </button>
              {/each}
            {/each}
          </nav>
          <div class="side-status status {status.tone}">
            {@render statusHead()}
            {#if pending}<p class="notice">{t('status.dirty')}</p>{/if}
            {#if filterSections.includes(section)}
              <button class="primary" class:pulse={pending} disabled={creatingFilter || st?.running || saveState === 'saving' || saveState === 'error'} onclick={createPersonalFilter}>{t('general.createFilter')}</button>
              {#if createdFilter}<p class="notice">{t('general.outputFile', createdFilter)}</p>{/if}
            {/if}
            {#if actionError}<p class="error">{actionError}</p>{/if}
          </div>
        </aside>

        <div class="content">
          <div class="page-head">
            <h2 class="page-title">{sectionLabel}</h2>
            <p>{t(sectionDesc[section])}</p>
            {#if followedActive && filterSections.includes(section)}
              <p class="locked">{t('pub.lockedBanner', followedActive.name)}</p>
            {/if}
          </div>

          {#if section === 'groups'}
            <div class="ld">
              <div class="ld-list" role="list">
                <!-- Built-in groups: always present, never deleted. The two lists
                     come first (they used to be a page of their own). -->
                <button class="ld-pick" onclick={() => groupSel = -5}>{t('buildMatch.title')}</button>
                {@render fixedList(-3, t('lists.showTop'), cfg.whitelist)}
                {@render fixedList(-4, t('lists.chance'), cfg.chance_bases)}
                <div class="ld-item fixed exotic" class:on={groupSel === -2} role="listitem">
                  <span class="grip lock" title={t('hidden.locked')} aria-label={t('hidden.locked')}>
                    <svg viewBox="0 0 24 24"><path d="M7 11V8a5 5 0 0 1 10 0v3M6 11h12v9H6z" /></svg>
                  </span>
                  <button type="button" class="ld-pick" onclick={() => (groupSel = -2)}>
                    <span class="mode-badge exotic">{t('exotic.badge')}</span>
                    <span class="ld-text">
                      <span class="ld-name">{t('exotic.name')}</span>
                      <small class="num">{cfg.show_exotics ? 'NeverSink' : t('hidden.off')}</small>
                    </span>
                  </button>
                </div>
                <div class="ld-item fixed" class:on={groupSel === -1} role="listitem">
                  <span class="grip lock" title={t('hidden.locked')} aria-label={t('hidden.locked')}>
                    <svg viewBox="0 0 24 24"><path d="M7 11V8a5 5 0 0 1 10 0v3M6 11h12v9H6z" /></svg>
                  </span>
                  <button type="button" class="ld-pick" onclick={() => (groupSel = -1)}>
                    <span class="mode-badge hide">{t('groups.modeHide')}</span>
                    <span class="ld-text">
                      <span class="ld-name">{t('hidden.name')}</span>
                      <small class="num">{cfg.hidden_off ? t('hidden.off') : t('hidden.count', (cfg.hidden_items ?? []).length)}</small>
                    </span>
                  </button>
                </div>
                {#each cfg.item_groups ?? [] as g, i (g.id || i)}
                  <div
                    class="ld-item"
                    class:on={groupSel === i}
                    class:drag-over={dragOver === i && dragFrom !== i}
                    ondragover={(e) => {
                      if (dragFrom === null) return
                      e.preventDefault()
                      dragOver = i
                    }}
                    ondrop={(e) => {
                      e.preventDefault()
                      if (dragFrom !== null) moveGroup(dragFrom, i)
                      dragFrom = dragOver = null
                    }}
                    role="listitem"
                  >
                    <button
                      type="button"
                      class="grip"
                      draggable="true"
                      aria-label={t('groups.reorder')}
                      title={t('groups.reorder')}
                      ondragstart={() => (dragFrom = i)}
                      ondragend={() => (dragFrom = dragOver = null)}
                      onkeydown={(e) => onGripKey(e, i)}
                    >
                      <svg viewBox="0 0 24 24"><path d="M9 6h.01M9 12h.01M9 18h.01M15 6h.01M15 12h.01M15 18h.01" /></svg>
                    </button>
                    <button type="button" class="ld-pick" onclick={() => (groupSel = i)}>
                      <span class="mode-badge {groupMode(g)}">
                        {groupMode(g) === 'hide' ? t('groups.modeHide') : groupMode(g) === 'value' ? t('groups.modeValue') : t('groups.modeShow')}
                      </span>
                      <span class="ld-text">
                        <span class="ld-name">{g.name || t('groups.unnamed')}</span>
                        <small class="num">{g.id === 'quick-filter' ? g.quick_rules?.length ?? 0 : itemCount(g)}</small>
                      </span>
                    </button>
                  </div>
                {:else}
                  <p class="desc hint pad">{t('groups.empty')}</p>
                {/each}
                <div class="presets pad">
                  <button type="button" onclick={addGroup} disabled={(cfg.item_groups ?? []).length >= (meta?.maxItemGroups ?? 12)}>
                    {t('groups.add')}
                  </button>
                </div>
                {#if (cfg.item_groups ?? []).length >= (meta?.maxItemGroups ?? 12)}
                  <p class="desc hint pad">{t('groups.limit', meta?.maxItemGroups ?? 12)}</p>
                {/if}
                <p class="desc hint pad">{t('groups.order')}</p>
              </div>

              <div class="ld-detail page">
                {#if groupSel === -5}
                  <BuildFilter active={cfg.build_match} path={overlaySettings?.pob_build ?? ''} />
                {:else if groupSel === -3}
                  <div class="group-head">
                    <h2 class="hidden-title">{t('lists.showTop')} <span class="h3-note">{t('lists.showTopNote')}</span></h2>
                  </div>
                  <section class="card">
                    <p class="desc">{t('lists.showTopDesc')}</p>
                    <ListEditor bind:items={cfg.whitelist} uniqueVariants placeholder={t('lists.searchItem')} onchange={() => queueSave()} />
                  </section>
                {:else if groupSel === -4}
                  <div class="group-head">
                    <h2 class="hidden-title">{t('lists.chance')} <span class="h3-note">{t('lists.chanceNote')}</span></h2>
                  </div>
                  <section class="card">
                    <ListEditor bind:items={cfg.chance_bases} placeholder={t('lists.searchBase')} onchange={() => queueSave()} />
                  </section>
                {:else if groupSel === -2}
                  <div class="group-head">
                    <h2 class="hidden-title">{t('exotic.name')}</h2>
                  </div>
                  <ExoticGroup {cfg} onchange={() => queueSave()} />
                {:else if groupSel === -1}
                  <div class="group-head">
                    <h2 class="hidden-title">{t('hidden.name')}</h2>
                  </div>
                  <section class="card">
                    <Toggle
                      checked={!cfg.hidden_off}
                      label={t('hidden.on')}
                      hint={t('hidden.hint', overlaySettings?.hide_hotkey || 'Alt+H')}
                      onchange={(v) => {
                        cfg!.hidden_off = !v
                        queueSave()
                      }}
                    />
                    {#each cfg.hidden_items ?? [] as h, hi (hi + h.base)}
                      <div class="hidden-row">
                        <span class="hidden-base">{h.base}</span>
                        <span class="hidden-tags">
                          {#if h.rarities?.length}<b>{h.rarities.join(' / ')}</b>{/if}
                          {#if h.below_stack}<b>{t('hidden.below', h.below_stack)}</b>{/if}
                          <b class:cheap={h.while_cheap}>{h.while_cheap ? t('hidden.whileCheap') : t('hidden.always')}</b>
                          {#if h.added_at}<small>{new Date(h.added_at).toLocaleDateString()}</small>{/if}
                        </span>
                        <button
                          type="button"
                          class="ghost"
                          onclick={() => {
                            cfg!.hidden_items = (cfg!.hidden_items ?? []).filter((_, k) => k !== hi)
                            queueSave()
                          }}>{t('hidden.remove')}</button
                        >
                      </div>
                    {:else}
                      <p class="desc hint">{t('hidden.empty', overlaySettings?.hide_hotkey || 'Alt+H')}</p>
                    {/each}
                  </section>
                {:else if cfg.item_groups?.[groupSel]?.id === 'quick-filter'}
                  <QuickRules group={cfg.item_groups[groupSel]} />
                {:else if cfg.item_groups?.[groupSel]}
                  {@const i = groupSel}
                  {@const g = cfg.item_groups[groupSel]}
                  <div class="group-head">
                    <input
                      class="group-name"
                      bind:value={cfg.item_groups[i].name}
                      placeholder={t('groups.namePlaceholder')}
                      onchange={() => queueSave()}
                      spellcheck="false"
                    />
                    <button
                      type="button"
                      class="group-del"
                      class:confirm={confirmDelete === g.id}
                      onclick={() => (confirmDelete === g.id ? removeGroup(g.id) : (confirmDelete = g.id))}
                      onblur={() => (confirmDelete = '')}
                    >
                      {confirmDelete === g.id ? t('groups.deleteConfirm') : t('groups.delete')}
                    </button>
                  </div>
                  <Segmented
                    value={groupMode(g)}
                    onchange={(v) => setGroupMode(i, v as 'show' | 'hide' | 'value')}
                    options={[
                      { value: 'show', label: t('groups.modeShow') },
                      { value: 'hide', label: t('groups.modeHide') },
                      { value: 'value', label: t('groups.modeValue') },
                    ]}
                  />
                  <section class="card">
                    {#if groupMode(g) === 'value'}
                      <p class="desc">{t('groups.valueDesc')}</p>
                      <div class="threshold group-threshold">
                        <input
                          type="number"
                          class="num"
                          min="0"
                          step={g.threshold_unit === 'divine' ? 0.1 : 1}
                          bind:value={cfg.item_groups[i].threshold_value}
                          oninput={() => queueSave()}
                          aria-label={t('groups.valueAmount')}
                        />
                        <Segmented
                          small
                          value={g.threshold_unit || 'exalted'}
                          onchange={(v) => {
                            cfg!.item_groups![i].threshold_unit = v
                            queueSave()
                          }}
                          options={[
                            { value: 'exalted', label: 'Exalted' },
                            { value: 'chaos', label: 'Chaos' },
                            { value: 'divine', label: 'Divine' },
                          ]}
                        />
                      </div>
                      {#if groupThresholdEx(g) > 0}
                        <p class="desc hint" class:warn={groupThresholdTooLow(g)}>
                          {groupThresholdTooLow(g)
                            ? t('groups.valueTooLow', money(groupThresholdEx(g), 0), money(thresholdEx, 0))
                            : t('groups.valueEquivalent', money(groupThresholdEx(g), 0))}
                        </p>
                      {/if}
                    {:else}
                      {#if groupMode(g) === 'show'}
                        <Toggle
                          bind:checked={cfg.item_groups[i].always}
                          label={t('groups.always')}
                          hint={t('groups.alwaysHint')}
                          onchange={() => queueSave()}
                        />
                      {/if}
                      <ListEditor
                        bind:items={cfg.item_groups[i].items}
                        uniqueVariants
                        stacks={groupMode(g) === 'show'}
                        placeholder={groupMode(g) === 'hide' ? t('lists.searchHide') : t('lists.searchItem')}
                        onchange={() => queueSave()}
                      />
                      {#if duplicatesOf(i)}
                        <p class="desc warn">{t('groups.duplicates', duplicatesOf(i))}</p>
                      {/if}
                    {/if}
                  </section>
                  {#if groupMode(g) !== 'hide' && g.id}
                    <button type="button" class="ghost look-jump" onclick={() => openLook(g.id)}>
                      {t('groups.lookLink', g.name || t('groups.unnamed'))}
                    </button>
                  {/if}
                {:else}
                  <p class="desc hint">{t('groups.pick')}</p>
                {/if}
              </div>
            </div>
          {:else if section === 'look'}
            <div class="ld">
              <div class="ld-list" role="tablist">
                <div class="presets pad">
                  <button type="button" onclick={applyNeverSink} disabled={!nsThemes.length}>{t('look.applyNeverSink')}</button>
                  <button type="button" onclick={resetStyles}>{t('look.reset')}</button>
                </div>
                <div class="list-head">{t('look.builtIn')}</div>
                {#each allGroups as g (g.id)}
                  {#if g.base && g.id === allGroups.find((x) => x.base)?.id}
                    <div class="list-head" lang="en">NeverSink</div>
                  {/if}
                  {#if g.id.startsWith('user:') && g.id === allGroups.find((x) => x.id.startsWith('user:'))?.id}
                    <div class="list-head">{t('groups.title')}</div>
                  {/if}
                  <button
                    type="button"
                    role="tab"
                    class="ld-item look-item"
                    class:on={g.id === styleGroup}
                    aria-selected={g.id === styleGroup}
                    onclick={() => (styleGroup = g.id)}
                  >
                    <span class="look-sw"><Swatch look={lookOf(g, paletteOf(g))} text="Aa" /></span>
                    <span class="ld-text">
                      <span class="ld-name" lang={g.id === 'divine' ? 'en' : undefined}>{g.label}</span>
                      <small>{soundLabel(g)}</small>
                    </span>
                    {#if customised(g)}<i class="custom-dot" title={t('look.customised')}></i>{/if}
                  </button>
                {/each}
              </div>
              <div class="ld-detail page">
                {#if selGroup}
                  <StylePreview group={{ ...selGroup, fontSize: fontSizeOf(selGroup) }} look={lookOf(selGroup, paletteOf(selGroup))} sound={soundLabel(selGroup)} />
                  {#if selGroup.base}<p class="desc hint">{t('look.baseHint')}</p>{/if}
                  <section class="card">
                    <div class="picker">
                      <ThemePicker
                        group={selGroup}
                        value={styleValue(selGroup)}
                        {themes}
                        {nsThemes}
                        custom={cfg.custom_styles?.[selGroup.id]}
                        colours={styleOptions.colours ?? []}
                        shapes={styleOptions.shapes ?? []}
                        current={lookOf(selGroup, paletteOf(selGroup))}
                        onselect={(id) => setStyle(selGroup.id, id)}
                        oncustom={(cs) => setCustom(selGroup.id, cs)}
                      />
                    </div>
                  </section>
                  <section class="card">
                    <label class="field">
                      <span>{t('look.sound')}</span>
                      <span class="sound-row">
                        <select value={cfg.sounds?.[selGroup.id] ?? ''} onchange={(e) => setSound(selGroup.id, e.currentTarget.value)}>
                          <option value="">
                            {t(
                              'look.soundDefault',
                              selGroup.defaultSound ? t('look.soundDefaultGame', selGroup.defaultSound) : t('look.soundDefaultSilent'),
                            )}
                          </option>
                          <option value="none">{t('look.soundNone')}</option>
                          {#each gameSoundIDs as id, i}
                            <option value={id}>{gameSoundLabel(id, i)}</option>
                          {/each}
                          {#each sounds as f (f)}
                            <option value={'file:' + f}>{f}</option>
                          {/each}
                        </select>
                        {#if soundFile(selGroup) || soundGameID(selGroup)}
                          <button
                            type="button"
                            class="play"
                            title={t('look.play')}
                            aria-label={t('look.playAria')}
                            onclick={() => previewSound(selGroup)}
                          >
                            <svg viewBox="0 0 24 24"><path d="M8 5v14l11-7z" /></svg>
                          </button>
                        {/if}
                      </span>
                    </label>
                    {#if soundFile(selGroup) || soundGameID(selGroup)}
                      <label class="field">
                        <span>{t('look.volume')}</span>
                        <span class="font-row">
                          <input type="range" min={VOL_MIN} max={VOL_MAX} step="1" value={volumeOf(selGroup)}
                            oninput={(e) => setVolume(selGroup.id, e.currentTarget.value)} aria-label={t('look.volume')} />
                          <input type="number" min={VOL_MIN} max={VOL_MAX} step="1" value={volumeOf(selGroup)}
                            onchange={(e) => { e.currentTarget.value = String(setVolume(selGroup.id, e.currentTarget.value)) }}
                            aria-label={t('look.volume')} />
                          <button type="button" class="ghost" disabled={!cfg.volumes?.[selGroup.id]}
                            onclick={() => setVolume(selGroup.id, '')}>{t('look.volumeDefault', VOL_MAX)}</button>
                        </span>
                      </label>
                    {/if}
                    {#if soundIsGame(selGroup)}
                      <p class="desc hint">{t('look.gameSoundNote')}</p>
                    {/if}
                    <button type="button" class="ghost" onclick={addSound}>{t('look.addSound')}</button>
                    {#if soundError}<p class="error">{soundError}</p>{/if}
                    <p class="desc hint">{t('look.soundHint')}</p>
                  </section>
                  <section class="card">
                    <label class="field">
                      <span>{t('look.fontSize')}</span>
                      <span class="font-row">
                        <input type="range" min={FONT_MIN} max={FONT_MAX} step="1" value={fontSizeOf(selGroup)}
                          oninput={(e) => setFontSize(selGroup.id, e.currentTarget.value)} aria-label={t('look.fontSize')} />
                        <input type="number" min={FONT_MIN} max={FONT_MAX} step="1" value={fontSizeOf(selGroup)}
                          onchange={(e) => { e.currentTarget.value = String(setFontSize(selGroup.id, e.currentTarget.value)) }}
                          aria-label={t('look.fontSize')} />
                        <button type="button" class="ghost" disabled={!cfg.font_sizes?.[selGroup.id]}
                          onclick={() => setFontSize(selGroup.id, '')}>{t('look.fontDefault', selGroup.fontSize)}</button>
                      </span>
                    </label>
                    <p class="desc hint">{t('look.fontHint', FONT_MIN, FONT_MAX)}</p>
                  </section>
                {/if}
              </div>
            </div>
          {:else}
            <div class="page">
              {#if section === 'rules'}
                <div class="cols rules-cols">
                  <div class="col">
                    {@render baseCard(cfg)}
                    {@render thresholdCard(cfg)}
                  </div>
                  <div class="col">
                    <section class="card">
                      <div class="card-title">
                        <h2>{t('gear.title')}</h2>
                        {@render cardReset('gear')}
                      </div>
                      <Toggle bind:checked={cfg.include_gear} label={t('gear.strict')} hint={t('gear.strictHint')} onchange={() => queueSave()} />
                      <TierSlider
                        bind:value={cfg.t5_rare_tier}
                        min={0}
                        max={5}
                        label={t('tier.t5rare')}
                        hint={t('tier.t5rareHint')}
                        onchange={() => queueSave()}
                      />
                      <TierSlider
                        bind:value={cfg.rare_jewel_tier}
                        min={0}
                        max={5}
                        label={t('tier.jewels')}
                        hint={t('tier.jewelsHint')}
                        onchange={() => queueSave()}
                      />
                      <TierSlider
                        bind:value={cfg.quality_threshold}
                        min={15}
                        max={30}
                        off={0}
                        canHide={false}
                        prefix="%"
                        label={t('gear.quality')}
                        hint={t('gear.qualityHint')}
                        onchange={() => queueSave()}
                      />
                      <Toggle
                        bind:checked={cfg.show_low_level_exceptional}
                        label={t('gear.lowLevelEx')}
                        hint={t('gear.lowLevelExHint')}
                        onchange={() => queueSave()}
                      />
                    </section>
                  </div>
                  <div class="col">
                    <section class="card">
                      <div class="card-title">
                        <h2>{t('rules.title')}</h2>
                        {@render cardReset('rules')}
                      </div>
                      <TierSlider
                        bind:value={cfg.waystone_tier}
                        min={1}
                        max={15}
                        prefix="T"
                        label={t('tier.waystones')}
                        hint={t('tier.waystonesHint')}
                        onchange={() => queueSave()}
                      />
                      <TierSlider
                        bind:value={cfg.uncut_gem_level}
                        min={1}
                        max={20}
                        label={t('tier.uncut')}
                        hint={t('tier.uncutHint')}
                        onchange={() => queueSave()}
                      />
                      <TierSlider
                        bind:value={cfg.uncut_support_level}
                        min={1}
                        max={5}
                        label={t('tier.support')}
                        hint={t('tier.supportHint')}
                        onchange={() => queueSave()}
                      />
                      <Toggle bind:checked={cfg.boss_keys_and_tablets} label={t('rules.pinnacle')} onchange={() => queueSave()} />
                      <Toggle bind:checked={cfg.hide_exalt} label={t('rules.hideExalt')} onchange={() => queueSave()} />
                      <Toggle bind:checked={cfg.hide_gold} label={t('rules.hideGold')} onchange={() => queueSave()} />
                    </section>
                  </div>
                </div>
              {:else if isOverlayPage(section)}
                {#if overlaySettings}
                  {@const pg = overlayPages[section]}
                  <div class="narrow ov-page">
                    <section class="card">
                      <div class="card-title">
                        <h2>{t('hk.title')}</h2>
                        <span class="aside save {overlaySaveState}">
                          {overlaySaveState === 'saving' ? t('save.saving') : overlaySaveState === 'saved' ? t('save.saved') : ''}
                        </span>
                      </div>
                      <Toggle bind:checked={overlaySettings.enabled} label={t('overlay.enable')} hint={t('overlay.enableHint')} onchange={queueOverlaySave} />
                      {#if section === 'expedition'}
                        <Toggle checked={!!overlaySettings.expedition_manual_only} label={t('hk.expeditionManualOnly')} hint={t('hk.expeditionManualHint')} onchange={(enabled) => {
                          if (overlaySettings) overlaySettings.expedition_manual_only = enabled
                          queueOverlaySave()
                        }} />
                      {/if}
                    </section>
                    <section class="card">
                      <div class="hk-body">
                        <div class="hk-main">
                          <ul class="ov-points">
                            {#each pg.points as key (key)}<li>{t(key)}</li>{/each}
                          </ul>
                          <div class="presets">
                            {#each pg.open as o (o.label)}<button type="button" onclick={o.run}>{t(o.label)}</button>{/each}
                          </div>
                        </div>
                        <div class="hk-shots">
                          {#each pg.images as src (src)}<img {src} alt="" loading="lazy" />{/each}
                        </div>
                      </div>
                    </section>
                    {#if section === 'priceCheck'}
                      <section class="card">
                        <Toggle bind:checked={() => overlaySettings?.observe_listings ?? true, (v) => { if (overlaySettings) overlaySettings.observe_listings = v }}
                          label={t('obs.enable')} hint={t('obs.hint')} onchange={queueOverlaySave} />
                        <ObservationData />
                      </section>
                      <section class="card">
                        <h2>{t('pob.title')}</h2>
                        {@render pobPathField(overlaySettings, 'pob_folder')}
                        {@render pobPathField(overlaySettings, 'pob_build')}
                      </section>
                    {/if}
                    <section class="card">
                      <h2>{t('hk.keys')}</h2>
                      {#each hotkeys.filter(row => row.group === section) as row (row.id)}
                        {@render hkRow(row)}
                        {#if row.id === 'check'}
                          <label class="field"><span>{t('overlay.closeMode')}</span>
                            <select bind:value={overlaySettings.close_mode} onchange={queueOverlaySave}>
                              <option value="click">{t('overlay.closeClick')}</option>
                              <option value="movement">{t('overlay.closeMovement')}</option>
                              <option value="manual">{t('overlay.closeManual')}</option>
                            </select>
                          </label>
                        {:else if row.id === 'ai'}
                          <button type="button" onclick={() => openSection('aiSetup')}>{t('ai.setupTitle')}</button>
                        {/if}
                      {/each}
                    </section>
                    {#if section === 'priceCheck'}
                      <section class="card"><ItemAlertSettings /></section>
                      <section class="card">
                        <h2>{t('pstart.title')}</h2>
                        <p class="desc">{t('pstart.desc')}</p>
                        {#each Object.entries(priceStarts) as [kind, starts] (kind)}
                          <label class="field start-field">
                            <span>{t(`pstart.${kind}`)}<small>{t(`pstart.${kind}.hint`)}</small></span>
                            <select value={overlaySettings.price_start?.[kind] ?? starts[0]} onchange={(e) => setPriceStart(kind, e.currentTarget.value)}>
                              {#each starts as s (s)}<option value={s}>{t(`pstart.opt.${s}`)}</option>{/each}
                            </select>
                          </label>
                        {/each}
                      </section>
                    {:else if section === 'campaign'}
                      <section class="card"><CheatSheetSettings bind:settings={overlaySettings} save={queueOverlaySave} /></section>
                    {/if}
                    {#if section === 'tracker'}
                      <section class="card">
                        <h2>{t('stash.title')}</h2>
                        <PublicStashSettings settings={overlaySettings} save={queueOverlaySave} saving={overlaySaveState==='saving' || overlaySaveState==='error'} />
                        {#each hotkeys.filter(row => row.group === 'stash') as row (row.id)}
                          {@render hkRow(row)}
                        {/each}
                        <p class="desc">{t('stash.specialHint')}</p>
                        <label class="field"><span>{t('stash.threshold')}</span><input type="number" min="0" step="any" bind:value={overlaySettings.stash_threshold} onchange={queueOverlaySave} /></label>
                      </section>
                      <section class="card">
                        <h2>{t('invscan.mode')}</h2>
                        <div class="field stack">
                          <Segmented
                            small
                            value={overlaySettings.inventory_scan || 'off'}
                            onchange={(v) => {
                              if (!overlaySettings) return
                              overlaySettings.inventory_scan = v
                              queueOverlaySave()
                            }}
                            options={[
                              { value: 'off', label: t('invscan.mode.off') },
                              { value: 'manual', label: t('invscan.mode.manual') },
                            ]}
                          />
                        </div>
                        <p class="desc hint">{t('invscan.modeHint')}</p>
                        {#if overlaySettings.inventory_scan && overlaySettings.inventory_scan !== 'off'}
                          {#each hotkeys.filter(row => row.group === 'inventory') as row (row.id)}
                            {@render hkRow(row)}
                          {/each}
                          <Toggle bind:checked={overlaySettings.loot_exp} label={t('invscan.readExp')} hint={t('invscan.readExpHint')} onchange={queueOverlaySave} />
                          <Toggle bind:checked={overlaySettings.loot_gold} label={t('invscan.readGold')} hint={t('invscan.readGoldHint')} onchange={queueOverlaySave} />
                        {/if}
                      </section>
                    {/if}
                    {#if overlayError}<p class="error">{overlayError}</p>{/if}
                  </div>
                {/if}
              {:else if section === 'patchNotes'}
                <PatchNotes />
              {:else if section === 'feedback'}
                <div class="narrow">
                  <Feedback>
                    {#snippet shortcut()}
                      {#if overlaySettings}
                        {#each hotkeys.filter(row => row.group === 'feedback') as row (row.id)}{@render hkRow(row)}{/each}
                      {/if}
                    {/snippet}
                  </Feedback>
                </div>
              {:else if section === 'buildGuide'}
                <PatchCheck tools={['pob','atlas','passives','glossary','locale']} />
                <BuildGuide savedBuild={overlaySettings?.pob_build ?? ''} />
              {:else if section === 'aiSetup' && overlaySettings}
                <div class="narrow">
                  <section class="card">
                    <h2>{t('ai.ask')}</h2>
                    <label class="field"><span>{t('ai.delivery')}</span>
                      <select bind:value={overlaySettings.ai_delivery} onchange={queueOverlaySave}>
                        <option value="clipboard">{t('ai.copy')}</option>
                        <option value="claude">Claude Code</option>
                        <option value="codex">Codex CLI</option>
                      </select>
                    </label>
                    <p class="desc">{overlaySettings.ai_delivery === 'clipboard' ? t('ai.clipboardHelp') :
                      t('ai.cliHelp', overlaySettings.ai_delivery === 'claude' ? 'Claude Code' : 'Codex CLI', overlaySettings.ai_delivery === 'claude' ? 'claude' : 'codex')}</p>
                    {#each hotkeys.filter(row => row.id === 'ai') as row (row.id)}{@render hkRow(row)}{/each}
                    <button type="button" disabled={overlaySaveState === 'saving' || overlaySaveState === 'error'} onclick={() => AppService.OpenAIQuestion()}>{t('ai.try')}</button>
                  </section>
                  <section class="card"><MCPSettings /></section>
                  {#if overlayError}<p class="error">{overlayError}</p>{/if}
                </div>
              {:else if section === 'pobSetup' && overlaySettings}
                <div class="narrow">
                  <section class="card">
                    <h2>{t('pob.connect')}</h2>
                    <p class="desc">{t('account.pobHelp')}</p>
                    {@render pobPathField(overlaySettings, 'pob_build')}
                    {@render pobPathField(overlaySettings, 'pob_folder')}
                    <p class="desc">{t('pob.updateHelp')}</p>
                  </section>
                  <section class="card">
                    <h2>{t('pob.title')}</h2>
                    <p class="desc">{t('pob.compareHelp')}</p>
                    <button type="button" onclick={() => openSection('priceCheck')}>{t('hk.price')}</button>
                  </section>
                  <section class="card">
                    <h2>{t('bg.title')}</h2>
                    <p class="desc">{t('pob.guideHelp', t('bg.useSaved'))}</p>
                    <button type="button" onclick={() => openSection('buildGuide')}>{t('bg.title')}</button>
                  </section>
                  {#if overlaySaveState !== 'saving' && overlaySaveState !== 'error'}
                    <BuildFilter active={cfg.build_match} path={overlaySettings.pob_build ?? ''} />
                  {/if}
                  {#if overlayError}<p class="error">{overlayError}</p>{/if}
                </div>
              {:else if section === 'account'}
                <div class="narrow">
                  {#if overlaySettings}
                    <label class="field"><span>{t('edition.label')}</span>
                      <select bind:value={overlaySettings.game_edition} onchange={queueOverlaySave}>
                        {#each ['auto', 'kakao', 'international'] as edition}
                          <option value={edition}>{t('edition.' + edition)}</option>
                        {/each}
                      </select>
                    </label>
                    <section class="card">
                      <h2>{t('account.nameStep')}</h2>
                      <p class="desc">{t('account.nameHelp')}</p>
                      <label class="field stack">
                        <span>{t('publicStash.account')}</span>
                        <input bind:value={overlaySettings.stash_account} onchange={queueOverlaySave}
                          placeholder="Account#1234" autocomplete="off" spellcheck="false" />
                      </label>
                    </section>
                    <section class="card">
                      <h2>{t('account.pobStep')}</h2>
                      <p class="desc">{t('account.pobHelp')}</p>
                      {@render pobPathField(overlaySettings, 'pob_build')}
                      <details class="pob-location">
                        <summary>{t('account.pobLocation')}</summary>
                        {@render pobPathField(overlaySettings, 'pob_folder')}
                      </details>
                      <button type="button" onclick={() => openSection('pobSetup')}>{t('pob.setupTitle')}</button>
                    </section>
                    <AccountLink />
                    {#if overlaySaveState === 'saving' || overlaySaveState === 'saved'}
                      <span class="save {overlaySaveState}" role="status">{t('save.' + overlaySaveState)}</span>
                    {/if}
                  {/if}
                  {#if overlayError}<p class="error">{overlayError}</p>{/if}
                </div>
              {:else if section === 'profiles'}
                <div class="narrow">
                  <section class="card">
                    <h2>{t('profile.title')}</h2>
                    <p class="desc">{t('profile.desc')}</p>
                    <label class="field">
                      <span>{t('profile.title')}</span>
                      <select value={activeProfile} onchange={(e) => switchProfile(e.currentTarget.value)}>
                        {#each profiles as p (p.name)}
                          <option value={p.name}>{p.name}</option>
                        {/each}
                      </select>
                    </label>
                    <div class="group-head">
                      <input
                        class="group-name"
                        bind:value={newProfile}
                        placeholder={t('profile.namePlaceholder')}
                        onkeydown={(e) => e.key === 'Enter' && saveProfileAs()}
                        spellcheck="false"
                      />
                      <button type="button" class="group-del" title={t('profile.newHint')} onclick={createProfile} disabled={!newProfile.trim()}>
                        {t('profile.new')}
                      </button>
                      <button type="button" class="group-del" onclick={saveProfileAs} disabled={!newProfile.trim()}>
                        {t('profile.saveAs')}
                      </button>
                      <button type="button" class="group-del" onclick={renameProfile} disabled={!newProfile.trim()}>
                        {t('profile.rename')}
                      </button>
                    </div>
                    <div class="presets top-gap">
                      <button type="button" onclick={exportProfile}>{t('profile.export')}</button>
                      <button type="button" onclick={importProfile}>{t('profile.import')}</button>
                      <button
                        type="button"
                        class:confirm={confirmProfileReset}
                        onclick={() => (confirmProfileReset ? resetProfile() : (confirmProfileReset = true))}
                        onblur={() => (confirmProfileReset = false)}
                      >
                        {confirmProfileReset ? t('profile.resetConfirm') : t('profile.reset')}
                      </button>
                      <button
                        type="button"
                        class:confirm={confirmProfileDelete}
                        disabled={profiles.length < 2}
                        onclick={() => (confirmProfileDelete ? deleteProfile() : (confirmProfileDelete = true))}
                        onblur={() => (confirmProfileDelete = false)}
                      >
                        {confirmProfileDelete ? t('profile.deleteConfirm') : t('profile.delete')}
                      </button>
                    </div>
                    {#if confirmProfileReset}<p class="desc warn">{t('profile.resetHint')}</p>{/if}
                    <p class="desc hint">{t('profile.everything')}</p>
                    {#if profileMsg}<p class="desc warn">{profileMsg}</p>{/if}
                    {#if profileErr}<p class="error">{profileErr}</p>{/if}
                  </section>
                  {#if profileTemplates.length}
                    <section class="card">
                      <h2>{t('profile.templates')}</h2>
                      <p class="desc">{t('profile.templatesDesc')}</p>
                      <div class="tpl-list">
                        {#each profileTemplates as tpl (tpl.id)}
                          <div class="tpl-row">
                            <button type="button" lang="en" title={t('profile.tplCreate', tpl.name)} onclick={() => createFromTemplate(tpl)}>{tpl.name}</button>
                            <span>{templateLine(tpl)}{#if templateGroups(tpl)}<br /><small>{templateGroups(tpl)}</small>{/if}</span>
                          </div>
                        {/each}
                      </div>
                    </section>
                  {/if}
                  <PublicProfiles
                    {profiles}
                    {groups}
                    onChanged={(saved, msg) => afterProfileChange(saved, cfg, msg)}
                    onProfiles={(list) => (profiles = list)}
                  />
                </div>
              {:else if section === 'updates'}
                <section class="card"><h2>{t('patch.title')}</h2><PatchCheck settings /></section>
                <div class="cols">
                  <section class="card">
                    <h2>{t('auto.title')}</h2>
                    <Toggle bind:checked={cfg.auto_update_enabled} label={t('auto.enable')} onchange={() => queueSave(false)} />
                    {#if cfg.auto_update_enabled}
                      <Segmented
                        small
                        bind:value={cfg.auto_update_hours}
                        onchange={() => queueSave(false)}
                        options={[1, 2, 4, 6, 12].map((h) => ({ value: h, label: t('auto.hours', h) }))}
                      />
                    {/if}
                    <Toggle bind:checked={cfg.notify_enabled} label={t('auto.notify')} onchange={() => queueSave(false)} />
                  </section>

                  {#if appUpdate?.status !== 'disabled'}
                    <section class="card">
                      <h2>{t('appUpdate.title')}</h2>
                      <Toggle checked={autoDownload} label={t('patch.auto')} onchange={setAuto} />
                      <p class="desc">{t('appUpdate.desc')}</p>
                      {#if appUpdate?.status === 'checking'}
                        <p class="desc hint">{t('appUpdate.checking')}</p>
                      {:else if appUpdate?.status === 'downloading'}
                        <p class="desc hint">{t('appUpdate.downloading', appUpdate.progress ?? 0)}</p>
                      {:else if appUpdate?.status === 'available'}
                        <p class="notice">{t('appUpdate.available', appUpdate.latestVersion ?? '')}</p>
                        {#if !appUpdate.canInstall}<p class="desc warn">{t('appUpdate.noPermission')}</p>{/if}
                      {:else if appUpdate?.status === 'ready'}
                        <p class="notice">{t('appUpdate.ready', appUpdate.latestVersion ?? '')}</p>
                        <p class="desc hint">{t('appUpdate.installNote')}</p>
                      {:else if appUpdate?.status === 'up_to_date'}
                        <p class="desc hint">{t('appUpdate.upToDate', appUpdate.currentVersion)}</p>
                      {:else if appUpdate?.status === 'error'}
                        <p class="error">{t('appUpdate.error')} {appUpdate.error}</p>
                      {/if}
                      {#if appUpdate?.error && appUpdate.status !== 'error'}
                        <p class="error">{t('appUpdate.error')} {appUpdate.error}</p>
                      {/if}
                      {#if appUpdateActionError}<p class="error">{appUpdateActionError}</p>{/if}
                      <div class="presets top-gap">
                        {#if appUpdate?.status === 'available' && appUpdate.canInstall}
                          <button type="button" onclick={downloadAppUpdate}>{t('appUpdate.download')}</button>
                        {/if}
                        {#if appUpdate?.status === 'ready'}
                          <button type="button" class="primary" onclick={installAppUpdate}>{t('appUpdate.install')}</button>
                        {/if}
                        {#if appUpdate?.releaseUrl}
                          <button type="button" onclick={openAppUpdatePage}>{t('appUpdate.release')}</button>
                        {/if}
                        {#if appUpdate?.status !== 'checking' && appUpdate?.status !== 'downloading' && appUpdate?.status !== 'installing'}
                          <button type="button" onclick={checkForAppUpdate}>{t('appUpdate.check')}</button>
                        {/if}
                      </div>
                    </section>
                  {/if}
                </div>
              {:else if section === 'trade'}
                <div class="narrow">
                  <section class="card">
                    <h2>{t('trade.title')}</h2>
                    <Toggle
                      bind:checked={cfg.exceptional_scan}
                      label={t('scan.toggle')}
                      hint={st?.sharedUsed ? t('scan.hintShared') : t('scan.hint')}
                      onchange={() => queueSave(false)}
                    />
                    <p class="desc">{t('trade.desc')}</p>
                    <Segmented
                      small
                      bind:value={cfg.scan_budget_pct}
                      onchange={() => queueSave(false)}
                      options={[20, 40, 60].map((p) => ({ value: p, label: t('trade.budget', p) }))}
                    />
                  </section>
                  <section class="card">
                    <h2>{t('share.title')}</h2>
                    <p class="desc">{t('share.desc')}</p>
                    <div class="presets">
                      <button type="button" onclick={exportScan}>{t('share.export')}</button>
                      <button type="button" onclick={importScan}>{t('share.import')}</button>
                    </div>
                    {#if shareMsg}<p class="desc hint ellipsis" title={shareMsg}>{shareMsg}</p>{/if}
                    {#if shareErr}<p class="error">{shareErr}</p>{/if}
                  </section>
                </div>
              {:else if section === 'commands'}
                {#if overlaySettings}
                  <div class="narrow">
                    <section class="card">
                      <div class="card-title">
                        <h2>{t('chat.title')}</h2>
                        <span class="aside save {overlaySaveState}">
                          {overlaySaveState === 'saving' ? t('save.saving') : overlaySaveState === 'saved' ? t('save.saved') : ''}
                        </span>
                      </div>
                      <p class="desc">{t('chat.desc')}</p>
                      <Toggle bind:checked={overlaySettings.chat_enabled} label={t('chat.enable')} hint={t('chat.enableHint')} onchange={queueOverlaySave} />
                      <p class="desc hint">{t('chat.hint')}</p>
                      <label class="field stack"><span>{t('chat.panel')}</span><HotkeyInput label={t('chat.panel')} bind:value={overlaySettings.panel_hotkey} onchange={queueOverlaySave} /></label>
                      <p class="desc hint">{t('chat.panelHint')}</p>
                      {#if overlayError}<p class="error">{overlayError}</p>{/if}
                    </section>
                    <section class="card">
                      <h2>{t('chat.list')}</h2>
                      <p class="desc">{t('chat.listDesc')}</p>
                      <div class="chat-list">
                        {#each overlaySettings.chat_commands ?? [] as command, i (i)}
                          <div class="chat-row">
                            <div class="chat-key"><HotkeyInput compact label={t('chat.key', i + 1)} bind:value={command.hotkey} onchange={queueOverlaySave} /></div>
                            <input type="text" maxlength="200" placeholder={t('chat.textPlaceholder')} aria-label={t('chat.text', i + 1)}
                              bind:value={command.text} onchange={queueOverlaySave} />
                            <button type="button" class="icon" title={t('chat.remove')} aria-label={t('chat.remove')}
                              onclick={() => { overlaySettings!.chat_commands = overlaySettings!.chat_commands!.filter((_, j) => j !== i); queueOverlaySave() }}>×</button>
                          </div>
                        {/each}
                      </div>
                      <div class="presets">
                        <button type="button" disabled={(overlaySettings.chat_commands?.length ?? 0) >= 10}
                          onclick={() => { overlaySettings!.chat_commands = [...(overlaySettings!.chat_commands ?? []), { hotkey: '', text: '' }] }}>{t('chat.add')}</button>
                        <button type="button" onclick={resetChatCommands}>{t('chat.reset')}</button>
                      </div>
                      <p class="desc hint">{t('chat.lastHint')}</p>
                    </section>
                    <TradeWhisperSettings bind:settings={overlaySettings.trade_whispers} onchange={queueOverlaySave} />
                  </div>
                {/if}
              {:else if section === 'general'}
                <div class="narrow">
                  <UIThemeEditor />
                  <section class="card">
                    <h2>{t('general.title')}</h2>
                    <Toggle checked={startup?.enabled ?? false} disabled={startupBusy || !startup?.canChange} label={t('startup.label')} hint={t('startup.hint')} onchange={changeStartup} />
                    {#if startup && !startup.canChange}<p class="notice">{t('startup.' + startup.state)}</p>{/if}
                    <button class="ghost" onclick={() => AppService.OpenStartupSettings()}>{t('startup.settings')}</button>
                    {#if startupError}<p class="error">{startupError}</p>{/if}
                    <label class="field">
                      <span>{t('general.language')}</span>
                      <select bind:value={cfg.language} onchange={() => queueSave(false)}>
                        {#each languages as l (l.id)}
                          <option value={l.id}>{l.auto ? t('general.languageAuto', l.label) : l.label}</option>
                        {/each}
                      </select>
                    </label>
                    <label class="field">
                      <span>{t('general.league')}</span>
                      <select
                        value={cfg.league_auto ? AUTO_LEAGUE : cfg.league_name}
                        onchange={(e) => pickLeague(e.currentTarget.value)}
                      >
                        <option value={AUTO_LEAGUE}>
                          {cfg.league_auto ? t('general.leagueAutoNow', cfg.league_name) : t('general.leagueAuto')}
                        </option>
                        {#each leagueOptions as l (l)}
                          <option value={l}>{l}</option>
                        {/each}
                      </select>
                    </label>
                    {#if leagueUnlisted}
                      <p class="desc hint">{t('general.leagueUnlisted')}</p>
                    {/if}
                    <p class="desc">{t('general.gameFilter', activeGameFilter || t('general.fallbackFilter'))}</p>
                  </section>
                  {#if overlaySettings}
                  <section class="card overlay-settings-card">
                    <h2>{t('overlay.size')}</h2>
                    <Toggle bind:checked={overlaySettings.auto_scale} label={t('overlay.autoScale')} hint={t('overlay.autoScaleHint')} onchange={queueOverlaySave} />
                    <Segmented
                      small
                      bind:value={overlaySettings.ui_scale}
                      onchange={queueOverlaySave}
                      options={[50, 75, 100, 125, 150, 175].map((v) => ({ value: v, label: `%${v}` }))}
                    />
                    <p class="desc hint">{t('overlay.scaleHint')}</p>
                    <label class="field"><span>{t('overlay.mainScale')}</span>
                      <select bind:value={overlaySettings.main_scale} onchange={queueOverlaySave}>
                        {#each [50, 75, 100, 125, 150, 175, 200] as v}<option value={v}>{v}%</option>{/each}
                      </select>
                    </label>
                  </section>
                  {/if}
                  <section class="card overlay-settings-card">
                    <h2>{t('overlay.catalog')}</h2>
                    <p class="desc">{t('overlay.catalogDesc')}</p>
                    <div class="catalog-summary">
                      <div><strong class="num">{catalogStats || '—'}</strong><span>{t('overlay.affixes')}</span></div>
                      <div><strong class="num">{catalogItems || '—'}</strong><span>{t('overlay.items')}</span></div>
                    </div>
                    {#if catalogUpdatedAt}<p class="desc hint">{t('overlay.catalogUpdated', relative(catalogUpdatedAt, now))}</p>{/if}
                    <div class="presets">
                      <button type="button" onclick={refreshCatalog}>{t('overlay.refreshCatalog')}</button>
                      <button type="button" onclick={() => AppService.PreviewOverlay()}>{t('overlay.preview')}</button>
                      <button type="button" onclick={() => AppService.ShowMarket()}>{t('overlay.openMarket')}</button>
                    </div>
                    {#if overlayError}<p class="error">{overlayError}</p>{/if}
                  </section>
                  <section class="actions">
                    <button onclick={() => AppService.OpenGameFolder()}>{t('actions.filterFolder')}</button>
                    <button onclick={() => AppService.OpenDataFolder()}>{t('actions.dataFolder')}</button>
                    <button class="danger" onclick={() => AppService.Quit()}>{t('actions.quit')}</button>
                  </section>
                  {#if meta}<p class="version">v{meta.version}{meta.testMode ? t('footer.testMode') : ''}</p>{/if}
                </div>
              {/if}
            </div>
          {/if}
        </div>
      </div>
    {/if}
  </main>
{/if}

<style>
  main {
    height: 100%;
    display: flex;
    flex-direction: column;
    /* Grain over stone, with the light falling from above, the way the game's
       own panels are lit. No coloured glow: that is what made this look like a
       landing page rather than something from the game. */
    background:
      linear-gradient(180deg, var(--ui-tint,rgba(255, 255, 255, 0.03)), transparent 260px),
      var(--grain),
      var(--bg);
    border: 1px solid var(--line-strong);
    border-radius: var(--radius);
    box-shadow:
      inset 0 0 0 1px var(--ui-shadow,#000),
      inset 0 0 40px var(--ui-shadow,rgba(0, 0, 0, 0.7));
    overflow: hidden;
  }

  header {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px 10px 10px 14px;
    border-bottom: 1px solid var(--gold-dim);
    --wails-draggable: drag;
  }
  header button {
    --wails-draggable: no-drag;
  }
  .emblem {
    width: 28px;
    height: 28px;
  }
  .brand {
    flex: 1;
    display: flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
  }
  h1 {
    margin: 0;
    font-family: var(--serif);
    font-weight: 600;
    font-size: 12.5px;
    letter-spacing: 0.08em;
    /* The element carries lang="en" for this: uppercasing under lang="tr" turns
       "i" into "İ", and Cinzel's own small-capital "i" keeps its dot too, so
       lowercase was no escape either. Real capitals, cased as English. */
    text-transform: uppercase;
    white-space: nowrap;
    color: var(--gold-bright);
  }
  /* The active profile, beside the league: opens the Profiles page. */
  .profile-chip {
    display: flex;
    align-items: baseline;
    gap: 5px;
    min-width: 0;
    max-width: 190px;
    padding: 1px 4px;
    border: 0;
    border-radius: 3px;
    background: none;
    color: var(--muted);
    font-size: 11.5px;
    white-space: nowrap;
    cursor: pointer;
  }
  .profile-chip:hover {
    background: var(--ui-hover, #2b2d23);
    color: var(--ui-text, #ddd);
  }
  .profile-chip:focus-visible {
    outline: 2px solid var(--gold-bright);
    outline-offset: 1px;
  }
  .profile-chip .tag {
    padding: 0 4px;
    border: 1px solid var(--ui-line, #3a3a30);
    border-radius: 3px;
    font-size: 9.5px;
    letter-spacing: 0.04em;
    opacity: 0.8;
  }
  .profile-chip .name {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  /* Profile templates: a button and what it sets, one per row. */
  .tpl-list {
    display: grid;
    gap: 6px;
  }
  .tpl-row {
    display: grid;
    grid-template-columns: 160px 1fr;
    align-items: center;
    gap: 10px;
    font-size: 12px;
    color: var(--text-2);
  }
  .tpl-row button {
    padding: 6px 8px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: 11.5px;
    white-space: nowrap;
  }
  .tpl-row small {
    font-size: 11px;
    color: var(--muted);
  }
  /* The start card's templates: two to a row. */
  .start-list {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 6px;
    margin-bottom: 10px;
  }
  .start-list button {
    padding: 8px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: 12px;
    white-space: nowrap;
  }
  .start-list button:hover:not(:disabled) {
    color: var(--gold-bright);
    border-color: var(--gold-dim);
  }
  .start-note {
    flex: 1;
    margin: 0;
    align-self: center;
  }
  .tpl-row button:hover {
    color: var(--gold-bright);
    border-color: var(--gold-dim);
  }
  .save {
    font-size: 11px;
    color: var(--muted);
  }
  .save.saved {
    color: var(--ok);
  }
  .save.error {
    color: var(--bad);
  }
  .icon {
    width: 30px;
    height: 30px;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-2);
  }
  .icon:hover {
    background: var(--surface-2);
    color: var(--text);
  }
  .icon svg {
    width: 17px;
    height: 17px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .scroll {
    flex: 1;
    overflow-y: auto;
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .panel-content {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    align-items: start;
    min-height: 0;
  }
  .panel-tabs { padding: 6px 12px 0; }
  .panel-column {
    display: flex;
    flex-direction: column;
    gap: 10px;
    min-width: 0;
  }
  .panel-column .stats-caption {
    margin: 0;
  }
  @media (max-width: 620px) {
    .panel-content {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  /* A titled group, like the game's "Advanced Settings" block: a framed recess
     with its name on a band across the top. */
  .card {
    background: var(--ui-tint,rgba(0, 0, 0, 0.22));
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    padding: 12px 14px;
  }
  .pob-location { margin-top: 12px; }
  .pob-location summary { color: var(--muted); cursor: pointer; }
  .card-title {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
  }
  h2 {
    /* Pulled out to the card's edges so the title reads as a band, without
       every card needing a wrapper element around its body. */
    margin: -12px -14px 10px;
    padding: 7px 14px 6px;
    border-bottom: 1px solid var(--line);
    background: var(--ui-tint,rgba(255, 255, 255, 0.025));
    font-family: var(--serif);
    font-weight: 600;
    font-size: 11.5px;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    color: var(--gold);
  }
  .card-title h2 {
    flex: 1;
  }
  /* A title that shares its band with a value on the right. */
  .card-title {
    margin: -12px -14px 10px;
    padding: 0 14px 0 0;
    border-bottom: 1px solid var(--line);
    background: var(--ui-tint,rgba(255, 255, 255, 0.025));
  }
  .card-title h2 {
    margin: 0;
    border: 0;
    background: none;
  }
  .catalog-summary { display:grid; grid-template-columns:1fr 1fr; gap:8px; margin:10px 0; }
  .catalog-summary div { padding:10px; text-align:center; border:1px solid var(--line); background:var(--sunk); }
  .catalog-summary strong,.catalog-summary span { display:block; }
  .catalog-summary strong { color:var(--gold-bright); font-size:19px; }
  .catalog-summary span { color:var(--muted); font-size:10px; text-transform:uppercase; }
  .custom-dot {
    display: inline-block;
    width: 6px;
    height: 6px;
    margin-left: 5px;
    vertical-align: middle;
    border-radius: 50%;
    background: var(--gold-bright);
  }
  .presets {
    display: flex;
    gap: 6px;
    margin-bottom: 10px;
  }
  .presets button {
    flex: 1;
    padding: 6px 8px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: 11.5px;
  }
  .presets button:hover:not(:disabled) {
    color: var(--gold-bright);
    border-color: var(--gold-dim);
  }
  .presets button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  /* "Download the game sounds": an offer, not a main action. */
  button.ghost {
    padding: 6px 10px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: 11.5px;
  }
  button.ghost:hover:not(:disabled) {
    color: var(--gold-bright);
    border-color: var(--gold-dim);
  }
  button.ghost:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .picker {
    margin: 10px 0 4px;
  }
  .group-head {
    display: flex;
    gap: 6px;
  }
  .grip {
    width: 24px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--muted);
    cursor: grab;
  }
  .grip svg {
    width: 16px;
    height: 16px;
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
    stroke-linecap: round;
  }
  .desc.warn {
    color: var(--gold);
  }
  .group-name {
    flex: 1;
    min-width: 0;
  }
  .group-del {
    padding: 0 10px;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--bg);
    color: var(--muted);
    white-space: nowrap;
  }
  .group-del.confirm,
  .presets button.confirm,
  .card-reset.confirm {
    color: var(--bad);
    border-color: var(--bad);
  }
  /* Overlay feature pages: description and pictures, then shortcuts. */
  .narrow.ov-page {
    max-width: 860px;
  }
  .ov-points {
    margin: 0 0 12px;
    padding-left: 18px;
  }
  .ov-points li {
    margin: 0 0 8px;
    color: var(--text-2);
    line-height: 1.5;
  }
  .hk-body {
    display: flex;
    gap: 16px;
  }
  .hk-main {
    flex: 1;
    min-width: 0;
  }
  .hk-shots {
    display: flex;
    flex: none;
    flex-direction: column;
    gap: 8px;
    width: 190px;
  }
  .hk-shots img {
    width: 100%;
    max-height: 170px;
    object-fit: cover;
    object-position: top;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
  }
  .hk-row {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 9px 0;
    border-top: 1px solid var(--line);
  }
  h2 + .hk-row {
    border-top: 0;
  }
  .hk-text {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .hk-input {
    flex: none;
    width: 170px;
  }
  @media (max-width: 760px) {
    .hk-shots {
      display: none;
    }
  }
  /* "Reset all" in a card's title band. */
  .card-reset {
    align-self: center;
    padding: 3px 9px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: none;
    color: var(--text-2);
    font-size: 12px;
    white-space: nowrap;
    cursor: pointer;
  }
  .card-reset:hover {
    color: var(--gold-bright);
    border-color: var(--gold-dim);
  }
  .sound-row {
    display: flex;
    gap: 6px;
  }
  .play {
    width: 34px;
    display: grid;
    place-items: center;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--bg);
    color: var(--gold-bright);
  }
  .play svg {
    width: 14px;
    height: 14px;
    fill: currentColor;
  }
  .hint {
    margin-top: 8px;
  }
  .h3-note {
    margin-left: 4px;
    color: var(--muted);
    font-weight: 400;
    font-size: 11px;
  }
  .sub-title {
    margin-top: 16px;
    margin-bottom: 8px;
  }
  .aside {
    color: var(--muted);
    font-size: 12px;
  }
  .gold {
    color: var(--gold-bright);
    font-weight: 500;
  }
  .desc {
    margin: 4px 0 10px;
    color: var(--muted);
    font-size: 12px;
  }

  /* Status card */
  .status-head {
    display: flex;
    align-items: flex-start;
    gap: 10px;
  }
  .dot {
    flex: none;
    width: 10px;
    height: 10px;
    margin-top: 4px;
    border-radius: 50%;
    background: var(--muted);
  }
  .status.ok .dot {
    background: var(--ok);
  }
  .status.busy .dot {
    background: var(--gold-bright);
    animation: pulse 1.2s ease-in-out infinite;
  }
  .status.bad .dot {
    background: var(--bad);
  }
  .status-text {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .status-text strong {
    font-size: 15px;
    font-weight: 600;
  }
  .sub {
    color: var(--text-2);
    font-size: 12px;
    overflow: hidden;
    text-overflow: ellipsis;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
  }
  .status.bad .sub {
    color: var(--ui-bad,#e39a95);
  }
  .notice {
    margin: 10px 0 0;
    padding: 7px 9px;
    border-radius: var(--radius-sm);
    background: var(--ui-tint,rgba(224, 166, 74, 0.1));
    border: 1px solid var(--ui-line-strong,rgba(224, 166, 74, 0.25));
    color: var(--warn);
    font-size: 12px;
  }
  .notice.bad {
    background: var(--ui-tint,rgba(226, 92, 92, 0.1));
    border-color: var(--ui-line-strong,rgba(226, 92, 92, 0.28));
    color: var(--bad);
  }
  /* A metal plate, like the game's own buttons: dark face, thin lit edge,
     inscribed label. No gradient sweep, no glow. */
  .primary {
    width: 100%;
    margin-top: 12px;
    padding: 9px;
    border: 1px solid var(--ui-line-strong,#8d7f5c);
    border-radius: var(--radius-sm);
    background: linear-gradient(180deg, var(--ui-surface-3,#2c333b), var(--ui-surface-2,#191d22));
    box-shadow: inset 0 0 0 1px var(--ui-shadow,#000);
    color: var(--gold-bright);
    font-family: var(--serif);
    font-weight: 600;
    font-size: 12.5px;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    transition: filter 0.12s;
  }
  .primary:hover:not(:disabled) {
    filter: brightness(1.25);
  }
  .primary:disabled {
    opacity: 0.55;
    cursor: default;
  }
  .primary.pulse:not(:disabled) {
    animation: glow 1.8s ease-in-out infinite;
  }
  .meta-row {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    margin-top: 8px;
    color: var(--muted);
    font-size: 11.5px;
  }
  .meta-row em {
    font-style: normal;
    color: var(--text-2);
  }
  .reload {
    margin-left: auto;
  }
  .error {
    margin: 8px 0 0;
    color: var(--bad);
    font-size: 12px;
  }

  .bar {
    height: 5px;
    margin-top: 12px;
    background: var(--sunk);
    border: 1px solid var(--line);
    overflow: hidden;
  }
  .bar.thin {
    height: 4px;
    margin-top: 4px;
  }
  .bar span {
    display: block;
    height: 100%;
    background: linear-gradient(90deg, var(--gold-dim), var(--gold-bright));
    transition: width 0.3s ease;
  }
  .bar span.cyan {
    background: linear-gradient(90deg, var(--ui-surface-3,#2f6f80), var(--exceptional));
  }

  /* Threshold */
  .threshold-body.off {
    opacity: 0.45;
  }
  .threshold {
    display: flex;
    gap: 8px;
    align-items: stretch;
  }
  .threshold input {
    width: 96px;
    padding: 0 10px;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    font-size: 18px;
    font-weight: 600;
    color: var(--gold-bright);
    text-align: right;
    user-select: text;
  }
  .threshold input:focus {
    outline: none;
    border-color: var(--gold-dim);
  }
  .threshold :global(.seg) {
    flex: 1;
  }
  .chips {
    display: flex;
    gap: 6px;
    margin-top: 8px;
  }
  .chips button {
    flex: 1;
    padding: 4px 0;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--sunk);
    color: var(--text-2);
    font-size: 12px;
  }
  .chips button:hover {
    border-color: var(--line-strong);
    color: var(--text);
  }
  .chips button.on {
    border-color: var(--gold-dim);
    color: var(--gold-bright);
  }

  /* Strictness slider */
  .strict {
    width: 100%;
    margin: 14px 0 4px;
    -webkit-appearance: none;
    appearance: none;
    height: 4px;
    background: linear-gradient(90deg, var(--gold-dim) var(--p), var(--sunk) var(--p));
    border: 1px solid var(--line);
  }
  .strict::-webkit-slider-thumb {
    -webkit-appearance: none;
    width: 11px;
    height: 11px;
    background: linear-gradient(135deg, var(--ui-surface-3,#ddd0aa), var(--ui-surface-3,#7c7256));
    border: 1px solid var(--ui-line,#14161a);
    transform: rotate(45deg);
    cursor: pointer;
  }
  .scale {
    display: flex;
    justify-content: space-between;
    color: var(--muted);
    font-size: 11px;
  }

  /* Scan */
  .scan-line {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    margin-top: 6px;
    font-size: 12px;
    color: var(--text-2);
  }
  .scan-line.muted {
    margin-top: 2px;
    color: var(--muted);
    font-size: 11.5px;
  }
  .ellipsis {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .scan-note {
    margin: 8px 0 0;
    color: var(--muted);
    font-size: 11px;
    line-height: 1.45;
  }
  .cyan-text {
    color: var(--exceptional);
  }

  /* Summary */
  .stats {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 8px;
  }
  .stats div {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 2px;
    padding: 10px 4px;
    background: var(--surface);
    border: 1px solid var(--line);
    border-radius: var(--radius);
  }
  .stats strong {
    font-size: 18px;
    font-weight: 600;
    color: var(--gold-bright);
  }
  .stats span {
    color: var(--muted);
    font-size: 11px;
  }
  .stats-caption {
    margin: -2px 0 0;
    text-align: center;
    color: var(--muted);
    font-size: 11px;
  }

  /* Settings */
  .field {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 8px 0;
  }
  .field.stack {
    flex-direction: column;
    align-items: stretch;
    gap: 6px;
  }
  .field > span {
    font-weight: 500;
  }
  .start-field > span > small {
    display: block;
    color: var(--muted);
    font-weight: 400;
  }
  .start-field > select {
    flex: 0 0 220px;
  }
  .field select,
  .field input {
    padding: 7px 9px;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    user-select: text;
  }
  .field select:focus,
  .field input:focus {
    outline: none;
    border-color: var(--gold-dim);
  }
  .actions {
    display: flex;
    gap: 8px;
  }
  .actions button {
    flex: 1;
    padding: 8px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
  }
  .actions button:hover {
    color: var(--text);
    border-color: var(--gold-dim);
  }
  .overlay-off .desc {
    margin: 0;
  }
  .overlay-off .error {
    margin: 8px 0 0;
  }
  .overlay-off-actions {
    display: flex;
    gap: 8px;
    margin-top: 10px;
  }
  .overlay-off-actions button {
    flex: 1;
    margin: 0;
    padding: 8px;
  }
  .overlay-off-actions button:not(.primary) {
    flex: 0 0 auto;
    padding: 8px 14px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
  }
  .overlay-off-actions button:not(.primary):hover:not(:disabled) {
    color: var(--text);
    border-color: var(--gold-dim);
  }
  .community-links {
    display: flex;
    gap: 8px;
    margin-top: 10px;
  }
  .community-links button {
    flex: 1 1 0;
    min-width: 0;
    white-space: nowrap;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 7px;
    padding: 8px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
  }
  .community-links svg {
    width: 15px;
    height: 15px;
    flex-shrink: 0;
    fill: currentColor;
  }
  .community-links button:hover {
    color: var(--text);
    border-color: var(--gold-dim);
  }
  .community-links .discord:hover svg {
    color: var(--ui-text,#8b93f8);
  }
  .community-links .support {
    flex-grow: 1.5;
  }
  .community-links .support svg {
    color: var(--ui-bad,#c86a5a);
  }
  .actions .danger:hover {
    color: var(--bad);
    border-color: var(--bad);
  }
  .version {
    margin: 0;
    text-align: center;
    color: var(--muted);
    font-size: 11px;
  }

  /* Tray panel footer */
  .panel-column > .actions {
    margin-top: 2px;
  }

  /* Settings window: an ordinary window beside the game, so it gets the
     frame the game's own option screens have — a title band, a list of
     sections down the left, the page on the right. */
  main.settings-win {
    border-radius: 0;
  }
  .titlebar {
    flex: none;
    display: flex;
    align-items: center;
    gap: 10px;
    height: 40px;
    padding: 0 4px 0 12px;
    border-bottom: 1px solid var(--line-strong);
    background: linear-gradient(var(--ui-surface-2,#1b1f25), var(--ui-surface,#121518));
  }
  .emblem.small {
    width: 22px;
    height: 22px;
  }
  .settings-back {
    flex: none;
    padding: 4px 10px;
    border: 1px solid var(--gold-dim);
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--gold-bright);
    white-space: nowrap;
  }
  .settings-back:hover, .settings-back:focus-visible {
    background: var(--surface-3);
  }
  .crumb {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--muted);
    font-size: 12px;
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
    background: var(--ui-hover,#8a2c27);
    color: var(--ui-text,#fff);
  }
  .wbtn svg {
    width: 14px;
    height: 14px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
  }
  .frame {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  .side {
    flex: none;
    width: 212px;
    display: flex;
    flex-direction: column;
    border-right: 1px solid var(--line-strong);
    background: var(--ui-tint,rgba(0, 0, 0, 0.25));
  }
  .side nav {
    flex: 1;
    overflow-y: auto;
    padding: 4px 0 10px;
  }
  .nav-head,
  .list-head {
    padding: 12px 16px 4px;
    font-family: var(--serif);
    font-weight: 600;
    font-size: 10.5px;
    letter-spacing: 0.14em;
    text-transform: uppercase;
    color: var(--gold-dim);
  }
  .list-head {
    padding-left: 12px;
  }
  .side nav button {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 7px 16px;
    border: 0;
    border-left: 2px solid transparent;
    background: none;
    color: var(--text-2);
    text-align: left;
  }
  .side nav button:hover {
    color: var(--text);
    background: var(--ui-tint,rgba(255, 255, 255, 0.03));
  }
  .side nav button.on {
    color: var(--gold-bright);
    border-left-color: var(--gold);
    background: linear-gradient(90deg, var(--ui-tint,rgba(194, 174, 126, 0.13)), transparent);
  }
  .count {
    margin-left: auto;
    color: var(--muted);
    font-size: 11px;
  }
  .side-status {
    padding: 12px;
    border-top: 1px solid var(--line-strong);
    background: var(--ui-tint,rgba(0, 0, 0, 0.25));
  }
  .side-status .status-text strong {
    font-size: 13px;
  }
  .side-status .primary {
    margin-top: 10px;
    padding: 8px;
    font-size: 11.5px;
  }
  .side-status .notice {
    margin-top: 8px;
    font-size: 11.5px;
  }
  .content {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .page-head {
    flex: none;
    padding: 14px 20px 11px;
    border-bottom: 1px solid var(--line);
  }
  .page-title {
    margin: 0;
    padding: 0;
    border: 0;
    background: none;
    font-size: 16px;
    letter-spacing: 0.08em;
  }
  .page-head p.locked {
    margin-top: 8px;
    padding: 6px 9px;
    border: 1px solid var(--gold-dim);
    color: var(--gold-bright);
  }
  .page-head p {
    margin: 3px 0 0;
    color: var(--muted);
    font-size: 12px;
  }
  .page {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 16px 20px 20px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  /* A page scrolls as a whole; its blocks must not be squeezed to fit. */
  .page > :global(*) {
    flex-shrink: 0;
  }
  .ld-list .presets {
    flex-direction: column;
    gap: 4px;
  }
  .cols {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(290px, 1fr));
    gap: 12px;
    align-items: start;
  }
  /* The Rules page's columns differ in height a lot; a grid row would take
     the tallest one's height and leave a hole under the shorter ones. As
     newspaper columns each one fills on its own: three, two or one wide. */
  .cols.rules-cols {
    display: block;
    columns: 3 290px;
    column-gap: 12px;
  }
  .rules-cols > .col {
    break-inside: avoid;
    margin-bottom: 12px;
  }
  .col,
  .narrow {
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-width: 0;
  }
  .narrow {
    max-width: 640px;
  }
  h2 .h3-note {
    font-family: var(--sans);
    letter-spacing: 0;
    text-transform: none;
  }
  .top-gap {
    margin-top: 10px;
  }

  /* List on the left, the picked entry on the right: Groups and Appearance. */
  .ld {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 264px 1fr;
  }
  .ld-list {
    overflow-y: auto;
    padding-bottom: 12px;
    border-right: 1px solid var(--line-strong);
    background: var(--ui-tint,rgba(0, 0, 0, 0.18));
  }
  .ld-detail {
    min-width: 0;
  }
  .ld-item {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    padding: 8px 12px 8px 4px;
    border: 0;
    border-bottom: 1px solid var(--line);
    border-left: 2px solid transparent;
    background: none;
    color: var(--text-2);
    text-align: left;
  }
  .ld-item:hover {
    background: var(--ui-tint,rgba(255, 255, 255, 0.03));
  }
  .ld-item.on {
    color: var(--gold-bright);
    border-left-color: var(--gold);
    background: linear-gradient(90deg, var(--ui-tint,rgba(194, 174, 126, 0.13)), transparent);
  }
  .ld-item.drag-over {
    box-shadow: inset 0 0 0 1px var(--gold-bright);
  }
  .ld-pick {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    text-align: left;
  }
  .ld-text {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .ld-name,
  .ld-text small {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ld-text small {
    color: var(--muted);
    font-size: 11px;
  }
  .mode-badge {
    flex: none;
    min-width: 54px;
    padding: 1px 5px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    color: var(--text-2);
    font-size: 10.5px;
    text-align: center;
  }
  .ld-item.fixed.exotic {
    background: var(--ui-tint,rgba(0, 200, 150, 0.04));
  }
  .mode-badge.exotic {
    color: var(--ui-bad,#6fe0b8);
    border-color: var(--ui-line-strong,rgba(0, 200, 150, 0.45));
  }
  .ld-item.fixed {
    background: var(--ui-tint,rgba(192, 86, 79, 0.04));
  }
  .grip.lock {
    display: grid;
    place-items: center;
    cursor: default;
  }
  .grip.lock svg {
    stroke-width: 2;
  }
  .hidden-title {
    margin: 4px 0 8px;
    padding: 0;
    border: 0;
    background: none;
    font-family: inherit;
    text-transform: none;
    letter-spacing: 0;
    color: var(--gold-bright);
    font-size: 16px;
  }
  .hidden-row {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 7px 0;
    border-top: 1px solid var(--line);
  }
  .hidden-base {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .hidden-tags {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 5px;
  }
  .hidden-tags b {
    padding: 1px 6px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    color: var(--text-2);
    font-size: 10.5px;
    font-weight: normal;
  }
  .hidden-tags b.cheap {
    color: var(--gold);
    border-color: var(--gold-dim);
  }
  .hidden-tags small {
    color: var(--muted);
    font-size: 10.5px;
  }
  .mode-badge.hide {
    color: var(--bad);
    border-color: var(--ui-line-strong,rgba(192, 86, 79, 0.45));
  }
  .mode-badge.value {
    color: var(--gold);
    border-color: var(--gold-dim);
  }
  .look-item {
    padding-left: 12px;
  }
  .look-sw {
    flex: none;
    display: flex;
    width: 46px;
  }
  .look-sw :global(.swatch) {
    width: 100%;
    padding: 1px 4px;
  }
  .pad {
    margin: 0;
    padding: 10px 12px 0;
  }
  .group-name {
    padding: 7px 9px;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    user-select: text;
  }
  .group-name:focus {
    outline: none;
    border-color: var(--gold-dim);
  }
  .look-jump {
    align-self: flex-start;
  }

  @keyframes pulse {
    50% {
      opacity: 0.35;
    }
  }
  /* The waiting button breathes along its edge instead of throwing a halo. */
  @keyframes glow {
    50% {
      border-color: var(--gold-bright);
    }
  }
  .chat-list { display: flex; flex-direction: column; gap: 6px; margin: 8px 0; }
  .chat-row { display: grid; grid-template-columns: 8rem 1fr auto; gap: 8px; align-items: start; }
  .chat-key { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .chat-key :global(input), .chat-row input[type='text'] { width: 100%; box-sizing: border-box; }
  .font-row { display: flex; align-items: center; gap: 8px; }
  .font-row input[type='range'] { flex: 1; accent-color: var(--gold-bright); }
  .font-row input[type='number'] { width: 4.5rem; }
  .app-version { font-size: 0.6em; font-weight: 400; opacity: 0.7; margin-left: 0.3em; }
</style>
