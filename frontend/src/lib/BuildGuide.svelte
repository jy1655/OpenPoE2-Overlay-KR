<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { Service as Guides } from '../../bindings/poe2filter/internal/guides'
  import type { BuildView, Gem, Item, AtlasEffect, Variant } from '../../bindings/poe2filter/internal/guides/models'
  import { SpeedrunService, PoBService } from '../../bindings/poe2filter/internal/app'
  import { buildShop } from './regex/generator'
  import { t, currentLang } from './i18n.svelte'

  // The build file chosen for the PoB comparison (overlay settings).
  let { savedBuild = '' }: { savedBuild?: string } = $props()

  const INPUT_KEY = 'buildGuide.input'
  const LIMIT = 250

  let input = $state(localStorage.getItem(INPUT_KEY) ?? '')
  let view = $state<BuildView | null>(null)
  let loading = $state(false)
  let error = $state('')
  let variantIndex = $state(0)
  let level = $state<number | null>(null)
  let logChar = $state('')
  let suggestion = $state(-1)
  let feedback = $state('')
  let copyFailed = $state(false)
  let feedbackTimer: ReturnType<typeof setTimeout> | undefined

  const build = $derived(view?.build ?? null)
  const variants = $derived(build?.variants ?? [])
  const variant = $derived<Variant | null>(variants[variantIndex] ?? null)
  let stars = $state<string[]>([])
  const bases = $derived(view?.shop?.[variantIndex])
  const patterns = $derived((variant?.items??[]).flatMap(it=>(it.modPatterns??[]).filter(m=>stars.includes(m.en))))
  const untranslated = $derived([...new Set(patterns.filter(p=>!p.ko).map(p=>p.en))])
  function search(lang:'ko'|'en'){
    const base=bases?.[lang]
    return buildShop(patterns.filter(p=>p[lang]),[...(base?.terms??[]),...(base?.omitted??[])],lang)
  }
  const shop = $derived({ko:search('ko'),en:search('en')})
  let atlasInput=$state('')
  let effects=$state<AtlasEffect[]|null>(null)
  let atlasError=$state(false)
  let atlasSeq=0
  async function atlas(value:string){
    const seq=++atlasSeq
    effects=null;atlasError=false
    if(!value.trim())return
    try {const result=await Guides.AtlasEffects(value);if(seq===atlasSeq)effects=result}
    catch {if(seq===atlasSeq)atlasError=true}
  }

  // Class and ascendancy names as the Korean 1.0.0 patch notes write them;
  // a name missing here stays in English.
  const classKo: Record<string, string> = {
    warrior: '워리어', ranger: '레인저', witch: '위치', sorceress: '소서리스', mercenary: '머서너리', monk: '몽크',
    huntress: '헌트리스', druid: '드루이드', duelist: '듀얼리스트', shadow: '쉐도우',
    warbringer: '워브링어', smithofkitava: '스미스 오브 키타바', titan: '타이탄', oracle: '오라클', tactician: '택티션',
    witchhunter: '위치 헌터', gemlinglegionnaire: '젬링 리저네어', deadeye: '데드아이', pathfinder: '패스파인더',
    spiritwalker: '스피릿 워커', ritualist: '리추얼리스트', bloodmage: '블러드 메이지', infernalist: '인퍼널리스트',
    lich: '리치', abyssallich: '심연의 리치', discipleofvarashta: '디사이플 오브 바라시타',
    acolyteofchayula: '애컬라이트 오브 차율라', martialartist: '마셜 아티스트', invoker: '인보커', chronomancer: '크로노맨서',
  }
  function className(name: string): string {
    return classKo[name.toLowerCase().replace(/[^a-z]/g, '')] ?? name
  }

  function slotLabel(name: string): string {
    const weapon = /^Weapon ([12])( Swap| Set 3)?$/.exec(name)
    if (weapon) return t(weapon[1] === '1' ? 'pob.mainHand' : 'pob.offHand', weapon[2] === ' Set 3' ? 3 : weapon[2] ? 2 : 1)
    const numbered = /^(Ring|Flask|Charm|Jewel|Arm|Leg) (\d+)$/.exec(name)
    if (numbered) return t('pob.' + numbered[1].toLowerCase(), numbered[2])
    return ['Helmet', 'Body Armour', 'Gloves', 'Boots', 'Amulet', 'Belt'].includes(name) ? t('pob.' + name) : name
  }

  function levelText(v: Variant): string {
    if (!v.minLevel) return ''
    return v.maxLevel ? t('bg.levels', v.minLevel, v.maxLevel) : t('bg.levelsFrom', v.minLevel)
  }

  async function load(source = input) {
    const value = source.trim()
    if (!value || loading) return
    loading = true
    error = ''
    try {
      const v = await Guides.LoadBuild(value)
      stars=[]
      atlasInput=v?.build?.atlasInput??''
      void atlas(atlasInput)
      view = v
      const list = v?.build?.variants ?? []
      variantIndex = Math.max(0, list.findIndex((x) => x.active))
      if (source === input) localStorage.setItem(INPUT_KEY, value)
      await suggest(true)
    } catch (err) {
      error = String(err).replace(/^Error:\s*/, '')
    } finally {
      loading = false
    }
  }

  async function pickFile() {
    try {
      const path = await PoBService.PickPoBPath(true)
      if (path) { input = path; await load(path) }
    } catch (err) {
      error = String(err)
    }
  }

  // The level of the character played last, from the game log's level-up
  // lines (the speedrun reader keeps them).
  async function readLevel() {
    try {
      const runs = (await SpeedrunService.GetSpeedrunRuns()) ?? []
      const last = runs.filter((r) => r.level > 0).sort((a, b) => b.last - a.last)[0]
      if (last) { level = last.level; logChar = last.char }
    } catch {
      // No log read yet: the level stays as typed.
    }
  }

  async function suggest(apply: boolean) {
    if (!variants.length || !level) { suggestion = -1; return }
    suggestion = await Guides.SuggestVariant(variants, level)
    if (apply && suggestion >= 0) variantIndex = suggestion
  }

  async function copy(result: {text:string} | undefined) {
    if (!result?.text) return
    try {
      await navigator.clipboard.writeText(result.text)
      copyFailed = false
      feedback = t('bg.copied')
    } catch {
      copyFailed = true
      feedback = t('bg.copyFailed')
    }
    clearTimeout(feedbackTimer)
    feedbackTimer = setTimeout(() => (feedback = ''), 3000)
  }

  function gemTitle(g: Gem): string {
    return (g.nameKo || g.name) + (g.nameKo ? ` (${g.name})` : '')
  }
  function itemName(it: Item): string {
    if (it.rarity === 'UNIQUE') return it.nameKo || it.name
    return it.baseKo || it.base
  }
  function dbLink(english: string): string {
    return 'https://poe2db.tw/kr/' + encodeURIComponent(english.replace(/ /g, '_'))
  }
  function open(url: string) {
    Guides.OpenLink(url).catch(() => {})
  }

  onMount(() => {
    void readLevel()
  })
  onDestroy(() => clearTimeout(feedbackTimer))
