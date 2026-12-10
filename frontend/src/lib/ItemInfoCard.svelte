<script lang="ts">
  // The item info card (Alt+W): each modifier's tier (T1 is the best) and
  // where its roll sits within the tier's range, with the item levels that
  // open better tiers. In the price card's look (OverlayItemCard).
  import { ItemInfoService } from '../../bindings/poe2filter/internal/app'
  import type { Info, Mod } from '../../bindings/poe2filter/internal/iteminfo/models'
  import type { Item } from '../../bindings/poe2filter/internal/overlay/models'
  import { currentLang, t } from './i18n.svelte'

  let { item }: { item: Item } = $props()
  let info = $state<Info | null>(null)
  let failed = $state(false)

  $effect(() => {
    const raw = item.raw
    info = null
    failed = false
    ItemInfoService.ItemInfo().then((value) => { if (item.raw === raw) info = value }).catch(() => { if (item.raw === raw) failed = true })
  })

  const korean = $derived(currentLang() === 'ko')
  const title = $derived(item.displayName || item.name || '')
  const base = $derived(item.displayBase || (korean && info?.baseKo) || item.baseType)
  const itemClass = $derived((korean && info?.classKo) || item.labels?.class || item.class)

  function tag(mod: Mod): string {
    const side = mod.kind === 'prefix' ? 'P' : mod.kind === 'suffix' ? 'S' : mod.kind === 'implicit' ? 'I' : mod.kind === 'rune' ? 'R' : mod.kind === 'enchant' ? 'E' : mod.kind === 'corruption' ? 'C' : 'U'
    return mod.tier ? `${side}${mod.tier}` : side
  }
  function kindLabel(mod: Mod): string {
    const marks = [mod.fractured && t('ii.fractured'), mod.desecrated && t('ii.desecrated'), mod.crafted && t('ii.crafted')].filter(Boolean)
    return [...marks, t('ii.kind.' + mod.kind)].join(' ')
  }
  const text = (mod: Mod) => (korean && mod.textKo) || mod.text
  const name = (mod: Mod) => (korean && mod.nameKo) || mod.name || mod.nameKo || ''
  // Colour by how good the tier is within its family.
  function grade(mod: Mod): string {
    if (!mod.tier) return ''
    if (mod.tier === 1) return 'best'
    if (mod.top) return 'top'
    if (mod.tiers && mod.tier <= Math.ceil(mod.tiers / 3)) return 'good'
    return ''
  }
  const pct = (v: number) => `${Math.round(v)}%`
</script>

