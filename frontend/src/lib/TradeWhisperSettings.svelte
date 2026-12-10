<script lang="ts">
  // Settings of the trade whisper panel (TradeWhisperApp.svelte). They are
  // part of the overlay settings: the parent saves them with the rest.
  import { onMount } from 'svelte'
  import { AppService, TradeService } from '../../bindings/poe2filter/internal/app'
  import type { TradeWhisperSettings } from '../../bindings/poe2filter/internal/overlay/models'
  import Toggle from './Toggle.svelte'
  import { t } from './i18n.svelte'

  let { settings = $bindable(), onchange }: { settings: TradeWhisperSettings; onchange: () => void } = $props()

  const corners = ['top-left', 'top-center', 'top-right', 'bottom-left', 'bottom-right']
  let soundIds = $state<string[]>([])
  let unknown = $state('')
  let error = $state('')

  onMount(() => {
    AppService.StyleOptions().then((options) => (soundIds = options.sounds ?? [])).catch(() => {})
    TradeService.TradeWhisperUnknownPrefix().then((p) => (unknown = p)).catch(() => {})
  })

  function prefixes(list: string[] | null | undefined): string {
    return (list ?? []).join(', ')
  }

  function setPrefixes(which: 'incoming_prefixes' | 'outgoing_prefixes', text: string) {
    settings[which] = text.split(',').map((p) => p.trim()).filter(Boolean)
    onchange()
  }

  async function sample() {
    error = ''
    try {
      await TradeService.ShowTradeWhisperSample()
    } catch (e) {
      error = String(e).replace(/^RuntimeError:\s*/i, '')
    }
  }
</script>

<section class="card">
  <h2>{t('tw.title')}</h2>
  <p class="desc">{t('tw.desc')}</p>
  <Toggle bind:checked={settings.enabled} label={t('tw.enable')} hint={t('tw.enableHint')} onchange={onchange} />
  {#if settings.enabled}
    <Toggle bind:checked={settings.auto_highlight} label={t('selling.auto')} onchange={onchange} />
    <label class="field"><span>{t('tw.corner')}</span>
      <select bind:value={settings.corner} onchange={onchange}>
        {#each corners as c (c)}<option value={c}>{t('tw.corner.' + c)}</option>{/each}
      </select>
    </label>
    <label class="field"><span>{t('tw.autoHide')}</span>
      <input type="number" min="0" max="3600" step="10" bind:value={settings.auto_hide_seconds} onchange={onchange} />
    </label>
    <p class="desc hint">{t('tw.autoHideHint')}</p>
    <label class="field"><span>{t('tw.sound')}</span>
      <select bind:value={settings.sound} onchange={onchange}>
        <option value="none">{t('tw.soundNone')}</option>
        {#each soundIds as id (id)}<option value={id}>{id}</option>{/each}
      </select>
      <button type="button" class="icon" title={t('tw.preview')} aria-label={t('tw.preview')} disabled={settings.sound === 'none'}
        onclick={() => AppService.PreviewGameSound(settings.sound, 0)}>▶</button>
    </label>
    <label class="field stack"><span>{t('tw.soldReply')}</span>
      <input type="text" maxlength="200" bind:value={settings.sold_reply} onchange={onchange} />
    </label>
    <label class="field stack"><span>{t('tw.waitReply')}</span>
      <input type="text" maxlength="200" bind:value={settings.wait_reply} onchange={onchange} />
    </label>
    <p class="desc hint">{t('tw.replyHint')}</p>
    <label class="field stack"><span>{t('tw.incoming')}</span>
      <input type="text" value={prefixes(settings.incoming_prefixes)} onchange={(e) => setPrefixes('incoming_prefixes', e.currentTarget.value)} />
    </label>
    <label class="field stack"><span>{t('tw.outgoing')}</span>
      <input type="text" value={prefixes(settings.outgoing_prefixes)} onchange={(e) => setPrefixes('outgoing_prefixes', e.currentTarget.value)} />
    </label>
    <p class="desc hint">{t('tw.prefixHint')}</p>
    {#if unknown}<p class="notice">{t('tw.unknownPrefix', unknown)}</p>{/if}
    <div class="presets">
      <button type="button" onclick={sample}>{t('tw.showSample')}</button>
    </div>
    {#if error}<p class="error">{error}</p>{/if}
  {/if}
</section>

<style>
  /* The settings page's look (App.svelte), which does not reach a child. */
  .card {
    background: var(--ui-tint, rgba(0, 0, 0, 0.22));
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    padding: 12px 14px;
  }
  .desc {
    margin: 4px 0 10px;
    color: var(--muted);
    font-size: 12px;
  }
  .hint {
    margin-top: 0;
  }
  .field {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 0;
  }
  .field > span {
    flex: 1;
    font-weight: 500;
  }
  .field.stack {
    flex-direction: column;
    align-items: stretch;
    gap: 6px;
  }
  .field select,
  .field input {
    padding: 7px 9px;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    user-select: text;
  }
  .field input[type='number'] {
    width: 90px;
  }
  .icon {
    padding: 5px 8px;
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
  }
  .notice {
    margin: 6px 0;
    color: var(--ui-warn, #ddaa70);
    font-size: 12px;
  }
  .presets {
    display: flex;
    gap: 6px;
    margin: 6px 0 4px;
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
  .error {
    margin: 8px 0 0;
    color: var(--bad);
    font-size: 12px;
  }
</style>
