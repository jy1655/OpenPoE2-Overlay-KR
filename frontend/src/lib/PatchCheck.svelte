<script lang="ts">
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService, UpdateService } from '../../bindings/poe2filter/internal/app'
  import type { PatchStatus } from '../../bindings/poe2filter/internal/app/models'
  import { t } from './i18n.svelte'

  let { tools, settings = false, home = false }: { tools?: string[]; settings?: boolean; home?: boolean } = $props()
  let status = $state<PatchStatus | null>(null)
  let result = $state('')
  let busy = $state(false)
  const stale = $derived((status?.stale ?? []).filter(id => !tools || tools.includes(id)))
  onMount(() => {
    let current = true
    UpdateService.GetPatchStatus().then(s => { if (current) status = s }).catch(() => {})
    const off = Events.On('game-patch', e => { current = false; status = e.data })
    return () => { current = false; off() }
  })
  async function check(data: boolean) {
    busy = true
    result = ''
    try {
      if (data) {
        const id = await UpdateService.CheckDataUpdate()
        result = id ? t('patch.pending', id) : t('patch.latest')
      } else {
        status = await UpdateService.CheckGamePatch()
        if (!status.version) result = t('patch.none')
      }
    } catch (err) { result = String(err) }
    finally { busy = false }
  }
</script>

{#if (settings || home) && status?.version}
  <p>{t('patch.detected', status.version)} <button onclick={() => AppService.ShowSettings('patchNotes')}>{t('pn.title')}</button></p>
{/if}
{#if !home && stale.length}
  <p class="warning">{t('patch.stale', stale.map(id => t('patch.' + id)).join(', '))}</p>
{/if}
{#if settings}
  <button disabled={busy} onclick={() => check(false)}>{t('patch.title')}</button>
  <button disabled={busy} onclick={() => check(true)}>{t('patch.data')}</button>
  <p aria-live="polite">{busy ? t('patch.checking') : result}</p>
{/if}
<style>
  p { margin: .4rem .6rem; }
  .warning { color: var(--gold, #e6c680); font-size: .88rem; }
</style>
