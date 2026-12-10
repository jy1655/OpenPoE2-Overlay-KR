<script lang="ts">
  // A character's own campaign record: the lasting rewards done, a memo per
  // area and the time spent in each act (the speedrun's clock). The
  // character is the one the game's log names, or a profile added by hand.
  // Everything stays on this PC (data\campaign_progress.json).
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { SpeedrunService, CampaignService } from '../../bindings/poe2filter/internal/app'
  import type { CampaignProgressView, SpeedrunRunView } from '../../bindings/poe2filter/internal/app/models'
  import type { Guide } from '../../bindings/poe2filter/internal/campaign/models'
  import { t } from './i18n.svelte'
  import { areaLang, areaName, say } from './campaign'
  import { actTotal, liveClocks, runClock } from './speedrun'

  let { guide, actId = '', areaId = '' }: { guide: Guide | null; actId?: string; areaId?: string } = $props()

  let view = $state<CampaignProgressView | null>(null)
  let runs = $state<SpeedrunRunView[]>([])
  let runsAt = $state(Date.now())
  let now = $state(Date.now())
  let actPicked = $state<string | null>(null)
  let newName = $state('')
  let error = $state('')
  let confirmRemove = $state(false)
  // Memos being typed, by area, until saved.
  let drafts = $state<Record<string, string>>({})
  const memoTimers: Record<string, ReturnType<typeof setTimeout>> = {}

  const done = $derived(new Set(view?.doneKeys ?? []))
  const rewardsByArea = $derived.by(() => {
    const m: Record<string, { key: string; note: number }[]> = {}
    for (const r of view?.rewards ?? []) (m[r.area] ??= []).push({ key: r.key, note: r.note })
    return m
  })
  const actShown = $derived(guide?.acts?.find((a) => a.id === (actPicked ?? actId)) ?? guide?.acts?.[0] ?? null)
  const actCounts = $derived.by(() => {
    const m: Record<string, { done: number; total: number }> = {}
    for (const r of view?.rewards ?? []) {
      const c = (m[r.act] ??= { done: 0, total: 0 })
      c.total++
      if (done.has(r.key)) c.done++
    }
    return m
  })
  // The character's latest run of the speedrun, for the act times.
  const run = $derived(view?.character ? (runs.find((r) => r.char === view?.character) ?? null) : null)

  async function load() {
    try {
      view = await CampaignService.GetCampaignProgress()
    } catch (e) {
      error = String(e)
    }
  }
  async function loadRuns() {
    try {
      runs = (await SpeedrunService.GetSpeedrunRuns()) ?? []
      runsAt = Date.now()
    } catch {}
  }

  onMount(() => {
    load()
    loadRuns()
    const off = Events.On('campaign-progress', (event) => (view = event.data as CampaignProgressView))
    // The log's character can change with the area (a new character, back
    // to the character selection).
    const offStatus = Events.On('campaign-status', () => load())
    const tick = setInterval(() => (now = Date.now()), 1000)
    const poll = setInterval(loadRuns, 15000)
    return () => {
      off()
      offStatus()
      clearInterval(tick)
      clearInterval(poll)
      for (const id of Object.keys(memoTimers)) {
        clearTimeout(memoTimers[id])
        saveMemo(id)
      }
    }
  })

  async function act(f: () => Promise<CampaignProgressView | void>) {
    error = ''
    try {
      const v = await f()
      if (v) view = v
    } catch (e) {
      error = String(e)
    }
  }

  function toggle(key: string) {
    if (!view?.character) return
    const name = view.character
    const on = !done.has(key)
    view = { ...view, doneKeys: on ? [...(view.doneKeys ?? []), key] : (view.doneKeys ?? []).filter((k) => k !== key) }
    act(() => CampaignService.SetCampaignRewardDone(name, key, on))
  }

  function memoOf(area: string): string {
    return drafts[area] ?? view?.memos?.[area] ?? ''
  }
  function typeMemo(area: string, text: string) {
    drafts[area] = text
    clearTimeout(memoTimers[area])
    memoTimers[area] = setTimeout(() => saveMemo(area), 800)
  }
  function saveMemo(area: string) {
    delete memoTimers[area]
    const text = drafts[area]
    const name = view?.character
    if (text === undefined || !name) return
    CampaignService.SetCampaignMemo(name, area, text)
      .then(() => {
        if (drafts[area] === text) delete drafts[area]
      })
      .catch((e) => (error = String(e)))
  }

  function pick(name: string) {
    confirmRemove = false
    drafts = {}
    act(() => CampaignService.SelectCampaignCharacter(name))
  }
  function add() {
    const name = newName.trim()
    if (!name) return
    act(async () => {
      const v = await CampaignService.AddCampaignCharacter(name)
      newName = ''
      return v
    })
  }
  function remove() {
    const name = view?.character
    if (!name) return
    if (!confirmRemove) {
      confirmRemove = true
      return
    }
    confirmRemove = false
    act(() => CampaignService.RemoveCampaignCharacter(name))
  }

  function actTime(actKey: string): string {
    const a = run?.acts?.find((x) => x.act === actKey)
    if (!a) return ''
    let secs = actTotal(a)
    if (run?.live && run.act === actKey) secs += Math.max(0, (now - runsAt) / 1000)
    return runClock(secs)
  }
