<script lang="ts">
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import { locale, t } from './i18n.svelte'
  let { raw }: { raw: string } = $props()
  let result = $state<Awaited<ReturnType<typeof AppService.CompareWithBuild>>>(null)
  let error = $state('')
  const stats = ['DPS', 'Life', 'EnergyShield', 'FireResist', 'ColdResist', 'LightningResist', 'ChaosResist'] as const
  const format = $derived(new Intl.NumberFormat(locale(), { maximumFractionDigits: 2 }))
  function failureKey(message: string) {
    if (message.includes('installation missing')) return 'pob.missing'
    if (message.includes('PoB build file:')) return 'pob.buildMissing'
    if (message.includes('worker timed out')) return 'pob.timeout'
    if (message.includes('PoB worker:')) return 'pob.disconnected'
    return 'pob.failed'
  }
  $effect(() => {
    let current = true
    result = null
    error = ''
    AppService.CompareWithBuild(raw).then(value => { if (current) result = value })
      .catch(reason => { if (current) error = String(reason) })
    return () => { current = false }
  })
</script>

{#if result || error}
  <section>
    <strong>{t('pob.title')}</strong>
    {#if error}
      <span title={error}>{t(failureKey(error))}</span>
    {:else if result}
      <span>{result.buildName} · {result.mainSkill}</span>
      {#each result.slots ?? [] as slot}
        <div class="slot">
          <b>{slot.name.startsWith('Ring ') ? t('pob.ring', slot.name.slice(5)) : slot.name}</b>
          {#each stats.filter(key => slot.before[key] !== slot.after[key]) as key}
            {@const delta = slot.after[key] - slot.before[key]}
            <span title={format.format(slot.before[key]) + ' → ' + format.format(slot.after[key])}
              class:up={delta > 0} class:down={delta < 0}>{t('pob.' + key)} {delta > 0 ? '+' : ''}{format.format(delta)}{key.endsWith('Resist') ? '%' : ''}</span>
          {:else}
            <span>{t('pob.noChange')}</span>
          {/each}
        </div>
      {/each}
      {#each result.warnings ?? [] as warning}
        <div>{warning.startsWith('unparsed: ') ? t('pob.unparsed', warning.slice(10)) : t('pob.' + warning)}</div>
      {/each}
    {/if}
  </section>
{/if}

<style>
  section { font-size: 12px; padding: 6px 8px; }
  strong { margin-right: .5em; }
  .slot { display: flex; flex-wrap: wrap; gap: 2px 8px; margin-top: 3px; }
  .up { color: #81d89c; }
  .down { color: #ff9991; }
</style>
