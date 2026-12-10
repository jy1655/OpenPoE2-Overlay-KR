<script lang="ts">
  // Buyers' trade whispers over the game, newest on top. The window is only
  // as tall as the cards shown (trade_whisper_service.go) and never takes
  // the focus; every button sends one chat line, and only when clicked.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService, TradeService } from '../bindings/poe2filter/internal/app'
  import type { TradeWhisperCard } from '../bindings/poe2filter/internal/app/models'
  import { currencyInfo } from './lib/currencies.svelte'
  import { clock } from './lib/format'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'

  // Keep in step with tradeWhisperMaxShown in trade_whisper_service.go.
  const MAX_SHOWN = 4

  let sides = $state<Record<string, number | undefined>>({})
  let cards = $state<TradeWhisperCard[]>([])
  let status = $state<Record<number, string>>({})
  const shown = $derived(cards.slice(0, MAX_SHOWN))
  const hidden = $derived(Math.max(0, cards.length - MAX_SHOWN))

  onMount(() => {
    for (const el of [document.documentElement, document.body]) {
      el.style.setProperty('background', 'transparent', 'important')
      el.style.overflow = 'hidden'
      el.style.userSelect = 'none'
    }
    AppService.GetOverlaySettings().then(s => sides = s.trade_whispers.tab_sides ?? {}).catch(() => {})
    TradeService.GetTradeWhispers().then((list) => (cards = list ?? [])).catch(() => {})
    const off = Events.On('trade-whispers', (event) => (cards = (event.data as TradeWhisperCard[] | null) ?? []))
    const offLang = followAppLanguage()
    return () => {
      off()
      offLang()
    }
  })

  const actions = ['invite', 'trade', 'hideout', 'sold', 'wait', 'kick'] as const

  async function act(card: TradeWhisperCard, action: string) {
    try {
      await TradeService.TradeWhisperAction(card.id, action)
      if (action.startsWith('grid-')) {
        sides = {...sides, [card.whisper.tab]: action === 'grid-quad' ? 24 : action === 'grid-normal' ? 12 : 0}
      } else if (action !== 'close' && action !== 'highlight') flash(card.id, card.sample ? t('tw.sampleSent') : t('tw.sent'))
    } catch (e) {
      flash(card.id, String(e).replace(/^RuntimeError:\s*/i, ''))
    }
  }

  function flash(id: number, text: string) {
    status = { ...status, [id]: text }
    setTimeout(() => {
      if (status[id] === text) {
        const { [id]: _, ...rest } = status
        status = rest
      }
    }, 2500)
  }

  function amount(n: number): string {
    return Number.isInteger(n) ? String(n) : n.toFixed(2).replace(/0+$/, '').replace(/\.$/, '')
  }

  function value(v: number): string {
    return v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)
  }
</script>