</script>

<div class="card">
  <div class="row">
    <label class="who">
      <span>{t('cp.character')}</span>
      <select value={view?.following ? '' : (view?.character ?? '')} onchange={(e) => pick((e.target as HTMLSelectElement).value)}>
        <option value="">{view?.logChar ? t('cp.followLogNamed', view.logChar) : t('cp.followLog')}</option>
        {#each view?.characters ?? [] as c (c.name)}
          <option value={c.name}>{c.name}{c.manual ? ` (${t('cp.manualTag')})` : ''} · {c.done}/{view?.total ?? 0}</option>
        {/each}
      </select>
    </label>
    {#if view?.character && !view.following}
      <button class="small" onclick={remove}>{confirmRemove ? t('cp.removeConfirm') : t('cp.remove')}</button>
    {/if}
  </div>
  <div class="row">
    <input maxlength="40" placeholder={t('cp.newPlaceholder')} bind:value={newName} onkeydown={(e) => e.key === 'Enter' && add()} />
    <button class="small" disabled={!newName.trim()} onclick={add}>{t('cp.add')}</button>
  </div>
  {#if !view?.character}
    <p class="muted small">{t('cp.noCharacter')}</p>
  {:else}
    <div class="progress">
      <div class="bar"><span style="width: {view.percent}%"></span></div>
      <span class="num">{t('cp.progress', view.done, view.total, view.percent)}</span>
    </div>
    {#if run}
      <p class="muted small">
        {t('cp.runTime', runClock(liveClocks(run, runsAt, now).loadless))}
        {#if run.done}· {t('cp.runDone')}{/if}
      </p>
    {:else}
      <p class="muted small">{t('cp.noRun')}</p>
    {/if}
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
</div>

{#if guide && view?.character}
  <div class="act-picker">
    {#each guide.acts ?? [] as a (a.id)}
      <button class:on={actShown?.id === a.id} onclick={() => (actPicked = a.id)}>
        {say(a)}
        {#if actCounts[a.id]}<span class="count num">{actCounts[a.id].done}/{actCounts[a.id].total}</span>{/if}
        {#if actTime(a.id)}<span class="count num">{actTime(a.id)}</span>{/if}
      </button>
    {/each}
  </div>
  {#each actShown?.areas ?? [] as area (area.id)}
    {@const rewards = rewardsByArea[area.id] ?? []}
    <div class="card area" class:here={areaId === area.id}>
      <h3><span lang={areaLang(area)}>{areaName(area)}</span>{#if areaId === area.id}<span class="here-tag">{t('campaign.here')}</span>{/if}</h3>
      {#each rewards as r (r.key)}
        <label class="reward" class:done={done.has(r.key)}>
          <input type="checkbox" checked={done.has(r.key)} onchange={() => toggle(r.key)} />
          <span>{say(area.notes?.[r.note] ?? { en: '', tr: '' })}</span>
        </label>
      {/each}
      <textarea
        rows="1"
        maxlength="1000"
        placeholder={t('cp.memo')}
        value={memoOf(area.id)}
        oninput={(e) => typeMemo(area.id, (e.target as HTMLTextAreaElement).value)}
        onblur={() => {
          clearTimeout(memoTimers[area.id])
          saveMemo(area.id)
        }}
      ></textarea>
    </div>
  {/each}
{/if}

<style>
  .card {
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface);
    padding: 10px 14px;
    margin-bottom: 8px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 8px;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 8px;
    flex: 1;
  }
  .who span {
    flex: none;
    font-weight: 500;
  }
  select,
  input:not([type='checkbox']),
  textarea {
    flex: 1;
    min-width: 0;
    padding: 5px 8px;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    color: var(--text);
    font: inherit;
    user-select: text;
  }
  textarea {
    display: block;
    width: 100%;
    margin-top: 6px;
    resize: vertical;
    font-size: 12px;
  }
  button {
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text);
    padding: 5px 10px;
  }
  button:disabled {
    opacity: 0.55;
  }
  .progress {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 4px 0 6px;
  }
  .bar {
    flex: 1;
    height: 6px;
    border-radius: 3px;
    background: var(--sunk);
    overflow: hidden;
  }
  .bar span {
    display: block;
    height: 100%;
    background: var(--gold);
  }
  .muted {
    color: var(--muted);
  }
  .small {
    font-size: 12px;
  }
  p {
    margin: 4px 0;
  }
  .error {
    color: var(--bad);
    font-size: 12px;
  }
  .act-picker {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 4px 0 10px;
  }
  .act-picker button.on {
    border-color: var(--gold);
    color: var(--gold-bright);
  }
  .count {
    margin-left: 6px;
    color: var(--muted);
    font-size: 11px;
  }
  .area.here {
    border-color: var(--gold);
  }
  h3 {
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
  .reward {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 2px 0;
    line-height: 1.5;
    color: var(--gold-bright);
    font-weight: 600;
    cursor: pointer;
  }
  .reward input {
    margin-top: 4px;
  }
  .reward.done span {
    color: var(--muted);
    font-weight: 400;
    text-decoration: line-through;
  }
</style>
