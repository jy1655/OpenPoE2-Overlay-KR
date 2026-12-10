<script module lang="ts">
  import type { PlannerContext } from './CraftPlanner.svelte'
  type Point = { budget:number, probability:number, spend:number }
  type State = { rarity:string, hits:number, prefix:number, suffix:number, mods:[string,number,boolean][],
    goal:boolean, ids?:string[], next?:[number,number][], quality?:number,
    catalyst?:{id:string,quality:number}, offers?:string[] }
  type Result = { states:number, limit?:string, cost?:number|null, policy?:State[], front?:Point[], curve?:Point[],
    excluded:Record<string,string[]> }
  const cache = new Map<string,Result>()
</script>

<script lang="ts">
  import { t } from './i18n.svelte'
  let { context, targets, basePrice, replicaPrice, money, fmt }: {
    context:PlannerContext, targets:{key:string,tier:number}[], basePrice?:number, replicaPrice?:number,
    money:(n?:number|null)=>string, fmt:(n:number)=>string
  } = $props()
  let maxBudget=$state<number>(64), restrict=$state(false), materials=$state<string[]>([])
  let result=$state.raw<Result>(), progress=$state(''), error=$state(''), selectedState=$state(0)
  let worker:Worker|undefined
  const key=$derived(JSON.stringify([context.item,context.date,context.prices,targets,basePrice,replicaPrice,maxBudget,restrict?materials:null]))
  const current=$derived(result?.policy?.[selectedState])
  const label=(id:string) => context.names[id] || t('opt.'+id)
  const mods=(s:State) => s.mods.map(([id,tier,locked]) =>
    (locked?t('opt.fractured')+' ':'')+'T'+tier+' '+(context.modNames[id] || id)).join(' / ')
  const describe=(s:State) => [mods(s), s.catalyst && label(s.catalyst.id)+' '+s.catalyst.quality+'%',
    s.quality!=null && t('opt.quality',s.quality), s.offers?.map(id=>context.modNames[id] || id).join(' / ')].filter(Boolean).join(' · ')
  function clear() {
    worker?.terminate(); worker=undefined; result=undefined; progress=''; error=''; selectedState=0
  }
  $effect(()=>{ void key; void context; return clear })
  function run() {
    clear()
    const requestKey=key, hit=cache.get(key)
    if (hit) { result=hit; return }
    progress=t('opt.model',0)
    try {
      const w=new Worker('/craft/compare-worker.mjs',{type:'module'})
      worker=w
      w.onmessage=({data})=>{
        if (worker!==w) return
        if (data.progress) { progress=t('opt.'+data.progress.phase,data.progress.states); return }
        progress=''; w.terminate(); worker=undefined
        if (!data.result) { error=data.error || t('planner.failed'); return }
        result=data.result
        if (!data.result.limit) {
          if (cache.size>=12) cache.delete(cache.keys().next().value!)
          cache.set(requestKey,data.result)
        }
      }
      w.onerror=()=>{ if (w===worker) { clear(); error=t('planner.failed') } }
      w.postMessage({...context,mode:'optimize', targets, basePrice,replicaPrice, materials:restrict?[...materials]:null,
        budgets:[0,1,2,4,8,16,32,64].map(n=>maxBudget*n/64)})
    } catch { clear(); error=t('planner.failed') }
  }
</script>

