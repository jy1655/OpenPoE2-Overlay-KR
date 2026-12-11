<script lang="ts">
  // Bug reports and feature requests. There is no server: the form becomes a
  // GitHub issue the player sends from the browser. The preview shows
  // exactly the title and body that will be filled in; changing the form
  // asks for a new preview. Screenshots are saved to a file to attach by
  // hand, never uploaded.
  import type { Snippet } from 'svelte'
  import { FeedbackService } from '../../bindings/poe2filter/internal/app'
  import type { FeedbackPreview, ScreenshotResult } from '../../bindings/poe2filter/internal/app/models'
  import { t } from './i18n.svelte'
  import Segmented from './Segmented.svelte'
  import Toggle from './Toggle.svelte'

  let { shortcut }: { shortcut: Snippet } = $props()
  let kind = $state<'bug' | 'feature'>('bug')
  let title = $state('')
  let description = $state('')
  let diagnostics = $state(true)
  let preview = $state<FeedbackPreview | null>(null)
  let previewFor = $state('')
  let busy = $state(false)
  let error = $state('')
  let sent = $state('')
  let shot = $state<ScreenshotResult | null>(null)
  let shotError = $state('')

  const formKey = $derived(JSON.stringify([kind, title, description, diagnostics]))
  const stale = $derived(!!preview && previewFor !== formKey)

  async function makePreview() {
    error = ''
    sent = ''
    if (!title.trim()) {
      error = t('fb.needTitle')
      return
    }
    busy = true
    try {
      preview = await FeedbackService.PreviewFeedback({ kind, title, description, diagnostics })
      previewFor = formKey
    } catch (e) {
      error = String(e)
    } finally {
      busy = false
    }
  }

  async function send() {
    if (!preview || stale) return
    error = ''
    busy = true
    try {
      const res = await FeedbackService.SendFeedback(kind, preview.title, preview.body)
      sent = res.copied ? t('fb.sentCopied') : t('fb.sent')
    } catch (e) {
      error = String(e)
    } finally {
      busy = false
    }
  }

  async function screenshot() {
    shotError = ''
    try {
      shot = await FeedbackService.SaveGameScreenshot()
    } catch (e) {
      const msg = String(e)
      shotError = msg.includes('noGame') ? t('fb.shotNoGame') : msg
    }
  }
</script>

<section class="card">
  <div class="field stack">
    <span>{t('fb.kind')}</span>
    <Segmented small bind:value={kind} options={[
      { value: 'bug', label: t('fb.bug') },
      { value: 'feature', label: t('fb.feature') },
    ]} />
  </div>
  <label class="field stack">
    <span>{t('fb.title')}</span>
    <input maxlength="200" bind:value={title} placeholder={kind === 'bug' ? t('fb.titleBug') : t('fb.titleFeature')} />
  </label>
  <label class="field stack">
    <span>{t('fb.desc')}</span>
    <textarea rows="7" maxlength="20000" bind:value={description} placeholder={kind === 'bug' ? t('fb.descBug') : t('fb.descFeature')}></textarea>
  </label>
  <Toggle bind:checked={diagnostics} label={t('fb.diag')} hint={t('fb.diagHint')} />
  <div class="actions">
    <button class="primary" disabled={busy} onclick={makePreview}>{t('fb.preview')}</button>
  </div>
  {#if error}<p class="error">{error}</p>{/if}
</section>

{#if preview}
  <section class="card">
    <h3>{t('fb.previewTitle')}</h3>
    <p class="desc">{t('fb.previewHint')}</p>
    <div class="pv-title">{preview.title}</div>
    <pre class="pv-body">{preview.body}</pre>
    {#if stale}
      <p class="notice">{t('fb.stale')}</p>
    {:else if !preview.fits}
      <p class="notice">{t('fb.tooLong')}</p>
    {/if}
    <div class="actions">
      <button class="primary" disabled={busy || stale} onclick={send}>{t('fb.send')}</button>
    </div>
    {#if sent}<p class="ok">{sent}</p>{/if}
  </section>
{/if}

<section class="card">
  <h3>{t('fb.shotTitle')}</h3>
  <p class="desc">{t('fb.shotHint')}</p>
  {@render shortcut()}
  <div class="actions">
    <button onclick={screenshot}>{t('fb.shot')}</button>
    <button onclick={() => FeedbackService.OpenScreenshotFolder()}>{t('fb.shotFolder')}</button>
  </div>
  {#if shot}<p class="ok">{t('fb.shotSaved', shot.shown)}</p>{/if}
  {#if shotError}<p class="error">{shotError}</p>{/if}
</section>

<style>
  .card {
    background: var(--ui-tint, rgba(0, 0, 0, 0.22));
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    padding: 12px 14px;
    margin-bottom: 12px;
  }
  h3 {
    margin: 0 0 4px;
    color: var(--gold);
    font-size: 13px;
    font-weight: 600;
  }
  .desc {
    margin: 4px 0 10px;
    color: var(--muted);
    font-size: 12px;
  }
  .field {
    display: flex;
    gap: 6px;
    padding: 6px 0;
  }
  .field.stack {
    flex-direction: column;
    align-items: stretch;
  }
  .field > span {
    font-weight: 500;
  }
  input,
  textarea {
    padding: 7px 9px;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    color: var(--text);
    font: inherit;
    user-select: text;
    resize: vertical;
  }
  .actions {
    display: flex;
    gap: 8px;
    margin-top: 8px;
  }
  .actions button {
    padding: 6px 12px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
  }
  .actions button.primary {
    border-color: var(--gold);
    color: var(--gold-bright);
  }
  .actions button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .pv-title {
    padding: 6px 9px;
    border: 1px solid var(--line);
    border-bottom: 0;
    background: var(--sunk);
    font-weight: 600;
    user-select: text;
  }
  .pv-body {
    max-height: 320px;
    margin: 0;
    padding: 8px 9px;
    overflow: auto;
    border: 1px solid var(--line);
    background: var(--bg);
    font-family: ui-monospace, Consolas, monospace;
    font-size: 11.5px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
  }
  .notice {
    margin: 8px 0 0;
    color: var(--ui-warn, #ddaa70);
    font-size: 12px;
  }
  .ok {
    margin: 8px 0 0;
    color: var(--good, #8fc78a);
    font-size: 12px;
    overflow-wrap: anywhere;
    user-select: text;
  }
  .error {
    margin: 8px 0 0;
    color: var(--bad);
    font-size: 12px;
  }
</style>
