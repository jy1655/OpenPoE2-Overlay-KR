<script lang="ts">
  import { Browser } from '@wailsio/runtime'
  import { AppService } from '../../../bindings/poe2filter/internal/app'
  import { t } from '../i18n.svelte'
  import { catalog, dangerIds, dangerKey, presetsKey, readArray, type Preset } from './catalog'
  import { compose, fragment, limit, tradeSearch, type Category, type Language, type Choices, type Mode, type Modifier } from './generator'

  let { league }: { league: string } = $props()
  const tabs: Category[] = ['waystone', 'tablet', 'relic', 'core']
  let category = $state<Category>('waystone')
  let lang = $state<Language>('ko')
  let mode = $state<Mode>('or')
  let count = $state(1)
  let choices = $state<Choices>({})
  let danger = $state(dangerIds())
  let presets = $state(readArray<Preset>(presetsKey, []))
  let name = $state('')
  let filter = $state('')
  let feedback = $state('')
  function order(r: Modifier) {
    if (['Waystone (Tier #)', '# uses remaining', '#% increased Movement Speed'].includes(r.en)) return -2
    return category === 'core' && !r.en.includes('Level') ? -1 : 0
  }
  const rows = $derived(catalog.filter(r => r.category === category).sort((a,b) => order(a) - order(b)))
  const selected = $derived(rows.filter(r => choices[r.id]))
  const included = $derived(selected.filter(r => choices[r.id].state === 'include'))
  const mapped = $derived(included.filter(r => r.stat))
  const tradeUrl = $derived(tradeSearch(category, league, included, choices, mode, count))
  const factor = $derived(included.reduce((n,r) => n * (choices[r.id].factor ?? 1), 1))
  const result = $derived.by(() => {
    const patterns = (state: string) => selected.filter(r => choices[r.id].state === state)
      .map(r => fragment(r, lang, choices[r.id].min))
    return compose(patterns('include'), patterns('exclude'), mode, count)
  })

  function cycle(r: Modifier) {
    const c = choices[r.id]
    if (!c) choices[r.id] = { state: 'include' }
    else if (c.state === 'include') c.state = 'exclude'
    else delete choices[r.id]
    feedback = ''
  }
  function numberChanged(e: Event, id: string, field: 'min' | 'factor') {
    const input = e.currentTarget as HTMLInputElement
    if (input.validity.valid) choices[id][field] = input.value === '' ? undefined : input.valueAsNumber
    else input.value = String(choices[id][field] ?? '')
  }
  function savePresets(next: Preset[]) {
    localStorage.setItem(presetsKey, JSON.stringify(next))
    presets = next
  }
  function save() {
    const label = name.trim()
    if (!label || !selected.length) return
    const current = Object.fromEntries(selected.map(r => [r.id, $state.snapshot(choices[r.id])]))
    savePresets([...presets.filter(p => p.name !== label || p.category !== category),
      { name: label, category, lang, mode, count, choices: current }])
    name = ''
  }
  function load(p: Preset) {
    for (const r of rows) delete choices[r.id]
    Object.assign(choices, $state.snapshot(p.choices))
    lang = p.lang; mode = p.mode; count = p.count; filter = ''; feedback = ''
  }
  function toggleDanger(id: string) {
    danger = danger.includes(id) ? danger.filter(i => i !== id) : [...danger, id]
    localStorage.setItem(dangerKey, JSON.stringify(danger))
  }
  async function copy() {
    try { await navigator.clipboard.writeText(result.text); feedback = t('bg.copied') }
    catch { feedback = t('bg.copyFailed') }
  }
  async function trade() {
    try {
      await AppService.OpenTradePage(tradeUrl)
    } catch (error) { feedback = String(error) }
  }
</script>

