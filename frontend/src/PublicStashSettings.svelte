<script lang="ts">
 import { onMount } from 'svelte'
 import { Call } from '@wailsio/runtime'
 import { t } from './lib/i18n.svelte'
 import type { Settings } from '../bindings/poe2filter/internal/overlay/models'
 import Toggle from './lib/Toggle.svelte'

 let { settings, save, saving }: { settings: Settings; save: () => void; saving: boolean } = $props()
 type Tab = {Name:string;Ex:number;Unknown:number;Delta:number|null}
 type Summary = {At:number;Ex:number;Delta:number|null;Unknown:number;Tabs:Tab[]}
 type Item = {Name:string;Tab:string;ValueEx:number;Samples:number;Count:number;Source:string;X:number;Y:number}
 type Report = {Busy:boolean;Phase:string;Error:string;Done:number;Total:number;History:Summary[]|null;Items:Item[]|null}
 const call = <T,>(name:string,...args:unknown[]) => Call.ByName('poe2filter/internal/app.AppService.'+name,...args) as Promise<T>
 let currencies=$state<{ID:string;Name:string}[]>([])
 const defaults=$derived(['alch','chaos','exalted','divine'].map(ID=>({ID,Name:t('publicStash.'+ID)})))
 const options=$derived(currencies.length?currencies:defaults)
 let report = $state<Report>()
 let error = $state('')
 let bound = $state('')
 let running = $state(false)
 let copied = $state('')
 const note = $derived('~price '+settings.stash_amount+' '+settings.stash_currency)
 const latest = $derived(report?.History?.at(-1))
 const fmt = (n:number) => n.toLocaleString(undefined,{maximumFractionDigits:2})+' ex'
 const diff = (n:number|null) => n==null?'':(' ('+(n>=0?'+':'')+fmt(n)+')')
 let generation=0
 async function refresh(){
   const current=++generation
   try {const next=await call<Report>('GetStashReport');if(current===generation)report=next}
   catch(e){if(current===generation)error=String(e)}
 }
 async function action(method:string,name?:string){
   running=true;error=''
   try{await call(method,...(name?[name]:[]));bound=name||'';await refresh()}catch(e){error=String(e)}finally{running=false}
 }
 async function copy(){try{await navigator.clipboard.writeText(note);copied=note}catch(e){error=String(e)}}
 $effect(()=>{if(!saving){void settings.stash_account;void settings.stash_tabs;void settings.stash_amount;void settings.stash_currency;void refresh()}})
 onMount(()=>{
   call<{ID:string;Name:string}[]>('GetStashCurrencies').then(v=>currencies=v??[]).catch(()=>{})
   const timer=setInterval(()=>{if(report?.Busy || settings.stash_minutes>0)void refresh()},1500)
   return ()=>{generation++;clearInterval(timer)}
 })
</script>

<p>{t('publicStash.guide')}</p>
<p class="warning">{t('publicStash.warning')}</p>
<label>{t('publicStash.account')}<input bind:value={settings.stash_account} onchange={save} placeholder="Account#1234" /></label>
<div class="pair">
<label>{t('publicStash.amount')}<input type="number" min="1" step="1" bind:value={settings.stash_amount} onchange={save}/></label>
<label>{t('publicStash.currency')}<input list="stash-currencies" bind:value={settings.stash_currency} onchange={save}/>
<datalist id="stash-currencies">{#each options as coin}<option value={coin.ID}>{coin.Name}</option>{/each}</datalist>
<small>{options.find(c=>c.ID===settings.stash_currency)?.Name??''}</small></label>
</div>
<div class="pair"><label>{t('publicStash.note')}<input readonly value={note}/></label><button onclick={copy}>{copied===note?'✓ ':''}{t('publicStash.copy')}</button></div>
<label>{t('publicStash.tabs')}<textarea rows="2" bind:value={settings.stash_tabs} onchange={save}></textarea></label>
<label>{t('publicStash.minutes')}<input type="number" min="0" step="1" bind:value={settings.stash_minutes} onchange={save}/></label>
<Toggle bind:checked={settings.stash_screen_only} label={t('publicStash.screen')} onchange={save}/>
<button onclick={()=>action('RecordStash')} disabled={saving||running||report?.Busy||!settings.stash_account?.trim()}>{t('publicStash.record')}</button>
{#if report?.Busy}<button onclick={()=>action('CancelStashRecord')}>{t('publicStash.cancel')}</button>{/if}
{#if report?.Phase}<p role="status">{t('publicStash.'+report.Phase)} {report.Busy ? report.Done+' / '+report.Total : ''}</p>{/if}
{#if error||report?.Error}<p class="warning">{error||report?.Error}</p>{/if}
{#if latest}
 <h3>{fmt(latest.Ex)}{diff(latest.Delta)}</h3>
 {#if latest.Unknown}<p>{t('publicStash.unknown')} · {latest.Unknown}</p>{/if}
 <p>{t('publicStash.bind')}</p>
 {#each latest.Tabs??[] as tab}<button onclick={()=>action('BindStashTab',tab.Name)}>{tab.Name} · {fmt(tab.Ex)}{diff(tab.Delta)}</button>{/each}
 {#if bound}<p>{t('publicStash.bound')} · {bound}</p>{/if}
 <details><summary>{t('publicStash.items')}</summary>
 {#each report?.Items??[] as item}<div class="row"><span>{item.Tab} · {item.Name} ×{item.Count}</span><span>{t('publicStash.'+item.Source)} {item.Samples||''} {item.Source==='unknown'?'':fmt(item.ValueEx)}</span></div>{/each}
 </details>
 <details><summary>{t('publicStash.history')}</summary>
 {#each [...(report?.History??[])].reverse() as scan}<div class="row"><time>{new Date(scan.At).toLocaleString()}</time><b>{fmt(scan.Ex)}{diff(scan.Delta)}{#if scan.Unknown} · {t('publicStash.unknown')} {scan.Unknown}{/if}</b></div>
 {#each scan.Tabs??[] as tab}<small>{tab.Name} · {fmt(tab.Ex)}{diff(tab.Delta)}{#if tab.Unknown} · {t('publicStash.unknown')} {tab.Unknown}{/if} </small>{/each}{/each}
 </details>
{/if}
<style>
 label{display:grid;gap:.25rem;margin:.5rem 0} .pair,.row{display:flex;gap:.6rem;align-items:center;justify-content:space-between}.pair label{flex:1;min-width:0}
 .warning{color:var(--ui-warn,#ddaa70)}details{margin-top:.7rem;max-height:18rem;overflow:auto}.row{padding:.25rem 0}small{color:var(--ui-muted)}
</style>