<section aria-labelledby="optimizer-title">
  <h3 id="optimizer-title">{t('opt.title')}</h3>
  <p>{t('opt.sources',context.date.slice(0,10))}</p>
  <label>{t('opt.maxBudget')} <input type="number" min="0.000001" step="any" bind:value={maxBudget} /></label>
  <label><input type="checkbox" bind:checked={restrict} /> {t('opt.restrict')}</label>
  {#if restrict}<div class="materials">
    {#each Object.keys(context.prices).filter(id=>context.prices[id]!=null) as id}
      <label><input type="checkbox" bind:group={materials} value={id} />{label(id)}</label>
    {/each}
  </div>{/if}
  <button disabled={!targets.length || !(maxBudget>0) || (basePrice??0)<0 || (replicaPrice??0)<0 || !!progress} onclick={run}>{t('opt.title')}</button>
  {#if progress}<button onclick={clear}>{t('opt.cancel')}</button>{/if}
  <p role="status">{progress || error}</p>
  {#if result}
    {#if result.limit}<p role="status">{t('opt.'+result.limit,result.states)}</p>{/if}
    {#if result.cost!==undefined}
      <strong>{result.cost===null?t('opt.unreachable'):t('opt.cost',money(result.cost))}</strong>
      {#if current && result.cost!==null}
        <h4>{t('opt.policy')}</h4>
        {#if current.goal}<p>{t('planner.already')}</p>
        {:else if current.ids}
          <p>{t('opt.state',t('opt.'+current.rarity),current.hits,current.prefix,current.suffix)}</p>
          <small>{describe(current)}</small>
          <p>{current.ids.map(label).join(' + ')}</p>
        {/if}
        {#if current.next}<label>{t('opt.outcome')}
          <select value="" onchange={e=>{selectedState=Number(e.currentTarget.value);e.currentTarget.value=''}}>
            <option value="">—</option>
            {#each current.next as [next,p]}
              {@const s=result.policy![next]}
              <option value={next}>{fmt(100*p)}% · {s.goal?t('planner.already'):describe(s)||t('opt.'+s.rarity)}</option>
            {/each}
          </select>
        </label><small>{t('opt.groupOdds')}</small>{/if}
        {#if selectedState!==0}<button onclick={()=>selectedState=0}>{t('opt.back')}</button>{/if}
      {/if}
    {/if}
    {#if result.curve && result.front}
      <h4>{t('opt.curve')}</h4>
      <svg viewBox="0 0 440 132" role="img" aria-label={t('opt.curve')}>
        <path d="M40 8V108H428" fill="none" stroke="currentColor"/>
        <text x="2" y="16">100%</text><text x="15" y="108">0%</text>
        <text x="40" y="126">0</text><text x="428" y="126" text-anchor="end">{money(maxBudget)}</text>
        <polyline points={result.curve.map(p=>(40+388*p.budget/maxBudget)+','+(108-100*p.probability)).join(' ')} fill="none" stroke="var(--gold-bright)"/>
        {#each result.curve as p}<circle cx={40+388*p.budget/maxBudget} cy={108-100*p.probability} r="2.5" fill="currentColor"><title>{money(p.budget)} · {fmt(100*p.probability)}%</title></circle>{/each}
      </svg>
      <table><caption>{t('opt.pareto')}</caption><thead><tr><th>{t('opt.budgetLabel')}</th><th>{t('opt.chance')}</th><th>{t('opt.spend')}</th></tr></thead>
        <tbody>{#each result.front as p}<tr><td>{money(p.budget)}</td><td>{fmt(100*p.probability)}%</td><td>{money(p.spend)}</td></tr>{/each}</tbody>
      </table>
    {/if}
    {#each Object.entries(result.excluded) as [reason,ids]}
      <details><summary>{t('opt.'+reason)} ({ids.length})</summary>{ids.map(id=>id.split(' + ').map(label).join(' + ')).join(', ')}</details>
    {/each}
  {/if}
</section>

<style>
  section { margin-block:1.2rem; border-block-start:1px solid var(--line-strong) }
  label,small { display:block; margin:.45rem 0 }
  input[type=number] { width:7em }
  .materials { max-height:12rem; overflow:auto }
  h3,strong { color:var(--gold-bright) }
  p:empty { display:none }
  svg { display:block; max-width:36rem; width:100% }
  text { fill:currentColor; font-size:11px }
  select { max-width:100% }
  table { border-collapse:collapse; margin:1rem 0 }
  caption,th,td { text-align:start; padding:.3rem .7rem }
  td { border-top:1px solid var(--line-strong); font-variant-numeric:tabular-nums }
</style>
