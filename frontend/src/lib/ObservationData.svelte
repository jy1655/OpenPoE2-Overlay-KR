<script lang="ts">
  import { onMount } from 'svelte'
  import { Call } from '@wailsio/runtime'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import { t } from './i18n.svelte'

  const service = 'poe2filter/internal/app.AppService.'
  let count = $state<number | null>(null)
  let confirming = $state(false)
  let failed = $state(false)
  let revision = 0

  async function refresh() {
    const current = ++revision
    try {
      const n = await Call.ByName(service + 'ObservationCount') as number
      if (current === revision) { count = n; failed = false }
    } catch { if (current === revision) failed = true }
  }

  async function clear() {
    confirming = false
    try {
      await Call.ByName(service + 'ClearObservations')
      await refresh()
    } catch { failed = true }
  }

  onMount(() => {
    void refresh()
    const timer = setInterval(() => { if (!document.hidden) void refresh() }, 5000)
    return () => clearInterval(timer)
  })
</script>

{#if count !== null}
  <span>{t('obs.count', count)}</span>
  <button type="button" disabled={!count} onclick={() => confirming = true}>{t('obs.clear')}</button>
{/if}
{#if failed}<small role="alert">{t('obs.error')}</small>{/if}
{#if confirming}
  <ConfirmDialog message={t('obs.confirm')} confirmLabel={t('obs.clear')} cancelLabel={t('account.cancel')}
    warn oncancel={() => confirming = false} onconfirm={clear} />
{/if}
