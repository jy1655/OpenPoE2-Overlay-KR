<script lang="ts">
  import { onMount } from 'svelte'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { Item, Catalog } from '../../bindings/poe2filter/internal/overlay/models'
  import type { ItemGroup, QuickRule } from '../../bindings/poe2filter/internal/filter/models'
  import { t } from './i18n.svelte'
  let { item, group, catalog }: { item?: Item; group?: ItemGroup; catalog?: Catalog | null } = $props()
  let scope = $state('base'), level = $state(1), busy = $state(false), message = $state('')
  let canUndo = $state(false)
  async function refreshUndo() {
    const config = await AppService.GetConfig()
    canUndo = config.item_groups?.find(g => g.id === 'quick-filter')?.can_undo ?? false
  }
  onMount(() => { if (item) refreshUndo().catch(() => {}) })
  const base = $derived(item?.baseType || item?.name || '')
  const uniqueNames = $derived(new Set((catalog?.items ?? []).flatMap(g => g.entries ?? []).filter(e => e.type === base && e.name).map(e => e.name)))
  const exactUnique = $derived(!!item && !item.unidentified && uniqueNames.size === 1 && uniqueNames.has(item.name))
  $effect(() => { level = item?.itemLevel || 1; scope = 'base'; message = '' })
  function current(action: string): QuickRule { return {base, scope, level: scope === 'level' ? level : 0, action} }
  async function edit(rule: QuickRule, undo = false) {
    busy = true
    try {
      await AppService.ChangeQuickRule(rule, undo, t('quick.title'))
      if (item) await refreshUndo()
      message = t('quick.saved')
    } catch (e) { message = t('quick.failed') + ' ' + String(e) }
    finally { busy = false }
  }
</script>
<section class="quick">
  <h3>{item ? item.displayBase || base : t('quick.title')}</h3>
  {#if item}
    <label>{t('quick.scope')}
      <select bind:value={scope}>
        <option value="base">{t('quick.base')}</option>
        {#if item.itemLevel > 0}<option value="level">{t('quick.level')}</option>{/if}
        {#if item.rarity.toLowerCase() === 'unique'}<option value="unique" disabled={!exactUnique}>{t('quick.unique')}</option>{/if}
        {#if item.class === 'Stackable Currency'}<option value="currency">{t('quick.currency')}</option>{/if}
      </select>
    </label>
    {#if item.rarity.toLowerCase() === 'unique' && !exactUnique}<small>{t('quick.shared')}</small>{/if}
    {#if scope === 'level'}<input aria-label={t('quick.level')} type="number" min="1" max="100" bind:value={level} />{/if}
    <div>{#each ['hide','show','default'] as action}
      <button disabled={busy || (scope === 'level' && !(level >= 1 && level <= 100))} onclick={() => edit(current(action))}>{t('quick.' + action)}</button>
    {/each}</div>
  {:else}
    {#each group?.quick_rules ?? [] as r}
      <div><strong>{r.base}</strong> · {t('quick.' + r.action)} · {t('quick.' + r.scope)} {r.level || ''}
        <button disabled={busy} onclick={() => edit({...r, action:'default'})}>{t('quick.remove')}</button>
      </div>
    {:else}<p>{t('quick.empty')}</p>{/each}
  {/if}
  {#if item ? canUndo : group?.can_undo}<button disabled={busy} onclick={() => edit(current('default'),true)}>{t('quick.undo')}</button>{/if}
  {#if message}<p role="status">{message}</p>{/if}
</section>
<style>
  .quick { display:grid; gap:.65rem; padding:.85rem; }
  h3,p {margin:0} button,select,input {margin:.15rem; padding:.3rem .55rem}
</style>
