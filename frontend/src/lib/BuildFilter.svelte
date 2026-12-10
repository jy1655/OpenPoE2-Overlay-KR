<script lang="ts">
  import { AppService, PoBService } from '../../bindings/poe2filter/internal/app'
  import type { BuildMatch } from '../../bindings/poe2filter/internal/filter/models'
  import { currentLang, t } from './i18n.svelte'
  let { active, path }: { active?: BuildMatch | null; path: string } = $props()
  let preview = $state<BuildMatch | null>(null), busy = $state(false), message = $state('')
  const shown = $derived(preview || active)
  $effect(() => { void path; preview = null; message = '' })
  async function run(action: string) {
    busy = true; message = ''
    try {
      if (action === 'preview') preview = await AppService.PreviewBuildFilter()
      else if (action === 'export') message = t('buildMatch.load', await PoBService.ExportBuildPlanner())
      else { await AppService.SetBuildFilter(action === 'apply' ? preview : null); preview = null; message = t('quick.saved') }
    } catch(e) { message = t('buildMatch.failed') + ' ' + String(e) }
    finally {busy = false}
  }
</script>
<section class="card">
  <h3>{t('buildMatch.title')}</h3>
  {#if active}<p>{t('buildMatch.active',active.name)}</p>{/if}
  {#if !path}<p>{t('buildMatch.pick')}</p>{/if}
  <button disabled={busy || !path} onclick={() => run('preview')}>{t('buildMatch.preview')}</button>
  {#if shown}
    <h4>{shown.name}</h4>
    {#each ['bases','classes','stats','hide'] as key}
      <p><strong>{t('buildMatch.' + key)}</strong> · {(shown[key as 'bases'|'classes'|'stats'|'hide'] ?? []).map(v => currentLang() === 'ko' ? shown?.korean?.[v] || v : v).join(', ') || '—'}</p>
    {/each}
    {#if preview}<button disabled={busy} onclick={() => run('apply')}>{t('buildMatch.apply')}</button>{/if}
  {/if}
  {#if active}<button disabled={busy} onclick={() => run('off')}>{t('buildMatch.off')}</button>{/if}
  <button disabled={busy || !path} onclick={() => run('export')}>{t('buildMatch.export')}</button>
  {#if message}<p role="status">{message}</p>{/if}
</section>
