<script lang="ts">
  import { PoBService } from '../../bindings/poe2filter/internal/app'
  import { t } from './i18n.svelte'
  import { compareMods, type ComparisonItem } from './pobItem'

  let { label, item, other, icon }: {
    label: string
    item?: ComparisonItem | null
    other?: ComparisonItem | null
    icon: string
  } = $props()
  let thumbnail = $state('')
  const mods = $derived(item ? compareMods(item, other) : [])
  $effect(() => {
    let current = true
    thumbnail = ''
    if (!icon) return
    const request = PoBService.ItemThumbnail(icon)
    request.then(data => {
      if (current) thumbnail = data
    }).catch(() => {})
    return () => {
      current = false
      request.cancel()
    }
  })
</script>

<article aria-label={label} data-rarity={item?.rarity}>
  <div class="caption">{label}</div>
  {#if item}
    <div class="title">
      <span class="art" aria-hidden="true">
        {#if thumbnail}<img src={thumbnail} alt="" />{:else}<i></i>{/if}
      </span>
      <div class="identity">
        {#if item.displayName || item.name}<strong>{item.displayName || item.name}</strong>{/if}
        <span>{item.displayBase || item.baseType}</span>
      </div>
    </div>
    {#if item.itemLevel > 0}<div class="level">{t('ii.itemLevel')} {item.itemLevel}</div>{/if}
    {#each ['implicit', 'explicit'] as kind}
      {@const lines = mods.filter(mod => mod.kind === kind)}
      {#if lines.length}
        <div class="group">
          <div class="kind">{t('pob.' + kind)}</div>
          {#each lines as line}
            <div class="mod" class:changed={line.changed}>{line.text}</div>
          {/each}
        </div>
      {/if}
    {/each}
  {:else}
    <div class="empty">{t('pob.emptySlot')}</div>
  {/if}
</article>

<style>
  article { --rarity: #c8c8c8; min-width: 0; overflow-wrap: anywhere; padding: 5px 6px; background: var(--ui-sunk,#0c0e0f); border: 1px solid var(--ui-item-line,#454035); }
  article[data-rarity="unique"] { --rarity: #d68d45; }
  article[data-rarity="rare"] { --rarity: #ebe27a; }
  article[data-rarity="magic"] { --rarity: #8f94ff; }
  .caption, .kind, .level { font-size: 10px; color: var(--muted,#aba99c); }
  .title { display: flex; align-items: center; gap: 5px; margin: 3px 0; color: var(--rarity); }
  .identity { min-width: 0; font-family: var(--serif); line-height: 1.25; }
  .identity span, .identity strong { display: block; }
  .art { display: grid; place-items: center; flex: 0 0 30px; height: 32px; background: #101010; }
  .art img { width: 100%; height: 32px; object-fit: contain; }
  .art i { width: 9px; height: 9px; transform: rotate(45deg); border: 1px solid currentColor; background: color-mix(in srgb, var(--rarity) 22%, transparent); }
  .group { margin-top: 4px; padding-top: 3px; border-top: 1px solid var(--ui-item-line,#39352e); }
  .mod { padding-left: 4px; border-left: 2px solid transparent; white-space: pre-line; color: var(--ui-item-property,#a2a9ce); font-size: 11px; line-height: 1.35; }
  .mod.changed { color: var(--ui-gold-bright,#f1d597); border-color: currentColor; }
  .empty { padding: 6px 0; color: var(--muted,#aba99c); }
</style>
