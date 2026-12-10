<script lang="ts">
  // Squarified map of traded value; the layout comes from the Go side, this
  // only draws it, colours each tile by its change and explains it on hover.
  import { t } from './i18n.svelte'
  import {
    changeColour, inDivine, itemName, mapHeight, mapWidth, num, pct,
    type MarketItem, type MarketRow, type MarketTile, type Scheme,
  } from './economyMarket'

  let {
    tiles, rows, items, divine, scheme, metric, window: span, selected = -1, onselect,
  }: {
    tiles: MarketTile[]
    rows: MarketRow[]
    items: MarketItem[]
    divine: number
    scheme: Scheme
    metric: string
    window: number
    selected?: number
    onselect?: (index: number) => void
  } = $props()

  const byIndex = $derived(new Map(rows.map(r => [r.index, r])))
  let hover = $state<{ index: number; x: number; y: number } | null>(null)
  let box = $state<HTMLDivElement>()

  function move(e: PointerEvent, index: number) {
    const r = box?.getBoundingClientRect()
    if (r) hover = { index, x: e.clientX - r.left, y: e.clientY - r.top }
  }
  function fontSize(w: number, h: number) {
    return Math.max(10, Math.min(22, Math.sqrt(w * h) / 7))
  }
  const tip = $derived(hover ? byIndex.get(hover.index) : undefined)
</script>

<div class="map" bind:this={box} onpointerleave={() => (hover = null)} role="group" aria-label={t('economy.map')}>
  <svg viewBox="0 0 {mapWidth} {mapHeight}" preserveAspectRatio="none">
    {#each tiles as tile (tile.index)}
      {@const row = byIndex.get(tile.index)}
      {@const r = tile.rect}
      {@const item = items[tile.index]}
      {@const fs = fontSize(r.w, r.h)}
      <g
        role="button"
        tabindex="0"
        aria-label={itemName(item) + ' · ' + pct(row?.strength)}
        class:on={selected === tile.index}
        onpointermove={e => move(e, tile.index)}
        onclick={() => onselect?.(tile.index)}
        onkeydown={e => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), onselect?.(tile.index))}
      >
        <rect x={r.x + 1} y={r.y + 1} width={Math.max(r.w - 2, 0)} height={Math.max(r.h - 2, 0)} fill={changeColour(row?.strength, scheme)} />
        {#if r.w > 70 && r.h > 34}
          <text x={r.x + 8} y={r.y + 6 + fs} font-size={fs}>{itemName(item)}</text>
          <text x={r.x + 8} y={r.y + 10 + fs * 2} font-size={fs * 0.8} class="sub">{pct(row?.strength)}</text>
        {/if}
      </g>
    {/each}
  </svg>
  {#if hover && tip}
    {@const item = items[hover.index]}
    <div class="tip" style:left="{Math.min(hover.x + 14, (box?.clientWidth ?? 0) - 230)}px" style:top="{hover.y + 14}px">
      <strong>{itemName(item)}</strong>
      <span>{t('economy.price')} {num(tip.price)} ex{#if divine > 0 && tip.price >= divine} · {num(inDivine(tip.price, divine))} div{/if}</span>
      <span>{t('economy.traded')} {divine > 0 ? num(inDivine(tip.traded, divine)) + ' div' : num(tip.traded) + ' ex'} · {t('economy.quantity')} {num(tip.quantity)}</span>
      <span>{t('economy.h24')} {pct(tip.day)} · {t('economy.h72')} {pct(tip.three)}</span>
      <small>{metric === 'quantity' ? t('economy.sizeQuantity') : t('economy.sizeValue')} · {t('economy.colourBy', span === 3 ? t('economy.h72') : t('economy.h24'))}</small>
    </div>
  {/if}
</div>

<style>
  .map {position:relative;width:100%;aspect-ratio:1000/560;min-height:200px}
  svg {display:block;width:100%;height:100%}
  g {cursor:pointer;outline:none}
  rect {stroke:var(--surface);stroke-width:1}
  g:hover rect,g:focus-visible rect {stroke:var(--gold-bright);stroke-width:3}
  g.on rect {stroke:var(--gold-bright);stroke-width:4}
  text {fill:#f2ede4;pointer-events:none;font-weight:600}
  text.sub {fill:#d9d2c4;font-weight:400;font-variant-numeric:tabular-nums}
  .tip {position:absolute;z-index:3;display:grid;gap:2px;width:220px;padding:8px 10px;pointer-events:none;
    background:var(--surface-3);border:1px solid var(--line-strong);border-radius:var(--radius-sm);font-size:12px;
    box-shadow:0 4px 14px rgb(0 0 0 / .4);font-variant-numeric:tabular-nums}
  .tip strong {color:var(--gold-bright)}
  .tip small {color:var(--text-2);font-size:11px}
</style>
