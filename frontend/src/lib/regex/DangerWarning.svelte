<script lang="ts">
  import { onMount } from 'svelte'
  import { catalog, dangerIds, dangerKey } from './catalog'
  import { dangerMatches } from './generator'
  import { t } from '../i18n.svelte'

  let { raw, itemClass, displayLines }: { raw: string; itemClass: string; displayLines: string[] } = $props()
  let ids = $state(dangerIds())
  onMount(() => {
    const sync = (event: StorageEvent) => { if (!event.key || event.key === dangerKey) ids = dangerIds() }
    window.addEventListener('storage', sync)
    return () => window.removeEventListener('storage', sync)
  })
  const matches = $derived(dangerMatches(raw, itemClass, catalog, ids, displayLines))
</script>

{#if matches.length}
  <aside role="status">
    <strong>{t('rx.danger')}</strong>
    {#each matches as line}<div>{line}</div>{/each}
  </aside>
{/if}

<style>
  aside { color: #ffa7a1; border-left: 3px solid #e66b62; background: #351c20; padding: 6px 10px; }
</style>