</script>

<div class="bg">
  <section class="card">
    <div class="load">
      <input type="text" bind:value={input} placeholder={t('bg.input')} aria-label={t('bg.input')} onkeydown={(e) => { if (e.key === 'Enter') void load() }} />
      <button class="main" disabled={loading || !input.trim()} onclick={() => load()}>{loading ? t('bg.loading') : t('bg.load')}</button>
    </div>
    <div class="row">
      {#if savedBuild}<button class="ghost" disabled={loading} onclick={() => { input = savedBuild; void load(savedBuild) }} title={savedBuild}>{t('bg.useSaved')}</button>{/if}
      <button class="ghost" disabled={loading} onclick={pickFile}>{t('bg.pickFile')}</button>
      <span class="hint">{t('bg.inputHint')}</span>
    </div>
    {#if error}<p class="error">{t('bg.failed', error)}</p>{/if}
  </section>

  <section class="card">
    <h4>{t('bg.atlas')}</h4>
    <p class="hint">{t('bg.atlasHint')} <button class="link" onclick={()=>open('https://poe2db.tw/kr/atlas-skill-tree/')}>PoE2DB ↗</button></p>
    <form class="load" onsubmit={e=>{e.preventDefault();void atlas(atlasInput)}}>
      <input bind:value={atlasInput} aria-label={t('bg.atlasInput')} placeholder={t('bg.atlasInput')} oninput={()=>{atlasSeq++;effects=null;atlasError=false}}/>
      <button disabled={!atlasInput.trim()}>{t('bg.atlasSum')}</button>
    </form>
    {#if atlasError}<p class="error">{t('bg.atlasInvalid')}</p>
    {:else if effects}<ul>{#each effects as stat}<li>{currentLang()==='ko'?stat.ko:stat.en}</li>{:else}<li>{t('bg.atlasEmpty')}</li>{/each}</ul>{/if}
  </section>
  {#if build}
    <section class="card head">
      <div class="title">
        <h3>{className(build.ascendancy || build.class)}{#if build.ascendancy}<span class="sub sep">{className(build.class)}</span>{/if}</h3>
        {#if build.level}<span class="sub">{t('bg.buildLevel', build.level)}</span>{/if}
      </div>
      {#if build.game === 'poe1'}<p class="warn">{t('bg.poe1')}</p>{/if}

      <div class="level">
        <label>
          <span>{t('bg.level')}</span>
          <input type="number" min="1" max="100" bind:value={level} onchange={() => suggest(false)} />
        </label>
        <button class="ghost" onclick={async () => { await readLevel(); await suggest(false) }}>{t('bg.readLog')}</button>
        {#if logChar && level}<span class="hint">{t('bg.levelFromLog', logChar, level)}</span>{/if}
        {#if level && suggestion >= 0 && variants[suggestion]}
          <span class="suggest">{t('bg.suggest', level, variants[suggestion].title || t('bg.variantDefault'))}</span>
          {#if suggestion !== variantIndex}<button class="ghost" onclick={() => (variantIndex = suggestion)}>{t('bg.suggestApply')}</button>{/if}
        {:else if level && variants.length > 1}
          <span class="hint">{t('bg.noSuggest')}</span>
        {/if}
      </div>

      {#if variants.length > 1}
        <div class="variants" role="tablist" aria-label={t('bg.variants')}>
          {#each variants as v, i}
            <button role="tab" aria-selected={i === variantIndex} class:on={i === variantIndex} class:suggested={i === suggestion} onclick={() => (variantIndex = i)}>
              <span>{v.title || t('bg.variantDefault')}</span>
              {#if levelText(v)}<span class="lv">{levelText(v)}</span>{/if}
            </button>
          {/each}
        </div>
      {/if}
    </section>

    {#if variant}
      <div class="cols">
        <section class="card">
          <h4>{t('bg.skills')}</h4>
          {#if variant.tree}<p class="hint">{t('bg.tree', variant.tree)}</p>{/if}
          {#each variant.skills ?? [] as group}
            <div class="group" class:off={!group.enabled}>
              {#if group.label || group.slot}<div class="group-label">{group.label}{#if group.slot}<span class="hint"> · {slotLabel(group.slot)}</span>{/if}</div>{/if}
              {#each group.gems ?? [] as g}
                <div class="gem tip" class:support={g.support} class:off={!g.enabled} tabindex="0" role="button" aria-label={gemTitle(g)}>
                  <span class="name">{g.nameKo || g.name}</span>
                  <span class="meta">{t('bg.gemLevel', g.level)}{#if g.quality} · {t('bg.gemQuality', g.quality)}{/if}</span>
                  <span class="pop">
                    <strong>{g.nameKo || g.name}</strong>
                    {#if g.nameKo}<span class="en">{g.name}</span>{/if}
                    <span>{g.support ? t('pn.gem.support') : t('pn.gem.skill')}</span>
                    <span>{t('bg.gemLevel', g.level)} · {t('bg.gemQuality', g.quality)}</span>
                    {#if !g.enabled}<span class="warn">{t('bg.disabled')}</span>{/if}
                    <button class="link" onclick={() => open(dbLink(g.name))}>{t('pn.gem.db')} ↗</button>
                  </span>
                </div>
              {/each}
            </div>
          {:else}
            <p class="hint">{t('bg.noSkills')}</p>
          {/each}
        </section>

        <section class="card">
          <h4>{t('bg.items')}</h4>
          {#each variant.items ?? [] as it}
            <div class="item tip" tabindex="0" role="button" aria-label={itemName(it)}>
              <span class="slot">{slotLabel(it.slot)}</span>
              <span class="iname r-{it.rarity.toLowerCase()}">{itemName(it)}</span>
              {#if it.rarity === 'UNIQUE' && (it.baseKo || it.base)}<span class="hint">{it.baseKo || it.base}</span>{/if}
              <span class="pop">
                <strong class="r-{it.rarity.toLowerCase()}">{it.rarity === 'UNIQUE' ? it.nameKo || it.name : it.name || it.baseKo || it.base}</strong>
                <span class="en">{it.base}{it.baseKo ? ` · ${it.baseKo}` : ''}</span>
                <span>{t('bg.rarity.' + it.rarity)}</span>
                {#each it.mods ?? [] as m,i}
                  {@const pattern=it.modPatterns?.[i]}
                  {#if pattern}<button class="link mod" aria-pressed={stars.includes(pattern.en)} title={t('bg.star')} onclick={()=>stars=stars.includes(pattern.en)?stars.filter(s=>s!==pattern.en):[...stars,pattern.en]}>
                    {stars.includes(pattern.en)?'★':'☆'} {pattern.ko || m} {#if pattern.ko}<small>({m})</small>{/if}
                  </button>{/if}
                {/each}
              </span>
            </div>
          {:else}
            <p class="hint">{t('bg.noItems')}</p>
          {/each}

          <div class="shop">
            <h4>{t('bg.shop')}</h4>
            <p class="hint">{t('bg.starHint', LIMIT)}</p>
            {#if untranslated.length}<p class="hint">{t('bg.untranslated',untranslated.join(', '))}</p>{/if}
            {#if shop.ko.text || shop.en.text}
              <code>{shop.ko.text || shop.en.text}</code>
              <div class="row">
                <button class="main" disabled={!shop.ko.text} onclick={() => copy(shop.ko)}>{t('bg.shopKo')}</button>
                <button class="ghost" disabled={!shop?.en?.text} onclick={() => copy(shop?.en)}>{t('bg.shopEn')}</button>
                <span class="hint num">{t('bg.shopLength', [...(shop.ko.text || shop.en.text)].length, LIMIT)}</span>
                {#if feedback}<span class="feedback" class:failed={copyFailed} role="status">{feedback}</span>{/if}
              </div>
              {#if shop.en.omitted.length}<p class="hint">EN · {t('bg.shopOmitted', shop.en.omitted.join(', '))}</p>{/if}
              {#if shop.ko.omitted?.length}<p class="hint">{t('bg.shopOmitted', shop.ko.omitted.join(', '))}</p>{/if}
            {:else}
              <p class="hint">{t('bg.shopEmpty')}</p>
            {/if}
          </div>
        </section>
      </div>
    {/if}

    {#if build.notes}
      <section class="card">
        <h4>{t('bg.notes')}</h4>
        <pre class="notes">{build.notes}</pre>
      </section>
    {/if}
  {:else if !loading && !error}
    <p class="hint empty">{t('bg.empty')}</p>
  {/if}
</div>

<style>
  .bg { display: flex; flex-direction: column; gap: 12px; }
  .card { background: var(--ui-tint, rgba(0, 0, 0, 0.22)); border: 1px solid var(--line); border-radius: var(--radius-sm); padding: 12px 14px; }
  h3 { margin: 0; font-size: 15px; color: var(--gold-bright); }
  h4 { margin: 0 0 8px; font-family: var(--serif); font-size: 11.5px; letter-spacing: 0.1em; color: var(--gold); }
  .sub { color: var(--text-2); font-size: 12px; font-weight: normal; }
  .sub.sep::before { content: '·'; margin: 0 6px; color: var(--muted); }
  .title { display: flex; align-items: baseline; justify-content: space-between; gap: 10px; }
  .hint { color: var(--muted); font-size: 11.5px; }
  .warn { color: var(--warn); font-size: 12px; }
  .error { margin: 8px 0 0; color: var(--bad); font-size: 12px; }
  .empty { padding: 20px 4px; }
  .load { display: flex; gap: 8px; }
  input { padding: 7px 9px; background: var(--sunk); border: 1px solid var(--line); border-radius: var(--radius-sm); user-select: text; }
  input:focus { outline: none; border-color: var(--gold-dim); }
  .load input { flex: 1; min-width: 0; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 8px; }
  button.main { padding: 6px 14px; border: 1px solid var(--ui-line-strong, #8d7f5c); border-radius: var(--radius-sm); background: linear-gradient(180deg, var(--ui-surface-3, #2c333b), var(--ui-surface-2, #191d22)); color: var(--gold-bright); font-size: 12px; }
  button.main:hover:not(:disabled) { filter: brightness(1.25); }
  button.ghost { padding: 5px 10px; border: 1px solid var(--line-strong); border-radius: var(--radius-sm); background: var(--surface-2); color: var(--text-2); font-size: 11.5px; }
  button.ghost:hover:not(:disabled) { color: var(--gold-bright); border-color: var(--gold-dim); }
  button:disabled { opacity: 0.55; cursor: default; }
  button.link { padding: 0; border: 0; background: none; color: var(--gold); font-size: 11.5px; text-align: left; }
  button.link:hover { color: var(--gold-bright); text-decoration: underline; }

  .level { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 10px; }
  .level label { display: flex; align-items: center; gap: 6px; }
  .level input { width: 64px; }
  .suggest { color: var(--gold-bright); font-size: 12px; }
  .variants { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 10px; }
  .variants button { display: flex; flex-direction: column; align-items: flex-start; padding: 5px 10px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--sunk); color: var(--text-2); font-size: 12px; }
  .variants button:hover { border-color: var(--line-strong); color: var(--text); }
  .variants button.on { border-color: var(--gold-dim); background: var(--surface-2); color: var(--gold-bright); }
  .variants button.suggested:not(.on) { border-style: dashed; border-color: var(--gold-dim); }
  .variants .lv { color: var(--muted); font-size: 10.5px; }

  .cols { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 12px; align-items: start; }
  .group { padding: 6px 0; border-top: 1px solid var(--line); }
  .group:first-of-type { border-top: 0; }
  .group.off { opacity: 0.55; }
  .group-label { margin-bottom: 3px; color: var(--text-2); font-size: 12px; }
  .tip { position: relative; outline-offset: 1px; }
  .gem { display: flex; justify-content: space-between; gap: 8px; padding: 2px 4px; color: #8fc3d6; cursor: default; }
  .gem.support { padding-left: 16px; color: #b9a6e0; }
  .gem.off { text-decoration: line-through; opacity: 0.6; }
  .gem .meta { color: var(--muted); font-size: 11px; white-space: nowrap; }
  .gem:hover, .item:hover { background: var(--surface-2); }
  .item { display: grid; grid-template-columns: 90px minmax(0, 1fr); column-gap: 8px; padding: 3px 4px; cursor: default; }
  .item .hint { grid-column: 2; }
  .slot { color: var(--muted); font-size: 11.5px; }
  .r-normal { color: #c8c8c8; }
  .r-magic { color: #8888ff; }
  .r-rare { color: #ffff77; }
  .r-unique { color: #af6025; }
  .pop { display: none; position: absolute; z-index: 10; top: 100%; left: 12px; flex-direction: column; gap: 3px; min-width: 220px; max-width: 360px; padding: 8px 10px; border: 1px solid var(--line-strong); background: var(--surface); box-shadow: 0 6px 18px rgba(0, 0, 0, 0.6); color: var(--text); font-size: 12px; }
  .tip:hover .pop, .tip:focus-within .pop { display: flex; }
  .pop .en { color: var(--muted); font-size: 11.5px; }
  .pop .mod { color: #8888ff; }
  .shop { margin-top: 12px; padding-top: 10px; border-top: 1px solid var(--line); }
  code { display: block; padding: 6px 8px; background: var(--sunk); border: 1px solid var(--line); font-size: 12px; word-break: break-all; user-select: all; }
  .feedback { color: var(--ok); font-size: 11.5px; }
  .feedback.failed { color: var(--bad); }
  .notes { margin: 0; white-space: pre-wrap; font: inherit; color: var(--text-2); user-select: text; max-height: 240px; overflow-y: auto; }
</style>
