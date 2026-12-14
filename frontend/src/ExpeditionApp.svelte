<script lang="ts">
  // Price labels laid over the game beside Expedition's Runeshape
  // Combinations panel. The window covers the game's client area and lets
  // clicks through; positions come in the game's physical pixels.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService } from '../bindings/poe2filter/internal/app'
  import type { ExpeditionPrice, ExpeditionView, WellLabel } from '../bindings/poe2filter/internal/app/models'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { money } from './lib/format'

  let view = $state<ExpeditionView | null>(null)
  let dpr = $state(window.devicePixelRatio || 1)
  // Reads up to this one were hidden. Their labels are dropped before the
  // window goes, and must not come back: a hidden window keeps its last frame
  // and would flash them under the next read.
  let cleared = -1

  function accept(next: ExpeditionView) {
    if (next.seq <= cleared || (view && next.seq < view.seq)) return
    view = next
    dpr = window.devicePixelRatio || 1
  }

  function clear(seq: number) {
    cleared = Math.max(cleared, seq)
    if (view && view.seq <= cleared) view = null
  }

  onMount(() => {
    // Only this window is see-through and lets clicks through; the styles
    // are set here, not in global CSS, which every window's page shares.
    for (const el of [document.documentElement, document.body]) {
      el.style.setProperty('background', 'transparent', 'important')
      el.style.overflow = 'hidden'
      el.style.userSelect = 'none'
      el.style.pointerEvents = 'none'
    }
    AppService.GetExpeditionView().then(accept).catch(() => {})
    const off = Events.On('expedition-view', (event) => accept(event.data as ExpeditionView))
    const offClear = Events.On('expedition-clear', (event) => clear(Number(event.data)))
    const offLang = followAppLanguage()
    return () => {
      off()
      offClear()
      offLang()
    }
  })

  // Each label also names what was read (the matched item, or the raw text
  // when none matched), so a misread shows and players can report it.
  const SHOW_READ_NAME = true

  // A reward's worth; with its count unread, the price of one.
  function price(row: ExpeditionPrice) {
    let text = row.pending ? '…' : '?'
    if (row.valueEx && view) {
      const amount = money(row.valueEx, view.divineEx)
      text = row.countKnown ? amount : t('expedition.each', amount)
    }
    if (SHOW_READ_NAME) text += ` · ${row.name && row.countKnown && row.count > 1 ? `${row.count}× ` : ''}${row.display || row.name || row.text}`
    return text
  }

  const messages: Record<string, string> = {
    notFound: 'expedition.notFound',
    wellReveal: 'expedition.wellReveal',
    wellEmpty: 'expedition.wellEmpty',
  }

  // A Well of Souls option's tier as the craft window numbers it, with the
  // tier's range: "T3 · 41–53", "T8" for a fixed value, a span when the
  // item's kind is not known ("T2–T6"), or the Abyss lord of a lord modifier.
  function tier(o: WellLabel) {
    if (!o.found) return '?'
    if (!o.tierHi) return `? · ${t('expedition.wellNoTier')}`
    const range = o.max && o.max !== o.min ? ` · ${o.min}–${o.max}` : ''
    if (o.lord) return `${o.lord}${range}`
    return `${o.tierLo === o.tierHi ? `T${o.tierLo}` : `T${o.tierLo}–T${o.tierHi}`}${range}`
  }
  // Colour by how good the tier is: the best, the top third of the group's
  // tiers, the rest (ofLo is the number of the group's lowest tier).
  function grade(o: WellLabel) {
    if (o.lord) return 'lord'
    if (!o.tierHi) return 'unknown'
    if (o.tierHi === 1) return 'best'
    return o.tierHi <= Math.ceil(o.ofLo / 3) ? 'good' : 'low'
  }
</script>

{#if view}
  <!-- Whose prices these are, when not the current league's: a Standard
       price in exalts reads many times a new league's. -->
  {#if view.league && view.rows?.length}
    {@const first = view.rows[0]}
    <div
      class="label reward basis"
      style:left="{view.panelRight / dpr}px"
      style:top="{Math.max(first.h, first.y - first.h * 0.9) / dpr}px"
    >⚠ {t('league.prices', view.league)}</div>
  {/if}
  {#each view.rows ?? [] as row}
    <div
      class="label reward"
      class:below={row.below}
      class:unknown={!row.valueEx}
      style:left="{view.panelRight / dpr}px"
      style:top="{(row.y + row.h / 2) / dpr}px"
      style:background={row.bg || undefined}
      style:color={row.color || undefined}
      style:border-color={row.border || undefined}
    >{price(row)}</div>
  {/each}
  <!-- One column just right of the options' panel, each label level with
       its option. Sized by one line, so a wrapped option's is not larger:
       the line read is as tall as the game's capitals, and the label's
       capitals are about 0.73 of its font size, so 1.3 lines match them. -->
  {#each view.well ?? [] as option}
    <div
      class="label well {grade(option)}"
      style:left="{(view.panelRight + option.lineH * 0.4) / dpr}px"
      style:top="{(option.y + option.h / 2) / dpr}px"
      style:font-size="{Math.max(12, (option.lineH / dpr) * 1.3)}px"
    >{tier(option)}</div>
  {/each}
  {#if view.wellSpan && view.well?.length}
    {@const last = view.well[view.well.length - 1]}
    <div
      class="label hint"
      style:left="{(view.panelRight + last.lineH * 0.4) / dpr}px"
      style:top="{(last.y + last.h / 2 + last.lineH * 1.6) / dpr}px"
      style:font-size="{Math.max(12, (last.lineH / dpr) * 0.8)}px"
    >{t('expedition.wellSpan')}</div>
  {/if}
  {#if view.message}
    <div class="label message">{t(messages[view.message] ?? 'expedition.error')}</div>
  {/if}
{/if}

<style>
  .label {
    position: fixed;
    transform: translateY(-50%);
    padding: 0.15em 0.6em;
    border: 1px solid color-mix(in srgb, var(--ui-line-strong, #555042) 80%, transparent);
    border-radius: 3px;
    background: color-mix(in srgb, var(--ui-sunk, #111310) 88%, transparent);
    color: var(--ui-gold-bright, #e2d6b8);
    font-weight: 600;
    line-height: 1.35;
    white-space: nowrap;
  }
  .below { opacity: 0.5; }
  /* OCR boxes can include rune icons. Size every reward label from the
     game viewport so a taller box moves the label without enlarging it. */
  .reward { font-size: clamp(12px, 1.15vh, 24px); margin-left: 0.9em; }
  .basis { color: #ffcf6b; border-color: #b8963a; }
  .well.best { color: #f2d46b; border-color: #b8963a; }
  .well.good { color: #cfe7a8; }
  .well.low { color: var(--ui-muted, #9a9484); }
  .well.lord { color: #9fe07a; border-color: #4f8a35; }
  .well.unknown { color: var(--ui-muted, #9a9484); }
  .hint {
    font-weight: 500;
    color: var(--ui-muted, #9a9484);
    white-space: normal;
    max-width: 22em;
  }
  .unknown { color: var(--ui-muted, #9a9484); }
  .message {
    left: 2vw;
    top: 12vh;
    transform: none;
    font-size: 15px;
  }
</style>
