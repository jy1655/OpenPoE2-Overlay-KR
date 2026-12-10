<script lang="ts">
  // Picks the cheat sheets the sheet shortcut steps through, their size,
  // and keeps the player's own text and image sheets (in the data folder).
  // The picks and the size are overlay settings: the parent saves them.
  import { onMount } from 'svelte'
  import { CheatSheetService } from '../../bindings/poe2filter/internal/app'
  import type { CheatSheet, Settings } from '../../bindings/poe2filter/internal/overlay/models'
  import { t } from './i18n.svelte'
  import { builtinSheets } from './cheatSheets'

  let { settings = $bindable(), save }: { settings: Settings; save: () => void } = $props()

  let own = $state<CheatSheet[]>([])
  let error = $state('')
  let editing = $state<{ id: string; name: string; text: string } | null>(null)
  let imageName = $state('')

  const clean = (e: unknown) => String(e).replace(/^RuntimeError:\s*/i, '')
  function reload() {
    CheatSheetService.CheatSheets().then((list) => (own = list ?? [])).catch((e) => (error = clean(e)))
  }
  onMount(reload)

  const picked = $derived(settings.sheet_ids ?? [])
  const all = $derived([
    ...builtinSheets.map((id) => ({ id, name: t('sheet.builtin.' + id.slice('builtin:'.length)), own: null as CheatSheet | null })),
    ...own.map((c) => ({ id: c.id, name: c.name, own: c })),
  ])

  function toggle(id: string) {
    const list = settings.sheet_ids ?? []
    settings.sheet_ids = list.includes(id) ? list.filter((x) => x !== id) : [...list, id]
    save()
  }
  function move(id: string, by: number) {
    const list = [...(settings.sheet_ids ?? [])]
    const i = list.indexOf(id), j = i + by
    if (i < 0 || j < 0 || j >= list.length) return
    ;[list[i], list[j]] = [list[j], list[i]]
    settings.sheet_ids = list
    save()
  }
  async function saveText() {
    if (!editing) return
    error = ''
    try {
      const c = await CheatSheetService.SaveCheatSheetText(editing.id, editing.name, editing.text)
      if (!editing.id && !(settings.sheet_ids ?? []).includes(c.id)) {
        settings.sheet_ids = [...(settings.sheet_ids ?? []), c.id]
        save()
      }
      editing = null
      reload()
    } catch (e) { error = clean(e) }
  }
  async function addImage() {
    error = ''
    try {
      const c = await CheatSheetService.AddCheatSheetImage(imageName)
      if (c?.id) {
        settings.sheet_ids = [...(settings.sheet_ids ?? []), c.id]
        save()
        imageName = ''
        reload()
      }
    } catch (e) { error = clean(e) }
  }
  async function remove(id: string) {
    error = ''
    try {
      await CheatSheetService.DeleteCheatSheet(id)
      // The app took it out of the picks too; keep this page in step.
      settings.sheet_ids = (settings.sheet_ids ?? []).filter((x) => x !== id)
      reload()
    } catch (e) { error = clean(e) }
  }
</script>

<h2>{t('sheet.title')}</h2>
<p class="desc">{t('sheet.desc', settings.sheet_hotkey || '—')}</p>
{#if error}<p class="desc err" role="alert">{error}</p>{/if}
<label class="field"><span>{t('sheet.scale')}</span>
  <input type="range" min="50" max="200" step="10" bind:value={settings.sheet_scale} onchange={save} />
  <b class="num">{settings.sheet_scale ?? 100}%</b>
</label>
<ul class="sheets">
  {#each all as s (s.id)}
    {@const at = picked.indexOf(s.id)}
    <li class:on={at >= 0}>
      <label><input type="checkbox" checked={at >= 0} onchange={() => toggle(s.id)} />
        {#if at >= 0}<b class="num">{at + 1}</b>{/if}
        <span>{s.name}</span>
        <small>{s.own ? t(s.own.kind === 'image' ? 'sheet.kind.image' : 'sheet.kind.text') : t('sheet.kind.builtin')}</small>
      </label>
      <span class="actions">
        {#if at >= 0}
          <button type="button" class="icon" title={t('sheet.up')} aria-label={t('sheet.up')} disabled={at === 0} onclick={() => move(s.id, -1)}>↑</button>
          <button type="button" class="icon" title={t('sheet.down')} aria-label={t('sheet.down')} disabled={at === picked.length - 1} onclick={() => move(s.id, 1)}>↓</button>
          <button type="button" title={t('sheet.showHint')} onclick={() => CheatSheetService.ShowCheatSheet(at)}>{t('sheet.show')}</button>
        {/if}
        {#if s.own?.kind === 'text'}
          <button type="button" onclick={() => s.own && (editing = { id: s.own.id, name: s.own.name, text: s.own.text ?? '' })}>{t('sheet.edit')}</button>
        {/if}
        {#if s.own}<button type="button" class="icon" title={t('sheet.delete')} aria-label={t('sheet.delete')} onclick={() => remove(s.id)}>×</button>{/if}
      </span>
    </li>
  {/each}
</ul>
<div class="presets">
  <button type="button" onclick={() => CheatSheetService.ShowCheatSheet(-1)}>{t('sheet.hide')}</button>
  <button type="button" onclick={() => (editing = { id: '', name: '', text: '' })}>{t('sheet.addText')}</button>
  <input placeholder={t('sheet.imageName')} aria-label={t('sheet.imageName')} maxlength="60" bind:value={imageName} />
  <button type="button" onclick={addImage}>{t('sheet.addImage')}</button>
</div>
{#if editing}
  <div class="editor">
    <input placeholder={t('sheet.name')} aria-label={t('sheet.name')} maxlength="60" bind:value={editing.name} />
    <textarea rows="8" maxlength="8000" aria-label={t('sheet.text')} placeholder={t('sheet.textPlaceholder')} bind:value={editing.text}></textarea>
    <div class="presets">
      <button type="button" onclick={saveText}>{t('sheet.save')}</button>
      <button type="button" onclick={() => (editing = null)}>{t('sheet.cancel')}</button>
    </div>
  </div>
{/if}
<p class="desc hint">{t('sheet.hint')}</p>

<style>
  .sheets { margin:6px 0; padding:0; list-style:none; display:grid; gap:4px; }
  .sheets li { display:flex; align-items:center; justify-content:space-between; gap:8px; padding:4px 6px; border:1px solid var(--line); border-radius:4px; }
  .sheets li:not(.on) { opacity:.75; }
  .sheets label { display:flex; align-items:center; gap:6px; min-width:0; }
  .sheets small { color:var(--text-2); font-size:11px; }
  .actions { display:flex; gap:4px; flex-wrap:wrap; justify-content:flex-end; }
  .icon { min-width:28px; }
  .presets { display:flex; flex-wrap:wrap; gap:6px; align-items:center; }
  .presets input { flex:1; min-width:120px; }
  .editor { display:grid; gap:6px; margin-top:8px; }
  textarea { width:100%; box-sizing:border-box; font:inherit; }
  .err { color:var(--ui-bad,#d54a45); }
</style>
