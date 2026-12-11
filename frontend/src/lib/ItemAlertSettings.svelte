<script lang="ts">
  // The item alert rules (Poe-Lurker's idea): "boots with 80 Life and 60
  // total elemental resistance". Checked on every item the price check or
  // the item info shortcut reads; a match shows a badge on the card and
  // plays the rule's sound. Saved on their own, not with the overlay
  // settings.
  import { onMount } from 'svelte'
  import { AppService, ItemInfoService } from '../../bindings/poe2filter/internal/app'
  import type { AlertRule } from '../../bindings/poe2filter/internal/overlay/models'
  import Toggle from './Toggle.svelte'
  import { t } from './i18n.svelte'

  // English item classes as the game copies them; labels come from the locale.
  const classes = ['Boots', 'Gloves', 'Helmets', 'Body Armours', 'Tower Shields', 'Targes', 'Crest Shields', 'Bucklers', 'Foci', 'Quivers', 'Belts', 'Rings', 'Amulets',
    'Bows', 'Crossbows', 'Wands', 'Staves', 'Sceptres', 'Quarterstaves', 'One Hand Maces', 'Two Hand Maces', 'One Hand Swords', 'Two Hand Swords', 'Daggers', 'Spears', 'Traps', 'Talismans', 'Jewels']
  const maxConditions = 6

  let rules = $state<AlertRule[]>([])
  let stats = $state<string[]>([])
  let presets = $state<AlertRule[]>([])
  let soundIds = $state<string[]>([])
  let saveState = $state<'' | 'saving' | 'saved' | 'error'>('')
  let error = $state('')
  let timer: ReturnType<typeof setTimeout> | undefined

  onMount(() => {
    ItemInfoService.GetItemAlerts().then((list) => (rules = list ?? [])).catch((e) => (error = clean(e)))
    ItemInfoService.ItemAlertStats().then((list) => (stats = list ?? [])).catch(() => {})
    ItemInfoService.ItemAlertPresets().then((list) => (presets = list ?? [])).catch(() => {})
    AppService.StyleOptions().then((o) => (soundIds = o.sounds ?? [])).catch(() => {})
    return () => clearTimeout(timer)
  })

  const clean = (e: unknown) => String(e).replace(/^RuntimeError:\s*/i, '')

  function queueSave() {
    clearTimeout(timer)
    saveState = 'saving'
    timer = setTimeout(save, 400)
  }
  async function save() {
    try {
      const kept = await ItemInfoService.SaveItemAlerts($state.snapshot(rules) as AlertRule[])
      // Keep the rows being edited; take the ids the app gave new rules.
      kept?.forEach((r, i) => { if (rules[i] && !rules[i].id) rules[i].id = r.id })
      saveState = 'saved'
      error = ''
    } catch (e) {
      saveState = 'error'
      error = clean(e)
    }
  }

  function addRule(from?: AlertRule) {
    const rule: AlertRule = from
      ? { ...from, id: '', name: t('alert.preset.' + from.id), classes: [...(from.classes ?? [])], conditions: (from.conditions ?? []).map((c) => ({ ...c })) }
      : { id: '', name: t('alert.newName'), enabled: true, classes: [], conditions: [{ stat: 'life', min: 50 }], sound: '' }
    rules = [...rules, rule]
    queueSave()
  }
  function removeRule(i: number) {
    rules = rules.filter((_, j) => j !== i)
    queueSave()
  }
  function addCondition(rule: AlertRule) {
    if ((rule.conditions ?? []).length >= maxConditions) return
    rule.conditions = [...(rule.conditions ?? []), { stat: stats.find((s) => !rule.conditions?.some((c) => c.stat === s)) ?? 'life', min: 0 }]
    queueSave()
  }
  function removeCondition(rule: AlertRule, i: number) {
    rule.conditions = (rule.conditions ?? []).filter((_, j) => j !== i)
    queueSave()
  }
  function toggleClass(rule: AlertRule, c: string) {
    const list = rule.classes ?? []
    rule.classes = list.includes(c) ? list.filter((x) => x !== c) : [...list, c]
    queueSave()
  }
</script>

