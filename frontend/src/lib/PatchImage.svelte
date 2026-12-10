<script lang="ts">
  import { Call } from '@wailsio/runtime'
  import { t } from './i18n.svelte'

  let { url, caption }: { url: string; caption: string } = $props()
  let reading = $state(false)
  let text = $state('')
  let notice = $state('')

  async function read() {
    reading = true
    notice = ''
    text = ''
    try {
      text = await Call.ByName('poe2filter/internal/guides.Service.ReadPatchImage', url)
      if (!text.trim()) notice = 'pn.imageEmpty'
    } catch (err) {
      notice = String(err).includes('english-ocr-unavailable') ? 'pn.imageLanguage' : 'pn.imageError'
    } finally {
      reading = false
    }
  }
</script>

<figure>
  <img src={url} alt={caption || t('pn.image')} loading="lazy" decoding="async" referrerpolicy="no-referrer" />
  <figcaption>
    {#if caption}<strong>{caption}</strong>{/if}
    <button disabled={reading} onclick={read}>{t(reading ? 'pn.imageReading' : 'pn.imageRead')}</button>
    <div class="result" role="status">
      {#if notice}<span>{t(notice)}</span>{/if}
      {#if text}<p>{text}</p>{/if}
    </div>
  </figcaption>
</figure>

<style>
  figure { margin: 8px 0 12px; }
  img { display: block; width: 100%; aspect-ratio: auto 16 / 9; max-height: 65vh; object-fit: contain; object-position: left; }
  figcaption { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; padding: 4px 0; }
  strong { color: var(--gold-bright); }
  button { padding: 3px 8px; border: 1px solid var(--line-strong); border-radius: var(--radius-sm); background: var(--surface-2); color: var(--text-2); }
  .result:not(:empty) { flex-basis: 100%; }
  .result:empty { display: none; }
  span { color: var(--muted); }
  p { margin: 4px 0; white-space: pre-wrap; user-select: text; }
</style>
