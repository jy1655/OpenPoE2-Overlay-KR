<script lang="ts">
  import { AppService, PoBService } from '../../bindings/poe2filter/internal/app'
  import { currentLang, locale, t } from './i18n.svelte'
  import { selectTarget } from './pobTarget'
  import { onMount } from 'svelte'
  let { raw, onask }: { raw: string; onask: () => void } = $props()
  let result = $state<Awaited<ReturnType<typeof PoBService.CompareWithBuild>>>(null)
  let buildFile = $state<string>()
  let requestedSkill = $state('')
  let chosenSlot = $state('')
  const slot = $derived(selectTarget(result?.slots, chosenSlot))
  const slotKey = (itemClass: string) => 'pob.slot.' + itemClass
  const skillKey = (path: string) => 'pob.skill.' + path
  onMount(() => {
    AppService.GetOverlaySettings().then(settings => {
      buildFile = settings.pob_build ?? ''
      requestedSkill = localStorage.getItem(skillKey(buildFile)) ?? ''
    }).catch(reason => { error = String(reason) })
  })
  function chooseSlot(name: string) {
    chosenSlot = name
    if (result) localStorage.setItem(slotKey(result.itemClass), name)
  }
  function chooseSkill(id: string) {
    if (!buildFile) return
    localStorage.setItem(skillKey(buildFile), id)
    requestedSkill = id
  }
  function slotLabel(name: string): string {
    const socket = /^(.+) Jewel Socket (\d+)$/.exec(name)
    if (socket) return t('pob.jewelSocket', slotLabel(socket[1]), socket[2])
    const weapon = /^Weapon ([12])( Swap)?$/.exec(name)
    if (weapon) return t(weapon[1] === '1' ? 'pob.mainHand' : 'pob.offHand', weapon[2] ? 2 : 1)
    const numbered = /^(Ring|Flask|Charm|Jewel|Arm|Leg) (\d+)$/.exec(name)
    if (numbered) return t('pob.' + numbered[1].toLowerCase(), numbered[2])
    return ['Helmet', 'Body Armour', 'Gloves', 'Boots', 'Amulet', 'Belt'].includes(name) ? t('pob.' + name) : name
  }
  let error = $state('')
  const stats = ['DPS', 'Life', 'EnergyShield', 'Mana', 'Spirit', 'Armour', 'Evasion', 'MovementSpeed', 'FireResist', 'ColdResist', 'LightningResist', 'ChaosResist'] as const
  const format = $derived(new Intl.NumberFormat(locale(), { maximumFractionDigits: 2 }))
  export function aiSummary(includeBuildName = true): string[] {
    if (!result) return []
    const skill = result.skills?.find(s => s.id === result?.selectedSkill)
    const lines = includeBuildName ? [result.buildName] : []
    lines.push(skill?.name || result.mainSkill)
    if (slot) {
      lines.push(slotLabel(slot.name))
      for (const key of stats) {
        const delta = slot.after[key] - slot.before[key]
        if (delta) lines.push(key + ' ' + (delta > 0 ? '+' : '') + format.format(delta) + (key.endsWith('Resist') || key === 'MovementSpeed' ? '%' : ''))
      }
    }
    return lines
  }
  function failureKey(message: string) {
    if (message.includes('installation missing')) return 'pob.missing'
    if (message.includes('PoB build file:')) return 'pob.buildMissing'
    if (message.includes('worker timed out')) return 'pob.timeout'
    if (message.includes('PoB worker:')) return 'pob.disconnected'
    return 'pob.failed'
  }
  $effect(() => {
    let current = true
    if (!buildFile) return
    result = null
    error = ''
    PoBService.CompareWithBuild(raw, buildFile, requestedSkill, currentLang()).then(value => {
      if (current) {
        chosenSlot = value ? localStorage.getItem(slotKey(value.itemClass)) ?? '' : ''
        result = value
      }
    })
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
      <span>{result.buildName}</span>
      <button onclick={onask}>{t('ai.ask')}</button>
      {#if result.skills?.length}
        <label>{t('pob.mainSkill')}
          <select value={result.selectedSkill} onchange={e => chooseSkill(e.currentTarget.value)}>
            {#each result.skills as skill}
              <option value={skill.id}>{skill.name}{skill.label ? ' · ' + skill.label : ''}{result.skills.some(s => s.id !== skill.id && s.name === skill.name && s.label === skill.label) ? ' (' + skill.group + ')' : ''}</option>
            {/each}
          </select>
        </label>
      {:else}
        <span>{result.mainSkill}</span>
      {/if}
      {#if slot}
        <div class="targets" role="group" aria-label={t('pob.target')}>
          {#each result.slots ?? [] as target}
            <button aria-pressed={target.name === slot.name} onclick={() => chooseSlot(target.name)}>{slotLabel(target.name)}</button>
          {/each}
        </div>
        <div class="slot">
          {#each stats.filter(key => slot.before[key] !== slot.after[key]) as key}
            {@const delta = slot.after[key] - slot.before[key]}
            <span title={format.format(slot.before[key]) + ' → ' + format.format(slot.after[key])}
              class:up={delta > 0} class:down={delta < 0}>{t('pob.' + key)} {delta > 0 ? '+' : ''}{format.format(delta)}{(key.endsWith('Resist') || key === 'MovementSpeed') ? '%' : ''}</span>
          {:else}
            <span>{t('pob.noChange')}</span>
          {/each}
        </div>
      {/if}
      {#each result.warnings ?? [] as warning}
        <div>{warning.startsWith('unparsed: ') ? t('pob.unparsed', warning.slice(10)) : t('pob.' + warning)}</div>
      {/each}
    {/if}
  </section>
{/if}

<style>
  section { font-size: 12px; padding: 6px 8px; }
  strong { margin-right: .5em; }
  label, .targets { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; margin-top: 4px; }
  select { max-width: 100%; }
  button { color: inherit; background: transparent; border: 1px solid currentColor; border-radius: 10px; cursor: pointer; }
  button[aria-pressed="true"] { background: #d7bc84; color: #211b11; }
  .slot { display: flex; flex-wrap: wrap; gap: 2px 8px; margin-top: 3px; }
  .up { color: #81d89c; }
  .down { color: #ff9991; }
</style>