<div class="alerts">
  <div class="card-title">
    <h2>{t('alert.title')}</h2>
    <span class="aside save {saveState}">{saveState === 'saving' ? t('save.saving') : saveState === 'saved' ? t('save.saved') : ''}</span>
  </div>
  <p class="desc">{t('alert.desc')}</p>
  {#if error}<p class="desc err" role="alert">{error}</p>{/if}

  {#each rules as rule, i (i)}
    <div class="rule" class:off={!rule.enabled}>
      <div class="rule-head">
        <input class="name" aria-label={t('alert.name')} maxlength="60" bind:value={rule.name} onchange={queueSave} />
        <Toggle bind:checked={rule.enabled} label={t('alert.enabled')} onchange={queueSave} />
        <button type="button" class="icon" title={t('alert.remove')} aria-label={t('alert.remove')} onclick={() => removeRule(i)}>×</button>
      </div>
      <details>
        <summary>{(rule.classes ?? []).length ? (rule.classes ?? []).map((c) => t('alert.class.' + c)).join(', ') : t('alert.anyClass')}</summary>
        <div class="classes">
          {#each classes as c (c)}
            <label><input type="checkbox" checked={(rule.classes ?? []).includes(c)} onchange={() => toggleClass(rule, c)} /> {t('alert.class.' + c)}</label>
          {/each}
        </div>
      </details>
      {#each rule.conditions ?? [] as cond, j (j)}
        <div class="cond">
          <select aria-label={t('alert.stat')} bind:value={cond.stat} onchange={queueSave}>
            {#each stats as s (s)}<option value={s}>{t('alert.stat.' + s)}</option>{/each}
          </select>
          <span>≥</span>
          <input type="number" step="any" aria-label={t('alert.min')} bind:value={cond.min} onchange={queueSave} />
          <button type="button" class="icon" title={t('alert.removeCondition')} aria-label={t('alert.removeCondition')} onclick={() => removeCondition(rule, j)}>−</button>
        </div>
      {/each}
      <div class="rule-foot">
        <button type="button" disabled={(rule.conditions ?? []).length >= maxConditions} onclick={() => addCondition(rule)}>{t('alert.addCondition')}</button>
        <label class="sound"><span>{t('alert.sound')}</span>
          <select bind:value={rule.sound} onchange={queueSave}>
            <option value="">{t('alert.soundNone')}</option>
            {#each soundIds as id (id)}<option value={id}>{id}</option>{/each}
          </select>
        </label>
        <button type="button" class="icon" title={t('alert.preview')} aria-label={t('alert.preview')} disabled={!rule.sound}
          onclick={() => rule.sound && AppService.PreviewGameSound(rule.sound, 0).catch(() => {})}>▶</button>
      </div>
    </div>
  {/each}

  <div class="presets">
    <button type="button" onclick={() => addRule()}>{t('alert.add')}</button>
    {#each presets as p (p.id)}<button type="button" onclick={() => addRule(p)}>{t('alert.preset.' + p.id)}</button>{/each}
  </div>
  <p class="desc hint">{t('alert.hint')}</p>
</div>

<style>
  .alerts { display:grid; gap:8px; }
  .rule { display:grid; gap:6px; padding:8px 10px; border:1px solid var(--line); border-radius:4px; }
  .rule.off { opacity:.6; }
  .rule-head, .cond, .rule-foot { display:flex; align-items:center; gap:8px; }
  .rule-head .name { flex:1; min-width:0; }
  .rule-head :global(.row) { width:auto; padding:0; }
  .cond select { flex:1; min-width:0; }
  .cond input { width:90px; }
  .rule-foot { flex-wrap:wrap; }
  .sound { display:flex; align-items:center; gap:6px; margin-left:auto; }
  .classes { display:grid; grid-template-columns:repeat(auto-fill,minmax(110px,1fr)); gap:4px 10px; padding:6px 0; font-size:12px; }
  .classes label { display:flex; align-items:center; gap:5px; }
  summary { cursor:pointer; color:var(--text-2); font-size:12px; }
  .icon { min-width:28px; }
  .err { color:var(--ui-bad,#d54a45); }
  .presets { display:flex; flex-wrap:wrap; gap:6px; }
</style>