<section class="tools">
  <div class="bar">
    {#each tabs as tab}<button class:active={category === tab} onclick={() => {category = tab; filter = ''; feedback = ''}}>{t('rx.' + tab)}</button>{/each}
    <select aria-label={t('rx.client')} bind:value={lang}><option value="ko">{t('rx.ko')}</option><option value="en">{t('rx.en')}</option></select>
    <button onclick={() => Browser.OpenURL(`https://www.poe2way.com/${category}${lang === 'ko' ? '/ko' : ''}`).catch(() => { feedback = t('links.failed') })}>
      POE2WAY · {t('rx.' + category)} ↗
    </button>
  </div>
  <div class="bar">
    <select aria-label={t('rx.mode')} bind:value={mode}>
      {#each ['or','and','count'] as m}<option value={m}>{t('rx.' + m)}</option>{/each}
    </select>
    {#if mode === 'count'}<label>{t('rx.count')} <input type="number" min="1" bind:value={count} /></label>{/if}
    <span class:warn={result.length > limit}>{result.length} / {limit}</span>
    <button disabled={!result.text} onclick={copy}>{t('rx.copy')}</button>
    {#if tradeUrl}
      <button onclick={trade} title={t('rx.mapped',mapped.length,included.length)}>{t('rx.trade')}</button>
    {/if}
  </div>
  <textarea readonly aria-label={t('rx.title')} value={result.text}></textarea>
  {#if result.length > limit}<span class="warn">{t('rx.long')}</span>{:else if result.invalid}<span class="warn">{t('rx.invalid')}</span>{/if}
  {#if feedback}<small role="status">{feedback}</small>{/if}
  <details><summary>{t('rx.favourites')}</summary>
    <div class="bar"><input placeholder={t('rx.name')} aria-label={t('rx.name')} bind:value={name} />
      <button disabled={!name.trim() || !selected.length} onclick={save}>{t('rx.save')}</button></div>
    {#each presets.filter(p => p.category === category) as p}
      <div class="bar"><button onclick={() => load(p)}>{p.name}</button>
        <button onclick={() => savePresets(presets.filter(v => v !== p))}>{t('rx.delete')}</button></div>
    {/each}
  </details>
  <input type="search" aria-label={t('rx.filter')} placeholder={t('rx.filter')} bind:value={filter} />
  <small>{t('rx.cycle')}</small>
  {#if included.some(r => choices[r.id].factor !== undefined)}<small>{t('rx.total', Number(factor.toFixed(3)))}</small>{/if}
  {#each rows.filter(r => r[lang].toLowerCase().includes(filter.trim().toLowerCase())) as r (r.id)}
    {@const c = choices[r.id]}
    <div class="entry">
      <button class="chip" class:include={c?.state === 'include'} class:exclude={c?.state === 'exclude'} onclick={() => cycle(r)}>
        <b>{c?.state === 'include' ? '+' : c?.state === 'exclude' ? '−' : '·'}</b> {r[lang]}
      </button>
      {#if category === 'waystone' || category === 'tablet'}
        <label class="risk"><input type="checkbox" checked={danger.includes(r.id)} onchange={() => toggleDanger(r.id)} />{t('rx.danger')}</label>
      {/if}
      {#if c}<div class="bar controls">
        {#if r[lang].includes('#')}
          <label>{t('rx.min')} <input type="number" min="0" max="9999" step="0.1" value={c.min ?? ''} onchange={e => numberChanged(e,r.id,'min')} /></label>
          {#if (r.ranges?.length ?? 0) > 1}
            <select aria-label={t('rx.tier')} value={c.min ?? ''} onchange={e => c.min = e.currentTarget.value ? Number(e.currentTarget.value) : undefined}>
              <option value="">{t('rx.tier')}</option>{#each r.ranges ?? [] as range,i}<option value={range[0]}>T{i+1} · {range.join('–')}</option>{/each}
            </select>
          {/if}
          {#if r.en === '#% increased Movement Speed'}
            {#each [10,15,20,25,30,35] as speed}<button onclick={() => c.min = speed}>{speed}%</button>{/each}
          {/if}
        {/if}
        {#if c.state === 'include'}<label>{t('rx.factor')} <input type="number" min="0" step="any" placeholder="1" value={c.factor ?? ''} onchange={e => numberChanged(e,r.id,'factor')} /></label>{/if}
      </div>{/if}
    </div>
  {/each}
</section>

<style>
  .tools { display: grid; gap: 8px; padding: 10px; }
  .bar, .entry { display: flex; gap: 5px; flex-wrap: wrap; align-items: center; }
  .bar span { margin-left: auto; font-variant-numeric: tabular-nums; }
  button, input, select, textarea { color: inherit; background: var(--ui-surface,#202120); border: 1px solid var(--ui-line-strong,#615a48); padding: 4px 6px; }
  textarea { resize: vertical; width: 100%; box-sizing: border-box; }
  .active { border-color: var(--gold-bright,#ddc094); }
  .chip { text-align: left; flex: 1; }
  .include { background: #1f4770; color: #e2f0ff; }
  .exclude { background: #652d35; color: #ffe1e3; }
  input[type=number] { width: 58px; }
  .controls { width: 100%; font-size: 12px; }
  .risk, small { font-size: 11px; }
  .risk { cursor: pointer; }
  .warn { color: #ffa09a; }
  summary { cursor: pointer; }
  button:disabled { opacity: .5; }
</style>