<article class="info-card">
  <div class="item-title {item.rarity?.toLowerCase()}">
    {#if title}<strong>{title}</strong>{/if}
    <span>{base}</span>
  </div>
  <div class="item-meta">
    <span>{itemClass}</span>
    {#if item.itemLevel}<span>{t('ii.itemLevel')} <b>{item.itemLevel}</b></span>{/if}
    {#if info && (info.prefixes || info.suffixes)}<span>{t('ii.affixes', info.prefixes, info.suffixes)}</span>{/if}
  </div>
  {#if failed}
    <p class="note">{t('ii.failed')}</p>
  {:else if !info}
    <p class="note">{t('ii.loading')}</p>
  {:else}
    {#if info.thresholds?.length}
      <div class="thresholds" title={t('ii.thresholdHint')}>
        {#each info.thresholds as th (th.level)}<span>{t('ii.threshold', th.level, th.mods)}</span>{/each}
      </div>
    {/if}
    {#if info.guessed}<p class="note">{t('ii.guessed')}</p>{/if}
    <div class="mods">
      {#each info.mods ?? [] as mod, i (i)}
        <div class="mod {grade(mod)}" class:implicit={mod.kind === 'implicit'} class:fractured={mod.fractured} class:desecrated={mod.desecrated} class:crafted={mod.crafted}>
          <b class="tag" class:prefix={mod.kind === 'prefix'} class:suffix={mod.kind === 'suffix'} title={kindLabel(mod)}>{tag(mod)}</b>
          <div class="body">
            <span class="text">{text(mod)}</span>
            <small>
              {#if name(mod)}<span>{name(mod)}</span>{/if}
              {#if mod.tier && mod.tiers}<span class="tier">{t('ii.tierOf', mod.tier, mod.tiers)}</span>{:else if mod.tier}<span class="tier">{t('ii.tier', mod.tier)}</span>{/if}
              {#if mod.nextLevel && item.itemLevel && mod.nextLevel > item.itemLevel}<span class="need">{t('ii.nextNeeds', (mod.tier ?? 1) - 1, mod.nextLevel)}</span>
              {:else if mod.bestTier && mod.tier && mod.bestTier < mod.tier}<span>{t('ii.bestHere', mod.bestTier)}</span>{/if}
            </small>
          </div>
          {#if mod.pct >= 0}
            <div class="roll" title={(mod.rolls ?? []).map((r) => `${r.value} (${r.min}–${r.max})`).join(' · ')}>
              <i style="--p: {mod.pct}%"></i><span>{pct(mod.pct)}</span>
            </div>
          {:else}<div class="roll empty"></div>{/if}
        </div>
      {/each}
      {#if !info.mods?.length}<p class="note">{t('ii.noMods')}</p>{/if}
    </div>
    <p class="legend">{t('ii.legend')}</p>
  {/if}
</article>

<style>
  .info-card { border:1px solid var(--ui-item-line,#4a4030); background:var(--ui-item-bg,rgba(7,8,9,.88)); box-shadow:inset 0 0 32px var(--ui-shadow,#000); }
  .item-title { padding:6px 12px 5px; text-align:center; border-bottom:1px solid var(--ui-item-line,#4a4030); font-family:var(--serif); letter-spacing:.04em; color:var(--ui-item-text,#d7b76d); background:linear-gradient(90deg,transparent,var(--ui-item-bg,rgba(194,151,70,.10)),transparent); }
  .item-title strong,.item-title span { display:block; }
  .item-title strong { font-size:15px; }
  .item-title.unique { color:#d68d45; } .item-title.rare { color:#ebe27a; } .item-title.magic { color:#8f94ff; } .item-title.normal { color:#c8c8c8; }
  .item-meta { display:flex; justify-content:center; gap:10px; flex-wrap:wrap; padding:5px 10px 4px; color:var(--muted); font-size:11px; }
  .item-meta b { color:var(--text); }
  .thresholds { display:flex; justify-content:center; flex-wrap:wrap; gap:4px 10px; padding:3px 10px 5px; color:var(--ui-item-property,#8192b4); font-size:11px; border-bottom:1px solid var(--ui-item-line,#29251e); }
  .mods { padding:3px 8px 4px; }
  .mod { display:grid; grid-template-columns:34px minmax(0,1fr) 64px; gap:6px; align-items:center; padding:3px 2px; border-bottom:1px solid var(--ui-item-line,rgba(255,255,255,.035)); }
  .mod:last-child { border-bottom:0; }
  .tag { color:#9f77b7; font-size:11px; font-weight:bold; text-align:center; }
  .tag.prefix { color:#d0675c; } .tag.suffix { color:#6f9bd6; }
  .body { min-width:0; }
  .text { display:block; color:var(--ui-item-text,#9aa8d2); white-space:pre-line; line-height:1.2; font-size:12px; }
  .implicit .text { color:#7388c2; }
  .fractured .text { color:#c9aa71; } .crafted .text { color:#c6d2f2; }
  .desecrated { background:linear-gradient(90deg,transparent,rgba(52,128,72,.3) 18%,rgba(52,128,72,.3) 82%,transparent); }
  small { display:flex; flex-wrap:wrap; gap:2px 8px; color:var(--muted); font-size:10px; }
  .need { color:var(--ui-item-property,#8192b4); }
  .mod.best { box-shadow:inset 2px 0 0 var(--gold-bright,#e3c16f); background:linear-gradient(90deg,rgba(227,193,111,.14),transparent 70%); }
  .mod.best .tier { color:var(--gold-bright,#e3c16f); font-weight:bold; }
  .mod.top { box-shadow:inset 2px 0 0 var(--gold,#b89650); }
  .mod.top .tier { color:var(--gold,#b89650); }
  .mod.good .tier { color:var(--ui-good,#7fc48f); }
  .roll { position:relative; height:16px; border:1px solid var(--ui-line,#3d3a31); background:var(--ui-sunk,#111313); }
  .roll i { position:absolute; inset:0 auto 0 0; width:var(--p); background:linear-gradient(90deg,rgba(184,150,80,.35),rgba(227,193,111,.65)); }
  .roll span { position:relative; display:block; text-align:center; font-size:10px; line-height:16px; color:var(--text); font-variant-numeric:tabular-nums; }
  .roll.empty { border:0; background:none; }
  .note, .legend { margin:6px 10px; color:var(--muted); font-size:11px; text-align:center; }
  .legend { font-size:10px; }
</style>