<div class="stack">
  {#each shown as card, i (card.id)}
    {@const w = card.whisper}
    {@const coin = w.hasPrice ? currencyInfo(w.currency) : undefined}
    <article class="card" class:sample={card.sample}>
      <header>
        <span class="buyer" title={card.buyer}>{card.buyer}</span>
        {#if card.sample}<span class="tag">{t('tw.sample')}</span>{/if}
        <span class="time">{clock(Date.parse(card.at))}</span>
        {#if i === shown.length - 1 && hidden > 0}<span class="more">+{hidden}</span>{/if}
        <button type="button" class="close" title={t('tw.close')} aria-label={t('tw.close')} onclick={() => act(card, 'close')}>✕</button>
      </header>
      <div class="item" title={w.item}>{w.item}</div>
      <div class="line">
        {#if w.hasPrice}
          <span class="price">
            {amount(w.amount)}
            {#if coin?.image}<img src={coin.image} alt="" />{/if}
            <span class="cur">{card.currencyName || coin?.text || w.currency}</span>
          </span>
          {#if card.value > 0 && !(card.unit === 'ex' && w.currency === 'exalted') && !(card.unit === 'div' && w.currency === 'divine') && !(card.unit === 'chaos' && w.currency === 'chaos')}
            <span class="worth">≈ {value(card.value)} {card.unit}</span>
          {/if}
        {:else}
          <span class="price">{t('tw.noPrice')}</span>
        {/if}
        <span class="league" title={w.league}>{w.league}</span>
      </div>
      <div class="line where">
        {#if w.hasPosition}
          <span class="tab" title={w.tab}>{t('tw.tab', w.tab)}</span>
          <span>{t('tw.position', w.x, w.y)}</span>
          <button onclick={() => act(card, 'highlight')}>{t('selling.locate')}</button>
          <select aria-label={t('selling.grid')} value={sides[w.tab] || 0}
            onchange={(e) => act(card, e.currentTarget.value === '24' ? 'grid-quad' : e.currentTarget.value === '12' ? 'grid-normal' : 'grid-auto')}>
            <option value="0">{t('selling.detect')}</option><option value="12">12×12</option><option value="24">24×24</option>
          </select>
        {/if}
        {#if status[card.id]}<span class="status">{status[card.id]}</span>
        {:else if w.note}<span class="note" title={w.note}>“{w.note}”</span>{/if}
      </div>
      <div class="buttons">
        {#each actions as action (action)}
          <button type="button" class:danger={action === 'kick'} onclick={() => act(card, action)}>{t('tw.' + action)}</button>
        {/each}
      </div>
    </article>
  {/each}
</div>

<style>
  .stack {
    box-sizing: border-box;
    width: 100vw;
    padding: 4px 0;
  }
  .card {
    box-sizing: border-box;
    height: 146px;
    margin-bottom: 4px;
    padding: 6px 9px 7px;
    border: 1px solid rgba(175, 145, 90, 0.6);
    border-radius: 5px;
    background: rgba(12, 10, 7, 0.88);
    color: #e8dcc0;
    font-size: 12.5px;
    line-height: 17px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    overflow: hidden;
  }
  .card.sample {
    border-style: dashed;
  }
  header {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .buyer {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: #a9cbe8;
    font-weight: 600;
  }
  .tag,
  .more {
    color: #a89a7c;
    font-size: 11px;
  }
  .time {
    color: #a89a7c;
    font-size: 11px;
  }
  .close {
    border: none;
    background: none;
    color: #a89a7c;
    cursor: pointer;
    padding: 0 2px;
    font-size: 12px;
  }
  .close:hover {
    color: #f3d38a;
  }
  .item {
    color: #f3d38a;
    font-weight: 600;
    font-size: 13.5px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .line {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 18px;
    white-space: nowrap;
    overflow: hidden;
  }
  .price {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    font-weight: 600;
  }
  .price img {
    width: 18px;
    height: 18px;
  }
  .cur {
    font-weight: 400;
    color: #d8ccb0;
  }
  .worth {
    color: #b9c9a8;
  }
  .league {
    margin-left: auto;
    color: #a89a7c;
    font-size: 11px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .where {
    color: #cbbd9c;
    font-size: 11.5px;
  }
  .tab {
    font-weight: 700; color: #ffe39d; flex: 1; min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .where button,.where select { padding: 0 3px; font-size: 11px; }
  .note {
    overflow: hidden;
    text-overflow: ellipsis;
    color: #e8dcc0;
  }
  .status {
    color: #b9c9a8;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .buttons {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 3px;
    margin-top: auto;
  }
  .buttons button {
    border: 1px solid rgba(175, 145, 90, 0.7);
    border-radius: 3px;
    background: #2a2217;
    color: #f3d38a;
    font-size: 11.5px;
    line-height: 18px;
    padding: 0 4px;
    cursor: pointer;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .buttons button:hover {
    background: #3a2f1f;
  }
  .buttons button.danger {
    color: #e8a08a;
  }
</style>
